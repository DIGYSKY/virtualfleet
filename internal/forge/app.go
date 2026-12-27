package forge

import (
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	proofLife = 9 * time.Minute // GitHub accepts ten
	clockSkew = time.Minute
	passLeft  = 10 * time.Minute // a clone must have the time to end
)

var organizationPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,99}$`)

// App is an application of GitHub that belongs to the user. Its key only gives
// tokens of one hour.
type App struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	Key  string `json:"key"`
}

// scope is what a token is for: an installation, and its pull requests or not. The
// code must stay readable for an App that may not read them.
type scope struct {
	installation int64
	pulls        bool
}

// pass is a token of an installation.
type pass struct {
	token string
	until time.Time
}

// Manifest is what a browser sends to GitHub to register an App. It only reads,
// and has no webhook.
func Manifest(name, home, back string) ([]byte, error) {
	return json.Marshal(map[string]any{
		"name": name, "url": home, "redirect_url": back, "setup_url": back, "public": false,
		// The pull requests are for the previews.
		"default_permissions": map[string]string{"contents": "read", "metadata": "read", "pull_requests": "read"},
		"default_events":      []string{},
		// GitHub wants an address that it can reach, even for a hook that is off.
		"hook_attributes": map[string]any{"url": "https://example.com", "active": false},
	})
}

// RegisterURL is where to send the manifest: to the account of the user, or to an
// organization.
func RegisterURL(organization, state string) (string, error) {
	where := hub + "/settings/apps/new"
	if organization != "" {
		if !organizationPattern.MatchString(organization) {
			return "", fail("invalid organization %q", organization)
		}
		where = hub + "/organizations/" + organization + "/settings/apps/new"
	}
	return where + "?state=" + url.QueryEscape(state), nil
}

// InstallURL is where the user chooses the repositories of an App.
func (a Account) InstallURL() string {
	if a.App == nil {
		return ""
	}
	return a.URL + "/apps/" + url.PathEscape(a.App.Slug) + "/installations/new"
}

// settingsURL is where GitHub shows the Apps of an account.
func (a Account) settingsURL() string { return a.URL + "/settings/apps/" + url.PathEscape(a.App.Slug) }

// Register ends the creation of an App, with the code that GitHub gave.
func Register(ctx context.Context, code string) (Account, error) {
	return register(ctx, New(Account{Kind: GitHub, URL: hub}), code)
}

func register(ctx context.Context, c *Client, code string) (Account, error) {
	var made struct {
		ID    int64  `json:"id"`
		Slug  string `json:"slug"`
		Key   string `json:"pem"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	if _, err := c.call(ctx, http.MethodPost, "/app-manifests/"+url.PathEscape(code)+"/conversions", "", nil, &made); err != nil {
		if codeOf(err) == http.StatusNotFound {
			return Account{}, fail("GitHub no longer knows this code: create the app again")
		}
		return Account{}, err
	}
	a := c.account
	a.App = &App{ID: made.ID, Slug: made.Slug, Key: made.Key}
	a.Name = made.Owner.Login
	_, err := a.App.proof(time.Now())
	return a, err
}

// proof signs who the App is.
func (a *App) proof(now time.Time) (string, error) {
	block, _ := pem.Decode([]byte(a.Key))
	if block == nil {
		return "", fail("the key of the GitHub App cannot be read")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return "", fail("the key of the GitHub App cannot be read")
	}
	claims, err := json.Marshal(map[string]any{
		"iat": now.Add(-clockSkew).Unix(), "exp": now.Add(proofLife).Unix(), "iss": strconv.FormatInt(a.ID, 10),
	})
	if err != nil {
		return "", err
	}
	text := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(text))
	signed, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("sign for GitHub: %w", err)
	}
	return text + "." + base64.RawURLEncoding.EncodeToString(signed), nil
}

// asApp calls GitHub in the name of the App itself.
func (c *Client) asApp(ctx context.Context, method, path string, body, into any) error {
	proof, err := c.account.App.proof(time.Now())
	if err != nil {
		return err
	}
	_, err = c.call(ctx, method, path, proof, body, into)
	return err
}

func (c *Client) checkApp(ctx context.Context) (Identity, error) {
	var app struct {
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	err := c.asApp(ctx, http.MethodGet, "/app", nil, &app)
	return Identity{Name: cmp.Or(app.Owner.Login, c.account.Name)}, err
}

// pass returns a token for the repositories of the same owner. The submodules may
// need the others. pulls also opens the pull requests.
func (c *Client) pass(ctx context.Context, path string, pulls bool) (string, error) {
	owner, _, _ := strings.Cut(strings.ToLower(path), "/")
	c.mu.Lock()
	id, known := c.owners[owner]
	c.mu.Unlock()
	if !known {
		var installation struct {
			ID int64 `json:"id"`
		}
		if err := c.asApp(ctx, http.MethodGet, "/repos/"+(&url.URL{Path: path}).EscapedPath()+"/installation", nil, &installation); err != nil {
			if codeOf(err) == http.StatusNotFound {
				return "", fail("the GitHub App does not have %s: add it at %s", path, c.account.InstallURL())
			}
			return "", err
		}
		id = installation.ID
	}
	token, err := c.installation(ctx, scope{id, pulls})
	c.mu.Lock()
	defer c.mu.Unlock()
	if codeOf(err) == http.StatusNotFound { // installed again since
		delete(c.owners, owner)
	} else if err == nil {
		c.owners[owner] = id
	}
	return token, err
}

func (c *Client) installation(ctx context.Context, to scope) (string, error) {
	c.mu.Lock()
	have := c.passes[to]
	c.mu.Unlock()
	if time.Until(have.until) > passLeft {
		return have.token, nil
	}
	var given struct {
		Token string    `json:"token"`
		Until time.Time `json:"expires_at"`
	}
	permissions := map[string]string{"contents": "read", "metadata": "read"}
	if to.pulls {
		permissions["pull_requests"] = "read"
	}
	err := c.asApp(ctx, http.MethodPost, "/app/installations/"+strconv.FormatInt(to.installation, 10)+"/access_tokens",
		map[string]any{"permissions": permissions}, &given)
	if to.pulls && codeOf(err) == http.StatusUnprocessableEntity {
		return "", fail("the GitHub App may not read the pull requests: give it this permission, read-only, in its settings at %s, then accept it where it is installed", c.account.settingsURL())
	}
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.passes[to] = pass{given.Token, given.Until}
	return given.Token, nil
}

// installed lists the repositories that the user gave to the App.
func (c *Client) installed(ctx context.Context) (all []answered, more bool, err error) {
	var installations []struct {
		ID        int64      `json:"id"`
		Suspended *time.Time `json:"suspended_at"`
	}
	if err := c.asApp(ctx, http.MethodGet, "/app/installations?per_page=100", nil, &installations); err != nil {
		return nil, false, err
	}
	for _, i := range installations {
		if i.Suspended != nil {
			continue
		}
		token, err := c.installation(ctx, scope{i.ID, false})
		if err != nil {
			return nil, false, err
		}
		list, cut, err := pages(100, func(page int) ([]answered, error) {
			var out struct {
				Repositories []answered `json:"repositories"`
			}
			_, err := c.call(ctx, http.MethodGet, "/installation/repositories?per_page=100&page="+strconv.Itoa(page), token, nil, &out)
			return out.Repositories, err
		})
		if err != nil {
			return nil, false, err
		}
		all, more = append(all, list...), more || cut
	}
	return all, more, nil
}

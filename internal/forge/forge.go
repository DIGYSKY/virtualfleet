// Package forge asks GitHub, Gitea and GitLab for the repositories that an access
// opens, for their releases (ADR-0026) and for their pull requests (ADR-0043).
package forge

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
)

const (
	timeout   = 30 * time.Second
	maxAnswer = 16 << 20 // bytes
	maxPages  = 10       // of a list
	hub       = "https://github.com"
)

// Kind is the software of a forge.
type Kind string

// The forges.
const (
	GitHub Kind = "github"
	Gitea  Kind = "gitea"
	GitLab Kind = "gitlab"
)

// Account opens the repositories of a forge, with a token or as a GitHub App. It
// holds secrets.
type Account struct {
	Kind  Kind   `json:"kind"`
	URL   string `json:"url"` // of its pages
	Token string `json:"token,omitempty"`
	App   *App   `json:"app,omitempty"`
	Identity
}

// Identity is what a forge says of an access.
type Identity struct {
	Name      string    `json:"name,omitempty"`      // of the account, when the access may read it
	ExpiresAt time.Time `json:"expires_at,omitzero"` // when it is known
}

// Repository is one that an access opens.
type Repository struct {
	Address     string
	Name        string // with its owner
	Description string
	Branch      string // the main one
	Private     bool
	ChangedAt   time.Time
}

// Release is one that a forge published, neither a draft nor a preview.
type Release struct {
	Tag         string
	PublishedAt time.Time
}

// CheckURL returns the address of a forge without what must not be there. That of
// GitHub and of GitLab may be missing.
func CheckURL(kind Kind, address string) (string, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		address = map[Kind]string{GitHub: hub, GitLab: "https://gitlab.com"}[kind]
	}
	if !strings.Contains(address, "://") && address != "" {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	switch {
	case kind != GitHub && kind != Gitea && kind != GitLab:
		return "", instance.Errorf(instance.CodeInvalid, "unknown forge %q: use github, gitea or gitlab", kind)
	case err == nil && u.User != nil:
		return "", instance.Errorf(instance.CodeInvalid, "the address of the forge must not hold a password or a token")
	case err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http":
		return "", instance.Errorf(instance.CodeInvalid, "invalid address of a forge: use the one of its home page, such as https://git.example.org")
	}
	return strings.ToLower(u.Scheme+"://"+u.Host) + strings.TrimRight(u.Path, "/"), nil
}

// Client talks to a forge with one access.
type Client struct {
	account Account
	api     string
	http    *http.Client

	mu     sync.Mutex // on what a GitHub App has obtained
	passes map[scope]pass
	owners map[string]int64 // the installation of each owner
}

// New returns a client. Nothing is asked yet.
func New(a Account) *Client {
	api := a.URL
	switch {
	case a.Kind == Gitea:
		api += "/api/v1"
	case a.Kind == GitLab:
		api += "/api/v4"
	case a.URL == hub:
		api = "https://api.github.com"
	default: // GitHub Enterprise
		api += "/api/v3"
	}
	return &Client{account: a, api: api, passes: map[scope]pass{}, owners: map[string]int64{}, http: &http.Client{
		Timeout: timeout,
		// An access must not follow to another server.
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if first := via[0].URL; r.URL.Host != first.Host || r.URL.Scheme != first.Scheme || len(via) > 5 {
				return errors.New("redirected to another address: give the final one")
			}
			return nil
		},
	}}
}

func (c *Client) host() string {
	_, host, _ := strings.Cut(c.account.URL, "://")
	return host
}

// status is an answer that is not the one expected.
type status struct {
	code int
	err  error
}

func (s *status) Error() string { return s.err.Error() }
func (s *status) Unwrap() error { return s.err }

func codeOf(err error) int {
	var s *status
	if errors.As(err, &s) {
		return s.code
	}
	return 0
}

// call sends a request to the API. path begins with a slash.
func (c *Client) call(ctx context.Context, method, path, token string, body, into any) (http.Header, error) {
	var sent io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		sent = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.api+path, sent)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "virtualfleet")
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var failed *url.Error // it repeats the address
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return nil, instance.Errorf(instance.CodeUnavailable, "cannot reach %s: %s", c.host(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10)) // to use the connection again
		return resp.Header, &status{resp.StatusCode, c.explain(resp)}
	}
	if into == nil {
		return resp.Header, nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(into); err != nil {
		return resp.Header, instance.Errorf(instance.CodeUnavailable, "%s does not answer like %s: check its address", c.host(), c.account.Kind)
	}
	return resp.Header, nil
}

func (c *Client) explain(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return instance.Errorf(instance.CodeInvalid, "%s refuses this access: it may have expired, or been revoked", c.host())
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-Ratelimit-Remaining") == "0":
		return instance.Errorf(instance.CodeUnavailable, "%s received too many requests with this access: it will answer again later", c.host())
	case resp.StatusCode == http.StatusForbidden:
		return instance.Errorf(instance.CodeInvalid, "%s does not let this access read that: check the rights that it has", c.host())
	case resp.StatusCode == http.StatusNotFound:
		return instance.Errorf(instance.CodeInvalid, "%s does not know that, or hides it from this access", c.host())
	default:
		return instance.Errorf(instance.CodeUnavailable, "%s answers %s", c.host(), resp.Status)
	}
}

// Check makes sure that the access can read what VirtualFleet needs.
func (c *Client) Check(ctx context.Context) (Identity, error) {
	switch {
	case c.account.App != nil:
		return c.checkApp(ctx)
	case c.account.Kind == GitLab:
		return c.checkGitLab(ctx)
	case c.account.Kind == Gitea:
		var found any
		if _, err := c.call(ctx, http.MethodGet, "/repos/search?limit=1", c.account.Token, nil, &found); err != nil {
			if codeOf(err) == http.StatusForbidden {
				return Identity{}, instance.Errorf(instance.CodeInvalid, "this token cannot read the repositories: give it the right read:repository")
			}
			return Identity{}, err
		}
	}
	var user struct {
		Login string `json:"login"`
	}
	header, err := c.call(ctx, http.MethodGet, "/user", c.account.Token, nil, &user)
	if c.account.Kind == Gitea && codeOf(err) == http.StatusForbidden {
		return Identity{}, nil // it only reads the repositories, which is enough
	}
	id := Identity{Name: user.Login}
	if at, err := time.Parse("2006-01-02 15:04:05 MST", header.Get("Github-Authentication-Token-Expiration")); err == nil {
		id.ExpiresAt = at.UTC()
	}
	return id, err
}

func (c *Client) checkGitLab(ctx context.Context) (Identity, error) {
	var token struct {
		Scopes  []string `json:"scopes"`
		Expires string   `json:"expires_at"`
	}
	if _, err := c.call(ctx, http.MethodGet, "/personal_access_tokens/self", c.account.Token, nil, &token); err != nil {
		return Identity{}, err
	}
	if !slices.Contains(token.Scopes, "api") {
		for _, needed := range []string{"read_api", "read_repository"} {
			if !slices.Contains(token.Scopes, needed) {
				return Identity{}, instance.Errorf(instance.CodeInvalid, "this token lacks the right %s: it needs read_api and read_repository", needed)
			}
		}
	}
	var user struct {
		Name string `json:"username"`
	}
	_, err := c.call(ctx, http.MethodGet, "/user", c.account.Token, nil, &user)
	id := Identity{Name: user.Name}
	if at, err := time.Parse(time.DateOnly, token.Expires); err == nil {
		id.ExpiresAt = at
	}
	return id, err
}

// answered is a repository or a release, as the forges describe them.
type answered struct {
	FullName    string    `json:"full_name"`
	CloneURL    string    `json:"clone_url"`
	Description string    `json:"description"`
	Branch      string    `json:"default_branch"`
	Private     bool      `json:"private"`
	Archived    bool      `json:"archived"`
	Empty       bool      `json:"empty"`
	PushedAt    time.Time `json:"pushed_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	// GitLab has other names.
	Path       string    `json:"path_with_namespace"`
	Address    string    `json:"http_url_to_repo"`
	Visibility string    `json:"visibility"`
	ActiveAt   time.Time `json:"last_activity_at"`

	Tag         string    `json:"tag_name"`
	Draft       bool      `json:"draft"`
	Preview     bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	CreatedAt   time.Time `json:"created_at"`
	ReleasedAt  time.Time `json:"released_at"` // of GitLab
	Upcoming    bool      `json:"upcoming_release"`
}

// pages goes through a list. It says whether there is more than it returns.
func pages[T any](size int, get func(page int) ([]T, error)) (all []T, more bool, err error) {
	for page := 1; page <= maxPages; page++ {
		list, err := get(page)
		if err != nil {
			return nil, false, err
		}
		all = append(all, list...)
		if len(list) < size {
			return all, false, nil
		}
	}
	return all, true, nil
}

// Repositories lists those that the access opens, the last changed first, but not
// the archived ones. more says that some are missing: search finds them.
func (c *Client) Repositories(ctx context.Context, search string) (list []Repository, more bool, err error) {
	search = strings.TrimSpace(search)
	q := url.QueryEscape(search)
	var all []answered
	switch {
	case c.account.App != nil:
		all, more, err = c.installed(ctx)
	case c.account.Kind == GitHub:
		all, more, err = pages(100, func(page int) (out []answered, err error) {
			_, err = c.call(ctx, http.MethodGet, "/user/repos?sort=pushed&per_page=100&page="+strconv.Itoa(page), c.account.Token, nil, &out)
			return out, err
		})
	case c.account.Kind == Gitea:
		all, more, err = pages(50, func(page int) ([]answered, error) {
			var out struct {
				Data []answered `json:"data"`
			}
			_, err := c.call(ctx, http.MethodGet, "/repos/search?sort=updated&order=desc&limit=50&q="+q+"&page="+strconv.Itoa(page), c.account.Token, nil, &out)
			return out.Data, err
		})
	default:
		all, more, err = pages(100, func(page int) (out []answered, err error) {
			_, err = c.call(ctx, http.MethodGet, "/projects?membership=true&archived=false&order_by=last_activity_at&per_page=100&search="+q+"&page="+strconv.Itoa(page),
				c.account.Token, nil, &out)
			return out, err
		})
	}
	if err != nil {
		return nil, false, err
	}
	for _, r := range all {
		one := Repository{
			Address: cmp.Or(r.CloneURL, r.Address), Name: cmp.Or(r.FullName, r.Path), Description: r.Description, Branch: r.Branch,
			Private: r.Private || r.Visibility != "" && r.Visibility != "public",
		}
		for _, at := range []time.Time{r.ActiveAt, r.UpdatedAt, r.PushedAt} { // the last one that is known
			if !at.IsZero() {
				one.ChangedAt = at.UTC()
			}
		}
		if r.Archived || r.Empty || !strings.Contains(strings.ToLower(one.Name), strings.ToLower(search)) {
			continue
		}
		if _, err := c.path(one.Address); err != nil { // the forge gives another address than its own
			one.Address = c.account.URL + "/" + one.Name + ".git"
		}
		list = append(list, one)
	}
	slices.SortStableFunc(list, func(a, b Repository) int { return b.ChangedAt.Compare(a.ChangedAt) })
	return list, more, nil
}

// path returns the owner and the name of a repository. The access must not go to
// another server.
func (c *Client) path(address string) (string, error) {
	mine, err := url.Parse(c.account.URL)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(address)
	if err != nil || !strings.EqualFold(u.Host, mine.Host) || u.Scheme != mine.Scheme || !strings.HasPrefix(u.Path, mine.Path+"/") {
		return "", instance.Errorf(instance.CodeInvalid, "the repository is not on %s, that this access opens", c.host())
	}
	path := strings.TrimSuffix(strings.Trim(strings.TrimPrefix(u.Path, mine.Path), "/"), ".git")
	owner, name, found := strings.Cut(path, "/")
	if !found || owner == "" || name == "" || slices.Contains(strings.Split(path, "/"), "..") {
		return "", instance.Errorf(instance.CodeInvalid, "the address of the repository must hold its owner and its name")
	}
	return path, nil
}

// Open returns what clones a repository. It may only last an hour.
func (c *Client) Open(ctx context.Context, address string) (source.Repository, error) {
	path, err := c.path(address)
	if err != nil {
		return source.Repository{}, err
	}
	token, err := c.token(ctx, path)
	return source.Repository{URL: address, Username: "x-access-token", Password: token}, err // they all ignore the name
}

func (c *Client) token(ctx context.Context, path string) (string, error) {
	if c.account.App == nil {
		return c.account.Token, nil
	}
	return c.pass(ctx, path, false)
}

// Releases lists the last ones of a repository, the newest first.
func (c *Client) Releases(ctx context.Context, address string) ([]Release, error) {
	path, err := c.path(address)
	if err != nil {
		return nil, err
	}
	token, err := c.token(ctx, path)
	if err != nil {
		return nil, err
	}
	where := "/repos/" + (&url.URL{Path: path}).EscapedPath() + "/releases?limit=50&per_page=50"
	if c.account.Kind == GitLab {
		where = "/projects/" + url.PathEscape(path) + "/releases?per_page=50"
	}
	var list []answered
	if _, err := c.call(ctx, http.MethodGet, where, token, nil, &list); err != nil {
		if codeOf(err) == http.StatusNotFound {
			return nil, instance.Errorf(instance.CodeInvalid, "%s gives no release of %s with this access", c.host(), path)
		}
		return nil, err
	}
	var out []Release
	for _, r := range list {
		at := r.PublishedAt
		if at.IsZero() {
			at = r.ReleasedAt
		}
		if at.IsZero() {
			at = r.CreatedAt
		}
		if r.Tag != "" && !r.Draft && !r.Preview && !r.Upcoming {
			out = append(out, Release{Tag: r.Tag, PublishedAt: at.UTC()})
		}
	}
	slices.SortStableFunc(out, func(a, b Release) int { return b.PublishedAt.Compare(a.PublishedAt) })
	return out, nil
}

func fail(format string, args ...any) error {
	return instance.Errorf(instance.CodeInvalid, "%s", fmt.Sprintf(format, args...))
}

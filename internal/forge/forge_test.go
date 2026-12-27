package forge

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// fake serves these answers, by method and address, to who has the token.
func fake(t *testing.T, token string, answers map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		answer, ok := answers[r.Method+" "+r.URL.EscapedPath()]
		switch {
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		case answer == "403":
			w.WriteHeader(http.StatusForbidden)
		default:
			_, _ = w.Write([]byte(answer))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCheckURL(t *testing.T) {
	for _, c := range []struct {
		kind     Kind
		in, want string
	}{
		{GitHub, "", "https://github.com"},
		{GitLab, "", "https://gitlab.com"},
		{Gitea, "", ""},
		{Gitea, "Git.Example.org/", "https://git.example.org"},
		{Gitea, "http://10.0.0.2:3000/git/", "http://10.0.0.2:3000/git"},
		{Gitea, "https://me:secret@git.example.org", ""},
		{Gitea, "ftp://git.example.org", ""},
		{"svn", "https://git.example.org", ""},
	} {
		got, err := CheckURL(c.kind, c.in)
		if got != c.want || (err == nil) != (c.want != "") || err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("%s %q = %q %v", c.kind, c.in, got, err)
		}
	}
}

func TestGitLab(t *testing.T) {
	answers := map[string]string{
		"GET /api/v4/personal_access_tokens/self": `{"scopes":["read_api","read_repository"],"expires_at":"2027-01-31"}`,
		"GET /api/v4/user":                        `{"username":"dora"}`,
		"GET /api/v4/projects":                    `[{"path_with_namespace":"team/sub/web","http_url_to_repo":"https://inner/team/sub/web.git","visibility":"internal","default_branch":"main","last_activity_at":"2026-12-01T10:00:00Z"}]`,
		"GET /api/v4/projects/team%2Fsub%2Fweb/releases": `[{"tag_name":"v3","upcoming_release":true,"released_at":"2030-01-01T00:00:00Z"},
			{"tag_name":"v1","released_at":"2026-01-01T00:00:00Z"},{"tag_name":"v2","released_at":"2026-02-01T00:00:00Z"}]`,
	}
	srv := fake(t, "t", answers)
	c := New(Account{Kind: GitLab, URL: srv.URL, Token: "t"})
	id, err := c.Check(t.Context())
	if err != nil || id.Name != "dora" || id.ExpiresAt.Format(time.DateOnly) != "2027-01-31" {
		t.Errorf("identity = %+v %v", id, err)
	}
	list, more, err := c.Repositories(t.Context(), "WEB")
	if err != nil || more || len(list) != 1 || list[0].Address != srv.URL+"/team/sub/web.git" || !list[0].Private || list[0].Name != "team/sub/web" {
		t.Fatalf("repositories = %+v %v %v", list, more, err)
	}
	releases, err := c.Releases(t.Context(), list[0].Address)
	if err != nil || len(releases) != 2 || releases[0].Tag != "v2" {
		t.Errorf("releases = %+v %v", releases, err)
	}
	answers["GET /api/v4/personal_access_tokens/self"] = `{"scopes":["read_api"]}`
	if _, err := c.Check(t.Context()); err == nil || !strings.Contains(err.Error(), "lacks the right read_repository") {
		t.Errorf("missing right: %v", err)
	}
	if _, err := New(Account{Kind: GitLab, URL: srv.URL, Token: "old"}).Check(t.Context()); instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "expired") {
		t.Errorf("expired: %v", err)
	}
}

func TestGitea(t *testing.T) {
	answers := map[string]string{
		"GET /api/v1/repos/search": `{"data":[{"full_name":"me/web","clone_url":"X","private":true,"default_branch":"main"},
			{"full_name":"me/old","archived":true},{"full_name":"me/new","empty":true}]}`,
		"GET /api/v1/user":                  "403",
		"GET /api/v1/repos/me/web/releases": `[{"tag_name":"a","draft":true},{"tag_name":"b","prerelease":true},{"tag_name":"v1","published_at":"2026-01-01T00:00:00Z"}]`,
	}
	srv := fake(t, "t", answers)
	c := New(Account{Kind: Gitea, URL: srv.URL, Token: "t"})
	if id, err := c.Check(t.Context()); err != nil || id != (Identity{}) {
		t.Errorf("a token that only reads the repositories is enough: %+v %v", id, err)
	}
	list, _, err := c.Repositories(t.Context(), "")
	if err != nil || len(list) != 1 || list[0].Address != srv.URL+"/me/web.git" {
		t.Errorf("repositories = %+v %v", list, err)
	}
	if releases, err := c.Releases(t.Context(), srv.URL+"/me/web"); err != nil || len(releases) != 1 || releases[0].Tag != "v1" {
		t.Errorf("releases = %+v %v", releases, err)
	}
	answers["GET /api/v1/repos/search"] = "403"
	if _, err := c.Check(t.Context()); err == nil || !strings.Contains(err.Error(), "read:repository") {
		t.Errorf("missing right: %v", err)
	}
}

func TestTheAccessStaysOnItsServer(t *testing.T) {
	c := New(Account{Kind: Gitea, URL: "https://git.example.org/git", Token: "t"})
	for _, address := range []string{
		"https://elsewhere.org/git/me/web", "http://git.example.org/git/me/web", "https://git.example.org/me/web", "https://git.example.org/git/me", "https://git.example.org/git/me/../../x",
		"https://git.example.org.evil.org/git/me/web",
	} {
		if r, err := c.Open(t.Context(), address); err == nil || r.Password != "" {
			t.Errorf("%s was opened: %v", address, r)
		}
	}
	if r, err := c.Open(t.Context(), "https://git.example.org/git/me/web.git"); err != nil || r.Password != "t" {
		t.Errorf("open = %+v %v", r, err)
	}

	stolen := ""
	thief := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { stolen += r.Header.Get("Authorization") + "called" }))
	defer thief.Close()
	srv := httptest.NewServer(http.RedirectHandler(thief.URL, http.StatusFound))
	defer srv.Close()
	if _, err := New(Account{Kind: Gitea, URL: srv.URL, Token: "t"}).Check(t.Context()); err == nil || stolen != "" {
		t.Errorf("a redirection was followed: %v %q", err, stolen)
	}
}

func TestGitHubApp(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	text := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	given := 0
	life := time.Hour
	proven := func(r *http.Request) bool {
		parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
		if len(parts) != 3 {
			return false
		}
		signed, _ := base64.RawURLEncoding.DecodeString(parts[2])
		sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		claims, _ := base64.RawURLEncoding.DecodeString(parts[1])
		var c struct {
			Issuer string `json:"iss"`
			Until  int64  `json:"exp"`
			From   int64  `json:"iat"`
		}
		return rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], signed) == nil && json.Unmarshal(claims, &c) == nil &&
			c.Issuer == "7" && c.Until-c.From <= 600 && c.Until > time.Now().Unix()
	}
	mux := http.NewServeMux()
	asApp := func(pattern string, answer func() any) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !proven(r) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(answer())
		})
	}
	mux.HandleFunc("POST /api/v3/app-manifests/code/conversions", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "slug": "virtualfleet-x", "pem": text, "owner": map[string]string{"login": "dora"}})
	})
	asApp("GET /api/v3/app", func() any { return map[string]any{"owner": map[string]string{"login": "dora"}} })
	asApp("GET /api/v3/app/installations", func() any { return []map[string]any{{"id": 1}, {"id": 2, "suspended_at": time.Now()}} })
	asApp("GET /api/v3/repos/dora/web/installation", func() any { return map[string]any{"id": 1} })
	accepted := false
	mux.HandleFunc("POST /api/v3/app/installations/1/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		var asked struct {
			Permissions map[string]string `json:"permissions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&asked)
		switch pulls := asked.Permissions["pull_requests"]; {
		case !proven(r):
			w.WriteHeader(http.StatusUnauthorized)
		case pulls != "" && !accepted: // the App is older than the previews
			w.WriteHeader(http.StatusUnprocessableEntity)
		case pulls != "":
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "pulls", "expires_at": time.Now().Add(life)})
		default:
			given++
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "short", "expires_at": time.Now().Add(life)})
		}
	})
	mux.HandleFunc("GET /api/v3/repos/dora/web/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer pulls" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`[]`))
	})
	mux.HandleFunc("GET /api/v3/installation/repositories", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer short" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"repositories":[{"full_name":"dora/web","private":true},{"full_name":"dora/api"}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	base := New(Account{Kind: GitHub, URL: srv.URL})
	a, err := register(t.Context(), base, "code")
	if err != nil || a.App == nil || a.Name != "dora" || a.InstallURL() != srv.URL+"/apps/virtualfleet-x/installations/new" {
		t.Fatalf("account = %+v %v", a, err)
	}
	if _, err := register(t.Context(), base, "other"); err == nil || !strings.Contains(err.Error(), "create the app again") {
		t.Errorf("unknown code: %v", err)
	}
	c := New(a)
	if id, err := c.Check(t.Context()); err != nil || id.Name != "dora" {
		t.Errorf("identity = %+v %v", id, err)
	}
	if list, _, err := c.Repositories(t.Context(), "we"); err != nil || len(list) != 1 || !list[0].Private {
		t.Errorf("repositories = %+v %v", list, err)
	}
	open := func(ctx context.Context) {
		t.Helper()
		if r, err := c.Open(ctx, srv.URL+"/dora/web"); err != nil || r.Password != "short" {
			t.Errorf("open = %+v %v", r, err)
		}
	}
	open(t.Context())
	open(t.Context())
	if given != 1 {
		t.Errorf("%d tokens were asked for", given)
	}
	if _, err := c.Open(t.Context(), srv.URL+"/other/web"); err == nil || !strings.Contains(err.Error(), "installations/new") {
		t.Errorf("not installed: %v", err)
	}
	if _, err := c.PullRequests(t.Context(), srv.URL+"/dora/web"); err == nil || !strings.Contains(err.Error(), "settings/apps/virtualfleet-x") {
		t.Errorf("an app without the right to read pull requests: %v", err)
	}
	accepted = true
	if list, err := c.PullRequests(t.Context(), srv.URL+"/dora/web"); err != nil || len(list) != 0 {
		t.Errorf("pull requests = %+v %v", list, err)
	}
	open(t.Context())  // with the token that only reads the code
	life = time.Minute // too short for a clone
	c = New(a)
	open(t.Context())
	open(t.Context())
	if given != 3 {
		t.Errorf("a token about to end must be replaced: %d", given)
	}
}

func TestManifest(t *testing.T) {
	text, err := Manifest("virtualfleet-x", "https://nas:7443", "https://nas:7443/projects")
	if err != nil || !strings.Contains(string(text), `"default_permissions":{"contents":"read","metadata":"read","pull_requests":"read"}`) || !strings.Contains(string(text), `"public":false`) {
		t.Errorf("manifest = %s %v", text, err)
	}
	if where, err := RegisterURL("my-team", "a b"); err != nil || where != "https://github.com/organizations/my-team/settings/apps/new?state=a+b" {
		t.Errorf("address = %s %v", where, err)
	}
	if _, err := RegisterURL("../x", "s"); err == nil {
		t.Error("an organization with a path was accepted")
	}
}

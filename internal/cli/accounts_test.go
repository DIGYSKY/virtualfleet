package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The fourth acceptance criterion of v1, from the command line.
func TestAccountsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	if out := h.ok("add account camille role=admin"); !strings.Contains(out, "https://ADDRESS-OF-THE-WEB-INTERFACE/invitation#") {
		t.Errorf("invitation = %s", out)
	}
	code, out, stderr := run(t, "", "add", "account", "dora", "--config", h.config)
	if code != ExitOK || !regexp.MustCompile(`role viewer.*\nhttps://127\.0\.0\.1:\d+/invitation#[\w-]{20,}\n$`).MatchString(out) {
		t.Errorf("exit %d: %s%s", code, out, stderr)
	}
	if out := h.ok("set account dora role=operator"); out != "dora has the role operator\n" {
		t.Errorf("set = %q", out)
	}
	if out := h.ok("set account dora role=admin --dry-run"); !strings.Contains(out, "admin") {
		t.Errorf("plan = %q", out)
	}
	if out := h.ok("list account"); !regexp.MustCompile(`dora +operator +invited until`).MatchString(out) {
		t.Errorf("accounts = %s", out)
	}
	if out := h.ok("invite dora"); !strings.Contains(out, "/invitation#") {
		t.Errorf("invite = %s", out)
	}
	if code, _, stderr := h.run("n\n", "delete account dora"); code == ExitOK || !strings.Contains(stderr, "close its sessions") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	h.ok("delete account dora --yes")
	for line, want := range map[string]int{
		"add account Camille":                  ExitUsage,
		"add account camille":                  ExitNameTaken,
		"add account eve role=root":            ExitUsage,
		"add account eve role=viewer -- sh":    ExitUsage,
		"add token ci expires=soon":            ExitUsage,
		"add token ci expires=0d":              ExitUsage,
		"set account camille":                  ExitUsage,
		"set account camille colour=red":       ExitUsage,
		"set account nobody role=viewer":       ExitNotFound,
		"invite nobody":                        ExitNotFound,
		"delete token nothing --yes":           ExitNotFound,
		"audit --result maybe":                 ExitUsage,
		"delete account nobody --yes":          ExitNotFound,
		"set account camille role=viewer -o x": ExitUsage,
	} {
		if code, out, stderr := h.run("", line); code != want {
			t.Errorf("vfctl %s: exit %d, want %d: %s%s", line, code, want, out, stderr)
		}
	}
}

func TestTokensFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	as := func(name, role string) string {
		code, secret, stderr := h.run("", "add token "+name+" role="+role)
		if code != ExitOK || !regexp.MustCompile(`^vf_[\w-]+\n$`).MatchString(secret) || !strings.Contains(stderr, "not shown again. It works until") {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		good, err := os.ReadFile(h.config)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "c.toml")
		content := strings.Replace(string(good), `"secret"`, `"`+strings.TrimSpace(secret)+`"`, 1)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	reader, operator := as("reader", "viewer"), as("ci", "operator")
	if _, _, stderr := h.run("", "add token for-ever expires=never"); !strings.Contains(stderr, "never expires") {
		t.Errorf("says %q", stderr)
	}
	if out := h.ok("list token"); !regexp.MustCompile(`for-ever +viewer +programs +- +- +never`).MatchString(out) {
		t.Errorf("tokens = %s", out)
	}
	for _, tt := range []struct {
		config string
		line   string
		want   int
	}{
		{reader, "list", ExitOK},
		{reader, "stop web", ExitForbidden},
		{reader, "delete web --yes", ExitForbidden},
		{reader, "add account eve", ExitForbidden},
		{reader, "audit", ExitForbidden},
		{reader, "settings history=1d", ExitForbidden},
		{operator, "stop web", ExitOK},
		{operator, "delete web --yes", ExitForbidden},
	} {
		if code, _, stderr := run(t, "", append(strings.Fields(tt.line), "--config", tt.config)...); code != tt.want {
			t.Errorf("vfctl %s: exit %d, want %d: %s", tt.line, code, tt.want, stderr)
		}
	}
	if _, out, _ := run(t, "", "whoami", "--config", reader); !regexp.MustCompile(`token reader\nrole +viewer`).MatchString(out) {
		t.Errorf("whoami = %s", out)
	}
	out := h.ok("audit --actor reader --result refused")
	if n := strings.Count(out, "\n"); n != 6 || !regexp.MustCompile(`token reader +stop instance +web +refused +cli 127\.0\.0\.1`).MatchString(out) {
		t.Errorf("%d lines:\n%s", n, out)
	}
	if out := h.ok("audit --limit 1"); !strings.Contains(out, "--before ") {
		t.Errorf("audit = %s", out)
	}
	var page struct{ Items []struct{ Action string } }
	if err := json.Unmarshal([]byte(h.ok("audit ci -o json")), &page); err != nil || len(page.Items) == 0 {
		t.Errorf("json: %v %+v", err, page)
	}
	h.ok("delete token reader --yes")
	if code, _, _ := run(t, "", "list", "--config", reader); code != ExitForbidden {
		t.Errorf("a revoked token: exit %d", code)
	}
}

func TestAccessCompletion(t *testing.T) {
	h := newHost(t)
	h.ok("add account dora")
	h.ok("add token ci")
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"add", ""}, "token\t"},
		{[]string{"add", "token", "x", ""}, "expires="},
		{[]string{"set", "--socket", h.socket, ""}, "account\t"},
		{[]string{"set", "--socket", h.socket, "account", ""}, "dora\tviewer"},
		{[]string{"set", "account", "dora", ""}, "role="},
		{[]string{"invite", "--socket", h.socket, ""}, "dora"},
		{[]string{"delete", "--socket", h.socket, "token", ""}, "ci\tviewer"},
	} {
		if _, out, _ := run(t, "", append([]string{"__complete"}, tt.args...)...); !strings.Contains(out, tt.want) {
			t.Errorf("complete %v = %q", tt.args, out)
		}
	}
}

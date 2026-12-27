package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func TestSuggestionsFromTheCommandLine(t *testing.T) {
	h, f := newHost(t), sourcetest.New(t)
	f.Repository("front", map[string]string{
		"Dockerfile":   "FROM scratch AS base\nARG THEME=dark\nARG REVISION\nEXPOSE 3000\nVOLUME /data\n",
		".env.example": "SITE=https://example.org\nAPI_KEY=abc\n",
	})
	h.ok("add project shop")
	base := "add app front project=shop on=manual repo=" + f.URL + "/front "
	out := h.ok(base + "--dry-run env.OTHER=1")
	for _, want := range []string{"listen=3000", "THEME=dark", "arg.REVISION=", "volume=NAME:/data", "env.SITE=https://example.org", "env.API_KEY=, a secret"} {
		if !strings.Contains(out, want) {
			t.Errorf("outline without %q: %s", want, out)
		}
	}
	if strings.Contains(out, "abc") {
		t.Errorf("the outline shows a secret: %s", out)
	}
	if out := h.ok(base + "--dry-run stage=nope arg.REVISION=1"); !strings.Contains(out, "has no stage nope") {
		t.Errorf("outline = %s", out)
	}

	h.ok(base + "listen=3000")
	if out := h.ok("suggestions front"); !strings.Contains(out, "has all that") {
		t.Errorf("suggestions = %s", out)
	}
	if code, _, _ := h.run("", "suggestions front accept"); code != ExitError {
		t.Errorf("nothing to accept: exit %d", code)
	}
	f.Commit("front", "more", map[string]string{
		"Dockerfile":   "FROM scratch\nARG REVISION\nEXPOSE 8080\nVOLUME /data /cache\n",
		".env.example": "SITE=https://example.org\nAPI_KEY=abc\nTOKEN=abc\n",
	})
	h.ok("deploy front")
	out = h.ok("suggestions front")
	for _, want := range []string{"port", "8080", "3000", "volume./cache", "env.TOKEN", "(a secret, to give)", ".env.example"} {
		if !strings.Contains(out, want) {
			t.Errorf("suggestions without %q: %s", want, out)
		}
	}
	if out := h.ok("status app front"); !strings.Contains(out, "3, see") {
		t.Errorf("status = %s", out)
	}
	for _, wrong := range []string{"suggestions front keep", "suggestions front accept nope", "suggestions front ignore port=1", "suggestions front accept env-file.TOKEN="} {
		if code, _, stderr := h.run("", wrong); code != ExitUsage {
			t.Errorf("%s: exit %d %s", wrong, code, stderr)
		}
	}
	if code, _, stderr := h.run("", "suggestions front accept"); code != ExitUsage || !strings.Contains(stderr, "TOKEN is a secret") {
		t.Errorf("exit %d %s", code, stderr)
	}
	secret := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(secret, []byte("hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := h.ok("suggestions front ignore volume./cache"); !strings.Contains(out, "stays as it is") {
		t.Errorf("ignore = %s", out)
	}
	if out := h.ok("suggestions front accept port env-file.TOKEN=" + secret); !strings.HasSuffix(out, "version 3 of front is online\n") {
		t.Errorf("accept = %s", out)
	}
	if out := h.ok("suggestions front"); !strings.Contains(out, "has all that") {
		t.Errorf("suggestions = %s", out)
	}
	if out := h.ok("status app front"); !strings.Contains(out, "8080") {
		t.Errorf("status = %s", out)
	}
}

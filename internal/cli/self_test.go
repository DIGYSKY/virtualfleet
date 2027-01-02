package cli

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// join makes an account whose owner has accepted the invitation.
func (h *host) join(name, password string) {
	h.t.Helper()
	_, token, _ := strings.Cut(strings.TrimSpace(h.ok("add account "+name)), "/invitation#")
	c, err := client.Unix(h.socket, "")
	if err != nil {
		h.t.Fatal(err)
	}
	resp, err := c.AcceptInvitationWithResponse(h.t.Context(), apiv1.InvitationAccept{Token: token, Password: password})
	if err == nil {
		err = client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	}
	if err != nil {
		h.t.Fatal(err)
	}
}

// codeOf is what an authenticator app shows for a key.
func codeOf(t *testing.T, key string) string {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ReplaceAll(key, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, raw)
	_ = binary.Write(mac, binary.BigEndian, time.Now().Unix()/30)
	sum := mac.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[len(sum)-1]&15:])&0x7fffffff%1e6)
}

const (
	firstPassword  = "correct horse battery"
	secondPassword = "another long sentence"
)

func TestOwnPasswordFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.join("dora", firstPassword)
	for _, tt := range []struct {
		typed string
		code  int
		says  string
	}{
		{"wrong\n", ExitForbidden, "wrong"},
		{firstPassword + "\n" + secondPassword + "\nnot the same\n", ExitUsage, "nothing has changed"},
		{firstPassword + "\n", ExitUsage, "an answer is required"},
		{firstPassword + "\nshort\nshort\n", ExitUsage, "password"},
		{firstPassword + "\n" + secondPassword + "\n" + secondPassword + "\n", ExitOK, "The password of dora is changed"},
		{firstPassword + "\n", ExitForbidden, "wrong"},
	} {
		code, out, stderr := h.run(tt.typed, "passwd dora")
		if code != tt.code || !strings.Contains(out+stderr, tt.says) {
			t.Errorf("%q: exit %d, want %d: %s%s", tt.typed, code, tt.code, out, stderr)
		}
	}
	// Over the network, with a token that belongs to nobody. The name is asked too.
	typed := "dora\n" + secondPassword + "\n" + firstPassword + "\n" + firstPassword // the last line has no end
	if code, _, stderr := run(t, typed, "passwd", "--config", h.config); code != ExitOK {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if out := h.ok("audit --actor dora"); !strings.Contains(out, "change password") || !strings.Contains(out, "close session") {
		t.Errorf("audit = %s", out)
	}
	if out := h.ok("whoami"); strings.Contains(out, "dora") {
		t.Errorf("the session outlives the command: %s", out)
	}
}

func TestOwnDoubleAuthenticationFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.join("dora", firstPassword)

	// The code depends on the key, which only shows once the command has started.
	in, typed := io.Pipe()
	stderr := &watched{seen: make(chan string, 1), until: regexp.MustCompile(`in the app: (.+)\n`)}
	var stdout bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- Execute(t.Context(), []string{"totp", "on", "dora", "--socket", h.socket}, in, &stdout, stderr)
	}()
	_, _ = io.WriteString(typed, firstPassword+"\n")
	select {
	case key := <-stderr.seen:
		_, _ = io.WriteString(typed, codeOf(t, key)+"\n")
	case code := <-done:
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if code := <-done; code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	recovery := strings.Fields(stdout.String())
	if len(recovery) < 5 || slices.Contains(recovery, "") {
		t.Fatalf("recovery codes = %q", stdout.String())
	}
	if out := h.ok("list account"); !regexp.MustCompile(`dora .* on `).MatchString(out) {
		t.Errorf("accounts = %s", out)
	}

	if code, _, errs := h.run(firstPassword+"\n000000\n", "totp off dora"); code != ExitForbidden {
		t.Errorf("a wrong code: exit %d: %s", code, errs)
	}
	if code, out, errs := h.run(firstPassword+"\n"+recovery[0]+"\n", "totp off dora"); code != ExitOK || !strings.Contains(out, "is off") {
		t.Errorf("exit %d: %s%s", code, out, errs)
	}
	if out := h.ok("list account"); regexp.MustCompile(`dora .* on `).MatchString(out) {
		t.Errorf("accounts = %s", out)
	}
}

// watched tells the first text of an output that matches.
type watched struct {
	bytes.Buffer

	until *regexp.Regexp
	seen  chan string
}

func (w *watched) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	if found := w.until.FindSubmatch(w.Bytes()); found != nil {
		select {
		case w.seen <- string(found[1]):
		default:
		}
	}
	return n, err
}

func TestTheKeyIsDrawnWhole(t *testing.T) {
	var out strings.Builder
	if err := drawCode(&out, "otpauth://totp/VirtualFleet%20(node):dora?secret="+strings.Repeat("A", 32)+"&issuer=VirtualFleet"); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	width := 0
	for _, line := range lines {
		text := strings.TrimSuffix(strings.TrimPrefix(line, "\x1b[30;107m"), "\x1b[0m")
		if n := len([]rune(text)); width == 0 {
			width = n
		} else if n != width {
			t.Errorf("a line has %d columns instead of %d", n, width)
		}
	}
	if width > 80 || len(lines) != (width+1)/2 {
		t.Errorf("%d columns and %d lines", width, len(lines))
	}
}

func TestLatestOperations(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	h.ok("stop web")
	out := h.ok("operations")
	if !regexp.MustCompile(`(?s)TIME .*stop +ctr +web +succeeded +\d+s .*create +ctr +web +succeeded`).MatchString(out) {
		t.Errorf("operations = %s", out)
	}
	if out := h.ok("operations --limit 1 -o json"); strings.Count(out, `"id"`) != 1 {
		t.Errorf("operations = %s", out)
	}
	if code, _, _ := h.run("", "operations --limit 0"); code != ExitUsage {
		t.Errorf("exit %d", code)
	}
}

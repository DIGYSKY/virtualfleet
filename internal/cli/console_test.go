package cli

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/DIGYSKY/virtualfleet/internal/api"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/proxy"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// open starts a console the way the command does, but without a terminal.
func (h *host) open(ctx context.Context, name string, params apiv1.OpenConsoleParams, remote bool) *websocket.Conn {
	h.t.Helper()
	conn := connection{socket: h.socket}
	if remote {
		conn = connection{config: h.config}
	}
	c, err := conn.open()
	if err != nil {
		h.t.Fatal(err)
	}
	link, err := c.Console(ctx, name, params)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { _ = link.CloseNow() })
	return link
}

func readText(t *testing.T, link *websocket.Conn, want string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, data, err := link.Read(ctx); err != nil || string(data) != want {
		t.Errorf("read %q, %v, want %q", data, err, want)
	}
}

func readEnd(t *testing.T, link *websocket.Conn) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, data, err := link.Read(ctx)
	if err == nil {
		t.Fatalf("still open: %q", data)
	}
	return explainEnd(err)
}

func TestConsoleOverTheWholeServer(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	for _, remote := range []bool{false, true} {
		link := h.open(t.Context(), "web", apiv1.OpenConsoleParams{}, remote)
		write := func(kind websocket.MessageType, text string) {
			if err := link.Write(t.Context(), kind, []byte(text)); err != nil {
				t.Fatal(err)
			}
		}
		write(websocket.MessageBinary, "ls\r")
		readText(t, link, "ls\r")
		write(websocket.MessageText, `{"type":"resize","columns":0,"rows":5}`) // ignored, like the next two
		write(websocket.MessageText, `{"type":"later"}`)
		write(websocket.MessageText, `nonsense`)
		write(websocket.MessageText, `{"type":"resize","columns":100,"rows":30}`)
		readText(t, link, "100x30")
		write(websocket.MessageBinary, "exit")
		if err := readEnd(t, link); err != nil {
			t.Errorf("remote %v: %v", remote, err)
		}
	}
}

func TestLeavingAConsoleHangsUp(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	link := h.open(t.Context(), "web", apiv1.OpenConsoleParams{}, false)
	go func() { _, _, _ = link.Read(t.Context()) }()
	if !typeKeys(t.Context(), link, strings.NewReader("a\x1db")) {
		t.Error("Ctrl + ] does not leave")
	}
	if err := link.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Error(err)
	}
	for range 200 {
		if slices.Contains(h.ctrs.Calls(), "hang up web") {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("the shell still runs")
}

func TestWhyAConsoleDoesNotOpen(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	h.ok("add vm box image=debian-13")
	h.ok("stop web")
	if code := exitCode(readEnd(t, h.open(t.Context(), "web", apiv1.OpenConsoleParams{}, false))); code != ExitUsage {
		t.Errorf("stopped: exit %d", code)
	}
	if code := exitCode(readEnd(t, h.open(t.Context(), "nope", apiv1.OpenConsoleParams{}, false))); code != ExitNotFound {
		t.Errorf("unknown: exit %d", code)
	}
	first := h.open(t.Context(), "box", apiv1.OpenConsoleParams{Mode: apiv1.Serial}, false)
	_ = first.Write(t.Context(), websocket.MessageBinary, []byte("a"))
	readText(t, first, "a")
	h.open(t.Context(), "box", apiv1.OpenConsoleParams{Mode: apiv1.Serial}, false)
	if err := readEnd(t, first); err == nil || !strings.Contains(err.Error(), "elsewhere") {
		t.Errorf("taken: %v", err)
	}
	if code, _, stderr := h.run("", "console web"); code != ExitUsage || !strings.Contains(stderr, "needs a terminal") {
		t.Errorf("without a terminal: exit %d, %s", code, stderr)
	}
	h.ok("settings console-idle=45m")
	if out := h.ok("settings"); !strings.Contains(out, "45m") {
		t.Errorf("settings: %s", out)
	}
}

// The domain of the interface goes through the proxy of the entrypoints.
func TestConsoleByADomainOpenToTheInternet(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	port := porttest.Free(t)
	face := proxy.New(slog.New(slog.DiscardHandler))
	face.Interface = &proxy.Interface{Handler: http.NotFoundHandler(), Open: api.Outside(h.remote), Certificate: h.own}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		face.Close(ctx)
	})
	face.Set([]traffic.Route{{ID: "interface", Protocol: traffic.HTTPS, Port: port, Interface: true, Open: true}})

	_, secret, _ := h.run("", "add token far role=admin")
	h.config = filepath.Join(t.TempDir(), "far.toml")
	content := fmt.Sprintf("server = \"https://127.0.0.1:%d\"\ntoken = %q\nfingerprint = \"%x\"\n", port, strings.TrimSpace(secret), sha256.Sum256(h.own.Certificate[0]))
	if err := os.WriteFile(h.config, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	link := h.open(t.Context(), "web", apiv1.OpenConsoleParams{}, true)
	if err := link.Write(t.Context(), websocket.MessageBinary, []byte("ls\r")); err != nil {
		t.Fatal(err)
	}
	readText(t, link, "ls\r")

	// The live events come one by one, without waiting for the end of the answer.
	conn := connection{config: h.config}
	c, err := conn.open()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ready := false
	_ = c.Events(ctx, func() { ready = true; cancel() }, func(apiv1.Event) {})
	if !ready {
		t.Error("the live events never start")
	}
}

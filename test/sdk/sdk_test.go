//go:build sdk

// Package sdk tries the SDKs of sdk/ against a real server, then against answers that a
// real one rarely gives. It needs the tools of the five languages: "make sdk-check".
package sdk

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Enough to compile the Rust one for the first time.
const limit = 3 * time.Minute

var languages = []struct {
	name    string
	command []string
}{
	{"javascript", []string{"node", "--test", "--test-timeout=60000", "test/server.test.js"}},
	{"python", []string{"python3", "-B", "-m", "unittest", "discover", "-s", "tests"}},
	{"rust", []string{"cargo", "test", "--quiet"}},
	{"java", []string{"mvn", "-q", "-B", "test-compile", "org.codehaus.mojo:exec-maven-plugin:3.5.0:java", "-Dexec.mainClass=fr.virtualfleet.sdk.Check", "-Dexec.classpathScope=test"}},
	{"php", []string{"php", "tests/check.php"}},
}

func TestSDKs(t *testing.T) {
	url, token, ca := startServer(t)
	for _, l := range languages {
		t.Run(l.name, func(t *testing.T) {
			t.Parallel()
			stub := httptest.NewServer(&stub{seen: map[string]int{}})
			t.Cleanup(func() { stub.CloseClientConnections(); stub.Close() })
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			cmd := exec.CommandContext(ctx, l.command[0], l.command[1:]...)
			cmd.Dir = filepath.Join("../../sdk", l.name)
			cmd.Env = append(os.Environ(), "VF_URL="+url, "VF_TOKEN="+token, "VF_CA="+ca, "VF_STUB="+stub.URL)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%v\n%s", err, out)
			}
		})
	}
}

// The server must not see the containers of whoever runs this.
const noDocker = "-X github.com/DIGYSKY/virtualfleet/internal/driver/docker.defaultHost=unix:///nowhere"

// startServer gives a server without any engine, and the API token of an administrator.
func startServer(t *testing.T) (url, token, ca string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "vf") // short: the path of a socket is limited
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	binary := filepath.Join(dir, "vfctl")
	if out, err := exec.Command("go", "build", "-ldflags", noDocker, "-o", binary, "../../cmd/vfctl").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := free.Addr().String()
	_ = free.Close()
	state := filepath.Join(dir, "state")
	cmd := exec.Command(binary, "serve", "--listen", address, "--socket", filepath.Join(dir, "s"), "--state-dir", state)
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		_ = cmd.Wait()
		if t.Failed() {
			t.Log(log.String())
		}
	})

	url = "https://" + address
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	post := func(path string, body map[string]any, out any) error {
		data, _ := json.Marshal(body)
		res, err := client.Post(url+"/api/v1"+path, "application/json", bytes.NewReader(data))
		if err != nil {
			return err
		}
		defer func() { _ = res.Body.Close() }()
		answer, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusCreated {
			return fmt.Errorf("%s: %d %s", path, res.StatusCode, answer)
		}
		return json.Unmarshal(answer, out)
	}
	var admin []byte
	for start := time.Now(); ; time.Sleep(100 * time.Millisecond) {
		admin, _ = os.ReadFile(filepath.Join(state, "admin.token"))
		if res, err := client.Get(url + "/api/v1/access"); err == nil {
			_ = res.Body.Close()
			break
		} else if time.Since(start) > 30*time.Second {
			t.Fatalf("the server does not start: %v", err)
		}
	}
	var session, created struct{ Secret string }
	if err := post("/setup", map[string]any{"code": strings.TrimSpace(string(admin)), "name": "ada", "password": "correct horse battery staple"}, &session); err != nil {
		t.Fatal(err)
	}
	if err := post("/tokens", map[string]any{"name": "sdk", "role": "admin"}, &created); err != nil {
		t.Fatal(err)
	}
	return url, created.Secret, filepath.Join(state, "tls.crt")
}

// stub gives the answers that the real server above cannot give.
type stub struct {
	mu   sync.Mutex
	seen map[string]int
}

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.seen[r.URL.Path]++
	times := s.seen[r.URL.Path]
	s.mu.Unlock()
	answer := func(status int, body map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	operation := func(status string, more map[string]any) map[string]any {
		out := map[string]any{"id": "op1", "action": "start", "instance": "web", "type": "ctr", "status": status, "created_at": "2026-12-27T12:00:00Z"}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	switch r.Method + " " + strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1") {
	case "GET /operations/op1": // ends at the second request
		if times%2 == 1 {
			answer(200, operation("running", nil))
			return
		}
		answer(200, operation("succeeded", map[string]any{"error": r.URL.RawQuery}))
	case "GET /operations/op2":
		answer(200, operation("failed", map[string]any{"error": "no space left"}))
	case "PATCH /instances/home%2Fmqtt": // says what it received, with things of a newer version
		body, _ := io.ReadAll(r.Body)
		answer(202, operation("pending", map[string]any{"error": string(body), "instance": r.URL.EscapedPath(), "action": "teleport", "future": map[string]any{"a": 1}}))
	case "DELETE /apps/done":
		w.WriteHeader(http.StatusNoContent)
	case "GET /audit":
		answer(200, map[string]any{"items": []any{}, "query": r.URL.RawQuery})
	case "POST /apps/web/deploy":
		body, _ := io.ReadAll(r.Body)
		answer(400, map[string]any{"code": "invalid_request", "message": "body: " + string(body), "details": map[string]string{"field": "x"}})
	case "GET /node":
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "<h1>Bad gateway</h1>")
	case "GET /settings":
		http.Redirect(w, r, "/stolen", http.StatusFound)
	case "GET /load":
		<-r.Context().Done()
	case "GET /instances/web/logs":
		if r.URL.Query().Get("follow") != "true" {
			answer(200, map[string]any{"items": []any{}})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		send := func(text string) {
			_, _ = io.WriteString(w, text)
			_ = http.NewResponseController(w).Flush()
			time.Sleep(50 * time.Millisecond)
		}
		first := "event: log\nid: 1\ndata: {\"source\":\"stdout\",\"text\":\"démarré ✓\"}\n\n"
		cut := strings.Index(first, "✓") + 1 // in the middle of a character
		send(": connected\n\n")
		send(first[:cut])
		send(first[cut:] + ": ping\n\nevent: log\ndata: {\"source\":\"stderr\",\"text\":\"b\"}\n")
		send("\nevent: end\n\n")
		<-r.Context().Done() // the client must leave by itself
	default:
		answer(404, map[string]any{"code": "not_found", "message": r.Method + " " + r.URL.String()})
	}
}

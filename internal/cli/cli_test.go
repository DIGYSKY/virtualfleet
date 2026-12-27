package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecuteExitCodes(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"no argument prints help", nil, ExitOK, "Usage:", ""},
		{"version", []string{"version"}, ExitOK, "VirtualFleet dev", ""},
		{"unknown command", []string{"nope"}, ExitUsage, "", `unknown command "nope"`},
		{"unknown flag", []string{"serve", "--nope"}, ExitUsage, "", "vfctl serve --help"},
		{"extra argument", []string{"version", "extra"}, ExitUsage, "", "vfctl version --help"},
		{"bad log level", []string{"serve", "--log-level", "loud"}, ExitUsage, "", `invalid log level "loud"`},
		{"bad log format", []string{"serve", "--log-format", "xml"}, ExitUsage, "", `invalid log format "xml"`},
		{"socket directory missing", []string{"serve", "--state-dir", t.TempDir(), "--socket", "/nonexistent/a.sock"}, ExitError, "", "Error:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Execute(context.Background(), tt.args, strings.NewReader(""), &stdout, &stderr)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %s)", code, tt.wantCode, &stderr)
			}
			if !strings.Contains(stdout.String(), tt.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", &stdout, tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", &stderr, tt.wantStderr)
			}
		})
	}
}

func TestServeStopsCleanlyWhenInterrupted(t *testing.T) {
	dir, err := os.MkdirTemp("", "virtualfleet") // t.TempDir is too long for a socket path on macOS
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "a.sock")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- Execute(ctx, []string{"serve", "--socket", socket, "--state-dir", filepath.Join(dir, "state"), "--listen", ""}, strings.NewReader(""), &stdout, &stderr)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the socket never appeared")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()

	select {
	case code := <-done:
		if code != ExitOK {
			t.Errorf("exit code = %d, want 0 (stderr: %s)", code, &stderr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not stop")
	}
	if !strings.Contains(stderr.String(), `"msg":"stopped"`) {
		t.Errorf("logs = %s, want a stopped message", &stderr)
	}
}

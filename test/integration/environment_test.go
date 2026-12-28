//go:build integration

// Package integration holds the tests that need a real Docker Engine and a
// real libvirt. They run on the "kvm" CI runner: make test-integration.
package integration

import (
	"context"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

func dialUnix(ctx context.Context, path string) (net.Conn, error) {
	d := net.Dialer{Timeout: 5 * time.Second}
	return d.DialContext(ctx, "unix", path)
}

func TestDockerAnswers(t *testing.T) {
	alone(t)
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialUnix(ctx, "/var/run/docker.sock")
		}},
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://docker/_ping", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET /_ping = %s", resp.Status)
	}
}

// Debian runs either the modular daemon or the monolithic one (ADR-0005).
func TestLibvirtAcceptsConnections(t *testing.T) {
	alone(t)
	var lastErr error
	for _, path := range []string{"/run/libvirt/virtqemud-sock", "/run/libvirt/libvirt-sock"} {
		conn, err := dialUnix(t.Context(), path)
		if err == nil {
			_ = conn.Close()
			return
		}
		lastErr = err
	}
	t.Fatal(lastErr)
}

func TestKVMIsUsable(t *testing.T) {
	alone(t)
	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

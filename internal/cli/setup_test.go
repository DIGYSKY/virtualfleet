package cli

import (
	"bufio"
	"bytes"
	"net"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/doctor"
	"github.com/DIGYSKY/virtualfleet/internal/setup"
)

func TestAsker(t *testing.T) {
	for _, tt := range []struct {
		typed   string
		yes     bool
		advised bool
		want    bool
		fails   bool
	}{
		{typed: "\n", advised: true, want: true},
		{typed: "\n", advised: false, want: false},
		{typed: "oui\n", want: true},
		{typed: "N\n", advised: true, want: false},
		{typed: "maybe\ny\n", want: true},
		{typed: "", advised: true, fails: true},
		{typed: "", yes: true, advised: true, want: true},
		{typed: "y\n", yes: true, advised: false, want: false},
	} {
		var out bytes.Buffer
		a := asker{in: bufio.NewReader(strings.NewReader(tt.typed)), out: &out, yes: tt.yes}
		got, err := a.yesNo(t.Context(), "Really?", tt.advised)
		if got != tt.want || (err != nil) != tt.fails {
			t.Errorf("%+v: %v %v", tt, got, err)
		}
	}
}

func TestListenOf(t *testing.T) {
	for text, want := range map[string]string{
		"": "", "local": setup.LocalListen, "network": setup.OpenListen, "192.168.1.10:8443": "192.168.1.10:8443",
	} {
		if got, err := listenOf(text); got != want || err != nil {
			t.Errorf("%q: %q %v", text, got, err)
		}
	}
	for _, text := range []string{"192.168.1.10", "here", "1.2.3.4:"} {
		if _, err := listenOf(text); err == nil {
			t.Errorf("%q is accepted", text)
		}
	}
}

func TestShowChecks(t *testing.T) {
	var out bytes.Buffer
	showChecks(&out, []doctor.Check{
		{ID: "a", Status: doctor.OK, Title: "Docker", Detail: "version 29"},
		{ID: "b", Status: doctor.Problem, Title: "Service", Fix: []string{"sudo systemctl start virtualfleet"}},
	})
	if want := "✓ Docker: version 29\n✗ Service\n    → sudo systemctl start virtualfleet\n"; out.String() != want {
		t.Error(out.String())
	}
}

func TestWelcome(t *testing.T) {
	var out bytes.Buffer
	showWelcome(&out, "192.168.1.10:7443", "ABCD-EFGH")
	for _, want := range []string{"https://192.168.1.10:7443", "ABCD-EFGH", "secret.key", "backup.key"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q is missing:\n%s", want, out.String())
		}
	}
	out.Reset()
	showWelcome(&out, setup.LocalListen, "")
	if !strings.Contains(out.String(), "ssh -L 7443:127.0.0.1:7443") || strings.Contains(out.String(), "Installation code") {
		t.Error(out.String())
	}
}

func TestSSHWays(t *testing.T) {
	t.Setenv("SUDO_USER", "lea")
	got := sshWays([]net.IP{net.IPv4(192, 168, 1, 10)}, []net.IP{net.IPv4(203, 0, 113, 5)})
	if want := []string{"lea@192.168.1.10", "lea@203.0.113.5"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	name, _ := os.Hostname()
	if got := sshWays(nil, nil); !slices.Equal(got, []string{"lea@" + name}) {
		t.Errorf("without an address: %q", got)
	}
}

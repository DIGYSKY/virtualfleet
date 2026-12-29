//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/cli"
)

// visitors ask for a page again and again, each on its own connection now and
// then, and count what comes back.
type visitors struct {
	good, bad atomic.Int64
	mu        sync.Mutex
	from      map[string]int // answers of each instance
	failure   string
	stop      func()
}

func visit(t *testing.T, client *http.Client, host string, count int) *visitors {
	t.Helper()
	v := &visitors{from: map[string]int{}}
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for range count {
		wg.Go(func() {
			for ctx.Err() == nil {
				name, err := ask(client, host)
				v.mu.Lock()
				if err != nil {
					v.bad.Add(1)
					v.failure = err.Error()
				} else {
					v.good.Add(1)
					v.from[name]++
				}
				v.mu.Unlock()
				time.Sleep(2 * time.Millisecond)
			}
		})
	}
	v.stop = sync.OnceFunc(func() { cancel(); wg.Wait() })
	t.Cleanup(v.stop)
	return v
}

// seen counts the instances that answered since the last call.
func (v *visitors) seen() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	n := len(v.from)
	v.from = map[string]int{}
	return n
}

func ask(client *http.Client, host string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, "https://"+host, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", resp.Status, body)
	}
	return strings.TrimSpace(string(body)), nil
}

// certify returns the parameters of a certificate for some domains.
func certify(t *testing.T, domains ...string) []string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: domains, NotAfter: time.Now().Add(24 * time.Hour)}
	chain, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	var params []string
	for _, f := range []struct {
		param, kind string
		data        []byte
	}{{"cert", "CERTIFICATE", chain}, {"key", "PRIVATE KEY", private}} {
		path := filepath.Join(t.TempDir(), f.param+".pem")
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: f.kind, Bytes: f.data}), 0o600); err != nil {
			t.Fatal(err)
		}
		params = append(params, f.param+"="+path)
	}
	return params
}

// The third acceptance criterion of the v1: from one to five replicas and back
// under a load, without a lost request.
func TestEntrypointFollowsItsReplicas(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	dir := t.TempDir()
	_, _ = serve(t, dir)
	vfctl := func(want int, args ...string) string {
		t.Helper()
		var out bytes.Buffer
		code := cli.Execute(ctx, append([]string{"--socket", filepath.Join(dir, "a.sock")}, args...), strings.NewReader(""), &out, &out)
		if code != want {
			t.Fatalf("vfctl %s exited with %d, not %d: %s", strings.Join(args, " "), code, want, out.String())
		}
		return out.String()
	}
	name := unique("ep")
	t.Cleanup(func() {
		list, _ := exec.Command("docker", "ps", "-aq", "--filter", "name="+name).Output()
		for _, id := range strings.Fields(string(list)) {
			_ = exec.Command("docker", "rm", "-f", id).Run()
		}
	})
	// Each instance answers with its own name.
	vfctl(cli.ExitOK, "add", "ctr", name, "image="+testImage, "--",
		"sh", "-c", "mkdir /www; hostname >/www/index.html; trap exit TERM; httpd -f -p 80 -h /www & wait")

	address := freeAddress(t)
	_, port, _ := net.SplitHostPort(address)
	certificate := certify(t, "site.test", "other.test")
	vfctl(cli.ExitOK, append([]string{"add", "entrypoint", name, "listen=127.0.0.1:" + port, "host=site.test", "target=" + name + ":80", "every=1s"}, certificate...)...)
	// Another domain on the same port, then one that nothing serves.
	vfctl(cli.ExitOK, append([]string{"add", "entrypoint", name + "-b", "listen=127.0.0.1:" + port, "host=other.test", "target=" + name + ":80"}, certificate...)...)

	client := &http.Client{Timeout: 40 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, address)
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, MaxIdleConnsPerHost: 8, //nolint:gosec // self-signed, by this test
	}}
	for start := time.Now(); ; time.Sleep(100 * time.Millisecond) {
		_, err := ask(client, "site.test")
		if err == nil {
			break
		}
		if time.Since(start) > 20*time.Second {
			t.Fatal(err)
		}
	}
	if _, err := ask(client, "other.test"); err != nil {
		t.Errorf("the other domain: %v", err)
	}
	if _, err := ask(client, "nowhere.test"); err == nil {
		t.Error("an unknown domain got an answer")
	}

	v := visit(t, client, "site.test", 8)
	instances := func(want int) {
		t.Helper()
		v.seen()
		for start := time.Now(); ; {
			time.Sleep(500 * time.Millisecond)
			n := v.seen()
			if n == want {
				return
			}
			if time.Since(start) > 30*time.Second {
				t.Fatalf("%d instances answer, not %d\n%s", n, want, vfctl(cli.ExitOK, "status", "entrypoint", name))
			}
		}
	}
	instances(1)
	vfctl(cli.ExitOK, "scale", name, "replicas=4")
	instances(5)
	vfctl(cli.ExitOK, "scale", name, "replicas=0")
	instances(1)
	// The automatic capacity adds what is missing by itself.
	vfctl(cli.ExitOK, "scale", name, "min=2", "max=3", "when=cpu>90%")
	instances(2)
	v.stop()
	if v.bad.Load() > 0 || v.good.Load() < 100 {
		t.Errorf("%d requests answered, %d lost, the last with %s", v.good.Load(), v.bad.Load(), v.failure)
	}
	t.Logf("%d requests answered, %d lost", v.good.Load(), v.bad.Load())

	// All goes with the container.
	vfctl(cli.ExitOK, "delete", name, "--yes")
	if left := dockerCLI(t, "ps", "-aq", "--filter", "name="+name); strings.TrimSpace(left) != "" {
		t.Errorf("containers are left: %s", left)
	}
	if list := vfctl(cli.ExitOK, "list", "entrypoint"); strings.Contains(list, name) {
		t.Errorf("entrypoints are left:\n%s", list)
	}
	if conn, err := net.DialTimeout("tcp", address, time.Second); err == nil {
		_ = conn.Close()
		t.Error("the port is still open")
	}
}

// In UDP, a visitor stays on one instance, and the others get theirs.
func TestUDPEntrypointFollowsItsReplicas(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	dir := t.TempDir()
	_, _ = serve(t, dir)
	vfctl := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if code := cli.Execute(ctx, append([]string{"--socket", filepath.Join(dir, "a.sock")}, args...), strings.NewReader(""), &out, &out); code != cli.ExitOK {
			t.Fatalf("vfctl %s exited with %d: %s", strings.Join(args, " "), code, out.String())
		}
		return out.String()
	}
	name := unique("udp")
	t.Cleanup(func() {
		list, _ := exec.Command("docker", "ps", "-aq", "--filter", "name="+name).Output()
		for _, id := range strings.Fields(string(list)) {
			_ = exec.Command("docker", "rm", "-f", id).Run()
		}
	})
	// Each instance answers every datagram with its own name.
	vfctl("add", "ctr", name, "image="+testImage, "--",
		"sh", "-c", "trap exit TERM; udpsvd -E 0 5353 hostname & wait")
	address := freeAddress(t)
	vfctl("add", "entrypoint", name, "proto=udp", "listen="+address, "target="+name+":5353", "algo=round-robin", "every=1s")

	ask := func(conn net.Conn) string {
		data := make([]byte, 512)
		for range 20 { // a datagram may be lost, above all when an instance starts
			_, _ = conn.Write([]byte("who?"))
			_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			if size, err := conn.Read(data); err == nil {
				return strings.TrimSpace(string(data[:size]))
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("no answer\n%s", vfctl("status", "entrypoint", name))
		return ""
	}
	visitor := func() net.Conn {
		conn, err := net.Dial("udp", address)
		if err != nil {
			t.Fatal(err)
		}
		return conn
	}
	faithful := visitor()
	defer func() { _ = faithful.Close() }()
	first := ask(faithful)
	vfctl("scale", name, "replicas=2")
	found := map[string]bool{}
	for start := time.Now(); len(found) < 3; {
		if time.Since(start) > 30*time.Second {
			t.Fatalf("%d instances answer, not 3\n%s", len(found), vfctl("status", "entrypoint", name))
		}
		conn := visitor()
		found[ask(conn)] = true
		_ = conn.Close()
		if again := ask(faithful); again != first {
			t.Fatalf("a visitor went from %s to %s", first, again)
		}
	}
	vfctl("scale", name, "replicas=0")
	if last := ask(visitor()); last == "" {
		t.Error("no answer without replicas")
	}
	vfctl("delete", name, "--yes")
	if conn, err := net.ListenPacket("udp", address); err != nil {
		t.Errorf("the port is still taken: %v", err)
	} else {
		_ = conn.Close()
	}
}

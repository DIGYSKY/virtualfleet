//go:build integration

package integration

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
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/cli"
)

// TestAcceptance goes through the six criteria of the POC (§14 of the
// specification) with the real commands, on a host that already runs things.
func TestAcceptance(t *testing.T) {
	together(t, needs{minutes: 1, memory: 512})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()

	// What was there before VirtualFleet.
	externalVM := externalDomain(t)
	virsh(t, "", "start", externalVM)
	externalCtr := unique("ext")
	dockerCLI(t, "run", "-d", "--name", externalCtr, testImage, "sleep", "600")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", externalCtr).Run() })
	snapshot := func() string {
		return virsh(t, "", "dumpxml", externalVM) + dockerCLI(t, "inspect", "-f", "{{json .Config}} {{json .HostConfig}} {{json .State}}", externalCtr)
	}
	before := snapshot()

	dir := t.TempDir()
	socket, address := filepath.Join(dir, "a.sock"), freeAddress(t)
	serveCtx, stop := context.WithCancel(context.Background())
	served := make(chan int, 1)
	go func() {
		served <- cli.Execute(serveCtx, []string{"serve", "--socket", socket, "--state-dir", dir, "--listen", address, "--log-format", "text"},
			strings.NewReader(""), testWriter{t}, testWriter{t})
	}()
	t.Cleanup(func() {
		stop()
		if code := <-served; code != cli.ExitOK {
			t.Errorf("serve exited with %d", code)
		}
	})
	vfctl := func(want int, args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		if code := cli.Execute(ctx, slices.Insert(slices.Clone(args), 1, "--socket", socket), strings.NewReader(""), &out, &errs); code != want {
			t.Fatalf("vfctl %s: exit %d, want %d\n%s", strings.Join(args, " "), code, want, &errs)
		}
		return out.String()
	}
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("the server did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// 1. Everything that exists is listed, as external.
	lines := map[string]string{}
	for line := range strings.Lines(vfctl(cli.ExitOK, "list")) {
		lines[strings.Fields(line + " -")[0]] = line
	}
	for _, name := range []string{externalVM, externalCtr} {
		if !strings.Contains(lines[name], "external") || !strings.Contains(lines[name], "running") {
			t.Errorf("list shows %q for %s", lines[name], name)
		}
		vfctl(cli.ExitForbidden, "stop", name)
		vfctl(cli.ExitForbidden, "delete", name, "--yes")
	}

	// 2. A Debian VM that starts and answers on the NAT network.
	vm, ctr := unique("avm"), unique("actr")
	t.Cleanup(func() {
		for _, name := range []string{vm, ctr} { // still there only if the test failed
			_ = cli.Execute(context.Background(), []string{"delete", name, "--yes", "--socket", socket}, strings.NewReader(""), io.Discard, io.Discard)
		}
	})
	vfctl(cli.ExitOK, "add", "vm", vm, "image=debian-13", "mem=512M", "disk=4G", "ssh-key=ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIB test")
	var detail struct {
		State     string
		Addresses []string
	}
	var conn net.Conn
	for conn == nil {
		if ctx.Err() != nil {
			t.Fatalf("the VM never answered: %+v", detail)
		}
		time.Sleep(time.Second)
		if err := json.Unmarshal([]byte(vfctl(cli.ExitOK, "status", vm, "-o", "json")), &detail); err != nil {
			t.Fatal(err)
		}
		if len(detail.Addresses) > 0 {
			conn, _ = net.DialTimeout("tcp", detail.Addresses[0]+":22", time.Second)
		}
	}
	_ = conn.Close()

	// 3. A container, whose name cannot be taken twice.
	vfctl(cli.ExitOK, "add", "ctr", ctr, "image="+testImage, "--",
		"sh", "-c", "trap 'exit 0' TERM; while :; do sleep 0.2; done") // stops when asked, unlike sleep
	vfctl(cli.ExitNameTaken, "add", "ctr", ctr, "image="+testImage)
	vfctl(cli.ExitNameTaken, "add", "vm", ctr, "image=debian-13")

	// 5. The web interface shows the same instances, and stops and starts them.
	// Its screens have their own tests: this one makes the same requests.
	request := browse(t, address, dir)
	list := request("GET", "/instances", "")
	for _, name := range []string{externalVM, externalCtr, vm, ctr} {
		if !strings.Contains(list, name) {
			t.Errorf("the web interface does not show %s", name)
		}
	}
	for _, step := range []struct{ name, action, state string }{
		{ctr, "stop", "stopped"}, {ctr, "start", "running"}, {vm, "stop", "stopped"}, {vm, "start", "running"},
	} {
		request("POST", "/instances/"+step.name+"/"+step.action, "")
		for {
			if err := json.Unmarshal([]byte(vfctl(cli.ExitOK, "status", step.name, "-o", "json")), &detail); err != nil {
				t.Fatal(err)
			}
			if detail.State == step.state {
				break
			}
			if ctx.Err() != nil {
				t.Fatalf("%s from the web: %s is still %s", step.action, step.name, detail.State)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}

	// 4. start, stop and delete, for both types.
	for _, name := range []string{ctr, vm} {
		vfctl(cli.ExitOK, "stop", name, "--timeout", "2s")
		vfctl(cli.ExitOK, "start", name)
		vfctl(cli.ExitOK, "delete", name, "--yes")
		vfctl(cli.ExitNotFound, "status", name)
	}

	// 6. Nothing that existed has changed.
	if after := snapshot(); after != before {
		t.Error("an existing instance was modified")
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// browse opens a session, as the web interface does, and returns a function
// that calls the API with its cookie.
func browse(t *testing.T, address, stateDir string) func(method, path, body string) string {
	t.Helper()
	token, err := os.ReadFile(filepath.Join(stateDir, "admin.token"))
	if err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	call := func(method, path, body string) string {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, "https://"+address+"/api/v1"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		resp, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		answer, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode >= http.StatusMultipleChoices {
			t.Fatalf("%s %s: %s %s %v", method, path, resp.Status, answer, err)
		}
		return string(answer)
	}
	call("POST", "/session", fmt.Sprintf(`{"token":%q}`, strings.TrimSpace(string(token))))
	return call
}

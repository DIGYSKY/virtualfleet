package inside

import (
	"bufio"
	"io"
	"net"
	"os/exec"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestScript(t *testing.T) {
	both := Script([]instance.Kind{instance.VM, instance.Container})
	for _, want := range []string{`kinds="ctr vm"`, "door ctr 7443 ", "door vm 7444 ", "door net 7445 "} {
		if !strings.Contains(both, want) {
			t.Errorf("the script has no %q", want)
		}
	}
	if one := Script([]instance.Kind{instance.Container}); !strings.Contains(one, `kinds="ctr"`) {
		t.Error("a VM that runs containers needs nothing else")
	}
	if strings.Contains(both, "@KINDS@") || strings.Contains(both, "@CTR@") || strings.Contains(both, "@VM@") {
		t.Error("something was not filled in")
	}
	cmd := exec.Command("sh", "-n")
	cmd.Stdin = strings.NewReader(both)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("not a shell script: %v %s", err, out)
	}
}

// The program of the door runs here over TCP: this machine may have no vsock.
func TestCross(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 here")
	}
	_, program, _ := strings.Cut(Script(nil), "<<'EOF'\n")
	program, _, _ = strings.Cut(program, "\nEOF\n")
	program, _, _ = strings.Cut(program, "\nplaces = ")
	cmd := exec.Command(python, "-I", "-c", program+`
places = threading.BoundedSemaphore(4)
door = socket.create_server(("127.0.0.1", 0))
print(door.getsockname()[1], flush=True)
while True:
    threading.Thread(target=join, args=(door.accept()[0], sys.argv[1:]), daemon=True).start()
`) //nolint:gosec // our own program
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	port, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	dial := func() net.Conn {
		conn, err := net.Dial("tcp", "127.0.0.1:"+strings.TrimSpace(port)) //nolint:noctx // it answers at once
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}

	server, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // idem
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	go func() {
		conn, err := server.Accept()
		if err != nil {
			return
		}
		_, _ = io.WriteString(conn, "first ") // before anything is asked
		_, _ = io.Copy(conn, conn)
		_ = conn.Close()
	}()
	conn := dial()
	if err := Cross(conn, server.Addr().String()); err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(conn, "hello")
	_ = conn.(*net.TCPConn).CloseWrite()
	if got, err := io.ReadAll(conn); err != nil || string(got) != "first hello" {
		t.Errorf("got %q %v", got, err)
	}
	for address, want := range map[string]string{"127.0.0.1:1": "refused", "somewhere:80": "somewhere"} {
		if err := Cross(dial(), address); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", address, err)
		}
	}
}

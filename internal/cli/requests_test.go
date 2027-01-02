package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// agentToken keeps the token of an agent in a file, as its owner would.
func (h *host) agentToken(name, settings string) string {
	h.t.Helper()
	code, secret, stderr := h.run("", "add token "+name+" agent=yes "+settings)
	if code != ExitOK || !strings.Contains(stderr, "vfctl mcp") {
		h.t.Fatalf("exit %d: %s", code, stderr)
	}
	path := filepath.Join(h.t.TempDir(), name)
	if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
		h.t.Fatal(err)
	}
	return path
}

var requestID = regexp.MustCompile(`the request (\w+) waits`)

func TestAgentsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	file := h.agentToken("claude", "role=admin ask-to-deploy=yes")
	if out := h.ok("list token"); !regexp.MustCompile(`claude +admin +an agent, which asks to deploy`).MatchString(out) {
		t.Errorf("tokens = %s", out)
	}
	if code, _, _ := h.run("", "add token x agent=maybe"); code != ExitUsage {
		t.Errorf("a wrong setting: exit %d", code)
	}
	if out := h.ok("requests"); out != "No agent waits for an answer.\n" {
		t.Errorf("says %q", out)
	}
	h.agentToken("careful", "role=operator ask-to-operate=yes")
	if out := h.ok("list token"); !regexp.MustCompile(`careful +operator +an agent, which asks to operate`).MatchString(out) {
		t.Errorf("tokens = %s", out)
	}
	secret, err := os.ReadFile(file) //nolint:gosec // our own file
	if err != nil {
		t.Fatal(err)
	}
	// The agent on the node itself, where the socket gives every right without a token.
	as := func(line string, want int) string {
		t.Helper()
		t.Setenv(tokenVariable, string(secret))
		code, _, stderr := h.run("", line)
		if code != want {
			t.Fatalf("vfctl %s: exit %d, want %d: %s", line, code, want, stderr)
		}
		t.Setenv(tokenVariable, "")
		return stderr
	}
	as("stop web", ExitOK)
	as("add account eve", ExitForbidden)
	waits := func() string {
		t.Helper()
		stderr := as("delete web --yes", ExitWaits)
		found := requestID.FindStringSubmatch(stderr)
		if found == nil {
			t.Fatalf("says %q", stderr)
		}
		return found[1]
	}
	id := waits()
	as("accept "+id+" --yes", ExitForbidden)
	if out := h.ok("requests"); !regexp.MustCompile(id + ` +claude .* waiting +`).MatchString(out) {
		t.Errorf("requests = %s", out)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		out := h.ok("list alert")
		if strings.Contains(out, "vfctl requests "+id) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("alerts = %s", out)
		}
	}
	if out := h.ok("requests " + id); !strings.Contains(out, "Exact request: DELETE /instances/web") || !strings.Contains(out, "The agent claude") {
		t.Errorf("request = %s", out)
	}
	if code, _, stderr := h.run("n\n", "accept "+id); code != ExitError || !strings.Contains(stderr, "the request still waits") {
		t.Errorf("no: exit %d, %s", code, stderr)
	}
	h.ok("refuse " + id + " --reason later")
	if out := h.ok("requests --all"); !regexp.MustCompile(id + `.* refused`).MatchString(out) {
		t.Errorf("requests = %s", out)
	}
	if code, _, _ := h.run("", "accept "+id+" --yes"); code != ExitError {
		t.Errorf("a refused one: exit %d", code)
	}
	id = waits()
	h.ok("delete web --yes") // another one takes its name
	h.ok("add ctr web image=x")
	if code, _, stderr := h.run("", "accept "+id+" --yes"); code != ExitError || !strings.Contains(stderr, "ask again") {
		t.Errorf("outdated: exit %d, %s", code, stderr)
	}
	id = waits()
	if code, out, stderr := h.run("y\n", "accept "+id); code != ExitOK || !strings.Contains(out, "accepted, the operation") || !strings.Contains(stderr, "DELETE /instances/web") {
		t.Errorf("yes: exit %d, %s%s", code, out, stderr)
	}
	if out := h.ok("audit --actor claude"); !strings.Contains(out, "agent claude") {
		t.Errorf("audit = %s", out)
	}
}

func TestProtocolForAgents(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=x")
	file := h.agentToken("claude", "role=admin")
	in, toServer := io.Pipe()
	fromServer, out := io.Pipe()
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- Execute(t.Context(), []string{"mcp", "--socket", h.socket, "--token-file", file}, in, out, &stderr)
	}()
	client, err := sdk.NewClient(&sdk.Implementation{Name: "test"}, nil).Connect(t.Context(), &sdk.IOTransport{Reader: fromServer, Writer: toServer}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for tool, want := range map[string]string{"list_instances": `"name":"web"`, "find_operations": "deleteInstance", "list_approvals": `"items":[]`} {
		result, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: tool})
		if err != nil || result.IsError {
			t.Fatalf("%s: %v %+v", tool, err, result)
		}
		if text := result.Content[0].(*sdk.TextContent).Text; !strings.Contains(text, want) {
			t.Errorf("%s = %.300s", tool, text)
		}
	}
	result, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: "call_operation", Arguments: map[string]any{
		"operation": "deleteInstance", "parameters": map[string]any{"name": "web"},
	}})
	if err != nil || result.IsError || !strings.Contains(result.Content[0].(*sdk.TextContent).Text, "Nothing was done yet") {
		t.Errorf("%v %+v", err, result)
	}
	_ = client.Close()
	if code := <-done; code != ExitOK || stderr.Len() > 0 {
		t.Errorf("exit %d: %s", code, stderr.String())
	}
}

func TestProtocolNeedsAnAgent(t *testing.T) {
	h := newHost(t)
	dir := t.TempDir()
	write := func(name, content string, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for line, want := range map[string]string{
		"mcp": "takes you for",
		"mcp --token-file " + write("open", "vf_x", 0o644):  "chmod 600",
		"mcp --token-file " + write("empty", " \n", 0o600):  "holds no token",
		"mcp --token-file " + filepath.Join(dir, "none"):    "does not exist",
		"mcp --token-file " + write("wrong", "vf_x", 0o600): "token",
	} {
		if code, _, stderr := h.run("", line); code == ExitOK || !strings.Contains(stderr, want) {
			t.Errorf("vfctl %s: exit %d, %s", line, code, stderr)
		}
	}
}

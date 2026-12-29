package sharing

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

func TestRangeAndSystem(t *testing.T) {
	for n, want := range map[int]string{0: "0", 1: "1-5", 5: "1-5", 6: "6-20", 20: "6-20", 21: "20+", 4000: "20+"} {
		if got := Range(n); got != want {
			t.Errorf("Range(%d) = %s, want %s", n, got, want)
		}
	}
	for _, c := range [][3]string{
		{"debian", "13", "debian 13"},
		{"ubuntu", "24.04", "ubuntu 24.04"},
		{"arch", "", "arch"},
		{"dora-os", "1", "other"},
		{"debian", "13 for dora", "debian"},
		{"", "", "other"},
	} {
		if got := System(c[0], c[1]); got != c[2] {
			t.Errorf("System(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// What leaves is exactly this list: a field that is added must be agreed to again.
func TestStatsHoldNothingElse(t *testing.T) {
	data, err := json.Marshal(Stats{Format: StatsFormat, Features: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"format":1,"version":"","system":"","architecture":"","vms":"","containers":"","apps":"","features":[],"first":false}`
	if string(data) != want {
		t.Errorf("the statistics changed: raise StatsFormat, and tell it in the interface and on the site\n%s", data)
	}
	data, _ = json.Marshal(Problem{Format: ProblemFormat, Where: []string{}})
	if want := `{"format":1,"version":"","system":"","architecture":"","kind":"","where":[]}`; string(data) != want {
		t.Errorf("the problems changed: raise ProblemFormat, and tell it in the interface and on the site\n%s", data)
	}
}

func TestSend(t *testing.T) {
	var path, body string
	status := http.StatusOK
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(data)
		if status == http.StatusFound {
			w.Header().Set("Location", "http://example.org/")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"installations":128}`)
	}))
	defer site.Close()
	n, err := SendStats(t.Context(), site.URL, Stats{Format: 1, Node: Node{Version: "1.2.0"}})
	if err != nil || n != 128 || path != "/api/statistiques" || !strings.Contains(body, `"version":"1.2.0"`) {
		t.Errorf("stats: %d %v %s %s", n, err, path, body)
	}
	for _, status = range []int{http.StatusTooManyRequests, http.StatusFound} {
		if err := SendProblem(t.Context(), site.URL, Problem{}); err == nil || path != "/api/erreurs" {
			t.Errorf("status %d: %v on %s", status, err, path)
		}
	}
	site.Close()
	if err := SendReport(t.Context(), site.URL, Report{}); err == nil || strings.Contains(err.Error(), "/api/") {
		t.Errorf("a site that is off: %v", err)
	}
}

func TestReadCrash(t *testing.T) {
	const crash = `panic: open /srv/dora/secret.txt: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x1]

goroutine 7 [running]:
github.com/DIGYSKY/virtualfleet/internal/core.(*Service).Groups(0x0, {0x1, "dora"})
	github.com/DIGYSKY/virtualfleet/internal/core/groups.go:120 +0x1d
net/http.HandlerFunc.ServeHTTP(...)
	net/http/server.go:2220
internal/poll.(*FD).Read(...)
	/usr/lib/go/src/internal/poll/fd_unix.go:165 +0x27a
main.main()
	/home/dora/my code/Core/cmd/vfctl/main.go:14 +0x2

goroutine 8 [select]:
github.com/DIGYSKY/virtualfleet/internal/core.load()
	github.com/DIGYSKY/virtualfleet/internal/core/load.go:9 +0x1d
`
	kind, where, crashed := ReadCrash("some words before\n" + crash)
	if !crashed || kind != "nil-pointer" || !slices.Equal(where, []string{"internal/core/groups.go:120", "cmd/vfctl/main.go:14"}) {
		t.Errorf("crash: %s %q %v", kind, where, crashed)
	}
	if kind, _, crashed := ReadCrash("fatal error: concurrent map writes\n\ngoroutine 1 [running]:\n"); !crashed || kind != "concurrent-map" {
		t.Errorf("fatal error: %s %v", kind, crashed)
	}
	if kind, _, _ := ReadCrash("panic: the disk of dora is full\n\ngoroutine 1 [running]:\n"); kind != KindOther {
		t.Errorf("a message of ours: %s", kind)
	}
	for _, text := range []string{"", "SIGQUIT: quit\nPC=0x1\n\ngoroutine 1 [running]:\n"} {
		if _, _, crashed := ReadCrash(text); crashed {
			t.Errorf("%q is not a crash", text)
		}
	}
}

// A real crash of a real program: the form of what Go writes may change with its version.
func TestRealCrash(t *testing.T) {
	const asked = "VF_TEST_CRASH"
	if path := os.Getenv(asked); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { var none *Report; close(done); println(none.Message) }()
		select {}
	}
	path := t.TempDir() + "/crash.txt"
	cmd := exec.Command(os.Args[0], "-test.run=TestRealCrash")
	cmd.Env = append(os.Environ(), asked+"="+path)
	if err := cmd.Run(); err == nil {
		t.Fatal("it did not crash")
	}
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	kind, where, crashed := ReadCrash(string(text))
	if !crashed || kind != "nil-pointer" || len(where) == 0 || !strings.HasPrefix(where[0], "internal/sharing/sharing_test.go:") {
		t.Errorf("%s %q %v from\n%s", kind, where, crashed, text)
	}
}

func TestMask(t *testing.T) {
	names := []string{"web", "web-dora", "db", "maison"}
	for text, want := range map[string]string{
		"web-dora stops web, not website":                                    "<name-1> stops <name-3>, not website",
		"maison/web":                                                         "<name-2>/<name-3>",
		"dial tcp 192.168.1.10:443: refused":                                 "dial tcp <ip>:443: refused",
		"dial tcp [2001:db8::10]:443: refused":                               "dial tcp [<ip>]:443: refused",
		"listens on 127.0.0.1:7443 at 12:30:45":                              "listens on 127.0.0.1:7443 at 12:30:45",
		"write to dora@exemple.fr":                                           "write to <email>",
		"cannot resolve nas.exemple.fr or box.lan":                           "cannot resolve <domain> or <domain>",
		"apt.virtualfleet.fr, internal/core/x.go:12, state.db":               "apt.virtualfleet.fr, internal/core/x.go:12, state.db",
		"GET https://dora:pw@exemple.fr/a?token=1":                           "GET https://<address>",
		`{"msg":"x","DB_PASSWORD":"hunter2","n":1}`:                          `{"msg":"x","DB_PASSWORD":"<secret>","n":1}`,
		"POSTGRES_PASSWORD=hunter2 ok":                                       "POSTGRES_PASSWORD=<secret> ok",
		"Authorization: Bearer abc.def-ghi":                                  "Authorization: Bearer <secret>",
		"id 4f3c2a1b9d8e7f6a5b4c3d2e1f00":                                    "id <secret>",
		"mac 52:54:00:ab:cd:ef in /home/dora/x":                              "mac <mac> in /home/<name>/x",
		"-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\nafter": "<key>\nafter",
	} {
		if got := Mask(text, names); got != want {
			t.Errorf("Mask(%q)\n got %q\nwant %q", text, got, want)
		}
	}
}

func TestJournal(t *testing.T) {
	var j Journal
	for i := range journalLines + 5 {
		_, _ = j.Write([]byte(strings.Repeat("é", i*10) + "\n"))
	}
	lines := j.Lines()
	if len(lines) != journalLines || lines[0] != strings.Repeat("é", 50) || len(lines[journalLines-1]) > journalLine+4 {
		t.Errorf("%d lines, the first %q", len(lines), lines[0])
	}
}

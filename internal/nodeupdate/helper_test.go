package nodeupdate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

// machine is a node with dpkg, apt and a server.
type machine struct {
	t *testing.T

	mu       sync.Mutex
	version  string // of the package
	want     string // install, or hold
	whole    bool
	running  string // the version of the server, empty when it does not answer
	process  int
	commands []string
	free     uint64

	sound     map[string]func(m *machine) // what a version does when it starts
	fail      map[string]error            // by the beginning of a command
	tampered  bool
	published []string
	installs  func(m *machine, version string) error
}

func newMachine(t *testing.T) (*machine, *Helper) {
	m := &machine{
		t: t, version: "1.3.0", want: "install", whole: true, running: "1.3.0", process: 100, free: 2 << 30,
		sound: map[string]func(*machine){}, fail: map[string]error{}, published: []string{"1.3.0", "1.3.1"},
	}
	h := NewHelper(slog.New(slog.DiscardHandler))
	h.Dir, h.Version = t.TempDir(), "1.3.0"
	h.Node = Node{Run: m.run, Probe: m.probe, Room: func(string) (uint64, error) { return m.free, nil }, Quiet: func(context.Context) error { return nil }, Program: os.Args[0]}
	return m, h
}

func content(version string) string { return "the package of " + version }

func (m *machine) probe(context.Context) (Answering, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running == "" {
		return Answering{}, errors.New("connection refused")
	}
	return Answering{Version: m.running, Process: m.process}, nil
}

// start is what the installation of a package does to the server. The caller holds mu.
func (m *machine) start(version string) {
	m.running, m.process = version, m.process+1
	if f := m.sound[version]; f != nil {
		f(m)
	}
}

func silent(m *machine) { m.running = "" }

func (m *machine) run(ctx context.Context, dir, name string, args ...string) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// Without the options, which another test reads.
	var words []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--option" {
			i++
			continue
		}
		words = append(words, args[i])
	}
	line := name + " " + strings.Join(words, " ")
	m.commands = append(m.commands, line)
	for start, err := range m.fail {
		if strings.HasPrefix(line, start) {
			return "", err
		}
	}
	last := words[len(words)-1]
	of := func() string {
		_, version, _ := strings.Cut(filepath.Base(last), "_")
		version, _, _ = strings.Cut(version, "_")
		return version
	}
	switch {
	case name == "dpkg-query":
		status := "installed"
		if !m.whole {
			status = "half-configured"
		}
		return fmt.Sprintf("%s %s ok amd64 %s\n", m.want, status, m.version), nil
	case name == "apt-cache":
		_, version, _ := strings.Cut(last, "=")
		if !slices.Contains(m.published, version) {
			return "", errors.New("No packages found")
		}
		return fmt.Sprintf("Package: virtualfleet\nVersion: %s\nArchitecture: amd64\nDescription: many\n words: here\nSize: %d\nSHA256: %x\n\n", version, len(content(version)), sha256.Sum256([]byte(content(version)))), nil
	case strings.HasPrefix(line, "apt-get download"):
		for _, word := range words[1:] {
			_, version, _ := strings.Cut(word, "=")
			text := content(version)
			if m.tampered {
				text = strings.ToUpper(text)
			}
			if err := os.WriteFile(filepath.Join(dir, deb(version, "amd64")), []byte(text), 0o600); err != nil {
				m.t.Error(err)
			}
		}
	case name == "dpkg-deb":
		data, err := os.ReadFile(words[1])
		version := strings.TrimPrefix(string(data), "the package of ")
		return fmt.Sprintf("Package: virtualfleet\nVersion: %s\nArchitecture: amd64\n", version), err
	case strings.HasPrefix(line, "apt-get install") && !slices.Contains(words, "--simulate"), strings.HasPrefix(line, "dpkg --install"):
		if _, err := os.Stat(last); err != nil {
			m.t.Error("this package is not there:", err)
		}
		if m.installs != nil {
			if err := m.installs(m, of()); err != nil {
				return "", err
			}
		}
		m.version, m.whole = of(), true
		m.start(of())
	case strings.HasPrefix(line, "systemctl restart"):
		m.start(m.version)
	}
	return "", nil
}

func (m *machine) ran(start string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, line := range m.commands {
		if strings.HasPrefix(line, start) {
			n++
		}
	}
	return n
}

// update runs an update to its end.
func update(t *testing.T, h *Helper) Attempt {
	t.Helper()
	if a := h.Handle(t.Context(), Order{Version: "1.3.1"}); a.Error != "" {
		t.Fatal(a.Error)
	}
	h.busy.Wait()
	return ended(t, h)
}

func ended(t *testing.T, h *Helper) Attempt {
	t.Helper()
	s, err := Read(filepath.Join(h.Dir, "socket"), h.Dir)
	if err != nil || s.Attempt == nil {
		t.Fatalf("state = %+v %v", s, err)
	}
	a := *s.Attempt
	if a.From != "1.3.0" || a.To != "1.3.1" || a.Phase.Going() || a.Ended.IsZero() || a.Active() || a.Lost() {
		t.Errorf("attempt = %+v", a)
	}
	if h.pending() {
		t.Error("the copy of the program stays")
	}
	_, err = os.Stat(h.path(packagesDir))
	if kept := err == nil; kept != (a.Phase == Broken) {
		t.Errorf("phase %s, packages kept: %t", a.Phase, kept)
	}
	return a
}

func TestUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, h := newMachine(t)
		var during Attempt
		m.installs = func(*machine, string) error {
			a, err := h.last()
			if err != nil || !h.pending() {
				t.Error("nothing says how to recover", err)
			}
			during = *a
			return nil
		}
		started := time.Now()
		if a := update(t, h); a.Phase != Done || a.Cause != "" || a.Message != "" {
			t.Errorf("attempt = %+v", a)
		}
		if during.Phase != Installing || !during.Active() {
			t.Errorf("during the installation = %+v", during)
		}
		if took := time.Since(started); took < h.Steady || took > time.Minute {
			t.Errorf("it took %s", took)
		}
		if m.version != "1.3.1" || m.running != "1.3.1" {
			t.Errorf("node = %+v", m)
		}
	})
}

func TestUpdatesThatGoBack(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(m *machine)
		cause   Cause
		took    time.Duration // at least
	}{
		"never answers": {func(m *machine) { m.sound["1.3.1"] = silent }, Silent, Patience},
		"starts again and again": {func(m *machine) {
			m.sound["1.3.1"] = func(m *machine) {
				go func() {
					for {
						time.Sleep(5 * time.Second)
						m.mu.Lock()
						if m.version != "1.3.1" {
							m.mu.Unlock()
							return
						}
						m.process++
						m.mu.Unlock()
					}
				}()
			}
		}, Silent, Patience},
		"half installed": {func(m *machine) {
			m.installs = func(m *machine, version string) error {
				if version == "1.3.0" {
					return nil
				}
				m.version, m.whole, m.running = version, false, ""
				return errors.New("no space left")
			}
		}, NoInstall, 0},
		"apt refuses to go back at first": {func(m *machine) {
			m.sound["1.3.1"] = silent
			m.fail["apt-get install --yes --no-remove --no-install-recommends --allow-downgrades"] = errors.New("held broken packages")
		}, Silent, Patience},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m, h := newMachine(t)
				c.prepare(m)
				started := time.Now()
				a := update(t, h)
				if a.Phase != Returned || a.Cause != c.cause || a.Message == "" {
					t.Errorf("attempt = %+v", a)
				}
				if took := time.Since(started); took < c.took || took > c.took+time.Minute {
					t.Errorf("it took %s", took)
				}
				if m.version != "1.3.0" || !m.whole || m.running != "1.3.0" {
					t.Errorf("node = %s %t %s", m.version, m.whole, m.running)
				}
			})
		})
	}
}

func TestUpdateThatBreaksEverything(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, h := newMachine(t)
		m.sound["1.3.1"], m.sound["1.3.0"] = silent, silent
		if a := update(t, h); a.Phase != Broken || a.Cause != Silent || !strings.Contains(a.Message, "1.3.0 does not come back") {
			t.Errorf("attempt = %+v", a)
		}
	})
}

func TestUpdatesThatChangeNothing(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(m *machine)
		cause   Cause
		message string
	}{
		"offline":               {func(m *machine) { m.fail["apt-get update"] = errors.New("cannot resolve the name") }, NoDownload, "cannot resolve"},
		"not the published one": {func(m *machine) { m.tampered = true }, NoDownload, "not the one that the repository announces"},
		"no way back":           {func(m *machine) { m.published = []string{"1.3.1"} }, NoDownload, "does not have the version 1.3.0"},
		"apt would not do it": {func(m *machine) {
			m.fail["apt-get install --yes --no-remove --no-install-recommends --simulate"] = errors.New("unmet dependencies")
		}, Unready, "unmet"},
		"apt has a problem then": {func(m *machine) {
			m.installs = func(*machine, string) error { return errors.New("could not get lock") }
		}, NoInstall, "could not get lock"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m, h := newMachine(t)
				c.prepare(m)
				if a := update(t, h); a.Phase != Failed || a.Cause != c.cause || !strings.Contains(a.Message, c.message) {
					t.Errorf("attempt = %+v", a)
				}
				if m.version != "1.3.0" || m.running != "1.3.0" || m.process != 100 {
					t.Errorf("node = %+v", m)
				}
			})
		})
	}
}

func TestInstallationThatOnlyComplains(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, h := newMachine(t)
		m.installs = func(m *machine, version string) error {
			m.version = version
			m.start(version)
			return errors.New("a hook failed")
		}
		if a := update(t, h); a.Phase != Done || m.version != "1.3.1" {
			t.Errorf("attempt = %+v", a)
		}
	})
}

// The policy of a node may forbid the packages to start anything.
func TestServerThatThePackageDoesNotRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, h := newMachine(t)
		m.installs = func(m *machine, version string) error {
			first := m.version == "1.3.0"
			m.version = version
			if first {
				return errors.New("a hook failed") // the old server still answers
			}
			return nil
		}
		if a := update(t, h); a.Phase != Done || m.running != "1.3.1" || m.ran("systemctl restart --no-block virtualfleet.service") != 1 {
			t.Errorf("attempt = %+v, server %s", a, m.running)
		}
	})
}

func TestOrdersThatAreRefused(t *testing.T) {
	for name, c := range map[string]struct {
		version string
		prepare func(m *machine, h *Helper)
		message string
	}{
		"older":          {"1.2.0", nil, "not newer"},
		"same":           {"1.3.0", nil, "not newer"},
		"an option":      {"--allow-downgrades", nil, "unknown order"},
		"a path":         {"../../1.4.0", nil, "unknown order"},
		"a trial":        {"1.4.0-rc.1", nil, "unknown order"},
		"on hold":        {"1.3.1", func(m *machine, _ *Helper) { m.want = "hold" }, "on hold"},
		"half installed": {"1.3.1", func(m *machine, _ *Helper) { m.whole = false }, "half installed"},
		"built by hand":  {"1.3.1", func(_ *machine, h *Helper) { h.Version = "e2a1b3c" }, "not a published one"},
		"a trial runs":   {"1.3.1", func(m *machine, h *Helper) { m.version, h.Version = "1.3.0~rc.1", "1.3.0~rc.1" }, "not a published one"},
		"no room":        {"1.3.1", func(m *machine, _ *Helper) { m.free = 100 << 20 }, "less than 1 GB"},
		"server silent":  {"1.3.1", func(m *machine, _ *Helper) { m.running = "" }, "does not answer"},
		"in progress": {"1.3.1", func(_ *machine, h *Helper) {
			if _, err := h.hold(); err != nil {
				panic(err)
			}
		}, "in progress"},
		"not settled": {"1.3.1", func(_ *machine, h *Helper) { _ = os.WriteFile(h.path(rescueFile), nil, 0o600) }, "not settled"},
	} {
		t.Run(name, func(t *testing.T) {
			m, h := newMachine(t)
			if c.prepare != nil {
				c.prepare(m, h)
			}
			if a := h.Handle(t.Context(), Order{Version: c.version}); !strings.Contains(a.Error, c.message) {
				t.Errorf("answer = %+v", a)
			}
			h.busy.Wait()
			if _, err := os.Stat(h.path(stateFile)); err == nil {
				t.Error("the state of an update that was refused")
			}
			if n := m.ran("apt-get"); n > 0 {
				t.Errorf("%d commands", n)
			}
			if started := m.ran("systemctl start --no-block " + rescueService); (started == 1) != (name == "not settled") {
				t.Errorf("the service that recovers started %d times", started)
			}
		})
	}
}

// Whatever the settings of the node, only the official repository counts.
func TestOnlyOurRepository(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, h := newMachine(t)
		var updates, downloads, installs []string
		run := m.run
		h.Node.Run = func(ctx context.Context, dir, name string, args ...string) (string, error) {
			line := strings.Join(args, " ")
			switch {
			case name == "apt-get" && args[len(args)-1] == "update":
				updates = append(updates, line)
				data, err := os.ReadFile(filepath.Join(h.Dir, "sources/virtualfleet.sources"))
				if text := string(data); err != nil || !strings.Contains(text, "URIs: https://apt.virtualfleet.fr\n") || !strings.Contains(text, "Signed-By: /usr/share/virtualfleet/apt-key.asc\n") {
					t.Errorf("source = %q %v", text, err)
				}
			case name == "apt-cache", strings.Contains(line, " download "):
				downloads = append(downloads, line)
			case name == "apt-get":
				installs = append(installs, line)
			}
			return run(ctx, dir, name, args...)
		}
		update(t, h)
		if len(updates) != 1 || len(downloads) != 3 || len(installs) != 2 {
			t.Fatalf("%q %q %q", updates, downloads, installs)
		}
		for _, line := range append(updates, downloads...) {
			for _, setting := range []string{
				"Dir::Etc::SourceList=/dev/null", "Dir::Etc::SourceParts=" + h.Dir + "/sources", "Acquire::AllowInsecureRepositories=false",
				"Acquire::AllowDowngradeToInsecureRepositories=false", "APT::Get::AllowUnauthenticated=false", "Acquire::https::Verify-Peer=true",
			} {
				if !strings.Contains(line, "--option "+setting) {
					t.Errorf("%s is missing in %q", setting, line)
				}
			}
		}
		for _, line := range installs {
			if !strings.Contains(line, "--no-remove") || !strings.HasSuffix(line, h.Dir+"/packages/virtualfleet_1.3.1_amd64.deb") {
				t.Errorf("install = %q", line)
			}
		}
	})
}

func TestTakeRefusesWhatIsNotAFile(t *testing.T) {
	_, h := newMachine(t)
	for _, dir := range []string{incomingDir, packagesDir} {
		if err := os.Mkdir(h.path(dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(content("1.3.1")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(h.path(incomingDir), deb("1.3.1", "amd64"))); err != nil {
		t.Fatal(err)
	}
	r := record{Version: "1.3.1", Architecture: "amd64", Size: int64(len(content("1.3.1"))), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(content("1.3.1"))))}
	if err := h.take(t.Context(), r); err == nil {
		t.Error("it follows a link")
	}
}

// interrupted leaves what a helper that died in a phase leaves.
func interrupted(t *testing.T, h *Helper, phase Phase) {
	t.Helper()
	now := time.Now().UTC()
	if err := h.tell(Attempt{ID: now.Format(idLayout), From: "1.3.0", To: "1.3.1", Phase: phase, Started: now, Until: now}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Mkdir(h.path(packagesDir), 0o700), os.WriteFile(h.path(rescueFile), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.3.0", "1.3.1"} {
		if err := os.WriteFile(filepath.Join(h.path(packagesDir), deb(version, "amd64")), []byte(content(version)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecover(t *testing.T) {
	for name, c := range map[string]struct {
		phase   Phase
		prepare func(m *machine)
		want    Phase
		cause   Cause
		version string
	}{
		"while it downloaded":       {Downloading, func(*machine) {}, Failed, Interrupted, "1.3.0"},
		"before anything changed":   {Installing, func(*machine) {}, Returned, Interrupted, "1.3.0"},
		"once installed":            {Installing, func(m *machine) { m.version, m.running = "1.3.1", "1.3.1" }, Done, "", "1.3.1"},
		"installed, never answers":  {Installing, func(m *machine) { m.version, m.running, m.sound["1.3.1"] = "1.3.1", "", silent }, Returned, Silent, "1.3.0"},
		"half installed":            {Installing, func(m *machine) { m.version, m.whole, m.running = "1.3.1", false, "" }, Returned, Interrupted, "1.3.0"},
		"while it went back":        {Returning, func(m *machine) { m.version, m.running = "1.3.1", "" }, Returned, "", "1.3.0"},
		"someone installed another": {Installing, func(m *machine) { m.version, m.running = "1.4.0", "1.4.0" }, Broken, Replaced, "1.4.0"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m, h := newMachine(t)
				interrupted(t, h, c.phase)
				c.prepare(m)
				if err := h.Recover(t.Context()); err != nil {
					t.Fatal(err)
				}
				if a := ended(t, h); a.Phase != c.want || a.Cause != c.cause || m.version != c.version || m.running != c.version {
					t.Errorf("attempt = %+v, node %s %s", a, m.version, m.running)
				}
			})
		})
	}
}

func TestRecoverWithNothingToDo(t *testing.T) {
	m, h := newMachine(t)
	if err := h.Recover(t.Context()); err != nil || len(m.commands) > 0 {
		t.Errorf("%v %q", err, m.commands)
	}
	interrupted(t, h, Done)
	if err := h.Recover(t.Context()); err != nil || len(m.commands) > 0 || h.pending() {
		t.Errorf("%v %q", err, m.commands)
	}
}

// Who stops the service in the middle finds the rest done later.
func TestStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, h := newMachine(t)
		m.sound["1.3.1"] = silent
		ctx, stop := context.WithCancel(t.Context())
		if a := h.Handle(ctx, Order{Version: "1.3.1"}); a.Error != "" {
			t.Fatal(a.Error)
		}
		time.Sleep(time.Minute)
		stop()
		h.busy.Wait()
		if a, err := h.last(); err != nil || a.Phase != Installing || !h.pending() {
			t.Fatalf("attempt = %+v %v", a, err)
		}
		if err := h.Recover(t.Context()); err != nil {
			t.Fatal(err)
		}
		if a := ended(t, h); a.Phase != Returned {
			t.Errorf("attempt = %+v", a)
		}
	})
}

func TestServe(t *testing.T) {
	m, h := newMachine(t)
	dir, err := os.MkdirTemp("/tmp", "vf") // the path of a socket is short
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	socket := filepath.Join(dir, "s")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := Read(socket, h.Dir); err != nil || !s.Ready || s.Attempt != nil {
		t.Errorf("state = %+v %v", s, err)
	}
	h.Tick, h.Steady = time.Millisecond, 5*time.Millisecond
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	var mu sync.Mutex
	allowed := false
	go func() {
		done <- h.Serve(ctx, l, func(*net.UnixConn) bool {
			mu.Lock()
			defer mu.Unlock()
			return allowed
		})
	}()
	if a, err := Ask(t.Context(), socket, Order{Version: "1.3.1"}); err == nil {
		t.Errorf("another account = %+v", a)
	}
	mu.Lock()
	allowed = true
	mu.Unlock()
	type more struct {
		Version string `json:"version"`
		Site    string `json:"site"`
	}
	if a, err := roothelper.Ask[Answer](t.Context(), socket, more{"1.3.1", "https://example.com"}); err == nil {
		t.Errorf("an order with more = %+v", a)
	}
	if a, err := Ask(t.Context(), socket, Order{Version: "1.2.9"}); err != nil || !strings.Contains(a.Error, "not newer") {
		t.Errorf("answer = %+v %v", a, err)
	}
	if n := m.ran("apt-get"); n > 0 {
		t.Errorf("%d commands", n)
	}
	if a, err := Ask(t.Context(), socket, Order{Version: "1.3.1"}); err != nil || a.Error != "" {
		t.Errorf("answer = %+v %v", a, err)
	}
	for limit := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if a, _ := h.last(); a != nil && !a.Phase.Going() || time.Now().After(limit) {
			break
		}
	}
	stop()
	if err := <-done; err != nil {
		t.Error(err)
	}
	if a := ended(t, h); a.Phase != Done {
		t.Errorf("attempt = %+v", a)
	}
}

func TestReasonOf(t *testing.T) {
	const output = "Reading package lists...\nW: something\nE: Failed to fetch https://me:sec@ret@proxy.lan/x  403\nE: Some index files failed\ndpkg: error: dpkg frontend lock was locked by another process\n"
	const want = "Failed to fetch https://proxy.lan/x  403 Some index files failed dpkg frontend lock was locked by another process"
	if got := reasonOf(output); got != want {
		t.Errorf("reason = %q", got)
	}
	if got := reasonOf("E: " + strings.Repeat("é", 2*maxMessage)); len([]rune(got)) != maxMessage {
		t.Errorf("%d characters", len([]rune(got)))
	}
}

func TestReadRefusesAStrangeState(t *testing.T) {
	dir := t.TempDir()
	if s, err := Read(filepath.Join(dir, "socket"), dir); err != nil || s.Ready || s.Attempt != nil {
		t.Errorf("state = %+v %v", s, err)
	}
	if err := roothelper.SaveJSON(filepath.Join(dir, stateFile), Attempt{ID: "../../x", From: "1.3.0", To: "1.3.1"}, publicMode); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(filepath.Join(dir, "socket"), dir); err == nil {
		t.Error("it takes any name")
	}
}

func TestPackageVersion(t *testing.T) {
	for version, want := range map[string]string{"v1.3.0": "1.3.0", "v1.3.0-rc.1": "1.3.0~rc.1", "e2a1b3c": "e2a1b3c"} {
		if got := PackageVersion(version); got != want {
			t.Errorf("%s = %s", version, got)
		}
	}
}

// The other repositories of the node may have the same version: what is installed is the
// copy that was checked, even without any network.
func TestInstallsTheCheckedCopies(t *testing.T) {
	h := &Helper{Dir: "/state"}
	args := h.install("1.3.1", "amd64")
	for _, want := range []string{"Dir::Cache=/state/cache", "Dir::Cache::archives=/state/packages", "/state/packages/virtualfleet_1.3.1_amd64.deb", "--no-remove"} {
		if !slices.Contains(args, want) {
			t.Errorf("%s is missing in %q", want, args)
		}
	}
}

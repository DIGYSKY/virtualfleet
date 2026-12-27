package libvirt

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func readRecord(t *testing.T, path string, opts instance.LogOptions) (texts []string, last instance.LogLine) {
	t.Helper()
	r, err := openRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	for line, err := range r.lines(t.Context(), opts) {
		if err != nil {
			t.Fatal(err)
		}
		texts, last = append(texts, line.Text), line
	}
	return texts, last
}

func TestSerialLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vm.serial")
	if got, _ := readRecord(t, path, instance.LogOptions{Tail: 10}); got != nil {
		t.Errorf("before the first start: %q", got)
	}
	// The oldest file has the highest number, and a line may span two of them.
	write(t, path+".1", "one\r\ntwo\r\nth")
	write(t, path+".0", "ree\r\n\r\n")
	write(t, path, "five\r\n\xffsix\r\nlogin: ")
	all := []string{"one", "two", "three", "", "five", "\uFFFDsix", "login: "}
	if got, _ := readRecord(t, path, instance.LogOptions{Tail: instance.AllLines}); !slices.Equal(got, all) {
		t.Errorf("everything: %q", got)
	}
	for n := 1; n < 6; n++ {
		if got, _ := readRecord(t, path, instance.LogOptions{Tail: n}); !slices.Equal(got, all[len(all)-1-n:]) {
			t.Errorf("the last %d: %q", n, got)
		}
	}
	if got, last := readRecord(t, path, instance.LogOptions{Tail: 1, Position: 6}); !slices.Equal(got, all[5:]) || last.Position != 19 {
		t.Errorf("after a position: %q, %+v", got, last)
	}
	if got, _ := readRecord(t, path, instance.LogOptions{Tail: 1, Position: 4000}); !slices.Equal(got, all[4:]) {
		t.Errorf("after a position of another file: %q", got)
	}

	long := filepath.Join(t.TempDir(), "long")
	write(t, long, strings.Repeat("x", 3*maxLogLine)+"\nend\n")
	if got, _ := readRecord(t, long, instance.LogOptions{Tail: 5}); len(got) != 2 || len(got[0]) != maxLogLine || got[1] != "end" {
		t.Errorf("a long line: %d lines", len(got))
	}
}

func TestSerialLogAsItComes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vm.serial")
	r, err := openRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	got := make(chan string, 100)
	go func() {
		defer close(got)
		for line, err := range r.lines(ctx, instance.LogOptions{Tail: 10, Follow: true}) {
			if err != nil {
				got <- err.Error()
				return
			}
			got <- line.Text
		}
	}()
	expect := func(want string) {
		t.Helper()
		if text, ok := <-got; text != want || !ok {
			t.Fatalf("got %q, want %q", text, want)
		}
	}
	write(t, path, "first\r\nsec")
	expect("first")
	write(t, path, "ond\n")
	expect("second")
	// libvirt renames a full file.
	write(t, path, "third\nfou")
	if err := os.Rename(path, path+".0"); err != nil {
		t.Fatal(err)
	}
	write(t, path, "rth\n")
	expect("third")
	expect("fourth")
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * recordPoll)
	write(t, path, "fifth\n")
	expect("fifth")
	cancel()
	if text, ok := <-got; ok {
		t.Errorf("after the end: %q", text)
	}
}

func TestRecordTheSerialConsole(t *testing.T) {
	const id, other = "0d7c8a3e-3f5b-4a38-9a6d-0d8d9b0f7a11", "1d7c8a3e-3f5b-4a38-9a6d-0d8d9b0f7a11"
	parse := func(devices string) *libvirtxml.Domain {
		t.Helper()
		domain := &libvirtxml.Domain{}
		if err := domain.Unmarshal("<domain type='kvm'><name>web</name><devices>" + devices + "</devices></domain>"); err != nil {
			t.Fatal(err)
		}
		return domain
	}
	const both = "<serial type='pty'>%s<target port='0'/></serial><console type='pty'>%s<target type='serial' port='0'/></console>"
	domain := parse(fmt.Sprintf(both, "", ""))
	if _, err := recordIn(domain); err == nil || !strings.Contains(err.Error(), "not recorded yet") {
		t.Errorf("before: %v", err)
	}
	if !record(domain, id) || record(domain, id) {
		t.Error("it must change once")
	}
	text, err := domain.Marshal()
	if err != nil || strings.Count(text, recordOf(id)) != 2 || strings.Count(text, `append="on"`) != 2 {
		t.Errorf("domain = %s %v", text, err)
	}
	if path, err := recordIn(domain); err != nil || path != recordOf(id) {
		t.Errorf("path = %q %v", path, err)
	}
	if !record(domain, other) { // a copy
		t.Error("a copy writes in the file of its source")
	}

	theirs := parse(fmt.Sprintf(both, "<log file='/srv/web.log' append='off'/>", "<log file='/srv/web.log' append='off'/>"))
	if record(theirs, id) {
		t.Error("the file that someone chose is replaced")
	}
	if path, err := recordIn(theirs); err != nil || path != "/srv/web.log" {
		t.Errorf("path = %q %v", path, err)
	}
	none := parse("<console type='pty'><target type='virtio' port='0'/></console>")
	if _, err := recordIn(none); record(none, id) || err == nil || !strings.Contains(err.Error(), "no serial console") {
		t.Errorf("without a serial console: %v", err)
	}
}

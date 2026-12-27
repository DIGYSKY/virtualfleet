package docker

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const stamp = "2026-12-22T12:00:00.00000000"

// message is what Docker sends for one write of a program without a terminal.
func message(source byte, text string) string {
	head := make([]byte, frameStart)
	head[0] = source
	binary.BigEndian.PutUint32(head[4:], uint32(len(text))) //nolint:gosec // short
	return string(head) + text
}

func readAll(next func() (instance.LogLine, error)) (out []string, err error) {
	for {
		line, err := next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out = append(out, fmt.Sprintf("%d %s %s", line.Time.Nanosecond(), line.Source, line.Text))
	}
}

func TestMessages(t *testing.T) {
	got, err := readAll(messages(strings.NewReader(
		message(1, stamp+"1Z hello world\n") +
			message(1, stamp+"2Z cut in ") + message(2, stamp+"3Z oops\n") + message(1, stamp+"4Z two\n") +
			message(1, stamp+"5Z \n") + message(2, stamp+"6Z no end"))))
	want := "1 stdout hello world|3 stderr oops|2 stdout cut in two|5 stdout |6 stderr no end"
	if err != nil || strings.Join(got, "|") != want {
		t.Errorf("got %q %v, want %q", strings.Join(got, "|"), err, want)
	}

	long := strings.Repeat("a", maxLine)
	next := messages(strings.NewReader(message(1, stamp+"1Z "+long) + message(1, stamp+"1Z "+long+"\n")))
	if line, err := next(); err != nil || len(line.Text) != maxLine {
		t.Errorf("a long line has %d bytes, %v", len(line.Text), err)
	}
	if _, err := readAll(messages(strings.NewReader(message(3, "disk failure")))); err == nil || !strings.Contains(err.Error(), "disk failure") {
		t.Errorf("a failure of the engine gives %v", err)
	}
	if _, err := readAll(messages(strings.NewReader("\x01\x00\x00\x00\xff\xff\xff\xff"))); err == nil {
		t.Error("a message of 4 GB was accepted")
	}
}

func TestLinesOfATerminal(t *testing.T) {
	got, err := readAll(lines(strings.NewReader(stamp + "1Z one\r\n" + stamp + "2Z " + strings.Repeat("a", 3*maxLine) + "\r\n" + stamp + "3Z three")))
	if err != nil || len(got) != 3 || got[0] != "1 stdout one" || got[2] != "3 stdout three" {
		t.Errorf("got %d lines, %.80q %v", len(got), got, err)
	}
}

func TestLogs(t *testing.T) {
	var query string
	refusal := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Api-Version", "1.52")
		switch {
		case !strings.HasSuffix(r.URL.Path, "/logs"):
			_, _ = fmt.Fprint(w, `{"Id":"c1","Config":{}}`)
		case refusal != "":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = fmt.Fprintf(w, `{"message":%q}`, refusal)
		default:
			query = r.URL.RawQuery
			_, _ = fmt.Fprint(w, message(1, stamp+"1Z one\n")+message(1, stamp+"2Z two\n"))
		}
	}))
	t.Cleanup(srv.Close)
	d, err := New("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	read := func(opts instance.LogOptions) string {
		t.Helper()
		seq, err := d.Logs(t.Context(), "c1", opts)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for line, err := range seq {
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, line.Text)
		}
		return strings.Join(out, " ")
	}
	if got := read(instance.LogOptions{Tail: 10}); got != "one two" || !strings.Contains(query, "tail=10") || strings.Contains(query, "follow") {
		t.Errorf("got %q with %s", got, query)
	}
	after := time.Date(2026, 12, 22, 12, 0, 0, 1, time.UTC)
	got := read(instance.LogOptions{Tail: 10, After: after, Follow: true})
	if got != "two" || strings.Contains(query, "tail=") || !strings.Contains(query, "follow=1") || !strings.Contains(query, "since=1797940800.000000001") {
		t.Errorf("after the first line: %q with %s", got, query)
	}
	if got := read(instance.LogOptions{Tail: instance.AllLines}); got != "one two" || strings.Contains(query, "tail=-") {
		t.Errorf("everything: %q with %s", got, query)
	}
	refusal = "configured logging driver does not support reading"
	if _, err := d.Logs(t.Context(), "c1", instance.LogOptions{Tail: 1}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("without kept logs: %v", err)
	}
}

package dns

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	timeout   = 30 * time.Second
	maxAnswer = 4 << 20 // bytes
	maxQuoted = 300     // characters of what a provider says
)

// caller sends requests to the API of a provider, whose name is in the messages.
type caller struct {
	name   string
	server string // what the paths come after
	http   *http.Client
	// explain turns an answer that is not a success into an error.
	explain func(*http.Response, io.Reader) error
}

func newCaller(name, server string, explain func(*http.Response, io.Reader) error) caller {
	return caller{name: name, server: server, explain: explain, http: &http.Client{
		Timeout: timeout,
		// The keys must not follow to another server.
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New(name + " redirects to another address") },
	}}
}

// send reads the answer in into, unless it is nil. sign adds the keys.
func (c caller) send(ctx context.Context, method, path string, data []byte, into any, sign func(*http.Request)) error {
	req, err := http.NewRequestWithContext(ctx, method, c.server+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "virtualfleet")
	req.Header.Set("Accept", "application/json")
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	sign(req)
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var failed *url.Error // it repeats the address
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return instance.Errorf(instance.CodeUnavailable, "cannot reach %s: %s", c.name, err)
	}
	defer func() { _ = resp.Body.Close() }()
	answer := io.LimitReader(resp.Body, maxAnswer)
	if resp.StatusCode/100 != 2 {
		return c.explain(resp, answer)
	}
	if into == nil {
		_, _ = io.Copy(io.Discard, answer) // to use the connection again
		return nil
	}
	if err := json.NewDecoder(answer).Decode(into); err != nil {
		return instance.Errorf(instance.CodeUnavailable, "%s gives an answer that VirtualFleet does not understand", c.name)
	}
	return nil
}

// refusal is an answer of a provider that is not the one expected.
type refusal struct {
	status int
	rights bool // the key works, but not for this request
	late   bool // the request seems too old
	err    error
}

func (r *refusal) Error() string { return r.err.Error() }
func (r *refusal) Unwrap() error { return r.err }

func statusOf(err error) int {
	var r *refusal
	if errors.As(err, &r) {
		return r.status
	}
	return 0
}

// refused is the error of the statuses that every provider uses alike.
func refused(name string, resp *http.Response, message string) error {
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return instance.Errorf(instance.CodeUnavailable, "%s received too many requests with this key: it will answer again later", name)
	case resp.StatusCode == http.StatusNotFound:
		return instance.Errorf(instance.CodeNotFound, "%s does not know that: %s", name, message)
	case resp.StatusCode/100 == 4:
		return invalid("%s refuses: %s", name, message)
	default:
		return instance.Errorf(instance.CodeUnavailable, "%s answers %s", name, resp.Status)
	}
}

// quoted makes one short line of what a provider says.
func quoted(message string) string {
	message = strings.Join(strings.Fields(message), " ")
	if len(message) > maxQuoted {
		message = strings.ToValidUTF8(message[:maxQuoted], "")
	}
	return message
}

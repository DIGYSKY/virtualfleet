package dns

import (
	"bytes"
	"cmp"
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
	sign    func(*http.Request) // adds the keys to the requests of call
}

// bearer signs with a token, as most providers want.
func bearer(token string) func(*http.Request) { return header("Authorization", "Bearer "+token) }

func header(name, value string) func(*http.Request) {
	return func(req *http.Request) { req.Header.Set(name, value) }
}

// call sends body as JSON, unless it is nil, and reads the answer in into.
func (c caller) call(ctx context.Context, method, path string, body, into any) error {
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return err
		}
	}
	return c.send(ctx, method, path, data, into, c.sign)
}

// probe sends a request that cannot change anything, to learn whether the key may
// send it: a key does not always tell its rights. Any refusal for another reason
// is a yes.
func (c caller) probe(ctx context.Context, method, path string, body any) error {
	err := c.call(ctx, method, path, body, nil)
	var r *refusal
	if errors.As(err, &r) && !r.rights && r.status/100 == 4 && r.status != http.StatusUnauthorized && r.status != http.StatusTooManyRequests {
		return nil
	}
	return err
}

func newCaller(name, server string, explain func(*http.Response, io.Reader) error) caller {
	return caller{name: name, server: server, explain: explain, http: &http.Client{
		Timeout: timeout,
		// The keys must not follow to another server.
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New(name + " redirects to another address") },
	}}
}

// send reads the answer in into, unless it is nil. It is JSON, except for a
// *[]byte. sign adds the keys.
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
	if text, ok := into.(*[]byte); ok {
		if *text, err = io.ReadAll(answer); err != nil {
			return instance.Errorf(instance.CodeUnavailable, "the answer of %s was cut", c.name)
		}
		return nil
	}
	if err := json.NewDecoder(answer).Decode(into); err != nil {
		return unreadable(c.name)
	}
	return nil
}

func unreadable(name string) error {
	return instance.Errorf(instance.CodeUnavailable, "%s gives an answer that VirtualFleet does not understand", name)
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

// explainer is explain for the providers that answer 401 to a key they do not
// know, and 403 to one that may not do that. said finds their words in the answer,
// and needs tells what the key must have.
func explainer(name, key, needs string, said func(answer []byte) string) func(*http.Response, io.Reader) error {
	return func(resp *http.Response, answer io.Reader) error {
		text, _ := io.ReadAll(answer) // the status is enough
		message := cmp.Or(quoted(said(text)), resp.Status)
		out := &refusal{status: resp.StatusCode}
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			out.err = invalid("%s does not know this %s: check it, it may also have expired or been deleted", name, key)
		case http.StatusForbidden:
			out.rights = true
			out.err = invalid("%s refuses this %s here (%s): %s", name, key, message, needs)
		default:
			out.err = refused(name, resp, message)
		}
		return out
	}
}

// fields finds the first of these texts in an answer that is a JSON object. A dot
// goes into an object.
func fields(names ...string) func([]byte) string {
	return func(answer []byte) string {
		var all map[string]any
		_ = json.Unmarshal(answer, &all)
		for _, name := range names {
			at := all
			path := strings.Split(name, ".")
			for _, step := range path[:len(path)-1] {
				at, _ = at[step].(map[string]any)
			}
			if text, _ := at[path[len(path)-1]].(string); text != "" {
				return text
			}
		}
		return ""
	}
}

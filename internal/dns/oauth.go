package dns

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// tokens gets the short-lived tokens that some clouds give in exchange for a key.
type tokens struct {
	caller
	path string
	form func(now time.Time) (url.Values, error)

	mu    sync.Mutex
	token string
	until time.Time
}

// newTokens talks to the server that gives them. key names what it refuses.
func newTokens(name, key, server, path string, form func(time.Time) (url.Values, error)) *tokens {
	said := fields("error_description", "error")
	return &tokens{path: path, form: form, caller: newCaller(name, server, func(resp *http.Response, answer io.Reader) error {
		text, _ := io.ReadAll(answer) // the status is enough
		out := &refusal{status: resp.StatusCode, err: refused(name, resp, quoted(said(text)))}
		if resp.StatusCode/100 == 4 && resp.StatusCode != http.StatusTooManyRequests {
			// It is also what it says when the clock of the node is wrong.
			out.err = invalid("%s refuses %s: %s", name, key, quoted(said(text)))
		}
		return out
	})}
}

const tokenMargin = time.Minute // it must not end during a request

func (t *tokens) get(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if time.Now().Before(t.until) {
		return t.token, nil
	}
	form, err := t.form(time.Now())
	if err != nil {
		return "", err
	}
	var got struct {
		Token string      `json:"access_token"`
		Life  json.Number `json:"expires_in"` // seconds
	}
	err = t.send(ctx, http.MethodPost, t.path, []byte(form.Encode()), &got, header("Content-Type", "application/x-www-form-urlencoded"))
	if err != nil {
		return "", err
	}
	if got.Token == "" {
		return "", instance.Errorf(instance.CodeUnavailable, "%s gives no token", t.name)
	}
	life, _ := got.Life.Int64()
	t.token, t.until = got.Token, time.Now().Add(time.Duration(life)*time.Second-tokenMargin)
	return t.token, nil
}

// forget asks for another token the next time.
func (t *tokens) forget() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.until = time.Time{}
}

// callWith sends a request with a token. more adds what else it needs.
func (t *tokens) callWith(ctx context.Context, c caller, method, path string, body, into any, more ...func(*http.Request)) error {
	token, err := t.get(ctx)
	if err != nil {
		return err
	}
	c.sign = func(req *http.Request) {
		bearer(token)(req)
		for _, add := range more {
			add(req)
		}
	}
	err = c.call(ctx, method, path, body, into)
	if statusOf(err) == http.StatusUnauthorized {
		t.forget()
	}
	return err
}

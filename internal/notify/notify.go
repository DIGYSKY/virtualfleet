// Package notify tells people about alerts, away from the interface (ADR-0037).
package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Kind is a way to send messages.
type Kind string

// The kinds of channels.
const (
	Webhook Kind = "webhook"
	Discord Kind = "discord"
	Email   Kind = "email"
)

// Language is the one of the messages.
type Language string

// The languages.
const (
	English Language = "en"
	French  Language = "fr"
)

const (
	timeout = 20 * time.Second
	shown   = 10 // alerts told in full in one message
	// SignatureHeader proves to a webhook that a message comes from VirtualFleet.
	SignatureHeader = "X-VirtualFleet-Signature"
)

// Address says where to send, and how. All of it is secret.
type Address struct {
	Kind   Kind   `json:"kind"`
	URL    string `json:"url,omitempty"`
	Secret string `json:"secret,omitempty"` // signs what a webhook receives
	Mail   Mail   `json:"mail,omitzero"`
}

// Event says what happened to an alert.
type Event string

// The events.
const (
	Opened Event = "opened"
	Ended  Event = "ended"
)

// Item is an alert, in the language of the channel.
type Item struct {
	ID      string          `json:"id"`
	Event   Event           `json:"event"`
	Kind    string          `json:"kind"`
	Title   string          `json:"title"`
	Text    string          `json:"text,omitempty"`
	Since   time.Time       `json:"since"`
	At      time.Time       `json:"at"` // of the event
	Details json.RawMessage `json:"details,omitempty"`
}

// Message is what one sending tells.
type Message struct {
	Node     string    `json:"node"`
	SentAt   time.Time `json:"sent_at"`
	Test     bool      `json:"test"`
	Link     string    `json:"link,omitempty"` // to the alerts, in the web interface
	Alerts   []Item    `json:"alerts"`
	Language Language  `json:"language"`
}

// LaterError is a refusal for now, that says when to try again.
type LaterError struct{ After time.Duration }

func (e *LaterError) Error() string {
	return fmt.Sprintf("it asks to wait %s", e.After.Round(time.Second))
}

// client never follows a redirection: the message would go where nobody chose.
var client = &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Check says what is wrong with an address, before anything is sent.
func (a Address) Check() error {
	if a.Kind == Email {
		return a.Mail.check()
	}
	if a.Kind != Webhook && a.Kind != Discord {
		return fmt.Errorf("unknown type %q: use webhook, discord or email", a.Kind)
	}
	if a.URL == "" {
		return errors.New("the address of the webhook is missing")
	}
	u, err := url.Parse(a.URL)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("invalid address: it begins with https:// or http://") // without quoting it: it is a secret
	}
	if a.Kind == Discord {
		host := strings.TrimPrefix(strings.TrimPrefix(u.Host, "ptb."), "canary.")
		if u.Scheme != "https" || host != "discord.com" && host != "discordapp.com" || !strings.HasPrefix(u.Path, "/api/webhooks/") {
			return errors.New("this is not a webhook of Discord: it begins with https://discord.com/api/webhooks/")
		}
	}
	return nil
}

// Target shows where the messages go, without what would let anyone send some.
func (a Address) Target() string {
	if a.Kind == Email {
		return strings.Join(a.Mail.To, ", ")
	}
	u, err := url.Parse(a.URL)
	if err != nil {
		return ""
	}
	return u.Host
}

// Send sends a message. Its errors never hold the address.
func (a Address) Send(ctx context.Context, m Message) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch a.Kind {
	case Email:
		return a.Mail.send(ctx, m)
	case Discord:
		return a.post(ctx, discordBody(m))
	default:
		return a.post(ctx, m)
	}
}

func (a Address) post(ctx context.Context, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.URL, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid address")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "virtualfleet")
	if a.Secret != "" {
		mac := hmac.New(sha256.New, []byte(a.Secret))
		mac.Write(body)
		req.Header.Set(SignatureHeader, "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := client.Do(req)
	if err != nil {
		if wrapped, ok := errors.AsType[*url.Error](err); ok {
			err = wrapped.Err // the other one quotes the address
		}
		return fmt.Errorf("%s does not answer: %w", req.URL.Host, err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10)) // to use the connection again
	switch {
	case resp.StatusCode < 300:
		return nil
	case resp.StatusCode < 400:
		return fmt.Errorf("%s redirects to another address (%s): give that one", req.URL.Host, resp.Status)
	case resp.StatusCode == http.StatusTooManyRequests:
		seconds, _ := strconv.ParseFloat(resp.Header.Get("Retry-After"), 64)
		return fmt.Errorf("%s has received too many messages: %w", req.URL.Host, &LaterError{time.Duration(min(max(seconds, 1), 3600) * float64(time.Second))})
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%s does not know this webhook (%s)", req.URL.Host, resp.Status)
	default:
		return fmt.Errorf("%s refuses the message (%s)", req.URL.Host, resp.Status)
	}
}

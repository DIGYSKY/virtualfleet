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
	Ntfy    Kind = "ntfy"
	// Telegram writes as a bot, in one discussion.
	Telegram Kind = "telegram"
	Slack    Kind = "slack"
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
	Secret string `json:"secret,omitempty"` // signs what a webhook receives; the token of ntfy and of Telegram
	Chat   string `json:"chat,omitempty"`   // of Telegram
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

// Check says what is wrong with an address, before anything is sent. Its errors never
// hold the address, nor a token.
func (a Address) Check() error {
	switch a.Kind {
	case Email:
		return a.Mail.check()
	case Telegram:
		if !telegramToken.MatchString(a.Secret) {
			return errors.New("the token of the bot is missing or invalid: @BotFather gives it, such as 123456:ABC…")
		}
		if !telegramChat.MatchString(a.Chat) {
			return errors.New("the discussion is missing or invalid: give its number, or the @name of a public channel")
		}
		return nil
	case Webhook, Discord, Slack, Ntfy:
	default:
		return fmt.Errorf("unknown type %q: use webhook, discord, slack, telegram, ntfy or email", a.Kind)
	}
	if a.URL == "" {
		return errors.New("the address is missing")
	}
	u, err := url.Parse(a.URL)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("invalid address: it begins with https:// or http://") // without quoting it: it is a secret
	}
	switch a.Kind {
	case Discord:
		host := strings.TrimPrefix(strings.TrimPrefix(u.Host, "ptb."), "canary.")
		if u.Scheme != "https" || host != "discord.com" && host != "discordapp.com" || !strings.HasPrefix(u.Path, "/api/webhooks/") {
			return errors.New("this is not a webhook of Discord: it begins with https://discord.com/api/webhooks/")
		}
	case Slack:
		if u.Scheme != "https" || u.Host != "hooks.slack.com" || !strings.HasPrefix(u.Path, "/services/") {
			return errors.New("this is not a webhook of Slack: it begins with https://hooks.slack.com/services/")
		}
	case Ntfy:
		if _, _, err := topic(a.URL); err != nil {
			return err
		}
		if a.Secret != "" && u.Scheme != "https" && !local(u.Hostname()) {
			return errors.New("a token never goes in clear over the network: use https://")
		}
	}
	return nil
}

// Target shows where the messages go, without what would let anyone send some.
func (a Address) Target() string {
	switch a.Kind {
	case Email:
		return strings.Join(a.Mail.To, ", ")
	case Telegram:
		return a.Chat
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
		return a.post(ctx, a.URL, discordBody(m), nil)
	case Slack:
		return a.post(ctx, a.URL, map[string]string{"text": m.chat("*", slackEscape.Replace)}, nil)
	case Telegram:
		return a.telegram(ctx, m)
	case Ntfy:
		server, name, err := topic(a.URL)
		if err != nil {
			return err
		}
		header := http.Header{}
		if a.Secret != "" {
			header.Set("Authorization", "Bearer "+a.Secret)
		}
		return a.post(ctx, server, ntfyBody(name, m), header)
	default:
		return a.post(ctx, a.URL, m, nil)
	}
}

func (a Address) post(ctx context.Context, to string, v any, header http.Header) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid address")
	}
	if header != nil {
		req.Header = header
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "virtualfleet")
	if a.Kind == Webhook && a.Secret != "" {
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
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10)) // read, to use the connection again
	return a.refusal(req.URL.Host, resp, answer)
}

// refusal says why a message did not go through, if it did not.
func (a Address) refusal(host string, resp *http.Response, answer []byte) error {
	if resp.StatusCode < 300 {
		return nil
	}
	said := resp.Status
	seconds, _ := strconv.ParseFloat(resp.Header.Get("Retry-After"), 64)
	switch a.Kind {
	case Telegram:
		why, retry := telegramRefusal(answer)
		if why != "" {
			said = cut(oneLine(strings.ReplaceAll(why, a.Secret, "…")), chatTitle)
		}
		if seconds == 0 {
			seconds = retry
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
			return fmt.Errorf("%s does not know this bot (%s): check its token", host, resp.Status)
		}
	case Slack:
		if word := strings.TrimSpace(string(answer)); slackWord.MatchString(word) {
			said += ": " + word
		}
	}
	switch {
	case resp.StatusCode < 400:
		return fmt.Errorf("%s redirects to another address (%s): give that one", host, resp.Status)
	case resp.StatusCode == http.StatusTooManyRequests:
		if seconds <= 0 { // no delay was given: the usual waits apply
			return fmt.Errorf("%s has received too many messages (%s)", host, resp.Status)
		}
		return fmt.Errorf("%s has received too many messages: %w", host, &LaterError{time.Duration(min(max(seconds, 1), 3600) * float64(time.Second))})
	case resp.StatusCode == http.StatusNotFound && a.Kind != Ntfy:
		return fmt.Errorf("%s does not know this webhook (%s)", host, said)
	default:
		return fmt.Errorf("%s refuses the message (%s)", host, said)
	}
}

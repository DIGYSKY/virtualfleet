package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Security says how a connection to a mail server is protected.
type Security string

// The ways to protect it.
const (
	TLS      Security = "tls"      // from the start, usually on port 465
	StartTLS Security = "starttls" // usually on port 587
	Clear    Security = "none"
)

const maxRecipients = 50

// Mail is how to send an e-mail.
type Mail struct {
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Security Security `json:"security"`
	Username string   `json:"username,omitempty"`
	Password string   `json:"password,omitempty"`
	From     string   `json:"from"`
	To       []string `json:"to"`
}

func (m Mail) check() error {
	switch {
	case m.Host == "" || strings.ContainsAny(m.Host, "/ @\r\n"):
		return errors.New("the mail server is missing, or invalid: give a name such as smtp.example.org")
	case m.Port < 1 || m.Port > 65535:
		return errors.New("the port of the mail server goes from 1 to 65535")
	case m.Security != TLS && m.Security != StartTLS && m.Security != Clear:
		return fmt.Errorf("unknown security %q: use tls, starttls or none", m.Security)
	case (m.Username == "") != (m.Password == ""):
		return errors.New("a user name goes with a password")
	case m.Password != "" && m.Security == Clear && !local(m.Host):
		return errors.New("a password never goes in clear over the network: use tls or starttls")
	case len(m.To) == 0:
		return errors.New("say who receives the messages")
	case len(m.To) > maxRecipients:
		return fmt.Errorf("at most %d people can receive the messages: use a list", maxRecipients)
	}
	for _, a := range append([]string{m.From}, m.To...) {
		if _, err := mail.ParseAddress(a); err != nil {
			return fmt.Errorf("invalid e-mail address %q", a)
		}
	}
	return nil
}

func local(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (m Mail) send(ctx context.Context, msg Message) error {
	if err := m.deliver(ctx, msg); err != nil {
		return fmt.Errorf("the mail server %s: %w", m.Host, err)
	}
	return nil
}

func (m Mail) deliver(ctx context.Context, msg Message) error {
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return err
	}
	address := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	security := &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if m.Security == TLS {
		conn, err = (&tls.Dialer{Config: security}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if end, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(end)
	}
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return err
	}
	if m.Security == StartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("it does not offer STARTTLS")
		}
		if err := c.StartTLS(security); err != nil {
			return err
		}
	}
	if m.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", m.Username, m.Password, m.Host)); err != nil {
			return fmt.Errorf("it refuses the account: %w", err)
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	for _, to := range m.To {
		a, err := mail.ParseAddress(to)
		if err != nil {
			return err
		}
		if err := c.Rcpt(a.Address); err != nil {
			return fmt.Errorf("it refuses %s: %w", a.Address, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(m.compose(from, msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = c.Quit() // the message is already accepted
	return nil
}

func (m Mail) compose(from *mail.Address, msg Message) []byte {
	var out bytes.Buffer
	to := make([]string, 0, len(m.To))
	for _, one := range m.To {
		if a, err := mail.ParseAddress(one); err == nil {
			to = append(to, a.String())
		}
	}
	_, domain, _ := strings.Cut(from.Address, "@")
	for _, h := range [][2]string{
		{"From", from.String()},
		{"To", strings.Join(to, ",\r\n ")},
		{"Subject", mime.QEncoding.Encode("utf-8", oneLine("["+msg.Node+"] "+msg.subject()))},
		{"Date", msg.SentAt.Format(time.RFC1123Z)},
		{"Message-ID", "<" + strings.ToLower(rand.Text()) + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		out.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	out.WriteString("\r\n")
	body := quotedprintable.NewWriter(&out)
	_, _ = body.Write([]byte(msg.text()))
	_ = body.Close()
	return out.Bytes()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// text is a message without any formatting.
func (m Message) text() string {
	w := m.words()
	var out strings.Builder
	if m.Test {
		out.WriteString(w.testText + "\n")
	}
	for _, a := range m.Alerts[:min(len(m.Alerts), shown)] {
		out.WriteString("- " + oneLine(a.headline(w)) + "\n")
		if a.Text != "" {
			out.WriteString("  " + oneLine(a.Text) + "\n")
		}
	}
	if n := len(m.Alerts) - shown; n > 0 {
		out.WriteString(w.more(n) + "\n")
	}
	if m.Link != "" {
		out.WriteString("\n" + w.open + m.Link + "\n")
	}
	return out.String()
}

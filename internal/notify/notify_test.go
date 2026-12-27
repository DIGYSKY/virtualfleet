package notify

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func message(alerts ...Item) Message {
	return Message{Node: "home", SentAt: time.Now().UTC(), Language: French, Link: "https://virtualfleet.example.org/alerts", Alerts: alerts}
}

func TestAWebhookIsSigned(t *testing.T) {
	var body []byte
	var header http.Header
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		header = r.Header
	}))
	defer server.Close()
	a := Address{Kind: Webhook, URL: server.URL + "/in/s3cret", Secret: "key"}
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	item := Item{ID: "1", Event: Opened, Kind: "backup", Title: "La sauvegarde de web a échoué", Details: json.RawMessage(`{"kind":"backup"}`)}
	if err := a.Send(t.Context(), message(item)); err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte("key"))
	mac.Write(body)
	if header.Get(SignatureHeader) != "sha256="+hex.EncodeToString(mac.Sum(nil)) || header.Get("Content-Type") != "application/json" {
		t.Errorf("header = %v", header)
	}
	var got Message
	if err := json.Unmarshal(body, &got); err != nil || len(got.Alerts) != 1 || got.Alerts[0].Title != item.Title || got.Node != "home" {
		t.Errorf("body = %s %v", body, err)
	}
	if target := a.Target(); strings.Contains(target, "s3cret") {
		t.Errorf("target = %s", target)
	}
}

func TestErrorsNeverHoldTheAddress(t *testing.T) {
	status := http.StatusNotFound
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			t.Error("the redirection was followed")
		}
		w.Header().Set("Location", "/elsewhere")
		w.Header().Set("Retry-After", "2.5")
		w.WriteHeader(status)
	}))
	a := Address{Kind: Webhook, URL: server.URL + "/s3cret"}
	refused := func(words string) error {
		t.Helper()
		err := a.Send(t.Context(), message())
		if err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), words) {
			t.Errorf("error = %v, want %q", err, words)
		}
		return err
	}
	_ = refused("does not know this webhook")
	status = http.StatusFound
	_ = refused("redirects")
	status = http.StatusInternalServerError
	_ = refused("refuses the message")
	status = http.StatusTooManyRequests
	if later, ok := errors.AsType[*LaterError](refused("too many")); !ok || later.After != 2500*time.Millisecond {
		t.Errorf("later = %+v", later)
	}
	server.Close()
	_ = refused("does not answer")
	a.URL = "ftp://s3cret"
	if err := a.Check(); err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("check = %v", err)
	}
}

func TestDiscord(t *testing.T) {
	for url, ok := range map[string]bool{
		"https://discord.com/api/webhooks/1/a": true, "https://ptb.discord.com/api/webhooks/1/a": true,
		"http://discord.com/api/webhooks/1/a": false, "https://discord.com.example.org/api/webhooks/1/a": false,
		"https://discord.com/channels/1": false, "": false,
	} {
		if err := (Address{Kind: Discord, URL: url}).Check(); (err == nil) != ok {
			t.Errorf("%s: %v", url, err)
		}
	}
	var many []Item
	for range 12 {
		many = append(many, Item{Event: Ended, Title: "@everyone *web*", Text: strings.Repeat("é_", 400)})
	}
	body := discordBody(message(many...))
	if len(body.Embeds) != 10 || !strings.Contains(body.Content, "Et 2 autres.") || body.Mentions.Parse == nil {
		t.Errorf("body = %+v", body)
	}
	total := 0
	for _, e := range body.Embeds {
		total += utf8.RuneCountInString(e.Title) + utf8.RuneCountInString(e.Description)
	}
	if e := body.Embeds[0]; e.Title != `Terminé : @everyone \*web\*` || e.Color != green || total > 6000 {
		t.Errorf("embed = %+v, %d characters in all", e, total)
	}
	test := message()
	test.Test = true
	if body := discordBody(test); len(body.Embeds) != 1 || body.Embeds[0].Title != "Message d'essai" {
		t.Errorf("test = %+v", body)
	}
}

// post is a mail server that knows one account.
func post(t *testing.T) (port int, got chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	got = make(chan string, 1)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			r := bufio.NewReader(conn)
			say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
			say("220 ready")
			var letter strings.Builder
			for data := false; ; {
				line, err := r.ReadString('\n')
				if err != nil {
					break
				}
				switch command := strings.TrimSpace(line); {
				case data && command == ".":
					data = false
					got <- letter.String()
					say("250 kept")
				case data:
					letter.WriteString(line)
				case strings.HasPrefix(command, "EHLO"):
					say("250-hello\r\n250 AUTH PLAIN")
				case command == "AUTH PLAIN AG1lAHB3": // me, pw
					say("235 welcome")
				case strings.HasPrefix(command, "AUTH"):
					say("535 no")
				case strings.Contains(command, "nobody@"):
					say("550 unknown")
				case command == "DATA":
					data = true
					say("354 go on")
				case command == "QUIT":
					say("221 bye")
				default:
					say("250 ok")
				}
			}
			_ = conn.Close()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, got
}

func TestEmail(t *testing.T) {
	port, got := post(t)
	m := Mail{Host: "127.0.0.1", Port: port, Security: Clear, Username: "me", Password: "pw", From: "VirtualFleet <VirtualFleet@example.org>", To: []string{"dora@example.org", "Zoé <zoe@example.org>"}}
	a := Address{Kind: Email, Mail: m}
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	item := Item{Event: Opened, Title: "La sauvegarde de web a échoué\r\nBcc: spy@example.org", Text: "disque plein"}
	if err := a.Send(t.Context(), message(item)); err != nil {
		t.Fatal(err)
	}
	letter, err := mail.ReadMessage(strings.NewReader(<-got))
	if err != nil {
		t.Fatal(err)
	}
	to, err := letter.Header.AddressList("To")
	if err != nil || len(to) != 2 || to[1].Name != "Zoé" || letter.Header.Get("Bcc") != "" || letter.Header.Get("Auto-Submitted") != "auto-generated" {
		t.Errorf("header = %v %v", letter.Header, err)
	}
	if subject := letter.Header.Get("Subject"); !strings.HasPrefix(subject, "=?utf-8?q?[home]_La_sauvegarde") {
		t.Errorf("subject = %s", subject)
	}
	text, err := io.ReadAll(quotedprintable.NewReader(letter.Body))
	if err != nil || !strings.Contains(string(text), "a échoué") || !strings.Contains(string(text), "disque plein") || !strings.Contains(string(text), "https://virtualfleet.example.org/alerts") {
		t.Errorf("text = %s %v", text, err)
	}

	a.Mail.Password = "wrong"
	if err := a.Send(t.Context(), message(item)); err == nil || !strings.Contains(err.Error(), "refuses the account") || strings.Contains(err.Error(), "wrong") {
		t.Errorf("wrong password: %v", err)
	}
	a.Mail = m
	a.Mail.To = []string{"nobody@example.org"}
	if err := a.Send(t.Context(), message(item)); err == nil || !strings.Contains(err.Error(), "refuses nobody@example.org") {
		t.Errorf("unknown address: %v", err)
	}
	a.Mail = m
	a.Mail.Security = StartTLS
	if err := a.Send(t.Context(), message(item)); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Errorf("without STARTTLS: %v", err)
	}
}

func TestMailServersThatAreRefused(t *testing.T) {
	good := Mail{Host: "smtp.example.org", Port: 465, Security: TLS, From: "a@example.org", To: []string{"b@example.org"}}
	if err := good.check(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Mail){
		"no host":           func(m *Mail) { m.Host = "" },
		"port":              func(m *Mail) { m.Port = 0 },
		"security":          func(m *Mail) { m.Security = "ssl" },
		"user alone":        func(m *Mail) { m.Username = "me" },
		"password in clear": func(m *Mail) { m.Username, m.Password, m.Security = "me", "pw", Clear },
		"nobody":            func(m *Mail) { m.To = nil },
		"sender":            func(m *Mail) { m.From = "a\r\nBcc: spy@example.org" },
	} {
		m := good
		change(&m)
		if m.check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

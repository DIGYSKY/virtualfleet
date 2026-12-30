package notify

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// service is a server that keeps the last request, and answers what a test sets.
type service struct {
	*httptest.Server
	path    string
	header  http.Header
	body    []byte
	status  int
	answers string
}

func listen(t *testing.T) *service {
	t.Helper()
	s := &service{status: http.StatusOK}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.path, s.header = r.URL.Path, r.Header
		s.body, _ = io.ReadAll(r.Body)
		w.WriteHeader(s.status)
		_, _ = io.WriteString(w, s.answers)
	}))
	t.Cleanup(s.Close)
	return s
}

func long() (out []Item) {
	for range 12 {
		out = append(out, Item{Event: Opened, Title: "Sauvegarde de <web> & cie", Text: strings.Repeat("é", 2000)})
	}
	return out
}

func TestNtfy(t *testing.T) {
	s := listen(t)
	a := Address{Kind: Ntfy, URL: s.URL + "/push/s3cret-topic", Secret: "tk_s3cret"}
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	if err := a.Send(t.Context(), message(long()...)); err != nil {
		t.Fatal(err)
	}
	var got ntfyMessage
	if err := json.Unmarshal(s.body, &got); err != nil {
		t.Fatal(err)
	}
	if s.path != "/push/" || got.Topic != "s3cret-topic" || got.Title != "[home] 12 alertes" || got.Click != message().Link || got.Priority != 4 ||
		len(got.Message) > ntfyText || !utf8.ValidString(got.Message) || s.header.Get("Authorization") != "Bearer tk_s3cret" || s.header.Get(SignatureHeader) != "" {
		t.Errorf("%s %v %d %q", s.path, s.header, len(got.Message), got.Title)
	}
	a.Secret = ""
	if err := a.Send(t.Context(), message(Item{Event: Ended, Title: "web"})); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(s.body, &got); err != nil || got.Priority != 3 || got.Message != "- Terminé : web" || s.header.Get("Authorization") != "" {
		t.Errorf("ended = %s %v", s.body, s.header)
	}
	s.status = http.StatusForbidden
	if err := a.Send(t.Context(), message()); err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), "403") {
		t.Errorf("refused: %v", err)
	}
	s.status = http.StatusTooManyRequests // without a delay, the usual waits apply
	err := a.Send(t.Context(), message())
	if _, later := errors.AsType[*LaterError](err); later || err == nil || !strings.Contains(err.Error(), "too many") {
		t.Errorf("too many: %v", err)
	}
	for address, ok := range map[string]bool{
		"https://ntfy.sh/alertes": true, "http://192.168.1.4:8080/alertes/": true, "https://ntfy.sh": false, "https://ntfy.sh/": false,
		"https://ntfy.sh/a b": false, "https://ntfy.sh/alertes?auth=x": false, "https://u:p@ntfy.sh/alertes": false, "ftp://ntfy.sh/alertes": false,
	} {
		if err := (Address{Kind: Ntfy, URL: address}).Check(); (err == nil) != ok {
			t.Errorf("%s: %v", address, err)
		}
	}
	if err := (Address{Kind: Ntfy, URL: "http://ntfy.example.org/x", Secret: "tk"}).Check(); err == nil || !strings.Contains(err.Error(), "in clear") {
		t.Errorf("a token in clear: %v", err)
	}
}

func TestTelegram(t *testing.T) {
	s := listen(t)
	before := telegramAPI
	telegramAPI = s.URL
	t.Cleanup(func() { telegramAPI = before })
	const token = "123456:s3cret-s3cret"
	a := Address{Kind: Telegram, Secret: token, Chat: "-100123"}
	if err := a.Check(); err != nil || a.Target() != "-100123" {
		t.Fatal(err, a.Target())
	}
	if err := a.Send(t.Context(), message(long()...)); err != nil {
		t.Fatal(err)
	}
	var got telegramMessage
	if err := json.Unmarshal(s.body, &got); err != nil {
		t.Fatal(err)
	}
	if s.path != "/bot"+token+"/sendMessage" || got.Chat != "-100123" || !got.Preview.Disabled || utf8.RuneCountInString(got.Text) > chatText ||
		!strings.HasPrefix(got.Text, "home\n") || !strings.Contains(got.Text, "🔴 Sauvegarde de <web> & cie") || !strings.HasSuffix(got.Text, message().Link) {
		t.Errorf("%s %+v", s.path, got)
	}
	refused := func(status int, answers, words string) error {
		t.Helper()
		s.status, s.answers = status, answers
		err := a.Send(t.Context(), message())
		if err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), words) {
			t.Errorf("error = %v, want %q", err, words)
		}
		return err
	}
	_ = refused(400, `{"ok":false,"description":"Bad Request: chat not found"}`, "chat not found")
	_ = refused(400, `{"ok":false,"description":"no `+token+` here"}`, "no … here")
	_ = refused(401, `{"ok":false,"description":"Unauthorized"}`, "check its token")
	if later, ok := errors.AsType[*LaterError](refused(429, `{"ok":false,"parameters":{"retry_after":7}}`, "too many")); !ok || later.After != 7*time.Second {
		t.Errorf("later = %+v", later)
	}
	s.Close()
	_ = refused(200, "", "does not answer")
	for name, one := range map[string]Address{
		"no token":      {Kind: Telegram, Chat: "1"},
		"path in token": {Kind: Telegram, Chat: "1", Secret: "1:aaaaaaaaaa/../x"},
		"no chat":       {Kind: Telegram, Secret: token},
		"chat by name":  {Kind: Telegram, Secret: token, Chat: "my friends"},
	} {
		if err := one.Check(); err == nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSlack(t *testing.T) {
	for address, ok := range map[string]bool{
		"https://hooks.slack.com/services/T0/B0/x": true, "http://hooks.slack.com/services/T0/B0/x": false,
		"https://hooks.slack.com.example.org/services/T0": false, "https://hooks.slack.com/x": false,
	} {
		if err := (Address{Kind: Slack, URL: address}).Check(); (err == nil) != ok {
			t.Errorf("%s: %v", address, err)
		}
	}
	text := message(Item{Event: Opened, Title: "<!channel> & *web*"}).chat("*", slackEscape.Replace)
	if !strings.HasPrefix(text, "*home*\n") || !strings.Contains(text, "&lt;!channel&gt; &amp;") || strings.Contains(text, "<!") {
		t.Errorf("text = %s", text)
	}
	s := listen(t)
	// Send does not check the address: the test server stands for Slack.
	a := Address{Kind: Slack, URL: s.URL + "/services/s3cret"}
	test := message()
	test.Test = true
	if err := a.Send(t.Context(), test); err != nil || !strings.Contains(string(s.body), `"text":"*home*`) || !strings.Contains(string(s.body), "Message") && !strings.Contains(string(s.body), "peut écrire ici") {
		t.Errorf("%v %s", err, s.body)
	}
	s.status, s.answers = http.StatusGone, "channel_is_archived"
	if err := a.Send(t.Context(), message()); err == nil || strings.Contains(err.Error(), "s3cret") || !strings.Contains(err.Error(), "channel_is_archived") {
		t.Errorf("archived: %v", err)
	}
}

package notify

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// The limits of the services, under what each one accepts.
const (
	ntfyText  = 3800 // bytes: beyond 4096, ntfy makes an attachment of a message
	chatText  = 4000 // characters: Telegram accepts 4096
	chatTitle = 200
	chatAlert = 300
)

// telegramAPI is where the bots of Telegram are called. The tests replace it.
var telegramAPI = "https://api.telegram.org"

var (
	ntfyTopic     = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)
	telegramToken = regexp.MustCompile(`^[0-9]{1,20}:[-_A-Za-z0-9]{10,100}$`) // it goes in the address
	telegramChat  = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z0-9_]{4,32})$`)
	slackEscape   = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
)

var errNotATopic = errors.New("this is not a topic of ntfy: give its address, such as https://ntfy.sh/my-topic")

// topic cuts the address of a topic of ntfy in two: where to publish, and on what.
func topic(address string) (server, name string, err error) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", "", errNotATopic
	}
	path := strings.TrimSuffix(u.Path, "/")
	at := strings.LastIndex(path, "/")
	if at < 0 || !ntfyTopic.MatchString(path[at+1:]) {
		return "", "", errNotATopic
	}
	name = path[at+1:]
	u.Path, u.RawPath = path[:at+1], ""
	return u.String(), name, nil
}

type ntfyMessage struct {
	Topic    string   `json:"topic"`
	Title    string   `json:"title"`
	Message  string   `json:"message"`
	Click    string   `json:"click,omitempty"`
	Priority int      `json:"priority"`
	Tags     []string `json:"tags,omitempty"`
}

func ntfyBody(name string, m Message) ntfyMessage {
	out := ntfyMessage{Topic: name, Title: cut(oneLine("["+m.Node+"] "+m.subject()), chatTitle), Click: m.Link, Priority: 3}
	for _, a := range m.Alerts {
		if a.Event == Opened {
			out.Priority, out.Tags = 4, []string{"warning"}
			break
		}
		out.Tags = []string{"white_check_mark"}
	}
	m.Link = "" // a tap on the notification leads there
	out.Message = cutBytes(strings.TrimSpace(m.text()), ntfyText)
	return out
}

// chat is a message for a discussion: Telegram reads it as it is, and Slack must have
// three characters escaped.
func (m Message) chat(bold string, escape func(string) string) string {
	w := m.words()
	lines := []string{bold + escape(cut(oneLine(m.Node), discordNode)) + bold}
	if m.Test {
		lines = append(lines, escape(w.testText))
	}
	for _, a := range m.Alerts[:min(len(m.Alerts), shown)] {
		mark := "🔴 "
		if a.Event == Ended {
			mark = "✅ "
		}
		block := "\n" + mark + escape(cut(oneLine(a.headline(w)), chatTitle))
		if a.Text != "" {
			block += "\n" + escape(cut(oneLine(a.Text), chatAlert))
		}
		lines = append(lines, block)
	}
	if n := len(m.Alerts) - shown; n > 0 {
		lines = append(lines, "\n"+escape(w.more(n)))
	}
	end := ""
	if m.Link != "" {
		end = "\n\n" + escape(w.open+m.Link)
	}
	return cut(strings.Join(lines, "\n"), chatText-utf8.RuneCountInString(end)) + end
}

// cutBytes shortens a text to n bytes, between two characters.
func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	n -= len("…")
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

type telegramMessage struct {
	Chat    string `json:"chat_id"`
	Text    string `json:"text"`
	Preview struct {
		Disabled bool `json:"is_disabled"`
	} `json:"link_preview_options"`
}

func (a Address) telegram(ctx context.Context, m Message) error {
	out := telegramMessage{Chat: a.Chat, Text: m.chat("", func(s string) string { return s })}
	out.Preview.Disabled = true
	return a.post(ctx, telegramAPI+"/bot"+a.Secret+"/sendMessage", out, nil)
}

// telegramRefusal reads why Telegram says no, and for how long.
func telegramRefusal(body []byte) (why string, retry float64) {
	var said struct {
		Description string `json:"description"`
		Parameters  struct {
			RetryAfter float64 `json:"retry_after"`
		} `json:"parameters"`
	}
	_ = json.Unmarshal(body, &said)
	return said.Description, said.Parameters.RetryAfter
}

var slackWord = regexp.MustCompile(`^[a-z_]{1,60}$`)

package notify

import (
	"strings"
	"time"
	"unicode/utf8"
)

// The limits of Discord, in characters. All the embeds of a message share the last one.
const (
	discordTitle = 256
	discordText  = 350
	discordNode  = 100
)

const (
	red   = 0xc0392b
	green = 0x1e8449
	blue  = 0x0b43c6
)

type discordEmbed struct {
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	URL         string    `json:"url,omitempty"`
	Color       int       `json:"color"`
	Timestamp   time.Time `json:"timestamp"`
}

type discordMessage struct {
	Content  string         `json:"content"`
	Embeds   []discordEmbed `json:"embeds"`
	Mentions struct {
		Parse []string `json:"parse"`
	} `json:"allowed_mentions"`
}

func discordBody(m Message) discordMessage {
	w := m.words()
	out := discordMessage{Content: "**" + plain(cut(m.Node, discordNode)) + "**"}
	out.Mentions.Parse = []string{} // a name such as @everyone must wake nobody
	if m.Test {
		out.Embeds = []discordEmbed{{Title: w.test, Description: w.testText, URL: m.Link, Color: blue, Timestamp: m.SentAt}}
		return out
	}
	for _, a := range m.Alerts[:min(len(m.Alerts), shown)] {
		color := red
		if a.Event == Ended {
			color = green
		}
		out.Embeds = append(out.Embeds, discordEmbed{
			Title: cut(plain(a.headline(w)), discordTitle), Description: cut(plain(a.Text), discordText), URL: m.Link, Color: color, Timestamp: a.At,
		})
	}
	if n := len(m.Alerts) - shown; n > 0 {
		out.Content += "\n" + w.more(n)
	}
	return out
}

var markdown = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "~", `\~`, "|", `\|`, "[", `\[`, "<", `\<`)

// plain keeps Discord from reading a text as formatted.
func plain(s string) string { return markdown.Replace(s) }

// cut shortens a text to n characters.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

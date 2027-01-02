package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/notify"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// mailbox receives the messages of a node, by address.
type mailbox struct {
	mu   sync.Mutex
	got  map[string][]notify.Message
	fail map[string]error
}

func (n *node) mailbox() *mailbox {
	n.t.Helper()
	box := &mailbox{got: map[string][]notify.Message{}, fail: map[string]error{}}
	n.sender.changes.Lock()
	defer n.sender.changes.Unlock()
	n.sender.gather = 0
	n.sender.send = func(_ context.Context, a notify.Address, m notify.Message) error {
		box.mu.Lock()
		defer box.mu.Unlock()
		key := a.URL + strings.Join(a.Mail.To, ",")
		if err := box.fail[key]; err != nil {
			return err
		}
		box.got[key] = append(box.got[key], m)
		return nil
	}
	return box
}

func (b *mailbox) breaks(url string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fail[url] = err
}

// alerts returns what an address was told, tests aside.
func (b *mailbox) alerts(url string) []notify.Item {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []notify.Item
	for _, m := range b.got[url] {
		out = append(out, m.Alerts...)
	}
	return out
}

func (b *mailbox) tests(url string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	count := 0
	for _, m := range b.got[url] {
		if m.Test {
			count++
		}
	}
	return count
}

func (n *node) hook(name, url string, change func(*ChannelRequest)) Channel {
	n.t.Helper()
	req := ChannelRequest{Name: name, Address: notify.Address{Kind: notify.Webhook, URL: url}, Language: notify.French}
	if change != nil {
		change(&req)
	}
	c, err := n.PutChannel(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	return c
}

func TestAlertsAreTold(t *testing.T) {
	n := newNode(t)
	box := n.mailbox()
	n.hook("all", "https://a.example/x", nil)
	n.hook("backups", "https://b.example/x", func(r *ChannelRequest) { r.Kinds = []AlertKind{BackupAlert} })
	n.hook("begins", "https://c.example/x", func(r *ChannelRequest) { r.OnlyNew, r.Language = true, notify.English })
	n.hook("paused", "https://d.example/x", func(r *ChannelRequest) { r.Paused = true })
	if box.tests("https://a.example/x") != 1 {
		t.Error("no test message")
	}

	n.create("web")
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State, o.LastExit = instance.Stopped, exit(1, false, 0) })
	n.eventually("both are told", func() bool {
		return len(box.alerts("https://a.example/x")) == 1 && len(box.alerts("https://c.example/x")) == 1
	})
	a := box.alerts("https://a.example/x")[0]
	if a.Event != notify.Opened || a.Kind != string(StoppedAlert) || !strings.Contains(a.Title, "web s'est arrêtée") || !strings.Contains(a.Text, "code 1") {
		t.Errorf("alert = %+v", a)
	}
	if a := box.alerts("https://c.example/x")[0]; !strings.Contains(a.Title, "web stopped") {
		t.Errorf("in English: %+v", a)
	}
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State, o.LastExit = instance.Running, nil })
	n.eventually("the end is told", func() bool {
		list := box.alerts("https://a.example/x")
		return len(list) == 2 && list[1].Event == notify.Ended && list[1].ID == a.ID
	})
	n.eventually("nothing waits", func() bool {
		list, err := n.store.Notices(t.Context())
		return err == nil && len(list) == 0
	})
	if len(box.alerts("https://b.example/x"))+len(box.alerts("https://d.example/x")) > 0 || len(box.alerts("https://c.example/x")) != 1 {
		t.Error("a channel was told what it did not choose")
	}
}

func TestAChannelThatFails(t *testing.T) {
	n := newNode(t)
	box := n.mailbox()
	n.hook("good", "https://good.example/x", nil)
	n.hook("bad", "https://bad.example/x", nil)
	box.breaks("https://bad.example/x", errors.New("bad.example does not answer"))
	n.create("web")
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State, o.LastExit = instance.Stopped, exit(1, false, 0) })
	bad := func() store.Channel {
		c, err := n.channel(t.Context(), "bad")
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	n.eventually("a failure", func() bool { return bad().Attempts == 1 })
	if wait := time.Until(bad().NextAt); wait < 50*time.Second || wait > time.Minute {
		t.Errorf("next attempt in %s", wait)
	}
	for attempt := 2; attempt <= tooManyFailures; attempt++ {
		if _, err := n.sender.round(t.Context(), bad().NextAt); err != nil {
			t.Fatal(err)
		}
		if got := bad().Attempts; got != attempt {
			t.Fatalf("%d attempts, want %d", got, attempt)
		}
	}
	n.eventually("the other channel tells it", func() bool {
		return slices.ContainsFunc(box.alerts("https://good.example/x"), func(i notify.Item) bool { return i.Kind == string(ChannelAlert) })
	})
	// A message leaves before what it told is dropped.
	n.eventually("only the broken channel waits", func() bool {
		list, err := n.store.Notices(t.Context())
		return err == nil && len(list) == 1 && list[0].ChannelID == bad().ID
	})

	box.breaks("https://bad.example/x", nil)
	if _, err := n.sender.round(t.Context(), bad().NextAt); err != nil {
		t.Fatal(err)
	}
	if c := bad(); c.Attempts != 0 || c.Error != "" || c.SentAt.IsZero() || len(box.alerts("https://bad.example/x")) != 1 {
		t.Errorf("once repaired: %+v", c.Delivery)
	}
	n.eventually("its alert ends", func() bool {
		return !slices.ContainsFunc(n.alerts(), func(a Alert) bool { return a.Kind == ChannelAlert })
	})

	box.breaks("https://bad.example/x", &notify.LaterError{After: 5 * time.Second})
	n.ctrs.Alter("web", func(o *instance.Observed) { o.State, o.LastExit = instance.Running, nil })
	n.eventually("it waits as asked", func() bool { c := bad(); return c.Attempts == 1 && time.Until(c.NextAt) <= 5*time.Second })
	if _, err := n.sender.round(t.Context(), time.Now().Add(noticeKept+time.Hour)); err != nil {
		t.Fatal(err)
	}
	if list, err := n.store.Notices(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("after a day = %+v %v", list, err)
	}
}

func TestAlertsThatComeTogether(t *testing.T) {
	at := time.Now().UTC()
	notice := func(id int64, alert string, ended bool) store.Notice {
		return store.Notice{ID: id, AlertID: alert, Ended: ended, Since: at, CreatedAt: at, Data: []byte(`{"kind":"storage","storage":"/data","percent":91}`)}
	}
	list := items([]store.Notice{notice(1, "a", false), notice(2, "b", false), notice(3, "a", true)}, notify.French)
	if len(list) != 2 || list[0].ID != "b" || list[1].ID != "a" || list[1].Event != notify.Ended || list[0].Title != "Stockage /data plein à 91 %" {
		t.Errorf("items = %+v", list)
	}
}

func TestTheSecretsOfAChannel(t *testing.T) {
	n := newNode(t)
	box := n.mailbox()
	url := "https://a.example/s3cret"
	c := n.hook("team", url, func(r *ChannelRequest) { r.Address.Secret = "key" })
	if c.Target != "a.example" || !c.Signed || c.Language != notify.French {
		t.Errorf("channel = %+v", c)
	}
	// Without its secrets, the rest changes, and nobody receives a test.
	c = n.hook("team", "", func(r *ChannelRequest) { r.Kinds = []AlertKind{BackupAlert, BackupAlert} })
	if kept, err := n.channel(t.Context(), "team"); err != nil || kept.Config.Address.URL != url || kept.Config.Address.Secret != "key" || len(c.Kinds) != 1 || box.tests(url) != 1 {
		t.Errorf("kept = %+v %v, %d tests", kept.Config, err, box.tests(url))
	}
	// The secret of an address does not go to another one.
	n.hook("team", "https://b.example/x", nil)
	if kept, _ := n.channel(t.Context(), "team"); kept.Config.Address.Secret != "" {
		t.Error("the secret went to another address")
	}
	box.breaks("https://c.example/x", errors.New("c.example refuses the message"))
	_, err := n.PutChannel(t.Context(), ChannelRequest{Name: "team", Address: notify.Address{Kind: notify.Webhook, URL: "https://c.example/x"}})
	n.refuses(instance.CodeInvalid, "nothing is kept", err)
	if kept, _ := n.channel(t.Context(), "team"); kept.Config.Address.URL != "https://b.example/x" {
		t.Error("an address that does not work was kept")
	}

	mail := notify.Mail{Host: "smtp.example.org", Port: 465, Security: notify.TLS, Username: "me", Password: "pw", From: "a@example.org", To: []string{"b@example.org"}}
	put := func(m notify.Mail) error {
		c, err := n.PutChannel(t.Context(), ChannelRequest{Name: "mail", Address: notify.Address{Kind: notify.Email, Mail: m}})
		if c.Mail.Password != "" {
			t.Error("the password came out")
		}
		return err
	}
	if err := put(mail); err != nil {
		t.Fatal(err)
	}
	mail.Password, mail.To = "", []string{"c@example.org"}
	if err := put(mail); err != nil {
		t.Errorf("another recipient: %v", err)
	}
	mail.Host = "smtp.evil.example"
	n.refuses(instance.CodeInvalid, "password", put(mail))

	for _, req := range []ChannelRequest{
		{Name: "Bad name", Address: notify.Address{Kind: notify.Webhook, URL: url}},
		{Name: "x", Address: notify.Address{Kind: "pigeon", URL: url}},
		{Name: "x", Address: notify.Address{Kind: notify.Discord, URL: url}},
		{Name: "x", Address: notify.Address{Kind: notify.Webhook, URL: url}, Kinds: []AlertKind{"weather"}},
		{Name: "x", Address: notify.Address{Kind: notify.Webhook, URL: url}, Language: "de"},
	} {
		if _, err := n.PutChannel(t.Context(), req); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%+v: %v", req, err)
		}
	}

	if err := n.TestChannel(t.Context(), "team"); err != nil || box.tests("https://b.example/x") != 2 {
		t.Errorf("test: %v", err)
	}
	if err := n.DeleteChannel(t.Context(), "team"); err != nil {
		t.Fatal(err)
	}
	n.refuses(instance.CodeNotFound, "no channel", n.TestChannel(t.Context(), "team"))
	if _, err := n.PlanDeleteChannel(t.Context(), "team"); err == nil {
		t.Error("the plan of nothing")
	}
}

func TestEveryAlertHasWords(t *testing.T) {
	for _, kind := range alertKinds {
		a := AlertData{Kind: kind, Instance: "web", Type: instance.Container, Storage: "/data", App: "shop", Script: "docker", Entrypoint: "site", Channel: "team", Action: instance.Start, Error: strings.Repeat("é", 1000)}
		english, _ := a.tell(notify.English)
		french, text := a.tell(notify.French)
		if english == string(kind) || french == string(kind) || english == french || len([]rune(text)) > saidError {
			t.Errorf("%s: %q, %q", kind, english, french)
		}
	}
	for _, action := range []instance.Action{
		instance.Create, instance.Start, instance.Stop, instance.Restart, instance.Delete, instance.Change, instance.Clone, instance.Restore, instance.Adopt,
		instance.Settle, instance.Release, instance.Backup, instance.Recover, instance.Snapshot, instance.Revert, instance.DropSnapshot,
	} {
		if frenchActions[action] == "" {
			t.Errorf("no French word for %s", action)
		}
	}
}

// The token of a bot and its discussion stay when a change does not give them again.
func TestTheTokenOfABot(t *testing.T) {
	n := newNode(t)
	n.mailbox()
	const token = "123456:s3cret-s3cret"
	put := func(address notify.Address) (Channel, error) {
		return n.PutChannel(t.Context(), ChannelRequest{Name: "bot", Address: address})
	}
	c, err := put(notify.Address{Kind: notify.Telegram, Secret: " " + token, Chat: "42 ", URL: "https://example.org"})
	if err != nil || c.Target != "42" || c.Chat != "42" {
		t.Fatalf("channel = %+v, %v", c, err)
	}
	if c, err = put(notify.Address{Kind: notify.Telegram, Chat: "-100"}); err != nil || c.Chat != "-100" {
		t.Errorf("another discussion = %+v, %v", c, err)
	}
	if _, err := put(notify.Address{Kind: notify.Telegram}); err != nil {
		t.Error(err)
	}
	kept, err := n.channel(t.Context(), "bot")
	if a := kept.Config.Address; err != nil || a.Secret != token || a.Chat != "-100" || a.URL != "" {
		t.Errorf("kept = %+v, %v", a, err)
	}
	// Another kind takes nothing from the bot.
	c, err = put(notify.Address{Kind: notify.Ntfy, URL: "https://ntfy.example.org/alerts", Chat: "1"})
	if err != nil || c.Signed || c.Chat != "" || c.Target != "ntfy.example.org" {
		t.Errorf("ntfy = %+v, %v", c, err)
	}
	if _, err := put(notify.Address{Kind: notify.Telegram, Chat: "42"}); err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("a bot without its token: %v", err)
	}
}

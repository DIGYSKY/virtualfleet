package core

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/notify"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	gatherFor    = 15 * time.Second // alerts that come together make one message
	noticeKept   = 24 * time.Hour
	noticesAtime = 200
	senderCheck  = time.Minute
	// tooManyFailures in a row open an alert.
	tooManyFailures = 3
	maxChannels     = 20
)

// retries are the waits after a failure. The last one repeats.
var retries = []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

// alertKinds are those that a channel can choose.
var alertKinds = []AlertKind{
	StoppedAlert, HealthAlert, DriftAlert, StorageAlert, MemoryAlert, OperationAlert, CertificateAlert, EntrypointAlert,
	DeploymentAlert, RepositoryAlert, VersionAlert, SuggestionAlert, ScriptAlert, RoutineAlert,
	SubdomainAlert, FirewallAlert, BackupAlert, ChannelAlert, ConnectionsAlert, ImageAlert, SecurityAlert,
}

// Channel is where the alerts are told. Its secrets never come out.
type Channel struct {
	Name     string
	Kind     notify.Kind
	Target   string      // where the messages go, without what would let anyone send some
	Signed   bool        // a secret is kept: it signs a webhook, or is a token
	Chat     string      // of Telegram
	Mail     notify.Mail // without its password
	Kinds    []AlertKind // all of them when empty
	OnlyNew  bool
	Paused   bool
	Language notify.Language

	SentAt       time.Time
	Error        string // of the last attempt
	FailingSince time.Time
}

// ChannelRequest describes a channel. What is secret keeps its value when it is absent.
type ChannelRequest struct {
	Name     string
	Address  notify.Address
	Kinds    []AlertKind
	OnlyNew  bool
	Paused   bool
	Language notify.Language
}

func describeChannel(c store.Channel) Channel {
	mail := c.Config.Address.Mail
	mail.Password = ""
	out := Channel{
		Name: c.Name, Kind: c.Config.Address.Kind, Target: c.Config.Address.Target(), Signed: c.Config.Address.Secret != "", Chat: c.Config.Address.Chat, Mail: mail,
		OnlyNew: c.Config.OnlyNew, Paused: c.Config.Paused, Language: c.Config.Language,
		SentAt: c.SentAt, Error: c.Error, FailingSince: c.FailingSince,
	}
	for _, k := range c.Config.Kinds {
		out.Kinds = append(out.Kinds, AlertKind(k))
	}
	return out
}

// Channels lists where the alerts are told.
func (s *Service) Channels(ctx context.Context) ([]Channel, error) {
	list, err := s.store.Channels(ctx)
	out := make([]Channel, 0, len(list))
	for _, c := range list {
		out = append(out, describeChannel(c))
	}
	return out, err
}

func (s *Service) channel(ctx context.Context, name string) (store.Channel, error) {
	list, err := s.store.Channels(ctx)
	if err != nil {
		return store.Channel{}, err
	}
	for _, c := range list {
		if c.Name == name {
			return c, nil
		}
	}
	return store.Channel{}, instance.Errorf(instance.CodeNotFound, "there is no channel named %q", name)
}

// PutChannel keeps a channel, or changes the one that has its name. When what it takes
// to reach it changes, a test message must go through first.
func (s *Service) PutChannel(ctx context.Context, req ChannelRequest) (Channel, error) {
	if err := checkName("name", req.Name); err != nil {
		return Channel{}, err
	}
	s.sender.changes.Lock()
	defer s.sender.changes.Unlock()
	list, err := s.store.Channels(ctx)
	if err != nil {
		return Channel{}, err
	}
	kept := store.Channel{ID: uuid.NewV4().String(), Name: req.Name, CreatedAt: time.Now().UTC()}
	at := slices.IndexFunc(list, func(c store.Channel) bool { return c.Name == req.Name })
	if at >= 0 {
		kept = list[at]
	} else if len(list) >= maxChannels {
		return Channel{}, invalid("there are already %d channels", maxChannels)
	}
	config, err := checkChannel(req, kept.Config.Address)
	if err != nil {
		return Channel{}, err
	}
	before, after := kept.Config.Address, config.Address
	if same, err := equalJSON(before, after); err != nil {
		return Channel{}, err
	} else if !same {
		if err := s.sender.test(ctx, config); err != nil {
			return Channel{}, invalid("nothing is kept: %s", err)
		}
		kept.Delivery = store.Delivery{SentAt: time.Now().UTC()}
	}
	kept.Config = config
	if err := s.store.PutChannel(ctx, kept); err != nil {
		return Channel{}, err
	}
	s.publish(SettingsEvent, "channel changed")
	s.monitor.wake()
	signal(s.sender.work)
	return describeChannel(kept), nil
}

func equalJSON(a, b any) (bool, error) {
	x, err := json.Marshal(a)
	if err != nil {
		return false, err
	}
	y, err := json.Marshal(b)
	return string(x) == string(y), err
}

// checkChannel completes a request with the secrets that VirtualFleet already has.
func checkChannel(req ChannelRequest, known notify.Address) (store.ChannelConfig, error) {
	a := req.Address
	a.Chat = strings.TrimSpace(a.Chat)
	if a.Kind != notify.Telegram {
		a.Chat = ""
	}
	switch a.Kind {
	case notify.Email:
		a.URL, a.Secret = "", ""
		for i := range a.Mail.To {
			a.Mail.To[i] = strings.TrimSpace(a.Mail.To[i])
		}
		// A password must not go to a server that it was not given for.
		same := known.Mail.Host == a.Mail.Host && known.Mail.Username == a.Mail.Username && known.Mail.Port == a.Mail.Port && known.Mail.Security == a.Mail.Security
		if a.Mail.Password == "" && a.Mail.Username != "" && same {
			a.Mail.Password = known.Mail.Password
		}
	case notify.Telegram:
		a.URL, a.Mail = "", notify.Mail{}
		a.Secret = strings.TrimSpace(a.Secret)
		// The token only goes to Telegram, whatever the discussion.
		if known.Kind == a.Kind {
			if a.Secret == "" {
				a.Secret = known.Secret
			}
			if a.Chat == "" {
				a.Chat = known.Chat
			}
		}
	default:
		a.Mail = notify.Mail{}
		a.URL = strings.TrimSpace(a.URL)
		if known.Kind == a.Kind {
			if a.URL == "" {
				a.URL = known.URL
			}
			if a.Secret == "" && a.URL == known.URL {
				a.Secret = known.Secret
			}
		}
		if a.Kind == notify.Discord || a.Kind == notify.Slack {
			a.Secret = "" // they do not read it
		}
	}
	out := store.ChannelConfig{Address: a, OnlyNew: req.OnlyNew, Paused: req.Paused, Language: req.Language}
	if len(a.URL) > maxCredential || len(a.Secret) > maxCredential || len(a.Mail.Password) > maxCredential {
		return out, invalid("this address or this secret is too long")
	}
	if err := a.Check(); err != nil {
		return out, invalid("%s", err)
	}
	switch out.Language {
	case "":
		out.Language = notify.English
	case notify.English, notify.French:
	default:
		return out, invalid("unknown language %q: use en or fr", out.Language)
	}
	for _, k := range req.Kinds {
		if !slices.Contains(alertKinds, k) {
			return out, invalid("unknown kind of alert %q", k)
		}
		if !slices.Contains(out.Kinds, string(k)) {
			out.Kinds = append(out.Kinds, string(k))
		}
	}
	return out, nil
}

// PlanDeleteChannel says what DeleteChannel would do.
func (s *Service) PlanDeleteChannel(ctx context.Context, name string) (Plan, error) {
	if _, err := s.channel(ctx, name); err != nil {
		return Plan{}, err
	}
	return Plan{Actions: []string{"no longer tell the alerts through " + name}}, nil
}

// DeleteChannel forgets a channel, and what it had to send.
func (s *Service) DeleteChannel(ctx context.Context, name string) error {
	s.sender.changes.Lock()
	defer s.sender.changes.Unlock()
	c, err := s.channel(ctx, name)
	if err != nil {
		return err
	}
	if err := s.store.DeleteChannel(ctx, c.ID); err != nil {
		return err
	}
	s.publish(SettingsEvent, "channel deleted")
	s.monitor.wake()
	return nil
}

// TestChannel sends a test message now.
func (s *Service) TestChannel(ctx context.Context, name string) error {
	c, err := s.channel(ctx, name)
	if err != nil {
		return err
	}
	if err := s.sender.test(ctx, c.Config); err != nil {
		return invalid("the message did not go through: %s", err)
	}
	return nil
}

// notices says who must be told that an alert opened, or ended.
func (w *sentinel) notices(ctx context.Context, a *Alert, ended bool) []store.Notice {
	channels, err := w.store.Channels(ctx)
	if err != nil {
		if ctx.Err() == nil {
			w.log.Error("cannot read the channels", "error", err)
		}
		return nil // the alert itself matters more
	}
	data, err := json.Marshal(a.AlertData)
	if err != nil {
		return nil
	}
	var out []store.Notice
	for _, c := range channels {
		switch {
		case c.Config.Paused, ended && c.Config.OnlyNew,
			len(c.Config.Kinds) > 0 && !slices.Contains(c.Config.Kinds, string(a.Kind)),
			a.Kind == ChannelAlert && a.Channel == c.Name: // it cannot tell that itself
			continue
		}
		out = append(out, store.Notice{ChannelID: c.ID, AlertID: a.ID, Ended: ended, Since: a.Since, Data: data, CreatedAt: time.Now().UTC()})
	}
	return out
}

// sender sends what waits in the state, so that a restart of the server loses nothing.
type sender struct {
	service *Service
	log     *slog.Logger
	work    chan struct{}
	changes sync.Mutex // of the channels

	gather time.Duration
	send   func(context.Context, notify.Address, notify.Message) error
}

func newSender(s *Service, log *slog.Logger) *sender {
	return &sender{service: s, log: log, work: make(chan struct{}, 1), gather: gatherFor, send: func(ctx context.Context, a notify.Address, m notify.Message) error {
		return a.Send(ctx, m)
	}}
}

func (n *sender) run(ctx context.Context) {
	for ctx.Err() == nil {
		wait, err := n.round(ctx, time.Now().UTC())
		if err != nil && ctx.Err() == nil {
			n.log.Error("cannot send the notifications for now", "error", err)
		}
		waitFor(ctx, n.work, wait)
	}
}

// round sends what is due, and says when to look again.
func (n *sender) round(ctx context.Context, now time.Time) (time.Duration, error) {
	state := n.service.store
	list, err := state.Notices(ctx)
	if err != nil || len(list) == 0 {
		return senderCheck, err
	}
	channels, err := state.Channels(ctx)
	if err != nil {
		return senderCheck, err
	}
	var old []int64
	waiting := map[string][]store.Notice{}
	for _, one := range list {
		if now.Sub(one.CreatedAt) > noticeKept {
			old = append(old, one.ID)
			continue
		}
		waiting[one.ChannelID] = append(waiting[one.ChannelID], one)
	}
	if len(old) > 0 {
		n.log.Warn("notifications given up after a day", "count", len(old))
		if err := state.DropNotices(ctx, old); err != nil {
			return senderCheck, err
		}
	}
	wait := senderCheck
	var mu sync.Mutex
	var failures []error
	var wg sync.WaitGroup
	for _, c := range channels {
		mine := waiting[c.ID]
		if len(mine) == 0 {
			continue
		}
		due := mine[0].CreatedAt.Add(n.gather)
		if c.NextAt.After(due) {
			due = c.NextAt
		}
		if left := due.Sub(now); left > 0 {
			wait = min(wait, left)
			continue
		}
		if len(mine) > noticesAtime {
			mine, wait = mine[:noticesAtime], 0
		}
		wg.Go(func() {
			if err := n.deliver(ctx, c, mine); err != nil {
				mu.Lock()
				failures = append(failures, err)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(failures) > 0 {
		wait = senderCheck
	}
	return max(wait, 10*time.Millisecond), errors.Join(failures...)
}

func (n *sender) deliver(ctx context.Context, c store.Channel, list []store.Notice) error {
	message := n.message(ctx, c.Config.Language)
	message.Alerts = items(list, c.Config.Language)
	err := n.send(ctx, c.Config.Address, message)
	if err != nil && ctx.Err() != nil {
		return nil //nolint:nilerr // stopping: it will be sent again
	}
	now := time.Now().UTC()
	if err == nil {
		done := make([]int64, 0, len(list))
		for _, one := range list {
			done = append(done, one.ID)
		}
		return n.record(ctx, c, store.Delivery{SentAt: now}, done)
	}
	d := c.Delivery
	wait := retries[min(d.Attempts, len(retries)-1)]
	if later, ok := errors.AsType[*notify.LaterError](err); ok {
		wait = later.After
	}
	d.Attempts++
	d.Error, d.NextAt = err.Error(), now.Add(wait)
	if d.FailingSince.IsZero() {
		d.FailingSince = now
	}
	n.log.Warn("a notification did not go through", "channel", c.Name, "attempt", d.Attempts, "error", err)
	return n.record(ctx, c, d, nil)
}

func (n *sender) record(ctx context.Context, c store.Channel, d store.Delivery, done []int64) error {
	err := n.service.store.RecordDelivery(ctx, c.ID, d, done)
	if err == nil && (d.Attempts > 0 || c.Attempts > 0) {
		n.service.publish(SettingsEvent, "channel changed")
		n.service.monitor.wake()
	}
	return err
}

func (n *sender) message(ctx context.Context, lang notify.Language) notify.Message {
	out := notify.Message{Node: n.service.agent.Info(ctx).Node, SentAt: time.Now().UTC(), Language: lang, Alerts: []notify.Item{}}
	var access InterfaceSettings
	if err := n.service.store.Setting(ctx, interfaceSetting, &access); err == nil && access.Host != "" {
		out.Link = "https://" + access.Host + "/alerts"
	}
	return out
}

func (n *sender) test(ctx context.Context, c store.ChannelConfig) error {
	message := n.message(ctx, c.Language)
	message.Test = true
	return n.send(ctx, c.Address, message)
}

// items keeps the last word on each alert.
func items(list []store.Notice, lang notify.Language) []notify.Item {
	last := map[string]int64{}
	for _, one := range list {
		last[one.AlertID] = one.ID
	}
	out := []notify.Item{}
	for _, one := range list {
		var data AlertData
		if last[one.AlertID] != one.ID || json.Unmarshal(one.Data, &data) != nil {
			continue
		}
		item := notify.Item{ID: one.AlertID, Event: notify.Opened, Kind: string(data.Kind), Since: one.Since, At: one.CreatedAt, Details: one.Data}
		item.Title, item.Text = data.tell(lang)
		if one.Ended {
			item.Event, item.Text = notify.Ended, "" // what went wrong is over
		}
		out = append(out, item)
	}
	return out
}

func judgeChannels(f *findings, list []store.Channel) {
	for _, c := range list {
		if c.Attempts >= tooManyFailures && !c.Config.Paused {
			key := alertSubject(ChannelAlert, c.ID)
			f.found[key] = AlertData{Kind: ChannelAlert, Channel: c.Name, Error: c.Error}
			f.since[key] = c.FailingSince
		}
	}
}

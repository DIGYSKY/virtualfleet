package api

import (
	"context"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/notify"
)

func (f *fakeService) Channels(context.Context) ([]core.Channel, error) {
	return []core.Channel{{
		Name: "mail", Kind: notify.Email, Target: "b@example.org", Kinds: []core.AlertKind{core.BackupAlert}, Language: notify.French,
		Mail: notify.Mail{Host: "smtp.example.org", Port: 465, Security: notify.TLS, From: "a@example.org", To: []string{"b@example.org"}},
	}, {Name: "team", Kind: notify.Discord, Target: "discord.com", Language: notify.English}}, f.err
}

func (f *fakeService) PutChannel(_ context.Context, req core.ChannelRequest) (core.Channel, error) {
	_, err := f.keep("set channel", req.Name, req.Address.Kind, req.Address.URL, req.Address.Mail.Host, req.Kinds, req.OnlyNew)
	return core.Channel{Name: req.Name, Kind: req.Address.Kind}, err
}

func (f *fakeService) PlanDeleteChannel(_ context.Context, name string) (core.Plan, error) {
	return f.keep("plan delete channel", name)
}

func (f *fakeService) DeleteChannel(_ context.Context, name string) error {
	_, err := f.keep("delete channel", name)
	return err
}

func (f *fakeService) TestChannel(_ context.Context, name string) error {
	_, err := f.keep("test channel", name)
	return err
}

func TestChannelRequests(t *testing.T) {
	mail := `{"type":"email","mail":{"host":"smtp.example.org","port":465,"security":"tls","username":"me","password":"pw","from":"a@b.c","to":["d@e.f"]},"kinds":["backup"],"only_new":true}`
	for _, c := range []struct {
		method, target, body string
		code                 int
		asked, answer        string
	}{
		{"GET", "/channels", "", 200, "", `"mail":{"from":"a@example.org","host":"smtp.example.org","port":465,"security":"tls","to":["b@example.org"]}`},
		{"PUT", "/channels/team", `{"type":"discord","url":"https://discord.com/api/webhooks/1/x"}`, 200, "set channel team discord https://discord.com/api/webhooks/1/x  [] false", `"name":"team"`},
		{"PUT", "/channels/mail", mail, 200, "set channel mail email  smtp.example.org [backup] true", `"type":"email"`},
		{"PUT", "/channels/team", `{"type":"discord","link":"x"}`, 400, "", "link"},
		{"DELETE", "/channels/team?dry_run=true", "", 200, "plan delete channel team", "actions"},
		{"DELETE", "/channels/team", "", 204, "delete channel team", ""},
		{"POST", "/channels/team/test", "", 204, "test channel team", ""},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), c.method, c.target, c.body)
		if rec.Code != c.code || f.request != c.asked || !strings.Contains(rec.Body.String(), c.answer) || strings.Contains(rec.Body.String(), "webhooks") {
			t.Errorf("%s %s = %d %q %s", c.method, c.target, rec.Code, f.request, rec.Body)
		}
	}
}

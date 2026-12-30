package api

import (
	"net/http"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/notify"
)

func toChannel(c core.Channel) apiv1.Channel {
	out := apiv1.Channel{
		Name: c.Name, Type: apiv1.ChannelType(c.Kind), Target: c.Target, Signed: c.Signed, Chat: c.Chat, OnlyNew: c.OnlyNew, Paused: c.Paused,
		Kinds: mapSlice(c.Kinds, func(k core.AlertKind) apiv1.AlertKind { return apiv1.AlertKind(k) }), Language: apiv1.Language(c.Language),
		SentAt: optionalTime(c.SentAt), Error: c.Error, FailingSince: optionalTime(c.FailingSince),
	}
	if m := c.Mail; c.Kind == notify.Email {
		out.Mail = &apiv1.MailServer{Host: m.Host, Port: m.Port, Security: apiv1.MailServerSecurity(m.Security), Username: m.Username, From: m.From, To: m.To}
	}
	return out
}

func (h *handler) ListChannels(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.Channels(r.Context())
	answer(h, w, http.StatusOK, list, err, func(list []core.Channel) apiv1.ChannelList {
		return apiv1.ChannelList{Items: mapSlice(list, toChannel)}
	})
}

func (h *handler) SetChannel(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.ChannelChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("type", string(body.Type)) // the rest holds secrets
	req := core.ChannelRequest{
		Name: name, OnlyNew: body.OnlyNew, Paused: body.Paused, Language: notify.Language(body.Language),
		Address: notify.Address{Kind: notify.Kind(body.Type), URL: body.Url, Secret: body.Secret, Chat: body.Chat},
		Kinds:   mapSlice(body.Kinds, func(k apiv1.AlertKind) core.AlertKind { return core.AlertKind(k) }),
	}
	if m := body.Mail; m != nil {
		req.Address.Mail = notify.Mail{Host: m.Host, Port: m.Port, Security: notify.Security(m.Security), Username: m.Username, Password: m.Password, From: m.From, To: m.To}
	}
	c, err := h.service.PutChannel(r.Context(), req)
	answer(h, w, http.StatusOK, c, err, toChannel)
}

func (h *handler) DeleteChannel(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteChannelParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteChannel(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteChannel(r.Context(), name))
}

func (h *handler) TestChannel(w http.ResponseWriter, r *http.Request, name string) {
	h.answerGone(w, h.service.TestChannel(r.Context(), name))
}

package core

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/notify"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// happening is something that may start routines.
type happening struct {
	event   store.RoutineEvent
	alert   AlertKind         // for an alert
	about   []string          // the names of what it is about
	by      access.Actor      // who caused it, when it is known
	details map[string]string // the variables that the script gets
}

func newHappening(event store.RoutineEvent, details map[string]string, about ...string) happening {
	h := happening{event: event, details: map[string]string{"VF_EVENT": string(event)}}
	for name, value := range details {
		if value != "" {
			h.details[name] = value
		}
	}
	for _, name := range about {
		if name != "" {
			h.about = append(h.about, name)
		}
	}
	return h
}

func ofAlert(event store.RoutineEvent, a AlertData) happening {
	title, text := a.tell(notify.English)
	message := title
	if text != "" {
		message += ": " + text
	}
	h := newHappening(event, map[string]string{
		"VF_ALERT": string(a.Kind), "VF_INSTANCE": a.Instance, "VF_APP": a.App, "VF_ENTRYPOINT": a.Entrypoint,
		"VF_ERROR": a.Error, "VF_MESSAGE": message,
	}, a.Instance, a.App, a.Entrypoint)
	h.alert = a.Kind
	return h
}

func ofRelease(event store.RoutineEvent, a store.App, r store.Release) happening {
	h := newHappening(event, map[string]string{
		"VF_APP": a.Name, "VF_PROJECT": a.Project, "VF_VERSION": strconv.Itoa(r.Number), "VF_COMMIT": r.Commit.Hash, "VF_ERROR": r.Error,
	}, a.Name)
	h.by = r.Actor
	return h
}

func ofBackup(b store.Backup) happening {
	event := store.BackupSuccess
	if b.Status == store.BackupFailed {
		event = store.BackupFailure
	}
	return newHappening(event, map[string]string{"VF_INSTANCE": b.Instance, "VF_BACKUP": b.ID, "VF_ERROR": b.Error}, b.Instance)
}

// waitsFor says whether something starts a routine. What a routine does itself does not
// start it again.
func waitsFor(r store.Routine, h happening) bool {
	c := r.Config
	return !c.Paused && slices.Contains(c.Events, h.event) &&
		(h.alert == "" || len(c.Alerts) == 0 || slices.Contains(c.Alerts, string(h.alert))) &&
		(len(c.About) == 0 || slices.ContainsFunc(h.about, func(name string) bool { return slices.Contains(c.About, name) })) &&
		(h.by.Kind != access.Routine || h.by.Name != r.Name)
}

// happened starts the routines that wait for this. An event is never worth a failure of
// what caused it.
func (m *routines) happened(ctx context.Context, h happening) {
	if h.alert == RoutineAlert { // a routine that fails would start others, or itself
		return
	}
	ctx = context.WithoutCancel(ctx)
	m.changing.Lock()
	defer m.changing.Unlock()
	list, err := m.service.store.Routines(ctx)
	if err != nil {
		m.log.Error("cannot read the routines that wait for an event", "event", h.event, "error", err)
		return
	}
	for _, r := range list {
		if !waitsFor(r, h) {
			continue
		}
		e := newExecution(r.ID, store.OnEvent, time.Now())
		e.Reason, e.Details = string(h.event), h.details
		if err := m.add(ctx, r, &e, time.Time{}); err != nil {
			m.log.Error("cannot start a routine", "routine", r.Name, "event", h.event, "error", err)
		}
	}
	signal(m.work)
}

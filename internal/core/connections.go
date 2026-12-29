package core

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	countEvery = time.Minute
	// The connections go up and down all the time: an alert only ends well under its
	// threshold.
	connectionMargin = 10

	// What the PostgreSQL of the catalog is made of (ADR-0052).
	postgresTemplate = "postgresql"
	postgresService  = "postgres"
	poolService      = "pool"
	poolOption       = "POOL"
)

// Database is a PostgreSQL of the catalog, with its connections.
type Database struct {
	App    string
	Limit  int
	Used   int
	Pooled bool // its PgBouncer is on
	from   map[string]int
	lost   bool // it runs, but does not answer
}

func (d Database) percent() int { return d.Used * 100 / max(d.Limit, 1) }

// census counts the connections of the databases, apart from the other measures: one that
// does not answer must not delay them.
type census struct {
	service *Service
	log     *slog.Logger

	mu     sync.Mutex
	latest map[string]Database // by ID of the app, only those that run
}

func (c *census) run(ctx context.Context) {
	tick := time.NewTicker(countEvery)
	defer tick.Stop()
	for {
		if err := c.round(ctx); err != nil && ctx.Err() == nil {
			c.log.Error("cannot count the connections of the databases", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (c *census) round(ctx context.Context) error {
	apps, err := c.service.store.Apps(ctx)
	if err != nil {
		return err
	}
	apps = slices.DeleteFunc(apps, func(a store.App) bool { return a.Config.Template != postgresTemplate })
	found := map[string]Database{}
	if len(apps) > 0 {
		v, err := c.service.look(ctx)
		if err != nil {
			return err
		}
		before := c.all()
		for _, a := range apps {
			service, _ := serviceOf(a, postgresService)
			i := slices.IndexFunc(v.instances, func(i Instance) bool { return i.ID != "" && i.ID == service.InstanceID })
			if i < 0 {
				continue
			}
			switch one := v.instances[i]; {
			case one.State == instance.Unknown || one.changing:
				if d, ok := before[a.ID]; ok {
					d.lost = true
					found[a.ID] = d
				}
			case one.State == instance.Running && one.Health != instance.Starting:
				found[a.ID] = c.count(ctx, a, one, before[a.ID])
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	c.mu.Lock()
	c.latest = found
	c.mu.Unlock()
	return nil
}

func (c *census) count(ctx context.Context, a store.App, i Instance, before Database) Database {
	_, pooled := serviceOf(a, poolService)
	out := Database{App: a.Name, Pooled: pooled}
	target, err := c.service.store.Managed(ctx, i.ID)
	var got agent.Connections
	if err == nil {
		got, err = c.service.agent.Connections(ctx, target, a.Config.Args["DB_USER"], a.Config.Args["DB_NAME"])
	}
	switch {
	case err != nil:
		if !before.lost && ctx.Err() == nil { // say it once
			c.log.Warn("cannot count the connections of a database", "app", a.Name, "error", err)
		}
		out.Limit, out.Used, out.from, out.lost = before.Limit, before.Used, before.from, true
	case got.Full:
		out.Limit = cmp.Or(before.Limit, 100) // what PostgreSQL does when nobody chooses
		out.Used, out.from = out.Limit, before.from
	default:
		out.Limit, out.Used, out.from = got.Limit, got.Used, got.From
	}
	return out
}

func (c *census) all() map[string]Database {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.latest)
}

func (w *sentinel) judgeConnections(f *findings, list map[string]Database, threshold int) {
	for id, d := range list {
		key := alertSubject(ConnectionsAlert, id)
		open := w.open[key]
		if d.lost {
			if open != nil { // nothing says that it is over
				f.found[key] = open.AlertData
			}
			continue
		}
		limit := threshold
		if open != nil {
			limit = max(threshold-connectionMargin, threshold/2)
		}
		if percent := d.percent(); percent >= limit {
			f.found[key] = AlertData{
				Kind: ConnectionsAlert, App: d.App, Percent: percent, Threshold: threshold, Used: d.Used, Limit: d.Limit, Pooled: d.Pooled,
				Critical: percent >= criticalPercent && threshold < criticalPercent,
			}
		}
	}
}

// DatabaseUse is what a container and its replicas take from a database.
type DatabaseUse struct {
	Database
	Own int // the connections that they have, together
}

// With tells how many connections the database would have with this number of instances,
// if each opens as many as those of now.
func (u DatabaseUse) With(now, count int) int {
	each := (u.Own + now - 1) / max(now, 1)
	return u.Used - u.Own + each*count
}

// databasesOf lists the databases that some instances are connected to without anything
// between them, such as a PgBouncer. They must all be replicas of the same one.
func (s *Service) databasesOf(ctx context.Context, group []Instance) ([]DatabaseUse, error) {
	databases := s.census.all()
	if len(databases) == 0 {
		return nil, nil
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, i := range group {
		ids[i.ID] = true
	}
	var out []DatabaseUse
	for _, a := range apps {
		if !ids[a.InstanceID] && !slices.ContainsFunc(a.Config.Services, func(s store.AppService) bool { return ids[s.InstanceID] }) {
			continue
		}
		for _, l := range a.Config.Links { // the same address may be another container elsewhere
			d, ok := databases[l.AppID]
			if !ok || d.lost || slices.ContainsFunc(out, func(u DatabaseUse) bool { return u.App == d.App }) {
				continue
			}
			use := DatabaseUse{Database: d}
			for _, i := range group {
				for _, address := range i.Addresses {
					use.Own += d.from[address]
				}
			}
			if use.Own > 0 {
				out = append(out, use)
			}
		}
	}
	return out, nil
}

// connectionWarnings says which databases may refuse connections with more instances.
func (s *Service) connectionWarnings(ctx context.Context, group []Instance, count int) ([]string, error) {
	uses, err := s.databasesOf(ctx, group)
	if err != nil || len(uses) == 0 || count <= len(group) {
		return nil, err
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, u := range uses {
		would := u.With(len(group), count)
		if would*100 < settings.Alerts.ConnectionsPercent*u.Limit {
			continue
		}
		text := fmt.Sprintf("with %d instances, the database %s would have about %d connections, and it accepts %d", count, u.App, would, u.Limit)
		if !u.Pooled {
			text += fmt.Sprintf(": its PgBouncer shares them, with \"vfctl set app %s var.%s=true\"", u.App, poolOption)
		}
		out = append(out, text)
	}
	return out, nil
}

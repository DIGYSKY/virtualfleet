package core

import (
	"context"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const settingsKey = "settings"

// Settings is what the user can adjust.
type Settings struct {
	Alerts      AlertSettings `json:"alerts"`
	HistoryDays int           `json:"history_days"` // how long the load is remembered
	// ConsoleIdleMinutes is how long a console stays open when nobody uses it.
	ConsoleIdleMinutes int `json:"console_idle_minutes"`
	// CheckUpdates lets the node look for a new version of VirtualFleet every day.
	CheckUpdates bool `json:"check_updates"`
	// BuildCacheLimit is the room that what the builds of VirtualFleet left may take on
	// each engine, in bytes: no limit when 0.
	BuildCacheLimit int64 `json:"build_cache_limit"`
	// VisitsMonths is how long the visits of the entrypoints are kept, and VisitsLimit the
	// room that they may take, in bytes: the oldest days then go first.
	VisitsMonths int   `json:"visits_months"`
	VisitsLimit  int64 `json:"visits_limit"`
	// VisitsPlaces lets the node download the base that tells where the visitors are.
	VisitsPlaces bool `json:"visits_places"`
}

// AlertSettings says what deserves an alert.
type AlertSettings struct {
	StoragePercent int `json:"storage_percent"`
	MemoryPercent  int `json:"memory_percent"` // of the node
	MemoryMinutes  int `json:"memory_minutes"` // how long it must last
	// ConnectionsPercent is about what each PostgreSQL of the catalog accepts.
	ConnectionsPercent int  `json:"connections_percent"`
	Stopped            bool `json:"stopped"`
	Health             bool `json:"health"`
	Drift              bool `json:"drift"`
	Operation          bool `json:"operation"`
	Certificate        bool `json:"certificate"`
	Entrypoint         bool `json:"entrypoint"`
	Backup             bool `json:"backup"`
	// Image says that a container does not run the latest version of its image.
	Image bool `json:"image"`
	// Security says that something serious exposes the node.
	Security bool `json:"security"`
}

// SettingsChange holds the new values. What is nil does not change.
type SettingsChange struct {
	StoragePercent, MemoryPercent, MemoryMinutes *int
	ConnectionsPercent                           *int
	Stopped, Health, Drift                       *bool
	Operation, Certificate, Entrypoint, Backup   *bool
	Image, Security                              *bool
	HistoryDays                                  *int
	ConsoleIdleMinutes                           *int
	CheckUpdates                                 *bool
	BuildCacheLimit                              *int64
	VisitsMonths                                 *int
	VisitsLimit                                  *int64
	VisitsPlaces                                 *bool
	Interface                                    *InterfaceChange
	Heartbeat                                    *HeartbeatChange
}

func defaultSettings() Settings {
	return Settings{
		Alerts: AlertSettings{
			StoragePercent: 85, MemoryPercent: 90, MemoryMinutes: 5, ConnectionsPercent: 80, Stopped: true, Health: true, Drift: true,
			Operation: true, Certificate: true, Entrypoint: true, Backup: true, Image: true, Security: true,
		},
		HistoryDays: 365, ConsoleIdleMinutes: 30, CheckUpdates: true, BuildCacheLimit: defaultBuildCacheLimit,
		VisitsMonths: 13, VisitsLimit: defaultVisitsLimit, VisitsPlaces: true,
	}
}

const (
	defaultBuildCacheLimit = 10 << 30
	defaultVisitsLimit     = 500 << 20
)

// The bounds of the settings.
const (
	maxPercent     = 99
	maxMinutes     = 24 * 60
	maxHistoryDays = 3650
	// The CNIL lets a site keep the measure of its audience for that long.
	maxVisitsMonths = 25
)

// Settings returns what the user chose, or the defaults.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	out := defaultSettings()
	err := s.store.Setting(ctx, settingsKey, &out)
	return out, err
}

// ChangeSettings changes some settings and returns all of them.
func (s *Service) ChangeSettings(ctx context.Context, change SettingsChange) (Settings, error) {
	for _, n := range []struct {
		what  string
		value *int
		limit int
	}{
		{"the storage threshold", change.StoragePercent, maxPercent},
		{"the memory threshold", change.MemoryPercent, maxPercent},
		{"the duration of the memory alert, in minutes,", change.MemoryMinutes, maxMinutes},
		{"the threshold of the connections", change.ConnectionsPercent, maxPercent},
		{"the history, in days,", change.HistoryDays, maxHistoryDays},
		{"how long the visits are kept, in months,", change.VisitsMonths, maxVisitsMonths},
		{"the idle time of the consoles, in minutes,", change.ConsoleIdleMinutes, maxMinutes},
	} {
		if n.value != nil && (*n.value < 1 || *n.value > n.limit) {
			return Settings{}, invalid("%s must be between 1 and %d", n.what, n.limit)
		}
	}
	if limit := change.BuildCacheLimit; limit != nil && *limit < 0 {
		return Settings{}, invalid("the limit of the build cache cannot be negative")
	}
	if limit := change.VisitsLimit; limit != nil && *limit < minVisitRoom {
		return Settings{}, invalid("the visits need %d MiB at least", minVisitRoom>>20)
	}
	if change.Heartbeat != nil {
		if err := s.changeHeartbeat(ctx, *change.Heartbeat); err != nil {
			return Settings{}, err
		}
	}
	if change.Interface != nil {
		if err := s.changeInterface(ctx, *change.Interface); err != nil {
			return Settings{}, err
		}
	}
	s.settingsLock.Lock() // two changes at once must both be kept
	defer s.settingsLock.Unlock()
	out, err := s.Settings(ctx)
	if err != nil {
		return out, err
	}
	set(&out.Alerts.StoragePercent, change.StoragePercent)
	set(&out.Alerts.MemoryPercent, change.MemoryPercent)
	set(&out.Alerts.MemoryMinutes, change.MemoryMinutes)
	set(&out.Alerts.ConnectionsPercent, change.ConnectionsPercent)
	set(&out.Alerts.Stopped, change.Stopped)
	set(&out.Alerts.Health, change.Health)
	set(&out.Alerts.Drift, change.Drift)
	set(&out.Alerts.Operation, change.Operation)
	set(&out.Alerts.Certificate, change.Certificate)
	set(&out.Alerts.Entrypoint, change.Entrypoint)
	set(&out.Alerts.Backup, change.Backup)
	set(&out.Alerts.Image, change.Image)
	set(&out.Alerts.Security, change.Security)
	set(&out.HistoryDays, change.HistoryDays)
	set(&out.ConsoleIdleMinutes, change.ConsoleIdleMinutes)
	set(&out.CheckUpdates, change.CheckUpdates)
	set(&out.BuildCacheLimit, change.BuildCacheLimit)
	set(&out.VisitsMonths, change.VisitsMonths)
	set(&out.VisitsLimit, change.VisitsLimit)
	set(&out.VisitsPlaces, change.VisitsPlaces)
	if err := s.store.SetSetting(ctx, settingsKey, out); err != nil {
		return out, err
	}
	s.monitor.wake()
	signal(s.updater.early)
	if change.BuildCacheLimit != nil {
		s.deployer.trimDue.Store(true)
		s.deployer.wake()
	}
	if change.HistoryDays != nil {
		s.monitor.clean()
	}
	if change.VisitsMonths != nil || change.VisitsLimit != nil {
		signal(s.counter.dirty)
	}
	if change.VisitsPlaces != nil {
		signal(s.counter.places)
	}
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: SettingsEvent, Action: "changed"})
	return out, nil
}

func set[T any](target, value *T) {
	if value != nil {
		*target = *value
	}
}

// keep is how far back the history goes.
func (s Settings) keep() time.Duration { return time.Duration(s.HistoryDays) * 24 * time.Hour }

// wants says whether an instance is supposed to run.
func (i Instance) wants(state instance.State) bool {
	return i.record != nil && i.record.Wanted == state
}

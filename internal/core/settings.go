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
}

// SettingsChange holds the new values. What is nil does not change.
type SettingsChange struct {
	StoragePercent, MemoryPercent, MemoryMinutes *int
	ConnectionsPercent                           *int
	Stopped, Health, Drift                       *bool
	Operation, Certificate, Entrypoint, Backup   *bool
	HistoryDays                                  *int
	ConsoleIdleMinutes                           *int
	CheckUpdates                                 *bool
	Interface                                    *InterfaceChange
}

func defaultSettings() Settings {
	return Settings{
		Alerts: AlertSettings{
			StoragePercent: 85, MemoryPercent: 90, MemoryMinutes: 5, ConnectionsPercent: 80, Stopped: true, Health: true, Drift: true,
			Operation: true, Certificate: true, Entrypoint: true, Backup: true,
		},
		HistoryDays: 365, ConsoleIdleMinutes: 30, CheckUpdates: true,
	}
}

// The bounds of the settings.
const (
	maxPercent     = 99
	maxMinutes     = 24 * 60
	maxHistoryDays = 3650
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
		{"the idle time of the consoles, in minutes,", change.ConsoleIdleMinutes, maxMinutes},
	} {
		if n.value != nil && (*n.value < 1 || *n.value > n.limit) {
			return Settings{}, invalid("%s must be between 1 and %d", n.what, n.limit)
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
	set(&out.HistoryDays, change.HistoryDays)
	set(&out.ConsoleIdleMinutes, change.ConsoleIdleMinutes)
	set(&out.CheckUpdates, change.CheckUpdates)
	if err := s.store.SetSetting(ctx, settingsKey, out); err != nil {
		return out, err
	}
	s.monitor.wake()
	signal(s.updater.early)
	if change.HistoryDays != nil {
		s.monitor.clean()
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

package api

import (
	"cmp"
	"strings"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func toAlert(a core.Alert) apiv1.Alert {
	return apiv1.Alert{
		Id: a.ID, Kind: apiv1.AlertKind(a.Kind), Since: a.Since, SeenAt: optionalTime(a.SeenAt),
		Instance: a.Instance, Type: apiv1.InstanceType(a.Type), Storage: a.Storage,
		Reason: apiv1.AlertReason(a.Reason), ExitCode: a.ExitCode, Restarted: a.Restarted, LastAt: optionalTime(a.LastAt),
		Entrypoint: a.Entrypoint, Action: apiv1.OperationAction(a.Action), Error: a.Error, ExpiresAt: optionalTime(a.ExpiresAt),
		Drift: a.Drift, Percent: a.Percent, Threshold: a.Threshold, Critical: a.Critical,
		App: a.App, Release: a.Release, Script: a.Script, Routine: a.Routine, Execution: a.Execution, Host: a.Host, Schedule: a.Schedule, Destination: a.Destination, Export: a.Export, Trial: a.Trial, Channel: a.Channel,
		Used: a.Used, Limit: a.Limit, Pooled: a.Pooled,
		Agent: a.Agent, Approval: a.Approval, Request: a.Request, Target: a.Target,
		Images: names(a.Images), Containers: names(a.Containers), Points: names(a.Points),
	}
}

// names splits a list that an alert keeps in one string.
func names(list string) []string {
	if list == "" {
		return nil
	}
	return strings.Split(list, ", ")
}

var errTwoCertificates = instance.Errorf(instance.CodeInvalid, "give either an automatic certificate, or a certificate with its key")

func toSettings(s core.Settings, access core.InterfaceAccess, sign core.Heartbeat) apiv1.Settings {
	return apiv1.Settings{
		HistoryDays: s.HistoryDays, ConsoleIdleMinutes: s.ConsoleIdleMinutes, CheckUpdates: s.CheckUpdates,
		BuildCacheLimit: s.BuildCacheLimit, VisitsMonths: s.VisitsMonths, VisitsLimit: s.VisitsLimit, VisitsPlaces: s.VisitsPlaces,
		Heartbeat: apiv1.Heartbeat{
			Host: sign.Host, EveryMinutes: sign.EveryMinutes, SentAt: optionalTime(sign.SentAt), Error: sign.Error, FailingSince: optionalTime(sign.FailingSince),
		},
		Interface: apiv1.InterfaceAccess{
			Host: access.Host, Source: apiv1.InterfaceAccessSource(cmp.Or(access.Source, core.SourceVirtualFleet)), Problem: access.Problem,
			Certificate: toCertificate(access.Certificate), Authority: access.Authority, Open: access.Open, Reach: toReach(access.Reach),
		},
		Alerts: apiv1.AlertSettings{
			StoragePercent: s.Alerts.StoragePercent, MemoryPercent: s.Alerts.MemoryPercent, MemoryMinutes: s.Alerts.MemoryMinutes,
			ConnectionsPercent: s.Alerts.ConnectionsPercent,
			Stopped:            s.Alerts.Stopped, Health: s.Alerts.Health, Drift: s.Alerts.Drift,
			Operation: s.Alerts.Operation, Certificate: s.Alerts.Certificate, Entrypoint: s.Alerts.Entrypoint, Backup: s.Alerts.Backup,
			Image: s.Alerts.Image, Security: s.Alerts.Security,
		},
	}
}

func fromSettings(c apiv1.SettingsChange) (core.SettingsChange, error) {
	out := core.SettingsChange{
		HistoryDays: c.HistoryDays, ConsoleIdleMinutes: c.ConsoleIdleMinutes, CheckUpdates: c.CheckUpdates, BuildCacheLimit: c.BuildCacheLimit,
		VisitsMonths: c.VisitsMonths, VisitsLimit: c.VisitsLimit, VisitsPlaces: c.VisitsPlaces,
	}
	if a := c.Alerts; a != nil {
		out.StoragePercent, out.MemoryPercent, out.MemoryMinutes = a.StoragePercent, a.MemoryPercent, a.MemoryMinutes
		out.ConnectionsPercent = a.ConnectionsPercent
		out.Stopped, out.Health, out.Drift = a.Stopped, a.Health, a.Drift
		out.Operation, out.Certificate, out.Entrypoint, out.Backup = a.Operation, a.Certificate, a.Entrypoint, a.Backup
		out.Image, out.Security = a.Image, a.Security
	}
	if h := c.Heartbeat; h != nil {
		out.Heartbeat = &core.HeartbeatChange{URL: h.Url, EveryMinutes: h.EveryMinutes}
	}
	i := c.Interface
	if i == nil {
		return out, nil
	}
	out.Interface = &core.InterfaceChange{Host: i.Host, Open: i.Open}
	if from := i.Certificate; from != nil {
		switch given := from.Chain != "" || from.Key != ""; {
		case given && from.Auto:
			return out, errTwoCertificates
		case given:
			out.Interface.Keys = &traffic.KeyPair{Chain: []byte(from.Chain), Key: []byte(from.Key)}
		case from.Auto:
			out.Interface.Source = new(core.SourceAuto)
		default:
			out.Interface.Source = new(core.SourceVirtualFleet)
		}
	}
	return out, nil
}

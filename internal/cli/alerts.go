package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

func listAlerts(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListAlertsWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		if len(resp.JSON200.Items) == 0 {
			_, _ = fmt.Fprintln(w, "Nothing to report.")
			return
		}
		rows := [][]string{{"ID", "SINCE", "SEEN", "ALERT"}}
		for _, a := range resp.JSON200.Items {
			seen := ""
			if a.SeenAt != nil {
				seen = "yes"
			}
			rows = append(rows, []string{a.Id, moment(&a.Since), seen, describeAlert(a)})
		}
		table(w, rows)
	})
}

func describeAlert(a apiv1.Alert) string {
	switch a.Kind {
	case apiv1.AlertStorage:
		return fmt.Sprintf("storage %s is %d%% full, over %d%%", a.Storage, a.Percent, a.Threshold)
	case apiv1.AlertMemory:
		return fmt.Sprintf("the node uses %d%% of its memory, over %d%%", a.Percent, a.Threshold)
	case apiv1.AlertHealth:
		return fmt.Sprintf("the health check of %s fails", a.Instance)
	case apiv1.AlertDrift:
		return fmt.Sprintf("%s is not as asked: %s", a.Instance, a.Drift)
	case apiv1.AlertOperation:
		return fmt.Sprintf("%s %s failed: %s", a.Action, a.Instance, a.Error)
	case apiv1.AlertEntrypoint:
		if a.Entrypoint == "" {
			return "the interface of VirtualFleet does not answer on its domain: " + a.Error
		}
		if a.Error != "" {
			return fmt.Sprintf("the entrypoint %s is closed: %s", a.Entrypoint, a.Error)
		}
		return fmt.Sprintf("no instance answers behind the entrypoint %s", a.Entrypoint)
	case apiv1.AlertCertificate:
		return describeCertificateAlert(a)
	case apiv1.AlertStopped:
		text := a.Instance + " stopped unexpectedly"
		if a.Restarted {
			text = a.Instance + " stopped and restarted by itself"
		}
		switch a.Reason {
		case apiv1.ReasonOutOfMemory:
			text += ": out of memory"
		case apiv1.ReasonError:
			text += ": exit code " + strconv.Itoa(a.ExitCode)
		case apiv1.ReasonCrash:
			text += ": crash"
		}
		return text
	case apiv1.AlertDeployment:
		return fmt.Sprintf("version %d of %s did not go online: see \"vfctl deploy-log %s %d\"", a.Release, a.App, a.App, a.Release)
	case apiv1.AlertRepository:
		return fmt.Sprintf("the repository of %s cannot be read: see \"vfctl status app %s\"", a.App, a.App)
	case apiv1.AlertVersion:
		return fmt.Sprintf("a new version of %s waits: accept it with \"vfctl deploy %s\"", a.App, a.App)
	case apiv1.AlertSuggestion:
		return fmt.Sprintf("the Dockerfile of %s asks for other settings: see \"vfctl suggestions %s\"", a.App, a.App)
	case apiv1.AlertScript:
		return fmt.Sprintf("the script %s failed in %s: see \"vfctl script-log %s %s\"", a.Script, a.Instance, a.Instance, a.Script)
	case apiv1.AlertRoutine:
		return fmt.Sprintf("the routine %s failed: see \"vfctl routine-log %s %d\"", a.Routine, a.Routine, a.Execution)
	case apiv1.AlertSubdomain:
		if a.Error == "" {
			return fmt.Sprintf("the records of %s were changed at the provider: \"vfctl repair %s\" puts them back", a.Host, a.Host)
		}
		return fmt.Sprintf("the subdomain %s cannot be changed: %s", a.Host, a.Error)
	case apiv1.AlertFirewall:
		return "the firewall does not protect the VMs that ask for it: " + a.Error
	case apiv1.AlertBackup:
		if a.Instance == "" {
			return fmt.Sprintf("the backups of the schedule %s cannot run: %s", a.Schedule, a.Error)
		}
		if a.Trial {
			return fmt.Sprintf("a copy of %s made from its backup, without any network, does not work: %s", a.Instance, a.Error)
		}
		if a.Export {
			return fmt.Sprintf("the last backup of %s has no export: %s", a.Instance, a.Error)
		}
		return fmt.Sprintf("the last backup of %s failed, or is damaged: %s", a.Instance, a.Error)
	case apiv1.AlertChannel:
		return fmt.Sprintf("the notifications no longer go through %s: %s", a.Channel, a.Error)
	case apiv1.AlertImage:
		text := fmt.Sprintf("a newer version exists for %s, used by %s", strings.Join(a.Images, ", "), strings.Join(a.Containers, ", "))
		if len(a.Images) > 0 {
			text += fmt.Sprintf(": \"vfctl update-image %s\" replaces them", a.Images[0])
		}
		return text
	case apiv1.AlertSecurity:
		return "something serious exposes the node: see \"vfctl security\""
	case apiv1.AlertConnections:
		text := fmt.Sprintf("the database %s has %d of its %d connections", a.App, a.Used, a.Limit)
		if !a.Pooled {
			text += fmt.Sprintf(": \"vfctl set app %s var.POOL=true\", then \"vfctl deploy %s\", share them with PgBouncer", a.App, a.App)
		}
		return text
	case apiv1.AlertApproval:
		return fmt.Sprintf("the agent %s waits for a person to accept what it asks for: see \"vfctl requests %s\"", a.Agent, a.Approval)
	default: // from a newer server
		return strings.TrimSpace(string(a.Kind) + " " + a.Instance + a.Storage)
	}
}

func describeCertificateAlert(a apiv1.Alert) string {
	whose := "the entrypoint " + a.Entrypoint
	if a.Entrypoint == "" {
		whose = "the domain of the interface"
	}
	text := whose + " has no certificate"
	if a.ExpiresAt != nil {
		text = "the certificate of " + whose + map[bool]string{true: " expired ", false: " expires "}[a.Critical] + moment(a.ExpiresAt)
	}
	if a.Error != "" {
		text += ": " + a.Error
	}
	return text
}

func newAckCommand() *cobra.Command {
	var conn connection
	var undo bool
	cmd := &cobra.Command{
		Use:     "ack ID...",
		Short:   "Hide alerts that you know about, until they change or come back",
		Example: "  vfctl list alert\n  vfctl ack 1f0c93ab\n  vfctl ack 1f0c93ab --undo",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := conn.open()
			if err != nil {
				return err
			}
			var failures []error
			for _, id := range args {
				if undo {
					resp, err := c.ShowAlertWithResponse(cmd.Context(), id)
					if err != nil {
						return client.Check(err, nil, nil)
					}
					failures = append(failures, client.Check(nil, resp.HTTPResponse, resp.JSONDefault))
					continue
				}
				resp, err := c.HideAlertWithResponse(cmd.Context(), id)
				if err != nil {
					return client.Check(err, nil, nil)
				}
				failures = append(failures, client.Check(nil, resp.HTTPResponse, resp.JSONDefault))
			}
			return errors.Join(failures...)
		},
	}
	conn.addFlags(cmd)
	cmd.Flags().BoolVar(&undo, "undo", false, "show the alerts again")
	return cmd
}

// setting is one "key=value" of "vfctl settings".
type setting struct {
	key  string
	hint string
	show func(apiv1.Settings) string // nil for what is only given
	set  func(*apiv1.SettingsChange, string) error
}

var settings = []setting{
	{
		"storage-alert", "85%",
		func(s apiv1.Settings) string { return strconv.Itoa(s.Alerts.StoragePercent) + "%" },
		func(c *apiv1.SettingsChange, v string) error { return setPercent(&c.Alerts.StoragePercent, v) },
	},
	{
		"memory-alert", "90%",
		func(s apiv1.Settings) string { return strconv.Itoa(s.Alerts.MemoryPercent) + "%" },
		func(c *apiv1.SettingsChange, v string) error { return setPercent(&c.Alerts.MemoryPercent, v) },
	},
	{
		"memory-alert-after", "5m",
		func(s apiv1.Settings) string { return strconv.Itoa(s.Alerts.MemoryMinutes) + "m" },
		func(c *apiv1.SettingsChange, v string) error { return setMinutes(&c.Alerts.MemoryMinutes, v) },
	},
	{
		"connections-alert", "80%, of those that a PostgreSQL of the catalog accepts",
		func(s apiv1.Settings) string { return strconv.Itoa(s.Alerts.ConnectionsPercent) + "%" },
		func(c *apiv1.SettingsChange, v string) error { return setPercent(&c.Alerts.ConnectionsPercent, v) },
	},
	{
		"stop-alert", "on or off",
		func(s apiv1.Settings) string { return onOff(s.Alerts.Stopped) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.Alerts.Stopped, v) },
	},
	{
		"health-alert", "on or off",
		func(s apiv1.Settings) string { return onOff(s.Alerts.Health) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.Alerts.Health, v) },
	},
	{
		"drift-alert", "on or off",
		func(s apiv1.Settings) string { return onOff(s.Alerts.Drift) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.Alerts.Drift, v) },
	},
	{
		"operation-alert", "on or off",
		func(s apiv1.Settings) string { return onOff(s.Alerts.Operation) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.Alerts.Operation, v) },
	},
	{
		"certificate-alert", "on or off",
		func(s apiv1.Settings) string { return onOff(s.Alerts.Certificate) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.Alerts.Certificate, v) },
	},
	{
		"entrypoint-alert", "on or off",
		func(s apiv1.Settings) string { return onOff(s.Alerts.Entrypoint) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.Alerts.Entrypoint, v) },
	},
	{
		"backup-alert", "on or off",
		func(s apiv1.Settings) string { return onOff(s.Alerts.Backup) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.Alerts.Backup, v) },
	},
	{
		"image-alert", "on or off; while on, the registries are asked once a day",
		func(s apiv1.Settings) string { return onOff(s.Alerts.Image) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.Alerts.Image, v) },
	},
	{
		"security-alert", "on or off, when something serious exposes the node",
		func(s apiv1.Settings) string { return onOff(s.Alerts.Security) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.Alerts.Security, v) },
	},
	{
		"history", "30d, 1y; what is older is erased at once",
		func(s apiv1.Settings) string { return strconv.Itoa(s.HistoryDays) + "d" },
		func(c *apiv1.SettingsChange, v string) error {
			n, err := parseDays(v)
			if err != nil {
				return err
			}
			c.HistoryDays = &n
			return nil
		},
	},
	{
		"console-idle", "30m, before a console that nobody uses is closed",
		func(s apiv1.Settings) string { return strconv.Itoa(s.ConsoleIdleMinutes) + "m" },
		func(c *apiv1.SettingsChange, v string) error { return setMinutes(&c.ConsoleIdleMinutes, v) },
	},
	{
		"update-check", "on to look for a new version of VirtualFleet every day, or off",
		func(s apiv1.Settings) string { return onOff(s.CheckUpdates) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.CheckUpdates, v) },
	},
	{
		"build-cache-limit", "10G, the room that the cache of the builds of VirtualFleet may take on each engine; off for no limit",
		func(s apiv1.Settings) string { return cacheLimit(s.BuildCacheLimit) },
		func(c *apiv1.SettingsChange, v string) error { return setCacheLimit(&c.BuildCacheLimit, v) },
	},
	{
		"visits-history", "13mo, how long the visits of the entrypoints are kept: 25mo at most",
		func(s apiv1.Settings) string { return strconv.Itoa(s.VisitsMonths) + "mo" },
		func(c *apiv1.SettingsChange, v string) error {
			text, found := strings.CutSuffix(v, "mo")
			if err := setNumber(&c.VisitsMonths, text); err != nil || !found {
				return errors.New("use a number of months, such as 13mo")
			}
			return nil
		},
	},
	{
		"visits-limit", "500M, the room that the visits may take: the oldest days then go first",
		func(s apiv1.Settings) string { return units.FormatSize(s.VisitsLimit) },
		func(c *apiv1.SettingsChange, v string) error {
			bytes, err := units.ParseSize(v)
			c.VisitsLimit = &bytes
			return err
		},
	},
	{
		"visits-places", "on to tell the country, the city and the provider of the visitors, with the base of DB-IP that the node downloads, or off",
		func(s apiv1.Settings) string { return onOff(s.VisitsPlaces) },
		func(c *apiv1.SettingsChange, v string) error { return setSwitch(&c.VisitsPlaces, v) },
	},
	{
		"heartbeat-file", "a file that holds the address that a monitor outside the node gave, or /dev/stdin", nil,
		func(c *apiv1.SettingsChange, v string) error {
			address, err := readSecret(v)
			if err != nil {
				return err
			}
			setHeartbeat(c).Url = &address
			return nil
		},
	},
	{
		"heartbeat", "off to no longer send a sign of life; heartbeat-file= gives its address",
		func(s apiv1.Settings) string { return describeHeartbeat(s.Heartbeat) },
		func(c *apiv1.SettingsChange, v string) error {
			if v != "off" {
				return errors.New("use heartbeat=off, or heartbeat-file= to give the address")
			}
			setHeartbeat(c).Url = new(string)
			return nil
		},
	},
	{
		"heartbeat-every", "5m, between two signs of life",
		func(s apiv1.Settings) string { return strconv.Itoa(s.Heartbeat.EveryMinutes) + "m" },
		func(c *apiv1.SettingsChange, v string) error { return setMinutes(&setHeartbeat(c).EveryMinutes, v) },
	},
	{
		"domain", "of the web interface, on port 443; nothing after = to have none",
		func(s apiv1.Settings) string { return cmp.Or(s.Interface.Host, "-") },
		func(c *apiv1.SettingsChange, v string) error {
			return setInterface(c, func(i *apiv1.InterfaceChange) { i.Host = &v })
		},
	},
	{
		"internet", "on lets the Internet reach this domain, and asks every account for the double authentication there; off for the local network only",
		func(s apiv1.Settings) string {
			i := s.Interface
			if i.Open && i.Reach != nil {
				return "on, " + reachable(i.Host, i.Reach)
			}
			return onOff(i.Open)
		},
		func(c *apiv1.SettingsChange, v string) error {
			var open *bool
			if err := setSwitch(&open, v); err != nil {
				return err
			}
			return setInterface(c, func(i *apiv1.InterfaceChange) { i.Open = open })
		},
	},
	{
		"tls", "auto for a certificate from Let's Encrypt on this domain, or virtualfleet for its own",
		describeInterface,
		func(c *apiv1.SettingsChange, v string) error {
			if v != "auto" && v != "virtualfleet" {
				return errors.New("use auto or virtualfleet, or cert= and key= for a certificate of yours")
			}
			return setCertificate(c, func(s *apiv1.CertificateSource) { s.Auto = v == "auto" })
		},
	},
	{
		"cert", "your certificate for this domain and the intermediate ones, a file in PEM", nil,
		func(c *apiv1.SettingsChange, v string) error {
			return setPEM(c, v, func(s *apiv1.CertificateSource) *string { return &s.Chain })
		},
	},
	{
		"key", "the key of this certificate, a file in PEM", nil,
		func(c *apiv1.SettingsChange, v string) error {
			return setPEM(c, v, func(s *apiv1.CertificateSource) *string { return &s.Key })
		},
	},
}

func setHeartbeat(c *apiv1.SettingsChange) *apiv1.HeartbeatChange {
	if c.Heartbeat == nil {
		c.Heartbeat = &apiv1.HeartbeatChange{}
	}
	return c.Heartbeat
}

// describeHeartbeat says where the sign of life goes, and whether it goes.
func describeHeartbeat(h apiv1.Heartbeat) string {
	switch {
	case h.Host == "":
		return "off"
	case h.Error != "":
		return h.Host + ", failing since " + moment(h.FailingSince) + ": " + clean(h.Error)
	default:
		return h.Host + ", sent " + moment(h.SentAt)
	}
}

func setInterface(c *apiv1.SettingsChange, set func(*apiv1.InterfaceChange)) error {
	if c.Interface == nil {
		c.Interface = &apiv1.InterfaceChange{}
	}
	set(c.Interface)
	return nil
}

func setCertificate(c *apiv1.SettingsChange, set func(*apiv1.CertificateSource)) error {
	return setInterface(c, func(i *apiv1.InterfaceChange) {
		if i.Certificate == nil {
			i.Certificate = &apiv1.CertificateSource{}
		}
		set(i.Certificate)
	})
}

func setPEM(c *apiv1.SettingsChange, path string, field func(*apiv1.CertificateSource) *string) error {
	data, err := readOwn(path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return fmt.Errorf("%s is empty", path)
	}
	return setCertificate(c, func(s *apiv1.CertificateSource) { *field(s) = string(data) })
}

// describeInterface says which certificate the interface has, and what is wrong.
func describeInterface(s apiv1.Settings) string {
	i := s.Interface
	if i.Host == "" {
		return string(i.Source)
	}
	out := string(i.Source)
	if c := i.Certificate; c != nil {
		out += ", " + string(c.State)
		if c.ExpiresAt != nil {
			out += ", until " + moment(c.ExpiresAt)
		}
		if c.Failure != "" {
			out += ": " + c.Failure
		}
	}
	if i.Problem != "" {
		out += " (closed: " + i.Problem + ")"
	}
	return out
}

// exposed is what to know once the interface is open to the Internet.
const exposed = `Warning: anyone on the Internet can now see the login page on https://%s, and an administrator who
logs in there controls the whole machine. Every account needs the double authentication on this address. The
administration token, the invitations and the first account only work by the local address, which stays open.
To close it: vfctl settings internet=off

`

func setMinutes(target **int, value string) error {
	d, err := time.ParseDuration(value)
	if err != nil || d < 0 || d%time.Minute != 0 {
		return errors.New("use whole minutes, such as 5m")
	}
	minutes := int(d / time.Minute)
	*target = &minutes
	return nil
}

func setPercent(target **int, value string) error {
	n, err := strconv.Atoi(strings.TrimSuffix(value, "%"))
	if err != nil {
		return errors.New("use a percentage, such as 85")
	}
	*target = &n
	return nil
}

func cacheLimit(bytes int64) string {
	if bytes == 0 {
		return "off"
	}
	return units.FormatSize(bytes)
}

func setCacheLimit(target **int64, value string) error {
	var bytes int64
	if value != "off" {
		var err error
		if bytes, err = units.ParseSize(value); err != nil || bytes < 1<<30 {
			return errors.New("use a size of 1G at least, such as 10G, or off")
		}
	}
	*target = &bytes
	return nil
}

func setSwitch(target **bool, value string) error {
	on := value == "on"
	if !on && value != "off" {
		return errors.New("use on or off")
	}
	*target = &on
	return nil
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func newSettingsCommand() *cobra.Command {
	var conn connection
	var out output
	var help strings.Builder
	keys := make([]string, 0, len(settings))
	for _, s := range settings {
		_, _ = fmt.Fprintf(&help, "\n  %-20s %s", s.key, s.hint)
		keys = append(keys, s.key)
	}
	cmd := &cobra.Command{
		Use:     "settings [key=value ...]",
		Short:   "Show or change the settings of the server",
		Long:    "Show the settings of the server, or change those that are given:\n" + help.String(),
		Example: "  vfctl settings\n  vfctl settings storage-alert=80 history=1y\n  vfctl settings domain=virtualfleet.example.org tls=auto\n  vfctl settings internet=on",
		RunE: func(cmd *cobra.Command, args []string) error {
			change := apiv1.SettingsChange{Alerts: &apiv1.AlertSettingsChange{}}
			for _, arg := range args {
				key, value, ok := strings.Cut(arg, "=")
				i := slices.Index(keys, key)
				if !ok || i < 0 {
					return usageError{fmt.Errorf("unexpected argument %q: use key=value, with %s", arg, strings.Join(keys, ", "))}
				}
				if err := settings[i].set(&change, value); err != nil {
					return usageError{fmt.Errorf("%s: %w", key, err)}
				}
			}
			c, err := conn.open()
			if err != nil {
				return err
			}
			current, err := changeSettings(cmd, c, change, len(args) > 0)
			if err != nil {
				return err
			}
			if i := change.Interface; i != nil && i.Open != nil && *i.Open {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), exposed, current.Interface.Host)
			}
			return out.print(cmd.OutOrStdout(), current, func(w io.Writer) {
				rows := make([][]string, 0, len(settings))
				for _, s := range settings {
					if s.show == nil {
						continue
					}
					rows = append(rows, []string{s.key, s.show(*current)})
				}
				table(w, rows)
			})
		},
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
			completions := make([]cobra.Completion, 0, len(settings))
			for _, s := range settings {
				completions = append(completions, cobra.CompletionWithDesc(s.key+"=", s.hint))
			}
			return completions, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}

func changeSettings(cmd *cobra.Command, c *client.Client, change apiv1.SettingsChange, changed bool) (*apiv1.Settings, error) {
	if !changed {
		resp, err := c.GetSettingsWithResponse(cmd.Context())
		if err != nil {
			return nil, client.Check(err, nil, nil)
		}
		return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	}
	resp, err := c.ChangeSettingsWithResponse(cmd.Context(), change)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

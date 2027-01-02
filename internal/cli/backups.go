package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/s3"
	"github.com/DIGYSKY/virtualfleet/internal/statefile"
)

const (
	backupWord      = "backup"
	destinationWord = "destination"
	scheduleWord    = "schedule"

	shortID = 8 // the end of the ID of a backup
)

// place is a destination being typed: a directory, or an S3 storage.
type place struct {
	apiv1.S3StorageChange

	path string
	keys string // the file of the keys, as it is
}

var destinationSettings = []keyed[place]{
	{"path", "a directory of the node that exists, such as /mnt/backups, where a NAS may be mounted", func(p *place, v string) error { p.path = v; return nil }},
	{"endpoint", "or the address of an S3 storage, such as https://s3.example.org, with the parameters below", func(p *place, v string) error { p.Endpoint = v; return nil }},
	{"bucket", "a bucket of this storage, which exists", func(p *place, v string) error { p.Bucket = v; return nil }},
	{"prefix", "a directory in the bucket, when it has other things", func(p *place, v string) error { p.Prefix = v; return nil }},
	{"region", "not needed when the storage can tell it", func(p *place, v string) error { p.Region = v; return nil }},
	{"keys-file", "a file with the access key on one line and the secret key on the next one, or /dev/stdin", func(p *place, v string) (err error) {
		p.keys, err = readSecret(v)
		return err
	}},
	{"limit", "what the backups may use of the network, in megabits per second; no limit by default", func(p *place, v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return fmt.Errorf("invalid number %q", v)
		}
		p.UploadLimit = n
		return nil
	}},
}

// body checks what was typed.
func (p place) body() (apiv1.BackupDestinationCreate, error) {
	var out apiv1.BackupDestinationCreate
	storage := p.S3StorageChange != (apiv1.S3StorageChange{}) || p.keys != ""
	switch {
	case p.path == "" && !storage:
		return out, errors.New("path= is missing: it is a directory of the node, such as /mnt/backups. For an S3 storage, use endpoint=, bucket= and keys-file=")
	case p.path != "" && storage:
		return out, errors.New("path= is for a directory of the node: an S3 storage has none")
	case p.path != "":
		out.Path = p.path
		return out, nil
	case p.Endpoint == "" || p.Bucket == "":
		return out, errors.New("an S3 storage needs endpoint=, bucket= and keys-file=")
	}
	if p.keys != "" {
		lines := strings.Fields(p.keys)
		if len(lines) != 2 {
			return out, errors.New("the file of the keys must have two lines: the access key, then the secret key")
		}
		p.AccessKey, p.SecretKey = lines[0], lines[1]
	}
	out.S3 = &p.S3StorageChange
	return out, nil
}

var backupSettings = []keyed[apiv1.BackupCreate]{
	{"to", "the destination, not needed when there is only one", func(b *apiv1.BackupCreate, v string) error {
		b.Destination = v
		return nil
	}},
	{"mode", "pause (default), stop for the cleanest copy, or live to stop nothing", func(b *apiv1.BackupCreate, v string) error {
		b.Mode = apiv1.BackupMode(v)
		return nil
	}},
}

var restoreSettings = []keyed[apiv1.BackupRestore]{
	{"as", "the name of a new instance, next to the one that was saved", func(r *apiv1.BackupRestore, v string) error {
		r.Name = v
		return nil
	}},
	{"group", "the group of the new instance", func(r *apiv1.BackupRestore, v string) error {
		r.Group = v
		return nil
	}},
	{"safety", "yes (default) to save first what the instance holds, or no", func(r *apiv1.BackupRestore, v string) error {
		return yesOrNo(&r.Safety, v)
	}},
	{"export", "yes to only load the export of the database, in the instance that runs", func(r *apiv1.BackupRestore, v string) error {
		var on *bool
		err := yesOrNo(&on, v)
		r.Export = on != nil && *on
		return err
	}},
	{"into", "with export=yes, another instance that runs the same kind of database, perhaps in a newer version", func(r *apiv1.BackupRestore, v string) error {
		r.Into = v
		return nil
	}},
	{"file", "a file or a directory of a container, to only put this one back: file=/data/notes.txt", func(r *apiv1.BackupRestore, v string) error {
		r.File = v
		return nil
	}},
}

var scheduleSettings = []keyed[apiv1.BackupScheduleChange]{
	{"for", "all, or instances and groups: web,db,group:shop", func(s *apiv1.BackupScheduleChange, v string) error {
		for _, name := range listed(v) {
			group, isGroup := strings.CutPrefix(name, "group:")
			switch {
			case name == "all":
				s.All = true
			case isGroup:
				s.Groups = append(s.Groups, group)
			default:
				s.Instances = append(s.Instances, name)
			}
		}
		return nil
	}},
	{"except", "instances to leave out of all: cache,tests", func(s *apiv1.BackupScheduleChange, v string) error {
		s.Except = listed(v)
		return nil
	}},
	{"state", "yes to save the state of VirtualFleet too", func(s *apiv1.BackupScheduleChange, v string) error {
		var on *bool
		err := yesOrNo(&on, v)
		s.State = on != nil && *on
		return err
	}},
	{"trial", "yes to restore a backup of each instance in a copy about once a month, to see whether it starts", func(s *apiv1.BackupScheduleChange, v string) error {
		var on *bool
		err := yesOrNo(&on, v)
		s.Trial = on != nil && *on
		return err
	}},
	{"to", "the destination, not needed when there is only one, or two of them: nas,cloud", func(s *apiv1.BackupScheduleChange, v string) error {
		names := listed(v)
		if len(names) == 0 || len(names) > 2 {
			return errors.New("use one destination or two")
		}
		if s.Destination, s.CopyTo = names[0], ""; len(names) == 2 {
			s.CopyTo = names[1]
		}
		return nil
	}},
	{"at", "02:00 (default), in the time of the node", func(s *apiv1.BackupScheduleChange, v string) error {
		s.Time = v
		return nil
	}},
	{"days", "sat,sun; every day by default", func(s *apiv1.BackupScheduleChange, v string) error {
		var err error
		s.Days, err = readDays(v)
		return err
	}},
	{"keep", "14 (default) backups of each instance, 30d for thirty days, or 7,30d to keep those that either holds; all keeps everything", func(s *apiv1.BackupScheduleChange, v string) error {
		s.Keep, s.KeepDays = 0, 0
		if v == "all" {
			return nil
		}
		for _, part := range listed(v) {
			number, isDays := strings.CutSuffix(part, "d")
			n, err := strconv.Atoi(number)
			if err != nil || n < 1 {
				return fmt.Errorf("invalid number %q: use 14, 30d or all", part)
			}
			if isDays {
				s.KeepDays = n
			} else {
				s.Keep = n
			}
		}
		return nil
	}},
	{"mode", "pause (default), stop or live, as for a backup", func(s *apiv1.BackupScheduleChange, v string) error {
		s.Mode = apiv1.BackupMode(v)
		return nil
	}},
	{"paused", "yes to stop it for now", func(s *apiv1.BackupScheduleChange, v string) error {
		var on *bool
		err := yesOrNo(&on, v)
		s.Paused = on != nil && *on
		return err
	}},
}

const defaultKeep = 14

var weekdays = []apiv1.Weekday{apiv1.Monday, apiv1.Tuesday, apiv1.Wednesday, apiv1.Thursday, apiv1.Friday, apiv1.Saturday, apiv1.Sunday}

func listed(list string) []string {
	return slices.DeleteFunc(strings.Split(list, ","), func(s string) bool { return s == "" })
}

func yesOrNo(to **bool, v string) error {
	*to = new(bool)
	return yesNo(*to, v)
}

func yesNo(to *bool, v string) error {
	if v != "yes" && v != "no" {
		return errors.New("use yes or no")
	}
	*to = v == "yes"
	return nil
}

// place is the same for this program, without a server.
func (p place) place() (backup.Place, error) {
	body, err := p.body()
	if err != nil || body.S3 == nil {
		return backup.Place{Path: body.Path}, err
	}
	b, err := s3.Check(s3.Bucket{
		Endpoint: body.S3.Endpoint, Region: body.S3.Region, Name: body.S3.Bucket, Prefix: body.S3.Prefix, AccessKey: body.S3.AccessKey, SecretKey: body.S3.SecretKey,
	})
	return backup.Place{Path: b.String(), Bucket: &b}, err
}

func addDestination(cmd *cobra.Command, c *change, args []string) error {
	var typed place
	if err := apply(destinationSettings, &typed, args[1:]); err != nil {
		return usageError{err}
	}
	body, err := typed.body()
	if err != nil {
		return usageError{err}
	}
	if c.dryRun {
		return usageError{errors.New("a destination has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.AddBackupDestinationWithResponse(cmd.Context(), args[0], body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON201 == nil {
		return errAnswer
	}
	caution(cmd.ErrOrStderr(), resp.JSON201.Notes)
	if list, err := api.ListBackupDestinationsWithResponse(cmd.Context()); err == nil && list.JSON200 != nil && !list.JSON200.KeySaved {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "The backups are encrypted. Keep a copy of their key away from this node, or nothing will open them if it is lost: \"vfctl backup-key FILE\"")
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON201, func(w io.Writer) {
		if resp.JSON201.S3 != nil {
			_, _ = fmt.Fprintf(w, "backups can now go to %s: VirtualFleet could write, read and delete in %s\n", args[0], resp.JSON201.Path)
			return
		}
		_, _ = fmt.Fprintf(w, "backups can now go to %s, which has %s free\n", args[0], size(resp.JSON201.Free))
	})
}

func deleteDestination(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteBackupDestinationWithResponse(ctx, name, &apiv1.DeleteBackupDestinationParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func addSchedule(cmd *cobra.Command, c *change, args []string) error {
	body := apiv1.BackupScheduleChange{Time: "02:00", Keep: defaultKeep}
	if err := apply(scheduleSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if !body.All && !body.State && len(body.Groups)+len(body.Instances) == 0 {
		return usageError{errors.New("for= is missing: use for=all, or names")}
	}
	if c.dryRun {
		return usageError{errors.New("a schedule has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.SetBackupScheduleWithResponse(cmd.Context(), args[0], body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errAnswer
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		if resp.JSON200.Paused {
			_, _ = fmt.Fprintf(w, "%s is kept, and paused\n", args[0])
			return
		}
		_, _ = fmt.Fprintf(w, "%s will run on %s\n", args[0], moment(resp.JSON200.NextRunAt))
	})
}

func deleteSchedule(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteBackupScheduleWithResponse(ctx, name, &apiv1.DeleteBackupScheduleParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func deleteBackup(ctx context.Context, api *client.Client, id string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteBackupWithResponse(ctx, id, &apiv1.DeleteBackupParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func short(id string) string { return id[max(0, len(id)-shortID):] }

func listBackups(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListBackupsWithResponse(cmd.Context(), &apiv1.ListBackupsParams{})
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"ID", "OF", "MADE", "STATUS", "SIZE", "QUALITY", "TO", "BY"}}
		for _, b := range resp.JSON200.Items {
			of, by, status := b.Instance, string(b.Reason), string(b.Status)
			if b.State {
				of = "(state of VirtualFleet)"
			}
			if b.Schedule != "" {
				by = b.Schedule
			}
			switch {
			case b.Status == apiv1.BackupSucceeded && b.Error != "":
				status = "DAMAGED: " + b.Error
			case b.Error != "":
				status += ": " + b.Error
			case b.Read > 0:
				status += ", " + size(b.Read) + " read"
			}
			rows = append(rows, []string{short(b.Id), of, moment(&b.CreatedAt), status, size(b.Size), quality(b), b.Destination, by})
		}
		table(w, rows)
	})
}

// quality says what a backup is worth, whether it has an export, and what became of the
// copy that was made from it.
func quality(b apiv1.Backup) string {
	out := string(b.Consistency)
	switch {
	case b.Export == nil:
	case b.Export.Error != "":
		out += ", EXPORT FAILED"
	default:
		out += ", export"
	}
	if b.Trial == nil {
		return out
	}
	switch b.Trial.Status {
	case apiv1.TrialRunning:
		return out + ", being tried"
	case apiv1.TrialSucceeded:
		return strings.Join(append([]string{out + ", tried"}, b.Trial.Notes...), "; ")
	case apiv1.TrialFailed:
		first, _, _ := strings.Cut(b.Trial.Error, "\n")
		return out + ", TRIAL FAILED: " + first
	case apiv1.TrialSkipped:
		return out + ", not tried: " + b.Trial.Error
	}
	return out
}

func listDestinations(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListBackupDestinationsWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "PATH", "STATE", "FREE", "BACKUPS", "SIZE", "SCHEDULES"}}
		for _, d := range resp.JSON200.Items {
			state := "ready"
			if d.Problem != "" {
				state = d.Problem
			}
			free := size(d.Free)
			if d.S3 != nil {
				free = "-"
			}
			rows = append(rows, []string{d.Name, d.Path, state, free, strconv.Itoa(d.Backups), size(d.Size), few(d.Schedules)})
		}
		table(w, rows)
	})
}

func listSchedules(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListBackupSchedulesWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "SAVES", "TO", "AT", "KEEPS", "NEXT", "LAST"}}
		for _, s := range resp.JSON200.Items {
			next := "paused"
			if !s.Paused {
				next = moment(s.NextRunAt)
			}
			last := moment(s.LastRunAt)
			if s.Problem != "" {
				last = "cannot run: " + s.Problem
			}
			kept := keeps(s)
			if s.Trial {
				kept += ", tried"
			}
			rows = append(rows, []string{s.Name, saves(s), strings.TrimSuffix(s.Destination+","+s.CopyTo, ","), runsAt(s), kept, next, last})
		}
		table(w, rows)
	})
}

func saves(s apiv1.BackupSchedule) string {
	what := slices.Clone(s.Instances)
	for _, g := range s.Groups {
		what = append(what, "group:"+g)
	}
	if s.All {
		what = append(what, "all")
	}
	if s.State {
		what = append(what, "state")
	}
	text := few(what)
	if len(s.Except) > 0 {
		text += " but " + few(s.Except)
	}
	return text
}

func runsAt(s apiv1.BackupSchedule) string {
	if len(s.Days) == 0 {
		return s.Time
	}
	return s.Time + " " + shortDays(s.Days)
}

func shortDays(days []apiv1.Weekday) string {
	out := make([]string, 0, len(days))
	for _, d := range days {
		out = append(out, string(d)[:3])
	}
	return strings.Join(out, ",")
}

func keeps(s apiv1.BackupSchedule) string {
	var out []string
	if s.Keep > 0 {
		out = append(out, strconv.Itoa(s.Keep))
	}
	if s.KeepDays > 0 {
		out = append(out, strconv.Itoa(s.KeepDays)+"d")
	}
	if len(out) == 0 {
		return "all"
	}
	return strings.Join(out, ",")
}

// ended waits for the end of a backup.
func (c *change) ended(cmd *cobra.Command, api *client.Client, b *apiv1.Backup) error {
	for !c.noWait && (b.Status == apiv1.BackupWaiting || b.Status == apiv1.BackupRunning) {
		select {
		case <-cmd.Context().Done():
			return errors.New("no longer waiting, but the backup goes on in the server")
		case <-time.After(logRetry):
		}
		resp, err := api.GetBackupWithResponse(cmd.Context(), b.Id)
		if err == nil {
			err = client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
		}
		if err != nil {
			if cmd.Context().Err() != nil {
				continue
			}
			if isNotFound(err) {
				return errors.New("this backup was canceled")
			}
			return client.Check(err, nil, nil)
		}
		if resp.JSON200 == nil {
			return errAnswer
		}
		b = resp.JSON200
	}
	if err := c.out.print(cmd.OutOrStdout(), b, func(w io.Writer) {
		switch b.Status {
		case apiv1.BackupSucceeded:
			_, _ = fmt.Fprintf(w, "%s saved to %s: backup %s, %s\n", b.Instance, b.Destination, short(b.Id), size(b.Size))
			caution(cmd.ErrOrStderr(), b.Warnings)
		case apiv1.BackupFailed:
		default:
			_, _ = fmt.Fprintf(w, "backup %s of %s requested\n", short(b.Id), b.Instance)
		}
	}); err != nil {
		return err
	}
	if b.Status == apiv1.BackupFailed {
		return fmt.Errorf("the backup of %s failed: %s", b.Instance, clean(b.Error))
	}
	return nil
}

func newBackupCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "backup NAME [KEY=VALUE...]",
		Short: "Save an instance and its data",
		Long: "Save an instance and its data to a destination, that \"vfctl add destination\" made.\n\n" +
			"Parameters:\n" + settingHelp(backupSettings),
		Example: "  vfctl add destination nas path=/mnt/nas/virtualfleet\n  vfctl backup web\n  vfctl backup db mode=stop to=nas",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			var body apiv1.BackupCreate
			if err := apply(backupSettings, &body, args[1:]); err != nil {
				return usageError{err}
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			resp, err := api.BackUpInstanceWithResponse(cmd.Context(), args[0], body)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON202 == nil {
				return errAnswer
			}
			return c.ended(cmd, api, resp.JSON202)
		},
		ValidArgsFunction: completeFirst(completeNames(&c.conn, apiv1.OwnershipManaged), backupSettings),
	}
	c.addWaitFlags(cmd)
	return cmd
}

// completeFirst offers a name, then settings.
func completeFirst[T any](names cobra.CompletionFunc, settings []keyed[T]) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return names(cmd, args, typed)
		}
		return completeSettings(settings), cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
	}
}

func newRestoreCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "restore BACKUP [KEY=VALUE...]",
		Short: "Give the data of a backup back to an instance, or to a new one",
		Long: "Give the data of a backup back to the instance that it comes from. What this instance holds now is saved first, and kept for a week.\n" +
			"With as=, or when the instance is gone, the backup makes a new instance.\n" +
			"With export=yes, only the database is replaced, by the export that the instance made just before the backup.\n" +
			"With file=, only this file or this directory goes back where it was, and the container does not stop.\n\nParameters:\n" + settingHelp(restoreSettings),
		Example: "  vfctl list backup\n  vfctl restore 1f0c93ab\n  vfctl restore 1f0c93ab as=web-yesterday\n  vfctl restore 1f0c93ab export=yes into=db-18\n  vfctl restore 1f0c93ab file=/data/notes.txt",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			var body apiv1.BackupRestore
			if err := apply(restoreSettings, &body, args[1:]); err != nil {
				return usageError{err}
			}
			return c.agreed(cmd, func(api *client.Client, dryRun bool) (answer, error) {
				body.Restart = !dryRun // that is what was agreed to
				resp, err := api.RestoreBackupWithResponse(cmd.Context(), args[0], &apiv1.RestoreBackupParams{DryRun: dryRun}, body)
				if err != nil {
					return answer{}, err
				}
				return answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil
			})
		},
		ValidArgsFunction: completeFirst(func(cmd *cobra.Command, _ []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			return completeBackups(cmd, &c.conn)
		}, restoreSettings),
	}
	c.addFlags(cmd)
	c.addYes(cmd)
	return cmd
}

func newFetchExportCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:   "fetch-export BACKUP FILE",
		Short: "Copy the export of a backup into a file, to load it elsewhere",
		Long: "Copy what an instance exported just before a backup into a new file, no longer encrypted. \"vfctl set NAME export=...\" says what is exported.\n" +
			"pg_restore reads the one of PostgreSQL, and the mariadb or mysql client the one of MariaDB.",
		Example: "  vfctl set db export=postgresql\n  vfctl backup db\n  vfctl fetch-export 1f0c93ab db.dump",
		Args:    usageArgs(cobra.ExactArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			n, err := saveNew(args[1], func(to io.Writer) (int64, error) { return api.DownloadExport(cmd.Context(), args[0], to) })
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "the export is in %s, %s\n", args[1], size(n))
			return nil
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveDefault
			}
			return completeBackups(cmd, &conn)
		},
	}
	conn.addFlags(cmd)
	return cmd
}

func newFilesCommand() *cobra.Command {
	var conn connection
	var out output
	var read bool
	cmd := &cobra.Command{
		Use:   "files BACKUP [PATH]",
		Short: "List a directory of a backup of a container",
		Long: "List a directory of a backup of a container. The paths are those that the container has.\n" +
			"A backup made by VirtualFleet 1.2 or before has no list of its files: --read reads it to its end first, which takes a while.",
		Example: "  vfctl files 1f0c93ab\n  vfctl files 1f0c93ab /data/photos",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			at := append(args, "")[1]
			look := func() (*apiv1.BackupFiles, error) {
				resp, err := api.ListBackupFilesWithResponse(cmd.Context(), args[0], &apiv1.ListBackupFilesParams{Path: at})
				if err != nil {
					return nil, client.Check(err, nil, nil)
				}
				if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
					return nil, err
				}
				if resp.JSON200 == nil {
					return nil, errAnswer
				}
				return resp.JSON200, nil
			}
			files, err := look()
			if err != nil {
				return err
			}
			if files.State == apiv1.FilesUnread {
				if !read {
					return usageError{fmt.Errorf("this backup has no list of its files: add --read to read it to its end first, %s", size(files.Size))}
				}
				resp, err := api.ReadBackupFilesWithResponse(cmd.Context(), args[0])
				if err != nil {
					return client.Check(err, nil, nil)
				}
				if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
					return err
				}
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "reading %s\n", size(files.Size))
			}
			for files.State != apiv1.FilesReady {
				if err := pause(cmd.Context(), time.Second); err != nil {
					return err
				}
				if files, err = look(); err != nil {
					return err
				}
				if files.State == apiv1.FilesUnread {
					return errors.New("the server has stopped reading this backup: try again")
				}
			}
			if more := files.Total - len(files.Items); more > 0 {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%d more are not shown: \"vfctl fetch-file\" can take the whole directory\n", more)
			}
			return out.print(cmd.OutOrStdout(), files, func(w io.Writer) { filesTable(w, files.Items) })
		},
		ValidArgsFunction: firstBackup(&conn),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().BoolVar(&read, "read", false, "read a backup that has no list of its files, and wait")
	return cmd
}

func filesTable(w io.Writer, files []apiv1.BackupFile) {
	rows := [][]string{{"PATH", "SIZE", "MODIFIED"}}
	for _, f := range files {
		name, what, when := f.Path, "", ""
		switch f.Kind {
		case apiv1.KindDirectory:
			name = strings.TrimSuffix(name, "/") + "/"
		case apiv1.KindLink:
			what = "link to " + f.Target
		case apiv1.KindHardLink:
			what = "same as " + f.Target
		case apiv1.KindOther:
			what = "special"
		case apiv1.KindFile:
			what = size(f.Size)
		}
		if f.ModifiedAt != nil {
			when = f.ModifiedAt.Local().Format("2006-01-02 15:04")
		}
		rows = append(rows, []string{name, what, when})
	}
	table(w, rows)
}

func newFetchFileCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "fetch-file BACKUP PATH FILE",
		Short:   "Copy a file of a backup, or a directory in a tar archive",
		Long:    "Copy a file of a backup of a container into a new file, no longer encrypted. A directory gives a tar archive.",
		Example: "  vfctl fetch-file 1f0c93ab /data/notes.txt notes.txt\n  vfctl fetch-file 1f0c93ab /data/photos photos.tar",
		Args:    usageArgs(cobra.ExactArgs(3)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			n, err := saveNew(args[2], func(to io.Writer) (int64, error) { return api.DownloadFile(cmd.Context(), args[0], args[1], to) })
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s is in %s, %s\n", args[1], args[2], size(n))
			return nil
		},
		ValidArgsFunction: firstBackup(&conn),
	}
	conn.addFlags(cmd)
	return cmd
}

func firstBackup(conn *connection) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveDefault
		}
		return completeBackups(cmd, conn)
	}
}

func newVerifyCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "verify BACKUP",
		Short:   "Read a backup to its end, to make sure that it is not damaged",
		Example: "  vfctl verify 1f0c93ab",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.CheckBackupWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON202 == nil {
				return errAnswer
			}
			before := resp.JSON202.CheckedAt
			for {
				select {
				case <-cmd.Context().Done():
					return errors.New("no longer waiting, but the check goes on in the server")
				case <-time.After(logRetry):
				}
				now, err := api.GetBackupWithResponse(cmd.Context(), args[0])
				if err == nil {
					err = client.Check(nil, now.HTTPResponse, now.JSONDefault)
				}
				if err != nil {
					return client.Check(err, nil, nil)
				}
				b := now.JSON200
				if b == nil {
					return errAnswer
				}
				if b.CheckedAt == nil || before != nil && !b.CheckedAt.After(*before) {
					continue
				}
				if b.Error != "" {
					return fmt.Errorf("this backup cannot be trusted: %s", clean(b.Error))
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "the backup %s of %s is right\n", short(b.Id), b.Instance)
				return nil
			}
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeBackups(cmd, &conn)
		},
	}
	conn.addFlags(cmd)
	return cmd
}

func newRunScheduleCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "run-schedule NAME",
		Short:   "Make the backups of a schedule now",
		Example: "  vfctl run-schedule nightly\n  vfctl list backup",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.RunBackupScheduleWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "its backups wait for their turn: \"vfctl list backup\" shows them")
			return nil
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeSchedules(cmd, &conn)
		},
	}
	conn.addFlags(cmd)
	return cmd
}

func newScanCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "scan DESTINATION",
		Short:   "Look in a destination for the backups that VirtualFleet does not know",
		Example: "  vfctl scan nas",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.ScanBackupDestinationWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%d backups are in the list again\n", resp.JSON200.Found)
			if n := resp.JSON200.Unreadable; n > 0 {
				caution(cmd.ErrOrStderr(), []string{fmt.Sprintf("%d others cannot be read: they are damaged, or another key encrypted them", n)})
			}
			return nil
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeDestinations(cmd, &conn)
		},
	}
	conn.addFlags(cmd)
	return cmd
}

func newBackupKeyCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:   "backup-key [FILE]",
		Short: "Write the key that opens the backups to a file, to keep it elsewhere",
		Long: "Write the key that opens the backups to a new file, or show it. Whoever has it can read every backup, and without it nobody can.\n" +
			"Keep it away from this node, such as in a password manager.",
		Example: "  vfctl backup-key virtualfleet-backup.key",
		Args:    usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			var file *os.File
			if len(args) == 1 { // before the server believes that it is safe
				if file, err = os.OpenFile(args[0], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err != nil {
					return err
				}
				defer func() { _ = file.Close() }()
			}
			resp, err := api.TakeBackupKeyWithResponse(cmd.Context())
			if err == nil {
				err = client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
			}
			if err == nil && resp.JSON200 == nil {
				err = errAnswer
			}
			if err != nil {
				if file != nil {
					_ = os.Remove(args[0])
				}
				return client.Check(err, nil, nil)
			}
			if file == nil {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), resp.JSON200.Key)
				return nil
			}
			if _, err := fmt.Fprintln(file, resp.JSON200.Key); err != nil {
				return err
			}
			if err := file.Sync(); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "the key is in %s: move it away from this node\n", args[0])
			return nil
		},
	}
	conn.addFlags(cmd)
	return cmd
}

func newBackupStateCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "backup-state FILE|to=DESTINATION",
		Short: "Save what VirtualFleet itself knows, in a file or in a destination",
		Long: "Save what VirtualFleet knows of the instances, its accounts, its keys and its certificate, in one encrypted file. It does not have the data of the instances.\n" +
			"\"vfctl restore-state\" puts it back, with the key that \"vfctl backup-key\" gives.",
		Example: "  vfctl backup-state virtualfleet.state\n  vfctl backup-state to=nas",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			if to, ok := strings.CutPrefix(args[0], "to="); ok {
				resp, err := api.BackUpStateWithResponse(cmd.Context(), apiv1.StateBackupCreate{Destination: to})
				if err != nil {
					return client.Check(err, nil, nil)
				}
				if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
					return err
				}
				if resp.JSON202 == nil {
					return errAnswer
				}
				return c.ended(cmd, api, resp.JSON202)
			}
			n, err := saveNew(args[0], func(to io.Writer) (int64, error) { return api.DownloadState(cmd.Context(), to) })
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "the state of VirtualFleet is in %s, %s\n", args[0], size(n))
			return nil
		},
	}
	c.addWaitFlags(cmd)
	return cmd
}

// saveNew leaves nothing under the name that was asked until the file is whole.
func saveNew(path string, download func(io.Writer) (int64, error)) (int64, error) {
	if _, err := os.Lstat(path); err == nil {
		return 0, fmt.Errorf("%s exists: choose another name", path)
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".virtualfleet-*") // mode 0600
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	n, err := download(file)
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return 0, err
	}
	return n, os.Rename(file.Name(), path)
}

func newFetchStateCommand() *cobra.Command {
	var keyFile, id string
	cmd := &cobra.Command{
		Use:   "fetch-state FILE KEY=VALUE...",
		Short: "Copy the last state of VirtualFleet out of a destination, when the node that saved it is lost",
		Long: "Copy the last state of VirtualFleet out of a destination into a new file, that \"vfctl restore-state\" reads. It needs no server: neither the lost one, nor a new one.\n" +
			"The destination is described as for \"vfctl add destination\".",
		Example: "  vfctl fetch-state virtualfleet.state endpoint=https://s3.example.org bucket=backups keys-file=s3.keys --key virtualfleet-backup.key\n" +
			"  vfctl fetch-state virtualfleet.state path=/mnt/nas/virtualfleet --key virtualfleet-backup.key",
		Args: usageArgs(cobra.MinimumNArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			var typed place
			if err := apply(destinationSettings, &typed, args[1:]); err != nil {
				return usageError{err}
			}
			at, err := typed.place()
			if err != nil {
				return usageError{err}
			}
			key, err := readBackupKey(keyFile)
			if err != nil {
				return err
			}
			from, err := backup.Browse(cmd.Context(), at)
			if err != nil {
				return err
			}
			list, unreadable, err := from.States(cmd.Context(), key)
			if err != nil {
				return err
			}
			list = slices.DeleteFunc(list, func(m backup.Manifest) bool { return !strings.HasSuffix(m.ID, id) })
			if len(list) == 0 {
				if unreadable > 0 {
					return fmt.Errorf("none of the %d states that are there can be read: they are damaged, or another key encrypted them", unreadable)
				}
				return errors.New("there is no such state of VirtualFleet there")
			}
			last := slices.MaxFunc(list, func(a, b backup.Manifest) int { return a.CreatedAt.Compare(b.CreatedAt) })
			a, err := from.Open(cmd.Context(), last.InstanceID, last.ID, key)
			if err != nil {
				return err
			}
			if len(a.Parts) != 1 {
				return errors.New("this backup is not a state of VirtualFleet")
			}
			n, err := saveNew(args[0], func(to io.Writer) (int64, error) { return a.Parts[0].Stored, a.Raw(cmd.Context(), a.Parts[0], to) })
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "the state saved on %s is in %s, %s: \"vfctl restore-state\" puts it back\n", moment(&last.CreatedAt), args[0], size(n))
			return nil
		},
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return nil, cobra.ShellCompDirectiveDefault
			}
			return completeSettings(destinationSettings), cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
		},
	}
	cmd.Flags().StringVar(&keyFile, "key", "", "file that holds the key of the backups")
	cmd.Flags().StringVar(&id, "backup", "", "the end of the ID of an older one, rather than the last one")
	return cmd
}

func readBackupKey(file string) (backup.Key, error) {
	if file == "" {
		return backup.Key{}, usageError{errors.New("--key is missing: it is the file that \"vfctl backup-key\" wrote")}
	}
	text, err := os.ReadFile(file) //nolint:gosec // the user chose it
	if err != nil {
		return backup.Key{}, err
	}
	return backup.ParseKey(string(text))
}

func newRestoreStateCommand() *cobra.Command {
	var dir, keyFile string
	var yes bool
	cmd := &cobra.Command{
		Use:   "restore-state FILE",
		Short: "Put back what VirtualFleet knew, while its server is stopped",
		Long: "Put back what \"vfctl backup-state\" or a schedule saved. In a destination, it is the file virtualfleet-state/ID/0-state.zst.age,\n" +
			"which \"vfctl fetch-state\" copies out of an S3 storage.\n" +
			"The server must be stopped. The files that are there move to a directory next to them: nothing is lost. The instances do not change.",
		Example: "  systemctl stop virtualfleet\n  vfctl restore-state virtualfleet.state --key virtualfleet-backup.key\n  systemctl start virtualfleet",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			key, err := readBackupKey(keyFile)
			if err != nil {
				return err
			}
			file, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer func() { _ = file.Close() }()
			if !yes {
				plan := &apiv1.Plan{Actions: []string{
					"move the state in " + dir + " aside, if there is one", "put back the one of " + args[0],
					"leave the instances as they are: those that it does not know become external or orphans",
				}}
				if err := confirm(cmd, plan); err != nil {
					return err
				}
			}
			done, err := statefile.Restore(cmd.Context(), file, key, dir)
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(w, "the state is back in %s: start the server\n", dir)
			if done.Aside != "" {
				_, _ = fmt.Fprintf(w, "what was there is in %s\n", done.Aside)
			}
			if done.Interrupted > 0 {
				_, _ = fmt.Fprintf(w, "%d operations were under way then: they will show as failed\n", done.Interrupted)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "state-dir", defaultStateDir, "directory of the state")
	cmd.Flags().StringVar(&keyFile, "key", "", "file that holds the key of the backups")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

var completeBackups = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	resp, err := c.ListBackupsWithResponse(ctx, &apiv1.ListBackupsParams{})
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	for _, b := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(short(b.Id), clean(b.Instance+", "+moment(&b.CreatedAt))))
	}
	return out
})

var completeDestinations = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	resp, err := c.ListBackupDestinationsWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	for _, d := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(d.Name, clean(d.Path)))
	}
	return out
})

var completeSchedules = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	resp, err := c.ListBackupSchedulesWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	for _, s := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(s.Name, clean(saves(s))))
	}
	return out
})

package api

import (
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func toBackup(b core.Backup) apiv1.Backup {
	out := apiv1.Backup{
		Id: b.ID, State: b.StateBackup(), Instance: b.Instance, Type: apiv1.InstanceType(b.Kind), Group: b.Group, Exists: b.Exists,
		Destination: b.Destination, Schedule: b.Schedule, Reason: apiv1.BackupReason(b.Reason), Status: apiv1.BackupStatus(b.Status), Error: b.Error,
		Size: b.Size, Read: b.Read, Consistency: apiv1.BackupConsistency(b.Consistency), Warnings: b.Warnings, CreatedAt: b.CreatedAt,
		FinishedAt: optionalTime(b.FinishedAt), ExpiresAt: optionalTime(b.ExpiresAt), CheckedAt: optionalTime(b.VerifiedAt),
	}
	if e := b.Export; e != nil {
		out.Export = &apiv1.BackupExport{Database: apiv1.DatabaseEngine(e.Database), Size: e.Size, Error: e.Error}
	}
	if t := b.Trial; t != nil {
		out.Trial = &apiv1.BackupTrial{Status: apiv1.BackupTrialStatus(t.Status), Error: t.Error, Notes: t.Notes, StartedAt: t.StartedAt, FinishedAt: optionalTime(t.FinishedAt)}
	}
	return out
}

func toDestination(d core.Destination) apiv1.BackupDestination {
	out := apiv1.BackupDestination{
		Name: d.Name, Path: d.Path, Problem: d.Problem, Mount: d.Room.Mount, Free: d.Room.Free, Capacity: d.Room.Capacity,
		Backups: d.Backups, Size: d.Size, Schedules: list(d.Used), CreatedAt: d.CreatedAt,
	}
	if b := d.Bucket; b != nil { // never its keys
		out.S3 = &apiv1.S3Storage{Endpoint: b.Endpoint, Region: b.Region, Bucket: b.Name, Prefix: b.Prefix, UploadLimit: b.UploadLimit}
	}
	return out
}

func toSchedule(s core.Schedule) apiv1.BackupSchedule {
	c := s.Config
	return apiv1.BackupSchedule{
		Name: s.Name, Destination: s.Destination, CopyTo: s.CopyTo, All: c.All, Except: list(s.Except), Groups: list(c.Groups), Instances: list(s.Instances), State: c.State,
		Time: toClock(c.Minute), Days: mapSlice(c.Days, toWeekday), Keep: c.Keep, KeepDays: c.KeepDays,
		Mode: apiv1.BackupMode(c.Mode), Paused: c.Paused, Trial: c.Trial, Problem: s.Failure, LastRunAt: optionalTime(s.LastRunAt), NextRunAt: optionalTime(s.NextRunAt),
	}
}

func toWeekday(d time.Weekday) apiv1.Weekday { return apiv1.Weekday(strings.ToLower(d.String())) }

func fromSchedule(name string, body apiv1.BackupScheduleChange) (core.ScheduleRequest, error) {
	out := core.ScheduleRequest{
		Name: name, Destination: body.Destination, CopyTo: body.CopyTo, Instances: body.Instances, Except: body.Except,
		Config: store.ScheduleConfig{
			All: body.All, Groups: body.Groups, State: body.State, Keep: body.Keep, KeepDays: body.KeepDays, Mode: instance.BackupMode(body.Mode), Paused: body.Paused, Trial: body.Trial,
		},
	}
	var err error
	if out.Config.Minute, err = fromClock(body.Time); err == nil {
		out.Config.Days, err = fromWeekdays(body.Days)
	}
	return out, err
}

func fromClock(text string) (int, error) {
	hour, minute, ok := strings.Cut(text, ":")
	h, errHour := strconv.Atoi(hour)
	m, errMinute := strconv.Atoi(minute)
	if !ok || errHour != nil || errMinute != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, instance.Errorf(instance.CodeInvalid, "invalid time %q: give it as 02:00", text)
	}
	return h*60 + m, nil
}

func fromWeekdays(days []apiv1.Weekday) ([]time.Weekday, error) {
	var out []time.Weekday
	for _, day := range days {
		n := slices.IndexFunc([]int{0, 1, 2, 3, 4, 5, 6}, func(n int) bool { return toWeekday(time.Weekday(n)) == day })
		if n < 0 {
			return nil, instance.Errorf(instance.CodeInvalid, "unknown day %q: use monday to sunday", day)
		}
		out = append(out, time.Weekday(n))
	}
	return out, nil
}

func (h *handler) answerBackup(w http.ResponseWriter, status int, b core.Backup, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, status, toBackup(b))
}

func (h *handler) BackUpInstance(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.BackupCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).changed(body)
	b, err := h.service.StartBackup(r.Context(), core.BackupRequest{Name: name, Destination: body.Destination, Mode: instance.BackupMode(body.Mode)})
	h.answerBackup(w, http.StatusAccepted, b, err)
}

func (h *handler) BackUpState(w http.ResponseWriter, r *http.Request) {
	var body apiv1.StateBackupCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	b, err := h.service.StartBackup(r.Context(), core.BackupRequest{State: true, Destination: body.Destination})
	h.answerBackup(w, http.StatusAccepted, b, err)
}

func (h *handler) ListBackups(w http.ResponseWriter, r *http.Request, p apiv1.ListBackupsParams) {
	items, err := h.service.Backups(r.Context(), core.BackupFilter{Instance: p.Instance, Destination: p.Destination, Schedule: p.Schedule})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.BackupList{Items: mapSlice(items, toBackup)})
}

func (h *handler) GetBackup(w http.ResponseWriter, r *http.Request, id string) {
	b, err := h.service.Backup(r.Context(), id)
	h.answerBackup(w, http.StatusOK, b, err)
}

func (h *handler) DeleteBackup(w http.ResponseWriter, r *http.Request, id string, p apiv1.DeleteBackupParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteBackup(r.Context(), id)
		h.answerPlan(w, plan, err)
		return
	}
	if b, err := h.service.Backup(r.Context(), id); err == nil { // afterwards, the ID alone tells nothing
		note(w).details("instance", b.Instance)
	}
	h.answerGone(w, h.service.DeleteBackup(r.Context(), id))
}

func (h *handler) RestoreBackup(w http.ResponseWriter, r *http.Request, id string, p apiv1.RestoreBackupParams) {
	var body apiv1.BackupRestore
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	req := core.RestoreRequest{ID: id, As: body.Name, Group: body.Group, NoSafety: body.Safety != nil && !*body.Safety, Restart: body.Restart, Export: body.Export, Into: body.Into, File: body.File}
	if p.DryRun {
		plan, err := h.service.PlanRestoreBackup(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	op, err := h.service.RestoreBackup(r.Context(), req)
	if err == nil {
		note(w).entry.Target = op.Instance
	}
	note(w).details("backup", id)
	if req.NoSafety {
		note(w).details("safety", "false")
	}
	if req.Export {
		note(w).details("export", "true")
	}
	if req.File != "" {
		note(w).details("file", req.File)
	}
	h.answerOperation(w, op, err)
}

func (h *handler) CheckBackup(w http.ResponseWriter, r *http.Request, id string) {
	b, err := h.service.VerifyBackup(r.Context(), id)
	h.answerBackup(w, http.StatusAccepted, b, err)
}

func (h *handler) ListBackupDestinations(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Destinations(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	saved, err := h.service.BackupKeySaved(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.BackupDestinationList{Items: mapSlice(items, toDestination), KeySaved: saved})
}

func (h *handler) AddBackupDestination(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.BackupDestinationCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("path", body.Path)
	req := core.DestinationRequest{Name: name, Path: body.Path}
	if b := body.S3; b != nil {
		req.Bucket = &s3.Bucket{
			Endpoint: b.Endpoint, Region: b.Region, Name: b.Bucket, Prefix: b.Prefix, AccessKey: b.AccessKey, SecretKey: b.SecretKey, UploadLimit: b.UploadLimit,
		}
	}
	d, notes, err := h.service.AddDestination(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := toDestination(d)
	out.Notes = notes
	writeJSON(w, http.StatusCreated, out)
}

func (h *handler) DeleteBackupDestination(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteBackupDestinationParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteDestination(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteDestination(r.Context(), name))
}

func (h *handler) ScanBackupDestination(w http.ResponseWriter, r *http.Request, name string) {
	found, unreadable, err := h.service.ScanDestination(r.Context(), name)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.BackupScan{Found: found, Unreadable: unreadable})
}

func (h *handler) ListBackupSchedules(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Schedules(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.BackupScheduleList{Items: mapSlice(items, toSchedule)})
}

func (h *handler) SetBackupSchedule(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.BackupScheduleChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).changed(body)
	req, err := fromSchedule(name, body)
	if err != nil {
		h.fail(w, err)
		return
	}
	kept, err := h.service.PutSchedule(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSchedule(kept))
}

func (h *handler) DeleteBackupSchedule(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteBackupScheduleParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteSchedule(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteSchedule(r.Context(), name))
}

func (h *handler) RunBackupSchedule(w http.ResponseWriter, r *http.Request, name string) {
	if _, err := h.service.RunSchedule(r.Context(), name); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *handler) TakeBackupKey(w http.ResponseWriter, r *http.Request) {
	key, err := h.service.TakeBackupKey(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, apiv1.BackupKey{Key: key})
}

func (h *handler) DownloadState(w http.ResponseWriter, r *http.Request) {
	out := &counted{ResponseWriter: w}
	out.named("virtualfleet-" + time.Now().UTC().Format("20060102-150405") + ".state")
	h.endDownload(w, out, "the state", h.service.SealState(r.Context(), out))
}

func (h *handler) DownloadBackupExport(w http.ResponseWriter, r *http.Request, id string) {
	out := &counted{ResponseWriter: w}
	h.endDownload(w, out, "an export", h.service.ReadExport(r.Context(), id, func(b core.Backup, file string) io.Writer {
		note(w).details("instance", b.Instance)
		out.named(file)
		return out
	}))
}

var fileKinds = map[backup.FileKind]apiv1.BackupFileKind{
	backup.RegularFile: apiv1.KindFile, backup.Directory: apiv1.KindDirectory, backup.SymbolicOne: apiv1.KindLink,
	backup.HardLink: apiv1.KindHardLink, backup.SpecialFile: apiv1.KindOther,
}

func toBackupFiles(f agent.Files) apiv1.BackupFiles {
	return apiv1.BackupFiles{
		State: apiv1.BackupFilesState(f.State), Size: f.Size, Read: f.Read, Path: f.Path, Total: f.Total,
		Items: mapSlice(f.Items, func(i agent.File) apiv1.BackupFile {
			return apiv1.BackupFile{Path: i.Path, Kind: fileKinds[i.Kind], Size: i.Size, ModifiedAt: optionalTime(i.Modified), Target: i.Target}
		}),
	}
}

func (h *handler) ListBackupFiles(w http.ResponseWriter, r *http.Request, id string, p apiv1.ListBackupFilesParams) {
	files, err := h.service.BackupFiles(r.Context(), id, p.Path, false)
	h.answerFiles(w, http.StatusOK, files, err)
}

func (h *handler) ReadBackupFiles(w http.ResponseWriter, r *http.Request, id string) {
	files, err := h.service.BackupFiles(r.Context(), id, "", true)
	h.answerFiles(w, http.StatusAccepted, files, err)
}

func (h *handler) answerFiles(w http.ResponseWriter, status int, files agent.Files, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, status, toBackupFiles(files))
}

func (h *handler) DownloadBackupFile(w http.ResponseWriter, r *http.Request, id string, p apiv1.DownloadBackupFileParams) {
	note(w).details("file", p.Path)
	out := &counted{ResponseWriter: w}
	h.endDownload(w, out, "a file of a backup", h.service.ReadBackupFiles(r.Context(), id, p.Path, func(b core.Backup, name string, size int64) io.Writer {
		note(w).details("instance", b.Instance)
		if out.named(name); size >= 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
		return out
	}))
}

// endDownload answers with the error, if any, or cuts what has begun.
func (h *handler) endDownload(w http.ResponseWriter, out *counted, what string, err error) {
	if err == nil {
		return
	}
	if out.sent == 0 {
		w.Header().Del("Content-Disposition")
		h.fail(w, err)
		return
	}
	h.log.Warn("a download was cut", "of", what, "error", err)
	panic(http.ErrAbortHandler) // so that the client knows
}

// counted knows whether it is too late to answer with an error.
type counted struct {
	http.ResponseWriter
	sent int
}

// named makes a file of the answer.
func (c *counted) named(file string) {
	c.Header().Set("Content-Type", "application/octet-stream")
	c.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file}))
	c.Header().Set("Cache-Control", "no-store")
}

func (c *counted) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.sent += n
	return n, err
}

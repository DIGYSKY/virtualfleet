package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// One file of a backup can come back without the rest (ADR-0066).

// filesOf opens the backup of a container.
func (s *Service) filesOf(ctx context.Context, id string) (Backup, agent.Archive, error) {
	b, err := s.Backup(ctx, id)
	if err != nil {
		return b, agent.Archive{}, err
	}
	switch {
	case b.Status != store.BackupSucceeded:
		return b, agent.Archive{}, invalid("this backup did not end well: it has no files")
	case b.StateBackup() || b.Kind != instance.Container:
		return b, agent.Archive{}, invalid("only the files of a container can be reached one by one: restore this backup under another name instead")
	}
	from, err := s.archive(ctx, b.Backup)
	return b, from, err
}

// BackupFiles tells what a directory of a backup has. One that VirtualFleet made before it
// kept the list of the files is read to its end first, which start begins.
func (s *Service) BackupFiles(ctx context.Context, id, at string, start bool) (agent.Files, error) {
	_, from, err := s.filesOf(ctx, id)
	if err != nil {
		return agent.Files{}, err
	}
	return s.agent.BrowseArchive(ctx, from, at, start)
}

// ReadBackupFiles gives a file of a backup, or a directory in a tar archive. begin is
// called once it is found, with a size of -1 when nobody knows it.
func (s *Service) ReadBackupFiles(ctx context.Context, id, at string, begin func(b Backup, name string, size int64) io.Writer) error {
	b, from, err := s.filesOf(ctx, id)
	if err != nil {
		return err
	}
	return s.agent.ReadFiles(ctx, from, at, func(name string, size int64) io.Writer { return begin(b, name, size) })
}

// planFile checks a restore that only puts a file or a directory back.
func (s *Service) planFile(ctx context.Context, out *restorePlan, req RestoreRequest) error {
	b, from, err := s.filesOf(ctx, req.ID)
	if err != nil {
		return err
	}
	if req.As != "" || req.Group != "" || req.Into != "" || req.Export {
		return invalid("a file goes back where it was, and nowhere else: download it to put it in another place")
	}
	i, err := s.store.InstanceByID(ctx, b.InstanceID)
	if errors.Is(err, store.ErrNotFound) {
		return invalid("%q no longer exists: download the file, or restore the whole backup", b.Instance)
	}
	if err != nil {
		return err
	}
	if err := s.savable(ctx, i); err != nil {
		return err
	}
	if req.NoSafety && i.Spec.Protected {
		return instance.Errorf(instance.CodeProtected, "%q is protected: what it holds must be saved first", i.Name)
	}
	at := path.Clean("/" + req.File)
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return err
	}
	if err := s.agent.CheckRecover(ctx, agent.Order{
		ID: uuid.NewV7().String(), Action: instance.Recover, Target: target, Spec: i.Spec, Before: i.Spec, Group: i.Group, Archive: &from, File: at,
	}); err != nil {
		return err
	}
	if out.group, err = s.findGroup(ctx, i.Group); err != nil {
		return err
	}
	out.target, out.spec, out.params.File, out.params.Backup = i, i.Spec, at, b.ID
	if b.Error != "" {
		out.warnings = append(out.warnings, "the last check of this backup failed: "+b.Error)
	}
	if _, err := s.planSafety(ctx, out, req, i, instance.PauseMode); err != nil {
		return err
	}
	out.actions = append(out.actions, fmt.Sprintf("put %s back in %s, as it was on %s", at, i.Name, b.CreatedAt.Format(time.RFC3339)))
	out.warnings = append(out.warnings, "a file that has the same name is replaced. What was made since stays")
	v, err := s.look(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(v.instances, func(o Instance) bool { return o.ID == i.ID && o.runs() }) {
		out.warnings = append(out.warnings, fmt.Sprintf("%s keeps running: a program that has the file open may not see the change, and the files of a database must not be replaced this way", i.Name))
	}
	return nil
}

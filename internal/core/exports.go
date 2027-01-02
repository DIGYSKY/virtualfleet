package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// Before a backup, a container may export its data itself (ADR-0065): the copy of the files
// of a database is only good for the same version of the same program.

// Exportable tells which database VirtualFleet could export in an instance whose owner did
// not choose anything yet. Nothing can be chosen before its container exists.
func (i Instance) Exportable() agent.DatabaseEngine {
	if i.record == nil || i.actual == instance.Absent || i.actual == instance.Unknown || i.State == instance.Creating || i.Kind != instance.Container || i.record.ParentID != "" || i.record.OriginID != "" || i.record.Spec.BackupExport != "" {
		return ""
	}
	return agent.ExportOf(i.record.Spec)
}

// planLoad checks a restore that only loads the export of a backup.
func (s *Service) planLoad(ctx context.Context, out *restorePlan, req RestoreRequest) error {
	b := out.backup
	export := b.Export
	switch {
	case export == nil || export.Error != "":
		return invalid("this backup has no export")
	case !agent.DatabaseEngine(export.Database).Loads():
		return invalid("a command of yours made this export: VirtualFleet does not know how to load it. Download it instead")
	case req.As != "" || req.Group != "":
		return invalid("an export goes into an instance that exists: say which one, rather than the name of a new one")
	}
	i, err := s.store.InstanceByID(ctx, b.InstanceID)
	if req.Into != "" {
		i, err = s.checkAction(ctx, ActionRequest{Name: req.Into})
	} else if errors.Is(err, store.ErrNotFound) {
		return invalid("%q no longer exists: say into which instance the export goes", b.Instance)
	}
	if err != nil {
		return err
	}
	if err := s.savable(ctx, i); err != nil {
		return err
	}
	engine := agent.DatabaseEngine("")
	if i.Kind == instance.Container {
		if engine = agent.DatabaseEngine(i.Spec.BackupExport); !engine.Loads() {
			engine = agent.EngineOfImage(i.Spec.Image)
		}
	}
	if string(engine) != export.Database {
		return invalid("this is an export of %s, and %q does not run one", export.Database, i.Name)
	}
	v, err := s.look(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(v.instances, func(o Instance) bool { return o.ID == i.ID })
	switch {
	case at < 0:
		return instance.Errorf(instance.CodeNotFound, "%q has just been deleted", i.Name)
	case v.instances[at].actual != instance.Running:
		return invalid("%q does not run: start it first, since it loads the export itself", i.Name)
	case len(v.group(i.ID)) > 1:
		return invalid("%q has replicas: bring it back to one instance first", i.Name)
	case req.NoSafety && i.Spec.Protected:
		return instance.Errorf(instance.CodeProtected, "%q is protected: what it holds must be saved first", i.Name)
	}
	if out.group, err = s.findGroup(ctx, i.Group); err != nil {
		return err
	}
	out.target, out.spec, out.params.Export, out.params.Backup = i, i.Spec, true, b.ID
	if b.Error != "" {
		out.warnings = append(out.warnings, "the last check of this backup failed: "+b.Error)
	}
	if _, err := s.planSafety(ctx, out, req, i, instance.PauseMode); err != nil {
		return err
	}
	out.actions = append(out.actions, fmt.Sprintf("replace the database of %s by the export made on %s", i.Name, b.CreatedAt.Format(time.RFC3339)))
	out.warnings = append(out.warnings, fmt.Sprintf("what uses %s loses its connection, and what it writes meanwhile is lost: stop it first if it matters", i.Name))
	out.stops = append(out.stops, i.Name)
	return nil
}

// ReadExport gives the export of a backup. begin is called once it is there, with the name
// of a file for it.
func (s *Service) ReadExport(ctx context.Context, id string, begin func(b Backup, file string) io.Writer) error {
	b, err := s.Backup(ctx, id)
	if err != nil {
		return err
	}
	if b.Status != store.BackupSucceeded || b.Export == nil || b.Export.Error != "" {
		return invalid("this backup has no export")
	}
	from, err := s.archive(ctx, b.Backup)
	if err != nil {
		return err
	}
	extension := map[string]string{string(agent.PostgreSQL): ".dump", string(agent.MariaDB): ".sql"}[b.Export.Database]
	if extension == "" {
		extension = ".export"
	}
	return s.agent.ReadExport(ctx, from, begin(b, b.Instance+"-"+b.CreatedAt.UTC().Format("20060102-150405")+extension))
}

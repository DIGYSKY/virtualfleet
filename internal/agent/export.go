package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// An export is what a container gives of its data itself, just before the copy of its
// volumes (ADR-0065). It is one more part of the backup, which is good without it: when it
// fails, the backup says so.

const (
	exportTime  = time.Hour       // unless the instance has a limit of its own
	exportGrace = 5 * time.Second // for the program to end by itself after its limit

	// exportScript stops a command after $1 seconds, where the image has what it takes:
	// closing what it writes to is not enough for one that writes nothing.
	exportScript = `if timeout -k 1 5 true 2>/dev/null; then exec timeout -k 1 "$1" sh -c "$2"; fi; exec sh -c "$2"`
)

// ExportOf tells which database VirtualFleet knows how to export in a container, if any.
func ExportOf(spec instance.Spec) DatabaseEngine {
	engine := EngineOfImage(spec.Image)
	has := func(names ...string) bool {
		for _, name := range names {
			if spec.HasVariable(name) || spec.HasVariable(name+"_FILE") {
				return true
			}
		}
		return false
	}
	// Its script finds the database there, and nowhere else.
	if engine == MariaDB && !has("MARIADB_DATABASE", "MYSQL_DATABASE") {
		return ""
	}
	return engine
}

// Loads says whether VirtualFleet knows how to load the export of a database.
func (e DatabaseEngine) Loads() bool { _, known := databases[e]; return known }

type counting struct {
	to    io.Writer
	count int64
}

func (c *counting) Write(p []byte) (int, error) {
	n, err := c.to.Write(p)
	c.count += int64(n)
	return n, err
}

// export adds to a backup what the instance exports. A failure is in what it returns: only
// the end of ctx stops the backup.
func (l *Local) export(ctx context.Context, o BackupOrder, put func(backup.Part, func(io.Writer) error) error) (*backup.Exported, error) {
	engine, command := DatabaseEngine(o.Spec.BackupExport), o.Spec.BackupExport
	if engine.Loads() {
		command = databases[engine].export
	} else {
		engine = ""
	}
	out := &backup.Exported{Database: string(engine)}
	limit := exportTime
	if o.Spec.BackupExportTimeout > 0 {
		limit = time.Duration(o.Spec.BackupExportTimeout) * time.Second
	}
	err := func() error {
		s, err := l.streamer(o.Target)
		if err != nil {
			return err
		}
		if engine != "" { // it may have just started
			if s, _, err = l.databaseOf(ctx, o.Target, engine); err != nil {
				return err
			}
		}
		limited, cancel := context.WithTimeout(ctx, limit+exportGrace)
		defer cancel()
		began := time.Now()
		run := []string{"sh", "-c", exportScript, "export", strconv.Itoa(int(limit / time.Second)), command}
		err = put(backup.Part{Kind: backup.Export, Name: string(engine)}, func(to io.Writer) error {
			counted := &counting{to: to}
			err := s.Stream(limited, o.Target, run, strings.NewReader(""), counted)
			if err == nil && counted.count == 0 {
				err = errors.New("the command wrote nothing")
			}
			out.Size = counted.count
			return err
		})
		if err != nil && time.Since(began) >= limit {
			return fmt.Errorf("it did not end within %s", limit)
		}
		return err
	}()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	switch {
	case err != nil:
		out.Size, out.Error = 0, err.Error()
	case engine != "":
		if err := l.exportUsers(ctx, o, engine, put); err != nil {
			out.NoUsers = err.Error()
		}
	}
	return out, ctx.Err()
}

// exportUsers adds the users of a database, which are not in its export: they are those of
// the whole server.
func (l *Local) exportUsers(ctx context.Context, o BackupOrder, engine DatabaseEngine, put func(backup.Part, func(io.Writer) error) error) error {
	limited, cancel := context.WithTimeout(ctx, usersLimit)
	defer cancel()
	ask, err := l.asker(o.Target, engine)
	if err != nil {
		return err
	}
	users, err := ask.users(limited, engine)
	if err != nil && strings.Contains(err.Error(), "denied") || err != nil && strings.Contains(err.Error(), "global_priv") {
		return nil // nobody knows the password of root, or it is MySQL: the volumes have them anyway
	}
	if err != nil {
		return err
	}
	return put(backup.Part{Kind: backup.Users, Name: string(engine)}, func(to io.Writer) error { return json.NewEncoder(to).Encode(users) })
}

// loadUsers gives them back to a database that was just replaced.
func (l *Local) loadUsers(ctx context.Context, a *backup.Archive, target instance.Managed, engine DatabaseEngine) error {
	ask, err := l.asker(target, engine)
	if err != nil {
		return err
	}
	if err := ask.settle(ctx, engine); err != nil {
		return err
	}
	part, there := a.First(backup.Users)
	if !there || part.Name != string(engine) {
		return nil // an earlier version made the backup
	}
	in, err := a.Part(ctx, part)
	if err != nil {
		return err
	}
	var users DatabaseUsers
	if err := errors.Join(json.NewDecoder(in).Decode(&users), in.Close()); err != nil {
		return err
	}
	return ask.bringBack(ctx, users)
}

func (l *Local) streamer(target instance.Managed) (driver.Streamer, error) {
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return nil, err
	}
	s, ok := d.(driver.Streamer)
	if !ok {
		return nil, instance.Errorf(instance.CodeInvalid, "%q cannot run a program for VirtualFleet", target.Name())
	}
	return s, nil
}

// ReadExport implements Agent.
func (l *Local) ReadExport(ctx context.Context, from Archive, to io.Writer) error {
	a, err := from.open(ctx)
	if err != nil {
		return err
	}
	part, there := a.First(backup.Export)
	if !there {
		return errNoExport
	}
	in, err := a.Part(ctx, part)
	if err != nil {
		return err
	}
	_, err = io.Copy(to, in)
	return errors.Join(err, in.Close())
}

var errNoExport = instance.Errorf(instance.CodeInvalid, "this backup has no export")

// loadExport replaces what a database holds by the export of a backup, which was read to
// its end. The database goes on.
func (l *Local) loadExport(ctx context.Context, s driver.Saver, d driver.Driver, a *backup.Archive, o Order) error {
	part, there := a.First(backup.Export)
	engine := DatabaseEngine(part.Name)
	if !there || !engine.Loads() {
		return errNoExport
	}
	streamer, scripts, err := l.databaseOf(ctx, o.Target, engine)
	if err != nil {
		return err
	}
	// The new data go beside the old ones first, with their indexes.
	if err := l.checkCopyRoom(ctx, o.Target, 2*part.Size); err != nil {
		return err
	}
	if o.Safety != nil {
		if err := l.saveBefore(ctx, o, instance.PauseMode); err != nil {
			return fmt.Errorf("nothing was replaced, since what is there could not be saved first: %w", err)
		}
	}
	err = pourInto(ctx, a, part, func(in io.Reader) error {
		return streamer.Stream(ctx, o.Target, shell(scripts.restore), in, io.Discard)
	})
	switch {
	case ctx.Err() != nil: // the next attempt starts again
		return err
	case err == nil:
		if err := l.loadUsers(ctx, a, o.Target, engine); err != nil {
			return fmt.Errorf("the data is back, but not all the users of the database: %w", err)
		}
		return nil
	case scripts.keeps:
		return fmt.Errorf("nothing was replaced: %w", err)
	case o.Safety == nil:
		return fmt.Errorf("%w. Load it again, or restore another backup", err)
	}
	if stopped := d.Stop(ctx, o.Target, o.StopTimeout); stopped != nil {
		return errors.Join(err, stopped)
	}
	return errors.Join(err, l.putBack(ctx, s, o))
}

// pourInto gives a part of a backup to what reads it, and waits until nothing reads it any
// more.
func pourInto(ctx context.Context, a *backup.Archive, part backup.Part, read func(io.Reader) error) error {
	reader, writer := io.Pipe()
	poured := make(chan struct{})
	go func() {
		defer close(poured)
		in, err := a.Part(ctx, part)
		if err == nil {
			_, err = io.Copy(writer, in)
			_ = in.Close()
		}
		_ = writer.CloseWithError(err) // the end of the data only when all is there
	}()
	err := read(reader)
	_ = reader.CloseWithError(errStopped)
	<-poured
	return err
}

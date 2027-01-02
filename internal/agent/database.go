package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// DatabaseEngine is a kind of database that VirtualFleet can fill.
type DatabaseEngine string

// The engines. MySQL has the programs and the variables of MariaDB, under older names.
const (
	PostgreSQL DatabaseEngine = "postgresql"
	MariaDB    DatabaseEngine = "mariadb"
)

const (
	databaseLimit = time.Hour // to copy one, or to run a script
	maxCode       = 16 << 20  // of a file of a commit
	databaseWait  = 90        // seconds before one answers
)

// DatabaseCopy asks for the data of a database in another one of the same engine.
type DatabaseCopy struct {
	From, To instance.Managed
	Engine   DatabaseEngine
	Limit    int64 // refuses a larger one
}

// EngineOfImage tells the database that an official image runs, if any.
func EngineOfImage(image string) DatabaseEngine {
	image, _, _ = strings.Cut(image, "@")
	name, _, _ := strings.Cut(path.Base(image), ":")
	switch name {
	case "postgres", "postgis", "pgvector", "timescaledb":
		return PostgreSQL
	case "mariadb", "mysql":
		return MariaDB
	}
	return ""
}

// databaseScripts are what the containers run. They find the names and the passwords
// where the official images do, so that none leaves its container. "$" is all that
// changes: no value comes from outside.
type databaseScripts struct {
	wait, size, dump, empty, load, run string

	// ask runs some SQL like run, and gives its answer. One line is one row.
	ask string

	// export writes what a backup keeps, and restore replaces the database by it. keeps
	// says that one that fails leaves what was there.
	export, restore string
	keeps           bool
}

const (
	postgresNames = `set -e
value() { eval "f=\${$1_FILE:-}; v=\${$1:-}"; if [ -n "$f" ]; then cat "$f"; else printf %s "$v"; fi; }
u=$(value POSTGRES_USER); u=${u:-postgres}
d=$(value POSTGRES_DB); d=${d:-$u}
`
	mariadbNames = `set -e
value() { eval "f=\${$1_FILE:-}; v=\${$1:-}"; if [ -n "$f" ]; then cat "$f"; else printf %s "$v"; fi; }
either() { r=$(value "MARIADB_$1"); [ -n "$r" ] || r=$(value "MYSQL_$1"); printf %s "$r"; }
c=mariadb; command -v mariadb >/dev/null 2>&1 || c=mysql
u=root; MYSQL_PWD=$(either ROOT_PASSWORD)
if [ -z "$MYSQL_PWD" ] && [ -n "$(either USER)" ]; then u=$(either USER); MYSQL_PWD=$(either PASSWORD); fi # the one of root may be random
export MYSQL_PWD
d=$(either DATABASE)
[ -n "$d" ] || { echo "the container names no database in MARIADB_DATABASE or MYSQL_DATABASE" >&2; exit 1; }
`
	mariadbDump = `
if [ $c = mariadb ]; then t=mariadb-dump; else t=mysqldump; fi
exec $t -u "$u" --single-transaction --quick --routines --triggers --events --no-tablespaces "$d"`
	mariadbEmpty = "n=$(printf %s \"$d\" | sed 's/`/``/g')\n" + "$c -u \"$u\" -e \"DROP DATABASE IF EXISTS \\`$n\\`; CREATE DATABASE \\`$n\\`\" </dev/null"
)

var databases = map[DatabaseEngine]databaseScripts{
	PostgreSQL: {
		// Over TCP: the first start answers on its socket before it is ready.
		wait: postgresNames + `i=0; until pg_isready -q -h 127.0.0.1 -U "$u" -d "$d"; do i=$((i+1)); [ $i -lt ` + strconv.Itoa(databaseWait) + ` ] || { echo "PostgreSQL does not answer" >&2; exit 1; }; sleep 1; done`,
		size: postgresNames + `exec psql -XAtq -U "$u" -d "$d" -c "SELECT pg_database_size(current_database())"`,
		dump: postgresNames + `exec pg_dump -U "$u" -d "$d" -Fc -Z1 --no-owner --no-privileges`,
		empty: postgresNames + `exec psql -Xq -v ON_ERROR_STOP=1 -v name="$d" -U "$u" -d template1 <<'SQL'
SET client_min_messages = warning;
DROP DATABASE IF EXISTS :"name" WITH (FORCE);
CREATE DATABASE :"name";
SQL`,
		load: postgresNames + `exec pg_restore -U "$u" -d "$d" --no-owner --no-privileges --exit-on-error`,
		run:  postgresNames + `exec psql -Xq -v ON_ERROR_STOP=1 -U "$u" -d "$d" -f -`,
		ask:  postgresNames + `exec psql -XAtq -v ON_ERROR_STOP=1 -v VERBOSITY=terse -U "$u" -d "$d" -f -`,
		// The backup compresses it better. It has the owners, for who loads it by hand.
		export: postgresNames + `exec pg_dump -U "$u" -d "$d" -Fc -Z0`,
		// Beside, then in its place: what uses the database would write in a new one that
		// is not complete.
		restore: postgresNames + `t=virtualfleet_restore
on() { psql -Xq -v ON_ERROR_STOP=1 -v name="$d" -v temporary=$t -U "$u" -d template1; }
on <<'SQL'
SET client_min_messages = warning;
DROP DATABASE IF EXISTS :"temporary" WITH (FORCE);
CREATE DATABASE :"temporary";
SQL
if ! pg_restore -U "$u" -d $t --no-owner --no-privileges --exit-on-error; then
echo 'DROP DATABASE :"temporary" WITH (FORCE);' | on
exit 1
fi
on <<'SQL'
SET client_min_messages = warning;
DROP DATABASE IF EXISTS :"name" WITH (FORCE);
ALTER DATABASE :"temporary" RENAME TO :"name";
SQL`,
		keeps: true,
	},
	MariaDB: {
		wait: mariadbNames + `a=mariadb-admin; [ $c = mariadb ] || a=mysqladmin
i=0; until $a ping -h 127.0.0.1 -u "$u" --silent >/dev/null 2>&1; do i=$((i+1)); [ $i -lt ` + strconv.Itoa(databaseWait) + ` ] || { echo "the database does not answer" >&2; exit 1; }; sleep 1; done`,
		size:  mariadbNames + `exec $c -u "$u" -N -B -e "SELECT COALESCE(SUM(data_length + index_length), 0) FROM information_schema.tables WHERE table_schema = DATABASE()" "$d"`,
		dump:  mariadbNames + mariadbDump,
		empty: mariadbNames + mariadbEmpty,
		load:  mariadbNames + `exec $c -u "$u" "$d"`,
		run:   mariadbNames + `exec $c -u "$u" "$d"`,
		ask: mariadbNames + `m=$(either USER | sed 's/\\/\\\\/g' | sed "s/'/''/g")
{ printf "SET @vf_main = '%s';\n" "$m"; cat; } | $c -u "$u" -N -B -r "$d"`,

		export:  mariadbNames + mariadbDump,
		restore: mariadbNames + mariadbEmpty + "\n" + `exec $c -u "$u" "$d"`,
	},
}

// databaseOf finds the driver of a database, once it answers.
func (l *Local) databaseOf(ctx context.Context, target instance.Managed, engine DatabaseEngine) (driver.Streamer, databaseScripts, error) {
	scripts, known := databases[engine]
	if !known {
		return nil, scripts, fmt.Errorf("unknown kind of database %q", engine)
	}
	if err := target.Check(); err != nil {
		return nil, scripts, err
	}
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return nil, scripts, err
	}
	s, ok := d.(driver.Streamer)
	if !ok {
		return nil, scripts, instance.Errorf(instance.CodeInvalid, "%q cannot run a program for VirtualFleet", target.Name())
	}
	return s, scripts, s.Stream(ctx, target, shell(scripts.wait), strings.NewReader(""), io.Discard)
}

func shell(script string) []string { return []string{"sh", "-c", script} }

// CopyDatabase implements Agent. It goes through an export: the passwords of the source
// are not in it, and the source goes on.
func (l *Local) CopyDatabase(ctx context.Context, o DatabaseCopy) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, databaseLimit)
	defer cancel()
	from, scripts, err := l.databaseOf(ctx, o.From, o.Engine)
	if err != nil {
		return 0, err
	}
	to, _, err := l.databaseOf(ctx, o.To, o.Engine)
	if err != nil {
		return 0, err
	}
	var text bytes.Buffer
	if err := from.Stream(ctx, o.From, shell(scripts.size), strings.NewReader(""), &text); err != nil {
		return 0, err
	}
	size, err := strconv.ParseInt(strings.TrimSpace(text.String()), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("unexpected size of a database: %q", text.String())
	}
	if o.Limit > 0 && size > o.Limit {
		return size, instance.Errorf(instance.CodeInvalid, "%s has %d MiB of data, and the copies for the previews stop at %d MiB: allow more, or choose another way to fill them", o.From.Name(), size>>20, o.Limit>>20)
	}
	if err := l.checkCopyRoom(ctx, o.To, size); err != nil {
		return size, err
	}
	if err := to.Stream(ctx, o.To, shell(scripts.empty), strings.NewReader(""), io.Discard); err != nil {
		return size, err
	}
	reader, writer := io.Pipe()
	dumped := make(chan error, 1)
	go func() {
		err := from.Stream(ctx, o.From, shell(scripts.dump), strings.NewReader(""), writer)
		_ = writer.CloseWithError(err) // the end of the data only when all is there
		dumped <- err
	}()
	loaded := to.Stream(ctx, o.To, shell(scripts.load), reader, io.Discard)
	_ = reader.CloseWithError(errStopped)
	err = <-dumped
	if loaded != nil && (err == nil || errors.Is(err, errStopped) || errors.Is(loaded, err)) {
		err = loaded
	}
	if err != nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return size, err
	}
	return size, l.settle(ctx, o.To, o.Engine)
}

func (l *Local) settle(ctx context.Context, target instance.Managed, engine DatabaseEngine) error {
	ask, err := l.asker(target, engine)
	if err != nil {
		return err
	}
	return ask.settle(ctx, engine)
}

var errStopped = errors.New("the copy stopped")

// checkCopyRoom refuses to fill the disk of the node. In a VM, only its own is at stake.
func (l *Local) checkCopyRoom(ctx context.Context, to instance.Managed, size int64) error {
	if to.Parent().ID() != "" {
		return nil
	}
	d, err := l.driverOf(to.Parent(), to.Kind())
	if err != nil {
		return err
	}
	places, err := d.Places(ctx)
	if err != nil || len(places) == 0 {
		return err
	}
	fs, err := l.Machine.Holding(places[0].Path)
	if errors.Is(err, host.ErrUnsupported) || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if free := fs.Capacity - fs.Used; free < size+spareRoom {
		return instance.Errorf(instance.CodeInvalid, "%s has %d MiB left, which is not enough for a copy of %d MiB", fs.Mount, free>>20, size>>20)
	}
	return nil
}

// EmptyDatabase implements Agent.
func (l *Local) EmptyDatabase(ctx context.Context, target instance.Managed, engine DatabaseEngine) error {
	ctx, cancel := context.WithTimeout(ctx, databaseLimit)
	defer cancel()
	d, scripts, err := l.databaseOf(ctx, target, engine)
	if err != nil {
		return err
	}
	if err := d.Stream(ctx, target, shell(scripts.empty), strings.NewReader(""), io.Discard); err != nil {
		return err
	}
	return l.settle(ctx, target, engine)
}

// RunSQL implements Agent.
func (l *Local) RunSQL(ctx context.Context, target instance.Managed, engine DatabaseEngine, script string) error {
	ctx, cancel := context.WithTimeout(ctx, databaseLimit)
	defer cancel()
	d, scripts, err := l.databaseOf(ctx, target, engine)
	if err != nil {
		return err
	}
	return d.Stream(ctx, target, shell(scripts.run), strings.NewReader(script), io.Discard)
}

// ReadCode implements Agent.
func (l *Local) ReadCode(ctx context.Context, order LookOrder) (text string, err error) {
	if l.Builds == "" {
		return "", instance.Errorf(instance.CodeUnavailable, "this node cannot read repositories")
	}
	l.looking.Lock()
	defer l.looking.Unlock()
	ctx, cancel := context.WithTimeout(ctx, lookTimeout)
	defer cancel()
	dir, _, remove, err := l.clone(ctx, "look", order.Repository, order.Commit)
	defer func() { err = errors.Join(err, remove()) }()
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir) // a link cannot lead out of it
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(order.File)
	if err != nil {
		return "", instance.Errorf(instance.CodeInvalid, "the repository has no file %q that can be read", order.File)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxCode+1))
	switch {
	case err != nil:
		return "", instance.Errorf(instance.CodeInvalid, "%q is not a file that can be read", order.File)
	case len(data) > maxCode:
		return "", instance.Errorf(instance.CodeInvalid, "%q has more than %d MiB", order.File, maxCode>>20)
	}
	return string(data), nil
}

package agent

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	countTimeout = 10 * time.Second
	// countQuery gives the limit, then how many connections come from each address.
	// Those of PostgreSQL itself do not count in the limit.
	countQuery = `SELECT 'max', current_setting('max_connections') UNION ALL ` +
		`(SELECT coalesce(host(client_addr), ''), count(*)::text FROM pg_stat_activity ` +
		`WHERE backend_type = 'client backend' AND pid <> pg_backend_pid() GROUP BY 1)`
)

// Connections are those that a PostgreSQL has.
type Connections struct {
	Limit int
	Used  int
	// From counts them by the address that they come from. That of a local one is empty.
	From map[string]int
	// Full says that it refused the one that would have counted the others.
	Full bool
}

// Connections implements Agent. It goes through the socket of the container, where the
// official image asks for no password.
func (l *Local) Connections(ctx context.Context, target instance.Managed, user, database string) (Connections, error) {
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return Connections{}, err
	}
	p, ok := d.(driver.Prober)
	if !ok {
		return Connections{}, instance.Errorf(instance.CodeInvalid, "%q cannot run a program for VirtualFleet", target.Name())
	}
	ctx, cancel := context.WithTimeout(ctx, countTimeout)
	defer cancel()
	place := fmt.Sprintf("user='%s' dbname='%s' connect_timeout=5 application_name=virtualfleet options='-c statement_timeout=5s'", user, database)
	out, err := p.Output(ctx, target, []string{"psql", "-XAtq", "-F", " ", "-d", place, "-c", countQuery})
	if err != nil {
		if text := err.Error(); strings.Contains(text, "too many clients already") || strings.Contains(text, "remaining connection slots are reserved") {
			return Connections{Full: true}, nil
		}
		return Connections{}, err
	}
	return readConnections(out)
}

func readConnections(text string) (Connections, error) {
	out := Connections{From: map[string]int{}}
	for line := range strings.Lines(text) {
		from, number, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		n, err := strconv.Atoi(number)
		if err != nil {
			return Connections{}, fmt.Errorf("unexpected answer of PostgreSQL: %q", line)
		}
		if from == "max" {
			out.Limit = n
			continue
		}
		out.From[from] = n
		out.Used += n
	}
	if out.Limit <= 0 {
		return Connections{}, errors.New("PostgreSQL did not tell its limit")
	}
	return out, nil
}

// Package agenttest plays what the agent speaks to.
package agenttest

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Roll plays the users of a PostgreSQL. It only understands what makes one, deletes one or
// gives a role.
type Roll struct {
	mu     sync.Mutex
	users  map[string]map[string]any
	said   []string
	refuse bool
}

var (
	madeRole    = regexp.MustCompile(`CREATE ROLE "([^"]+)" (LOGIN|NOLOGIN)`)
	droppedRole = regexp.MustCompile(`DROP ROLE "([^"]+)"`)
	grantedRole = regexp.MustCompile(`(GRANT|REVOKE) "?(\w+)"?(?:, \w+)* (?:TO|FROM) "([^"]+)"`)
	loginOf     = regexp.MustCompile(`ALTER ROLE "([^"]+)" (LOGIN|NOLOGIN)`)
)

// NewRoll gives a database that only has its main user.
func NewRoll(main string) *Roll {
	return &Roll{users: map[string]map[string]any{main: {"name": main, "main": true}}}
}

// Stream answers in the place of the programs of a container.
func (r *Roll) Stream(_ string, _ []string, in io.Reader, out io.Writer) error {
	raw, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	text := string(raw)
	if strings.Contains(text, "json_build_object") {
		lines := json.NewEncoder(out)
		err := lines.Encode(map[string]any{"database": "app"})
		for _, name := range slices.Sorted(maps.Keys(r.users)) {
			err = errors.Join(err, lines.Encode(r.users[name]))
		}
		return err
	}
	if r.refuse {
		return errors.New("psql: ERROR:  not today")
	}
	r.said = append(r.said, text)
	if m := madeRole.FindStringSubmatch(text); m != nil {
		r.users[m[1]] = map[string]any{"name": m[1], "role": m[2] == "NOLOGIN"}
	}
	for _, m := range grantedRole.FindAllStringSubmatch(text, -1) {
		u := r.users[m[3]]
		roles, _ := u["roles"].([]string)
		switch {
		case m[1] == "GRANT":
			roles = append(roles, m[2])
		case strings.HasPrefix(m[2], "virtualfleet_"): // all the profiles at once
			roles = slices.DeleteFunc(roles, func(name string) bool { return strings.HasPrefix(name, "virtualfleet_") })
		default:
			roles = slices.DeleteFunc(roles, func(name string) bool { return name == m[2] })
		}
		u["roles"] = roles
	}
	if m := loginOf.FindStringSubmatch(text); m != nil {
		r.users[m[1]]["disabled"] = m[2] == "NOLOGIN"
	}
	if m := droppedRole.FindStringSubmatch(text); m != nil {
		delete(r.users, m[1])
	}
	return nil
}

// Set changes what the database says of a user.
func (r *Roll) Set(name, field string, value any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users[name][field] = value
}

// Refuse says whether the database refuses every change.
func (r *Roll) Refuse(yes bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refuse = yes
}

// Last is the last change that was asked for.
func (r *Roll) Last() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.said[len(r.said)-1]
}

package instance

import (
	"encoding/json"
	"errors"
)

// TrialGroup and TrialPrefix mark the copies that only live for the trial of a backup
// (ADR-0067): nobody can have a group of that name, and these instances are shown to no one.
const (
	TrialGroup  = "@trial"
	TrialPrefix = "vf-trial-"
)

// Managed is the right to write to one instance. Drivers accept nothing else,
// and only the state (package store) may make one: a test enforces it. This is
// the first of the two guards that keep existing instances safe (ADR-0008).
type Managed struct {
	id, name, group string
	kind            Kind
	parent          *Managed // nil on the node itself
}

// NewManaged must only be called by package store, from what the state holds.
func NewManaged(kind Kind, id, name, group string) Managed {
	return Managed{id: id, name: name, group: group, kind: kind}
}

// In gives the same right inside another instance.
func (m Managed) In(parent Managed) Managed {
	m.parent = &parent
	return m
}

// Parent returns the instance that this one runs in, or the zero value on the
// node itself.
func (m Managed) Parent() Managed {
	if m.parent == nil {
		return Managed{}
	}
	return *m.parent
}

// ID returns VirtualFleet's identifier of the instance.
func (m Managed) ID() string { return m.id }

// Name returns the name of the instance for its engine: without its parent.
func (m Managed) Name() string { return m.name }

// Group returns the group of the instance.
func (m Managed) Group() string { return m.group }

// Kind returns the type of the instance.
func (m Managed) Kind() Kind { return m.kind }

// Marker returns what must be written on the instance.
func (m Managed) Marker() Marker { return Marker{ID: m.id, Group: m.group} }

// Check refuses a zero value, which anyone can write.
func (m Managed) Check() error {
	if m.id == "" || m.name == "" {
		return Errorf(CodeReadOnly, "refusing to write to an instance that VirtualFleet does not manage")
	}
	return nil
}

type managedJSON struct {
	Kind   Kind     `json:"kind"`
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Group  string   `json:"group"`
	Parent *Managed `json:"parent,omitempty"`
}

// MarshalJSON lets an order reach a remote agent (ADR-0002).
func (m Managed) MarshalJSON() ([]byte, error) {
	return json.Marshal(managedJSON{Kind: m.kind, ID: m.id, Name: m.name, Group: m.group, Parent: m.parent})
}

// UnmarshalJSON reads an order on the side of the agent.
func (m *Managed) UnmarshalJSON(data []byte) error {
	var v managedJSON
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	if v.ID == "" || v.Name == "" {
		return errors.New("incomplete managed instance")
	}
	*m = NewManaged(v.Kind, v.ID, v.Name, v.Group)
	m.parent = v.Parent
	return nil
}

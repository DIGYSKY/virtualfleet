package core

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	interfaceSetting = "interface"
	interfaceKeysKey = "interface-certificate"
	interfaceID      = "interface" // among the entrypoints, whose IDs are UUIDs
	interfaceName    = "VirtualFleet"
)

// InterfaceSource says which certificate the web interface shows on its domain.
type InterfaceSource string

// The certificates it can show.
const (
	SourceAuto         InterfaceSource = "auto"         // from the authority
	SourceOwn          InterfaceSource = "own"          // given by the user
	SourceVirtualFleet InterfaceSource = "virtualfleet" // the one that VirtualFleet signs, unknown to the browsers
)

// InterfaceSettings gives the web interface a domain on the port of HTTPS, which
// it shares with the entrypoints. The address of "vfctl serve" stays as it is,
// with the certificate of VirtualFleet: whatever happens here, there is a way in.
type InterfaceSettings struct {
	Host   string          `json:"host"` // empty: none
	Source InterfaceSource `json:"source"`
	// Open lets the Internet in by this domain, which then asks everyone for the
	// double authentication. Else, only the local network enters.
	Open bool `json:"open,omitempty"`
}

// InterfaceChange holds the new values. What is nil does not change.
type InterfaceChange struct {
	Host   *string // empty to have none
	Source *InterfaceSource
	Keys   *traffic.KeyPair // for SourceOwn
	Open   *bool
}

// InterfaceAccess is how to reach the web interface by its domain.
type InterfaceAccess struct {
	InterfaceSettings
	Problem     string       // why it does not answer there
	Certificate *Certificate // nil with the one of VirtualFleet
	Authority   string       // who issues the automatic certificates
	Reach       *Reach       // nil while it is not open, or not known yet
}

// interfaceKeys is the certificate that is kept, with where it comes from.
type interfaceKeys struct {
	traffic.KeyPair
	Issued bool `json:"issued"` // by the authority
}

// front is the web interface seen as one more entrypoint.
type front struct {
	InterfaceSettings
	entry store.Entrypoint
	keys  *interfaceKeys // nil without one for this domain
}

// issued is the certificate from the authority, if there is one.
func (f *front) issued() *traffic.KeyPair {
	if f.keys == nil || !f.keys.Issued {
		return nil
	}
	return &f.keys.KeyPair
}

// front returns nil when the interface has no domain.
func (s *Service) front(ctx context.Context) (*front, error) {
	out := &front{}
	if err := s.store.Setting(ctx, interfaceSetting, &out.InterfaceSettings); err != nil || out.Host == "" {
		return nil, err
	}
	out.entry = s.interfaceEntry(out.InterfaceSettings)
	text, err := s.store.Secret(ctx, interfaceKeysKey)
	if err != nil || text == "" {
		return out, err
	}
	keys := &interfaceKeys{}
	if err := json.Unmarshal([]byte(text), keys); err != nil {
		return nil, err
	}
	if out.Source == SourceOwn || certs.Covers(keys.KeyPair, out.Host) == nil {
		out.keys = keys
	}
	return out, nil
}

func (s *Service) interfaceEntry(i InterfaceSettings) store.Entrypoint {
	return store.Entrypoint{ID: interfaceID, Name: interfaceName, Spec: store.EntrypointSpec{
		Protocol: traffic.HTTPS, Port: s.interfacePort, Host: i.Host, AutoCertificate: i.Source == SourceAuto,
	}}
}

// listeners returns the entrypoints, then the web interface if it has a domain:
// all that shares the ports of the node.
func (s *Service) listeners(ctx context.Context) ([]store.Entrypoint, error) {
	all, err := s.store.Entrypoints(ctx)
	if err != nil {
		return nil, err
	}
	f, err := s.front(ctx)
	if err != nil || f == nil {
		return all, err
	}
	return append(all, f.entry), nil
}

func (s *Service) saveInterfaceKeys(ctx context.Context, keys *interfaceKeys) error {
	if keys == nil {
		return s.store.SetSecret(ctx, interfaceKeysKey, "")
	}
	text, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	return s.store.SetSecret(ctx, interfaceKeysKey, string(text))
}

// Interface tells how to reach the web interface by its domain.
func (s *Service) Interface(ctx context.Context) (InterfaceAccess, error) {
	f, err := s.front(ctx)
	if err != nil || f == nil {
		return InterfaceAccess{Authority: s.certifier.authorityName()}, err
	}
	now := s.router.read(ctx)
	out := s.describeInterface(f, now)
	if f.Open && out.Problem == "" {
		seen := now.byID[interfaceID]
		out.Reach = s.scout.reach(f.entry, measured{visited4: seen.Visited4, visited6: seen.Visited6})
	}
	return out, nil
}

func (s *Service) describeInterface(f *front, now sample) InterfaceAccess {
	out := InterfaceAccess{InterfaceSettings: f.InterfaceSettings, Problem: now.byID[interfaceID].Problem, Authority: s.certifier.authorityName()}
	switch {
	case f.Source == SourceAuto:
		out.Certificate = s.certifier.describe(f.entry, f.issued())
	case f.Source == SourceOwn && f.keys != nil:
		out.Certificate = s.certifier.describe(f.entry, &f.keys.KeyPair)
	}
	return out
}

// changeInterface checks everything first: what works stays until then. While a
// new certificate is on its way, the previous one serves if it is for the same
// domain, or else the one of VirtualFleet.
func (s *Service) changeInterface(ctx context.Context, change InterfaceChange) error {
	s.entrypointLock.Lock() // two of them must not get the same domain
	defer s.entrypointLock.Unlock()
	before, err := s.front(ctx)
	if err != nil {
		return err
	}
	var next InterfaceSettings
	var keys *interfaceKeys
	if before != nil {
		next, keys = before.InterfaceSettings, before.keys
	}
	set(&next.Host, change.Host)
	set(&next.Source, change.Source)
	set(&next.Open, change.Open)
	if change.Keys != nil {
		next.Source, keys = SourceOwn, &interfaceKeys{KeyPair: *change.Keys}
	}
	if next.Source == "" {
		next.Source = SourceAuto
	}
	entry := s.interfaceEntry(next)
	if err := normalizeHost(&entry.Spec); err != nil && next.Host != "" {
		return err
	}
	next.Host = entry.Spec.Host
	switch {
	case next.Host == "" && change.Open != nil && *change.Open:
		return invalid("give the domain of the interface as well: it is what the Internet will use")
	case next.Host == "" && (change.Source != nil || change.Keys != nil):
		return invalid("give the domain of the interface as well: without one, it keeps the certificate of VirtualFleet")
	case next.Host == "":
		next, keys = InterfaceSettings{}, nil
	default:
		if err := s.checkInterface(ctx, entry, before == nil); err != nil {
			return err
		}
	}
	switch {
	case next.Source == SourceVirtualFleet && next.Open:
		return invalid("to open the interface to the Internet, it needs a certificate that the browsers know: nothing else tells this node from an impostor")
	case next.Source == SourceVirtualFleet:
		keys = nil
	case next.Source == SourceOwn && (keys == nil || keys.Issued):
		return invalid("the certificate is missing: give it with its key")
	case next.Source == SourceOwn:
		if err := certs.Covers(keys.KeyPair, next.Host); err != nil {
			return invalid("%s", err)
		}
	}
	if err := s.saveInterfaceKeys(ctx, keys); err != nil {
		return err
	}
	if err := s.store.SetSetting(ctx, interfaceSetting, next); err != nil {
		return err
	}
	s.certifier.forget(interfaceID)
	s.router.sync(ctx)
	s.registrar.wake()
	s.certifier.wake()
	s.scout.wake()
	return nil
}

func (s *Service) checkInterface(ctx context.Context, entry store.Entrypoint, opens bool) error {
	others, err := s.store.Entrypoints(ctx)
	if err != nil {
		return err
	}
	if err := conflict(entry, others); err != nil || !opens {
		return err
	}
	v, err := s.look(ctx)
	if err != nil {
		return err
	}
	return s.checkPort(ctx, entry.Spec, v)
}

// interfaceIssued keeps what the authority gave, unless the settings changed
// meanwhile.
func (s *Service) interfaceIssued(ctx context.Context, host string, pair traffic.KeyPair) error {
	s.entrypointLock.Lock()
	defer s.entrypointLock.Unlock()
	f, err := s.front(ctx)
	if err != nil || f == nil || f.Source != SourceAuto || f.Host != host {
		return err
	}
	return s.saveInterfaceKeys(ctx, &interfaceKeys{KeyPair: pair, Issued: true})
}

// judged gives the web interface the shape that the sentinel knows. It has no
// name: this is how to tell it from an entrypoint.
func (a InterfaceAccess) judged() Entrypoint {
	out := Entrypoint{Entrypoint: store.Entrypoint{ID: interfaceID}, State: Serving, Problem: a.Problem, Certificate: a.Certificate}
	if a.Problem != "" {
		out.State = Closed
	}
	return out
}

// listenerCalled names what has a domain or a port, for a person.
func listenerCalled(e store.Entrypoint) string {
	if e.ID == interfaceID {
		return "the interface of VirtualFleet"
	}
	return fmt.Sprintf("the entrypoint %q", e.Name)
}

func (s *Service) certificateEvent(e store.Entrypoint, action string) {
	event := Event{Time: time.Now().UTC(), Kind: EntrypointEvent, Action: action, Entrypoint: e.Name}
	if e.ID == interfaceID {
		event.Kind, event.Entrypoint = SettingsEvent, ""
	}
	s.hub.publish(event)
}

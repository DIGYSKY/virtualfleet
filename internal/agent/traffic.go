package agent

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/firewall"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/proxy"
	"github.com/DIGYSKY/virtualfleet/internal/systemd"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const resolveTimeout = 3 * time.Second

// SetInterface gives what answers to the domain of the web interface. It must
// come before the first call to Serve.
func (l *Local) SetInterface(i proxy.Interface) { l.proxy.Interface = &i }

// KeepPorts gives what holds the ports of the entrypoints during a restart. It must
// come before the first call to Serve.
func (l *Local) KeepPorts(s *systemd.Store) { l.proxy.Kept = s }

// Serve implements Agent.
func (l *Local) Serve(_ context.Context, routes []traffic.Route) {
	if l.Base != nil {
		l.serving.Do(func() { l.proxy.Place = l.Base.Find })
	}
	l.proxy.Set(routes)
}

// Visits implements Agent.
func (l *Local) Visits(context.Context) traffic.Visits { return l.proxy.Visits() }

// Locate implements Agent.
func (l *Local) Locate(ctx context.Context, wanted bool) {
	if l.Base != nil {
		l.Base.Refresh(ctx, wanted)
	}
}

// Places implements Agent.
func (l *Local) Places(context.Context) traffic.PlacesState {
	if l.Base == nil {
		return traffic.PlacesState{}
	}
	return l.Base.State()
}

// Protect implements Agent.
func (l *Local) Protect(ctx context.Context, guards []firewall.Guard) error {
	return l.Firewall.Set(ctx, guards)
}

// Pass implements Agent.
func (l *Local) Pass(ctx context.Context, bridges []string) error {
	return l.Firewall.Pass(ctx, bridges)
}

// Naming implements Agent.
func (l *Local) Naming(ctx context.Context, link string) ([]string, int, error) {
	return l.Firewall.Naming(ctx, link)
}

// CheckFirewall implements Agent.
func (l *Local) CheckFirewall(ctx context.Context) error { return l.Firewall.Check(ctx) }

// Traffic implements Agent.
func (l *Local) Traffic(context.Context) []traffic.Reading { return l.proxy.Read() }

// Close ends the entrypoints, once their requests in progress are done or ctx
// has ended.
func (l *Local) Close(ctx context.Context) { l.proxy.Close(ctx) }

// PortUse implements Agent.
func (l *Local) PortUse(ctx context.Context, network, address string, port uint16, try bool) traffic.PortUse {
	at := net.JoinHostPort(address, strconv.Itoa(int(port)))
	if l.proxy.Holds(network, at) {
		return traffic.PortUse{Free: true}
	}
	holder, found := l.Machine.Listener(network, port)
	if !try {
		return traffic.PortUse{Free: !found, Holder: holder}
	}
	var lc net.ListenConfig
	var listener io.Closer
	var err error
	if network == "udp" {
		listener, err = lc.ListenPacket(ctx, network, at)
	} else {
		listener, err = lc.Listen(ctx, network, at)
	}
	if err == nil {
		_ = listener.Close()
		return traffic.PortUse{Free: true}
	}
	return traffic.PortUse{Denied: errors.Is(err, syscall.EACCES), Holder: holder}
}

// Probe implements Agent.
func (l *Local) Probe(ctx context.Context, check traffic.Check, in instance.Managed, address, host string) string {
	if err := l.proxy.Probe(ctx, check, in, address, host); err != nil {
		return err.Error()
	}
	return ""
}

// Resolve implements Agent.
func (l *Local) Resolve(ctx context.Context, host string) Destination {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	found, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return Destination{}
	}
	var own []string
	interfaces, _ := net.InterfaceAddrs()
	for _, a := range interfaces {
		if network, ok := a.(*net.IPNet); ok {
			own = append(own, network.IP.String())
		}
	}
	var out Destination
	for _, ip := range found {
		address := ip.Unmap().String()
		out.Addresses = append(out.Addresses, address)
		out.Here = out.Here || slices.Contains(own, address)
	}
	return out
}

// PublicAddress implements Agent.
func (l *Local) PublicAddress(ctx context.Context, v6 bool) (string, error) {
	address, err := l.Machine.PublicAddress(ctx, v6)
	if errors.Is(err, host.ErrNoRoute) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return address.String(), nil
}

// LocalAddress implements Agent.
func (l *Local) LocalAddress(ctx context.Context) string {
	if address, ok := l.Machine.LocalAddress(ctx); ok {
		return address.String()
	}
	return ""
}

// Reach implements Agent.
func (l *Local) Reach(ctx context.Context, name string, port uint16, chain []byte) (host.Reach, error) {
	return l.Machine.Reach(ctx, name, port, chain)
}

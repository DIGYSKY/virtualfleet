// Package traffic holds the vocabulary of the entrypoints: what the server asks
// a node to serve, and what the node measures. It is plain data, so that it can
// cross a network between the server and an agent (ADR-0002).
package traffic

import (
	"math"
	"net/netip"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Protocol is what an entrypoint speaks to its clients.
type Protocol string

// The protocols.
const (
	HTTPS Protocol = "https" // the instances behind it speak HTTP
	HTTP  Protocol = "http"
	TCP   Protocol = "tcp"
	UDP   Protocol = "udp"
)

// Web says whether the entrypoint understands requests, and so can sort them by
// domain.
func (p Protocol) Web() bool { return p == HTTPS || p == HTTP }

// Network is "tcp" or "udp": each has its own ports.
func (p Protocol) Network() string {
	if p == UDP {
		return "udp"
	}
	return "tcp"
}

// Algorithm chooses the instance that gets the next request.
type Algorithm string

// The algorithms.
const (
	LeastConn  Algorithm = "least-conn"
	RoundRobin Algorithm = "round-robin"
	Weighted   Algorithm = "weighted"
	Sticky     Algorithm = "sticky" // by cookie, or by source address in TCP and UDP
)

// Over says what happens to a request when every instance is full.
type Over string

// What can happen then.
const (
	Queue  Over = "queue"
	Reject Over = "reject"
)

// CheckKind is a way to know whether an instance works.
type CheckKind string

// The kinds of health checks.
const (
	CheckHTTP CheckKind = "http" // a page that answers with a 2xx or 3xx status
	CheckTCP  CheckKind = "tcp"  // a port that is open
	CheckUDP  CheckKind = "udp"  // a port that does not refuse: in UDP, silence says nothing
)

// Check is a health check.
type Check struct {
	Kind  CheckKind     `json:"kind"`
	Path  string        `json:"path,omitempty"`
	Every time.Duration `json:"every"`
}

// Rules says how an entrypoint shares and protects.
type Rules struct {
	Algorithm Algorithm `json:"algorithm"`
	// The weights only matter to the Weighted algorithm.
	OriginWeight  int `json:"origin_weight"`
	ReplicaWeight int `json:"replica_weight"`
	// MaxActive bounds the requests in progress on each instance, or its open
	// connections in TCP, or its sessions in UDP. 0 means no limit.
	MaxActive int   `json:"max_active"`
	Over      Over  `json:"over"`
	Queue     int   `json:"queue"` // how many may wait
	Check     Check `json:"check"`
}

// KeyPair is a certificate and its private key, in PEM.
type KeyPair struct {
	Chain []byte `json:"chain"`
	Key   []byte `json:"key"`
}

// Backend is an instance that can receive traffic.
type Backend struct {
	ID      string `json:"id"` // of the instance
	Address string `json:"address"`
	Weight  int    `json:"weight"`
	Paused  bool   `json:"paused,omitempty"` // the user took it out
	// In is the instance that it runs in, where its address counts.
	In instance.Managed `json:"in,omitzero"`
}

// Route is an entrypoint as a node must serve it.
type Route struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Protocol Protocol `json:"protocol"`
	Address  string   `json:"address,omitempty"` // every address when empty
	Port     uint16   `json:"port"`
	Host     string   `json:"host,omitempty"` // every domain when empty
	// Redirect is a port in HTTP that only sends back to this one, or 0.
	Redirect uint16 `json:"redirect,omitempty"`
	// Restricted says that only the clients of From may use it: nobody when there is
	// none.
	Restricted bool           `json:"restricted,omitempty"`
	From       []netip.Prefix `json:"from,omitempty"`
	// Password is the hash, with bcrypt, of the one to give before anything else.
	Password string `json:"password,omitempty"`
	// Relays are the only clients believed about the address of the visitor that they
	// speak for.
	Relays []netip.Prefix `json:"relays,omitempty"`
	// Counting is nil when nobody counts the visitors.
	Counting *Counting `json:"counting,omitempty"`
	// Maintenance is what to say instead of serving the site, or nil. Empty stands for
	// the usual words.
	Maintenance *string `json:"maintenance,omitempty"`
	// VisitorLimit is how many requests an address may send in a minute, or 0.
	VisitorLimit int `json:"visitor_limit,omitempty"`
	// Interface is for the web interface of VirtualFleet, on its own node: it has no
	// instance, and shows the certificate of VirtualFleet when it has no other.
	Interface bool `json:"interface,omitempty"`
	// Open lets the Internet reach the interface, and not only the local network.
	Open     bool      `json:"open,omitempty"`
	Rules    Rules     `json:"rules"`
	Backends []Backend `json:"backends"`
	// Certificate is nil until there is one. Challenge answers an authority that
	// checks who controls the domain (tls-alpn-01).
	Certificate *KeyPair `json:"certificate,omitempty"`
	Challenge   *KeyPair `json:"challenge,omitempty"`
}

// Counters only go up. Two of them give rates and averages.
type Counters struct {
	Requests uint64 `json:"requests"` // connections in TCP, sessions in UDP
	Errors   uint64 `json:"errors"`   // 5xx answers, or no answer
	Rejected uint64 `json:"rejected"` // among the errors, for lack of room
	In       uint64 `json:"in"`       // bytes received from the clients
	Out      uint64 `json:"out"`      // bytes sent to them
	// ActiveSeconds adds up how long each request was in progress. Over a second,
	// it grows by the number of requests in progress.
	ActiveSeconds  float64 `json:"active_seconds"`
	WaitingSeconds float64 `json:"waiting_seconds"`
	// Latency counts the requests by time to the first byte of the answer, or to the
	// connection in TCP.
	Latency Histogram `json:"latency"`
}

// Sub returns what happened since an older reading.
func (c Counters) Sub(old Counters) Counters {
	if c.Requests < old.Requests { // started again meanwhile
		return c
	}
	c.Requests -= old.Requests
	c.Errors -= old.Errors
	c.Rejected -= old.Rejected
	c.In -= old.In
	c.Out -= old.Out
	c.ActiveSeconds -= old.ActiveSeconds
	c.WaitingSeconds -= old.WaitingSeconds
	for i := range c.Latency {
		c.Latency[i] -= old.Latency[i]
	}
	return c
}

const (
	bucketsPerOctave = 6
	shortest         = 100 * time.Microsecond
)

// Histogram counts durations. Its buckets grow by 12 %, up to 100 s.
type Histogram [20 * bucketsPerOctave]uint32

// Add counts a duration.
func (h *Histogram) Add(d time.Duration) {
	i := 0
	if d > shortest {
		i = min(int(math.Log2(float64(d)/float64(shortest))*bucketsPerOctave)+1, len(h)-1)
	}
	h[i]++
}

// Quantile returns the duration that a part of the requests did not exceed.
func (h *Histogram) Quantile(q float64) (d time.Duration, ok bool) {
	var total uint64
	for _, n := range h {
		total += uint64(n)
	}
	if total == 0 {
		return 0, false
	}
	rank := uint64(math.Ceil(q * float64(total)))
	var seen uint64
	for i, n := range h {
		if seen += uint64(n); seen >= rank {
			return time.Duration(float64(shortest) * math.Exp2(float64(i)/bucketsPerOctave)), true
		}
	}
	return 0, false
}

// Health is what the entrypoint knows of an instance.
type Health string

// The states of an instance behind an entrypoint.
const (
	Checking Health = "checking" // it has not answered yet
	Ready    Health = "ready"
	Failing  Health = "failing"
)

// BackendReading is what an entrypoint measured on one instance.
type BackendReading struct {
	ID       string   `json:"id"`
	Health   Health   `json:"health"`
	Failure  string   `json:"failure,omitempty"` // why it is failing
	Draining bool     `json:"draining,omitempty"`
	Active   int      `json:"active"`
	Counters Counters `json:"counters"`
}

// Reading is what a node measured on one entrypoint.
type Reading struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Problem string    `json:"problem,omitempty"` // why it does not listen
	// RedirectProblem says why its redirect does not work.
	RedirectProblem string `json:"redirect_problem,omitempty"`
	// Visited4 and Visited6 are when someone from the Internet last connected to
	// its port, in IPv4 and in IPv6, whatever the domain.
	Visited4 time.Time        `json:"visited4,omitzero"`
	Visited6 time.Time        `json:"visited6,omitzero"`
	Active   int              `json:"active"`
	Waiting  int              `json:"waiting"`
	Counters Counters         `json:"counters"`
	Backends []BackendReading `json:"backends"`
}

// PortUse says whether an entrypoint could listen on a port.
type PortUse struct {
	Free   bool   `json:"free"`
	Denied bool   `json:"denied,omitempty"` // VirtualFleet lacks the right to
	Holder string `json:"holder,omitempty"` // the program that has it, if known
}

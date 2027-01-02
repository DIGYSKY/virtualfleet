// Package placestest publishes small bases of places, as DB-IP does.
package placestest

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Paris and Oslo are networks that the bases know.
const (
	Paris = "203.0.113.0/24"
	Oslo  = "2a01:4f8::/32"
)

// Site is a server that publishes the bases of some months.
type Site struct {
	URL string

	mu     sync.Mutex
	months map[string]bool
	broken bool
	asked  []string
}

// New publishes the bases of these months, such as 2027-01.
func New(t *testing.T, months ...string) *Site {
	t.Helper()
	s := &Site{months: map[string]bool{}}
	s.Publish(months...)
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	s.URL = server.URL
	return s
}

// Publish adds months.
func (s *Site) Publish(months ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range months {
		s.months[m] = true
	}
}

// Break makes every file damaged, or sound again.
func (s *Site) Break(broken bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broken = broken
}

// Asked tells the files that were asked for since the last time.
func (s *Site) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.asked
	s.asked = nil
	return out
}

// ServeHTTP implements http.Handler.
func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, r.URL.Path)
	var kind, month string
	name := strings.NewReplacer("-lite-", " ", ".mmdb.gz", "").Replace(r.URL.Path)
	if _, err := fmt.Sscanf(name, "/dbip-%s %s", &kind, &month); err != nil || !s.months[month] {
		http.NotFound(w, r)
		return
	}
	data := base(kind)
	if s.broken {
		data = data[:len(data)/2]
	}
	out := gzip.NewWriter(w)
	_, _ = out.Write(data)
	_ = out.Close()
}

type pair struct {
	key   string
	value any
}

func base(kind string) []byte {
	if kind == "asn" {
		return write([]network{
			{Paris, []pair{{"autonomous_system_organization", "Example Télécom"}}},
			{Oslo, []pair{{"autonomous_system_organization", "Nordic Example"}}},
		})
	}
	where := func(country, city string) []pair {
		return []pair{{"country", []pair{{"iso_code", country}}}, {"city", []pair{{"names", []pair{{"en", city}}}}}}
	}
	return write([]network{{Paris, where("FR", "Paris (Quinze-Vingts)")}, {Oslo, where("NO", "Oslo")}})
}

type network struct {
	prefix string
	record []pair
}

// write makes a file in the MaxMind DB format, version 2, with records of 32 bits.
func write(networks []network) []byte {
	const none = -1
	nodes := [][2]int{{none, none}}
	var data bytes.Buffer
	type leaf struct{ node, side, at int }
	var leaves []leaf
	for _, n := range networks {
		p := netip.MustParsePrefix(n.prefix)
		bits, address := p.Bits(), p.Addr().As16()
		if p.Addr().Is4() { // at ::, and not at ::ffff:0:0
			address[10], address[11], bits = 0, 0, bits+96
		}
		node := 0
		for i := range bits {
			side := int(address[i/8]>>(7-i%8)) & 1
			if i == bits-1 {
				leaves = append(leaves, leaf{node, side, data.Len()})
				break
			}
			if nodes[node][side] == none {
				nodes = append(nodes, [2]int{none, none})
				nodes[node][side] = len(nodes) - 1
			}
			node = nodes[node][side]
		}
		encode(&data, n.record)
	}
	const separator = 16
	for i := range nodes {
		for side := range nodes[i] {
			if nodes[i][side] == none {
				nodes[i][side] = len(nodes)
			}
		}
	}
	for _, l := range leaves {
		nodes[l.node][l.side] = len(nodes) + separator + l.at
	}
	var out bytes.Buffer
	for _, n := range nodes {
		_ = binary.Write(&out, binary.BigEndian, [2]uint32{uint32(n[0]), uint32(n[1])}) //nolint:gosec // a small base
	}
	out.Write(make([]byte, separator))
	out.Write(data.Bytes())
	out.WriteString("\xab\xcd\xefMaxMind.com")
	encode(&out, []pair{
		{"binary_format_major_version", uint16(2)},
		{"binary_format_minor_version", uint16(0)},
		{"build_epoch", uint64(time.Now().Unix())}, //nolint:gosec // after 1970
		{"database_type", "Test"},
		{"description", []pair{{"en", "A test"}}},
		{"ip_version", uint16(6)},
		{"languages", []string{"en"}},
		{"node_count", uint32(len(nodes))}, //nolint:gosec // a small base
		{"record_size", uint16(32)},        //nolint:gosec // a small base
	})
	return out.Bytes()
}

func encode(out *bytes.Buffer, value any) {
	const text, short, long, mapping, extended = 2, 5, 6, 7, 7
	control := func(kind, size int) {
		size = min(size, 28) // nothing here is longer, apart from the texts
		if kind > mapping {
			out.Write([]byte{byte(size), byte(kind - extended)}) //nolint:gosec // both are small
			return
		}
		out.WriteByte(byte(kind<<5 | size)) //nolint:gosec // both are small
	}
	number := func(kind int, n uint64) {
		digits := binary.BigEndian.AppendUint64(nil, n)
		digits = digits[slices.IndexFunc(append(digits, 1), func(b byte) bool { return b != 0 }):]
		control(kind, len(digits))
		out.Write(digits)
	}
	switch v := value.(type) {
	case string:
		if len(v) > 28 {
			out.Write([]byte{text<<5 | 29, byte(len(v) - 29)}) //nolint:gosec // a short text
		} else {
			control(text, len(v))
		}
		out.WriteString(v)
	case uint16:
		number(short, uint64(v))
	case uint32:
		number(long, uint64(v))
	case uint64:
		number(9, v)
	case []string:
		control(11, len(v))
		for _, s := range v {
			encode(out, s)
		}
	case []pair:
		control(mapping, len(v))
		for _, p := range v {
			encode(out, p.key)
			encode(out, p.value)
		}
	default:
		panic(fmt.Sprintf("cannot write %T", value))
	}
}

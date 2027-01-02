// Package places tells where an address probably is, from a base kept on the node
// (ADR-0073). No address leaves it.
package places

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"

	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// Site is where DB-IP publishes its free bases, each month, under the CC BY 4.0
// licence. Showing what they give takes a link to https://db-ip.com.
const Site = "https://download.db-ip.com/free"

const (
	city     = "city"
	provider = "asn"

	downloadLimit = time.Hour
	maxBase       = 1 << 30          // bytes: eight times what it takes today
	again         = 6 * time.Hour    // when the next one is late
	retry         = 15 * time.Minute // after a failure
	monthForm     = "2006-01"
)

// Base is the base on the disk of the node.
type Base struct {
	dir, site string
	log       *slog.Logger
	now       func() time.Time

	refreshing sync.Mutex

	mu      sync.RWMutex // held while reading: the files are mapped in memory
	readers map[string]*maxminddb.Reader
	state   traffic.PlacesState
}

// New returns the base kept in a directory, which may not exist yet.
func New(dir, site string, log *slog.Logger) *Base {
	return &Base{dir: dir, site: site, log: log, now: time.Now}
}

type cityRecord struct {
	Country struct {
		Code string `maxminddb:"iso_code"`
	} `maxminddb:"country"`
	City struct {
		Names struct {
			English string `maxminddb:"en"`
		} `maxminddb:"names"`
	} `maxminddb:"city"`
}

type providerRecord struct {
	Organization string `maxminddb:"autonomous_system_organization"`
}

// Find says where an address is.
func (b *Base) Find(a netip.Addr) traffic.Place {
	a = a.Unmap().WithZone("")
	if !host.IsPublic(a) {
		return traffic.Place{Country: traffic.LocalNetwork}
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.readers == nil {
		return traffic.Place{}
	}
	var where cityRecord
	var who providerRecord
	// What cannot be read is not known.
	_ = b.readers[city].Lookup(a).Decode(&where)
	_ = b.readers[provider].Lookup(a).Decode(&who)
	return traffic.Place{Country: where.Country.Code, City: plainCity(where.City.Names.English), Provider: who.Organization}
}

// plainCity takes away the district that the base gives at times, in brackets: "Paris
// (Quinze-Vingts)".
func plainCity(name string) string {
	short, _, _ := strings.Cut(name, " (")
	return short
}

// State tells which base is in use.
func (b *Base) State() traffic.PlacesState {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.state
}

// Refresh gets the base of the month when there is a newer one, and erases it once
// nobody wants it. One that works stays until the next one does.
func (b *Base) Refresh(ctx context.Context, wanted bool) {
	b.refreshing.Lock()
	defer b.refreshing.Unlock()
	if !wanted {
		b.use(nil, traffic.PlacesState{})
		if err := os.RemoveAll(b.dir); err != nil {
			b.log.Warn("cannot erase the base of the places", "error", err)
		}
		return
	}
	state := b.State()
	if state.Month == "" {
		if month := b.newest(); month != "" {
			if readers, err := b.open(month); err != nil {
				b.log.Warn("the base of the places is unreadable", "month", month, "error", err)
				b.erase(month)
			} else {
				state.Month = month
				b.use(readers, state)
			}
		}
	}
	now, wait := b.now().UTC(), again
	if state.Failure != "" {
		wait = retry
	}
	if since := now.Sub(state.CheckedAt); state.Month >= now.Format(monthForm) || since >= 0 && since < wait {
		return
	}
	b.say(func(s *traffic.PlacesState) { s.Loading = true })
	month, readers, err := b.download(ctx, now, state.Month)
	if ctx.Err() != nil {
		b.say(func(s *traffic.PlacesState) { s.Loading = false })
		return
	}
	former := state.Month
	state.Loading, state.Failure, state.CheckedAt = false, "", now
	switch {
	case err != nil:
		state.Failure = err.Error()
		b.log.Warn("cannot download the base of the places", "error", err)
	case readers != nil:
		state.Month = month
		b.use(readers, state)
		b.erase(former)
		b.log.Info("the base of the places is ready", "month", month)
		return
	}
	b.say(func(s *traffic.PlacesState) { *s = state })
}

func (b *Base) say(change func(*traffic.PlacesState)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change(&b.state)
}

func (b *Base) use(readers map[string]*maxminddb.Reader, state traffic.PlacesState) {
	b.mu.Lock()
	defer b.mu.Unlock()
	closeAll(b.readers)
	b.readers, b.state = readers, state
}

// Close ends the use of the base.
func (b *Base) Close() { b.use(nil, traffic.PlacesState{}) }

func closeAll(readers map[string]*maxminddb.Reader) {
	for _, r := range readers {
		_ = r.Close()
	}
}

func (b *Base) file(kind, month string) string {
	return filepath.Join(b.dir, fmt.Sprintf("dbip-%s-lite-%s.mmdb", kind, month))
}

// newest finds the base that an earlier run left.
func (b *Base) newest() string {
	found, _ := filepath.Glob(b.file(city, "*")) // the pattern is right
	newest := ""
	for _, name := range found {
		_, month, _ := strings.Cut(strings.TrimSuffix(filepath.Base(name), ".mmdb"), "lite-")
		if _, err := time.Parse(monthForm, month); err == nil {
			newest = max(newest, month)
		}
	}
	return newest
}

func (b *Base) erase(month string) {
	if month == "" {
		return
	}
	for _, kind := range []string{city, provider} {
		if err := os.Remove(b.file(kind, month)); err != nil && !errors.Is(err, os.ErrNotExist) {
			b.log.Warn("cannot erase an old base of the places", "error", err)
		}
	}
}

func (b *Base) open(month string) (map[string]*maxminddb.Reader, error) {
	out := map[string]*maxminddb.Reader{}
	for _, kind := range []string{city, provider} {
		r, err := maxminddb.Open(b.file(kind, month))
		if err != nil {
			closeAll(out)
			return nil, err
		}
		out[kind] = r
	}
	return out, nil
}

var errNotYet = errors.New("not published")

// download gets the base of the month, or of the one before on its first days. It
// returns nothing when what is there is the latest.
func (b *Base) download(ctx context.Context, now time.Time, have string) (string, map[string]*maxminddb.Reader, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadLimit)
	defer cancel()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{first, first.AddDate(0, -1, 0)} {
		month := at.Format(monthForm)
		if month <= have {
			return "", nil, nil
		}
		err := b.fetchAll(ctx, month)
		if err != nil {
			b.erase(month)
		}
		if errors.Is(err, errNotYet) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		readers, err := b.open(month)
		if err != nil {
			b.erase(month)
		}
		return month, readers, err
	}
	return "", nil, errors.New("DB-IP has no base of this month, nor of the last one")
}

func (b *Base) fetchAll(ctx context.Context, month string) error {
	if err := os.MkdirAll(b.dir, 0o750); err != nil {
		return err
	}
	left, _ := filepath.Glob(filepath.Join(b.dir, "partial-*")) // by a server that was cut
	for _, name := range left {
		_ = os.Remove(name)
	}
	for _, kind := range []string{provider, city} { // the small one first
		if err := b.fetch(ctx, kind, month); err != nil {
			return err
		}
	}
	return nil
}

// fetch writes a file only once it is complete and sound.
func (b *Base) fetch(ctx context.Context, kind, month string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/dbip-%s-lite-%s.mmdb.gz", b.site, kind, month), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "virtualfleet")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return errNotYet
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
	}
	unpacked, err := gzip.NewReader(resp.Body)
	if err != nil {
		return err
	}
	partial, err := os.CreateTemp(b.dir, "partial-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(partial.Name()) }() // it has another name once it is complete
	n, err := io.Copy(partial, io.LimitReader(unpacked, maxBase+1))
	if err = errors.Join(err, partial.Close()); err != nil {
		return err
	}
	if n > maxBase {
		return fmt.Errorf("the base is bigger than %d bytes", maxBase)
	}
	r, err := maxminddb.Open(partial.Name())
	if err != nil {
		return err
	}
	if err := errors.Join(r.Verify(), r.Close()); err != nil {
		return fmt.Errorf("the base is damaged: %w", err)
	}
	return os.Rename(partial.Name(), b.file(kind, month))
}

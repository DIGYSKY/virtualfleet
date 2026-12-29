package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

// DNSAccess opens domains at a DNS provider.
type DNSAccess struct {
	ID        string
	Name      string
	Account   dns.Account
	ChangedAt time.Time
}

// Domain is one whose records VirtualFleet writes.
type Domain struct {
	Name     string
	AccessID string
	LeadsTo  []string // addresses, or the words that stand for those of the node
}

// Subdomain is one that someone asked for.
type Subdomain struct {
	Host    string
	Domain  string
	LeadsTo []string // empty for that of the domain
}

// DNSRecord is a record that VirtualFleet made. Its own ID, which the provider gave,
// is empty when nobody knows whether it was made.
type DNSRecord struct {
	ID     int64
	Domain string
	dns.Record
}

func dnsUse(id string) string { return "dns " + id }

// DNSAccesses implements Store.
func (s *SQLite) DNSAccesses(ctx context.Context) ([]DNSAccess, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (DNSAccess, error) {
		var a DNSAccess
		var sealed string
		var changed int64
		if err := rows.Scan(&a.ID, &a.Name, &sealed, &changed); err != nil {
			return a, err
		}
		a.ChangedAt = time.UnixMilli(changed).UTC()
		config, err := s.vault.Open(dnsUse(a.ID), sealed)
		if err != nil {
			return a, err
		}
		return a, json.Unmarshal(config, &a.Account)
	}, `SELECT id, name, config, changed_at FROM dns_accesses ORDER BY name`)
}

// PutDNSAccess implements Store.
func (s *SQLite) PutDNSAccess(ctx context.Context, a DNSAccess) error {
	config, err := json.Marshal(a.Account) //nolint:gosec // the vault encrypts it below
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO dns_accesses (id, name, config, changed_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET config = excluded.config, changed_at = excluded.changed_at`,
			a.ID, a.Name, s.vault.Seal(dnsUse(a.ID), config), a.ChangedAt.UnixMilli())
		if isUnique(err) {
			return ErrNameTaken
		}
		return err
	})
}

// DeleteDNSAccess implements Store.
func (s *SQLite) DeleteDNSAccess(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := one(tx.ExecContext(ctx, `DELETE FROM dns_accesses WHERE id = ?`, id))
		if isForeign(err) {
			return ErrNotEmpty
		}
		return err
	})
}

// Domains implements Store.
func (s *SQLite) Domains(ctx context.Context) ([]Domain, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Domain, error) {
		var d Domain
		var to string
		if err := rows.Scan(&d.Name, &d.AccessID, &to); err != nil {
			return d, err
		}
		return d, json.Unmarshal([]byte(to), &d.LeadsTo)
	}, `SELECT name, access_id, leads_to FROM domains ORDER BY name`)
}

// PutDomain implements Store.
func (s *SQLite) PutDomain(ctx context.Context, d Domain) error {
	to, err := json.Marshal(d.LeadsTo)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO domains (name, access_id, leads_to) VALUES (?, ?, ?)
			ON CONFLICT (name) DO UPDATE SET access_id = excluded.access_id, leads_to = excluded.leads_to`, d.Name, d.AccessID, string(to))
		if isForeign(err) {
			return ErrNotFound
		}
		return err
	})
}

// DeleteDomain implements Store.
func (s *SQLite) DeleteDomain(ctx context.Context, name string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"dns_records", "subdomains"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE domain = ?`, name); err != nil { //nolint:gosec // see the list
				return err
			}
		}
		return one(tx.ExecContext(ctx, `DELETE FROM domains WHERE name = ?`, name))
	})
}

// Subdomains implements Store.
func (s *SQLite) Subdomains(ctx context.Context) ([]Subdomain, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Subdomain, error) {
		var d Subdomain
		var to string
		if err := rows.Scan(&d.Host, &d.Domain, &to); err != nil {
			return d, err
		}
		return d, json.Unmarshal([]byte(to), &d.LeadsTo)
	}, `SELECT host, domain, leads_to FROM subdomains ORDER BY host`)
}

// PutSubdomain implements Store.
func (s *SQLite) PutSubdomain(ctx context.Context, d Subdomain) error {
	to, err := json.Marshal(d.LeadsTo)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO subdomains (host, domain, leads_to) VALUES (?, ?, ?)
			ON CONFLICT (host) DO UPDATE SET leads_to = excluded.leads_to`, d.Host, d.Domain, string(to))
		if isForeign(err) {
			return ErrNotFound
		}
		return err
	})
}

// DeleteSubdomain implements Store.
func (s *SQLite) DeleteSubdomain(ctx context.Context, host string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error { return one(tx.ExecContext(ctx, `DELETE FROM subdomains WHERE host = ?`, host)) })
}

// DNSRecords implements Store.
func (s *SQLite) DNSRecords(ctx context.Context) ([]DNSRecord, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (r DNSRecord, err error) {
		err = rows.Scan(&r.ID, &r.Domain, &r.Name, &r.Type, &r.Value, &r.Record.ID)
		return r, err
	}, `SELECT id, domain, name, type, value, remote_id FROM dns_records ORDER BY domain, name, type, value`)
}

// PutDNSRecord implements Store.
func (s *SQLite) PutDNSRecord(ctx context.Context, r DNSRecord) (DNSRecord, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if r.ID != 0 {
			return one(tx.ExecContext(ctx, `UPDATE dns_records SET value = ?, remote_id = ? WHERE id = ?`, r.Value, r.Record.ID, r.ID))
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO dns_records (domain, name, type, value, remote_id) VALUES (?, ?, ?, ?, ?)`,
			r.Domain, r.Name, string(r.Type), r.Value, r.Record.ID)
		if isForeign(err) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		r.ID, err = res.LastInsertId()
		return err
	})
	return r, err
}

// DeleteDNSRecord implements Store.
func (s *SQLite) DeleteDNSRecord(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := one(tx.ExecContext(ctx, `DELETE FROM dns_records WHERE id = ?`, id))
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	})
}

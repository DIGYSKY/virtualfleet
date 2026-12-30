package core

import (
	"cmp"
	"context"
	"crypto"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"sync"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	certificateInterval = time.Hour // between two looks at what must be renewed
	obtainTimeout       = 3 * time.Minute
	proofTimeout        = 8 * time.Minute // for the DNS servers to have it
	// Let's Encrypt allows five failures an hour for a domain.
	firstCertificateRetry = 15 * time.Minute
	maxCertificateRetry   = 12 * time.Hour
	letsEncrypt           = "Let's Encrypt"
)

// CertificateState is what a certificate is worth.
type CertificateState string

// The states of a certificate.
const (
	CertificatePending CertificateState = "pending" // on its way
	CertificateValid   CertificateState = "valid"
	CertificateFailed  CertificateState = "failed" // there is none, or it is about to expire and cannot be renewed
	CertificateExpired CertificateState = "expired"
)

// Certificate is the certificate of an entrypoint.
type Certificate struct {
	Auto     bool
	State    CertificateState
	Issuer   string
	NotAfter time.Time // zero without a certificate
	Reason   certs.Reason
	Failure  string    // what the authority said last, if it refused
	NextTry  time.Time // zero unless it failed
	due      bool      // it is time to renew it
}

// certifier gets the automatic certificates and renews them.
type certifier struct {
	service   *Service
	authority certs.Authority
	log       *slog.Logger
	early     chan struct{}

	mu         sync.Mutex
	attempts   map[string]*attempt // by entrypoint ID, or by name when several share the certificate
	challenges map[string]*traffic.KeyPair
}

type attempt struct {
	running  bool
	forced   bool // the user asked for it, even if there is no need yet
	failures int
	failure  *certs.Failure
	next     time.Time
}

func newCertifier(s *Service, a certs.Authority, log *slog.Logger) *certifier {
	return &certifier{
		service: s, authority: a, log: log, early: make(chan struct{}, 1),
		attempts: map[string]*attempt{}, challenges: map[string]*traffic.KeyPair{},
	}
}

func (c *certifier) wake() { signal(c.early) }

// authorityName is what a person calls the authority.
func (c *certifier) authorityName() string {
	if c.directory() == acme.LetsEncryptURL {
		return letsEncrypt
	}
	if u, err := url.Parse(c.authority.Directory); err == nil {
		return u.Host
	}
	return c.authority.Directory
}

func (c *certifier) directory() string { return cmp.Or(c.authority.Directory, acme.LetsEncryptURL) }

// forget drops what is known of an entrypoint that changed.
func (c *certifier) forget(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.attempts, id)
}

func (c *certifier) challenge(id string) *traffic.KeyPair {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.challenges[id]
}

func (c *certifier) setChallenge(ctx context.Context, id string, pair *traffic.KeyPair) {
	c.mu.Lock()
	if c.challenges[id] = pair; pair == nil {
		delete(c.challenges, id)
	}
	c.mu.Unlock()
	c.service.router.sync(ctx)
}

func (c *certifier) run(ctx context.Context) {
	for {
		wait := c.round(ctx)
		select {
		case <-ctx.Done():
			return
		case <-c.early:
		case <-time.After(wait):
		}
	}
}

// round gets what is missing or old, one certificate at a time. It returns when
// to look again.
func (c *certifier) round(ctx context.Context) time.Duration {
	if c.service.Updating(ctx) {
		return installCheck
	}
	wait := certificateInterval
	list, err := c.service.listeners(ctx)
	if err != nil {
		return wait
	}
	pairs, err := c.service.store.Certificates(ctx)
	if err != nil {
		return wait
	}
	if f, err := c.service.front(ctx); err != nil {
		return wait
	} else if f != nil && f.issued() != nil {
		pairs[interfaceID] = *f.issued()
	}
	shared := map[string][]store.Entrypoint{}
	for _, e := range list {
		if ctx.Err() != nil {
			return wait
		}
		if !e.Spec.AutoCertificate {
			continue
		}
		if e.Spec.Shared != "" {
			shared[e.Spec.Shared] = append(shared[e.Spec.Shared], e)
			continue
		}
		if pair, ok := pairs[e.ID]; ok && !c.isForced(e.ID) && !isFormer(e, pair) {
			if info, err := certs.Read(pair); err == nil && time.Now().Before(info.RenewAt()) {
				wait = min(wait, time.Until(info.RenewAt()))
				continue
			}
		}
		if next, ok := c.begin(e.ID); !ok {
			wait = min(wait, next)
			continue
		}
		wait = min(wait, c.end(ctx, e, c.obtain(ctx, e)))
	}
	for domain, users := range shared {
		if ctx.Err() != nil {
			return wait
		}
		wait = min(wait, c.share(ctx, domain, users, pairs))
	}
	return max(wait, time.Second)
}

func sharedCertificate(domain string) string { return "certificate *." + domain }

// attemptOf is the key of the attempts for the certificate of an entrypoint.
func attemptOf(e store.Entrypoint) string {
	if e.Spec.Shared != "" {
		return e.Spec.Certified()
	}
	return e.ID
}

// share gives the same certificate to all the entrypoints right under a domain. It
// outlives them: Let's Encrypt only gives fifty a week for a whole domain.
func (c *certifier) share(ctx context.Context, domain string, users []store.Entrypoint, pairs map[string]traffic.KeyPair) time.Duration {
	name := "*." + domain
	pair, renew, err := c.stored(ctx, domain)
	if err != nil {
		c.log.Error("cannot read a certificate", "domain", name, "error", err)
		return certificateInterval
	}
	wait := time.Until(renew)
	if wait <= 0 || c.isForced(name) {
		next, ok := c.begin(name)
		if ok {
			fresh, failed := c.obtainShared(ctx, domain)
			next = c.settle(ctx, name, failed, "domain", name)
			for _, e := range users {
				c.service.certificateEvent(e, outcomeOf(failed))
			}
			if failed == nil {
				pair = &fresh
			}
		}
		wait = next
	}
	if pair == nil {
		return wait
	}
	given := false
	for _, e := range users {
		if had, ok := pairs[e.ID]; ok && string(had.Chain) == string(pair.Chain) {
			continue
		}
		if err := c.give(ctx, e, *pair); err != nil {
			c.log.Error("cannot give a certificate to an entrypoint", "entrypoint", e.Name, "error", err)
			return min(wait, time.Minute)
		}
		given = true
	}
	if given {
		c.service.router.sync(ctx)
	}
	return wait
}

// stored reads a certificate that several entrypoints share, and when to renew it.
func (c *certifier) stored(ctx context.Context, domain string) (*traffic.KeyPair, time.Time, error) {
	text, err := c.service.store.Secret(ctx, sharedCertificate(domain))
	if err != nil || text == "" {
		return nil, time.Time{}, err
	}
	var pair traffic.KeyPair
	if err := json.Unmarshal([]byte(text), &pair); err != nil {
		return nil, time.Time{}, err
	}
	info, err := certs.Read(pair)
	if err != nil {
		return nil, time.Time{}, nil //nolint:nilerr // another one will replace it
	}
	return &pair, info.RenewAt(), nil
}

// obtainShared can only prove the domain in the DNS: no server answers for a star.
func (c *certifier) obtainShared(ctx context.Context, domain string) (traffic.KeyPair, error) {
	domains, err := c.service.store.Domains(ctx)
	if err != nil {
		return traffic.KeyPair{}, err
	}
	zone, managed := zoneOf(domains, domain)
	if !managed {
		return traffic.KeyPair{}, &certs.Failure{Reason: certs.Provider, Err: errors.New("VirtualFleet no longer manages the domain " + domain)}
	}
	account, err := c.account(ctx)
	if err != nil {
		return traffic.KeyPair{}, err
	}
	c.log.Info("asking for a certificate", "domain", "*."+domain, "authority", c.authorityName())
	pair, err := c.byDNS(ctx, account, zone.Name, domain, "*."+domain)
	if err != nil {
		return pair, err
	}
	data, err := json.Marshal(pair)
	if err != nil {
		return pair, err
	}
	c.log.Info("certificate issued", "domain", "*."+domain)
	return pair, c.service.store.SetSecret(ctx, sharedCertificate(domain), string(data))
}

// give puts a shared certificate on an entrypoint that still wants it.
func (c *certifier) give(ctx context.Context, e store.Entrypoint, pair traffic.KeyPair) error {
	c.service.entrypointLock.Lock()
	defer c.service.entrypointLock.Unlock()
	current, _, err := c.service.findEntrypoint(ctx, e.Name)
	if instance.CodeOf(err) == instance.CodeNotFound || err == nil && (current.ID != e.ID || current.Spec.Shared != e.Spec.Shared) {
		return nil
	}
	if err != nil {
		return err
	}
	return c.service.store.SetCertificate(ctx, e.ID, &pair)
}

// isFormer says whether a certificate only serves an entrypoint until the authority
// gives another one.
func isFormer(e store.Entrypoint, pair traffic.KeyPair) bool {
	return e.Spec.Former != "" && e.Spec.Former == fingerprint(pair)
}

func fingerprint(pair traffic.KeyPair) string {
	sum := sha256.Sum256(pair.Chain)
	return hex.EncodeToString(sum[:])
}

func (c *certifier) isForced(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.attempts[id]
	return a != nil && a.forced
}

// begin says whether it is time to try, or else how long to wait.
func (c *certifier) begin(id string) (time.Duration, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.attempts[id]
	if a == nil {
		a = &attempt{}
		c.attempts[id] = a
	}
	if left := time.Until(a.next); left > 0 {
		return left, false
	}
	a.running = true
	return 0, true
}

func outcomeOf(err error) string {
	if err != nil {
		return "certificate refused"
	}
	return "certificate issued"
}

func (c *certifier) end(ctx context.Context, e store.Entrypoint, err error) time.Duration {
	if ctx.Err() != nil {
		return certificateInterval
	}
	wait := c.settle(ctx, e.ID, err, "entrypoint", e.Name, "domain", e.Spec.Host)
	if wait > 0 {
		c.service.certificateEvent(e, outcomeOf(err))
	}
	return wait
}

// settle remembers how an attempt went. It returns when to try again, or 0 for one
// that no longer counts.
func (c *certifier) settle(ctx context.Context, id string, err error, about ...any) time.Duration {
	if ctx.Err() != nil {
		return certificateInterval
	}
	c.mu.Lock()
	a := c.attempts[id]
	if a == nil { // changed meanwhile: what was obtained is for the old domain
		c.mu.Unlock()
		return 0
	}
	a.running, a.forced = false, false
	wait := certificateInterval
	if err == nil {
		delete(c.attempts, id)
	} else {
		if !errors.As(err, &a.failure) {
			a.failure = &certs.Failure{Reason: certs.Other, Err: err}
		}
		wait = min(firstCertificateRetry<<min(a.failures, 10), maxCertificateRetry)
		a.next = time.Now().Add(wait)
		a.failures++
		c.log.Warn("no certificate", append(about, "error", err, "next", a.next)...)
	}
	c.mu.Unlock()
	c.service.monitor.wake()
	return wait
}

func (c *certifier) obtain(ctx context.Context, e store.Entrypoint) error {
	account, err := c.account(ctx)
	if err != nil {
		return err
	}
	c.log.Info("asking for a certificate", "entrypoint", e.Name, "domain", e.Spec.Host, "authority", c.authorityName())
	defer c.setChallenge(context.WithoutCancel(ctx), e.ID, nil) // it also puts the new certificate to use
	pair, err := c.ask(ctx, account, e)
	if err != nil {
		return err
	}
	if e.ID == interfaceID {
		return c.service.interfaceIssued(ctx, e.Spec.Host, pair)
	}
	// The entrypoint may have changed during this time.
	c.service.entrypointLock.Lock()
	defer c.service.entrypointLock.Unlock()
	current, _, err := c.service.findEntrypoint(ctx, e.Name)
	if err != nil || current.ID != e.ID || !current.Spec.AutoCertificate || current.Spec.Host != e.Spec.Host {
		return err
	}
	if err := c.service.store.SetCertificate(ctx, e.ID, &pair); err != nil {
		return err
	}
	c.log.Info("certificate issued", "entrypoint", e.Name, "domain", e.Spec.Host)
	return nil
}

// ask proves that the domain is ours: in the DNS when VirtualFleet manages it, which
// takes no open port, or else on the entrypoint.
func (c *certifier) ask(ctx context.Context, account crypto.Signer, e store.Entrypoint) (traffic.KeyPair, error) {
	host := e.Spec.Host
	var refused error
	if domain, ok := c.service.registrar.provable(ctx, host); ok {
		pair, err := c.byDNS(ctx, account, domain, host, host)
		var failure *certs.Failure
		if err == nil || !errors.As(err, &failure) || failure.Reason != certs.Provider {
			return pair, err
		}
		c.log.Warn("cannot prove a domain by its DNS", "domain", host, "error", err)
		refused = err
	}
	ctx, cancel := context.WithTimeout(ctx, obtainTimeout)
	defer cancel()
	pair, err := c.authority.Obtain(ctx, account, host, func(proof traffic.KeyPair) error {
		c.setChallenge(ctx, e.ID, &proof)
		return nil
	})
	if err != nil && refused != nil {
		err = refused // the first cause
	}
	return pair, err
}

// byDNS gets the certificate of a name, with a proof under a host of the domain.
func (c *certifier) byDNS(ctx context.Context, account crypto.Signer, domain, host, name string) (traffic.KeyPair, error) {
	ctx, cancel := context.WithTimeout(ctx, proofTimeout)
	defer cancel()
	undo := func() {}
	defer func() { undo() }()
	return c.authority.ObtainByDNS(ctx, account, name, func(text string) error {
		done, err := c.service.registrar.prove(ctx, domain, host, text)
		if err == nil {
			undo = done
		}
		return err
	})
}

// account returns the key of the account of VirtualFleet at the authority.
func (c *certifier) account(ctx context.Context) (crypto.Signer, error) {
	setting := "acme-account " + c.directory()
	stored, err := c.service.store.Secret(ctx, setting)
	if err != nil {
		return nil, err
	}
	if stored != "" {
		return certs.DecodeKey([]byte(stored))
	}
	key, err := certs.NewKey()
	if err != nil {
		return nil, err
	}
	data, err := certs.EncodeKey(key)
	if err != nil {
		return nil, err
	}
	return key, c.service.store.SetSecret(ctx, setting, string(data))
}

// describe tells what a person must know about a certificate.
func (c *certifier) describe(e store.Entrypoint, pair *traffic.KeyPair) *Certificate {
	out := &Certificate{Auto: e.Spec.AutoCertificate, State: CertificatePending}
	var renew time.Time
	former := pair != nil && isFormer(e, *pair)
	if pair != nil {
		if info, err := certs.Read(*pair); err == nil {
			out.State, out.Issuer, out.NotAfter = CertificateValid, info.Issuer, info.NotAfter
			renew = info.RenewAt()
			out.due = !time.Now().Before(renew)
			switch {
			case time.Now().After(info.NotAfter):
				out.State = CertificateExpired
			case former:
				out.State = CertificatePending
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.attempts[attemptOf(e)]
	if a == nil || a.failure == nil || !out.Auto || !former && !renew.IsZero() && time.Now().Before(renew) {
		return out
	}
	out.Reason, out.Failure, out.NextTry = a.failure.Reason, a.failure.Error(), a.next.UTC()
	if a.running {
		out.NextTry = time.Time{}
	}
	switch {
	case out.State != CertificateExpired && !a.running:
		out.State = CertificateFailed
	case a.running && pair == nil:
		out.State = CertificatePending
	}
	return out
}

// force asks for a new attempt at once, unless one is under way.
func (c *certifier) force(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if a := c.attempts[id]; a != nil && a.running {
		return false
	}
	c.attempts[id] = &attempt{forced: true}
	return true
}

// RenewCertificate asks for a certificate again without waiting.
func (s *Service) RenewCertificate(ctx context.Context, name string) (Entrypoint, error) {
	e, _, err := s.findEntrypoint(ctx, name)
	if err != nil {
		return Entrypoint{}, err
	}
	if e.Spec.Protocol != traffic.HTTPS {
		return Entrypoint{}, invalid("%q has no certificate: it does not use HTTPS", name)
	}
	if !e.Spec.AutoCertificate {
		return Entrypoint{}, invalid("the certificate of %q is yours: replace it with another one", name)
	}
	if !s.certifier.force(attemptOf(e)) {
		return Entrypoint{}, instance.Errorf(instance.CodeBusy, "a certificate is already on its way for %q", name)
	}
	return s.entrypointChanged(ctx, name, "certificate asked for")
}

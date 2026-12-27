// Package certs reads the certificates of the entrypoints, and gets them from an
// authority that speaks ACME, such as Let's Encrypt (ADR-0017).
package certs

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// The proofs that a domain is ours.
const (
	byTLS = "tls-alpn-01"
	byDNS = "dns-01"
)

// Info is what a certificate says.
type Info struct {
	Issuer    string
	NotBefore time.Time
	NotAfter  time.Time
}

// Read checks that a certificate goes with its key.
func Read(pair traffic.KeyPair) (Info, error) {
	leaf, err := parse(pair)
	if err != nil {
		return Info{}, err
	}
	issuer := leaf.Issuer.CommonName
	if len(leaf.Issuer.Organization) > 0 {
		issuer = leaf.Issuer.Organization[0]
	}
	return Info{Issuer: issuer, NotBefore: leaf.NotBefore.UTC(), NotAfter: leaf.NotAfter.UTC()}, nil
}

func parse(pair traffic.KeyPair) (*x509.Certificate, error) {
	keys, err := tls.X509KeyPair(pair.Chain, pair.Key)
	if err != nil {
		return nil, errors.New(strings.TrimPrefix(err.Error(), "tls: "))
	}
	return x509.ParseCertificate(keys.Certificate[0])
}

// Covers says why a certificate cannot serve a domain now, or nil.
func Covers(pair traffic.KeyPair, host string) error {
	leaf, err := parse(pair)
	switch {
	case err != nil:
		return err
	case time.Now().After(leaf.NotAfter):
		return fmt.Errorf("the certificate expired on %s", leaf.NotAfter.UTC().Format(time.DateOnly))
	case host != "" && leaf.VerifyHostname(host) != nil:
		return fmt.Errorf("the certificate is not for %s, but for %s", host, strings.Join(leaf.DNSNames, ", "))
	default:
		return nil
	}
}

// RenewAt says when to replace a certificate: with a third of its life left,
// whatever its length.
func (i Info) RenewAt() time.Time { return i.NotAfter.Add(-i.NotAfter.Sub(i.NotBefore) / 3) }

// Reason says what kept a certificate from being issued.
type Reason string

// The reasons.
const (
	Domain      Reason = "domain"      // the authority did not find this node behind the domain
	RateLimit   Reason = "rate_limit"  // too many requests
	Unreachable Reason = "unreachable" // the authority does not answer
	Provider    Reason = "provider"    // the DNS provider did not publish the proof
	Other       Reason = "other"
)

// Failure is a certificate that could not be issued.
type Failure struct {
	Reason Reason
	Err    error
}

func (f *Failure) Error() string { return f.Err.Error() }
func (f *Failure) Unwrap() error { return f.Err }

// classify finds the reason of a failure.
func classify(err error) *Failure {
	var known *Failure
	if errors.As(err, &known) {
		return known
	}
	var problem *acme.Error
	var order *acme.OrderError
	var refused *acme.AuthorizationError
	if errors.As(err, &refused) {
		for _, cause := range refused.Errors {
			if errors.As(cause, &problem) {
				return &Failure{Domain, errors.New(problem.Detail)}
			}
		}
		return &Failure{Domain, err}
	}
	if errors.As(err, &order) && order.Problem != nil {
		problem = order.Problem
	}
	if problem == nil && !errors.As(err, &problem) {
		if order != nil {
			return &Failure{Other, err}
		}
		return &Failure{Unreachable, err}
	}
	detail := errors.New(problem.Detail)
	switch kind := problem.ProblemType[strings.LastIndexByte(problem.ProblemType, ':')+1:]; kind {
	case "rateLimited":
		return &Failure{RateLimit, detail}
	case "dns", "connection", "unauthorized", "tls", "caa", "rejectedIdentifier":
		return &Failure{Domain, detail}
	default:
		return &Failure{Other, detail}
	}
}

// Authority issues certificates.
type Authority struct {
	Directory string         // its address, the one of Let's Encrypt when empty
	Roots     *x509.CertPool // who it is trusted by, the system when nil
}

// NewKey returns a key for an account or a certificate.
func NewKey() (crypto.Signer, error) { return ecdsa.GenerateKey(elliptic.P256(), rand.Reader) }

// Obtain gets a certificate for a domain. present must make the domain answer
// with the given certificate to who asks for acme-tls/1. The terms of the
// authority are accepted: the user has read about them when asking for it.
func (a Authority) Obtain(ctx context.Context, account crypto.Signer, host string, present func(traffic.KeyPair) error) (traffic.KeyPair, error) {
	return a.obtain(ctx, account, host, byTLS, func(client *acme.Client, token string) error {
		proof, err := client.TLSALPN01ChallengeCert(token, host)
		if err != nil {
			return err
		}
		pair, err := encode(proof.Certificate, proof.PrivateKey)
		if err != nil {
			return err
		}
		return present(pair)
	})
}

// ObtainByDNS does the same without a connection to the domain. publish must
// return once everyone can read the text at _acme-challenge, before the domain.
func (a Authority) ObtainByDNS(ctx context.Context, account crypto.Signer, host string, publish func(text string) error) (traffic.KeyPair, error) {
	return a.obtain(ctx, account, host, byDNS, func(client *acme.Client, token string) error {
		text, err := client.DNS01ChallengeRecord(token)
		if err != nil {
			return err
		}
		if err := publish(text); err != nil {
			return &Failure{Provider, err}
		}
		return nil
	})
}

// prove makes the proof of a challenge ready.
type prove func(client *acme.Client, token string) error

func (a Authority) obtain(ctx context.Context, account crypto.Signer, host, kind string, ready prove) (traffic.KeyPair, error) {
	client := &acme.Client{Key: account, DirectoryURL: a.Directory, UserAgent: "virtualfleet"}
	if a.Roots != nil {
		transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: a.Roots, MinVersion: tls.VersionTLS12}}
		defer transport.CloseIdleConnections()
		client.HTTPClient = &http.Client{Transport: transport}
	}
	pair, err := obtain(ctx, client, host, kind, ready)
	if err != nil {
		return pair, classify(err)
	}
	return pair, nil
}

func obtain(ctx context.Context, client *acme.Client, host, kind string, ready prove) (traffic.KeyPair, error) {
	if _, err := client.Register(ctx, &acme.Account{}, acme.AcceptTOS); err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		return traffic.KeyPair{}, err
	}
	order, err := client.AuthorizeOrder(ctx, acme.DomainIDs(host))
	if err != nil {
		return traffic.KeyPair{}, err
	}
	for _, address := range order.AuthzURLs {
		if err := authorize(ctx, client, address, kind, ready); err != nil {
			return traffic.KeyPair{}, err
		}
	}
	if order, err = client.WaitOrder(ctx, order.URI); err != nil {
		return traffic.KeyPair{}, err
	}
	key, err := NewKey()
	if err != nil {
		return traffic.KeyPair{}, err
	}
	request, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: []string{host}}, key)
	if err != nil {
		return traffic.KeyPair{}, err
	}
	chain, _, err := client.CreateCertFromOrder(ctx, order, request, true)
	if err != nil {
		return traffic.KeyPair{}, err
	}
	return encode(chain, key)
}

func authorize(ctx context.Context, client *acme.Client, address, kind string, ready prove) error {
	authorization, err := client.GetAuthorization(ctx, address)
	if err != nil || authorization.Status == acme.StatusValid {
		return err
	}
	for _, challenge := range authorization.Challenges {
		if challenge.Type != kind {
			continue
		}
		if err := ready(client, challenge.Token); err != nil {
			return err
		}
		if _, err := client.Accept(ctx, challenge); err != nil {
			return err
		}
		_, err = client.WaitAuthorization(ctx, address)
		return err
	}
	return &acme.Error{ProblemType: "unsupported", Detail: "the authority does not offer the " + kind + " challenge"}
}

func encode(chain [][]byte, key crypto.PrivateKey) (traffic.KeyPair, error) {
	data, err := EncodeKey(key)
	out := traffic.KeyPair{Key: data}
	for _, der := range chain {
		out.Chain = append(out.Chain, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	return out, err
}

// EncodeKey writes a private key in PEM.
func EncodeKey(key crypto.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

// DecodeKey reads what EncodeKey wrote.
func DecodeKey(data []byte) (crypto.Signer, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("not a key in PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, errors.New("not a private key")
	}
	return signer, nil
}

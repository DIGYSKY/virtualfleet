package certs_test

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/acme"

	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/certs/certstest"
	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func TestObtain(t *testing.T) {
	proof := make(chan traffic.KeyPair, 1)
	var current *tls.Certificate
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		MinVersion: tls.VersionTLS12, NextProtos: []string{acme.ALPNProto},
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			select {
			case pair := <-proof:
				keys, err := tls.X509KeyPair(pair.Chain, pair.Key)
				current = &keys
				return current, err
			default:
				return current, nil
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			_ = c.(*tls.Conn).Handshake()
			_ = c.Close()
		}
	}()
	authority := certstest.New(t, listener.Addr().(*net.TCPAddr).Port)
	account, err := certs.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	present := func(pair traffic.KeyPair) error { proof <- pair; return nil }

	host := "shop" + certstest.Domain
	for range 2 { // the second time, the account already exists
		pair, err := authority.Obtain(t.Context(), account, host, present)
		if err != nil {
			t.Fatal(err)
		}
		if err := certs.Covers(pair, host); err != nil {
			t.Error(err)
		}
		if err := certs.Covers(pair, "other.example.org"); err == nil || !strings.Contains(err.Error(), "not for other.example.org") {
			t.Errorf("another domain: %v", err)
		}
		info, err := certs.Read(pair)
		if err != nil || !strings.HasPrefix(info.Issuer, "Pebble") {
			t.Errorf("info = %+v %v", info, err)
		}
		if left := info.NotAfter.Sub(info.RenewAt()); left < 29*24*time.Hour || left > 31*24*time.Hour {
			t.Errorf("renewed %s before the end of 90 days", left)
		}
	}

	_, err = authority.Obtain(t.Context(), account, "shop.example.net", present)
	expect(t, err, certs.Domain)
	unknown := certs.Authority{Directory: "https://127.0.0.1:1/dir"}
	_, err = unknown.Obtain(t.Context(), account, host, present)
	expect(t, err, certs.Unreachable)
}

func TestObtainByDNS(t *testing.T) {
	o := dnstest.NewOVH(t, "example.org")
	authority := certstest.NewWith(t, 1, o.DNS)
	account, err := certs.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	pair, err := authority.ObtainByDNS(t.Context(), account, "shop.example.org", func(text string) error {
		id = o.Put("example.org", dns.Record{Name: "_acme-challenge.shop", Type: dns.TXT, Value: text})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := certs.Covers(pair, "shop.example.org"); err != nil || id == "" {
		t.Errorf("certificate: %v, record %q", err, id)
	}
	_, err = authority.ObtainByDNS(t.Context(), account, "blog.example.org", func(string) error { return errors.New("no right") })
	expect(t, err, certs.Provider)
	_, err = authority.ObtainByDNS(t.Context(), account, "wiki.example.org", func(string) error { return nil })
	expect(t, err, certs.Domain)
}

func expect(t *testing.T, err error, reason certs.Reason) {
	t.Helper()
	var failure *certs.Failure
	if !errors.As(err, &failure) || failure.Reason != reason || failure.Error() == "" {
		t.Errorf("error = %#v, want the reason %s", err, reason)
	}
}

func TestReasons(t *testing.T) {
	problem := func(kind string) *acme.Error {
		return &acme.Error{ProblemType: "urn:ietf:params:acme:error:" + kind, Detail: kind}
	}
	for _, c := range []struct {
		err    error
		reason certs.Reason
	}{
		{problem("rateLimited"), certs.RateLimit},
		{problem("caa"), certs.Domain},
		{problem("malformed"), certs.Other},
		{fmt.Errorf("wrapped: %w", problem("dns")), certs.Domain},
		{&acme.OrderError{Status: "invalid", Problem: problem("rateLimited")}, certs.RateLimit},
		{&acme.OrderError{Status: "invalid"}, certs.Other},
		{&acme.AuthorizationError{Errors: []error{problem("connection")}}, certs.Domain},
		{&acme.AuthorizationError{}, certs.Domain},
		{errors.New("no route to host"), certs.Unreachable},
	} {
		expect(t, certs.Classify(c.err), c.reason)
	}
}

func TestKeys(t *testing.T) {
	key, err := certs.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	data, err := certs.EncodeKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := certs.DecodeKey(data); err != nil || again.Public() == nil {
		t.Errorf("decoded %v %v", again, err)
	}
	for _, bad := range []string{"", "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"} {
		if _, err := certs.DecodeKey([]byte(bad)); err == nil {
			t.Errorf("%q is a key", bad)
		}
	}
	if err := certs.Covers(traffic.KeyPair{Chain: []byte("x")}, ""); err == nil {
		t.Error("nonsense is a certificate")
	}
}

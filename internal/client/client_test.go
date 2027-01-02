package client

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

func node(t *testing.T, c *Client) error {
	t.Helper()
	resp, err := c.GetNodeWithResponse(t.Context())
	if err != nil {
		return Check(err, nil, nil)
	}
	return Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func TestHTTPSPinsTheCertificateAndSendsTheToken(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"code":"unauthorized","message":"no"}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"name":"n","version":"v","engines":[]}`)
	}))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	good := "sha256:" + hex.EncodeToString(sum[:])

	c, err := HTTPS(srv.URL, "secret", good)
	if err != nil {
		t.Fatal(err)
	}
	if err := node(t, c); err != nil {
		t.Errorf("with the right fingerprint and token: %v", err)
	}

	c, _ = HTTPS(srv.URL, "wrong", good)
	var apiErr *Error
	if err := node(t, c); !errors.As(err, &apiErr) || apiErr.Code != apiv1.Unauthorized {
		t.Errorf("with a wrong token: %v", err)
	}

	sum[0]++
	c, _ = HTTPS(srv.URL, "secret", hex.EncodeToString(sum[:]))
	if err := node(t, c); err == nil {
		t.Error("a certificate with another fingerprint was accepted")
	}
	c, _ = HTTPS(srv.URL, "secret", "")
	if err := node(t, c); err == nil {
		t.Error("an unknown certificate was accepted without a fingerprint")
	}
}

func TestHTTPSRefusesBadSettings(t *testing.T) {
	if _, err := HTTPS("http://localhost", "t", ""); err == nil {
		t.Error("the token would travel in clear text")
	}
	if _, err := HTTPS("https://localhost", "t", "abcd"); err == nil {
		t.Error("a short fingerprint was accepted")
	}
}

func TestUnreachable(t *testing.T) {
	c, err := Unix("/nonexistent/a.sock", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := node(t, c); !errors.Is(err, ErrUnreachable) {
		t.Errorf("got %v, want ErrUnreachable", err)
	}
}

func TestEvents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, ": connected\n\nevent: instance\ndata: {\"action\":\"start\",\"instance\":\"web\"}\n\n: ping\n\n")
	}))
	defer srv.Close()
	c, err := build(srv.URL, http.DefaultTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ready bool
	var got []apiv1.Event
	err = c.Events(t.Context(), func() { ready = true }, func(e apiv1.Event) { got = append(got, e) })
	if err == nil {
		t.Error("the end of the stream must be reported")
	}
	if !ready || len(got) != 1 || got[0].Instance != "web" {
		t.Errorf("ready = %t, events = %+v", ready, got)
	}
}

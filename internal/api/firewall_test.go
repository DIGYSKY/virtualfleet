package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const wallBody = `"revision":"r1","config":{"driver":"ufw","enabled":true,"logging":"low","defaults":{"in":"deny","out":"allow","forward":"deny","published":"allow"},"rules":[{"action":"allow","direction":"in","protocol":"tcp","ports":"22"}]}`

func TestReadFirewall(t *testing.T) {
	f := &fakeService{wall: nodewall.State{
		Config:   nodewall.Config{Driver: "ufw", Enabled: true, Logging: "low", Rules: []nodewall.Rule{{Action: nodewall.Limit, Direction: nodewall.In, Protocol: "tcp", Ports: "22", Comment: "admin"}}},
		Revision: "r1", Trial: &nodewall.Trial{ID: "t1", Phase: nodewall.Waiting, Started: someTime, Deadline: time.Now().Add(90 * time.Second)},
	}}
	h := newAPI(t, f)
	rec := do(t, h, "GET", "/firewall", "")
	for _, want := range []string{`"driver":"ufw"`, `"action":"limit"`, `"comment":"admin"`, `"others":[]`, `"phase":"waiting"`, `"remaining":8`, `"revision":"r1"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("no %s in %s", want, rec.Body)
		}
	}
	f.wall.Trial = nil
	if rec := do(t, h, "GET", "/firewall", ""); strings.Contains(rec.Body.String(), `"trial"`) {
		t.Errorf("a change that is not there: %s", rec.Body)
	}
	if rec := do(t, h, "GET", "/firewall/log", ""); !strings.Contains(rec.Body.String(), `"from":"203.0.113.9"`) {
		t.Errorf("log = %s", rec.Body)
	}
	if rec := do(t, h, "GET", "/firewall/translation?driver=nftables", ""); !strings.Contains(rec.Body.String(), `"lost":["allow vrrp"]`) || !strings.Contains(rec.Body.String(), `"driver":"nftables"`) {
		t.Errorf("translation = %s", rec.Body)
	}
}

func TestChangeFirewall(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	admin := as(t, h, keeper, "camille", access.Admin)
	for name, c := range map[string]struct {
		path, body string
		status     int
		code       string
	}{
		"nothing":        {"/firewall", ``, http.StatusBadRequest, "invalid_request"},
		"unknown field":  {"/firewall", `{` + wallBody + `,"password":"` + password + `","force":true}`, http.StatusBadRequest, "invalid_request"},
		"no password":    {"/firewall", `{` + wallBody + `}`, http.StatusForbidden, "forbidden"},
		"wrong password": {"/firewall", `{` + wallBody + `,"password":"hunter2"}`, http.StatusForbidden, "forbidden"},
	} {
		rec := call(t, h, "PUT", c.path, c.body, admin)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), `"code":"`+c.code+`"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := call(t, h, "POST", "/firewall/check", `{`+wallBody+`}`, admin); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"role":"ssh"`) || !strings.Contains(rec.Body.String(), `"session":true`) {
		t.Errorf("check: %d %s", rec.Code, rec.Body)
	}
	if f.walled != nil {
		t.Fatal("it changed")
	}

	// No token changes the firewall of the node, not even the one of the administration.
	rec := call(t, h, "POST", "/tokens", `{"name":"ci","role":"admin"}`, admin)
	var made struct{ Secret string }
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Secret == "" {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	for _, bearer := range []string{"good", made.Secret} {
		for _, one := range [][3]string{{"PUT", "/firewall", `{` + wallBody + `,"password":"` + password + `"}`}, {"POST", "/firewall/keep", `{"trial":"t1"}`}, {"POST", "/firewall/undo", `{"trial":"t1"}`}} {
			if rec := call(t, h, one[0], one[1], one[2], nil, "Authorization", "Bearer "+bearer); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s with a token: %d %s", one[0], one[1], rec.Code, rec.Body)
			}
		}
	}
	if f.walled != nil || f.settled != "" {
		t.Fatal("a token did it")
	}

	rec = call(t, h, "PUT", "/firewall", `{`+wallBody+`,"password":"`+password+`"}`, admin)
	if rec.Code != http.StatusAccepted || f.walled == nil || f.walled.Rules[0].Ports != "22" {
		t.Errorf("change: %d %s", rec.Code, rec.Body)
	}
	if e := latest(t, keeper); e.Action != "changeFirewall" || e.Target != "ufw" || e.Actor.Name != "camille" || e.Result != store.AuditDone {
		t.Errorf("entry = %+v", e)
	}
	if all, _ := json.Marshal(audit(t, keeper)); strings.Contains(string(all), password) || strings.Contains(string(all), "hunter2") {
		t.Error("the audit log holds a password")
	}
}

func TestKeepFirewallNeedsANewConnection(t *testing.T) {
	f := &fakeService{}
	h := newAPI(t, f)
	rec := do(t, h, "POST", "/firewall/keep", `{"trial":"t1"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"old_connection"`) || rec.Header().Get("Connection") != "close" || f.settled != "" {
		t.Errorf("old: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	req := httptest.NewRequest(http.MethodPost, BasePath+"/firewall/keep", strings.NewReader(`{"trial":"t1"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(access.OpeningNow(req.Context())))
	if rec.Code != http.StatusOK || f.settled != "t1 true" {
		t.Errorf("new: %d %s, settled %q", rec.Code, rec.Body, f.settled)
	}
	if rec := do(t, h, "POST", "/firewall/undo", `{"trial":"t1"}`); rec.Code != http.StatusOK || f.settled != "t1 false" {
		t.Errorf("undo: %d %s", rec.Code, rec.Body)
	}
	f.err = instance.Errorf(instance.CodeOutdated, "changed")
	if rec := do(t, h, "POST", "/firewall/undo", `{"trial":"t1"}`); rec.Code != http.StatusConflict {
		t.Errorf("outdated: %d", rec.Code)
	}
}

// With HTTP/2, a browser keeps one connection for everything: the answer has to close it.
func TestABrowserOpensAnotherConnection(t *testing.T) {
	applied := time.Now().Add(300 * time.Millisecond)
	var opened []time.Time
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		opened = append(opened, access.OpenedAt(r.Context()))
		if !opened[len(opened)-1].After(applied) {
			w.Header().Set("Connection", "close")
			w.WriteHeader(http.StatusConflict)
		}
	}))
	s.EnableHTTP2 = true
	s.Config.ConnContext = func(ctx context.Context, _ net.Conn) context.Context { return access.OpeningNow(ctx) }
	s.StartTLS()
	defer s.Close()
	ask := func() int {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := s.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.ProtoMajor != 2 {
			t.Fatalf("HTTP/%d", resp.ProtoMajor)
		}
		return resp.StatusCode
	}
	if got := ask(); got != http.StatusConflict {
		t.Fatalf("status = %d", got)
	}
	time.Sleep(time.Until(applied) + 50*time.Millisecond)
	if got := ask(); got != http.StatusOK {
		t.Errorf("status = %d, connections %v, applied %s", got, opened, applied)
	}
}

func TestVisitorOf(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "[::ffff:192.0.2.7]:50000"
	if v := visitorOf(r); v != (core.WallVisitor{}) {
		t.Errorf("the socket: %+v", v)
	}
	r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 7443}))
	if v := visitorOf(r); v.Address != netip.MustParseAddr("192.0.2.7") || v.Port != 7443 {
		t.Errorf("%+v", v)
	}
}

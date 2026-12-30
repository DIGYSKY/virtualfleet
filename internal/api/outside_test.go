package api

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // the authenticator apps use it
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	"github.com/DIGYSKY/virtualfleet/internal/core"
)

const goodPassword = "a long enough password"

func codeOf(t *testing.T, key string) string {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, raw)
	_ = binary.Write(mac, binary.BigEndian, time.Now().Unix()/30)
	sum := mac.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[len(sum)-1]&0xf:])&0x7fffffff%1_000_000)
}

func TestADomainOpenToTheInternet(t *testing.T) {
	keeper, sessions := newKeeper(t)
	f := &fakeService{}
	inside := Protect(keeper, sessions, New(f, keeper, sessions, slog.New(slog.DiscardHandler)))
	outside := Outside(inside)
	refused := func(what string, h http.Handler, method, target, body string, cookies []*http.Cookie, code string, headers ...string) {
		t.Helper()
		if rec := call(t, h, method, target, body, cookies, headers...); rec.Code < 400 || !strings.Contains(rec.Body.String(), `"code":"`+code+`"`) {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
	const open = `{"interface":{"open":true}}`

	// Strangers learn nothing, and cannot create the first account.
	if rec := call(t, outside, "GET", "/access", "", nil); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"node":"","outside":true,"setup":false}` {
		t.Errorf("access: %d %s", rec.Code, rec.Body)
	}
	first := fmt.Sprintf(`{"code":%q,"name":"dora","password":%q}`, keeper.SetupCode(), goodPassword)
	refused("the first account", outside, "POST", "/setup", first, nil, "local_only")
	rec := call(t, inside, "POST", "/setup", first, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	mine := rec.Result().Cookies() //nolint:bodyclose // a recorder

	// Without the double authentication, neither a login nor a session is enough.
	enter := fmt.Sprintf(`{"account":"dora","password":%q}`, goodPassword)
	refused("nobody could enter", inside, "PATCH", "/settings", open, mine, "totp_required")
	if f.changed != nil {
		t.Error("the interface was opened all the same")
	}
	refused("a password alone", outside, "POST", "/session", enter, nil, "totp_required")
	refused("a wrong password", outside, "POST", "/session", `{"account":"dora","password":"wrong"}`, nil, "unauthorized")
	refused("a session from the local network", outside, "GET", "/node", "", mine, "unauthorized")
	refused("an invitation", outside, "POST", "/invitation", `{"token":"x"}`, nil, "local_only")

	rec = call(t, inside, "POST", "/session/totp", fmt.Sprintf(`{"password":%q}`, goodPassword), mine)
	var key struct{ Key string }
	if err := json.Unmarshal(rec.Body.Bytes(), &key); err != nil || rec.Code != 200 {
		t.Fatalf("a key: %d %s", rec.Code, rec.Body)
	}
	rec = call(t, inside, "PUT", "/session/totp", fmt.Sprintf(`{"code":%q}`, codeOf(t, key.Key)), mine)
	var recovery struct{ Codes []string }
	if err := json.Unmarshal(rec.Body.Bytes(), &recovery); err != nil || rec.Code != 200 {
		t.Fatalf("the double authentication: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, inside, "PATCH", "/settings", open, mine); rec.Code != 200 || f.changed == nil || !*f.changed.Interface.Open {
		t.Errorf("open: %d %s", rec.Code, rec.Body)
	}
	refused("no code", outside, "POST", "/session", enter, nil, "code_required")
	rec = call(t, outside, "POST", "/session", fmt.Sprintf(`{"account":"dora","password":%q,"code":%q}`, goodPassword, recovery.Codes[0]), nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	theirs := rec.Result().Cookies() //nolint:bodyclose // a recorder
	if rec := call(t, outside, "GET", "/node", "", theirs); rec.Code != 200 {
		t.Errorf("a full login: %d %s", rec.Code, rec.Body)
	}

	// The administration token stays on the local network, and says nothing of itself.
	for _, token := range []string{"good", "bad"} {
		refused("the token "+token, outside, "POST", "/session", `{"token":"`+token+`"}`, nil, "local_only")
	}
	refused("the token of the node", outside, "GET", "/node", "", nil, "local_only", "Authorization", "Bearer good")
	refused("its session", outside, "GET", "/node", "", login(t, inside), "unauthorized")
	_, secret, _, err := keeper.CreateToken(access.With(t.Context(), access.Actor{Kind: access.Local, Role: access.Admin}), accounts.NewToken{Name: "ci", Role: access.Viewer}, false)
	if err != nil {
		t.Fatal(err)
	}
	if rec := call(t, outside, "GET", "/node", "", nil, "Authorization", "Bearer "+secret); rec.Code != 200 {
		t.Errorf("a named token: %d %s", rec.Code, rec.Body)
	}

	// Whoever is there leaves with the domain being closed, and only them.
	ended := map[bool]chan bool{true: make(chan bool), false: make(chan bool)}
	go func() { call(t, outside, "GET", "/events", "", theirs); close(ended[true]) }()
	go func() { call(t, inside, "GET", "/events", "", mine); close(ended[false]) }()
	time.Sleep(50 * time.Millisecond)
	if rec := call(t, inside, "PATCH", "/settings", `{"interface":{"open":false}}`, mine); rec.Code != 200 {
		t.Errorf("close: %d %s", rec.Code, rec.Body)
	}
	select {
	case <-ended[true]:
	case <-time.After(5 * time.Second):
		t.Error("a stream from the Internet outlived the closing")
	}
	select {
	case <-ended[false]:
		t.Error("the streams of the local network ended too")
	case <-time.After(50 * time.Millisecond):
	}
	call(t, inside, "DELETE", "/session", "", mine)
	<-ended[false]
}

func TestSettingsTellWhetherTheInterfaceIsOpen(t *testing.T) {
	out := toSettings(core.Settings{}, core.InterfaceAccess{
		InterfaceSettings: core.InterfaceSettings{Host: "virtualfleet.example.org", Open: true}, Reach: &core.Reach{State: core.ReachNowhere},
	}, core.Heartbeat{})
	if !out.Interface.Open || out.Interface.Reach == nil || out.Interface.Reach.Addresses == nil {
		t.Errorf("interface = %+v", out.Interface)
	}
}

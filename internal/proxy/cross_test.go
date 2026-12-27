package proxy

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// Two VMs may use the same addresses: a connection kept to one must not serve the other.
func TestInsideTwoVMs(t *testing.T) {
	inside := map[string]string{}
	for _, name := range []string{"red", "blue"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, name) }))
		t.Cleanup(s.Close)
		inside[name] = s.Listener.Addr().String()
	}
	p := New(slog.New(slog.DiscardHandler))
	p.Cross = func(ctx context.Context, in instance.Managed, address string) (net.Conn, error) {
		if address != "172.18.0.2:80" {
			t.Errorf("address = %s", address)
		}
		var d net.Dialer
		return d.DialContext(ctx, "tcp", inside[in.ID()])
	}
	t.Cleanup(func() { p.Close(context.Background()) })
	r := p.newRoute(traffic.Route{ID: "e", Protocol: traffic.HTTP})
	for _, name := range []string{"red", "blue", "red"} {
		vm := instance.Managed{}
		if err := vm.UnmarshalJSON([]byte(`{"kind":"vm","id":"` + name + `","name":"` + name + `"}`)); err != nil {
			t.Fatal(err)
		}
		if failure := p.Probe(t.Context(), traffic.Check{Kind: traffic.CheckHTTP, Path: "/"}, vm, "172.18.0.2:80", ""); failure != nil {
			t.Error(failure)
		}
		r.spec = traffic.Route{ID: "e", Rules: traffic.Rules{Check: traffic.Check{Kind: traffic.CheckTCP, Every: time.Second}}, Backends: []traffic.Backend{
			{ID: "web", Address: "172.18.0.2:80", Weight: 1, In: vm},
		}}
		p.setBackends(r)
		for end := time.Now().Add(5 * time.Second); r.pool.healthOf(r.pool.backends[0]) != traffic.Ready && time.Now().Before(end); {
			time.Sleep(10 * time.Millisecond)
		}
		rec := httptest.NewRecorder()
		r.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
		if rec.Body.String() != name {
			t.Errorf("%s answers instead of %s", rec.Body, name)
		}
	}
	r.spec.Backends = nil
	p.setBackends(r)
}

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/dns/dnstest"
)

func TestDomainsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	keys := filepath.Join(t.TempDir(), "keys")
	write := func(text string) {
		if err := os.WriteFile(keys, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a := h.names.Account
	if _, out, _ := run(t, "", "dns-keys", "example.org"); !strings.Contains(out, "ovh.com") || !strings.Contains(out, "PUT=/domain/zone/example.org/*") {
		t.Errorf("page = %s", out)
	}
	if code, _, stderr := run(t, "", "dns-keys", "example.org", "--region=mars"); code != ExitUsage || !strings.Contains(stderr, "eu or ca") {
		t.Errorf("region: exit %d %s", code, stderr)
	}
	if _, out, stderr := run(t, "", "dns-keys", "example.org", "--type=cloudflare"); !strings.Contains(out, "dash.cloudflare.com") || !strings.Contains(stderr, "example.org") {
		t.Errorf("page = %s %s", out, stderr)
	}
	if code, _, stderr := run(t, "", "dns-keys", "example.org", "--type=other"); code != ExitUsage || !strings.Contains(stderr, "azure or digitalocean") {
		t.Errorf("provider: exit %d %s", code, stderr)
	}
	write("one two")
	for line, want := range map[string]string{
		"add dns perso type=ovh":                         "keys-file=",
		"add dns perso type=other":                       "use ovh, cloudflare, ",
		"add dns perso type=ovh keys-file=" + keys:       "and the consumer key, one per line",
		"add dns cf type=cloudflare keys-file=" + keys:   "must hold the token",
		"add domain example.org":                         "dns= is required",
		"add domain example.org dns=perso --dry-run":     "no plan",
		"add entrypoint x target=y host=a.b dns=perhaps": "on or off",
		"set subdomain blog.example.org":                 "to= is required",
	} {
		if code, _, stderr := h.run("", line); code != ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", line, code, stderr)
		}
	}
	write(a.ApplicationKey + "\nwrong\n" + a.ConsumerKey + "\n")
	if code, _, _ := h.run("", "add dns perso type=ovh keys-file="+keys); code == ExitOK {
		t.Errorf("wrong keys: exit %d", code)
	}
	write(a.ApplicationKey + "\n" + a.ApplicationSecret + "\n" + a.ConsumerKey + "\n")
	if out := h.ok("add dns perso type=ovh keys-file=" + keys); !strings.HasPrefix(out, "perso works") {
		t.Errorf("add dns = %s", out)
	}
	if out := h.ok("domains perso"); out != "example.org\n" {
		t.Errorf("opened = %s", out)
	}
	if out := h.ok("add domain example.org dns=perso to=203.0.113.7"); !strings.Contains(out, "lead to 203.0.113.7") {
		t.Errorf("add domain = %s", out)
	}
	if out := h.ok("list dns"); !strings.Contains(out, "example.org") || strings.Contains(out, a.ApplicationSecret) {
		t.Errorf("list dns = %s", out)
	}

	if out := h.ok("add subdomain blog.example.org --dry-run"); !strings.Contains(out, "Nothing was changed") {
		t.Errorf("plan = %s", out)
	}
	if out := h.ok("add subdomain blog.example.org"); !strings.HasPrefix(out, "blog.example.org leads to 203.0.113.7.") {
		t.Errorf("add subdomain = %s", out)
	}
	if out := h.ok("set subdomain blog.example.org to=192.0.2.1,2001:db8::1"); !strings.Contains(out, "192.0.2.1, 2001:db8::1") {
		t.Errorf("set = %s", out)
	}
	if code, _, stderr := h.run("", "set subdomain new.example.org to=192.0.2.1"); code != ExitError || !strings.Contains(stderr, "add subdomain") {
		t.Errorf("set what is not there: exit %d %s", code, stderr)
	}
	h.ok("set subdomain blog.example.org to=domain")
	if got := h.names.Online("example.org", "blog"); len(got) != 1 || got[0] != "A 203.0.113.7" {
		t.Errorf("online = %v", got)
	}
	h.names.Put("example.org", dns.Record{Name: "mail", Type: dns.A, Value: "192.0.2.25"})
	if code, _, stderr := h.run("", "add subdomain mail.example.org"); code == ExitOK || !strings.Contains(stderr, "192.0.2.25") {
		t.Errorf("a foreign one: exit %d %s", code, stderr)
	}
	if out := h.ok("repair blog.example.org"); !strings.Contains(out, "leads to") {
		t.Errorf("repair = %s", out)
	}
	if out := h.ok("list subdomain"); !strings.Contains(out, "online") {
		t.Errorf("list = %s", out)
	}
	if out := h.ok("list domain"); !strings.Contains(out, "203.0.113.7") || !strings.Contains(out, "perso") {
		t.Errorf("domains = %s", out)
	}

	if code, _, stderr := h.run("", "delete domain example.org --yes"); code == ExitOK || !strings.Contains(stderr, "blog.example.org") {
		t.Errorf("a domain in use: exit %d %s", code, stderr)
	}
	if code, out, stderr := h.run("y\n", "delete subdomain blog.example.org"); code != ExitOK || out != "blog.example.org deleted\n" || !strings.Contains(stderr, "delete the records") {
		t.Errorf("delete: exit %d %s %s", code, out, stderr)
	}
	h.ok("add subdomain blog.example.org")
	h.ok("delete domain example.org --forget --yes")
	h.ok("delete dns perso --yes")
	if got := h.names.Online("example.org", "blog"); len(got) != 1 {
		t.Errorf("a forgotten one must stay: %v", got)
	}
}

func TestCloudflareFromTheCommandLine(t *testing.T) {
	names := dnstest.NewCloudflare(t, "example.org")
	h := newHostWith(t, &names.Host)
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte(names.Account.Token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.ok("add dns cf type=cloudflare keys-file=" + token)
	if out := h.ok("list dns"); !strings.Contains(out, "cloudflare") || strings.Contains(out, names.Account.Token) {
		t.Errorf("list dns = %s", out)
	}
	h.ok("add domain example.org dns=cf to=203.0.113.7")
	h.ok("add subdomain blog.example.org")
	if got := names.Online("example.org", "blog"); len(got) != 1 || got[0] != "A 203.0.113.7" {
		t.Errorf("online = %v", got)
	}
	h.ok("delete subdomain blog.example.org --yes")
	if got := names.Online("example.org", "blog"); len(got) != 0 {
		t.Errorf("online = %v", got)
	}
}

package cli

import (
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func TestCatalogFromTheCommandLine(t *testing.T) {
	h, f := newHost(t), sourcetest.New(t)
	h.ok("add project shop")
	if out := h.ok("catalog"); !strings.Contains(out, "postgresql") || !strings.Contains(out, "vaultwarden") {
		t.Errorf("catalog = %s", out)
	}
	if out := h.ok("catalog postgresql"); !strings.Contains(out, "var.DB_NAME=") || !strings.Contains(out, "DATABASE_URL") || !strings.Contains(out, "the usual one") {
		t.Errorf("postgresql = %s", out)
	}
	out := h.ok("add app data template=postgresql project=shop version=18 var.DB_NAME=shop")
	if !strings.Contains(out, "=> PostgreSQL 18.") || !strings.HasSuffix(out, "version 1 of data is online\n") {
		t.Errorf("add = %s", out)
	}
	if out := h.ok("access data"); !strings.Contains(out, "@data:5432/shop") {
		t.Errorf("access = %s", out)
	}
	f.Repository("front", map[string]string{"Dockerfile": "FROM scratch"})
	h.ok("add app front project=shop repo=" + f.URL + "/front on=manual link=data:MAIN_")
	if out := h.ok("status app front"); !strings.Contains(out, "data: MAIN_DATABASE_URL") {
		t.Errorf("front = %s", out)
	}
	if out := h.ok("status app data"); !strings.Contains(out, "front") || !strings.Contains(out, "version 18") || strings.Contains(out, "repository") {
		t.Errorf("data = %s", out)
	}
	if out := h.ok("list app"); !strings.Contains(out, "the catalog: postgresql") {
		t.Errorf("apps = %s", out)
	}
	h.ok("set app front link=")
	h.ok("set app data var.POOL=true")
	h.ok("deploy data")
	for line, want := range map[string]string{
		"add app x template=nothing project=shop":               "no app named",
		"add app x template=valkey":                             "project=",
		"add app x template=valkey project=shop repo=https://a": "go with template=",
		"add app x template=valkey project=shop mem=1G":         "does not go with template=",
		"add app x project=shop repo=https://a/b version=3":     "goes with template=",
		"update data": "already has the version",
		"catalog x":   "no app named",
	} {
		if code, _, stderr := h.run("", line); code == ExitOK || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", line, code, stderr)
		}
	}
}

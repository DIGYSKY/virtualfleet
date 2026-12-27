package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/DIGYSKY/virtualfleet/internal/catalog"
)

func made(t *testing.T, card, file string) (catalog.Template, error) {
	t.Helper()
	b, err := readBlueprint(fstest.MapFS{
		"shop/meta.json":          {Data: []byte(`{"name":"Shop","description":"Sells things. And more.","tags":["Finance"],"links":{"website":"https://shop.example.org"}}`)},
		"shop/template.toml":      {Data: []byte(card)},
		"shop/docker-compose.yml": {Data: []byte(file)},
	}, "shop")
	if err != nil {
		t.Fatal(err)
	}
	return convert(t.Context(), b)
}

const card = `
[variables]
main_domain = "${domain}"
db_password = "${password:24}"

[config]
env = ["HOST=${main_domain}", "DB_PASSWORD=${db_password}", "KEY=${base64:32}", "MAILER=", "SITE=https://${main_domain}"]

[[config.domains]]
serviceName = "shop"
port = 8_080
host = "${main_domain}"

[[config.mounts]]
filePath = "shop.conf"
content = """
password=${db_password}
price=$5
"""
`

const file = `
services:
  shop:
    image: example/shop:1.2.3
    ports: ["80:8080"]
    environment:
      SITE: ${SITE}
      HOST: ${HOST}
      KEY: ${KEY}
      MAILER: ${MAILER}
      DATABASE_URL: postgres://shop:${DB_PASSWORD}@db/shop
      CACHE_PASSWORD: letmein
      CACHE_URL: redis://:letmein@cache:6379
    volumes:
      - ../files/shop.conf:/etc/shop.conf
      - ../files/uploads:/uploads
      - /etc/localtime:/etc/localtime:ro
  db:
    image: postgres:18.7
`

func TestConvert(t *testing.T) {
	got, err := made(t, card, file)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "community/shop" || got.Category != "business" || got.Summary.EN != "Sells things." || got.Service != "shop" || got.Port != 8080 || got.Domain != catalog.Required {
		t.Errorf("card = %+v", got)
	}
	if !slices.Equal(got.Images, []string{"example/shop:1.2.3", "postgres:18.7"}) || !slices.Equal(got.Volumes, []string{"uploads"}) || got.Lines[0].Version != "1.2.3" {
		t.Errorf("made = %v %v %v", got.Images, got.Volumes, got.Lines)
	}
	if got.Env["SITE"] != "${URL}" || len(got.Questions) != 1 || got.Questions[0].Name != "MAILER" || !got.Questions[0].Optional {
		t.Errorf("settings = %v %+v", got.Env, got.Questions)
	}
	var secrets []string
	for _, s := range got.Secrets {
		secrets = append(secrets, s.Name)
	}
	slices.Sort(secrets)
	if !slices.Equal(secrets, []string{"CACHE_PASSWORD", "DB_PASSWORD", "KEY"}) {
		t.Errorf("secrets = %v", secrets)
	}
	for _, gone := range []string{"letmein", "ports", "localtime", "../files"} {
		if strings.Contains(got.Compose, gone) {
			t.Errorf("%s is still there:\n%s", gone, got.Compose)
		}
	}
	for _, there := range []string{"redis://:${CACHE_PASSWORD}@cache", "password=${DB_PASSWORD}", "price=$$5", "uploads:/uploads"} {
		if !strings.Contains(got.Compose, there) {
			t.Errorf("%s is missing:\n%s", there, got.Compose)
		}
	}
}

// A program starts after the database that it names, and its address has no port.
func TestWait(t *testing.T) {
	got, err := made(t, strings.Replace(card, "https://${main_domain}\"]", "http://${main_domain}:8080\", \"PLACE=store\"]", 1), strings.NewReplacer("@db/shop", "@${PLACE}/shop", "  db:", "  store:").Replace(file)+`
  worker:
    image: example/worker:1.0
    depends_on: [shop, store]
  web:
    image: example/web:1.0
`)
	if err != nil {
		t.Fatal(err)
	}
	if got.Env["SITE"] != "${URL}" {
		t.Errorf("address = %q", got.Env["SITE"])
	}
	if n := strings.Count(got.Compose, "condition: service_healthy"); n != 2 || strings.Count(got.Compose, "condition: service_started") != 1 || !strings.Contains(got.Compose, "pg_isready -h") {
		t.Errorf("%d wait:\n%s", n, got.Compose)
	}
}

func TestRefused(t *testing.T) {
	for _, one := range []struct {
		name, from, to string
		why            refusal
	}{
		{"a loose version", "postgres:18.7", "postgres", loose},
		{"a moving version", "postgres:18.7", "postgres:nightly-18", loose},
		{"the socket of Docker", "/etc/localtime:/etc/localtime:ro", "/var/run/docker.sock:/var/run/docker.sock", outside},
		{"a privileged service", "image: postgres:18.7", "image: postgres:18.7\n    privileged: true", rights},
		{"the network of the node", "image: postgres:18.7", "image: postgres:18.7\n    network_mode: host", rights},
		{"a password in a command", "image: postgres:18.7", "image: postgres:18.7\n    command: run --with letmein", password},
		{"a file that is not there", "../files/shop.conf:", "../files/other.conf:", noFile},
		{"an image to build", "image: postgres:18.7", "build: https://example.org/db.git", unread},
	} {
		t.Run(one.name, func(t *testing.T) {
			_, err := made(t, card, strings.Replace(file, one.from, one.to, 1))
			var why refusal
			if !errors.As(err, &why) || why != one.why {
				t.Errorf("err = %v, want %v", err, one.why)
			}
		})
	}
	second := "\n[[config.domains]]\nserviceName = \"db\"\nport = 80\n"
	if _, err := made(t, card+second, file); !errors.Is(err, manyDomains) {
		t.Errorf("two domains: %v", err)
	}
}

// An app that is installed keeps what its file needs, and does not go to a version that
// may not read its data.
func TestAfter(t *testing.T) {
	old, err := made(t, card, file)
	if err != nil {
		t.Fatal(err)
	}
	next, err := made(t, card, strings.ReplaceAll(file, "1.2.3", "1.3.0"))
	if err != nil {
		t.Fatal(err)
	}
	if got := after(old, next); got.Lines[0].Name != "1" || got.Lines[0].Version != "1.3.0" || got.Revision != 0 {
		t.Errorf("a minor version = %+v rev %d", got.Lines, got.Revision)
	}
	if next, err = made(t, card, strings.ReplaceAll(file, "postgres:18.7", "postgres:19.1")); err != nil {
		t.Fatal(err)
	}
	if got := after(old, next); got.Lines[0].Name != "2" {
		t.Errorf("a major version of the database = %+v", got.Lines)
	}
	if next, err = made(t, card, strings.ReplaceAll(file, "    ports: [\"80:8080\"]\n", "    init: true\n")); err != nil {
		t.Fatal(err)
	}
	next.Secrets = nil
	if got := after(old, next); got.Revision != 2 || len(got.Secrets) != len(old.Secrets) {
		t.Errorf("the same version = rev %d, secrets %v", got.Revision, got.Secrets)
	}
}

func TestHarmless(t *testing.T) {
	for text, want := range map[string]bool{
		`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`: true,
		`<svg><use href="#a"/></svg>`:                                    true,
		`<svg><script>alert(1)</script></svg>`:                           false,
		`<svg onload="alert(1)"/>`:                                       false,
		`<svg><image href="https://example.org/a.png"/></svg>`:           false,
		`<svg><style>@import "https://example.org/a.css"</style></svg>`:  false,
		`<svg>` + strings.Repeat(" ", maxVector) + `</svg>`:              false,
	} {
		if harmless([]byte(text)) != want {
			t.Errorf("%.60s: want %v", text, want)
		}
	}
}

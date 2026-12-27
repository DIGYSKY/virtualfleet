package dockerfile

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, files map[string]string) *os.Root {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func TestReadFollowsTheStages(t *testing.T) {
	f := Read(write(t, map[string]string{"Dockerfile": `# syntax=docker/dockerfile:1
ARG NODE=22
ARG HTTP_PROXY
FROM node:${NODE} AS base
ARG LISTEN=3000
ENV NODE_ENV=production PORT=$LISTEN
EXPOSE ${PORT}/tcp 9229/udp 5000-5010
VOLUME ["/data/", "/cache"]

FROM base AS build
ARG TARGETARCH
ARG REVISION
ARG NODE
RUN <<EOF
EXPOSE 1
EOF

FROM base
EXPOSE 8080 $PORT
VOLUME /data relative
`}), "Dockerfile")
	want := File{
		Name: "Dockerfile",
		Args: []Arg{{Name: "NODE", Default: "22", Optional: true}, {Name: "LISTEN", Default: "3000", Optional: true}, {Name: "REVISION"}},
		Stages: []Stage{
			{Name: "base", Ports: []uint16{3000}, Volumes: []string{"/data", "/cache"}, Env: []string{"NODE_ENV", "PORT"}},
			{Name: "build", Ports: []uint16{3000}, Volumes: []string{"/data", "/cache"}, Env: []string{"NODE_ENV", "PORT"}},
			{Ports: []uint16{3000, 8080}, Volumes: []string{"/data", "/cache"}, Env: []string{"NODE_ENV", "PORT"}},
		},
	}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("got  %+v\nwant %+v", f, want)
	}
	if s, ok := f.Stage(""); !ok || len(s.Ports) != 2 {
		t.Errorf("last stage = %+v %v", s, ok)
	}
	if s, ok := f.Stage("BUILD"); !ok || s.Name != "build" {
		t.Errorf("stage = %+v %v", s, ok)
	}
	if _, ok := f.Stage("gone"); ok {
		t.Error("a stage that does not exist was found")
	}
}

func TestReadGuessesThePortOfTheProgram(t *testing.T) {
	f := Read(write(t, map[string]string{"Dockerfile": "FROM scratch\nENV PORT=4000\n"}), "Dockerfile")
	if len(f.Stages) != 1 || !reflect.DeepEqual(f.Stages[0].Ports, []uint16{4000}) {
		t.Errorf("file = %+v", f)
	}
}

func TestReadSaysWhatIsWrong(t *testing.T) {
	root := write(t, map[string]string{
		"empty": "", "bad": "FROM scratch\nNOPE x\n", "large": "#" + strings.Repeat("x", maxSize), "dir/x": "",
	})
	if err := root.Symlink("/etc/hosts", "outside"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"empty", "bad", "large", "dir", "missing", "outside"} {
		if f := Read(root, name); f.Problem == "" || strings.Contains(f.Problem, "\n") || f.Stages != nil {
			t.Errorf("%s: %+v", name, f)
		}
	}
}

func TestReadTakesTheClosestExample(t *testing.T) {
	root := write(t, map[string]string{
		"Dockerfile": "FROM scratch\n", "web/Dockerfile": "FROM scratch\n", "api/docker/Dockerfile": "FROM scratch\n",
		".env.example": "ROOT=1\n", "web/.env.sample": "WEB=1\n", "web/.env.example": "# nothing\n",
	})
	for name, want := range map[string]string{
		"Dockerfile": ".env.example", "web/Dockerfile": "web/.env.sample", "api/docker/Dockerfile": ".env.example",
	} {
		if f := Read(root, name); f.Example != want || len(f.Variables) != 1 {
			t.Errorf("%s: %+v", name, f)
		}
	}
}

func TestReadNamesAnExampleWithoutVariables(t *testing.T) {
	root := write(t, map[string]string{"web/Dockerfile": "FROM scratch\n", "web/.env.sample": "# nothing\n", ".env.example": "nothing"})
	if f := Read(root, "web/Dockerfile"); f.Example != "web/.env.sample" || f.Variables != nil {
		t.Errorf("%+v", f)
	}
}

func TestVariablesNeverGiveASecret(t *testing.T) {
	t.Setenv("HOME", "/home/virtualfleet")
	got := variablesIn(`# The shop
export SITE_NAME="My shop" # shown at the top
APP_URL=https://shop.example.org
EMPTY=
#OFF=1
DATABASE_URL=postgres://shop:hunter2@db/shop
REDIS_URL=redis://cache:6379
API_KEY=abc
SMTP_PASSWORD=changeme
REGION=<your region>
HERE=${HOME}
NOTE="one
NOT_ONE=2
"
MAIL_FROM="My shop" <noreply@example.org>
this line is not a variable
SITE_NAME=again
`)
	want := []Variable{
		{Name: "SITE_NAME", Default: "again"},
		{Name: "APP_URL", Default: "https://shop.example.org"},
		{Name: "EMPTY"},
		{Name: "DATABASE_URL", Secret: true},
		{Name: "REDIS_URL", Default: "redis://cache:6379"},
		{Name: "API_KEY", Secret: true},
		{Name: "SMTP_PASSWORD", Secret: true},
		{Name: "REGION"},
		{Name: "HERE"},
		{Name: "NOTE", Default: "one\nNOT_ONE=2\n"},
		{Name: "MAIL_FROM", Default: `"My shop" <noreply@example.org>`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got := variablesIn("not a file of variables"); got != nil {
		t.Errorf("got %+v", got)
	}
}

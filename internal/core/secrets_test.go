package core

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func (n *node) secret(group, name, value string) Secret {
	n.t.Helper()
	s, err := n.CreateSecret(n.t.Context(), SecretRequest{Group: group, Name: name, Value: &value})
	if err != nil {
		n.t.Fatal(err)
	}
	return s
}

func (n *node) renew(group, name, value string) Secret {
	n.t.Helper()
	s, err := n.ChangeSecret(n.t.Context(), SecretRequest{Group: group, Name: name, Value: &value})
	if err != nil {
		n.t.Fatal(err)
	}
	return s
}

// uses writes who uses a secret, with a star for those that have an earlier value.
func (n *node) uses(group, name string) string {
	n.t.Helper()
	s, err := n.Secret(n.t.Context(), group, name)
	if err != nil {
		n.t.Fatal(err)
	}
	var out []string
	for _, u := range s.Uses {
		text := u.String() + ":" + strings.Join(slices.Concat(u.Variables, u.Files), ",")
		if u.Stale {
			text += "*"
		}
		out = append(out, text)
	}
	return strings.Join(out, " ")
}

func (n *node) relaunch(req RelaunchRequest) Relaunched {
	n.t.Helper()
	req.Restart = true
	done, err := n.Relaunch(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	for _, op := range done.Operations {
		if op = n.wait(op, nil); op.Status != store.Succeeded {
			n.t.Fatalf("operation = %+v", op)
		}
	}
	for app, r := range done.Releases {
		n.settled(app, r.Number)
	}
	return done
}

func (n *node) variable(name, variable string) string {
	n.t.Helper()
	return n.get(name).Spec.Env[variable]
}

func TestSecrets(t *testing.T) {
	n := newNode(t)
	s := n.secret("house", "DB_PASSWORD", "hunter2")
	if s.Group != "house" || !s.CreatedAt.Equal(s.ChangedAt) || len(s.Uses) != 0 {
		t.Errorf("secret = %+v", s)
	}
	for _, c := range []struct {
		code  instance.Code
		words string
		req   SecretRequest
	}{
		{instance.CodeNameTaken, "already has", SecretRequest{Group: "house", Name: "DB_PASSWORD", Value: new("x")}},
		{instance.CodeInvalid, "invalid name", SecretRequest{Group: "house", Name: "a b", Value: new("x")}},
		{instance.CodeInvalid, "missing", SecretRequest{Group: "house", Name: "empty"}},
		{instance.CodeInvalid, "too long", SecretRequest{Group: "house", Name: "long", Value: new(strings.Repeat("x", maxBuildValue+1))}},
		{instance.CodeInvalid, "a text", SecretRequest{Group: "house", Name: "binary", Value: new("a\x00b")}},
		{instance.CodeInvalid, "description", SecretRequest{Group: "house", Name: "told", Value: new("x"), Description: new("a\nb")}},
		{instance.CodeNotFound, "no group", SecretRequest{Group: "nowhere", Name: "x", Value: new("x")}},
	} {
		_, err := n.CreateSecret(t.Context(), c.req)
		n.refuses(c.code, c.words, err)
	}
	n.secret("shop", "DB_PASSWORD", "other") // each group has its own
	if value, err := n.SecretValue(t.Context(), "house", "DB_PASSWORD"); value != "hunter2" || err != nil {
		t.Errorf("value = %q %v", value, err)
	}
	if list, err := n.Secrets(t.Context(), "house"); err != nil || len(list) != 1 {
		t.Errorf("secrets = %+v %v", list, err)
	}
	if list, err := n.Secrets(t.Context(), ""); err != nil || len(list) != 2 {
		t.Errorf("secrets = %+v %v", list, err)
	}

	s, err := n.ChangeSecret(t.Context(), SecretRequest{Group: "house", Name: "DB_PASSWORD", Description: new("the base")})
	if err != nil || s.Description != "the base" || !s.ChangedAt.Equal(s.CreatedAt) {
		t.Errorf("only the value counts: %+v %v", s, err)
	}
	_, err = n.ChangeSecret(t.Context(), SecretRequest{Group: "house", Name: "DB_PASSWORD", Value: new("")})
	n.refuses(instance.CodeInvalid, "missing", err)
	_, err = n.ChangeSecret(t.Context(), SecretRequest{Group: "house", Name: "other", Value: new("x")})
	n.refuses(instance.CodeNotFound, "no secret", err)

	n.refuses(instance.CodeInUse, "still has secrets: delete DB_PASSWORD", n.DeleteGroup(t.Context(), "house"))
	if err := n.DeleteSecret(t.Context(), "house", "DB_PASSWORD"); err != nil {
		t.Error(err)
	}
	n.refuses(instance.CodeNotFound, "no secret", n.DeleteSecret(t.Context(), "house", "DB_PASSWORD"))
	if err := n.DeleteGroup(t.Context(), "house"); err != nil {
		t.Error(err)
	}
}

func TestContainersUseSecrets(t *testing.T) {
	n := newNode(t)
	n.refuses(instance.CodeInvalid, "create it first", n.put("web", "house", instance.Spec{EnvSecrets: map[string]string{"PASSWORD": "db"}}))
	n.secret("house", "db", "one")
	if err := n.put("web", "house", instance.Spec{Env: map[string]string{"MODE": "live"}, EnvSecrets: map[string]string{"PASSWORD": "db", "AGAIN": "db"}}); err != nil {
		t.Fatal(err)
	}
	if got := n.uses("house", "db"); got != "web:AGAIN,PASSWORD" || n.variable("web", "PASSWORD") != "one" {
		t.Errorf("uses = %q, spec = %+v", got, n.get("web").Spec)
	}
	n.refuses(instance.CodeInUse, "still used by web", n.DeleteSecret(t.Context(), "house", "db"))

	// Another value changes nothing by itself, nor with another setting.
	n.renew("house", "db", "two")
	if err := n.alter("web", func(s *instance.Spec) { s.Description = "the site" }); err != nil {
		t.Fatal(err)
	}
	if got := n.uses("house", "db"); got != "web:AGAIN,PASSWORD*" || n.variable("web", "PASSWORD") != "one" {
		t.Errorf("uses = %q, spec = %+v", got, n.get("web").Spec)
	}

	req := RelaunchRequest{Group: "house", Name: "db"}
	plan, err := n.PlanRelaunch(t.Context(), req)
	said, _ := json.Marshal(plan)
	if err != nil || !slices.Equal(plan.Interrupts, []string{"web"}) || !strings.Contains(string(said), "give web the new value of AGAIN, PASSWORD") || strings.Contains(string(said), "two") {
		t.Errorf("plan = %s %v", said, err)
	}
	_, err = n.Relaunch(t.Context(), req)
	n.refuses(instance.CodeRestart, "web", err)
	n.relaunch(req)
	if got := n.uses("house", "db"); got != "web:AGAIN,PASSWORD" || n.variable("web", "PASSWORD") != "two" || n.variable("web", "MODE") != "live" {
		t.Errorf("uses = %q, spec = %+v", got, n.get("web").Spec)
	}
	if done := n.relaunch(req); len(done.Operations) != 0 {
		t.Errorf("a second relaunch did %+v", done)
	}
	_, err = n.PlanRelaunch(t.Context(), RelaunchRequest{Group: "house", Name: "db", Instances: []string{"other"}})
	n.refuses(instance.CodeInvalid, "does not use", err)

	// A value of its own takes the place of the secret.
	if err := n.alter("web", func(s *instance.Spec) { s.Env["AGAIN"] = "mine" }); err != nil {
		t.Fatal(err)
	}
	if got := n.uses("house", "db"); got != "web:PASSWORD" || n.variable("web", "AGAIN") != "mine" {
		t.Errorf("uses = %q, spec = %+v", got, n.get("web").Spec)
	}
	plan, err = n.PlanChange(t.Context(), ChangeRequest{Name: "web", Edit: edit(func(s *instance.Spec) {
		delete(s.Env, "PASSWORD")
		s.EnvSecrets, s.Env["MODE"] = nil, "test"
	})})
	said, _ = json.Marshal(plan)
	if err != nil || strings.Contains(string(said), "two") || !strings.Contains(string(said), "MODE") {
		t.Errorf("a plan shows a secret: %s %v", said, err)
	}
}

func TestFilesAreSecrets(t *testing.T) {
	const file = "/run/secrets/db"
	n := newNode(t)
	n.refuses(instance.CodeInvalid, "the file "+file+" is the secret", n.put("web", "house", instance.Spec{FileSecrets: map[string]string{file: "db"}}))
	n.secret("house", "db", "one")
	for _, c := range []struct {
		words string
		spec  instance.Spec
	}{
		{"invalid path", instance.Spec{FileSecrets: map[string]string{"db": "db"}}},
		{"invalid path", instance.Spec{FileSecrets: map[string]string{"/run/../db": "db"}}},
		{"invalid path", instance.Spec{FileSecrets: map[string]string{"/": "db"}}},
		{"a volume is mounted", instance.Spec{FileSecrets: map[string]string{file: "db"}, Mounts: []instance.Mount{{Source: "data", Target: file}}}},
		{"two volumes", instance.Spec{FileSecrets: map[string]string{file: "db"}, Tmpfs: []string{file}}},
	} {
		n.refuses(instance.CodeInvalid, c.words, n.put("web", "house", c.spec))
	}
	if err := n.put("web", "house", instance.Spec{Env: map[string]string{"MODE": "live"}, FileSecrets: map[string]string{file: "db"}}); err != nil {
		t.Fatal(err)
	}
	has := func(value, uses string) {
		t.Helper()
		if spec := n.get("web").Spec; spec.FileValues[file] != value || n.uses("house", "db") != uses || spec.Env["DB"] != "" {
			t.Errorf("uses = %q, spec = %+v", n.uses("house", "db"), spec)
		}
	}
	has("one", "web:"+file)
	n.refuses(instance.CodeInUse, "still used by web", n.DeleteSecret(t.Context(), "house", "db"))

	// Another value waits for a relaunch. The changes never have the values, as nobody
	// sees them.
	n.renew("house", "db", "two")
	if err := n.alter("web", func(s *instance.Spec) { s.Description, s.FileValues = "the site", nil }); err != nil {
		t.Fatal(err)
	}
	has("one", "web:"+file+"*")
	req := RelaunchRequest{Group: "house", Name: "db"}
	plan, err := n.PlanRelaunch(t.Context(), req)
	if said, _ := json.Marshal(plan); err != nil || !strings.Contains(string(said), "give web the new value of "+file) || strings.Contains(string(said), "two") {
		t.Errorf("plan = %s %v", said, err)
	}
	n.relaunch(req)
	has("two", "web:"+file)

	plan, err = n.PlanChange(t.Context(), ChangeRequest{Name: "web", Edit: edit(func(s *instance.Spec) {
		s.FileSecrets, s.FileValues = map[string]string{"/etc/key": "db"}, nil
	})})
	said, _ := json.Marshal(plan)
	if err != nil || len(plan.Changes) != 1 || plan.Changes[0].Setting != "file_secrets" || plan.Changes[0].Effect != instance.Recreate || strings.Contains(string(said), "two") ||
		strings.Contains(string(said), "file_values") {
		t.Errorf("plan = %s %v", said, err)
	}
	if err := n.alter("web", func(s *instance.Spec) { s.FileSecrets, s.FileValues = nil, nil }); err != nil {
		t.Fatal(err)
	}
	has("", "")
}

func TestBackupsAndSecretFiles(t *testing.T) {
	const file = "/run/secrets/db"
	n := newNode(t)
	n.destinationAt("nas")
	n.secret("house", "db", "one")
	if err := n.put("web", "house", instance.Spec{FileSecrets: map[string]string{file: "db"}}); err != nil {
		t.Fatal(err)
	}
	b := n.backup("web")
	n.renew("house", "db", "two")
	op, warnings, err := n.back(RestoreRequest{ID: b.ID, As: "again"})
	n.done(op, err)
	if got := n.get("again").Spec.FileValues[file]; got != "two" || len(warnings) != 1 || !strings.Contains(warnings[0], "the secret db has another value") {
		t.Errorf("value = %q, warnings = %q", got, warnings)
	}
	_, _, err = n.back(RestoreRequest{ID: b.ID, As: "away", Group: "home"})
	n.refuses(instance.CodeInvalid, "create it first", err)
}

func TestSecretsFollowTheGroup(t *testing.T) {
	n := newNode(t)
	n.secret("house", "db", "one")
	if err := n.put("web", "house", instance.Spec{EnvSecrets: map[string]string{"PASSWORD": "db"}}); err != nil {
		t.Fatal(err)
	}
	move := ChangeRequest{Name: "web", Group: "home", Restart: true, Edit: edit(func(*instance.Spec) {})}
	_, err := n.Change(t.Context(), move)
	n.refuses(instance.CodeInvalid, `the group "home" has none`, err)
	n.secret("home", "db", "at home")
	n.done(n.Change(t.Context(), move))
	if n.variable("web", "PASSWORD") != "at home" || n.uses("house", "db") != "" || n.uses("home", "db") != "web:PASSWORD" {
		t.Errorf("spec = %+v", n.get("web").Spec)
	}

	// A copy takes the value of today, and a group is copied with its secrets.
	n.renew("home", "db", "since")
	n.act(instance.Stop, "web")
	n.done(n.Clone(t.Context(), CloneRequest{Source: "web", Name: "copy"}))
	if got := n.uses("home", "db"); n.variable("copy", "PASSWORD") != "since" || got != "copy:PASSWORD web:PASSWORD*" {
		t.Errorf("uses = %q", got)
	}
	n.act(instance.Stop, "copy")
	_, operations, err := n.CopyGroup(t.Context(), GroupCopyRequest{Source: "home", Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range operations {
		n.done(op, nil)
	}
	if got := n.uses("test", "db"); got != "test-copy:PASSWORD test-web:PASSWORD" || n.variable("test-web", "PASSWORD") != "since" {
		t.Errorf("uses = %q", got)
	}
	if value, err := n.SecretValue(t.Context(), "test", "db"); value != "since" || err != nil {
		t.Errorf("value = %q %v", value, err)
	}
}

func TestDriftAndSecrets(t *testing.T) {
	n := newNode(t)
	n.secret("house", "db", "one")
	if err := n.put("web", "house", instance.Spec{EnvSecrets: map[string]string{"PASSWORD": "db"}}); err != nil {
		t.Fatal(err)
	}
	n.ctrs.Alter("web", func(o *instance.Observed) {
		o.Settings = &instance.Actual{Read: []string{"env"}, Spec: instance.Spec{Env: map[string]string{"PASSWORD": "elsewhere"}}}
	})
	n.eventually("the drift", func() bool { return n.get("web").Drift != "" })
	plan, err := n.PlanDrift(t.Context(), DriftRequest{Name: "web"})
	if said, _ := json.Marshal(plan); err != nil || strings.Contains(string(said), "elsewhere") || strings.Contains(string(said), `"one"`) || strings.Contains(string(said), "b25l") {
		t.Errorf("plan = %s %v", said, err)
	}
	if _, err := n.SettleDrift(t.Context(), DriftRequest{Name: "web", Accept: true}); err != nil {
		t.Fatal(err)
	}
	if n.variable("web", "PASSWORD") != "elsewhere" || n.uses("house", "db") != "" {
		t.Errorf("spec = %+v", n.get("web").Spec)
	}
}

func TestBackupsAndSecrets(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.secret("house", "db", "one")
	if err := n.put("web", "house", instance.Spec{
		Env: map[string]string{"MODE": "live"}, EnvSecrets: map[string]string{"PASSWORD": "db"}, Mounts: []instance.Mount{{Source: "data", Target: "/data"}},
	}); err != nil {
		t.Fatal(err)
	}
	b := n.backup("web")
	op, warnings, err := n.back(RestoreRequest{ID: b.ID, As: "same"})
	if n.done(op, err); len(warnings) != 0 || n.variable("same", "PASSWORD") != "one" {
		t.Errorf("warnings = %v, spec = %+v", warnings, n.get("same").Spec)
	}

	// The secret keeps the value of today, next to the instance as in its place.
	n.renew("house", "db", "two")
	for name, req := range map[string]RestoreRequest{"again": {ID: b.ID, As: "again"}, "web": {ID: b.ID, Restart: true}} {
		op, warnings, err := n.back(req)
		n.done(op, err)
		if len(warnings) != 1 || !strings.Contains(warnings[0], "the secret db has another value") || strings.Contains(warnings[0], "two") {
			t.Errorf("%s: warnings = %q", name, warnings)
		}
		if n.variable(name, "PASSWORD") != "two" || n.variable(name, "MODE") != "live" || strings.Contains(n.uses("house", "db"), name+":PASSWORD*") {
			t.Errorf("%s: spec = %+v, uses = %q", name, n.get(name).Spec, n.uses("house", "db"))
		}
	}

	// Without the secret, only the backup still knows a value.
	op, warnings, err = n.back(RestoreRequest{ID: b.ID, As: "away", Group: "home"})
	if n.done(op, err); len(warnings) != 1 || !strings.Contains(warnings[0], "no longer follows") || n.variable("away", "PASSWORD") != "one" || len(n.get("away").Spec.EnvSecrets) != 0 {
		t.Errorf("warnings = %v, spec = %+v", warnings, n.get("away").Spec)
	}
}

func (n *node) back(req RestoreRequest) (Operation, []string, error) {
	n.t.Helper()
	plan, err := n.PlanRestoreBackup(n.t.Context(), req)
	if err != nil {
		return Operation{}, nil, err
	}
	op, err := n.RestoreBackup(n.t.Context(), req)
	return op, plan.Warnings, err
}

func TestAppsUseSecrets(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.secret("shop", "npm", "token")
	n.secret("shop", "db", "one")
	a := n.shop(f, AppRequest{
		Port: new(uint16(8080)), Args: map[string]*string{"MODE": new("live")}, Shared: map[string]*string{"NPM_TOKEN": new("npm")},
		Spec: instance.Spec{EnvSecrets: map[string]string{"PASSWORD": "db"}},
	})
	if a.Live == nil || a.Shared["NPM_TOKEN"] != "npm" || n.variable("web", "PASSWORD") != "one" {
		t.Fatalf("app = %+v, latest = %+v", a, a.Latest)
	}
	if b := n.ctrs.Builds()[0]; !maps.Equal(b.Secrets, map[string]string{"NPM_TOKEN": "token"}) || !maps.Equal(b.Args, map[string]string{"MODE": "live"}) {
		t.Errorf("build = %+v", b)
	}
	if n.uses("shop", "npm") != "the app web:NPM_TOKEN" || n.uses("shop", "db") != "web:PASSWORD" {
		t.Errorf("uses = %q %q", n.uses("shop", "npm"), n.uses("shop", "db"))
	}
	n.refuses(instance.CodeInUse, "the app web", n.DeleteSecret(t.Context(), "shop", "npm"))

	// The app takes the new value with a version of the same commit.
	n.renew("shop", "npm", "other")
	if got := n.uses("shop", "npm"); got != "the app web:NPM_TOKEN*" {
		t.Errorf("uses = %q", got)
	}
	done := n.relaunch(RelaunchRequest{Group: "shop", Name: "npm"})
	if r := done.Releases["web"]; r.Number != 2 || r.Commit.Hash != a.Live.Commit.Hash || len(done.Operations) != 0 {
		t.Errorf("relaunched = %+v", done)
	}
	if b := n.ctrs.Builds()[1]; b.Secrets["NPM_TOKEN"] != "other" || n.uses("shop", "npm") != "the app web:NPM_TOKEN" {
		t.Errorf("build = %+v, uses = %q", b, n.uses("shop", "npm"))
	}

	// The image of before comes back with the former value.
	n.release(n.Restore(t.Context(), "web", 1))
	if got := n.uses("shop", "npm"); got != "the app web:NPM_TOKEN*" {
		t.Errorf("uses once back = %q", got)
	}
	n.release(n.Deploy(t.Context(), "web", "", false))
	if got := n.uses("shop", "npm"); got != "the app web:NPM_TOKEN" {
		t.Errorf("uses once built again = %q", got)
	}

	// Its container gives way to a new one, which must answer.
	n.renew("shop", "db", "two")
	var port uint16
	n.ctrs.OnRollout(func(r instance.Rollout) error { port = r.Port; return nil })
	n.relaunch(RelaunchRequest{Group: "shop", Name: "db"})
	if n.variable("web", "PASSWORD") != "two" || port != 8080 {
		t.Errorf("spec = %+v, port = %d", n.get("web").Spec, port)
	}
	// A new version takes the values of today too.
	n.renew("shop", "db", "three")
	n.release(n.Deploy(t.Context(), "web", "", false))
	if n.variable("web", "PASSWORD") != "three" || n.uses("shop", "db") != "web:PASSWORD" {
		t.Errorf("spec = %+v", n.get("web").Spec)
	}

	// So does an earlier version that comes back.
	n.release(n.Restore(t.Context(), "web", 1))
	if n.variable("web", "PASSWORD") != "three" {
		t.Errorf("spec once back = %+v", n.get("web").Spec)
	}

	// A variable has one origin, the last that was chosen.
	_, err := n.ChangeApp(t.Context(), AppRequest{Name: "web", Shared: map[string]*string{"X": new("npm")}, Args: map[string]*string{"X": new("1")}})
	n.refuses(instance.CodeInvalid, "choose one", err)
	_, err = n.ChangeApp(t.Context(), AppRequest{Name: "web", Shared: map[string]*string{"X": new("nothing")}})
	n.refuses(instance.CodeInvalid, "create it first", err)
	if a, err = n.ChangeApp(t.Context(), AppRequest{Name: "web", Shared: map[string]*string{"MODE": new("npm")}}); err != nil || len(a.Args) != 0 || a.Shared["MODE"] != "npm" {
		t.Errorf("app = %+v %v", a, err)
	}
	if a, err = n.ChangeApp(t.Context(), AppRequest{Name: "web", Secrets: map[string]*string{"MODE": new("x")}}); err != nil || len(a.Shared) != 1 || len(a.SecretNames) != 1 {
		t.Errorf("app = %+v %v", a, err)
	}
	if a, err = n.ChangeApp(t.Context(), AppRequest{Name: "web", Shared: map[string]*string{"NPM_TOKEN": nil}}); err != nil || len(a.Shared) != 0 {
		t.Errorf("app = %+v %v", a, err)
	}
	if err := n.DeleteSecret(t.Context(), "shop", "npm"); err != nil {
		t.Error(err)
	}
}

func TestComposeUsesSecrets(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.secret("shop", "db", "one")
	a := n.stack(f, shopFile, AppRequest{Service: new("web"), Port: new(uint16(8080)), Shared: map[string]*string{"PASSWORD": new("db")}})
	if a.Live == nil || n.variable("web-db", "POSTGRES_PASSWORD") != "one" {
		t.Fatalf("app = %+v, latest = %+v\n%s", a, a.Latest, n.log(1))
	}
	n.renew("shop", "db", "two")
	n.relaunch(RelaunchRequest{Group: "shop", Name: "db"})
	if n.variable("web-db", "POSTGRES_PASSWORD") != "two" || n.variable("web-web", "DB") != "postgres://app:two@db/app" || n.uses("shop", "db") != "the app web:PASSWORD" {
		t.Errorf("db = %+v, uses = %q", n.get("web-db").Spec.Env, n.uses("shop", "db"))
	}
	if log := n.log(1) + n.log(2); strings.Contains(log, "one") && strings.Contains(log, "app:one") {
		t.Errorf("log:\n%s", log)
	}
}

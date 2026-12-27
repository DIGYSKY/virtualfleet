package catalog

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Every app of the catalog, with every line and every option, gives a file that VirtualFleet
// can apply without any right.
func TestEveryAppCanBeInstalled(t *testing.T) {
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	list = slices.DeleteFunc(list, Template.Community)
	if len(list) != 20 {
		t.Errorf("%d apps", len(list))
	}
	for _, a := range list {
		t.Run(a.Name, func(t *testing.T) {
			for _, text := range []Text{a.Summary, a.Note} {
				if (text.EN == "") != (text.FR == "") || a.Summary.EN == "" {
					t.Errorf("a text is missing: %+v", text)
				}
			}
			if a.Title == "" || a.Website == "" || a.License == "" || !slices.Contains(Categories, a.Category) {
				t.Errorf("card = %+v", a)
			}
			given := map[string]string{}
			for _, q := range a.Questions {
				if q.Label.EN == "" || q.Label.FR == "" {
					t.Errorf("%s has no label", q.Name)
				}
				if q.Default == "" && !q.Option {
					given[q.Name] = "camille@example.org"
				}
			}
			for _, on := range []string{"false", "true"} {
				for _, q := range a.Questions {
					if q.Option {
						given[q.Name] = on
					}
				}
				for _, line := range a.Lines {
					install(t, a, line, given)
				}
			}
			for _, q := range a.Questions {
				for _, bad := range []string{`a"b`, "a b", "a$b", "a\nb", "a/b", "a'b", "-"} {
					wrong := maps.Clone(given)
					wrong[q.Name] = bad
					if _, err := a.Answer(wrong, nil); instance.CodeOf(err) != instance.CodeInvalid {
						t.Errorf("%s = %q: %v", q.Name, bad, err)
					}
				}
			}
		})
	}
}

func install(t *testing.T, a Template, line Line, given map[string]string) {
	t.Helper()
	answers, err := a.Answer(given, nil)
	if err != nil {
		t.Fatal(err)
	}
	secrets := a.Passwords(nil)
	at := Place{App: "mine"}
	if a.Domain != Useless {
		at.Domain, at.HTTPS = "mine.example.org", true
	}
	values := a.Variables(at, answers, secrets)
	plan, err := compose.Read(t.Context(), a.Bundle(line), compose.Options{App: "mine", Number: 1, Values: values})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Needs) > 0 {
		t.Errorf("it asks for rights: %+v", plan.Needs)
	}
	for _, n := range plan.Notes {
		if n.Code != compose.NoteSkipped {
			t.Errorf("note: %s", n)
		}
	}
	addresses, front := []string{}, false
	for _, s := range plan.Services {
		if !regexp.MustCompile(`:(v?\d+\.\d+[a-z0-9.-]*|\d+-vectorchord\d+\.\d+\.\d+)$`).MatchString(s.Spec.Image) || s.Build != nil {
			t.Errorf("the version of %s is not precise: %q", s.Name, s.Spec.Image)
		}
		if s.Spec.VCPU == 0 || s.Spec.Memory == 0 {
			t.Errorf("%s has no limits", s.Name)
		}
		if s.Name == a.Service {
			front = true
			if s.Spec.Health == nil || !strings.Contains(s.Spec.Image, line.Version) {
				t.Errorf("front = %+v", s)
			}
		}
		addresses = append(addresses, s.Spec.Aliases...)
	}
	if !front || !slices.Contains(addresses, "mine") {
		t.Errorf("the address is not there: %v", addresses)
	}
	names := map[string]bool{}
	for _, v := range Fill(slices.Concat(a.Gives, a.Access), values) {
		if v.Value == "" || strings.Contains(v.Value, "$") || names[v.Name] {
			t.Errorf("value = %+v", v)
		}
		names[v.Name] = true
		if host := regexp.MustCompile(`mine[a-z-]*(:|$)`).FindString(v.Value); host != "" && !slices.Contains(addresses, strings.TrimSuffix(host, ":")) {
			t.Errorf("%s leads to %q, which nothing has", v.Name, host)
		}
		for _, secret := range secrets {
			if strings.Contains(v.Value, secret) && !v.Secret {
				t.Errorf("%s shows a secret", v.Name)
			}
		}
	}
}

// Nobody has tried an app of the community, so at least it asks for nothing outside of its
// containers, whatever someone answers.
func TestCommunityHasNoRight(t *testing.T) {
	list, err := load()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, a := range list {
		if !a.Community() {
			continue
		}
		n++
		answers := map[string]string{}
		for _, q := range a.Questions {
			answers[q.Name] = q.Default
			if q.Default == "" && !q.Optional {
				answers[q.Name] = "camille@example.org"
			}
		}
		if _, err := a.Answer(answers, nil); err != nil {
			t.Errorf("%s: its own answers are refused: %v", a.Name, err)
		}
		secrets := a.Passwords(nil)
		values := a.Variables(Place{App: "mine", Domain: "mine.example.org", HTTPS: true}, answers, secrets)
		plan, err := compose.Read(t.Context(), a.Bundle(a.Lines[0]), compose.Options{App: "mine", Number: 1, Values: values})
		if err != nil {
			t.Errorf("%s: %v", a.Name, err)
			continue
		}
		if len(plan.Needs) > 0 {
			t.Errorf("%s asks for %+v", a.Name, plan.Needs)
		}
		var images []string
		front := false
		for _, s := range plan.Services {
			if s.Build != nil || strings.HasSuffix(s.Spec.Image, ":latest") || !strings.ContainsAny(s.Spec.Image, ":@") {
				t.Errorf("%s: the version of %s is not known: %q", a.Name, s.Name, s.Spec.Image)
			}
			front = front || s.Name == a.Service
			if !slices.Contains(images, s.Spec.Image) {
				images = append(images, s.Spec.Image)
			}
		}
		slices.Sort(images)
		if !front || !slices.Equal(images, a.Images) || a.Title == "" || a.Summary.EN == "" || !strings.HasPrefix(a.Source, "https://github.com/Dokploy/templates/tree/") {
			t.Errorf("%s: the card does not tell what it is: %v, %v", a.Name, images, a.Images)
		}
		for _, v := range Fill(a.Access, values) {
			if v.Value == "" || strings.Contains(v.Value, "$") {
				t.Errorf("%s: value = %+v", a.Name, v)
			}
		}
	}
	if n < 300 {
		t.Errorf("%d apps", n)
	}
}

// The interface serves the logos itself, and a card names one of its files.
func TestLogos(t *testing.T) {
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if a.Logo == "" && a.Community() {
			continue
		}
		if data, err := os.ReadFile("../../web/public/logos/" + a.Logo); err != nil || len(data) == 0 {
			t.Errorf("%s: %q: %v", a.Name, a.Logo, err)
		}
	}
}

func TestSecrets(t *testing.T) {
	for _, one := range []struct {
		secret Secret
		want   string
	}{
		{Secret{Hex: 4, Prefix: "u"}, `^u[0-9a-f]{8}$`},
		{Secret{Base64: 32}, `^[A-Za-z0-9+/]{43}=$`},
		{Secret{Length: 16}, `^[A-Za-z0-9]{16}$`},
		{Secret{UUID: true}, `^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`},
	} {
		one.secret.Name = "X"
		if got := (Template{Secrets: []Secret{one.secret}}).Passwords(nil)["X"]; !regexp.MustCompile(one.want).MatchString(got) {
			t.Errorf("%+v gives %q", one.secret, got)
		}
	}
}

func TestEnv(t *testing.T) {
	a := Template{Env: map[string]string{"SITE": "${URL}/x", "RAW": "a$b"}}
	got := a.Variables(Place{App: "mine", Domain: "example.org", HTTPS: true}, nil, nil)
	if got["SITE"] != "https://example.org/x" || got["RAW"] != "a$b" {
		t.Errorf("variables = %v", got)
	}
}

func TestAnswers(t *testing.T) {
	pg, err := Find("postgresql")
	if err != nil {
		t.Fatal(err)
	}
	first, err := pg.Answer(map[string]string{"DB_NAME": "shop"}, nil)
	if err != nil || first["DB_NAME"] != "shop" || first["DB_USER"] != "app" || first["POOL"] != "false" {
		t.Fatalf("first = %v %v", first, err)
	}
	next, err := pg.Answer(map[string]string{"POOL": "true"}, first)
	if err != nil || next["DB_NAME"] != "shop" || next["POOL"] != "true" {
		t.Errorf("next = %v %v", next, err)
	}
	for _, wrong := range []map[string]string{{"DB_NAME": "other"}, {"NOTHING": "x"}, {"POOL": "perhaps"}} {
		if _, err := pg.Answer(wrong, first); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%v: %v", wrong, err)
		}
	}
	if _, err := pg.Answer(map[string]string{"DB_USER": "pg_me"}, nil); err == nil {
		t.Error("a reserved name went through")
	}
}

func TestPasswords(t *testing.T) {
	garage, err := Find("garage")
	if err != nil {
		t.Fatal(err)
	}
	made, again := garage.Passwords(nil), garage.Passwords(nil)
	if !regexp.MustCompile(`^GK[0-9a-f]{32}$`).MatchString(made["ACCESS_KEY"]) || made["SECRET_KEY"] == again["SECRET_KEY"] {
		t.Errorf("made = %v", made)
	}
	if kept := garage.Passwords(made); !maps.Equal(kept, made) {
		t.Error("the passwords changed")
	}
	if p := password(passwordLength); len(p) != passwordLength || p == password(passwordLength) {
		t.Errorf("password = %q", p)
	}
}

func TestLines(t *testing.T) {
	next, err := Find("nextcloud")
	if err != nil {
		t.Fatal(err)
	}
	if to := next.Next("34"); len(to) != 1 || to[0].Name != "35" {
		t.Errorf("after 34 = %v", to)
	}
	if to := next.Next("33"); len(to) != 1 || to[0].Name != "34" {
		t.Errorf("after 33 = %v", to)
	}
	pg, _ := Find("postgresql")
	if to := pg.Next("18"); len(to) != 0 {
		t.Errorf("a database went to %v", to)
	}
	if _, err := pg.Line("12"); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("line 12: %v", err)
	}
	if _, err := Find("nothing"); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("nothing: %v", err)
	}
	if l := (Template{Revision: 2}).Label(Line{Version: "1.0"}); l != "1.0-2" {
		t.Errorf("label = %s", l)
	}
}

package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	oldFile = "FROM scratch\nARG THEME=dark\nEXPOSE 3000\nVOLUME /data\n"
	newFile = "FROM scratch\nARG THEME=dark\nARG REVISION\nENV MODE=live\nEXPOSE 8080\nVOLUME /data /var/lib/Shop\n"
	example = "MODE=test\nSITE=https://example.org\nAPI_KEY=abc\n"
)

func (n *node) suggested(name string) []string {
	n.t.Helper()
	a, err := n.App(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	var out []string
	for _, s := range a.Suggestions {
		out = append(out, strings.Trim(string(s.Kind)+" "+s.Name+"="+s.Value, " "))
	}
	return out
}

func (n *node) suggestionAlerts() []Alert {
	n.t.Helper()
	list, err := n.Alerts(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	return slices.DeleteFunc(list, func(a Alert) bool { return a.Kind != SuggestionAlert })
}

func TestTheDockerfileSuggestsSettings(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	f.Repository("web", map[string]string{"Dockerfile": oldFile})
	n.shopOf(f, AppRequest{Port: new(uint16(3000)), Domain: "shop.example.org"})
	if got := n.suggested("web"); got != nil {
		t.Fatalf("the first version suggests %q", got)
	}

	// The new version does not listen on the port of the app any more.
	n.ctrs.OnRollout(func(r instance.Rollout) error {
		if r.Port != 8080 {
			return instance.Errorf(instance.CodeInvalid, "nothing listens on the port %d", r.Port)
		}
		return nil
	})
	hash := f.Commit("web", "second", map[string]string{"Dockerfile": newFile, ".env.example": example})
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseFailed || !strings.Contains(n.log(2), "asks for the port 8080") {
		t.Fatalf("release = %+v\n%s", r, n.log(2))
	}
	want := []string{"port =8080", "argument REVISION=", "variable SITE=https://example.org", "variable API_KEY=", "volume /var/lib/Shop=web-var-lib-shop"}
	if got := n.suggested("web"); !slices.Equal(got, want) {
		t.Fatalf("suggestions = %q", got)
	}
	n.eventually("an alert", func() bool { l := n.suggestionAlerts(); return len(l) == 1 && l[0].App == "web" })
	if a, _ := n.App(t.Context(), "web"); a.Suggestions[0].Before != "3000" || a.Suggestions[2].File != ".env.example" || !a.Suggestions[3].Secret || a.Instance.Image != "localhost/virtualfleet/web:1" {
		t.Errorf("app = %+v", a)
	}

	for what, accept := range map[string][]SuggestionAnswer{
		"nothing":                  nil,
		"what nobody suggests":     {{Kind: VariableSuggestion, Name: "OTHER"}},
		"the same twice":           {{Kind: PortSuggestion}, {Kind: PortSuggestion}},
		"a secret without a value": {{Kind: VariableSuggestion, Name: "API_KEY"}},
		"an argument without one":  {{Kind: ArgumentSuggestion, Name: "REVISION"}},
		"a port that is not one":   {{Kind: PortSuggestion, Value: new("99999")}},
		"a volume that is not one": {{Kind: VolumeSuggestion, Name: "/var/lib/Shop", Value: new("a b")}},
	} {
		if _, err := n.AnswerSuggestions(t.Context(), "web", accept, nil); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%s: %v", what, err)
		}
	}
	if got := n.suggested("web"); !slices.Equal(got, want) {
		t.Fatalf("a refusal changed the suggestions: %q", got)
	}

	if _, err := n.AnswerSuggestions(t.Context(), "web", []SuggestionAnswer{
		{Kind: PortSuggestion},
		{Kind: ArgumentSuggestion, Name: "REVISION", Value: new("r2")},
		{Kind: VariableSuggestion, Name: "API_KEY", Value: new("hunter2")},
		{Kind: VolumeSuggestion, Name: "/var/lib/Shop"},
	}, []SuggestionAnswer{{Kind: VariableSuggestion, Name: "SITE"}}); err != nil {
		t.Fatal(err)
	}
	a := n.settled("web", 3)
	if a.Live == nil || a.Live.Number != 3 || a.Live.Commit.Hash != hash || a.Port != 8080 || a.Args["REVISION"] != "r2" || a.Suggestions != nil {
		t.Fatalf("app = %+v, latest = %+v\n%s", a, a.Latest, n.log(3))
	}
	spec := n.get("web").Spec
	if len(spec.Env) != 1 || spec.Env["API_KEY"] != "hunter2" || !slices.Equal(spec.Mounts, []instance.Mount{{Source: "web-var-lib-shop", Target: "/var/lib/Shop"}}) {
		t.Errorf("spec = %+v", spec)
	}
	if e, err := n.Entrypoint(t.Context(), "web"); err != nil || e.Spec.TargetPort != 8080 {
		t.Errorf("the entrypoint does not follow: %+v %v", e, err)
	}
	n.eventually("the end of the alert", func() bool { return len(n.suggestionAlerts()) == 0 })

	// What was answered is not asked again, unless it goes away and comes back.
	n.release(n.Deploy(t.Context(), "web", "", false))
	if got := n.suggested("web"); got != nil {
		t.Errorf("suggestions = %q", got)
	}
	f.Commit("web", "without", map[string]string{".env.example": "API_KEY=abc\n"})
	n.release(n.Deploy(t.Context(), "web", "", false))
	f.Commit("web", "again", map[string]string{".env.example": example})
	n.release(n.Deploy(t.Context(), "web", "", false))
	if got := n.suggested("web"); !slices.Equal(got, []string{"variable SITE=https://example.org"}) {
		t.Errorf("suggestions = %q", got)
	}
	if _, err := n.AnswerSuggestions(t.Context(), "web", nil, []SuggestionAnswer{{Kind: VariableSuggestion, Name: "SITE"}}); err != nil {
		t.Fatal(err)
	}
	if a, _ := n.App(t.Context(), "web"); a.Suggestions != nil || a.Latest.Number != 6 {
		t.Errorf("to ignore deploys nothing: %+v", a.Latest)
	}
}

func TestAPortChosenByHandStays(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	f.Repository("web", map[string]string{"Dockerfile": oldFile})
	n.shopOf(f, AppRequest{Port: new(uint16(9000)), Domain: "shop.example.org"})
	f.Commit("web", "second", map[string]string{"Dockerfile": strings.Replace(oldFile, "3000", "8080", 1)})
	n.release(n.Deploy(t.Context(), "web", "", false))
	if got := n.suggested("web"); got != nil {
		t.Errorf("suggestions = %q", got)
	}

	// Its entrypoint follows it too.
	if _, err := n.ChangeApp(t.Context(), AppRequest{Name: "web", Port: new(uint16(8080))}); err != nil {
		t.Fatal(err)
	}
	if e, err := n.Entrypoint(t.Context(), "web"); err != nil || e.Spec.TargetPort != 9000 {
		t.Errorf("too early: %+v %v", e, err)
	}
	n.release(n.Deploy(t.Context(), "web", "", false))
	if e, err := n.Entrypoint(t.Context(), "web"); err != nil || e.Spec.TargetPort != 8080 {
		t.Errorf("entrypoint = %+v %v", e, err)
	}

	// From now on, the app has the port of the file.
	f.Commit("web", "third", map[string]string{"Dockerfile": oldFile})
	n.release(n.Deploy(t.Context(), "web", "", false))
	if got := n.suggested("web"); !slices.Equal(got, []string{"port =3000"}) {
		t.Errorf("suggestions = %q", got)
	}
	// Another Dockerfile has nothing to do with this one.
	if _, err := n.ChangeApp(t.Context(), AppRequest{Name: "web", Dockerfile: new("other/Dockerfile")}); err != nil {
		t.Fatal(err)
	}
	if got := n.suggested("web"); got != nil {
		t.Errorf("suggestions = %q", got)
	}
}

func TestOutlineReadsTheDockerfiles(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	f.Repository("web", map[string]string{"Dockerfile": newFile, "api/Dockerfile": "NOPE", ".env.example": example})
	o, err := n.Outline(t.Context(), OutlineRequest{Repository: f.URL + "/web"})
	if err != nil || len(o.Images) != 2 {
		t.Fatalf("outline = %+v %v", o, err)
	}
	if one := o.Images[0]; one.Name != "Dockerfile" || one.Example != ".env.example" || len(one.Variables) != 3 || one.Stages[0].Ports[0] != 8080 {
		t.Errorf("image = %+v", one)
	}
	if o.Images[1].Problem == "" {
		t.Errorf("image = %+v", o.Images[1])
	}
}

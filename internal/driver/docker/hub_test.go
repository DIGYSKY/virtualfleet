package docker

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestImages(t *testing.T) {
	var asked []string
	answers := map[string]string{
		"/search/repositories/": `{"results":[
			{"repo_name":"someone/ng","pull_count":50},
			{"repo_name":"famous/nginx","pull_count":9000,"short_description":"<b>x</b>"},
			{"repo_name":"../../etc","pull_count":99999},
			{"repo_name":"nginx","pull_count":10,"is_official":true}]}`,
		"/repositories/library/nginx/tags": `{"results":[
			{"name":"stable"},{"name":"1.9"},{"name":"1.30"},{"name":"20261222"},{"name":"1.30.9"},{"name":"1.31-perl"},{"name":"v1.31"},{"name":"latest"}]}`,
		"/repositories/famous/nginx/tags": `{"results":[{"name":"2"},{"name":"12"}]}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.String())
		answer, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	d := &Driver{hub: hub{http: srv.Client(), url: srv.URL}}

	for query, want := range map[string]string{
		"":                        "",
		"n":                       "",
		" NG ":                    "nginx famous/nginx someone/ng",
		"docker.io/ng":            "nginx famous/nginx someone/ng",
		"nginx:":                  "nginx:latest nginx:v1.31 nginx:1.30.9 nginx:1.30 nginx:1.9 nginx:stable nginx:20261222 nginx:1.31-perl",
		"famous/nginx:2":          "famous/nginx:2",
		"unknown:":                "",
		"../x:1":                  "",
		"ghcr.io/a/b":             "",
		"localhost/a:1":           "",
		"registry.lan:5000/a:1":   "",
		"nginx@sha256:0123456789": "",
	} {
		list, err := d.Images(t.Context(), query)
		if err != nil {
			t.Fatalf("%q: %v", query, err)
		}
		var names []string
		for _, i := range list {
			names = append(names, i.Name)
		}
		if got := strings.Join(names, " "); got != want {
			t.Errorf("Images(%q) = %q, want %q", query, got, want)
		}
	}
	for _, address := range asked {
		if strings.Contains(address, "ghcr") || strings.Contains(address, "registry") || strings.Contains(address, "localhost") {
			t.Errorf("the name of another registry was sent to Docker Hub: %s", address)
		}
	}

	answers["/search/repositories/"] = "<html>"
	if _, err := d.Images(t.Context(), "ng"); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("a broken answer gives %v", err)
	}
	srv.Close()
	if _, err := d.Images(t.Context(), "ng"); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("without Docker Hub: %v", err)
	}
}

package forge

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPullRequests(t *testing.T) {
	at := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	want := []PullRequest{
		{Number: 12, Title: "A cart", Author: "dora", URL: "https://forge/12", Branch: "cart", Commit: "aaa", UpdatedAt: at, Draft: true, Labels: "preview\nbug"},
		{Number: 11, Title: "Hello", Author: "eve", URL: "https://forge/11", Branch: "main", Commit: "bbb", Fork: true, UpdatedAt: at},
		{Number: 10, Title: "Gone", Author: "bob", URL: "https://forge/10", Branch: "old", Commit: "ccc", Fork: true, UpdatedAt: at},
	}
	const date = `"updated_at":"2026-12-24T10:00:00+01:00"`
	for _, c := range []struct {
		kind         Kind
		path, answer string
	}{
		{GitHub, "/api/v3/repos/dora/web/pulls", `[
			{"number":12,"draft":true,"labels":[{"name":"preview"},{"name":"bug"}],"title":"A cart","html_url":"https://forge/12",` + date + `,"user":{"login":"dora"},"head":{"ref":"cart","sha":"aaa","repo":{"id":1}},"base":{"ref":"main","repo":{"id":1}}},
			{"number":11,"title":"Hello","html_url":"https://forge/11",` + date + `,"user":{"login":"eve"},"head":{"ref":"main","sha":"bbb","repo":{"id":2}},"base":{"ref":"main","repo":{"id":1}}},
			{"number":10,"title":"Gone","html_url":"https://forge/10",` + date + `,"user":{"login":"bob"},"head":{"ref":"old","sha":"ccc","repo":null},"base":{"ref":"main","repo":{"id":1}}}]`},
		{Gitea, "/api/v1/repos/dora/web/pulls", `[
			{"number":12,"draft":true,"labels":[{"name":"preview"},{"name":"bug"}],"title":"A cart","html_url":"https://forge/12",` + date + `,"user":{"login":"dora"},"head":{"ref":"cart","sha":"aaa","repo_id":1,"repo":{"id":1}},"base":{"ref":"main","repo_id":1,"repo":{"id":1}}},
			{"number":11,"title":"Hello","html_url":"https://forge/11",` + date + `,"user":{"login":"eve"},"head":{"ref":"main","sha":"bbb","repo_id":2,"repo":{"id":2}},"base":{"ref":"main","repo_id":1,"repo":{"id":1}}},
			{"number":10,"title":"Gone","html_url":"https://forge/10",` + date + `,"user":{"login":"bob"},"head":{"ref":"old","sha":"ccc","repo_id":0,"repo":null},"base":{"ref":"main","repo_id":1,"repo":{"id":1}}}]`},
		{GitLab, "/api/v4/projects/dora%2Fweb/merge_requests", `[
			{"id":901,"iid":12,"draft":true,"labels":["preview","bug"],"title":"A cart","web_url":"https://forge/12",` + date + `,"author":{"username":"dora"},"source_branch":"cart","sha":"aaa","source_project_id":1,"target_project_id":1},
			{"id":902,"iid":11,"title":"Hello","web_url":"https://forge/11",` + date + `,"author":{"username":"eve"},"source_branch":"main","sha":"bbb","source_project_id":2,"target_project_id":1},
			{"id":903,"iid":10,"title":"Gone","web_url":"https://forge/10",` + date + `,"author":{"username":"bob"},"source_branch":"old","sha":"ccc","source_project_id":null,"target_project_id":1}]`},
	} {
		srv := fake(t, "s3cret", map[string]string{"GET " + c.path: c.answer})
		got, err := New(Account{Kind: c.kind, URL: srv.URL, Token: "s3cret"}).PullRequests(t.Context(), srv.URL+"/dora/web.git")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v %v", c.kind, got, err)
		}
		if _, err := New(Account{Kind: c.kind, URL: srv.URL, Token: "s3cret"}).PullRequests(t.Context(), srv.URL+"/dora/other"); err == nil || !strings.Contains(err.Error(), "pull requests of dora/other") {
			t.Errorf("%s without the right: %v", c.kind, err)
		}
	}
}

func TestLabelsOfPullRequests(t *testing.T) {
	r := PullRequest{Labels: "Preview\nneeds work"}
	if !r.HasLabel("preview") || !r.HasLabel("Needs Work") || r.HasLabel("needs") || r.HasLabel("") {
		t.Error(r.Labels)
	}
}

func TestCommitTime(t *testing.T) {
	want := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	const usual = `{"commit":{"committer":{"date":"2026-12-24T10:00:00+01:00"}}}`
	for _, c := range []struct {
		kind         Kind
		path, answer string
	}{
		{GitHub, "/api/v3/repos/dora/web/commits/abc", usual},
		{Gitea, "/api/v1/repos/dora/web/git/commits/abc", usual},
		{GitLab, "/api/v4/projects/dora%2Fweb/repository/commits/abc", `{"committed_date":"2026-12-24T10:00:00+01:00"}`},
	} {
		srv := fake(t, "s3cret", map[string]string{"GET " + c.path: c.answer})
		client := New(Account{Kind: c.kind, URL: srv.URL, Token: "s3cret"})
		if got, err := client.CommitTime(t.Context(), srv.URL+"/dora/web", "abc"); err != nil || !got.Equal(want) {
			t.Errorf("%s: %s %v", c.kind, got, err)
		}
		if _, err := client.CommitTime(t.Context(), srv.URL+"/dora/web", "def"); err == nil {
			t.Errorf("%s: a commit that is not there", c.kind)
		}
	}
}

// A pull request that is not in the list has its preview deleted: a list cut short is an error.
func TestTooManyPullRequests(t *testing.T) {
	last := 2
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var page int
		_, _ = fmt.Sscan(r.URL.Query().Get("page"), &page)
		var out []string
		for i := range 50 {
			if page <= last && (page < last || i < 5) {
				out = append(out, fmt.Sprintf(`{"number":%d,"head":{"ref":"b","sha":"c","repo_id":1},"base":{"repo_id":1}}`, page*50+i))
			}
		}
		_, _ = w.Write([]byte("[" + strings.Join(out, ",") + "]"))
	}))
	defer srv.Close()
	c := New(Account{Kind: Gitea, URL: srv.URL, Token: "s3cret"})
	if list, err := c.PullRequests(t.Context(), srv.URL+"/dora/web"); err != nil || len(list) != 55 || list[0].Fork {
		t.Errorf("%d pull requests, %v", len(list), err)
	}
	last = 1000
	if list, err := c.PullRequests(t.Context(), srv.URL+"/dora/web"); err == nil || list != nil {
		t.Errorf("a list cut short: %d %v", len(list), err)
	}
}

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

func TestDatabasesOfThePreviewsFromTheCommandLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "clean.sql")
	if err := os.WriteFile(file, []byte("DELETE FROM people;"), 0o600); err != nil {
		t.Fatal(err)
	}
	body, err := readPreviews([]string{
		"max=2", "db.data=production", "db-limit.data=2G", "db-clean-file.data=" + file, "db-renew.data=yes",
		"db.compose/db=script", "db-script.compose/db=db/seed.sql", "db-from.data=staging",
	})
	if err != nil || len(body.Databases) != 2 || *body.Max != 2 {
		t.Fatalf("body = %+v, %v", body, err)
	}
	one, two := body.Databases[0], body.Databases[1]
	if one.Name != "data" || *one.Mode != apiv1.PreviewDatabaseProduction || *one.Limit != 2<<30 || *one.Clean != "DELETE FROM people;" || !*one.Renew || *one.From != "staging" {
		t.Errorf("database = %+v", one)
	}
	if two.Name != "compose/db" || *two.Mode != apiv1.PreviewDatabaseScript || *two.Script != "db/seed.sql" || two.Renew != nil {
		t.Errorf("database = %+v", two)
	}
	for arg, want := range map[string]string{"db.data=all": "staging-copy", "db-renew.data=maybe": "yes or no", "db-limit.data=big": "invalid size"} {
		if _, err := readPreviews([]string{arg}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", arg, err)
		}
	}
	for want, d := range map[string]apiv1.PreviewDatabase{
		"empty, again with each version": {Mode: apiv1.PreviewDatabaseEmpty, Renew: true},
		"a copy of the data of the app, up to 5G, then cleaned, then it stays with the commits": {Mode: apiv1.PreviewDatabaseProduction, Limit: 5 << 30, Clean: "x"},
		"all the previews share staging, which stays":                                           {Mode: apiv1.PreviewDatabaseStaging, From: "staging"},
	} {
		if got := describeDatabase(d); got != want {
			t.Errorf("description = %q, want %q", got, want)
		}
	}
	now := &apiv1.Previews{Items: []apiv1.PullRequest{{Key: "4", Kind: apiv1.PreviewKindPull, App: &apiv1.App{}}}, Databases: []apiv1.PreviewDatabase{{Name: "data"}}}
	if doomed := doomedBy(now, "deploy", "4", true, apiv1.PreviewsChange{}); len(doomed) != 1 || !strings.Contains(doomed[0], "fill them again") {
		t.Errorf("doomed = %v", doomed)
	}
	if doomed := doomedBy(now, "deploy", "4", false, apiv1.PreviewsChange{}); len(doomed) != 0 {
		t.Errorf("doomed = %v", doomed)
	}
}

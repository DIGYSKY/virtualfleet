package docker

import (
	"testing"

	"github.com/moby/moby/api/types/image"
)

func TestOldImages(t *testing.T) {
	list := storedImages([]image.Summary{
		{ID: "sha256:1", RepoTags: []string{"nginx:1.29"}, RepoDigests: []string{"nginx@sha256:aa"}},
		{ID: "sha256:2", RepoDigests: []string{"nginx@sha256:bb"}},   // the previous nginx:1.29
		{ID: "sha256:3", RepoDigests: []string{"grafana@sha256:cc"}}, // asked for by its digest
		{ID: "sha256:4", RepoTags: []string{"<none>:<none>"}},        // a build that another replaced
	}, nil)
	want := map[string]bool{"nginx:1.29": false, "sha256:2": true, "sha256:3": false, "sha256:4": true}
	if len(list) != len(want) {
		t.Fatalf("images = %+v", list)
	}
	for _, i := range list {
		if old, known := want[i.ID]; !known || i.Old != old {
			t.Errorf("%s: old = %t, want %t", i.ID, i.Old, old)
		}
	}
}

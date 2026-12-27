package instance

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The first guard of ADR-0008 holds only if nobody else makes Managed values.
func TestOnlyTheStateMakesManagedInstances(t *testing.T) {
	root := filepath.Join("..", "..")
	allowed := []string{filepath.Join("internal", "store"), filepath.Join("internal", "instance")}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for _, dir := range allowed {
			if filepath.Dir(rel) == dir {
				return nil
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "NewManaged") {
			t.Errorf("%s makes a Managed value: only internal/store may", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestManagedSurvivesJSON(t *testing.T) {
	want := NewManaged(VM, "id", "web", "lab")
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got Managed
	if err := json.Unmarshal(data, &got); err != nil || got != want {
		t.Errorf("got %+v %v, want %+v", got, err, want)
	}
	if err := json.Unmarshal([]byte(`{}`), &got); err == nil {
		t.Error("an empty order was accepted")
	}
}

func TestZeroManagedIsRefused(t *testing.T) {
	if CodeOf(Managed{}.Check()) != CodeReadOnly {
		t.Error("a zero value must not give the right to write")
	}
}

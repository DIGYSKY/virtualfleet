package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInCode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"good": "a", "bad": "/etc/hosts", "up": "../.."} {
		if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	for name, good := range map[string]bool{"a": true, "good": true, "bad": false, "up": false, "none": false} {
		if _, err := inCode(dir, name); (err == nil) != good {
			t.Errorf("%s: %v", name, err)
		}
	}
}

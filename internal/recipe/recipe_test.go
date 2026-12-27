package recipe

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, c := range []struct {
		name, script string
		want         Recipe
		problem      string
	}{
		{"nothing", "#!/bin/sh\necho", Recipe{}, ""},
		{
			"everything", "#!/bin/bash\n# My app.\n\n#vf: image=debian-13 vcpu=2 mem=2G\n#  vf: disk=20G port=8080 data=10G\nset -e",
			Recipe{Image: "debian-13", VCPU: 2, Memory: 2 << 30, Disk: 20 << 30, Port: 8080, Data: 10 << 30},
			"",
		},
		{"too late", "echo\n# vf: vcpu=2", Recipe{}, ""},
		{"unknown", "# vf: gpu=1", Recipe{}, `"gpu"`},
		{"twice", "# vf: vcpu=1\n# vf: vcpu=2", Recipe{VCPU: 1}, "twice"},
		{"bad size", "# vf: mem=lots", Recipe{}, "mem=lots"},
		{"no value", "# vf: port", Recipe{}, "port="},
		{"bad port", "# vf: port=70000", Recipe{Port: 65535}, "port=70000"},
	} {
		got, err := Parse(strings.NewReader(c.script))
		if (err != nil) != (c.problem != "") || err != nil && !strings.Contains(err.Error(), c.problem) {
			t.Errorf("%s: %v", c.name, err)
		}
		if err == nil && got != c.want {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"infra/deploy-vm.sh": "# vf: vcpu=2", "deploy-vm.test.sh": "# vf: gpu=1", "deploy-vm.sh": "", "deploy.sh": "", ".git/deploy-vm.sh": "",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	got, err := Find(root)
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	if got[0].File != "deploy-vm.sh" || got[1].File != "deploy-vm.test.sh" || got[1].Problem == "" || got[2].Recipe.VCPU != 2 {
		t.Errorf("%+v", got)
	}
}

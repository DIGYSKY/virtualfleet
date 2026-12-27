package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTakeOver(t *testing.T) {
	dir := t.TempDir()
	former, path := filepath.Join(dir, "old.db"), filepath.Join(dir, "new.db")
	if done, err := TakeOver(t.Context(), former, path); done || err != nil {
		t.Fatalf("an empty directory: %v %v", done, err)
	}
	open := func(path string) *SQLite {
		t.Helper()
		s, err := Open(t.Context(), path, unlock)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open(former)
	if err := s.SetSetting(t.Context(), "answer", 42); err != nil {
		t.Fatal(err)
	}
	if done, err := TakeOver(t.Context(), former, path); done || err == nil || !strings.Contains(err.Error(), "held by") {
		t.Errorf("while a server runs: %v %v", done, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(former+".before-0002-x", nil, 0o600); err != nil {
		t.Fatal(err)
	}

	// What carries the former name outside would be lost.
	raw, err := sql.Open("sqlite", former)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	run := func(query string) {
		t.Helper()
		if _, err := raw.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	run(`INSERT INTO networks (id, kind, name, spec, created_at) VALUES ('n', 'ctr', 'lan', '{}', 0)`)
	if done, err := TakeOver(t.Context(), former, path); done || err == nil || !strings.Contains(err.Error(), "networks: 1") {
		t.Errorf("with a network: %v %v", done, err)
	}
	if _, err := os.Stat(former + ".before-0002-x"); err != nil {
		t.Errorf("a refusal changed something: %v", err)
	}
	run(`DELETE FROM networks`)
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	if done, err := TakeOver(t.Context(), former, path); !done || err != nil {
		t.Fatalf("take over: %v %v", done, err)
	}
	if left, _ := filepath.Glob(former + "*"); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	if _, err := os.Stat(path + ".before-0002-x"); err != nil {
		t.Error(err)
	}
	s = open(path)
	defer func() { _ = s.Close() }()
	var answer int
	if err := s.Setting(t.Context(), "answer", &answer); err != nil || answer != 42 {
		t.Errorf("after: %d %v", answer, err)
	}
	if err := os.WriteFile(former, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if done, err := TakeOver(t.Context(), former, path); done || err != nil {
		t.Errorf("a second time: %v %v", done, err)
	}
}

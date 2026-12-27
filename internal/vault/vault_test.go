package vault

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestSealAndOpen(t *testing.T) {
	v, err := New(bytes.Repeat([]byte{1}, KeySize))
	if err != nil {
		t.Fatal(err)
	}
	sealed := v.Seal("a", []byte("secret"))
	if !Sealed(sealed) || strings.Contains(sealed, "secret") || sealed == v.Seal("a", []byte("secret")) {
		t.Errorf("sealed = %q", sealed)
	}
	if got, err := v.Open("a", sealed); err != nil || string(got) != "secret" {
		t.Errorf("open = %q, %v", got, err)
	}
	other, _ := New(bytes.Repeat([]byte{2}, KeySize))
	for name, open := range map[string]func() ([]byte, error){
		"another key": func() ([]byte, error) { return other.Open("a", sealed) },
		"another use": func() ([]byte, error) { return v.Open("b", sealed) },
		"damaged":     func() ([]byte, error) { return v.Open("a", sealed[:len(sealed)-8]+"AAAAAAA=") },
		"not base64":  func() ([]byte, error) { return v.Open("a", prefix+"!") },
		"too short":   func() ([]byte, error) { return v.Open("a", prefix) },
		"in clear":    func() ([]byte, error) { return v.Open("a", "secret") },
	} {
		if got, err := open(); !errors.Is(err, ErrKey) || got != nil {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if _, err := New([]byte("short")); err == nil {
		t.Error("a short key is accepted")
	}
}

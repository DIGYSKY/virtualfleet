package credentials

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTokenIsCreatedOnceAndPrivate(t *testing.T) {
	dir := t.TempDir()
	first, err := Token(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, tokenPrefix) || len(first) < len(tokenPrefix)+26 {
		t.Errorf("token %q is too weak", first)
	}
	second, err := Token(dir)
	if err != nil || second != first {
		t.Errorf("second Token() = %q %v, want the same token", second, err)
	}
	info, err := os.Stat(filepath.Join(dir, TokenFile))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("token mode = %o, want 600", info.Mode().Perm())
	}
}

// An empty token would let anyone in.
func TestEmptyTokenIsRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, TokenFile), []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if token, err := Token(dir); err == nil {
		t.Errorf("Token() = %q, want an error", token)
	}
}

func TestCertificateIsCreatedOnce(t *testing.T) {
	dir := t.TempDir()
	first, err := Certificate(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"localhost", "127.0.0.1", "::1"} {
		if err := first.Leaf.VerifyHostname(host); err != nil {
			t.Error(err)
		}
	}
	leaf, err := x509.ParseCertificate(first.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if leaf.IsCA || leaf.KeyUsage&x509.KeyUsageCertSign != 0 {
		t.Error("the certificate of a node can sign others")
	}
	trusted := x509.NewCertPool()
	trusted.AddCert(leaf)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: trusted, DNSName: "localhost"}); err != nil {
		t.Errorf("a client that trusts it refuses it: %v", err)
	}

	second, err := Certificate(dir)
	if err != nil || !second.Leaf.Equal(first.Leaf) {
		t.Errorf("the certificate changed on the second start (%v)", err)
	}
}

func TestCertificateWithoutItsKeyIsNotReplaced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, CertificateFile)
	if err := os.WriteFile(path, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Certificate(dir); err == nil {
		t.Error("Certificate() succeeded, want an error")
	}
	if got, _ := os.ReadFile(path); string(got) != "mine" {
		t.Error("the administrator's certificate was overwritten")
	}
}

func TestVaultKeyIsNeverReplaced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, SecretFile)
	if _, err := Vault(dir, true); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("a sealed state without its key: %v", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("another key took its place")
	}
	if _, err := Vault(dir, false); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(path)
	if _, err := Vault(dir, true); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(path); string(again) != string(first) {
		t.Error("the key changed")
	}
}

func TestBackupKeyIsNeverReplacedSilently(t *testing.T) {
	dir := t.TempDir()
	if _, err := BackupKey(dir, true); err == nil {
		t.Error("a missing key was replaced although backups exist")
	}
	first, err := BackupKey(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := BackupKey(dir, true); err != nil || again != first {
		t.Errorf("BackupKey() = %v, another key: %v", err, again != first)
	}
	path := filepath.Join(dir, BackupKeyFile)
	if err := os.WriteFile(path, []byte("nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := BackupKey(dir, true); err == nil {
		t.Error("a damaged key was accepted")
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil { // someone wants another one
		t.Fatal(err)
	}
	if other, err := BackupKey(dir, true); err != nil || other == first {
		t.Errorf("BackupKey() = %v, same key: %v", err, other == first)
	}
}

// Package credentials creates, on first start, what protects the node: a
// self-signed certificate, the administration token and the key of the secrets.
package credentials

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
)

// File names inside the state directory.
const (
	TokenFile       = "admin.token"
	CertificateFile = "tls.crt"
	keyFile         = "tls.key"
	SecretFile      = "secret.key"
	BackupKeyFile   = "backup.key"
)

// Files lists what a copy of the state needs. The key of the backups is not one of
// them: it is what opens the copy.
func Files() []string { return []string{TokenFile, CertificateFile, keyFile, SecretFile} }

const (
	tokenPrefix         = "vf_"
	certificateLifetime = 10 * 365 * 24 * time.Hour
)

// Token returns the administration token, creating it if needed.
func Token(dir string) (string, error) {
	path := filepath.Join(dir, TokenFile)
	data, err := os.ReadFile(path) //nolint:gosec // the path comes from the administrator
	if err == nil {
		token := strings.TrimSpace(string(data))
		if token == "" {
			return "", fmt.Errorf("%s is empty: delete it to get a new token", path)
		}
		return token, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read token: %w", err)
	}
	token := tokenPrefix + rand.Text()
	if err := writeNew(path, []byte(token+"\n")); err != nil {
		return "", fmt.Errorf("write token: %w", err)
	}
	return token, nil
}

// Vault returns what encrypts the secrets of the state. Without the file of its
// key, a copy of the state gives no secret away, and cannot be used either. The
// key is only created when nothing is sealed yet: another one would open nothing,
// and could take the place of the right one in a backup.
func Vault(dir string, sealed bool) (*vault.Vault, error) {
	path := filepath.Join(dir, SecretFile)
	data, err := os.ReadFile(path) //nolint:gosec // the path comes from the administrator
	if errors.Is(err, fs.ErrNotExist) {
		if sealed {
			return nil, fmt.Errorf("%s is missing: put back the one that goes with this database", path)
		}
		key := make([]byte, vault.KeySize)
		_, _ = rand.Read(key) // never fails
		data = []byte(hex.EncodeToString(key) + "\n")
		err = writeNew(path, data)
	}
	if err != nil {
		return nil, fmt.Errorf("key of the secrets: %w", err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", path, err)
	}
	out, err := vault.New(key)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

// BackupKey returns the key of the backups, creating it if needed. While there are
// destinations, used says so, a missing one is not replaced: the backups made with it
// would no longer open, and nobody would know. An empty file asks for another one.
func BackupKey(dir string, used bool) (string, error) {
	path := filepath.Join(dir, BackupKeyFile)
	data, err := os.ReadFile(path) //nolint:gosec // the path comes from the administrator
	missing := errors.Is(err, fs.ErrNotExist)
	if missing && used {
		return "", fmt.Errorf("%s is missing: put back the key of the backups, or leave an empty file there to make another one, which will not open the backups made so far", path)
	}
	if err != nil && !missing {
		return "", fmt.Errorf("key of the backups: %w", err)
	}
	if text := strings.TrimSpace(string(data)); text != "" {
		key, err := backup.ParseKey(text)
		if err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		return key.String(), nil
	}
	key, err := backup.NewKey()
	if err != nil {
		return "", err
	}
	return key.String(), writeNew(path, []byte(key.String()+"\n"))
}

// Certificate returns the TLS certificate, creating a self-signed one if
// needed. An administrator may replace both files with their own.
func Certificate(dir string) (tls.Certificate, error) {
	certPath, keyPath := filepath.Join(dir, CertificateFile), filepath.Join(dir, keyFile)
	_, certErr := os.Stat(certPath)
	_, keyErr := os.Stat(keyPath)
	if errors.Is(certErr, fs.ErrNotExist) && errors.Is(keyErr, fs.ErrNotExist) {
		if err := selfSign(certPath, keyPath); err != nil {
			return tls.Certificate{}, fmt.Errorf("create certificate: %w", err)
		}
	}
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("load certificate: %w", err)
	}
	return cert, nil
}

func selfSign(certPath, keyPath string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return err
	}
	names := []string{"localhost"}
	if host, err := os.Hostname(); err == nil && host != "localhost" {
		names = append(names, host, host+".local")
	}
	addresses := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	found, _ := net.InterfaceAddrs()
	for _, a := range found { // those of the local network, for who opens the interface from there
		if network, ok := a.(*net.IPNet); ok && network.IP.IsPrivate() {
			addresses = append(addresses, network.IP)
		}
	}
	now := time.Now()
	// Not an authority: whoever steals the key of a node must not sign for other sites,
	// in the browsers that were told to trust this certificate.
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "VirtualFleet"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(certificateLifetime),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              names,
		IPAddresses:           addresses,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	// The key goes first: a crash in between leaves no certificate without a key.
	if err := writeNew(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})); err != nil {
		return err
	}
	return writeNew(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// writeNew creates a file only its owner can read, all at once or not at all.
func writeNew(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".new-*") // mode 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := errors.Join(tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

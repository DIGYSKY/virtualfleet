package proxy

import (
	"crypto/tls"
	"crypto/x509"
	encoding "encoding/pem"
	"net/url"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

type neturl = url.URL

func pem(t *testing.T, c tls.Certificate) traffic.KeyPair {
	t.Helper()
	key, err := x509.MarshalPKCS8PrivateKey(c.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	return traffic.KeyPair{
		Chain: encoding.EncodeToMemory(&encoding.Block{Type: "CERTIFICATE", Bytes: c.Certificate[0]}),
		Key:   encoding.EncodeToMemory(&encoding.Block{Type: "PRIVATE KEY", Bytes: key}),
	}
}

package cli

import (
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

func TestDescribeAlert(t *testing.T) {
	at := time.Date(2027, 1, 2, 3, 4, 5, 0, time.Local)
	for want, a := range map[string]apiv1.Alert{
		"create web failed: no such image":                                             {Kind: apiv1.AlertOperation, Action: apiv1.Create, Instance: "web", Error: "no such image"},
		"no instance answers behind the entrypoint front":                              {Kind: apiv1.AlertEntrypoint, Entrypoint: "front"},
		"the entrypoint front is closed: the port is taken":                            {Kind: apiv1.AlertEntrypoint, Entrypoint: "front", Error: "the port is taken"},
		"the entrypoint front has no certificate: no such name":                        {Kind: apiv1.AlertCertificate, Entrypoint: "front", Error: "no such name", Critical: true},
		"the firewall does not protect the VMs that ask for it: no nft":                {Kind: apiv1.AlertFirewall, Error: "no nft"},
		"the Dockerfile of web asks for other settings: see \"vfctl suggestions web\"": {Kind: apiv1.AlertSuggestion, App: "web"},
		"the certificate of the entrypoint front expires 2027-01-02 03:04:05": {
			Kind: apiv1.AlertCertificate, Entrypoint: "front", ExpiresAt: &at,
		},
		"the certificate of the entrypoint front expired 2027-01-02 03:04:05: refused": {
			Kind: apiv1.AlertCertificate, Entrypoint: "front", ExpiresAt: &at, Critical: true, Error: "refused",
		},
	} {
		if got := describeAlert(a); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}

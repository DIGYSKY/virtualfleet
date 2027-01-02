// Package nodenet tells what an address or an interface of a machine leads to.
package nodenet

import (
	"net/netip"
	"os"
	"path/filepath"
)

// carrier is the range that some providers put their customers behind, and that
// Tailscale uses.
var carrier = netip.MustParsePrefix("100.64.0.0/10")

// IsPublic says whether the whole Internet may reach an address.
func IsPublic(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !carrier.Contains(a)
}

// maxStacked is how deep the cards go: a VLAN of a bridge of a bond.
const maxStacked = 4

// Exists says whether the kernel shows this.
func Exists(parts ...string) bool {
	_, err := os.Stat(filepath.Join(parts...))
	return err == nil
}

// Outside says whether an interface leads out of the machine: a card, or what
// holds one. A card that belongs to a bridge has no use by itself, and a macvtap
// is the card of a VM.
func Outside(root, name string) bool {
	return !Exists(root, name, "master") && !Exists(root, name, "macvtap") && hasCard(root, name, 0)
}

func hasCard(root, name string, depth int) bool {
	if Exists(root, name, "device") {
		return true
	}
	if depth > maxStacked {
		return false
	}
	lower, _ := filepath.Glob(filepath.Join(root, name, "lower_*"))
	for _, l := range lower {
		if hasCard(root, filepath.Base(l)[len("lower_"):], depth+1) {
			return true
		}
	}
	return false
}

package nodebridge

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// What the helper wrote for itself is checked again when it is read: it runs as root, and
// must only touch the settings of the network, whatever these files say.
var (
	macAddress = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)
	profileID  = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	unitFile   = regexp.MustCompile(`^(etc|run)/systemd/network/` + ours + `[A-Za-z0-9_.-]+$`)
	unitSource = regexp.MustCompile(`^(etc|run|lib|usr/lib|usr/local/lib)/systemd/network/[^/]+(/[^/]+)?$`)
)

func unsound(what, value string) error {
	return fmt.Errorf("the state of the network has %s that VirtualFleet does not use: %q", what, value)
}

func (p Plan) sound() error {
	if p.Action != Create && p.Action != Remove {
		return unsound("an action", string(p.Action))
	}
	if err := soundNames(p.Manager, p.Bridge, p.Card, p.MAC, p.Profiles, p.Sources); err != nil {
		return err
	}
	return soundFiles(p.Manager, slices.Concat(p.Trial, p.Kept))
}

func (r Record) sound() error {
	if err := soundNames(r.Manager, r.Name, r.Card, r.MAC, r.Profiles, r.Sources); err != nil {
		return err
	}
	return soundFiles(r.Manager, r.Kept)
}

func soundNames(manager, bridge, card, mac string, profiles, sources []string) error {
	_, err := managerNamed(manager)
	switch {
	case err != nil:
		return err
	case !bridgeName.MatchString(bridge):
		return unsound("a bridge", bridge)
	case !cardName.MatchString(card):
		return unsound("a card", card)
	case !macAddress.MatchString(mac):
		return unsound("a MAC address", mac)
	case manager == (networkManager{}).name() && len(profiles) != 3:
		return unsound("profiles", strings.Join(profiles, " "))
	}
	for _, p := range profiles {
		if !profileID.MatchString(p) {
			return unsound("a profile", p)
		}
	}
	for _, s := range sources {
		if !unitSource.MatchString(s) || path.Clean(s) != s {
			return unsound("a file", s)
		}
	}
	return nil
}

func soundFiles(manager string, files []File) error {
	for _, f := range files {
		known := false
		switch manager {
		case networkdName:
			known = unitFile.MatchString(f.Path) || f.Path == waitOnlineFile
		case (ifupdown{}).name():
			known = f.Path == trialInterfaces || strings.HasPrefix(f.Path, "etc/network/")
		}
		if !known || path.Clean(f.Path) != f.Path {
			return unsound("a file", f.Path)
		}
		if f.Mode&^fs.ModePerm != 0 || f.Group < 0 {
			return unsound("rights", f.Path)
		}
	}
	return nil
}

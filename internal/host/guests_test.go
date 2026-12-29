package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGuestBridges(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for bridge, ports := range map[string][]string{"docker0": {"veth1"}, "virbr0": {"vnet0"}, "br-empty": nil, "br0": {"vnet1", "enp3s0"}, "br1": {"eth0.10"}, "br2": {"bond0"}} {
		write(bridge+"/bridge/bridge_id", "")
		for _, port := range ports {
			write(bridge+"/brif/"+port, "")
			write(port+"/uevent", "INTERFACE="+port+"\n")
		}
	}
	write("vnet0/tun_flags", "")
	write("enp3s0/device", "")
	write("eth0.10/uevent", "DEVTYPE=vlan\n")
	write("bond0/uevent", "DEVTYPE=bond\n")
	for name, want := range map[string]bool{"docker0": true, "virbr0": true, "br-empty": true, "br0": false, "br1": false, "br2": false, "enp3s0": false, "nothing": false} {
		if got := guestBridge(dir, name); got != want {
			t.Errorf("guestBridge(%s) = %v", name, got)
		}
	}
}

package libvirt

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/kdomanski/iso9660"
	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/inside"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job"
)

// seedISO builds what cloud-init reads on first boot (NoCloud). The files are
// JSON, which is also YAML: no value can break out of its field.
func seedISO(m instance.Managed, spec instance.Spec, copied bool, gives6 func(network string) bool) ([]byte, error) {
	user, err := userData(m, spec, copied)
	if err != nil {
		return nil, err
	}
	meta, err := json.Marshal(map[string]string{"instance-id": m.ID(), "local-hostname": hostname(m, spec)})
	if err != nil {
		return nil, err
	}
	network, err := json.Marshal(networkConfig(m, spec, gives6))
	if err != nil {
		return nil, err
	}

	w, err := iso9660.NewWriter()
	if err != nil {
		return nil, fmt.Errorf("build seed: %w", err)
	}
	defer func() { _ = w.Cleanup() }()
	for name, content := range map[string]string{
		"user-data": "#cloud-config\n" + string(user), "meta-data": string(meta), "network-config": string(network),
	} {
		if err := w.AddFile(strings.NewReader(content), name); err != nil {
			return nil, fmt.Errorf("build seed: %w", err)
		}
	}
	var out bytes.Buffer
	if err := w.WriteTo(&out, "cidata"); err != nil {
		return nil, fmt.Errorf("build seed: %w", err)
	}
	return out.Bytes(), nil
}

func hostname(m instance.Managed, spec instance.Spec) string {
	if spec.Hostname != "" {
		return spec.Hostname
	}
	return m.Name()
}

// setupPath is where a VM finds what lets VirtualFleet manage what runs in it.
const setupPath = "/usr/local/sbin/virtualfleet-setup"

// userData merges the settings with the configuration that the user wrote. The
// core has checked that they do not overlap.
func userData(m instance.Managed, spec instance.Spec, copied bool) ([]byte, error) {
	var config map[string]any
	if spec.CloudConfig != "" && !copied { // the commands of the user have already run in a copy
		if err := yaml.Unmarshal([]byte(spec.CloudConfig), &config); err != nil {
			return nil, fmt.Errorf("read the cloud-init configuration: %w", err)
		}
	}
	if config == nil {
		config = map[string]any{}
	}
	add := func(key string, items ...any) {
		list, _ := config[key].([]any)
		config[key] = append(slices.Clip(items), list...)
	}

	name := hostname(m, spec)
	short, _, qualified := strings.Cut(name, ".")
	config["hostname"] = short
	if qualified {
		config["fqdn"] = name
	}
	if _, chosen := config["manage_etc_hosts"]; !chosen {
		config["manage_etc_hosts"] = "localhost" // the system finds its own name
	}
	password := spec.PasswordHash != ""
	config["ssh_pwauth"] = password && instance.On(spec.SSHPassword)
	if spec.User == "" {
		config["users"] = []any{"default"} // debian, ubuntu...
		config["ssh_authorized_keys"] = spec.SSHKeys
		if password { // cloud-init recognises a hash
			config["password"] = spec.PasswordHash
			config["chpasswd"] = map[string]any{"expire": false}
		}
	} else {
		account := map[string]any{
			"name": spec.User, "shell": "/bin/bash", "sudo": "ALL=(ALL) NOPASSWD:ALL",
			"lock_passwd": !password, "ssh_authorized_keys": spec.SSHKeys,
		}
		if password {
			account["passwd"] = spec.PasswordHash
		}
		config["users"] = []any{account}
	}
	if spec.Timezone != "" {
		config["timezone"] = spec.Timezone
	}
	if copied { // the system was already set up: only its identity must change
		add("bootcmd", []string{
			"cloud-init-per", "instance", "virtualfleet-machine-id", "sh", "-c",
			"rm -f /etc/machine-id /var/lib/dbus/machine-id && systemd-machine-id-setup",
		})
		return json.Marshal(config)
	}
	if spec.Upgrade != nil && *spec.Upgrade {
		config["package_update"], config["package_upgrade"] = true, true
	}
	packages := make([]any, 0, len(spec.Packages)+1)
	for _, p := range spec.Packages {
		packages = append(packages, p)
	}
	if instance.On(spec.Agent) {
		if !slices.Contains(spec.Packages, "qemu-guest-agent") {
			packages = append(packages, "qemu-guest-agent")
		}
		add("runcmd", []string{"sh", "-c", "systemctl start qemu-guest-agent || true"})
	}
	if len(packages) > 0 {
		config["packages"] = packages
	}
	if len(spec.Inside) > 0 {
		add("write_files", map[string]any{"path": setupPath, "permissions": "0700", "content": inside.Script(spec.Inside)})
		add("runcmd", []string{"sh", "-c", setupPath + " first > /var/log/virtualfleet-setup.log 2>&1"})
	}
	if spec.Runner {
		add("write_files", map[string]any{"path": job.Program, "permissions": "0700", "content": job.Guest()},
			map[string]any{"path": job.UnitPath, "content": job.UnitText})
		list, _ := config["runcmd"].([]any) // last: what runs before does not have to share the packages with a script
		config["runcmd"] = append(slices.Clip(list), []string{"systemctl", "enable", "--now", job.Unit})
	}
	if spec.Watchdog { // systemd tells the watchdog that the system still answers
		add("write_files", map[string]any{
			"path": "/etc/systemd/system.conf.d/virtualfleet-watchdog.conf", "content": "[Manager]\nRuntimeWatchdogSec=30s\n",
		}, map[string]any{"path": "/etc/modules-load.d/virtualfleet-watchdog.conf", "content": "i6300esb\n"})
		add("runcmd", []string{"sh", "-c", "modprobe i6300esb && systemctl daemon-reexec || true"})
	}
	return json.Marshal(config)
}

// networkConfig names the cards by their address. DHCP goes by it too: a copy
// of a VM keeps the identifier of the original, and would get its address.
//
// gives6 says whether a network gives IPv6 addresses: where none does, some
// systems wait a minute for one at each start.
func networkConfig(m instance.Managed, spec instance.Spec, gives6 func(network string) bool) map[string]any {
	cards := map[string]any{}
	card := func(n int, mac string) map[string]any {
		c := map[string]any{"match": map[string]any{"macaddress": mac}, "dhcp4": true, "dhcp-identifier": "mac"}
		cards[fmt.Sprintf("card%d", n)] = c
		return c
	}
	main := card(0, mainMAC(m, spec))
	if len(spec.DNS) > 0 {
		main["nameservers"] = map[string]any{"addresses": spec.DNS}
	}
	var fixed []string
	var routes []any
	if spec.IP != "" {
		main["dhcp4"], fixed = false, append(fixed, spec.IP)
		delete(main, "dhcp-identifier")
		if spec.Gateway != "" {
			routes = append(routes, map[string]any{"to": "default", "via": spec.Gateway})
		}
	}
	if spec.IP6 != "" {
		fixed = append(fixed, spec.IP6)
		if spec.Gateway6 != "" { // else, the network tells it
			routes = append(routes, map[string]any{"to": "::/0", "via": spec.Gateway6})
		}
	} else if gives6(networkOf(spec)) {
		main["dhcp6"] = true
	}
	if len(fixed) > 0 {
		main["addresses"] = fixed
	}
	if len(routes) > 0 {
		main["routes"] = routes
	}
	for n, name := range spec.NICs {
		c := card(n+1, macOf(m, n+1))
		c["optional"] = true // the boot does not wait for it
		if gives6(name) {
			c["dhcp6"] = true
		}
	}
	return map[string]any{"version": 2, "ethernets": cards}
}

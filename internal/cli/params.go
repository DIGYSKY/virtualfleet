package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/envfile"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	envPrefix = "env."
	// A file of them, such as .env: a command stays in the history of the terminal.
	envFileKey = "env-file"
	// What the scripts of a new VM ask for.
	valuePrefix     = "value."
	valueFilePrefix = "value-file."
)

// fields holds settings by their name in the API. A nil value means the default.
type fields map[string]any

// param is one "key=value" of "vfctl add" and "vfctl set". It only reads what
// was typed: the server decides whether the value is acceptable (C-07).
type param struct {
	key   string
	field string // its name in the API
	hint  string
	kinds []apiv1.InstanceType // empty means both
	// For a list, the key can be given several times, or change a part of it with
	// += and -=. drop says whether an item is the one to remove.
	list bool
	drop func(item any, value string) bool
	read func(string) (any, error)
	set  func(fields, string) error // instead of read, for more than one setting
	// initial says that it only counts for a creation.
	initial bool
}

var (
	onlyVM        = []apiv1.InstanceType{apiv1.TypeVM}
	onlyContainer = []apiv1.InstanceType{apiv1.TypeContainer}
)

func text(value string) (any, error) { return value, nil }

func bytesOf(value string) (any, error) { return units.ParseSize(value) }

func whole(value string) (any, error) {
	n, err := strconv.Atoi(value)
	if err != nil {
		return nil, errors.New("expected a whole number")
	}
	return n, nil
}

func decimal(value string) (any, error) {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return nil, errors.New("expected a number")
	}
	return n, nil
}

func toggle(value string) (any, error) {
	switch value {
	case "on", "yes", "true":
		return true, nil
	case "off", "no", "false":
		return false, nil
	default:
		return nil, errors.New("use on or off")
	}
}

// inSeconds reads 90 or 1m30s.
func inSeconds(value string) (any, error) {
	if n, err := strconv.Atoi(value); err == nil {
		return n, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d%time.Second != 0 {
		return nil, errors.New("use a number of seconds, or a duration such as 2m")
	}
	return int(d / time.Second), nil
}

// commas reads a list separated by commas.
func commas(value string) (any, error) {
	var out []any
	for word := range strings.SplitSeq(value, ",") {
		if word = strings.TrimSpace(word); word != "" {
			out = append(out, word)
		}
	}
	return out, nil
}

func same(item any, value string) bool { return item == any(value) }

// nested sets one part of a setting.
func nested(field, part string, read func(string) (any, error)) func(fields, string) error {
	return func(to fields, value string) error {
		var v any
		if value != "" {
			var err error
			if v, err = read(value); err != nil {
				return err
			}
		}
		inside, _ := to[field].(map[string]any)
		if inside == nil {
			inside = map[string]any{}
			to[field] = inside
		}
		inside[part] = v
		return nil
	}
}

var params = []param{
	{key: "image", field: "image", hint: "debian-13, nginx:1.27, or the https address of a qcow2 image for a VM", read: text},
	{key: "group", field: "group", hint: "lab", read: text},
	{key: "vcpu", field: "vcpu", hint: "2, or 0.5 for a container", read: decimal},
	{key: "mem", field: "memory", hint: "512M, 4G", read: bytesOf},
	{key: "network", field: "network", hint: "NAT by default, where containers reach each other by name. Given again, it adds another network", set: setNetwork},
	{key: "disk", field: "disk", hint: "20G. Given again, it adds an empty disk: 50G, 50G:POOL or NAME:50G:POOL", kinds: onlyVM, set: setDisk},
	{key: "user", field: "user", hint: "account created on first boot, or the one that runs the program of a container", read: text},
	{key: "ssh-key", field: "ssh_keys", hint: "a public key, or the path of its file", kinds: onlyVM, list: true, read: readSSHKeys, drop: sameKey},
	{key: "password-file", field: "password", hint: "a file that holds the password of the account, or /dev/stdin", kinds: onlyVM, read: readPassword},
	{key: "port", field: "ports", hint: "8080:80, 127.0.0.1:53:53/udp, or 80 to let docker choose the host port", list: true, read: readPort, drop: samePort},
	{key: "volume", field: "volumes", hint: "data:/data, /srv/data:/data:ro", kinds: onlyContainer, list: true, read: readVolume, drop: sameVolume},
	{key: "restart", field: "restart", hint: "no, always, on-failure or unless-stopped", kinds: onlyContainer, read: text},

	{key: "desc", field: "description", hint: "a few words about it", read: text},
	{key: "tags", field: "tags", hint: "web,test", list: true, read: commas, drop: same},
	{key: "lock", field: "protected", hint: "on to refuse its deletion", read: toggle},
	{key: "stop", field: "stop_timeout", hint: "60, the seconds before a stop is forced", read: inSeconds},
	{key: "after", field: "after", hint: "db,cache, the instances that start first when several do: a group, or the VMs with the node", list: true, read: commas, drop: same},
	{key: "delay", field: "delay", hint: "30s, to wait before its start then", read: inSeconds},
	{key: "ip", field: "ip", hint: "a fixed address, with its mask for a VM: 192.168.150.20/24", read: text},
	{key: "ip6", field: "ip6", hint: "a fixed IPv6 address, with its mask for a VM: 2001:db8::20/64", read: text},
	{key: "dns", field: "dns", hint: "9.9.9.9,1.1.1.1", list: true, read: commas, drop: same},
	{key: "host", field: "hostname", hint: "its name inside, the one of the instance by default", read: text},
	{key: "cpupin", field: "cpuset", hint: "2-3, the cores of the node it may use", read: text},

	{key: "inside", field: "inside", hint: "ctr, vm or both: what VirtualFleet manages inside it. For a container, ctr is Docker in Docker, and gives it every right on the node", list: true, read: commas, drop: same},

	{key: "script", field: "scripts", hint: "docker, a script of \"vfctl list script\" that it runs once, in order", list: true, kinds: onlyVM, read: text, initial: true},

	{key: "source", field: "source", hint: "image, iso, disk or network: what image= is", kinds: onlyVM, read: text, initial: true},
	{key: "os", field: "os", hint: "linux, windows or other", kinds: onlyVM, read: text},
	{key: "cpumodel", field: "cpu_model", hint: "host, x86-64-v3 or x86-64-v2", kinds: onlyVM, read: text},
	{key: "topo", field: "cpu_topology", hint: "cores, sockets or threads", kinds: onlyVM, read: text},
	{key: "cpulimit", field: "cpu_limit", hint: "50, the percentage of its vcpu it may use", kinds: onlyVM, read: whole},
	{key: "cpuprio", field: "cpu_priority", hint: "low, normal or high", kinds: onlyVM, read: text},
	{key: "memmin", field: "memory_min", hint: "1G, down to which the node may take memory back", kinds: onlyVM, read: bytesOf},
	{key: "balloon", field: "balloon", hint: "off to keep the memory it does not use", kinds: onlyVM, read: toggle},
	{key: "huge", field: "huge_pages", hint: "on for huge pages, which the node must have", kinds: onlyVM, read: toggle},
	{key: "nested", field: "nested", hint: "on to run VMs inside it", kinds: onlyVM, read: toggle},
	{key: "pool", field: "pool", hint: "where its disks are", kinds: onlyVM, read: text, initial: true},
	{key: "format", field: "disk_format", hint: "qcow2 or raw", kinds: onlyVM, read: text, initial: true},
	{key: "bus", field: "disk_bus", hint: "virtio, scsi or sata", kinds: onlyVM, read: text},
	{key: "cache", field: "disk_cache", hint: "none, writeback or writethrough", kinds: onlyVM, read: text},
	{key: "iops", field: "disk_iops", hint: "2000, the operations per second at most", kinds: onlyVM, read: whole},
	{key: "discard", field: "discard", hint: "off to keep the space of deleted files", kinds: onlyVM, read: toggle},
	{key: "gw", field: "gateway", hint: "the gateway of a fixed address", kinds: onlyVM, read: text, initial: true},
	{key: "gw6", field: "gateway6", hint: "the gateway of a fixed IPv6 address, if the network does not tell it", kinds: onlyVM, read: text, initial: true},
	{key: "reserve", field: "reserved_ip", hint: "current, or 192.168.122.20: the address that its network always gives it", kinds: onlyVM, read: text},
	{key: "firewall", field: "firewall", hint: "on to refuse what comes in, except from the node. By default, on where others can reach the VM", kinds: onlyVM, read: toggle},
	{key: "open", field: "open", hint: "22,53/udp,8000-8010, the ports that the firewall lets in", kinds: onlyVM, list: true, read: commas, drop: same},
	{key: "mac", field: "mac", hint: "52:54:00:12:34:56", kinds: onlyVM, read: text, initial: true},
	{key: "nic", field: "nic_model", hint: "virtio or e1000e", kinds: onlyVM, read: text},
	{key: "mtu", field: "mtu", hint: "1500", kinds: onlyVM, read: whole},
	{key: "rate", field: "rate", hint: "100, in Mbit/s", kinds: onlyVM, read: whole},
	{key: "tz", field: "timezone", hint: "Europe/Paris", kinds: onlyVM, read: text, initial: true},
	{key: "pkgs", field: "packages", hint: "git,htop, installed on first boot", kinds: onlyVM, list: true, read: commas, initial: true},
	{key: "sshpw", field: "ssh_password", hint: "off to refuse the password over SSH", kinds: onlyVM, read: toggle, initial: true},
	{key: "upgrade", field: "upgrade", hint: "off to keep the packages of the image", kinds: onlyVM, read: toggle, initial: true},
	{key: "ci", field: "cloud_config", hint: "@cloud-init.yaml, more settings for the first boot", kinds: onlyVM, read: readCloudConfig, initial: true},
	{key: "fw", field: "firmware", hint: "uefi or bios", kinds: onlyVM, read: text, initial: true},
	{key: "boot", field: "boot", hint: "disk, cdrom or network", kinds: onlyVM, read: text},
	{key: "machine", field: "machine", hint: "q35 or i440fx", kinds: onlyVM, read: text, initial: true},
	{key: "autostart", field: "autostart", hint: "off to leave it stopped when the node starts", kinds: onlyVM, read: toggle},
	{key: "secure", field: "secure_boot", hint: "on for Secure Boot", kinds: onlyVM, read: toggle, initial: true},
	{key: "tpm", field: "tpm", hint: "on for a TPM 2.0", kinds: onlyVM, read: toggle},
	{key: "video", field: "video", hint: "virtio, std or none", kinds: onlyVM, read: text},
	{key: "pci", field: "pci", hint: "0000:01:00.0, a card of the node", kinds: onlyVM, list: true, read: commas, drop: same},
	{key: "usb", field: "usb", hint: "1a86:55d4, a device of the node", kinds: onlyVM, list: true, read: commas, drop: same},
	{key: "vnc", field: "vnc", hint: "off for no screen", kinds: onlyVM, read: toggle},
	{key: "serial", field: "serial", hint: "off for no serial console", kinds: onlyVM, read: toggle},
	{key: "agent", field: "agent", hint: "off to do without the agent of QEMU", kinds: onlyVM, read: toggle},
	{key: "crash", field: "on_crash", hint: "restart, stop or dump", kinds: onlyVM, read: text},
	{key: "watchdog", field: "watchdog", hint: "on to restart it when it no longer answers", kinds: onlyVM, read: toggle},
	{key: "runner", field: "runner", hint: "on to let VirtualFleet run scripts in it as root", kinds: onlyVM, read: toggle, initial: true},

	{key: "pull", field: "pull", hint: "missing, always or never", kinds: onlyContainer, read: text},
	{key: "share", field: "share_network", hint: "the container whose network it uses, such as a VPN", kinds: onlyContainer, read: text},
	{key: "swap", field: "swap", hint: "512M on top of its memory, or 0", kinds: onlyContainer, read: bytesOf},
	{key: "pids", field: "pids", hint: "200, the processes it may have", kinds: onlyContainer, read: whole},
	{key: "shm", field: "shared_memory", hint: "256M, the size of /dev/shm", kinds: onlyContainer, read: bytesOf},
	{key: "logs", field: "log_size", hint: "10Mx3: three files of 10M, or unlimited", kinds: onlyContainer, set: setLogs},
	{key: "cmd", field: "command", hint: "\"npm start\", instead of the command of the image", kinds: onlyContainer, read: readCommand},
	{key: "entry", field: "entrypoint", hint: "instead of the entrypoint of the image", kinds: onlyContainer, read: readCommand},
	{key: "dir", field: "directory", hint: "/app", kinds: onlyContainer, read: text},
	{key: "init", field: "init", hint: "on for a small init that ends lost processes", kinds: onlyContainer, read: toggle},
	{key: "ro", field: "read_only", hint: "on to only write to the volumes", kinds: onlyContainer, read: toggle},
	{key: "export", field: "backup_export", hint: "postgresql, mariadb, or a command whose output each backup keeps; none for no export", kinds: onlyContainer, read: text},
	{key: "exporttime", field: "backup_export_timeout", hint: "3600, the seconds before the export is given up", kinds: onlyContainer, read: inSeconds},
	{key: "hc", field: "health_check", hint: "\"curl -f http://localhost\", or none", kinds: onlyContainer, set: nested("health_check", "command", text)},
	{key: "hci", field: "health_check", hint: "30, the seconds between two checks", kinds: onlyContainer, set: nested("health_check", "interval", inSeconds)},
	{key: "hcr", field: "health_check", hint: "3, the failures before it is unhealthy", kinds: onlyContainer, set: nested("health_check", "retries", whole)},
	{key: "caps", field: "capabilities", hint: "NET_ADMIN,SYS_TIME", kinds: onlyContainer, list: true, read: commas, drop: same},
	{key: "dev", field: "devices", hint: "/dev/ttyUSB0", kinds: onlyContainer, list: true, read: commas, drop: same},
	{key: "gpu", field: "gpu", hint: "dri or nvidia", kinds: onlyContainer, read: text},
	{key: "noesc", field: "no_new_privileges", hint: "off to let its programs gain rights", kinds: onlyContainer, read: toggle},
	{key: "priv", field: "privileged", hint: "on for every right on the node", kinds: onlyContainer, read: toggle},
}

func (p param) suits(kind apiv1.InstanceType) bool {
	return len(p.kinds) == 0 || kind == "" || slices.Contains(p.kinds, kind)
}

func findParam(kind apiv1.InstanceType, key string) (param, error) {
	i := slices.IndexFunc(params, func(p param) bool { return p.key == key && p.suits(kind) })
	if i < 0 {
		return param{}, fmt.Errorf("unknown parameter %q for %s: use %s", key, cmp.Or(string(kind), "an instance"), strings.Join(paramKeys(kind), ", "))
	}
	return params[i], nil
}

// put adds what was typed to the settings.
func (p param) put(to fields, value string) error {
	if p.set != nil {
		return p.set(to, value)
	}
	v, err := p.read(value)
	if err != nil {
		return err
	}
	if !p.list {
		to[p.field] = v
		return nil
	}
	before, _ := to[p.field].([]any)
	to[p.field] = append(before, items(v)...)
	return nil
}

func items(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{v}
}

// applyParams reads every "key=value" of a creation.
func applyParams(req *apiv1.InstanceCreate, args []string) error {
	seen, to := map[string]bool{}, fields{}
	env, secrets, paths, values := map[string]any{}, map[string]any{}, map[string]any{}, map[string]any{}
	var files []string
	attached := slices.Contains(args, "source=disk") // its main disk exists already
	for _, arg := range args {
		key, value, ok := strings.Cut(arg, "=")
		if !ok {
			return fmt.Errorf("unexpected argument %q: parameters look like key=value", arg)
		}
		again := seen[key]
		seen[key] = true
		if name, isEnv := strings.CutPrefix(key, envPrefix); isEnv && req.Type == apiv1.TypeContainer {
			if again {
				return fmt.Errorf("%s is given twice", key)
			}
			env[name] = value
			continue
		}
		if key == envFileKey && req.Type == apiv1.TypeContainer {
			files = append(files, value)
			continue
		}
		if name, ok := strings.CutPrefix(key, envSecretPrefix); ok && req.Type == apiv1.TypeContainer {
			if again || value == "" {
				return fmt.Errorf("%s: give the name of one secret", key)
			}
			secrets[name] = value
			continue
		}
		if name, ok := strings.CutPrefix(key, fileSecretPrefix); ok && req.Type == apiv1.TypeContainer {
			if _, twice := paths[secretFile(name)]; twice || name == "" || value == "" {
				return fmt.Errorf("%s: give the name of one secret", key)
			}
			paths[secretFile(name)] = value
			continue
		}
		if name, ok, err := scriptValue(key, &value); ok && req.Type == apiv1.TypeVM {
			if err != nil {
				return err
			}
			if _, twice := values[name]; twice {
				return fmt.Errorf("the value %s is given twice", name)
			}
			values[name] = value
			continue
		}
		p, err := findParam(req.Type, key)
		if err != nil {
			return err
		}
		if value == "" {
			return fmt.Errorf("%s has no value", key)
		}
		if again && !p.list && key != "disk" && key != "network" {
			return fmt.Errorf("%s is given twice", key)
		}
		if key == "disk" && attached {
			p = param{key: key, field: "disks", list: true, read: readDisk}
		}
		if err := p.put(to, value); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}
	if err := readVariables(env, files); err != nil {
		return err
	}
	for name := range secrets { // it wins over the example of a file
		if _, typed := env[name]; typed && !seen[envPrefix+name] {
			delete(env, name)
		}
	}
	if len(env) > 0 {
		to["env"] = env
	}
	if len(secrets) > 0 {
		to["env_secrets"] = secrets
	}
	if len(paths) > 0 {
		to["file_secrets"] = paths
	}
	if len(values) > 0 {
		to["values"] = values
	}
	data, err := json.Marshal(to)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, req)
}

// readVariables adds the variables of files to the ones that were typed, which win. So
// does the last file.
func readVariables(env map[string]any, files []string) error {
	typed := maps.Clone(env)
	for _, file := range files {
		if file == "" {
			return errors.New(envFileKey + ": give the name of a file")
		}
		data, err := readOwn(file)
		if err != nil {
			return fmt.Errorf("%s: %w", envFileKey, err)
		}
		entries, problems := envfile.Parse(string(data))
		if len(problems) > 0 {
			return fmt.Errorf("%s: %s: %w", envFileKey, file, problems[0])
		}
		if len(entries) == 0 {
			return fmt.Errorf("%s: %s has no variable", envFileKey, file)
		}
		for _, e := range entries {
			env[e.Name] = e.Value
		}
	}
	maps.Copy(env, typed)
	return nil
}

// scriptValue reads value.NAME=VALUE, or value-file.NAME=FILE for a secret, which the
// history of the shell must not keep.
func scriptValue(key string, value *string) (name string, ok bool, err error) {
	if name, ok = strings.CutPrefix(key, valuePrefix); ok {
		return name, true, nil
	}
	if name, ok = strings.CutPrefix(key, valueFilePrefix); ok {
		*value, err = readSecret(*value)
	}
	return name, ok, err
}

func paramKeys(kind apiv1.InstanceType) []string {
	var out []string
	for _, p := range params {
		if p.suits(kind) {
			out = append(out, p.key)
		}
	}
	if kind != apiv1.TypeVM {
		out = append(out, envPrefix+"NAME", envFileKey, envSecretPrefix+"NAME")
	} else {
		out = append(out, valuePrefix+"NAME", valueFilePrefix+"NAME")
	}
	return out
}

// setNetwork takes the main network first, then the others.
func setNetwork(to fields, value string) error {
	if _, main := to["network"]; !main {
		to["network"] = value
		return nil
	}
	cards, _ := to["nics"].([]any)
	to["nics"] = append(cards, value)
	return nil
}

// setDisk takes the size of the main disk first, then the other disks.
func setDisk(to fields, value string) error {
	if _, main := to["disk"]; !main {
		n, err := units.ParseSize(value)
		to["disk"] = n
		return err
	}
	d, err := readDisk(value)
	if err != nil {
		return err
	}
	others, _ := to["disks"].([]any)
	to["disks"] = append(others, d)
	return nil
}

// readDisk reads [NAME:]SIZE[:POOL].
func readDisk(value string) (any, error) {
	parts := strings.Split(value, ":")
	out := fields{}
	n, err := units.ParseSize(parts[0])
	if err != nil && len(parts) > 1 {
		out["name"], parts = parts[0], parts[1:]
		n, err = units.ParseSize(parts[0])
	}
	if err != nil || len(parts) > 2 {
		return nil, fmt.Errorf("invalid disk %q: use 50G, 50G:POOL or NAME:50G:POOL", value)
	}
	out["size"] = n
	if len(parts) == 2 {
		out["pool"] = parts[1]
	}
	return map[string]any(out), nil
}

// setLogs reads 10Mx3.
func setLogs(to fields, value string) error {
	if value == "" {
		to["log_size"], to["log_files"] = nil, nil
		return nil
	}
	if value == "unlimited" {
		to["log_size"], to["log_files"] = 0, 1
		return nil
	}
	each, files, several := strings.Cut(value, "x")
	n, err := units.ParseSize(each)
	count := 1
	if err == nil && several {
		count, err = strconv.Atoi(files)
	}
	if err != nil {
		return errors.New("use a size and a number of files, such as 10Mx3")
	}
	to["log_size"], to["log_files"] = n, count
	return nil
}

// readCommand cuts a command into words, as a shell does with its quotes.
func readCommand(value string) (any, error) {
	var out []any
	var word strings.Builder
	quote, inside := rune(0), false
	for _, c := range value {
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '"' || c == '\''):
			quote, inside = c, true
		case quote == 0 && (c == ' ' || c == '\t'):
			if inside {
				out = append(out, word.String())
			}
			word.Reset()
			inside = false
		default:
			word.WriteRune(c)
			inside = true
		}
	}
	if quote != 0 {
		return nil, errors.New("a quote is not closed")
	}
	if inside {
		out = append(out, word.String())
	}
	return out, nil
}

// readPort reads [[address:]host:]container[/protocol], like Docker.
func readPort(value string) (any, error) {
	invalid := fmt.Errorf("invalid port %q: use host:container, such as 8080:80", value)
	number := func(s string) (int, error) {
		n, err := strconv.ParseUint(s, 10, 16)
		if err != nil || n == 0 {
			return 0, invalid
		}
		return int(n), nil
	}
	rest, protocol, _ := strings.Cut(value, "/")
	out := map[string]any{"protocol": cmp.Or(protocol, "tcp")}
	host, container := "", rest
	if i := strings.LastIndexByte(rest, ':'); i >= 0 {
		host, container = rest[:i], rest[i+1:]
		if i := strings.LastIndexByte(host, ':'); i >= 0 {
			address := strings.Trim(host[:i], "[]")
			if address == "" {
				return nil, invalid
			}
			out["host_ip"], host = address, host[i+1:]
		}
		n, err := number(host)
		if err != nil {
			return nil, err
		}
		out["host"] = n
	}
	n, err := number(container)
	if err != nil {
		return nil, err
	}
	out["container"] = n
	return out, nil
}

// samePort recognizes a port by the one of the instance, and by the one of the
// node when it is given.
func samePort(item any, value string) bool {
	port, _ := item.(map[string]any)
	wanted, err := readPort(value)
	if err != nil {
		return false
	}
	for name, v := range wanted.(map[string]any) {
		if fmt.Sprint(port[name]) != fmt.Sprint(v) {
			return false
		}
	}
	return true
}

// readVolume reads source:target[:ro].
func readVolume(value string) (any, error) {
	parts := strings.Split(value, ":")
	readOnly := len(parts) == 3 && parts[2] == "ro"
	if len(parts) != 2 && !readOnly || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("invalid volume %q: use source:target or source:target:ro", value)
	}
	out := map[string]any{"source": parts[0], "target": parts[1]}
	if readOnly {
		out["read_only"] = true
	}
	return out, nil
}

// sameVolume recognizes a volume by its name, its path or both.
func sameVolume(item any, value string) bool {
	volume, _ := item.(map[string]any)
	source, target := volume["source"], volume["target"]
	return value == source || value == target || value == fmt.Sprintf("%s:%s", source, target)
}

// sameKey recognizes a public key by its comment, itself or its file.
func sameKey(item any, value string) bool {
	key, _ := item.(string)
	same := func(other string) bool { // whatever the comment
		a, b := strings.Fields(key), strings.Fields(other)
		return len(a) > 1 && len(b) > 1 && a[0] == b[0] && a[1] == b[1]
	}
	if parts := strings.SplitN(key, " ", 3); len(parts) == 3 && strings.TrimSpace(parts[2]) == value || same(value) {
		return true
	}
	read, err := readSSHKeys(value)
	return err == nil && slices.ContainsFunc(items(read), func(v any) bool { text, _ := v.(string); return same(text) })
}

// readPassword reads a file, since a password typed in a command stays in the
// history and shows in the list of processes.
func readPassword(value string) (any, error) { return readSecret(value) }

// readSecret takes the path of a file: a secret among the arguments shows in the
// list of the processes, and in the history of the shell.
func readSecret(value string) (string, error) {
	data, err := readOwn(value)
	if err != nil {
		return "", err
	}
	password := strings.TrimRight(string(data), "\r\n")
	if password == "" {
		return "", fmt.Errorf("%s is empty", value)
	}
	return password, nil
}

// readCloudConfig takes the path of a file, after an @ or not.
func readCloudConfig(value string) (any, error) {
	data, err := readOwn(strings.TrimPrefix(value, "@"))
	return string(data), err
}

func readOwn(file string) ([]byte, error) {
	if rest, ok := strings.CutPrefix(file, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		file = filepath.Join(home, rest)
	}
	return os.ReadFile(file) //nolint:gosec // the user names their own file
}

// readSSHKeys takes a public key, or reads it here: the file is on this machine,
// not on the server.
func readSSHKeys(value string) (any, error) {
	if strings.Contains(value, " ") {
		return value, nil
	}
	data, err := readOwn(value)
	if err != nil {
		return nil, err
	}
	// Never send a private key, even to our own server.
	if strings.Contains(string(data), "PRIVATE KEY") {
		return nil, fmt.Errorf("%s is a private key: give the public one, usually %s.pub", value, value)
	}
	var out []any
	for line := range strings.Lines(string(data)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s holds no key", value)
	}
	return out, nil
}

package libvirt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	golibvirt "github.com/digitalocean/go-libvirt"
	"github.com/kdomanski/iso9660"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const testID = "0b5c8e6e-6f0f-4c1e-9d55-0d8f5f2a7c11"

func target() instance.Managed { return instance.NewManaged(instance.VM, testID, "web", "lab") }

// somewhere is where the disks of a test are.
func somewhere() layout {
	return layout{main: placed{path: "/d", format: "qcow2"}, seed: "/s", extra: map[string]placed{
		"disk2": {path: "/p/virtualfleet-web-" + testID + "-disk2.qcow2", format: "qcow2"},
		"data":  {path: "/dev/vg/virtualfleet-web-" + testID + "-data", format: "raw", block: true},
	}}
}

func newXML(t *testing.T, spec instance.Spec) string {
	t.Helper()
	text, err := newDomain(target(), spec, somewhere(), "svm").Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestCopyOfATrialHasNoNetwork(t *testing.T) {
	for _, alone := range []bool{false, true} {
		text, err := loadedDomain(target(), driver.Loading{After: instance.Spec{Image: "debian-13"}, Alone: alone}, somewhere(), "svm").Marshal()
		if err != nil || strings.Contains(text, "<interface") == alone {
			t.Errorf("alone %v: %v\n%s", alone, err, text)
		}
	}
}

func TestDomainCarriesTheMarker(t *testing.T) {
	spec := instance.Spec{Image: `debian-13"/><evil/>`, VCPU: 2, Memory: 1 << 30}
	text := newXML(t, spec)
	var domain libvirtxml.Domain
	if err := domain.Unmarshal(text); err != nil {
		t.Fatal(err)
	}
	found := readMarker(&domain)
	if found == nil || found.ID != testID || found.Group != "lab" || found.Image != spec.Image {
		t.Errorf("marker = %+v", found)
	}
	if domain.UUID != testID || memoryBytes(domain.Memory) != 1<<30 || domain.VCPU.Value != 2 {
		t.Errorf("domain = %s", text)
	}
	if domain.Devices.Interfaces[0].Source.Network.Network != "default" {
		t.Error("the VM is not on the NAT network")
	}
}

func TestMarkerOfOthers(t *testing.T) {
	const ours = `<a:instance xmlns:a="urn:virtualfleet:metadata:1" id="x" group="g"/>`
	for text, want := range map[string]bool{
		ours: true,
		`<libosinfo:libosinfo xmlns:libosinfo="http://libosinfo.org/x"><libosinfo:os id="y"/></libosinfo:libosinfo>` + ours: true,
		`<cockpit xmlns="urn:cockpit">` + ours + `</cockpit>`:                                                               false, // nested in someone else's
		`<a:instance xmlns:a="urn:other" id="x"/>`:                                                                          false,
		`<a:instance xmlns:a="urn:virtualfleet:metadata:1"/>`:                                                               false,
		`<a:instance xmlns:a="urn:virtualfleet:metadata:1" id="x"`:                                                          false,
		``: false,
	} {
		got := readMarker(&libvirtxml.Domain{Metadata: &libvirtxml.DomainMetadata{XML: text}})
		if (got != nil) != want {
			t.Errorf("readMarker(%s) = %+v", text, got)
		}
	}
	if readMarker(&libvirtxml.Domain{}) != nil {
		t.Error("a domain without metadata has a marker")
	}
}

// readSeed gives what cloud-init will read.
func readSeed(t *testing.T, spec instance.Spec) (config map[string]any, meta string) {
	t.Helper()
	config, files := readSeedFiles(t, spec, false)
	return config, files["meta-data"]
}

func readSeedFiles(t *testing.T, spec instance.Spec, copied bool) (config map[string]any, files map[string]string) {
	t.Helper()
	data, err := seedISO(target(), spec, copied, func(network string) bool { return network == "six" })
	if err != nil {
		t.Fatal(err)
	}
	image, err := iso9660.OpenImage(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if label, err := image.Label(); err != nil || label != "cidata" {
		t.Errorf("label = %q %v", label, err)
	}
	root, err := image.RootDir()
	if err != nil {
		t.Fatal(err)
	}
	children, err := root.GetChildren()
	if err != nil {
		t.Fatal(err)
	}
	files = map[string]string{}
	for _, c := range children {
		content, err := io.ReadAll(c.Reader())
		if err != nil {
			t.Fatal(err)
		}
		files[c.Name()] = string(content)
	}
	text, ok := strings.CutPrefix(files["user-data"], "#cloud-config\n")
	if err := json.Unmarshal([]byte(text), &config); err != nil || !ok {
		t.Fatalf("user-data = %q %v", files["user-data"], err)
	}
	return config, files
}

func TestSeed(t *testing.T) {
	const key, hash = "ssh-ed25519 AAAA me: \"x\"", "$2a$10$abc"
	for _, user := range []string{"", "lab"} {
		for _, password := range []string{"", hash} {
			config, meta := readSeed(t, instance.Spec{User: user, SSHKeys: []string{key}, PasswordHash: password})
			if !strings.Contains(meta, testID) {
				t.Errorf("meta-data = %s", meta)
			}
			account, field := config, "password" // the account of the image
			if user != "" {
				account, field = config["users"].([]any)[0].(map[string]any), "passwd"
				if account["name"] != user || account["lock_passwd"] != (password == "") {
					t.Errorf("account = %v", account)
				}
			}
			if keys := account["ssh_authorized_keys"].([]any); len(keys) != 1 || keys[0] != key {
				t.Errorf("keys = %v", keys)
			}
			if got, _ := account[field].(string); got != password || config["ssh_pwauth"] != (password != "") {
				t.Errorf("user %q, password %q: %v", user, password, config)
			}
		}
	}
}

func qcow2(size, backing uint64) []byte {
	header := make([]byte, 104)
	copy(header, "QFI\xfb")
	header[7] = 3
	binary.BigEndian.PutUint64(header[8:], backing)
	binary.BigEndian.PutUint64(header[24:], size)
	return header
}

func TestVirtualSize(t *testing.T) {
	if size, err := virtualSize(bytes.NewReader(qcow2(3<<30, 0))); err != nil || size != 3<<30 {
		t.Errorf("virtualSize() = %d %v", size, err)
	}
	external := qcow2(1, 0)
	external[79] = 1 << 2
	// The other file could be /etc/shadow.
	for _, bad := range [][]byte{nil, make([]byte, 104), qcow2(1, 4096), external} {
		if _, err := virtualSize(bytes.NewReader(bad)); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestDownloadChecksTheImage(t *testing.T) {
	image := qcow2(1<<30, 0)
	good := fmt.Sprintf("%x", sha512.Sum512(image))
	sums := "00  other.qcow2\n" + good + "  debian.qcow2\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/SHA512SUMS":
			_, _ = io.WriteString(w, sums)
		case "/debian.qcow2":
			_, _ = w.Write(image)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	src := source{url: server.URL + "/debian.qcow2", sums: "SHA512SUMS", newHash: sha512.New}
	client, dir := newHTTPClient(), t.TempDir()

	sum, err := src.checksum(t.Context(), client)
	if err != nil || sum != good {
		t.Fatalf("checksum() = %s %v", sum, err)
	}
	file, err := src.download(t.Context(), client, dir, sum)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); !bytes.Equal(got, image) {
		t.Error("the file differs from the image")
	}
	_ = os.Remove(file)

	if _, err := src.download(t.Context(), client, dir, strings.Repeat("0", 128)); err == nil {
		t.Error("a wrong checksum was accepted")
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := src.download(canceled, client, dir, sum); err == nil {
		t.Error("a canceled download succeeded")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("files left behind: %v", left)
	}
	for _, bad := range []string{"", "zz  debian.qcow2\n", "abcd  debian.qcow2\n"} {
		sums = bad
		if _, err := src.checksum(t.Context(), client); err == nil {
			t.Errorf("checksums %q accepted", bad)
		}
	}
	src.url = server.URL + "/missing/x"
	if _, err := src.checksum(t.Context(), client); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("missing checksums: %v", err)
	}
}

func TestChecksumStyles(t *testing.T) {
	image := []byte("image")
	sum := fmt.Sprintf("%x", sha256.Sum256(image))
	var sums string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, sums) }))
	defer server.Close()
	src := source{url: server.URL + "/a.qcow2", sums: "S", newHash: sha256.New}
	for _, text := range []string{
		sum + " *a.qcow2\n",
		"-----BEGIN PGP SIGNED MESSAGE-----\nHash: SHA256\n\n# a.qcow2: 5 bytes\nSHA256 (b.qcow2) = 00\nSHA256 (a.qcow2) = " + sum + "\n",
	} {
		sums = text
		if got, err := src.checksum(t.Context(), http.DefaultClient); err != nil || got != sum {
			t.Errorf("checksum in %q = %q %v", text, got, err)
		}
	}
}

func TestCatalog(t *testing.T) {
	d := New(t.TempDir())
	for query, want := range map[string]int{"": len(images), "UBU 24": 1, "linux": 4, "debian": 2, "windows": 0} {
		if list, err := d.Images(t.Context(), query); err != nil || len(list) != want {
			t.Errorf("Images(%q) = %+v %v", query, list, err)
		}
	}
	seen := map[string]bool{}
	for _, i := range images {
		if seen[i.name] || i.user == "" || !strings.HasPrefix(i.url, "https://") || i.sums == "" {
			t.Errorf("%+v", i)
		}
		seen[i.name] = true
	}
}

func TestOwnImages(t *testing.T) {
	const address = "https://files.lan/me/my%20vm.qcow2?v=2"
	sum := strings.Repeat("aB", 32)
	src, key, err := lookupImage(address)
	if err != nil || src.url != address || src.sum != "" || !strings.HasPrefix(key, "own-") {
		t.Errorf("lookupImage() = %+v %q %v", src, key, err)
	}
	for _, good := range []string{address + "#sha256=" + sum, "http://nas.lan/a.qcow2#sha512=" + sum + sum} {
		if src, _, err := lookupImage(good); err != nil || !strings.HasPrefix(src.sum, strings.ToLower(sum)) {
			t.Errorf("%s: %+v %v", good, src, err)
		}
	}
	for _, bad := range []string{
		"http://nas.lan/a.qcow2", "file:///etc/shadow", "ftp://a/b", "https://", "https://host", "https://me:secret@host/a.qcow2",
		address + "#sha256=12", address + "#md5=" + sum, address + "#x", "://a",
	} {
		if _, _, err := lookupImage(bad); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%s: %v", bad, err)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("the password is repeated: %v", err)
		}
	}
}

// Without a checksum, the headers tell when the image has changed.
func TestVersionOfAnOwnImage(t *testing.T) {
	tag, image := `"1"`, qcow2(1<<30, 0)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "http://127.0.0.1:1/a", http.StatusFound)
			return
		}
		w.Header().Set("Etag", tag)
		_, _ = w.Write(image)
	}))
	defer server.Close()
	client := newHTTPClient()
	client.Transport = server.Client().Transport
	src := source{url: server.URL + "/a"}
	first, sum, err := src.version(t.Context(), client)
	if err != nil || sum != "" || len(first) < checksumChars {
		t.Fatalf("version() = %q %q %v", first, sum, err)
	}
	if again, _, _ := src.version(t.Context(), client); again != first {
		t.Error("the same image would be downloaded twice")
	}
	tag = `"2"`
	if changed, _, _ := src.version(t.Context(), client); changed == first {
		t.Error("a new image would never be downloaded")
	}
	if _, err := src.download(t.Context(), client, t.TempDir(), sum); err != nil {
		t.Error(err)
	}
	src.url = server.URL + "/moved"
	if _, _, err := src.version(t.Context(), client); err == nil || !strings.Contains(err.Error(), "without https") {
		t.Errorf("a redirection to http gives %v", err)
	}
}

func TestSubnetOf(t *testing.T) {
	for want, ip := range map[string]libvirtxml.NetworkIP{
		"192.168.122.0/24": {Address: "192.168.122.1", Netmask: "255.255.255.0"},
		"10.0.0.0/20":      {Address: "10.0.0.1", Prefix: 20},
		"fd00::/64":        {Address: "fd00::1", Prefix: 64, Family: "ipv6"},
	} {
		if got, ok := subnetOf(ip); !ok || got != want {
			t.Errorf("subnetOf(%+v) = %s %t", ip, got, ok)
		}
	}
	if _, ok := subnetOf(libvirtxml.NetworkIP{}); ok {
		t.Error("an empty address has a subnet")
	}
}

func TestMemoryBytes(t *testing.T) {
	for _, tt := range []struct {
		value uint
		unit  string
		want  int64
	}{{1024, "", 1 << 20}, {1024, "KiB", 1 << 20}, {1, "MiB", 1 << 20}, {1, "G", 1 << 30}, {5, "b", 5}, {1, "MB", 1e6}} {
		if got := memoryBytes(&libvirtxml.DomainMemory{Value: tt.value, Unit: tt.unit}); got != tt.want {
			t.Errorf("%d %s = %d, want %d", tt.value, tt.unit, got, tt.want)
		}
	}
	if memoryBytes(nil) != 0 {
		t.Error("no memory is not 0")
	}
}

func TestErrorsHaveCodes(t *testing.T) {
	d := New(t.TempDir(), "/nonexistent")
	if _, err := d.List(t.Context()); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("List() = %v", err)
	}
	if s := d.Status(t.Context()); s.Available || s.Error == "" {
		t.Errorf("Status() = %+v", s)
	}
	if err := d.Start(t.Context(), instance.Managed{}); err == nil {
		t.Error("a zero Managed was accepted")
	}
	if _, err := d.Owned(t.Context(), instance.Managed{}); instance.CodeOf(err) != instance.CodeReadOnly {
		t.Errorf("Owned() = %v", err)
	}
	if _, _, err := lookupImage("windows"); instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "debian-13") {
		t.Errorf("lookupImage() = %v", err)
	}
}

func parse(t *testing.T, text string) *libvirtxml.Domain {
	t.Helper()
	domain := &libvirtxml.Domain{}
	if err := domain.Unmarshal(text); err != nil {
		t.Fatal(err)
	}
	return domain
}

func TestAdvancedSettings(t *testing.T) {
	text := newXML(t, instance.Spec{
		VCPU: 4, Memory: 2 << 30, CPUSet: "0-1", CPUTopology: "threads", CPUModel: "x86-64-v3", CPULimit: 50, CPUPriority: "high", Nested: true,
		HugePages: true, Balloon: new(false), Firmware: "uefi", SecureBoot: true, TPM: true, OnCrash: "stop", OS: "windows",
		DiskBus: "scsi", DiskCache: "writeback", DiskIOPS: 500, Discard: new(false),
		Disks:   []*instance.Disk{{Name: "disk2", Size: 1}, {Name: "data", Size: 2}},
		Network: "lan", NICs: []string{"other"}, MAC: "52:54:00:aa:bb:cc", NICModel: "e1000e", MTU: 1400, Rate: 100,
		VNC: new(false), Serial: new(false), Agent: new(false), Video: "none", Watchdog: true, PCI: []string{"0000:01:00.1"}, USB: []string{"1a86:55d4"},
	})
	for _, want := range []string{
		`cpuset="0-1"`, `cores="2" threads="2"`, `<feature policy="require" name="avx2">`, `<feature policy="require" name="svm">`,
		`<quota>50000</quota>`, `<shares>400</shares>`, `<hugepages>`, `<memballoon model="none">`, `firmware="efi"`, `secure="yes"`,
		`<feature enabled="yes" name="secure-boot">`, `<backend type="emulator" version="2.0">`, `<on_crash>destroy</on_crash>`, `<hyperv>`,
		`cache="writeback"`, `<total_iops_sec>500</total_iops_sec>`, `discard="ignore"`, `model="virtio-scsi"`,
		`<source dev="/dev/vg/virtualfleet-web-` + testID + `-data">`, `<serial>data</serial>`,
		`<source network="lan">`, `<source network="other">`, `<mac address="52:54:00:aa:bb:cc">`, `<model type="e1000e">`, `<mtu size="1400">`,
		`average="12207"`, `<model type="none">`, `<watchdog model="i6300esb" action="reset">`, `function="0x1"`, `<vendor id="0x1a86">`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %s in\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"<graphics", "<console", "<channel"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("%s in\n%s", unwanted, text)
		}
	}
	targets := map[string]bool{}
	for _, d := range parse(t, text).Devices.Disks {
		if targets[d.Target.Dev] {
			t.Errorf("two disks on %s", d.Target.Dev)
		}
		targets[d.Target.Dev] = true
	}
}

// What someone added to a VM must survive the changes made in VirtualFleet.
func TestAChangeLeavesTheRest(t *testing.T) {
	before := instance.Spec{VCPU: 1, Memory: 1 << 30, Disks: []*instance.Disk{{Name: "disk2", Size: 1}}}
	domain := parse(t, newXML(t, before))
	domain.Devices.Sounds = []libvirtxml.DomainSound{{Model: "ich9"}}
	domain.Devices.Disks = append(domain.Devices.Disks, libvirtxml.DomainDisk{
		Device: "disk", Source: placed{path: "/srv/mine.img"}.source(), Target: &libvirtxml.DomainDiskTarget{Dev: "vdz", Bus: "virtio"},
	})
	domain.Devices.Interfaces[0].FilterRef = &libvirtxml.DomainInterfaceFilterRef{Filter: "clean-traffic"}
	mac := domain.Devices.Interfaces[0].MAC.Address

	after := before
	after.VCPU, after.Memory, after.Disks = 2, 2<<30, []*instance.Disk{{Name: "data", Size: 1}}
	after.DiskIOPS, before.DiskIOPS = 300, 300
	domain.Devices.Interfaces = append(domain.Devices.Interfaces, libvirtxml.DomainInterface{
		MAC: &libvirtxml.DomainInterfaceMAC{Address: macOf(target(), 1)}, Source: networkCard("a"),
	}, libvirtxml.DomainInterface{MAC: &libvirtxml.DomainInterfaceMAC{Address: macOf(target(), 2)}, Source: networkCard("b")})
	before.NICs, after.NICs = []string{"a", "b"}, []string{"b", "c"}
	changes := instance.Compare(instance.VM, before, after)
	configure(domain, target(), after, somewhere(), "svm", func(names ...string) bool { return instance.Touches(changes, names...) })

	if domain.VCPU.Value != 2 || memoryBytes(domain.Memory) != 2<<30 {
		t.Errorf("the settings did not change: %+v %+v", domain.VCPU, domain.Memory)
	}
	var disks []string
	for _, d := range domain.Devices.Disks {
		disks = append(disks, diskSource(d))
	}
	if want := []string{"/d", "/s", "/srv/mine.img", "/dev/vg/virtualfleet-web-" + testID + "-data"}; !slices.Equal(disks, want) {
		t.Errorf("disks = %v, want %v", disks, want)
	}
	if added := domain.Devices.Disks[3]; added.IOTune == nil || added.Driver.Discard != "unmap" {
		t.Errorf("the new disk has not the settings of the others: %+v", added)
	}
	addresses := map[string]bool{}
	for _, i := range domain.Devices.Interfaces {
		addresses[i.MAC.Address] = true
	}
	if len(addresses) != 3 {
		t.Errorf("two cards have the same address: %v", addresses)
	}
	card := domain.Devices.Interfaces[0]
	if len(domain.Devices.Sounds) != 1 || card.FilterRef == nil || card.MAC.Address != mac {
		t.Errorf("something was lost: %+v", card)
	}
	if m := readMarker(domain); m == nil || m.ID != testID {
		t.Errorf("marker = %+v", m)
	}
}

func TestSeedOfAnAdvancedVM(t *testing.T) {
	spec := instance.Spec{
		Hostname: "web.example.org", Timezone: "Europe/Paris", Packages: []string{"git"}, Upgrade: new(true), PasswordHash: "$2a$x", SSHPassword: new(false),
		CloudConfig: "#cloud-config\nruncmd:\n  - echo mine\nfinal_message: hello\n", IP: "10.0.0.5/24", Gateway: "10.0.0.1", DNS: []string{"9.9.9.9"},
		NICs: []string{"other"},
	}
	config, files := readSeedFiles(t, spec, false)
	text, _ := json.Marshal(config)
	for _, want := range []string{`"fqdn":"web.example.org"`, `"hostname":"web"`, `"timezone":"Europe/Paris"`, `"git"`, `"qemu-guest-agent"`, `"package_upgrade":true`, `"ssh_pwauth":false`, `"echo mine"`, `"final_message":"hello"`} {
		if !strings.Contains(string(text), want) {
			t.Errorf("no %s in %s", want, text)
		}
	}
	for _, want := range []string{`"addresses":["10.0.0.5/24"]`, `"via":"10.0.0.1"`, `"9.9.9.9"`, macOf(target(), 1), `"optional":true`} {
		if !strings.Contains(files["network-config"], want) {
			t.Errorf("no %s in %s", want, files["network-config"])
		}
	}
	// A copy must not install everything again, nor run the commands twice.
	config, _ = readSeedFiles(t, spec, true)
	if text, _ := json.Marshal(config); strings.Contains(string(text), "packages") || strings.Contains(string(text), "mine") || !strings.Contains(string(text), "machine-id") {
		t.Errorf("copy = %s", text)
	}
}

func TestVolumesOfAnInstance(t *testing.T) {
	m := target()
	for _, name := range []string{diskName(m, "qcow2"), seedName(m), extraName(m, "data-2", "raw")} {
		if ownerOf(name) != testID {
			t.Errorf("ownerOf(%s) = %q", name, ownerOf(name))
		}
	}
	for _, name := range []string{"debian-13-95353a3ba848.qcow2", testID + ".qcow2", "web-" + testID, "web-" + testID + ".img"} {
		if ownerOf(name) != "" {
			t.Errorf("ownerOf(%s) = %q", name, ownerOf(name))
		}
	}
	for name, want := range map[string]bool{
		"virtualfleet-web-" + testID + ".qcow2": true, "virtualfleet-old-name-" + testID + "-disk2.qcow2": true, "virtualfleet-web-" + testID + "-seed.iso": true,
		appPrefix + "0b5c8e6e-6f0f-4c1e-9d55-0d8f5f2a7c12-data.qcow2": false,
		"virtualfleet-web-" + testID:                                  false, "web.qcow2": false, "virtualfleet-web-0b5c8e6e-6f0f-4c1e-9d55-0d8f5f2a7c12.qcow2": false,
	} {
		if isOwned(m.ID(), name) != want {
			t.Errorf("isOwned(%s) = %v", name, !want)
		}
	}
	if got := extraDisk(m.ID(), "/p/virtualfleet-web-"+testID+"-data.qcow2"); got != "data" {
		t.Errorf("extraDisk() = %q", got)
	}
	for _, ending := range []string{".r0a1b2c3d.qcow2", ".s0a1b2c3d.qcow2", ".1798074585", ".r0a1b2c3d.s0a1b2c3d.qcow2", ".s0a1b2c3d.1798074585", ".raw"} {
		at := "/p/web-" + testID + "-data" + ending
		if got := extraDisk(m.ID(), at); got != "data" || ownerOf(at[3:]) != testID {
			t.Errorf("%s is the disk %q of %s", at, got, ownerOf(at[3:]))
		}
		const next = "01a2a59a-b157-7974-b4f6-141a57d01e35"
		if got := layerPath(at, next); got != "/p/web-"+testID+"-data.s57d01e35.qcow2" {
			t.Errorf("after a snapshot, %s goes on in %s", at, got)
		}
	}
	// One minute apart, these IDs begin alike.
	if a, b := generationOf("01a2a59a-b157-7974-b4f6-141a57d01e35"), generationOf("01a2a59a-c24c-78b1-9ebf-0dad03ee6dd4"); a == b {
		t.Errorf("two restores make the same disk: %s", a)
	}
	if got := extraDisk(m.ID(), "/p/"+appPrefix+"0b5c8e6e-6f0f-4c1e-9d55-0d8f5f2a7c12-data.qcow2"); got != "data" {
		t.Errorf("the disk of an app is %q", got)
	}
	for _, other := range []string{"/p/virtualfleet-web-" + testID + ".qcow2", "/p/virtualfleet-web-" + testID + "-seed.iso", "/srv/data.qcow2"} {
		if got := extraDisk(m.ID(), other); got != "" {
			t.Errorf("extraDisk(%s) = %q", other, got)
		}
	}
}

func networkCard(name string) *libvirtxml.DomainInterfaceSource {
	return &libvirtxml.DomainInterfaceSource{Network: &libvirtxml.DomainInterfaceSourceNetwork{Network: name}}
}

func TestNetworkOfARunningBridge(t *testing.T) {
	raw := `<domain><name>vm</name><devices>
		<interface type='direct'><source network='lan' portid='1' dev='enp1s0' mode='bridge'/></interface>
		<interface type='bridge'><source bridge='br0'/></interface>
		<interface type='network'><source network='default' bridge='virbr0'/></interface></devices></domain>`
	parsed := &libvirtxml.Domain{}
	if err := parsed.Unmarshal(raw); err != nil {
		t.Fatal(err)
	}
	nameNetworks(raw, parsed)
	var got []string
	for _, card := range parsed.Devices.Interfaces {
		got = append(got, interfaceSource(card))
	}
	if want := []string{"lan", "bridge br0", "default"}; !slices.Equal(got, want) {
		t.Errorf("networks = %v, want %v", got, want)
	}
}

// On a card of the node, a VM must say which IPv6 addresses it listens to. A bridge
// lets everything through already.
func TestBridgesLetIPv6In(t *testing.T) {
	for _, on := range []bool{false, true} {
		text, err := networkXML(target(), instance.NetworkSpec{Kind: instance.Bridge, Interface: "eth0", OnBridge: on})
		if err != nil || strings.Contains(text, `trustGuestRxFilters="yes"`) == on {
			t.Errorf("on a bridge = %t: %s %v", on, text, err)
		}
	}
}

func TestNetworksThatHideTheirVMs(t *testing.T) {
	for xml, want := range map[string]bool{
		`<network><name>n</name><forward mode='bridge'><interface dev='eth0'/></forward></network>`: true,
		`<network><name>n</name><forward mode='bridge'/><bridge name='br0'/></network>`:             false,
		`<network><name>n</name><forward mode='nat'/><bridge name='virbr0'/></network>`:             false,
		`<network><name>n</name><bridge name='virbr1'/></network>`:                                  false,
	} {
		var n libvirtxml.Network
		if err := n.Unmarshal(xml); err != nil {
			t.Fatal(err)
		}
		if got := hidden(n); got != want {
			t.Errorf("%s: hidden = %t", xml, got)
		}
	}
}

func TestGuestAgent(t *testing.T) {
	const channel = `<channel type="unix"><target type="virtio" name="org.qemu.guest_agent.0" state="%s"/></channel>`
	for devices, want := range map[string]instance.GuestAgent{
		"":                                   instance.AgentNone,
		fmt.Sprintf(channel, "connected"):    instance.AgentReady,
		fmt.Sprintf(channel, "disconnected"): instance.AgentSilent,
		`<channel type="unix"></channel>`:    instance.AgentNone,
	} {
		d := Domain{State: golibvirt.DomainRunning, XML: parse(t, `<domain><devices>`+devices+`</devices></domain>`)}
		if got := agentOf(d); got != want {
			t.Errorf("%s = %q, want %q", devices, got, want)
		}
	}
	if got := agentOf(Domain{State: golibvirt.DomainShutoff}); got != "" {
		t.Errorf("off = %q", got)
	}
	if accountOf("debian-13@20261201") != "debian" || accountOf("https://example.org/a.qcow2") != "" {
		t.Error("wrong accounts")
	}
}

func TestSeedInBothFamilies(t *testing.T) {
	read := func(spec instance.Spec) map[string]map[string]any {
		_, files := readSeedFiles(t, spec, false)
		var out struct{ Ethernets map[string]map[string]any }
		if err := json.Unmarshal([]byte(files["network-config"]), &out); err != nil {
			t.Fatal(err)
		}
		return out.Ethernets
	}
	cards := read(instance.Spec{Network: "six", NICs: []string{"other"}})
	if cards["card0"]["dhcp6"] != true || cards["card0"]["dhcp4"] != true || cards["card1"]["dhcp6"] != nil {
		t.Errorf("cards = %v", cards)
	}
	six := read(instance.Spec{Network: "six", IP6: "fd00::9/64"})["card0"]
	if six["dhcp4"] != true || six["dhcp6"] != nil || fmt.Sprint(six["addresses"]) != "[fd00::9/64]" || six["routes"] != nil {
		t.Errorf("a fixed IPv6 address took the IPv4 one away: %v", six)
	}
	both := read(instance.Spec{IP: "10.0.0.9/24", Gateway: "10.0.0.1", IP6: "fd00::9/64", Gateway6: "fd00::1"})["card0"]
	if both["dhcp4"] != false || fmt.Sprint(both["addresses"]) != "[10.0.0.9/24 fd00::9/64]" || len(both["routes"].([]any)) != 2 {
		t.Errorf("card = %v", both)
	}
}

func TestNetworkInIPv6(t *testing.T) {
	for six, want := range map[string]string{
		"fd00:1::/64":     `<nat ipv6="yes">`, // hidden behind the node
		"2001:db8:1::/64": "",                 // routed: libvirt does that when nothing is said
	} {
		text, err := networkXML(target(), instance.NetworkSpec{Kind: instance.NAT, Range: "10.84.1.0/24", Range6: six})
		if err != nil || !strings.Contains(text, want) || want == "" && strings.Contains(text, "<nat") {
			t.Errorf("%s: %s %v", six, text, err)
		}
		base := strings.TrimSuffix(six, "/64")
		for _, line := range []string{`address="` + base + `1"`, `prefix="64"`, `start="` + base + `1000"`, `end="` + base + `ffff"`} {
			if !strings.Contains(text, line) {
				t.Errorf("no %s in %s", line, text)
			}
		}
	}
}

func TestAddressesThatTheVMTells(t *testing.T) {
	for _, c := range []struct {
		known, told []string
		want        string
	}{
		{nil, []string{"192.168.1.9", "2001:db8::9", "2001:db8::a"}, "192.168.1.9, 2001:db8::9"},
		{[]string{"10.0.0.9"}, []string{"10.6.6.6", "2001:db8::9"}, "10.0.0.9, 2001:db8::9"}, // what the node knows wins
		{[]string{"10.0.0.9"}, nil, "10.0.0.9"},
		{nil, []string{"2001:db8::9%$(reboot)", "fe80::9", "2001:db8::a"}, "2001:db8::a"}, // a zone may hold a command
		{nil, nil, ""},
	} {
		if got := complete(c.known, c.told); got != c.want {
			t.Errorf("%v and %v give %q, want %q", c.known, c.told, got, c.want)
		}
	}
}

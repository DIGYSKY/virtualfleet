package libvirt

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// What VirtualFleet writes, it must read back: an adopted VM would otherwise change
// with the first setting that someone touches.
func TestSpecOfDomain(t *testing.T) {
	for name, spec := range map[string]instance.Spec{
		"nothing": {VCPU: 1, Memory: 1 << 30},
		"all": {
			VCPU: 4, Memory: 2 << 30, CPUSet: "0-1", CPUTopology: "threads", CPUModel: "x86-64-v3", CPULimit: 50, CPUPriority: "high", Nested: true,
			HugePages: true, Balloon: new(false), Firmware: "uefi", SecureBoot: true, TPM: true, OnCrash: "stop", OS: "windows",
			DiskBus: "scsi", DiskCache: "writeback", DiskIOPS: 500, Discard: new(false), Boot: "network",
			Network: "lan", NICs: []string{"other"}, MAC: "52:54:00:aa:bb:cc", NICModel: "e1000e", MTU: 1400, Rate: 100,
			VNC: new(false), Serial: new(false), Agent: new(false), Video: "none", Watchdog: true, PCI: []string{"0000:01:00.1"}, USB: []string{"1a86:55d4"},
		},
		"others": {
			VCPU: 2, Memory: 1 << 30, CPUTopology: "sockets", CPUModel: "x86-64-v2", CPUPriority: "low", OnCrash: "dump", Machine: "i440fx",
			DiskBus: "sata", DiskCache: "writethrough", Video: "virtio", MAC: "52:54:00:aa:bb:cc", Boot: "cdrom",
		},
	} {
		got := specOf(parse(t, newXML(t, spec)))
		spec.Source, spec.Image = instance.SourceDisk, "/d"
		if spec.MAC == "" {
			got.MAC = "" // chosen by VirtualFleet
		}
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(spec)
		if string(a) != string(b) {
			t.Errorf("%s:\n got %s\nwant %s", name, a, b)
		}
	}
}

func TestSettingsOfARunningVM(t *testing.T) {
	text := newXML(t, instance.Spec{VCPU: 1, Memory: 1 << 30})
	next := parse(t, text)
	running := parse(t, strings.Replace(text, `mode="host-model"`, `mode="custom"`, 1))
	if !sameSettings(running, next) {
		t.Error("a processor that libvirt described looks like a change")
	}
	next.VCPU.Value = 2
	if sameSettings(running, next) {
		t.Error("another number of processors goes unseen")
	}
}

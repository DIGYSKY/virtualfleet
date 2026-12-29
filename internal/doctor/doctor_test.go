package doctor

import (
	"context"
	"errors"
	"os/user"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const debian = "PRETTY_NAME=\"Debian GNU/Linux 13 (trixie)\"\nVERSION_ID=\"13\"\nVERSION_CODENAME=trixie\nID=debian\n"

var options = Options{Account: "virtualfleet", Listen: "0.0.0.0:7443", StateDir: "/var/lib/virtualfleet"}

func files(names ...string) fstest.MapFS {
	out := fstest.MapFS{"etc/os-release": {Data: []byte(debian)}}
	for _, name := range names {
		out[name] = &fstest.MapFile{}
	}
	return out
}

// healthy is a node that has everything.
func healthy() Node {
	return Node{
		Files: files("run/systemd/system/x", "usr/bin/dockerd", "usr/sbin/libvirtd", "usr/bin/qemu-system-x86_64",
			"usr/share/OVMF/x", "dev/kvm", "usr/sbin/nft"),
		Architecture: "amd64", Root: true,
		Run: func(_ context.Context, name string, _ ...string) (string, error) {
			return map[string]string{"systemctl": "active\n"}[name], nil
		},
		Docker:        engine("29.10.2"),
		Libvirt:       engine("12.9.0"),
		CheckBuild:    func(context.Context) error { return nil },
		CheckFirewall: func(context.Context) error { return nil },
		Listener:      func(string, uint16) (string, bool) { return "vfctl", true },
		GroupsOf:      func(string) ([]string, error) { return []string{"virtualfleet", "docker", "libvirt"}, nil },
		FreeSpace:     func(string) (int64, error) { return 20 << 30, nil },
	}
}

func engine(version string) func(context.Context) instance.EngineStatus {
	return func(context.Context) instance.EngineStatus {
		return instance.EngineStatus{Available: true, Version: version}
	}
}

func silent(reason string) func(context.Context) instance.EngineStatus {
	return func(context.Context) instance.EngineStatus { return instance.EngineStatus{Error: reason} }
}

func TestHealthyNode(t *testing.T) {
	list := Run(t.Context(), healthy(), options)
	for _, c := range list {
		if c.Status != OK {
			t.Errorf("%+v", c)
		}
	}
	if len(list) < 10 || Worst(list) != OK {
		t.Errorf("%d checks, worst: %s", len(list), Worst(list))
	}
}

func TestWhatIsMissing(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Node, *Options)
		id     string
		status Status
		says   string // in the detail or in the fixes
	}{
		{"other system", func(n *Node, _ *Options) {
			n.Files.(fstest.MapFS)["etc/os-release"].Data = []byte("ID=fedora\nVERSION_ID=43\nPRETTY_NAME=Fedora\n")
		}, "system", Warning, "tested on Debian 13"},
		{"stopped", func(n *Node, _ *Options) {
			n.Run = func(context.Context, string, ...string) (string, error) { return "failed\n", errors.New("3") }
		}, "service", Problem, "journalctl"},
		{"no engine", func(n *Node, _ *Options) { n.Docker, n.Libvirt = silent("x"), silent("x") }, "engines", Problem, "nothing to manage"},
		{"no Docker", func(n *Node, _ *Options) {
			n.Docker = silent("no such file")
			delete(n.Files.(fstest.MapFS), "usr/bin/dockerd")
		}, "docker", Warning, "vfctl setup"},
		{"Docker stopped", func(n *Node, _ *Options) { n.Docker = silent("no such file") }, "docker", Warning, "systemctl start docker"},
		{"Docker without rights", func(n *Node, _ *Options) { n.Root, n.Docker = false, silent("permission denied") }, "docker", Unknown, "sudo vfctl doctor"},
		{"libvirt without rights", func(n *Node, _ *Options) {
			n.Root, n.Libvirt = false, silent("authentication unavailable: no polkit agent")
		}, "libvirt", Unknown, "sudo vfctl doctor"},
		{"old Docker of Debian", func(n *Node, _ *Options) {
			n.CheckBuild = func(context.Context) error { return errors.New("Docker 26.1.5 is too old") }
			n.Files.(fstest.MapFS)["usr/share/doc/docker.io/x"] = &fstest.MapFile{}
		}, "builds", Warning, "docs.docker.com/engine/install/debian/"},
		{"no libvirt", func(n *Node, _ *Options) {
			n.Libvirt = silent("no such file")
			delete(n.Files.(fstest.MapFS), "usr/sbin/libvirtd")
		}, "libvirt", Warning, "vfctl setup"},
		{"no QEMU", func(n *Node, _ *Options) { delete(n.Files.(fstest.MapFS), "usr/bin/qemu-system-x86_64") }, "qemu", Warning, "vfctl setup"},
		{"no UEFI", func(n *Node, _ *Options) { delete(n.Files.(fstest.MapFS), "usr/share/OVMF/x") }, "uefi", Warning, "bios"},
		{"stopped network", func(n *Node, _ *Options) {
			n.Run = func(_ context.Context, name string, _ ...string) (string, error) {
				return map[string]string{"systemctl": "active", "virsh": "Name:           default\nActive:         no\n"}[name], nil
			}
		}, "network", Warning, "net-start default"},
		{"network that Docker breaks", func(n *Node, _ *Options) {
			n.Files.(fstest.MapFS)["etc/libvirt/network.conf"] = &fstest.MapFile{Data: []byte("# x\nfirewall_backend = \"nftables\"\n")}
		}, "network", Warning, "iptables"},
		{"old libvirt", func(n *Node, _ *Options) { n.Libvirt = engine("9.0.0") }, "snapshots", Warning, "libvirt 10"},
		{"libvirt of Debian 13", func(n *Node, _ *Options) {
			n.Libvirt = engine("11.3.0")
			n.Files.(fstest.MapFS)["sys/module/apparmor/parameters/enabled"] = &fstest.MapFile{Data: []byte("Y\n")}
		}, "snapshots", Warning, "trixie-backports"},
		{"module not loaded", func(n *Node, _ *Options) {
			delete(n.Files.(fstest.MapFS), "dev/kvm")
			n.Files.(fstest.MapFS)["proc/cpuinfo"] = &fstest.MapFile{Data: []byte("flags : fpu svm hypervisor\n")}
		}, "virtualization", Warning, "modprobe kvm_amd"},
		{"not in the BIOS", func(n *Node, _ *Options) { delete(n.Files.(fstest.MapFS), "dev/kvm") }, "virtualization", Warning, "BIOS"},
		{"no nftables", func(n *Node, _ *Options) { delete(n.Files.(fstest.MapFS), "usr/sbin/nft") }, "firewall", Warning, "apt install nftables"},
		{"firewall refused", func(n *Node, _ *Options) {
			n.CheckFirewall = func(context.Context) error { return errors.New("no conntrack") }
		}, "firewall", Warning, "no conntrack"},
		{"missing group", func(n *Node, _ *Options) {
			n.GroupsOf = func(string) ([]string, error) { return []string{"virtualfleet"}, nil }
		}, "rights", Problem, "docker nor libvirt"},
		{"port taken", func(n *Node, _ *Options) {
			n.Listener = func(_ string, p uint16) (string, bool) { return "nginx", p == 7443 }
		}, "interface", Problem, "nginx"},
		{"web port taken", func(n *Node, _ *Options) {
			n.Listener = func(_ string, p uint16) (string, bool) { return "nginx", p == 80 }
		}, "port-80", Warning, "nginx"},
		{"bad address", func(_ *Node, o *Options) { o.Listen = "here" }, "interface", Problem, "here"},
		{"ufw", func(n *Node, _ *Options) {
			n.Files.(fstest.MapFS)["usr/sbin/ufw"] = &fstest.MapFile{}
			n.Run = func(_ context.Context, name string, _ ...string) (string, error) {
				return map[string]string{"systemctl": "active", "ufw": "Status: active\n\n22/tcp  ALLOW  Anywhere\n"}[name], nil
			}
		}, "interface", Warning, "ufw allow"},
		{"full disk", func(n *Node, _ *Options) {
			n.FreeSpace = func(string) (int64, error) { return 1 << 30, nil }
		}, "space", Warning, "1.0 GB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n, o := healthy(), options
			tt.change(&n, &o)
			for _, c := range Run(t.Context(), n, o) {
				if c.ID != tt.id {
					continue
				}
				if c.Status != tt.status || !strings.Contains(c.Detail+strings.Join(c.Fix, "\n"), tt.says) {
					t.Errorf("%+v", c)
				}
				return
			}
			t.Error("no such check")
		})
	}
}

func TestInterfaceOpenInUfwOrLocal(t *testing.T) {
	n := healthy()
	n.Files.(fstest.MapFS)["usr/sbin/ufw"] = &fstest.MapFile{}
	n.Run = func(_ context.Context, name string, _ ...string) (string, error) {
		return map[string]string{"systemctl": "active", "ufw": "Status: active\n7443/tcp  ALLOW  192.168.1.0/24\n"}[name], nil
	}
	if worst := Worst(Run(t.Context(), n, options)); worst != OK {
		t.Error("the open port is seen as closed")
	}
	o := options
	o.Listen = "127.0.0.1:7443"
	for _, c := range Run(t.Context(), n, o) {
		if c.ID == "interface" && !strings.Contains(c.Detail, "this node only") {
			t.Error(c.Detail)
		}
	}
}

func TestNoAccount(t *testing.T) {
	n := healthy()
	n.GroupsOf = func(name string) ([]string, error) { return nil, user.UnknownUserError(name) }
	for _, c := range Run(t.Context(), n, options) {
		if c.ID == "rights" {
			t.Errorf("%+v", c)
		}
	}
}

func TestSupported(t *testing.T) {
	for text, want := range map[string]bool{
		debian: true, "ID=ubuntu\nVERSION_ID=\"24.04\"": true, "ID=ubuntu\nVERSION_ID=\"26.04\"": true,
		"ID=ubuntu\nVERSION_ID=\"25.10\"": false, "ID=debian\nVERSION_ID=\"12\"": false, "": false,
	} {
		if got := ReadSystem(fstest.MapFS{"etc/os-release": {Data: []byte(text)}}).Supported(); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

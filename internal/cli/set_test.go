package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestAdvancedParams(t *testing.T) {
	config := filepath.Join(t.TempDir(), "ci.yaml")
	if err := os.WriteFile(config, []byte("#cloud-config\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for kind, tests := range map[apiv1.InstanceType]map[string]string{
		apiv1.TypeVM: {
			"disk=20G disk=50G disk=1G:fast disk=data:2G:slow": `{"disk":21474836480,"disks":[{"size":53687091200},{"pool":"fast","size":1073741824},{"name":"data","pool":"slow","size":2147483648}]}`,
			"disk=data:5G source=disk":                         `{"disks":[{"name":"data","size":5368709120}],"source":"disk"}`,
			"network=a network=b network=c":                    `{"network":"a","nics":["b","c"]}`,
			"balloon=off nested=on cpulimit=50 stop=1m30s":     `{"balloon":false,"cpu_limit":50,"nested":true,"stop_timeout":90}`,
			"tags=a,b tags=c pkgs=git":                         `{"packages":["git"],"tags":["a","b","c"]}`,
			"ci=@" + config:                                    `{"cloud_config":"#cloud-config\n"}`,
			"inside=ctr,vm":                                    `{"inside":["ctr","vm"]}`,
			"port=2222:22":                                     `{"ports":[{"container":22,"host":2222,"protocol":"tcp"}]}`,
		},
		apiv1.TypeContainer: {
			"logs=10Mx3":            `{"log_files":3,"log_size":10485760}`,
			"logs=unlimited":        `{"log_files":1}`,
			"hci=30 hcr=2 hc=true":  `{"health_check":{"command":"true","interval":30,"retries":2}}`,
			"swap=0 noesc=off":      `{"no_new_privileges":false,"swap":0}`,
			"caps=NET_ADMIN dev=/x": `{"capabilities":["NET_ADMIN"],"devices":["/x"]}`,
		},
	} {
		for args, want := range tests {
			req := apiv1.InstanceCreate{Type: kind}
			if err := applyParams(&req, strings.Fields(args)); err != nil {
				t.Errorf("%s: %v", args, err)
				continue
			}
			var got map[string]any
			data, _ := json.Marshal(req)
			_ = json.Unmarshal(data, &got)
			delete(got, "type")
			delete(got, "name")
			if text, _ := json.Marshal(got); string(text) != want {
				t.Errorf("%s:\n got %s\nwant %s", args, text, want)
			}
		}
	}
	for _, bad := range []string{"balloon=maybe", "disk=1G disk=x", "disk=1G disk=a:b:c:d", "cpulimit=a", "stop=1ms", "ci=/nonexistent", "cap=1"} {
		if err := applyParams(&apiv1.InstanceCreate{Type: apiv1.TypeVM}, strings.Fields(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestReadCommand(t *testing.T) {
	for text, want := range map[string]string{
		`npm start`:           `["npm","start"]`,
		`sh -c "a 'b'  c" ''`: `["sh","-c","a 'b'  c",""]`,
		`  a	b`:               `["a","b"]`,
	} {
		got, err := readCommand(text)
		if data, _ := json.Marshal(got); err != nil || string(data) != want {
			t.Errorf("%s = %s %v", text, data, err)
		}
	}
	if _, err := readCommand(`a "b`); err == nil {
		t.Error("an open quote was accepted")
	}
}

func TestReadChange(t *testing.T) {
	key := filepath.Join(t.TempDir(), "id.pub")
	if err := os.WriteFile(key, []byte("ssh-ed25519 BBBB noa\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var current fields
	if err := json.Unmarshal([]byte(`{
		"ports":[{"host":80,"container":8080,"protocol":"tcp"},{"host":53,"container":53,"protocol":"udp"}],
		"volumes":[{"source":"data","target":"/data"}],"tags":["a"],"disks":[{"name":"data","size":1,"pool":"p"}],"nics":["lan"],
		"ssh_keys":["ssh-ed25519 AAAA camille@home","ssh-ed25519 BBBB"]}`), &current); err != nil {
		t.Fatal(err)
	}
	for kind, tests := range map[apiv1.InstanceType]map[string]string{
		apiv1.TypeContainer: {
			"mem= image=x":            `{"image":"x","memory":null}`,
			"port+=443:8443":          `{"ports":[{"container":8080,"host":80,"protocol":"tcp"},{"container":53,"host":53,"protocol":"udp"},{"container":8443,"host":443,"protocol":"tcp"}]}`,
			"port-=8080 tags+=b":      `{"ports":[{"container":53,"host":53,"protocol":"udp"}],"tags":["a","b"]}`,
			"port=1:1":                `{"ports":[{"container":1,"host":1,"protocol":"tcp"}]}`,
			"volume-=/data port=":     `{"ports":null,"volumes":[]}`,
			"env.A=1 env.B= env.C-=x": `{"env":{"A":"1","B":"","C":null}}`,
			"hc= logs=":               `{"health_check":null,"log_files":null,"log_size":null}`,
			"hci=":                    `{"health_check":{"interval":null}}`,
		},
		apiv1.TypeVM: {
			"disk=30G":                    `{"disk":32212254720}`,
			"disk+=data:2G disk+=1G:fast": `{"disks":[{"name":"data","pool":"p","size":2147483648},{"pool":"fast","size":1073741824}]}`,
			"disk-=data network-=lan":     `{"disks":[],"nics":[]}`,
			"network=x network+=y":        `{"network":"x","nics":["lan","y"]}`,
			"ssh-key-=camille@home":       `{"ssh_keys":["ssh-ed25519 BBBB"]}`,
			"ssh-key-=" + key:             `{"ssh_keys":["ssh-ed25519 AAAA camille@home"]}`,
			"ssh-key=" + key:              `{"ssh_keys":["ssh-ed25519 BBBB noa"]}`,
			"password-file=" + key:        `{"password":"ssh-ed25519 BBBB noa"}`,
		},
	} {
		for args, want := range tests {
			got, err := readChange(kind, current, strings.Fields(args))
			if data, _ := json.Marshal(got); err != nil || string(data) != want {
				t.Errorf("%s:\n got %s %v\nwant %s", args, data, err, want)
			}
		}
		for _, bad := range []string{"tags-=z", "mem+=1G", "nope=1", "mem=1G mem=2G", "vcpu", "disk="} {
			if got, err := readChange(kind, current, strings.Fields(bad)); err == nil {
				t.Errorf("%s accepted: %v", bad, got)
			}
		}
	}
	if _, err := readChange(apiv1.TypeVM, current, []string{"user=me"}); err != nil {
		t.Errorf("the server says why, not the command line: %v", err)
	}
	if _, err := readChange(apiv1.TypeVM, current, []string{"fw=bios"}); err == nil {
		t.Error("the firmware of a VM cannot change")
	}
}

func TestSetCloneAndDrift(t *testing.T) {
	h := newHost(t)
	h.ok("add ctr web image=nginx mem=1G")
	h.ok("add vm vm image=debian-13 mem=1G")

	plan := h.ok("set web image=nginx:2 --dry-run")
	if !strings.Contains(plan, "nginx:2") || !strings.Contains(plan, "web would stop") || h.ctrs.Get("web").Image != "nginx" {
		t.Errorf("plan = %s", plan)
	}
	if code, _, _ := run(t, "n\n", "set", "--socket", h.socket, "web", "image=nginx:2"); code == ExitOK || h.ctrs.Get("web").Image != "nginx" {
		t.Error("the container was recreated without an agreement")
	}
	if out := h.ok("set ctr web image=nginx:2 desc=shop --yes"); !strings.Contains(out, "web changed") || h.ctrs.Get("web").Image != "nginx:2" {
		t.Errorf("set = %s", out)
	}
	if _, _, warned := run(t, "", "set", "--socket", h.socket, "vm", "mem=2G"); !strings.Contains(warned, "vfctl restart vm") {
		t.Errorf("nothing says that the VM must restart: %s", warned)
	}
	h.ok("set vm mem=3G --restart")
	if got := h.vms.Get("vm"); got.Memory != 3<<30 || got.Pending {
		t.Errorf("vm = %+v", got)
	}

	h.ok("stop web")
	h.ok("add group lab")
	if out := h.ok("clone web copy group=lab"); !strings.Contains(out, "copy copied and started") {
		t.Errorf("clone = %s", out)
	}
	h.ctrs.Alter("copy", func(o *instance.Observed) { o.Memory = 2 << 30 })
	if code, _, asked := run(t, "n\n", "drift", "--socket", h.socket, "copy", "accept"); code == ExitOK || !strings.Contains(asked, "keep memory 2G, not 1G") {
		t.Errorf("accept without showing what: %d %s", code, asked)
	}
	if out := h.ok("drift copy accept --yes"); !strings.Contains(out, "as it is") {
		t.Errorf("accept = %s", out)
	}
	h.ctrs.Alter("copy", func(o *instance.Observed) { o.Memory = 3 << 30 })
	h.ok("drift copy restore --yes")
	if got := h.ctrs.Get("copy"); got.Memory != 2<<30 || got.State != instance.Running {
		t.Errorf("copy = %+v", got)
	}

	if code, _, _ := run(t, "", "set", "--socket", h.socket, "nobody", "mem=1G"); code == ExitOK {
		t.Error("something changed on nobody")
	}
}

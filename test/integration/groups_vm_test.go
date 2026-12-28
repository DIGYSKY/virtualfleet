//go:build integration

package integration

import (
	"context"
	"database/sql"
	"net"
	"net/netip"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

// Two isolated groups of real VMs: what crosses from one to the other, the way in that
// an entrypoint opens, the order of a start, and the one of the node (EF-127).
func TestVMGroups(t *testing.T) {
	together(t, needs{minutes: 2, memory: 1536, range4: true})
	ctx, cancel := context.WithTimeout(t.Context(), 9*time.Minute)
	defer cancel()
	s := newSaver(ctx, t)
	lab, other := unique("lab"), unique("other")
	db, web, out := lab+"-db", lab+"-web", other+"-out"
	networks := map[string]string{lab: "group-" + lab, other: "group-" + other + "-offline"}
	t.Cleanup(func() { // in case of a failure, once the VMs are gone
		for _, name := range networks {
			virshFails("net-destroy", name)
			virshFails("net-undefine", name)
		}
	})
	dropVM(t, db, web, out)
	key := filepath.Join(t.TempDir(), "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	s.ok("add", "group", lab, "isolated=on")
	s.ok("add", "group", other, "isolated=on", "internet=off")
	create := func(name, group string, more ...string) {
		t.Helper()
		s.ok(append([]string{"add", "vm", name, "group=" + group, "image=debian-13", "mem=512M", "disk=4G", "user=lab", "ssh-key=" + key + ".pub"}, more...)...)
	}
	const pause = 3 * time.Second
	create(db, lab)
	create(web, lab, "after="+db, "delay="+pause.String())
	create(out, other)
	ssh := remote{t: t, d: newLibvirt(t), key: key, user: "lab"}
	address := func(name string) netip.Addr { // the one of its network card
		t.Helper()
		ip, err := netip.ParseAddr(ssh.run(ctx, name, "hostname -I | cut -d' ' -f1"))
		if err != nil {
			t.Fatal(err)
		}
		return ip
	}
	// reaches says whether a VM opens a connection.
	reaches := func(from, host, port string) bool {
		t.Helper()
		return ssh.run(ctx, from, "timeout 5 bash -c 'exec 3<>/dev/tcp/"+host+"/"+port+"' 2>/dev/null && echo open || echo closed") == "open"
	}

	// The SSH server of each VM is what the others try to reach.
	at := map[string]netip.Addr{}
	for _, name := range []string{db, web, out} {
		at[name] = address(name)
	}
	if !reaches(web, at[db].String(), "22") {
		t.Errorf("a VM does not reach the one of its group, at %s", at[db])
	}
	if reaches(out, at[db].String(), "22") || reaches(web, at[out].String(), "22") {
		t.Error("the VMs of two isolated groups reach each other")
	}
	if !reaches(web, "1.1.1.1", "443") {
		t.Error("an isolated group does not reach the Internet")
	}
	if reaches(out, "1.1.1.1", "443") {
		t.Error("a group without the Internet reaches it")
	}

	// An entrypoint is the only way in, and only for whom it names.
	_, port, _ := net.SplitHostPort(freeAddress(t))
	in := unique("in")
	s.ok("add", "entrypoint", in, "proto=tcp", "listen=:"+port, "target="+db+":22", "from="+other)
	node := func(name string) string { // on the network of a VM
		return netip.PrefixFrom(at[name], 24).Masked().Addr().Next().String()
	}
	for deadline := time.Now().Add(30 * time.Second); !reaches(out, node(out), port); {
		if time.Now().After(deadline) {
			t.Fatalf("the group that the entrypoint names never gets in, at %s", net.JoinHostPort(node(out), port))
		}
	}
	banner := ssh.run(ctx, web, "timeout 5 bash -c 'exec 3<>/dev/tcp/"+node(web)+"/"+port+"; head -c 4 <&3' 2>/dev/null || true")
	if banner != "" {
		t.Errorf("a group that the entrypoint does not name gets %q", banner)
	}
	if banner = ssh.run(ctx, out, "timeout 5 bash -c 'exec 3<>/dev/tcp/"+node(out)+"/"+port+"; head -c 4 <&3' 2>/dev/null || true"); banner != "SSH-" {
		t.Errorf("through the entrypoint: %q", banner)
	}
	s.ok("delete", "entrypoint", in, "--yes")

	// started gives the end of the last start of a VM.
	started := func(name string) time.Time {
		t.Helper()
		list, err := s.client.ListOperationsWithResponse(ctx, &apiv1.ListOperationsParams{Limit: 100})
		if err != nil || list.JSON200 == nil {
			t.Fatalf("operations: %v %+v", err, list)
		}
		i := slices.IndexFunc(list.JSON200.Items, func(op apiv1.Operation) bool {
			return op.Instance == name && op.Action == apiv1.Start && op.Status == apiv1.OperationSucceeded
		})
		if i < 0 {
			return time.Time{}
		}
		return *list.JSON200.Items[i].FinishedAt
	}
	inOrder := func(when string) {
		t.Helper()
		first, second := started(db), started(web)
		if first.IsZero() || second.Sub(first) < pause {
			t.Errorf("%s: %s started at %s, and %s at %s", when, db, first, web, second)
		}
	}
	s.ok("stop", "group", lab, "--yes")
	s.ok("start", "group", lab)
	inOrder("start of the group")

	// After a start of the node, libvirt leaves the VM that waits to VirtualFleet.
	for name, want := range map[string]string{db: "enable", web: "disable"} {
		if info := virsh(t, "", "dominfo", name); !strings.Contains(strings.Join(strings.Fields(info), " "), "Autostart: "+want+" ") {
			t.Errorf("autostart of %s, want %s: %s", name, want, info)
		}
	}
	before := started(web)
	s.stop()
	virsh(t, "", "destroy", web)
	state, err := sql.Open("sqlite", filepath.Join(s.state, "virtualfleet.db"))
	if err != nil {
		t.Fatal(err)
	}
	if done, err := state.ExecContext(ctx, `DELETE FROM settings WHERE key = 'boot'`); err != nil {
		t.Fatal(err)
	} else if n, err := done.RowsAffected(); err != nil || n != 1 {
		t.Fatalf("the start of the node was not recorded: %d %v", n, err)
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	s.client, s.stop = serve(t, s.state)
	for !started(web).After(before) {
		if ctx.Err() != nil {
			t.Fatalf("%s did not start with the node", web)
		}
		time.Sleep(time.Second)
	}
	if state := strings.TrimSpace(virsh(t, "", "domstate", web)); state != "running" {
		t.Errorf("%s is %s after a start of the node", web, state)
	}

	for _, name := range []string{web, db, out} {
		s.ok("delete", name, "--yes")
	}
	for group, network := range networks {
		s.ok("delete", "group", group, "--yes")
		if !virshFails("net-info", network) {
			t.Errorf("the network %s is left behind", network)
		}
	}
}

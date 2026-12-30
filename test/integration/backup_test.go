//go:build integration

package integration

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/cli"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// saver is a server that has a destination for its backups.
type saver struct {
	t                *testing.T
	ctx              context.Context
	state, directory string
	client           *client.Client
	stop             func()
}

// shelf is a directory for backups. It is on a disk: /tmp is often in memory, too small
// for them.
func shelf(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(cmp.Or(os.Getenv("TMPDIR"), "/var/tmp"), "vf-it-backups-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

func newSaver(ctx context.Context, t *testing.T) *saver {
	t.Helper()
	s := &saver{t: t, ctx: ctx, state: t.TempDir(), directory: shelf(t)}
	s.client, s.stop = serve(t, s.state)
	s.ok("add", "destination", "disk", "path="+s.directory)
	return s
}

func (s *saver) run(args ...string) (int, string) {
	s.t.Helper()
	var out bytes.Buffer
	code := cli.Execute(s.ctx, append([]string{"--socket", filepath.Join(s.state, "a.sock")}, args...), strings.NewReader(""), &out, &out)
	return code, out.String()
}

func (s *saver) ok(args ...string) string {
	s.t.Helper()
	code, out := s.run(args...)
	if code != cli.ExitOK {
		s.t.Fatalf("vfctl %s exited with %d: %s", strings.Join(args, " "), code, out)
	}
	return out
}

// refused runs a command that must fail, and say why.
func (s *saver) refused(why string, args ...string) {
	s.t.Helper()
	if code, out := s.run(args...); code == cli.ExitOK || !strings.Contains(out, why) {
		s.t.Errorf("vfctl %s exited with %d: %s", strings.Join(args, " "), code, out)
	}
}

func (s *saver) backups(name string) []apiv1.Backup {
	s.t.Helper()
	var list struct{ Items []apiv1.Backup }
	if err := json.Unmarshal([]byte(s.ok("list", "backup", "-o", "json")), &list); err != nil {
		s.t.Fatal(err)
	}
	return slices.DeleteFunc(list.Items, func(b apiv1.Backup) bool { return b.Instance != name })
}

var savedAs = regexp.MustCompile(`backup ([0-9a-f]{8}),`)

func (s *saver) save(name string, params ...string) string {
	s.t.Helper()
	out := s.ok(append([]string{"backup", name}, params...)...)
	found := savedAs.FindStringSubmatch(out)
	if found == nil {
		s.t.Fatalf("no backup: %s", out)
	}
	return found[1]
}

// damage changes one byte of the biggest file of a backup.
func (s *saver) damage(id string) {
	s.t.Helper()
	files, err := filepath.Glob(filepath.Join(s.directory, "*", "*"+id+"*", "*"))
	if err != nil || len(files) == 0 {
		s.t.Fatalf("the backup %s has no file: %v", id, err)
	}
	size := func(path string) int64 {
		info, err := os.Stat(path)
		if err != nil {
			s.t.Fatal(err)
		}
		return info.Size()
	}
	big := slices.MaxFunc(files, func(a, b string) int { return int(size(a) - size(b)) })
	data, err := os.ReadFile(big)
	if err != nil {
		s.t.Fatal(err)
	}
	data[len(data)/2] ^= 1
	if err := os.WriteFile(big, data, 0o600); err != nil {
		s.t.Fatal(err)
	}
}

// What a container must have again: owners, modes, links, and nothing more.
const (
	fillVolume = `cd /data && mkdir -p sub/empty && echo precious > sub/file && chown 123:456 sub/file && chmod 640 sub/file &&
ln -s sub/file link && ln sub/file hard && head -c 20000000 /dev/urandom > big && sha256sum big > sum && chown 7:8 . && chmod 751 .`
	readVolume = `cd /data && stat -c '%n %u:%g %a %h' . sub/file sub/empty && readlink link && cat link hard && sha256sum -c sum && ls -A`
	ruinVolume = `cd /data && rm -r sub link hard && echo ruined > big && echo new > extra`
)

func TestBackupOfAContainer(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	s := newSaver(ctx, t)
	name := unique("save")
	volume, beside, again, image := name+"-data", name+"-beside", name+"-again", "localhost/virtualfleet/"+name+":1"
	t.Cleanup(func() {
		for _, n := range []string{name, beside, again} {
			_ = exec.Command("docker", "rm", "-f", "-v", n).Run()
		}
		left, _ := exec.Command("docker", "volume", "ls", "-q", "--filter", "name="+name).Output()
		for _, v := range strings.Fields(string(left)) {
			_ = exec.Command("docker", "volume", "rm", v).Run()
		}
		_ = exec.Command("docker", "rmi", image).Run()
	})
	inside := func(name, script string) string { t.Helper(); return dockerCLI(t, "exec", name, "sh", "-c", script) }

	// No registry has its image.
	dockerCLI(t, "run", "--name", name, testImage, "touch", "/built-here")
	dockerCLI(t, "commit", name, image)
	dockerCLI(t, "rm", name)
	directory := t.TempDir()
	s.ok("add", "ctr", name, "image="+image, "volume="+volume+":/data", "volume="+directory+":/node:ro", "env.COLOR=blue", "--",
		"sh", "-c", "trap 'exit 0' TERM; while :; do sleep 0.2; done")
	inside(name, fillVolume)
	want := inside(name, readVolume)

	first := s.save(name)
	if got := s.backups(name)[0]; got.Consistency != "crash" || len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], directory) || got.Size < 20_000_000 {
		t.Errorf("backup = %+v", got)
	}
	if state := dockerCLI(t, "inspect", "-f", "{{.State.Status}}", name); state != "running" {
		t.Errorf("after its backup, the container is %s", state)
	}
	s.ok("verify", first)
	s.save(name, "mode=stop")
	if got := s.backups(name)[0]; got.Consistency != "clean" {
		t.Errorf("backup = %+v", got)
	}

	// Beside: nothing of the original changes.
	inside(name, ruinVolume)
	ruined := inside(name, "ls -A /data; cat /data/big")
	s.ok("restore", first, "as="+beside, "--yes")
	if got := inside(beside, readVolume+"; echo $COLOR; ls /built-here"); got != want+"\nblue\n/built-here" {
		t.Errorf("beside:\n%s\nwant:\n%s", got, want)
	}
	inside(beside, "echo other > /data/extra")
	if got := inside(name, "ls -A /data; cat /data/big"); got != ruined {
		t.Errorf("the original changed: %s", got)
	}

	// In place, then back.
	s.ok("restore", first, "--yes")
	if got := inside(name, readVolume); got != want {
		t.Errorf("in place:\n%s\nwant:\n%s", got, want)
	}
	list := s.backups(name)
	i := slices.IndexFunc(list, func(b apiv1.Backup) bool { return b.Reason == "safety" })
	if i < 0 || list[i].ExpiresAt == nil {
		t.Fatalf("no backup was made first: %+v", list)
	}
	s.ok("restore", list[i].Id, "safety=no", "--yes")
	if got := inside(name, "ls -A /data; cat /data/big"); got != ruined {
		t.Errorf("back to what it was: %s", got)
	}

	// Whatever is wrong is seen before anything is lost.
	damaged := s.save(name)
	s.damage(damaged)
	s.refused("damaged", "restore", damaged, "safety=no", "--yes")
	if got := inside(name, "ls -A /data; cat /data/big"); got != ruined {
		t.Errorf("a damaged backup changed the data: %s", got)
	}
	other := name + "-user"
	dockerCLI(t, "run", "-d", "--name", other, "-v", volume+":/data", testImage, "sleep", "600")
	s.refused(other, "restore", first, "--yes")
	dockerCLI(t, "rm", "-f", other)
	if err := os.Rename(s.directory, s.directory+".away"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.directory, 0o700); err != nil { // what is left when a NAS goes away
		t.Fatal(err)
	}
	s.refused("", "backup", name)
	if left, err := os.ReadDir(s.directory); err != nil || len(left) != 0 {
		t.Errorf("written next to the destination: %v %v", left, err)
	}
	if err := os.Remove(s.directory); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(s.directory+".away", s.directory); err != nil {
		t.Fatal(err)
	}

	// The instance, its volumes and its image are gone, and the node was installed again.
	s.ok("delete", name, "--yes")
	_ = exec.Command("docker", "volume", "rm", volume).Run()
	s.ok("delete", beside, "--yes")
	dockerCLI(t, "rmi", image)
	key := filepath.Join(t.TempDir(), "backup.key")
	saved := filepath.Join(t.TempDir(), "virtualfleet.state")
	s.ok("backup-key", key)
	s.ok("backup-state", saved)
	s.stop()
	s.state = t.TempDir()
	if code := cli.Execute(ctx, []string{"restore-state", saved, "--key", key, "--state-dir", s.state, "--yes"}, strings.NewReader(""), testWriter{t}, testWriter{t}); code != cli.ExitOK {
		t.Fatalf("restore-state exited with %d", code)
	}
	s.client, s.stop = serve(t, s.state)
	s.ok("restore", first, "as="+again, "--yes")
	if got := inside(again, readVolume); got != want {
		t.Errorf("after everything was lost:\n%s\nwant:\n%s", got, want)
	}
	s.ok("delete", again, "--yes")
}

// The server stops in the middle of a copy: the container must not stay paused.
func TestBackupInterrupted(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	s := newSaver(ctx, t)
	name := unique("cut")
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", name).Run()
		_ = exec.Command("docker", "volume", "rm", name+"-data").Run()
	})
	s.ok("add", "ctr", name, "image="+testImage, "volume="+name+"-data:/data", "--",
		"sh", "-c", "trap 'exit 0' TERM; while :; do sleep 0.2; done")
	dockerCLI(t, "exec", name, "sh", "-c", "head -c 600000000 /dev/urandom > /data/big")
	status := func() string { t.Helper(); return dockerCLI(t, "inspect", "-f", "{{.State.Status}}", name) }
	until := func(what string, done func() bool) {
		t.Helper()
		for !done() {
			select {
			case <-ctx.Done():
				t.Fatalf("never %s", what)
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	s.ok("backup", name, "--no-wait")
	until("paused", func() bool { return status() == "paused" })
	s.stop()
	if got := status(); got != "running" {
		t.Errorf("without a server, the container is %s", got)
	}
	s.client, s.stop = serve(t, s.state)
	begin := time.Now()
	until("saved", func() bool {
		b := s.backups(name)[0]
		if b.Status == "failed" {
			t.Fatalf("the backup failed: %+v", b)
		}
		return b.Status == "succeeded"
	})
	t.Logf("saved %s after the restart", time.Since(begin).Round(time.Second))
	if got := status(); got != "running" {
		t.Errorf("after its backup, the container is %s", got)
	}
	s.ok("verify", s.backups(name)[0].Id)
	if left := dockerCLI(t, "ps", "-aq", "--filter", "volume="+name+"-data"); len(strings.Fields(left)) != 1 {
		t.Errorf("a helper is left: %s", left)
	}
	s.ok("delete", name, "--yes")
}

func TestBackupOfAVM(t *testing.T) {
	together(t, needs{minutes: 6, memory: 1536}) // a trial leaves 512 MiB free
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	s := newSaver(ctx, t)
	name := unique("savevm")
	beside := name + "-beside"
	dropVM(t, name, beside)
	key := filepath.Join(t.TempDir(), "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	s.ok("add", "vm", name, "image=debian-13", "mem=512M", "disk=5G", "disk=data:1G", "user=lab", "ssh-key="+key+".pub")
	ssh := remote{t: t, d: newLibvirt(t), key: key, user: "lab"}
	const read = "cat file; sudo head -c 9 /dev/disk/by-id/virtio-data"
	ssh.run(ctx, name, "cloud-init status --wait >/dev/null; echo precious > file; echo raw-bytes | sudo dd of=/dev/disk/by-id/virtio-data conv=notrunc 2>/dev/null; sync")
	const want = "precious\nraw-bytes"
	if got := ssh.run(ctx, name, read); got != want {
		t.Fatalf("before: %s", got)
	}

	first := s.save(name)
	saved := s.backups(name)[0]
	t.Logf("backup = %+v", saved)
	if left := virsh(t, "", "vol-list", ownPool(t)); strings.Contains(left, "virtualfleet_backup-"+saved.Id) {
		t.Errorf("a copy is left: %s", left)
	}
	s.ok("verify", first)
	s.tryVM(name)
	if got := ssh.run(ctx, name, read); got != want {
		t.Errorf("the trial changed the original: %s", got)
	}
	ssh.run(ctx, name, "echo ruined > file; echo spoiled-- | sudo dd of=/dev/disk/by-id/virtio-data conv=notrunc 2>/dev/null; sync")
	const ruined = "ruined\nspoiled--"

	s.ok("restore", first, "as="+beside, "--yes")
	if got := ssh.run(ctx, beside, read); got != want {
		t.Errorf("beside: %s", got)
	}
	if got := ssh.run(ctx, name, read); got != ruined {
		t.Errorf("the original changed: %s", got)
	}
	s.ok("delete", beside, "--yes")

	damaged := s.save(name)
	s.damage(damaged)
	s.refused("damaged", "restore", damaged, "safety=no", "--yes")
	if got := ssh.run(ctx, name, read); got != ruined {
		t.Errorf("a damaged backup changed the data: %s", got)
	}

	disks := strings.Count(virsh(t, "", "domblklist", name), "\n")
	s.ok("restore", first, "--yes")
	if got := ssh.run(ctx, name, read); got != want {
		t.Errorf("in place: %s", got)
	}
	if got := strings.Count(virsh(t, "", "domblklist", name), "\n"); got != disks {
		t.Errorf("%d lines of disks, want %d", got, disks)
	}
	list := s.backups(name)
	i := slices.IndexFunc(list, func(b apiv1.Backup) bool { return b.Reason == "safety" })
	if i < 0 {
		t.Fatalf("no backup was made first: %+v", list)
	}
	s.ok("restore", list[i].Id, "safety=no", "--yes")
	if got := ssh.run(ctx, name, read); got != ruined {
		t.Errorf("back to what it was: %s", got)
	}
	id := virsh(t, "", "domuuid", name)
	s.ok("delete", name, "--yes")
	if left := virsh(t, "", "vol-list", ownPool(t)); strings.Contains(left, id) {
		t.Errorf("a disk is left: %s", left)
	}
}

// tryVM has a schedule try a backup of a VM: a copy starts, without any network, and
// nothing of it stays.
func (s *saver) tryVM(name string) {
	t := s.t
	t.Helper()
	files := func() string { t.Helper(); return virsh(t, "", "vol-list", ownPool(t)) }
	mine := func() []string { // the copies of the trials: only this test makes some
		t.Helper()
		return slices.DeleteFunc(strings.Fields(virsh(t, "", "list", "--all", "--name")), func(n string) bool { return !strings.HasPrefix(n, "vf-trial-") })
	}
	s.ok("add", "schedule", "trials", "for="+name, "to=disk", "at=02:00", "keep=2", "trial=yes")
	s.ok("run-schedule", "trials")
	begin, id := time.Now(), ""
	var got *apiv1.BackupTrial
	for got == nil || got.Status == "running" {
		select {
		case <-s.ctx.Done():
			t.Fatalf("the trial never ends: %+v", got)
		case <-time.After(time.Second):
		}
		if copies := mine(); id == "" && len(copies) == 1 {
			if cards := virshLines(copies[0], "domiflist"); len(cards) > 0 {
				t.Errorf("the copy has a network: %v", cards)
			}
			if out, err := exec.Command("virsh", "-c", "qemu:///system", "domuuid", copies[0]).Output(); err == nil {
				id = strings.TrimSpace(string(out))
			}
		}
		newest := s.backups(name)[0]
		if newest.Status == "failed" {
			t.Fatalf("the backup failed: %+v", newest)
		}
		got = newest.Trial
	}
	t.Logf("tried after %s: %+v", time.Since(begin).Round(time.Second), *got)
	if got.Status != "succeeded" {
		t.Errorf("the trial is %s: %+v", got.Status, *got)
	}
	if id == "" {
		t.Error("the copy was never seen")
	} else if left := files(); strings.Contains(left, id) {
		t.Errorf("a disk of the copy is left: %s", left)
	}
	if left := mine(); len(left) > 0 {
		t.Errorf("the copy is left: %v", left)
	}
	s.ok("delete", "schedule", "trials", "--yes")
}

// virshLines gives the rows of a table about a VM, without its header. It has none when
// the VM is gone.
func virshLines(name, command string) []string {
	out, err := exec.Command("virsh", "-c", "qemu:///system", command, name).Output()
	if err != nil {
		return nil
	}
	rows := strings.Split(strings.TrimSpace(string(out)), "\n")
	return rows[min(2, len(rows)):]
}

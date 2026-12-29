//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/cli"
	"github.com/DIGYSKY/virtualfleet/internal/s3"
)

const garageImage = "dxflrs/garage:v2.6.0"

// newGarage starts a real S3 storage, with a bucket.
func newGarage(t *testing.T) (name string, b s3.Bucket) {
	t.Helper()
	random := func(size int) string {
		raw := make([]byte, size)
		_, _ = rand.Read(raw)
		return hex.EncodeToString(raw)
	}
	// Chosen here: Docker gives another one to a container that starts again.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	name = unique("vf-it-garage")
	b = s3.Bucket{Endpoint: "http://" + address, Region: "garage", Name: "backups", Prefix: "node/one", AccessKey: "GK" + random(12), SecretKey: random(32)}
	config := filepath.Join(t.TempDir(), "garage.toml")
	if err := os.WriteFile(config, []byte(`metadata_dir = "/var/lib/garage/meta"
data_dir = "/var/lib/garage/data"
db_engine = "sqlite"
replication_factor = 1
rpc_bind_addr = "0.0.0.0:3901"
rpc_secret = "`+random(32)+`"

[s3_api]
s3_region = "garage"
api_bind_addr = "0.0.0.0:3900"
`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-fv", name).Run()
		_ = exec.Command("docker", "volume", "rm", name).Run()
	})
	dockerCLI(t, "create", "--name", name, "-p", address+":3900", "-v", name+":/var/lib/garage",
		"-e", "GARAGE_DEFAULT_BUCKET="+b.Name, "-e", "GARAGE_DEFAULT_ACCESS_KEY="+b.AccessKey, "-e", "GARAGE_DEFAULT_SECRET_KEY="+b.SecretKey,
		garageImage, "/garage", "server", "--single-node", "--default-bucket")
	dockerCLI(t, "cp", config, name+":/etc/garage.toml")
	dockerCLI(t, "start", name)
	garageAnswers(t, name, b)
	return name, b
}

func garageAnswers(t *testing.T, name string, b s3.Bucket) {
	t.Helper()
	for try := 0; ; try++ {
		_, err := s3.New(b).Once().List(t.Context(), "")
		if err == nil {
			return
		}
		if try == 100 {
			logs, _ := exec.Command("docker", "logs", name).CombinedOutput()
			t.Fatalf("Garage does not answer: %v\n%s", err, logs)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func keysFile(t *testing.T, access, secret string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "s3.keys")
	if err := os.WriteFile(path, []byte(access+"\n"+secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A copy goes to a real Garage, and comes back from it: beside, in place, then on a node
// that lost everything.
func TestBackupToAnS3Storage(t *testing.T) {
	together(t, needs{minutes: 3})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	garage, bucket := newGarage(t)
	s := newSaver(ctx, t)
	name := unique("cloud")
	volume, beside, again := name+"-data", name+"-beside", name+"-again"
	t.Cleanup(func() {
		for _, n := range []string{name, beside, again} {
			_ = exec.Command("docker", "rm", "-f", "-v", n).Run()
		}
		left, _ := exec.Command("docker", "volume", "ls", "-q", "--filter", "name="+name).Output()
		for _, v := range strings.Fields(string(left)) {
			_ = exec.Command("docker", "volume", "rm", v).Run()
		}
	})
	inside := func(name, script string) string { t.Helper(); return dockerCLI(t, "exec", name, "sh", "-c", script) }
	stored := func(id string) []s3.Object { // the files of a backup, or all of them
		t.Helper()
		list, err := s3.New(bucket).List(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(list, func(o s3.Object) bool { return !strings.Contains(o.Name, id) })
	}

	// What is refused says why, and leaves nothing.
	keys := keysFile(t, bucket.AccessKey, bucket.SecretKey)
	place := []string{"endpoint=" + bucket.Endpoint, "prefix=" + bucket.Prefix}
	add := append([]string{"add", "destination", "cloud"}, place...)
	s.refused("key", append(slices.Clone(add), "bucket="+bucket.Name, "keys-file="+keysFile(t, bucket.AccessKey, strings.Repeat("0", 64)))...)
	s.refused("bucket", append(slices.Clone(add), "bucket=another", "keys-file="+keys)...)
	if left := stored(""); len(left) != 0 {
		t.Errorf("a refused destination left %v", left)
	}
	added := s.ok(append(slices.Clone(add), "bucket="+bucket.Name, "keys-file="+keys)...)
	if !strings.Contains(added, "TLS") {
		t.Errorf("nothing about a storage without TLS: %s", added)
	}

	s.ok("add", "ctr", name, "image="+testImage, "volume="+volume+":/data", "--",
		"sh", "-c", "trap 'exit 0' TERM; while :; do sleep 0.2; done")
	inside(name, fillVolume)
	inside(name, "head -c 150000000 /dev/urandom > /data/huge") // three pieces
	const read = readVolume + " && sha256sum huge"
	want := inside(name, read)

	// One schedule, two destinations. The storage is away at first: the disk does not wait.
	last := func(destination string, state bool) apiv1.Backup {
		t.Helper()
		var list struct{ Items []apiv1.Backup }
		if err := json.Unmarshal([]byte(s.ok("list", "backup", "-o", "json")), &list); err != nil {
			t.Fatal(err)
		}
		for _, b := range list.Items { // the last one comes first
			if b.Destination == destination && b.State == state && (state || b.Instance == name) {
				return b
			}
		}
		return apiv1.Backup{}
	}
	until := func(what string, done func() bool) {
		t.Helper()
		for end := time.Now().Add(2 * time.Minute); !done(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("never %s: %s", what, s.ok("list", "backup"))
			}
		}
	}
	good := func(b apiv1.Backup) bool {
		t.Helper()
		if b.Status == "failed" {
			t.Fatalf("a backup failed: %+v", b)
		}
		return b.Status == "succeeded"
	}
	s.ok("add", "schedule", "nightly", "for="+name, "state=yes", "to=disk,cloud", "keep=2")
	dockerCLI(t, "stop", "-t", "2", garage)
	s.ok("run-schedule", "nightly")
	until("saved on the disk", func() bool { return good(last("disk", false)) })
	if b := last("cloud", false); b.Status == "succeeded" {
		t.Errorf("saved in a storage that is stopped: %+v", b)
	}
	dockerCLI(t, "start", garage)
	garageAnswers(t, garage, bucket)
	until("saved in Garage", func() bool { return good(last("cloud", false)) && good(last("cloud", true)) })
	first := last("cloud", false)
	if first.Size < 150_000_000 {
		t.Errorf("backup = %+v", first)
	}
	s.ok("verify", first.Id)
	if len(stored(first.Id)) < 2 {
		t.Errorf("in the directory of the bucket: %v", stored(""))
	}

	// Beside, then in place.
	inside(name, ruinVolume+" && rm huge")
	s.ok("restore", first.Id, "as="+beside, "--yes")
	if got := inside(beside, read); got != want {
		t.Errorf("beside:\n%s\nwant:\n%s", got, want)
	}
	s.ok("delete", beside, "--yes")
	s.ok("restore", first.Id, "--yes")
	if got := inside(name, read); got != want {
		t.Errorf("in place:\n%s\nwant:\n%s", got, want)
	}

	// The server stops in the middle of an upload, which the limit makes long enough.
	s.ok(append(slices.Clone(add), "bucket="+bucket.Name, "limit=80")...)
	pendings := func() []s3.Pending {
		t.Helper()
		list, err := s3.New(bucket).Pendings(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	s.ok("backup", name, "to=cloud", "--no-wait")
	until("sending", func() bool { return len(pendings()) > 0 })
	cut := last("cloud", false)
	if cut.Id == first.Id || cut.Status != "running" {
		t.Errorf("sending %+v", cut)
	}
	s.stop()
	s.client, s.stop = serve(t, s.state)
	until("saved after the restart", func() bool { return good(last("cloud", false)) })
	if left := pendings(); len(left) != 0 {
		t.Errorf("pieces are left: %+v", left)
	}
	s.ok("verify", last("cloud", false).Id)
	// A storage that is full says so, keeps nothing of the backup, and gives an alert.
	quota := func(size string) {
		t.Helper()
		dockerCLI(t, "exec", garage, "/garage", "bucket", "set-quotas", bucket.Name, "--max-size", size)
	}
	before := len(stored(""))
	quota("1MiB")
	s.refused("no room left", "backup", name, "to=cloud")
	if left, now := pendings(), len(stored("")); len(left) != 0 || now != before {
		t.Errorf("a full storage has %d files instead of %d, and the pieces %v", now, before, left)
	}
	until("alerted", func() bool { return strings.Contains(s.ok("list", "alert"), "no room left") })
	if left, err := os.ReadDir(filepath.Join(s.state, "transfers")); err == nil && len(left) != 0 {
		t.Errorf("left on the node: %v", left)
	}
	quota("none")
	s.ok("delete", "backup", last("cloud", false).Id, "--yes") // the one that failed

	// The keys that were not given again are still there, and nowhere in clear.
	err := filepath.WalkDir(s.state, func(path string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(path)
		if bytes.Contains(data, []byte(bucket.SecretKey)) {
			t.Errorf("%s has the secret key in clear", path)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
	if out := s.ok("list", "destination", "-o", "json"); strings.Contains(out, bucket.SecretKey) {
		t.Errorf("the secret key is shown: %s", out)
	}

	// The node burns, with its disks. What is left: the bucket, its keys and the key of the
	// backups.
	key := filepath.Join(t.TempDir(), "backup.key")
	s.ok("backup-key", key)
	s.ok("delete", name, "--yes")
	_ = exec.Command("docker", "volume", "rm", volume).Run()
	s.stop()
	if err := os.RemoveAll(s.directory); err != nil {
		t.Fatal(err)
	}
	s.state = t.TempDir()
	saved := filepath.Join(t.TempDir(), "virtualfleet.state")
	offline := func(args ...string) {
		t.Helper()
		if code := cli.Execute(ctx, args, strings.NewReader(""), testWriter{t}, testWriter{t}); code != cli.ExitOK {
			t.Fatalf("%s exited with %d", args[0], code)
		}
	}
	offline(append([]string{"fetch-state", saved, "bucket=" + bucket.Name, "keys-file=" + keys, "--key", key}, place...)...)
	offline("restore-state", saved, "--key", key, "--state-dir", s.state, "--yes")
	s.client, s.stop = serve(t, s.state)
	// This state was saved before the last backup: reading the storage again finds it.
	s.ok("scan", "cloud")
	newest := last("cloud", false)
	if newest.Id == first.Id {
		t.Errorf("the last backup is not found again: %+v", s.backups(name))
	}
	s.ok("restore", newest.Id, "as="+again, "--yes")
	if got := inside(again, read); got != want {
		t.Errorf("after everything was lost:\n%s\nwant:\n%s", got, want)
	}
	s.ok("delete", again, "--yes")

	// What is deleted leaves the storage.
	s.ok("delete", "backup", newest.Id, "--yes")
	if left := stored(newest.Id); len(left) != 0 {
		t.Errorf("a deleted backup is still there: %v", left)
	}
}

// The disks of a VM go to a real Garage while it runs, and come back beside, then in place.
func TestBackupOfAVMToAnS3Storage(t *testing.T) {
	together(t, needs{minutes: 4, memory: 1024})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	_, bucket := newGarage(t)
	s := newSaver(ctx, t)
	name := unique("cloudvm")
	beside := name + "-beside"
	dropVM(t, name, beside)
	add := []string{"add", "destination", "cloud", "endpoint=" + bucket.Endpoint, "prefix=" + bucket.Prefix, "bucket=" + bucket.Name}
	s.ok(append(slices.Clone(add), "keys-file="+keysFile(t, bucket.AccessKey, bucket.SecretKey))...)
	key := filepath.Join(t.TempDir(), "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	s.ok("add", "vm", name, "image=debian-13", "mem=512M", "disk=4G", "disk=data:1G", "user=lab", "ssh-key="+key+".pub")
	ssh := remote{t: t, d: newLibvirt(t), key: key, user: "lab"}
	const read = "cat file; sha256sum big; sudo head -c 9 /dev/disk/by-id/virtio-data"
	ssh.run(ctx, name, "cloud-init status --wait >/dev/null; echo precious > file; head -c 100000000 /dev/urandom > big; echo raw-bytes | sudo dd of=/dev/disk/by-id/virtio-data conv=notrunc 2>/dev/null; sync")
	want := ssh.run(ctx, name, read)
	booted := ssh.run(ctx, name, "cat /proc/sys/kernel/random/boot_id")
	clean := func(when string) {
		t.Helper()
		if left := virsh(t, "", "vol-list", ownPool(t)); strings.Contains(left, "virtualfleet_backup-") && strings.Contains(left, s.backups(name)[0].Id) {
			t.Errorf("%s, a copy is left: %s", when, left)
		}
		if left, err := os.ReadDir(filepath.Join(s.state, "transfers")); err == nil && len(left) != 0 {
			t.Errorf("%s, left on the node: %v", when, left)
		}
		if left, err := s3.New(bucket).Pendings(ctx, ""); err != nil || len(left) != 0 {
			t.Errorf("%s, pieces are left: %v %v", when, left, err)
		}
	}

	began := time.Now()
	first := s.save(name, "to=cloud")
	saved := s.backups(name)[0]
	t.Logf("%d bytes sent in %s: %+v", saved.Size, time.Since(began).Round(time.Second), saved)
	if saved.Size < 100_000_000 || saved.Destination != "cloud" {
		t.Errorf("backup = %+v", saved)
	}
	clean("after a backup")
	s.ok("verify", first)
	if got := ssh.run(ctx, name, "cat /proc/sys/kernel/random/boot_id"); got != booted {
		t.Error("the VM started again during its backup")
	}

	const ruin = "echo ruined > file; rm big; echo spoiled-- | sudo dd of=/dev/disk/by-id/virtio-data conv=notrunc 2>/dev/null; sync"
	ssh.run(ctx, name, ruin)
	s.ok("restore", first, "as="+beside, "--yes")
	if got := ssh.run(ctx, beside, read); got != want {
		t.Errorf("beside:\n%s\nwant:\n%s", got, want)
	}
	s.ok("delete", beside, "--yes")
	s.ok("restore", first, "safety=no", "--yes")
	if got := ssh.run(ctx, name, read); got != want {
		t.Errorf("in place:\n%s\nwant:\n%s", got, want)
	}

	// The server stops in the middle of an upload: the next start ends the work.
	s.ok(append(slices.Clone(add), "limit=200")...)
	s.ok("backup", name, "to=cloud", "--no-wait")
	wait := func(what string, done func() bool) {
		t.Helper()
		for end := time.Now().Add(3 * time.Minute); !done(); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("never %s: %s", what, s.ok("list", "backup"))
			}
		}
	}
	wait("sending", func() bool {
		list, err := s3.New(bucket).Pendings(ctx, "")
		return err == nil && len(list) > 0
	})
	s.stop()
	s.client, s.stop = serve(t, s.state)
	s.ok(add...)
	wait("saved after the restart", func() bool {
		last := s.backups(name)[0]
		if last.Status == "failed" {
			t.Fatalf("a backup failed: %+v", last)
		}
		return last.Id != first && last.Status == "succeeded"
	})
	clean("after a restart")
	s.ok("verify", s.backups(name)[0].Id)
	s.ok("delete", name, "--yes")
}

//go:build integration

package integration

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/cli"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// serve runs a whole server, as "vfctl serve" does, and returns a client.
func serve(t *testing.T, stateDir string, more ...string) (c *client.Client, stop func()) {
	t.Helper()
	socket := filepath.Join(stateDir, "a.sock")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() {
		done <- cli.Execute(ctx, append([]string{"serve", "--socket", socket, "--state-dir", stateDir, "--listen", "", "--log-format", "text"}, more...),
			strings.NewReader(""), testWriter{t}, testWriter{t})
	}()
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		if code := <-done; code != cli.ExitOK {
			t.Errorf("serve exited with %d", code)
		}
	}
	t.Cleanup(stop)
	c, err := client.Unix(socket, "")
	if err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if _, err := c.GetNodeWithResponse(ctx); err == nil {
			return c, stop
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("the server never answered")
	return nil, nil
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Logf("%s", p)
	return len(p), nil
}

func await(t *testing.T, c *client.Client, op *apiv1.Operation, failure *apiv1.Error) apiv1.Operation {
	t.Helper()
	if op == nil {
		t.Fatalf("no operation: %+v", failure)
	}
	for range 5 {
		resp, err := c.GetOperationWithResponse(t.Context(), op.Id, &apiv1.GetOperationParams{Wait: 60})
		if err != nil || resp.JSON200 == nil {
			t.Fatalf("follow the operation: %v", err)
		}
		if s := resp.JSON200.Status; s == apiv1.OperationSucceeded || s == apiv1.OperationFailed {
			return *resp.JSON200
		}
	}
	t.Fatal("the operation never ended")
	return apiv1.Operation{}
}

// A container whose program ends at once: its logs go on through the restarts,
// and its details say why it loops.
func TestAPITellsWhyAContainerLoops(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	c, _ := serve(t, t.TempDir())
	name := unique("api")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	created, err := c.CreateInstanceWithResponse(ctx, nil, apiv1.InstanceCreate{
		Name: name, Type: apiv1.TypeContainer, Image: testImage,
		Command: []string{"sh", "-c", "echo out; echo err >&2; sleep 0.3; exit 3"},
	})
	if err != nil {
		t.Fatal(err)
	}
	await(t, c, created.JSON202, created.JSONDefault)

	resp, err := c.ClientWithResponsesInterface.(*apiv1.ClientWithResponses).GetLogs(ctx, name, &apiv1.GetLogsParams{Tail: 200, Follow: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("logs: %d %s", resp.StatusCode, body)
	}
	seen, sources := map[time.Time]bool{}, map[apiv1.LogLineSource]string{}
	for in := bufio.NewScanner(resp.Body); len(seen) < 6 && in.Scan(); { // two lines for each run
		data, ok := strings.CutPrefix(in.Text(), "data: ")
		if !ok {
			continue
		}
		var line apiv1.LogLine
		if err := json.Unmarshal([]byte(data), &line); err != nil {
			t.Fatal(err)
		}
		if line.Time == nil {
			t.Fatalf("the line %q has no time", line.Text)
		}
		if seen[*line.Time] {
			t.Errorf("the line of %v came twice", line.Time)
		}
		seen[*line.Time], sources[line.Source] = true, line.Text
	}
	if len(seen) != 6 || sources[apiv1.Stdout] != "out" || sources[apiv1.Stderr] != "err" {
		t.Errorf("read %d lines, %v, %v", len(seen), sources, ctx.Err())
	}

	file, err := c.ClientWithResponsesInterface.(*apiv1.ClientWithResponses).GetLogs(ctx, name, &apiv1.GetLogsParams{Tail: 1, Download: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Body.Close() }()
	all, err := io.ReadAll(file.Body)
	if n := strings.Count(string(all), " stdout out\n"); err != nil || n < 3 || strings.Count(string(all), " stderr err\n") < 3 {
		t.Errorf("downloaded %d %q, %v", file.StatusCode, all, err)
	}

	var last *apiv1.InstanceDetail
	for ctx.Err() == nil && (last == nil || last.LastExit == nil) {
		got, err := c.GetInstanceWithResponse(ctx, name, nil)
		if err != nil || got.JSON200 == nil {
			t.Fatalf("details: %v", err)
		}
		last = got.JSON200
		time.Sleep(50 * time.Millisecond)
	}
	if last == nil || last.LastExit == nil || last.LastExit.Code != 3 || last.Restarts < 2 {
		t.Errorf("details = %+v", last)
	}
}

// From the API to a real Docker, across a restart of the server.
func TestAPIManagesAContainerAcrossARestart(t *testing.T) {
	together(t, needs{})
	ctx := t.Context()
	dir := t.TempDir()
	c, stop := serve(t, dir)
	name := unique("api")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })

	body := apiv1.InstanceCreate{Name: name, Type: apiv1.TypeContainer, Image: testImage, Command: []string{"sleep", "600"}}
	created, err := c.CreateInstanceWithResponse(ctx, nil, body)
	if err != nil {
		t.Fatal(err)
	}
	if op := await(t, c, created.JSON202, created.JSONDefault); op.Status != apiv1.OperationSucceeded {
		t.Fatalf("creation = %+v", op)
	}
	again, err := c.CreateInstanceWithResponse(ctx, nil, body)
	if err != nil || again.StatusCode() != 409 || again.JSONDefault.Code != apiv1.NameTaken {
		t.Errorf("second creation: %d %+v %v", again.StatusCode(), again.JSONDefault, err)
	}

	// ENF-10: the server stops, the container does not.
	stop()
	if s := dockerCLI(t, "inspect", "-f", "{{.State.Status}}", name); s != "running" {
		t.Fatalf("after the server stopped, docker says %q", s)
	}
	dockerCLI(t, "stop", "-t", "0", name) // someone does it by hand, while VirtualFleet is away

	c, _ = serve(t, dir)
	var drift string
	for range 100 {
		got, err := c.GetInstanceWithResponse(ctx, name, nil)
		if err != nil || got.JSON200 == nil {
			t.Fatalf("get: %v %+v", err, got)
		}
		if drift = got.JSON200.Drift; drift != "" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if drift != "stopped instead of running" {
		t.Errorf("drift = %q", drift)
	}
	if s := dockerCLI(t, "inspect", "-f", "{{.State.Status}}", name); s != "exited" {
		t.Errorf("VirtualFleet corrected the drift: docker says %q", s)
	}

	started, err := c.StartInstanceWithResponse(ctx, name, nil)
	if err != nil {
		t.Fatal(err)
	}
	await(t, c, started.JSON202, started.JSONDefault)
	got, err := c.GetInstanceWithResponse(ctx, name, nil)
	if err != nil || got.JSON200.State != apiv1.Running || got.JSON200.Drift != "" || len(got.JSON200.Operations) != 2 {
		t.Errorf("after the start: %+v %v", got.JSON200, err)
	}
	zero := 0
	if stopped, err := c.StopInstanceWithResponse(ctx, name, &apiv1.StopInstanceParams{Timeout: &zero}); err != nil {
		t.Fatal(err)
	} else if op := await(t, c, stopped.JSON202, stopped.JSONDefault); op.Status != apiv1.OperationSucceeded {
		t.Errorf("stop = %+v", op)
	}
	deleted, err := c.DeleteInstanceWithResponse(ctx, name, nil)
	if err != nil {
		t.Fatal(err)
	}
	if op := await(t, c, deleted.JSON202, deleted.JSONDefault); op.Status != apiv1.OperationSucceeded {
		t.Errorf("deletion = %+v", op)
	}
	if out, err := exec.Command("docker", "inspect", name).CombinedOutput(); err == nil {
		t.Errorf("the container is still there: %s", out)
	}
}

func TestAPIMeasuresTheLoad(t *testing.T) {
	together(t, needs{})
	name := unique("vf-it-load")
	dockerCLI(t, "run", "-d", "--name", name, "--memory", "32m", "--cpus", "0.5", testImage, "sh", "-c", "while :; do :; done")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	c, _ := serve(t, t.TempDir())

	find := func() (*apiv1.Load, *apiv1.InstanceLoad) {
		t.Helper()
		resp, err := c.GetLoadWithResponse(t.Context())
		if err != nil || resp.JSON200 == nil {
			t.Fatalf("load: %v %+v", err, resp)
		}
		for _, i := range resp.JSON200.Instances {
			if i.Name == name {
				return resp.JSON200, &i
			}
		}
		return resp.JSON200, nil
	}
	load, mine := find()
	for deadline := time.Now().Add(time.Minute); mine == nil || mine.Cpu == nil || load.Node.Cpu == nil; load, mine = find() {
		if time.Now().After(deadline) {
			t.Fatalf("never measured twice: %+v", load)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if *mine.Cpu < 0.2 || *mine.Cpu > 0.7 || mine.CpuLimit != 0.5 || mine.MemoryLimit != 32<<20 || mine.Memory <= 0 || mine.Memory > 32<<20 || mine.Network == nil {
		t.Errorf("load of the container = %+v, cpu = %g", mine, *mine.Cpu)
	}
	n := load.Node
	if n.Cores < 1 || *n.Cpu < 0.1 || n.Memory <= 0 || n.Memory >= n.MemoryTotal || n.Network == nil || n.Network.Received < 0 || n.Disk == nil {
		t.Errorf("load of the node = %+v", n)
	}
	var kept []string
	for _, s := range load.Storage {
		if s.Used <= 0 || s.Used > s.Capacity {
			t.Errorf("storage = %+v", s)
		}
		for _, u := range s.Uses {
			kept = append(kept, string(u.Engine))
		}
	}
	if load.Storage[0].Name != "/" || !strings.Contains(strings.Join(kept, " "), "docker") {
		t.Errorf("storage = %+v", load.Storage)
	}
	past, err := c.GetInstanceHistoryWithResponse(t.Context(), name, &apiv1.GetInstanceHistoryParams{Period: apiv1.LastHour})
	if err != nil || past.JSON200 == nil || past.JSON200.Step != 15 || len(past.JSON200.Series) < 4 {
		t.Errorf("history: %v %+v", err, past)
	}
}

// One container dies for lack of memory, another fails its health check.
func TestAPITellsWhatGoesWrong(t *testing.T) {
	together(t, needs{})
	c, _ := serve(t, t.TempDir())
	greedy, sick := unique("vf-it-oom"), unique("vf-it-sick")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", greedy, sick).Run() })
	dockerCLI(t, "run", "-d", "--name", sick, "--health-cmd", "false", "--health-interval", "1s", "--health-retries", "1", testImage, "sleep", "600")
	// tail keeps the endless line in memory. On a busy node, Docker may miss that the
	// kernel killed it, and then says nothing of the memory: try again.
	for attempt, oom := 0, false; !oom; attempt++ {
		if attempt == 5 {
			t.Fatal("docker never said that the memory ran out")
		}
		_ = exec.Command("docker", "rm", "-f", greedy).Run()
		dockerCLI(t, "run", "-d", "--name", greedy, "--memory", "16m", "--memory-swap", "16m", testImage, "sh", "-c", "sleep 2; tail /dev/zero")
		dockerCLI(t, "wait", greedy)
		oom = strings.TrimSpace(dockerCLI(t, "inspect", "-f", "{{.State.OOMKilled}}", greedy)) == "true"
	}

	find := func(name string) *apiv1.Alert {
		t.Helper()
		resp, err := c.ListAlertsWithResponse(t.Context())
		if err != nil || resp.JSON200 == nil {
			t.Fatalf("alerts: %v %+v", err, resp)
		}
		for _, a := range resp.JSON200.Items {
			if a.Instance == name {
				return &a
			}
		}
		return nil
	}
	await := func(name string, present bool) *apiv1.Alert {
		t.Helper()
		for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if a := find(name); (a != nil) == present {
				return a
			}
		}
		t.Fatalf("alert about %s: want %v", name, present)
		return nil
	}
	if a := await(greedy, true); a.Kind != apiv1.AlertStopped || a.Reason != apiv1.ReasonOutOfMemory {
		t.Errorf("out of memory: %+v", a)
	}
	if a := await(sick, true); a.Kind != apiv1.AlertHealth {
		t.Errorf("health check: %+v", a)
	}
	dockerCLI(t, "rm", "-f", greedy, sick)
	await(greedy, false)
	await(sick, false)
}

func TestAPIForcesAStop(t *testing.T) {
	together(t, needs{})
	c, _ := serve(t, t.TempDir())
	ctx := t.Context()
	name := unique("vf-it-force")
	// Nothing tells a first process to stop when it does not listen.
	made, err := c.CreateInstanceWithResponse(ctx, &apiv1.CreateInstanceParams{}, apiv1.InstanceCreate{
		Name: name, Type: apiv1.TypeContainer, Image: testImage, Command: []string{"sleep", "600"},
	})
	if err != nil {
		t.Fatal(err)
	}
	await(t, c, made.JSON202, made.JSONDefault)
	t.Cleanup(func() { dockerCLI(t, "rm", "-f", name) })
	stop := func(seconds int) *apiv1.Operation {
		t.Helper()
		resp, err := c.StopInstanceWithResponse(ctx, name, &apiv1.StopInstanceParams{Timeout: &seconds})
		if err != nil || resp.JSON202 == nil {
			t.Fatalf("stop: %v %+v", err, resp)
		}
		return resp.JSON202
	}
	first := stop(300)
	time.Sleep(2 * time.Second) // docker is waiting by now
	began := time.Now()
	forced := stop(0)
	if op := await(t, c, forced, nil); op.Id != first.Id || time.Since(began) > 30*time.Second {
		t.Errorf("operation %+v after %s, want %s", op, time.Since(began), first.Id)
	}
	if state := dockerCLI(t, "inspect", "--format", "{{.State.Running}}", name); strings.TrimSpace(state) != "false" {
		t.Errorf("running = %s", state)
	}
}

// Without a choice, two containers find each other by their names.
func TestAPIContainersReachEachOtherByName(t *testing.T) {
	t.Parallel()
	c, _ := serve(t, t.TempDir())
	db, web := unique("db"), unique("web")
	for _, name := range []string{db, web} {
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
		created, err := c.CreateInstanceWithResponse(t.Context(), nil, apiv1.InstanceCreate{
			Name: name, Type: apiv1.TypeContainer, Image: testImage,
			Command: []string{"sh", "-c", "echo hello > /tmp/index.html; exec httpd -f -p 80 -h /tmp"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if op := await(t, c, created.JSON202, created.JSONDefault); op.Status != apiv1.OperationSucceeded {
			t.Fatalf("create %s = %+v", name, op)
		}
	}
	var page []byte
	var err error
	for range 40 { // its program has just started
		if page, err = exec.CommandContext(t.Context(), "docker", "exec", web, "wget", "-q", "-T", "3", "-O", "-", "http://"+db).Output(); err == nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err != nil || strings.TrimSpace(string(page)) != "hello" {
		t.Errorf("%s from %s = %q %v", db, web, page, err)
	}
}

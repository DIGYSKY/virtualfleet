package core

import (
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job/jobtest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// sandbox makes a project with a VM of its own, named shop.
func (n *node) sandbox() {
	n.t.Helper()
	p, err := n.CreateProject(n.t.Context(), ProjectRequest{Name: "shop", VM: &HomeRequest{Memory: 3 << 30}})
	if err != nil {
		n.t.Fatal(err)
	}
	if p.VM == nil || p.VM.Name != "shop-vm" || p.VM.Group != "shop" {
		n.t.Fatalf("project = %+v", p)
	}
}

// add deploys a repository in this project, and waits for its first version.
func (n *node) add(f *sourcetest.Forge, name string, files map[string]string, req AppRequest) App {
	n.t.Helper()
	f.Repository(name, files)
	req.Project, req.Name, req.Repository, req.Trigger = "shop", name, new(f.URL+"/"+name), new(store.Manual)
	if _, err := n.CreateApp(n.t.Context(), req); err != nil {
		n.t.Fatal(err)
	}
	return n.settled(name, 1)
}

func TestProjectInItsOwnVM(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	site := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "from the VM") })} //nolint:gosec // a test
	l, err := net.Listen("tcp", "127.0.0.1:0")                                                                                                //nolint:noctx // it answers at once
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = site.Serve(l) }()
	t.Cleanup(func() { _ = site.Close() })
	port := uint16(l.Addr().(*net.TCPAddr).Port) //nolint:gosec // a port
	n.innerCtrs.SetAddress("127.0.0.1")

	n.sandbox()
	if spec := n.get("shop-vm").Spec; spec.Memory != 3<<30 || spec.VCPU != 2 || len(spec.Inside) != 2 || !spec.Nested {
		t.Errorf("spec = %+v", spec)
	}
	a := n.add(f, "web", map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{Port: &port, Domain: "shop.example.org"})
	if a.Live == nil || a.Live.Error != "" || a.Instance == nil || a.Instance.Name != "shop-vm/web" {
		t.Fatalf("app = %+v, latest = %+v, log:\n%s", a, a.Latest, n.log(1))
	}
	if len(n.ctrs.Builds()) != 0 || len(n.innerCtrs.Builds()) != 1 || n.ctrs.Get("web") != nil {
		t.Error("something of the project is on the node")
	}
	if b := n.innerCtrs.Builds()[0]; b.Memory != 0 || b.VCPU != 0 {
		t.Errorf("the VM is the limit: %+v", b)
	}

	// The node passes the visitors on.
	e, err := n.Entrypoint(t.Context(), "web")
	if err != nil || e.Target != "shop-vm/web" {
		t.Fatalf("entrypoint = %+v %v", e, err)
	}
	n.eventually("an answer through the VM", func() bool {
		return slices.ContainsFunc(n.vms.Crossed(), func(c string) bool { return c == "shop-vm "+l.Addr().String() })
	})
	n.eventually("a healthy backend", func() bool {
		e, err := n.Entrypoint(t.Context(), "web")
		return err == nil && len(e.Instances) == 1 && e.Instances[0].Role == Receiving
	})

	// The VM goes away with the project only.
	_, err = n.Act(t.Context(), ActionRequest{Name: "shop-vm", Action: instance.Delete})
	n.refuses(instance.CodeInUse, "delete the project", err)
	n.refuses(instance.CodeInUse, "", n.DeleteProject(t.Context(), "shop"))
	n.wait(n.DeleteApp(t.Context(), "web", false))
	n.eventually("the end of the image", func() bool {
		list, _ := n.agent.StoredImages(t.Context(), n.homeOfShop())
		return len(list) == 0
	})
	n.create("shop-vm/other")
	n.refuses(instance.CodeInUse, "shop-vm/other", n.DeleteProject(t.Context(), "shop"))
	n.act(instance.Delete, "shop-vm/other")
	if err := n.DeleteProject(t.Context(), "shop"); err != nil {
		t.Fatal(err)
	}
	n.eventually("the end of the VM", func() bool { return n.machines() == "" })
}

func (n *node) homeOfShop() instance.Managed {
	n.t.Helper()
	p, err := n.findProject(n.t.Context(), "shop")
	if err != nil {
		n.t.Fatal(err)
	}
	h, err := n.homeAt(n.t.Context(), p.Name, p.VMID)
	if err != nil {
		n.t.Fatal(err)
	}
	return h.in
}

const riskyFile = `
services:
  web:
    build: .
    privileged: true
    volumes: ["/etc:/host", "data:/data"]
    depends_on: [db]
  db:
    image: postgres:18
volumes:
  data:
`

func TestComposeInTheVMOfAProject(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.sandbox()
	// No right to give: nothing gets out of the VM.
	a := n.add(f, "web", map[string]string{"compose.yaml": riskyFile, "Dockerfile": "FROM scratch"}, AppRequest{Compose: new("compose.yaml")})
	if a.Live == nil {
		t.Fatalf("latest = %+v, log:\n%s", a.Latest, n.log(1))
	}
	if got := strings.Join(states(a), ", "); !strings.Contains(got, "db: shop-vm/web-db running") || !strings.Contains(got, "web: shop-vm/web-web running") {
		t.Errorf("services = %s", got)
	}
	made := func(engine *drivertest.Fake) int {
		list, _ := engine.Networks(t.Context())
		return len(slices.DeleteFunc(list, func(n instance.Network) bool { return n.ID == "" }))
	}
	if inner, outer := made(n.innerCtrs), made(n.ctrs); inner != 1 || outer != 0 {
		t.Errorf("networks = %d in the VM, %d on the node", inner, outer)
	}
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Errorf("release = %+v, log:\n%s", r, n.log(2))
	}
	n.wait(n.DeleteApp(t.Context(), "web", false))
	n.eventually("the end of the networks", func() bool { return made(n.innerCtrs) == 0 })
}

func TestScriptInTheVMOfAProject(t *testing.T) {
	n, f, port := newNode(t), sourcetest.New(t), listen(t)
	n.innerVMs.SetAddress("127.0.0.1")
	n.innerVMs.OnScript(func(string, jobtest.Script) (string, int) { return "", 0 })
	n.sandbox()
	a := n.add(f, "web", script("mem=1G data=5G port="+port), AppRequest{Script: new("deploy-vm.sh"), Domain: "shop.example.org"})
	if a.Live == nil || a.Live.Error != "" || a.Instance == nil || a.Instance.Name != "shop-vm/web-v1" {
		t.Fatalf("app = %+v, latest = %+v, log:\n%s", a, a.Latest, n.log(1))
	}
	if r := n.release(n.Deploy(t.Context(), "web", "", false)); r.Status != store.ReleaseLive {
		t.Fatalf("release = %+v, log:\n%s", r, n.log(2))
	}
	if got := n.machines(); got != "shop-vm running, shop-vm/web-v1 stopped, shop-vm/web-v2 running" {
		t.Errorf("machines = %s", got)
	}
	if e, err := n.Entrypoint(t.Context(), "web"); err != nil || e.Target != "shop-vm/web-v2" {
		t.Errorf("entrypoint = %+v %v", e, err)
	}
	f.Commit("web", "too much", script("mem=3G port="+port))
	if r := n.release(n.Deploy(t.Context(), "web", "", true)); !strings.Contains(r.Error, "needs less than that") {
		t.Errorf("release = %+v", r)
	}
	plan, err := n.PlanDeleteApp(t.Context(), "web", false)
	if err != nil || !slices.ContainsFunc(plan.Actions, func(a string) bool { return strings.HasPrefix(a, "delete the data disk ") }) {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.wait(n.DeleteApp(t.Context(), "web", false))
	if left, _ := n.innerVMs.Volumes(t.Context()); len(left) != 0 {
		t.Errorf("volumes = %+v", left)
	}
}

func TestNodeWithoutNestedVirtualization(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.vms.ForbidNesting()
	n.sandbox()
	if spec := n.get("shop-vm").Spec; spec.Nested || !slices.Equal(spec.Inside, []instance.Kind{instance.Container}) {
		t.Errorf("spec = %+v", spec)
	}
	f.Repository("web", script("mem=1G"))
	_, err := n.CreateApp(t.Context(), AppRequest{Project: "shop", Name: "web", Repository: new(f.URL + "/web"), Script: new("deploy-vm.sh")})
	n.refuses(instance.CodeInvalid, "nested virtualization", err)
	if a := n.add(f, "site", map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{}); a.Live == nil {
		t.Errorf("latest = %+v", a.Latest)
	}
}

func TestAppWaitsForTheVMOfItsProject(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.innerCtrs.SetDown(instance.Errorf(instance.CodeUnavailable, "still installing"))
	n.sandbox()
	f.Repository("web", map[string]string{"Dockerfile": "FROM scratch"})
	if _, err := n.CreateApp(t.Context(), AppRequest{Project: "shop", Name: "web", Repository: new(f.URL + "/web")}); err != nil {
		t.Fatal(err)
	}
	n.eventually("the wait", func() bool {
		a, err := n.App(t.Context(), "web")
		return err == nil && a.Latest != nil && a.Latest.Status == store.ReleaseBuilding
	})
	n.innerCtrs.SetDown(nil)
	if a := n.settled("web", 1); a.Live == nil || !strings.Contains(n.log(1), "wait for the VM of the project, shop-vm") {
		t.Errorf("latest = %+v, log:\n%s", a.Latest, n.log(1))
	}
}

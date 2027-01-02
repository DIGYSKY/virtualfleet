package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	projectWord = "project"
	appWord     = "app"

	argPrefix    = "arg."
	varPrefix    = "var." // the same, as said for a file of Compose
	secretPrefix = "secret-file."

	logRetry = time.Second // after a stream that broke
)

// app is an app as typed.
type app struct {
	apiv1.AppChange
	project, domain string
	template, line  string // of the catalog, instead of a repository
	plain           bool
}

func (a *app) machine() *apiv1.AppMachineChange {
	if a.Vm == nil {
		a.Vm = &apiv1.AppMachineChange{}
	}
	return a.Vm
}

func setSize(field func(*apiv1.AppMachineChange) **int64) func(*app, string) error {
	return func(a *app, v string) error {
		size, err := units.ParseSize(v)
		*field(a.machine()) = &size
		return err
	}
}

var projectSettings = []keyed[apiv1.ProjectCreate]{
	{"desc", "what it is for", func(p *apiv1.ProjectCreate, v string) error { p.Description = v; return nil }},
	{"isolated", "on when it is absent: its instances have a network of their own, which no other project reaches. \"vfctl set group\" changes it afterwards", func(p *apiv1.ProjectCreate, v string) error {
		on, err := toggle(v)
		if err == nil {
			p.Isolated = new(on == true)
		}
		return err
	}},
	{"vm", "yes, to build and run everything of the project in a VM of its own, instead of the node. It is for good", func(p *apiv1.ProjectCreate, v string) error {
		own, err := toggle(v)
		if own == true {
			ownVM(p)
		}
		return err
	}},
	{"vm.vcpu", "2, the processors of this VM", func(p *apiv1.ProjectCreate, v string) (err error) {
		ownVM(p).Vcpu, err = strconv.Atoi(v)
		return err
	}},
	{"vm.mem", "4G, its memory", func(p *apiv1.ProjectCreate, v string) (err error) {
		ownVM(p).Memory, err = units.ParseSize(v)
		return err
	}},
	{"vm.disk", "40G, its disk", func(p *apiv1.ProjectCreate, v string) (err error) {
		ownVM(p).Disk, err = units.ParseSize(v)
		return err
	}},
	{"vm.ssh-key", "a public key that opens it, or the path of a file of keys", func(p *apiv1.ProjectCreate, v string) error {
		keys, err := readSSHKeys(v)
		if err != nil {
			return err
		}
		if key, ok := keys.(string); ok {
			keys = []string{key}
		}
		return convert(map[string]any{"ssh_keys": keys}, ownVM(p))
	}},
}

func ownVM(p *apiv1.ProjectCreate) *apiv1.ProjectVmCreate {
	if p.Vm == nil {
		p.Vm = &apiv1.ProjectVmCreate{}
	}
	return p.Vm
}

// projectChanges are for a project that exists. "rights+" adds to those it has.
var projectChanges = []keyed[apiv1.ProjectChange]{
	{"desc", "what it is for", func(p *apiv1.ProjectChange, v string) error { p.Description = new(strings.TrimSpace(v)); return nil }},
	{"rights", "what its files of Compose may ask for, separated by commas: privileged, host_paths, docker_socket, host_network, devices, capabilities, node_ports, or none. rights+= adds some", func(p *apiv1.ProjectChange, v string) error {
		rights := apiv1.Rights{}
		if v = strings.TrimSpace(v); v != "" && v != "none" {
			for name := range strings.SplitSeq(v, ",") {
				right := apiv1.Right(strings.TrimSpace(name))
				if !right.Valid() {
					return fmt.Errorf("%q is not a right", name)
				}
				rights = append(rights, right)
			}
		}
		p.Rights = &rights
		return nil
	}},
}

func setYes(field func(*app) **bool) func(*app, string) error {
	return func(a *app, v string) error {
		on, err := toggle(v)
		if err != nil {
			return errors.New("use yes or no")
		}
		*field(a) = new(on.(bool))
		return nil
	}
}

// buildSettings can change later, unlike firstSettings.
var buildSettings = []keyed[app]{
	{"repo", "https://git.example.org/me/shop, a public repository unless forge= opens it", setText(func(a *app) **string { return &a.Repository })},
	{"branch", "the main one by default", setText(func(a *app) **string { return &a.Branch })},
	{"forge", "the access that opens a private repository", setText(func(a *app) **string { return &a.Forge })},
	{"on", "commit (default), tag, release or manual: what makes a new version by itself", func(a *app, v string) error {
		a.Trigger = new(apiv1.Trigger(v))
		if !slices.Contains([]apiv1.Trigger{apiv1.OnCommit, apiv1.OnTag, apiv1.OnRelease, apiv1.OnDemand}, *a.Trigger) {
			return errors.New("use commit, tag, release or manual")
		}
		return nil
	}},
	{"tags", "v*, the tags that count", setText(func(a *app) **string { return &a.Pattern })},
	{"approve", "yes to accept each new version with \"vfctl deploy\", or no (default)", setYes(func(a *app) **bool { return &a.Approve })},
	{"compose", "compose.yaml, a file of Compose instead of a Dockerfile: each service gets its container", setText(func(a *app) **string { return &a.Compose })},
	{"service", "the service of the file of Compose that domain= and listen= are about", setText(func(a *app) **string { return &a.Service })},
	{"script", "deploy-vm.sh, a script instead of a Dockerfile: each version gets a new VM, where it runs once as root", setText(func(a *app) **string { return &a.Script })},
	{"vm.image", "debian-13, the image of these VMs, whatever the script asks for", setText(func(a *app) **string { return &a.machine().Image })},
	{"vm.vcpu", "2, their processors. 0 leaves it to the script", func(a *app, v string) error { return setNumber(&a.machine().Vcpu, v) }},
	{"vm.mem", "4G, their memory. 0 leaves it to the script", setSize(func(m *apiv1.AppMachineChange) **int64 { return &m.Memory })},
	{"vm.disk", "20G, their disk, which goes away with each version. 0 leaves it to the script", setSize(func(m *apiv1.AppMachineChange) **int64 { return &m.Disk })},
	{"vm.data", "20G, the disk that goes from one version to the next, in /data. 0 leaves it to the script", setSize(func(m *apiv1.AppMachineChange) **int64 { return &m.Data })},
	{"vm.net", "the network of these VMs", setText(func(a *app) **string { return &a.machine().Network })},
	{"vm.ssh-key", "a public key that opens them, or the path of a file of keys", func(a *app, v string) error {
		if strings.TrimSpace(v) == "" {
			a.machine().SshKeys = &[]string{}
			return nil
		}
		keys, err := readSSHKeys(v)
		if err != nil {
			return err
		}
		if key, ok := keys.(string); ok {
			keys = []string{key}
		}
		return convert(map[string]any{"ssh_keys": keys}, a.machine())
	}},
	{"dockerfile", "Dockerfile by default, from the root of the repository", setText(func(a *app) **string { return &a.Dockerfile })},
	{"context", "the directory that the build sees, all of the repository by default", setText(func(a *app) **string { return &a.Context })},
	{"stage", "the stage of the Dockerfile to stop at", setText(func(a *app) **string { return &a.Target })},
	{"listen", "8080, the port that the program listens on: it must answer before a version goes online", func(a *app, v string) error {
		return setNumber(&a.Port, v)
	}},
	{"link", "the apps of the catalog that it uses, separated by commas: it receives their variables. data:STATS_ puts STATS_ before their names, and lea@data uses the user lea of this database", readLinks},
	{"keep", "5, how many earlier versions can come back at once. 1 with a script: each one is a VM", func(a *app, v string) error { return setNumber(&a.Keep, v) }},
}

// readLinks reads "data", "data:STATS_" or "lea@data", separated by commas.
func readLinks(a *app, v string) error {
	list := []apiv1.AppLinkCreate{}
	for item := range strings.SplitSeq(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			name, prefix, _ := strings.Cut(item, ":")
			user := ""
			if at := strings.LastIndex(name, "@"); at >= 0 {
				user, name = name[:at], name[at+1:]
			}
			list = append(list, apiv1.AppLinkCreate{App: name, Prefix: prefix, User: user})
		}
	}
	a.Links = &list
	return nil
}

// laterSettings also have what is only for an app that exists.
var laterSettings = append(slices.Clone(buildSettings), keyed[app]{
	"paused", "yes to stop deploying by itself for a while, or no to go on", setYes(func(a *app) **bool { return &a.Paused }),
})

var firstSettings = []keyed[app]{
	{"project", "the project that it belongs to", func(a *app, v string) error { a.project = v; return nil }},
	{"template", "postgresql, an app of the catalog instead of a repository: see \"vfctl catalog\". Its settings are var.NAME=", func(a *app, v string) error { a.template = v; return nil }},
	{"version", "18, the major version of this app. The usual one by default", func(a *app, v string) error { a.line = v; return nil }},
	{"domain", "shop.example.org, to publish it there once it is online", func(a *app, v string) error { a.domain = v; return nil }},
	{"tls", "auto (default) for a certificate from Let's Encrypt, or off", func(a *app, v string) error {
		if v != "auto" && v != "off" {
			return errors.New("use auto or off")
		}
		a.plain = v == "off"
		return nil
	}},
}

const buildHelp = "  arg.NAME=          an argument of the build (repeatable). With compose= or script=, var.NAME= is one of its variables\n" +
	"  secret-file.NAME=  a file that holds a secret of the build, for RUN --mount=type=secret,id=NAME, or a secret variable (repeatable)\n" +
	"  shared-secret.NAME=SECRET  the same, with the value of a secret of its project (repeatable). For a variable of the container: env-secret.NAME=SECRET"

// readApp takes what is about the build. The rest is left.
func readApp(settings []keyed[app], args []string, change bool) (a app, rest []string, err error) {
	var ours []string
	for _, arg := range args {
		key, value, _ := strings.Cut(arg, "=")
		if rest, ok := strings.CutPrefix(key, varPrefix); ok {
			key = argPrefix + rest
		}
		if name, ok := strings.CutPrefix(key, argPrefix); ok {
			err = putVariable(&a.Args, name, value, change, func(v string) (string, error) { return v, nil })
		} else if name, ok := strings.CutPrefix(key, secretPrefix); ok {
			err = putVariable(&a.Secrets, name, value, change, readSecret)
		} else if name, ok := strings.CutPrefix(key, sharedSecretPrefix); ok {
			err = putVariable(&a.SharedSecrets, name, value, change, func(v string) (string, error) {
				if v == "" {
					return "", errors.New("give the name of a secret of its project")
				}
				return v, nil
			})
		} else if slices.ContainsFunc(settings, func(s keyed[app]) bool { return s.key == key }) {
			ours = append(ours, arg)
		} else {
			rest = append(rest, arg)
		}
		if err != nil {
			return a, nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return a, rest, apply(settings, &a, ours)
}

func putVariable(to *map[string]*string, name, value string, change bool, read func(string) (string, error)) error {
	if *to == nil {
		*to = map[string]*string{}
	}
	if removed, ok := strings.CutSuffix(name, "-"); ok && change {
		(*to)[removed] = nil
		return nil
	}
	if _, again := (*to)[name]; again {
		return errors.New("it is given twice")
	}
	v, err := read(value)
	(*to)[name] = &v
	return err
}

func addProject(cmd *cobra.Command, c *change, args []string) error {
	body := apiv1.ProjectCreate{Name: args[0]}
	if err := apply(projectSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if c.dryRun {
		return usageError{errors.New("a project has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CreateProjectWithResponse(cmd.Context(), body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON201 == nil {
		return errAnswer
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON201, func(w io.Writer) {
		if vm := resp.JSON201.Vm; vm != nil {
			_, _ = fmt.Fprintf(w, "everything of it will run in the VM %s, which takes a few minutes to get ready\n", vm.Name)
		}
		if !resp.JSON201.Isolated && (body.Isolated == nil || *body.Isolated) {
			_, _ = fmt.Fprintf(w, "the group %s was already there, and is not isolated: \"vfctl set group %s isolated=on\" does it\n", body.Name, body.Name)
		}
		_, _ = fmt.Fprintf(w, "project %s created: add an app with \"vfctl add app NAME project=%s repo=ADDRESS\"\n", body.Name, body.Name)
	})
}

func changeProject(cmd *cobra.Command, c *change, args []string) error {
	args = slices.Clone(args)
	more := false
	for i, arg := range args {
		if value, found := strings.CutPrefix(arg, "rights+="); found && i > 0 {
			more, args[i] = true, "rights="+value
		} else if arg == "desc=" || arg == "rights=" { // nothing is a choice too
			args[i] += " "
		}
	}
	var body apiv1.ProjectChange
	if err := apply(projectChanges, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if c.dryRun {
		return usageError{errors.New("a project has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	if more {
		resp, err := api.GetProjectWithResponse(cmd.Context(), args[0])
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		if resp.JSON200 == nil {
			return errAnswer
		}
		*body.Rights = append(*body.Rights, resp.JSON200.Rights...)
	}
	resp, err := api.ChangeProjectWithResponse(cmd.Context(), args[0], body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "project %s changed\n", args[0])
		if body.Rights != nil && resp.JSON200 != nil {
			_, _ = fmt.Fprintf(w, "its files of Compose may ask for: %s, from their next version\n", cmp.Or(joinRights(resp.JSON200.Rights), "nothing special"))
		}
	})
}

func joinRights(list apiv1.Rights) string {
	names := make([]string, len(list))
	for i, r := range list {
		names[i] = string(r)
	}
	return strings.Join(names, ",")
}

func getProjects(ctx context.Context, api *client.Client) (*apiv1.ProjectList, error) {
	resp, err := api.ListProjectsWithResponse(ctx)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, errAnswer
	}
	return resp.JSON200, nil
}

func deleteProject(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	if dryRun {
		resp, err := api.GetProjectWithResponse(ctx, name)
		if err != nil {
			return nil, client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return nil, err
		}
		if resp.JSON200 != nil && len(resp.JSON200.Apps) > 0 {
			return nil, fmt.Errorf("the project %q still has apps: delete them first", name)
		}
		plan := &apiv1.Plan{Actions: []string{"delete the project " + name}}
		if resp.JSON200 != nil && resp.JSON200.Vm != nil {
			plan.Actions = append(plan.Actions, "delete its VM "+resp.JSON200.Vm.Name+", with everything in it")
		}
		return plan, nil
	}
	resp, err := api.DeleteProjectWithResponse(ctx, name)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return nil, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func listProjects(cmd *cobra.Command, api *client.Client, out *output) error {
	list, err := getProjects(cmd.Context(), api)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"PROJECT", "APPS", "NETWORK", "VM", "RIGHTS", "DESCRIPTION"}}
		for _, p := range list.Items {
			var names []string
			for _, a := range p.Apps {
				names = append(names, a.Name)
			}
			vm := ""
			if p.Vm != nil {
				vm = p.Vm.Name
			}
			network := "shared"
			if p.Isolated {
				network = "isolated"
			}
			rows = append(rows, []string{p.Name, strings.Join(names, ", "), network, vm, joinRights(p.Rights), p.Description})
		}
		table(w, rows)
	})
}

func listApps(cmd *cobra.Command, api *client.Client, out *output) error {
	list, err := getProjects(cmd.Context(), api)
	if err != nil {
		return err
	}
	apps := []apiv1.App{}
	for _, p := range list.Items {
		apps = append(apps, p.Apps...)
	}
	object := struct {
		Items []apiv1.App `json:"items"`
	}{apps}
	return out.print(cmd.OutOrStdout(), object, func(w io.Writer) {
		rows := [][]string{{"APP", "PROJECT", "STATE", "ONLINE", "LAST", "FOLLOWS", "REPOSITORY"}}
		for _, a := range apps {
			online, last := "", ""
			if a.Live != nil {
				online = label(*a.Live)
			}
			if a.Latest != nil {
				last = strconv.Itoa(a.Latest.Number) + " " + string(a.Latest.Status)
			}
			from := a.Repository
			if a.Template != "" {
				from = "the catalog: " + a.Template
			}
			rows = append(rows, []string{a.Name, a.Project, string(a.State), online, last, follows(a), from})
		}
		table(w, rows)
	})
}

// follows says what makes a new version of an app.
func follows(a apiv1.App) string {
	if a.Template != "" {
		out := "version " + a.Line
		for _, u := range a.Updates {
			out += ", " + u.Version + " is there"
		}
		return out
	}
	out := a.Branch
	switch a.Trigger {
	case apiv1.OnTag, apiv1.OnRelease:
		out = strings.TrimSpace(string(a.Trigger) + "s " + a.Pattern)
	case apiv1.OnDemand:
		out += ", by hand"
	}
	switch {
	case a.Paused:
		out += ", paused"
	case a.RepositoryError != "":
		out += ", cannot be read: " + clean(a.RepositoryError)
	case a.Offer != nil:
		out += ", new version to accept: " + cmp.Or(a.Offer.Tag, a.Offer.Commit[:min(7, len(a.Offer.Commit))])
	}
	return out
}

// label names a release by its number and its commit.
func label(r apiv1.Release) string {
	if r.Commit == "" && r.Tag != "" {
		return strconv.Itoa(r.Number) + " (" + r.Tag + ")"
	}
	if len(r.Commit) < 7 {
		return strconv.Itoa(r.Number)
	}
	return strconv.Itoa(r.Number) + " (" + r.Commit[:7] + ")"
}

func addApp(cmd *cobra.Command, c *change, args []string) error {
	a, rest, err := readApp(slices.Concat(firstSettings, buildSettings), args[1:], false)
	if err != nil {
		return usageError{err}
	}
	if a.template != "" {
		return installApp(cmd, c, args[0], a, rest)
	}
	if a.project == "" || a.Repository == nil {
		return usageError{errors.New("an app needs project= and repo=, or template= for one of the catalog")}
	}
	if a.line != "" {
		return usageError{errors.New("version= goes with template=")}
	}
	ctr := apiv1.InstanceCreate{Type: apiv1.TypeContainer}
	if slices.ContainsFunc(rest, func(arg string) bool { return strings.HasPrefix(arg, "image=") || strings.HasPrefix(arg, "group=") }) {
		return usageError{errors.New("the image comes from the repository, and the group from the project")}
	}
	if err := applyParams(&ctr, rest); err != nil {
		return usageError{err}
	}
	if c.dryRun {
		given := maps.Clone(ctr.EnvSecrets)
		if given == nil {
			given = map[string]string{}
		}
		maps.Copy(given, ctr.Env)
		return outline(cmd, c, a, given)
	}
	body := apiv1.AppCreate{
		Name: args[0], Repository: *a.Repository, Branch: a.Branch, Compose: a.Compose, Service: a.Service, Script: a.Script, Vm: a.Vm, Dockerfile: a.Dockerfile, Context: a.Context, Target: a.Target,
		Port: a.Port, Keep: a.Keep, Args: a.Args, Secrets: a.Secrets, SharedSecrets: a.SharedSecrets, Forge: a.Forge, Trigger: a.Trigger, Pattern: a.Pattern, Approve: a.Approve, Links: a.Links, Domain: a.domain, Https: new(!a.plain),
	}
	if err := convert(ctr, &body.Settings); err != nil {
		return err
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CreateAppWithResponse(cmd.Context(), a.project, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON201 == nil {
		return errAnswer
	}
	if resp.JSON201.Latest == nil {
		return c.out.print(cmd.OutOrStdout(), resp.JSON201, func(w io.Writer) {
			_, _ = fmt.Fprintf(w, "app %s created: it will be deployed with the first %s\n", args[0], resp.JSON201.Trigger)
		})
	}
	return c.deployed(cmd, api, args[0], *resp.JSON201.Latest)
}

// outline says what the repository offers to deploy.
func outline(cmd *cobra.Command, c *change, a app, given map[string]string) error {
	text := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.OutlineRepositoryWithResponse(cmd.Context(), apiv1.OutlineRequest{
		Repository: *a.Repository, Forge: text(a.Forge), Branch: text(a.Branch), Compose: text(a.Compose),
	})
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errAnswer
	}
	o := *resp.JSON200
	return c.out.print(cmd.OutOrStdout(), o, func(w io.Writer) {
		rows := [][]string{{"dockerfiles", cmp.Or(strings.Join(o.Dockerfiles, ", "), "none")}, {"files of Compose", cmp.Or(strings.Join(o.ComposeFiles, ", "), "none")}}
		for _, s := range o.Scripts {
			line := s.File
			if asks := asksFor(apiv1.AppMachine{Image: s.Image, Vcpu: s.Vcpu, Memory: s.Memory, Disk: s.Disk, Data: s.Data}, s.Port); asks != "" {
				line += ", which asks for " + asks
			}
			if s.Problem != "" {
				line += ", which cannot be used: " + s.Problem
			}
			rows = append(rows, []string{"script for a VM", clean(line)})
		}
		if o.Compose == "" && text(a.Script) == "" || text(a.Dockerfile) != "" {
			file := cmp.Or(text(a.Dockerfile), path.Join(text(a.Context), "Dockerfile"))
			i := slices.IndexFunc(o.Images, func(i apiv1.OutlineImage) bool { return i.File == path.Clean(file) })
			if i < 0 && text(a.Dockerfile) == "" && len(o.Images) > 0 {
				i = 0
			}
			if i >= 0 {
				rows = append(rows, imageRows(o.Images[i], a, given)...)
			}
		}
		for _, s := range o.Services {
			from := s.Image
			if s.Builds {
				from = "built here"
			}
			for _, port := range s.Ports {
				from += ", " + strconv.Itoa(port)
			}
			rows = append(rows, []string{"service", clean(s.Name + ": " + from)})
		}
		for _, v := range o.Variables {
			switch {
			case v.Required && a.Args[v.Name] == nil && a.Secrets[v.Name] == nil:
				rows = append(rows, []string{"variable", v.Name + ", to give with var." + v.Name + "= or secret-file." + v.Name + "="})
			case !v.Required:
				rows = append(rows, []string{"variable", clean(v.Name + "=" + v.Default)})
			}
		}
		for _, n := range o.Needs {
			rows = append(rows, []string{"right", clean(string(n.Right) + ", for " + n.Service + ": " + n.What)})
		}
		for _, n := range o.Notes {
			rows = append(rows, []string{"note", clean(compose.Note{Code: compose.NoteCode(n.Code), Service: n.Service, What: n.What}.String())})
		}
		if o.Problem != "" {
			rows = append(rows, []string{"problem", clean(o.Problem)})
		}
		table(w, rows)
	})
}

// asksFor writes the resources of a VM as a script would.
func asksFor(m apiv1.AppMachine, port int) string {
	var out []string
	add := func(key, value string, there bool) {
		if there {
			out = append(out, key+"="+value)
		}
	}
	add("image", m.Image, m.Image != "")
	add("vcpu", strconv.Itoa(m.Vcpu), m.Vcpu != 0)
	add("mem", units.FormatSize(m.Memory), m.Memory != 0)
	add("disk", units.FormatSize(m.Disk), m.Disk != 0)
	add("data", units.FormatSize(m.Data), m.Data != 0)
	add("net", m.Network, m.Network != "")
	add("port", strconv.Itoa(port), port != 0)
	return strings.Join(out, " ")
}

// convert keeps what two objects of the API have in common.
func convert(from, to any) error {
	data, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, to)
}

func changeApp(cmd *cobra.Command, c *change, args []string) error {
	for i, arg := range args[1:] {
		for _, key := range []string{"link", "branch", "service", "dockerfile", "context", "stage", "forge", "tags", "vm.image", "vm.net", "vm.ssh-key"} { // back to the default
			if arg == key+"=" {
				args = slices.Clone(args)
				args[i+1] = arg + " "
			}
		}
	}
	a, rest, err := readApp(laterSettings, args[1:], true)
	if err != nil {
		return usageError{err}
	}
	if len(rest) > 0 {
		key, _, _ := strings.Cut(rest[0], "=")
		if strings.HasPrefix(key, "vm.") {
			return usageError{fmt.Errorf("unknown setting %q of the VMs of an app: use vm.image, vm.vcpu, vm.mem, vm.disk, vm.data, vm.net or vm.ssh-key", key)}
		}
		return usageError{fmt.Errorf("%q is not about the build of an app: its container changes with \"vfctl set ctr %s\", and its domain with \"vfctl set entrypoint %s\"", key, args[0], args[0])}
	}
	if len(args) < 2 {
		return usageError{errors.New("the name and what to change are required")}
	}
	if c.dryRun {
		return usageError{errors.New("nothing changes before the next version: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.ChangeAppWithResponse(cmd.Context(), args[0], a.AppChange)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "app %s changed, from its next version: see \"vfctl deploy %s\"\n", args[0], args[0])
	})
}

func (c *change) deleteApp(cmd *cobra.Command, name string, keepVolumes bool) error {
	return remove(cmd, c, c.yes, name, func(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
		resp, err := api.DeleteAppWithResponse(ctx, name, &apiv1.DeleteAppParams{KeepVolumes: keepVolumes, DryRun: dryRun})
		if err != nil {
			return nil, client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return nil, err
		}
		if resp.JSON202 != nil && !c.noWait {
			op, err := follow(ctx, api, *resp.JSON202)
			if err != nil {
				return nil, err
			}
			if op.Status == apiv1.OperationFailed {
				return nil, fmt.Errorf("the app is gone, but not all that it ran: %s", op.Error)
			}
		}
		return resp.JSON200, nil
	})
}

func getReleases(ctx context.Context, api *client.Client, name string) ([]apiv1.Release, error) {
	resp, err := api.ListReleasesWithResponse(ctx, name)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, errAnswer
	}
	return resp.JSON200.Items, nil
}

func showApp(cmd *cobra.Command, api *client.Client, out *output, name string) error {
	resp, err := api.GetAppWithResponse(cmd.Context(), name)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	releases, err := getReleases(cmd.Context(), api, name)
	if err != nil {
		return err
	}
	a := *resp.JSON200
	object := struct {
		apiv1.App
		Releases []apiv1.Release `json:"releases"`
	}{a, releases}
	return out.print(cmd.OutOrStdout(), object, func(w io.Writer) {
		rows := [][]string{{"name", a.Name}, {"project", a.Project}, {"follows", follows(a)}}
		add := func(label, value string) {
			if value != "" {
				rows = append(rows, []string{label, value})
			}
		}
		add("repository", a.Repository)
		add("template", a.Template)
		for _, l := range a.Links {
			name := l.App
			if l.User != "" {
				name = l.User + "@" + name
			}
			add("uses", name+": "+strings.Join(l.Variables, ", "))
		}
		add("used by", strings.Join(a.UsedBy, ", "))
		add("access", a.Forge)
		if p := a.Preview; p != nil {
			add("preview", describePreview(*p))
			add("address", p.Address)
		}
		if a.Previews {
			add("pull requests", "shown, see \"vfctl previews "+a.Name+"\"")
		}
		if a.Approve {
			add("new versions", "wait for \"vfctl deploy "+a.Name+"\"")
		}
		if len(a.Suggestions) > 0 {
			add("suggestions", fmt.Sprintf("%d, see \"vfctl suggestions %s\"", len(a.Suggestions), a.Name))
		}
		if a.Template == "" {
			add("compose", a.Compose)
		}
		add("published service", a.Service)
		add("script", a.Script)
		if a.Vm != nil {
			add("VM, by choice", asksFor(*a.Vm, 0))
		}
		add("dockerfile", a.Dockerfile)
		add("context", a.Context)
		add("stage", a.Target)
		for _, name := range slices.Sorted(maps.Keys(a.Args)) {
			add(map[bool]string{true: "variable", false: "argument"}[a.Compose != "" || a.Script != ""], name+"="+a.Args[name])
		}
		add("secrets", strings.Join(a.SecretNames, ", "))
		for _, name := range slices.Sorted(maps.Keys(a.SharedSecrets)) {
			add("shared secret", name+": "+a.SharedSecrets[name])
		}
		if a.Port != 0 {
			add("listens on", strconv.Itoa(a.Port))
		}
		add("keeps", strconv.Itoa(a.Keep)+" earlier versions")
		for _, s := range a.Services {
			add("container", strings.TrimSpace(s.Name+": "+cmp.Or(s.Instance, "none")+", "+string(s.State)+" "+string(s.Health)))
		}
		what := "container"
		if a.Script != "" {
			what = "VM"
		}
		if a.Instance == "" {
			add(what, "none")
		} else if len(a.Services) == 0 {
			add(what, strings.TrimSpace(a.Instance+", "+string(a.State)+" "+string(a.Health)))
		}
		if a.Domain != "" {
			add("domain", a.Domain+", once it is online")
		}
		table(w, rows)
		_, _ = fmt.Fprintln(w)
		rows = [][]string{{"VERSION", "STATUS", "CREATED", "BY", "COMMIT", "MESSAGE"}}
		for _, r := range releases {
			text := r.Message
			if r.Restores != 0 {
				text = fmt.Sprintf("back to %d: %s", r.Restores, r.Message)
			}
			if r.Error != "" {
				text = r.Error
			}
			commit := r.Commit[:min(7, len(r.Commit))]
			if a.Template != "" {
				commit = r.Tag
			}
			rows = append(rows, []string{
				strconv.Itoa(r.Number), string(r.Status), moment(&r.CreatedAt), describeActor(r.Actor), commit, text,
			})
		}
		table(w, rows)
	})
}

func isOver(s apiv1.ReleaseStatus) bool {
	return s != apiv1.ReleaseWaiting && s != apiv1.ReleaseBuilding && s != apiv1.ReleaseDeploying
}

// deployed follows a release until its end.
func (c *change) deployed(cmd *cobra.Command, api *client.Client, name string, r apiv1.Release) error {
	stdout := cmd.OutOrStdout()
	if c.noWait {
		return c.out.print(stdout, r, func(w io.Writer) {
			_, _ = fmt.Fprintf(w, "version %d of %s requested: see \"vfctl deploy-log %s\"\n", r.Number, name, name)
		})
	}
	to := stdout
	if c.out != outputText {
		to = cmd.ErrOrStderr() // the result alone goes to a program
	}
	r, err := followRelease(cmd.Context(), api, name, r.Number, to)
	if err != nil {
		if cmd.Context().Err() != nil {
			return fmt.Errorf("no longer waiting, but the version %d of %s goes on in the server", r.Number, name)
		}
		return err
	}
	if err := c.out.print(stdout, r, func(w io.Writer) {
		if r.Status == apiv1.ReleaseLive {
			_, _ = fmt.Fprintf(w, "version %d of %s is online\n", r.Number, name)
		}
	}); err != nil {
		return err
	}
	switch r.Status {
	case apiv1.ReleaseLive, apiv1.ReleasePrevious:
		return nil
	case apiv1.ReleaseSkipped:
		return fmt.Errorf("version %d of %s was skipped: a later one took its place", r.Number, name)
	case apiv1.ReleaseCanceled:
		return fmt.Errorf("version %d of %s was canceled", r.Number, name)
	default:
		if r.AsksMore {
			return fmt.Errorf("version %d of %s failed: %s. If you agree, use \"vfctl deploy %s --accept\"", r.Number, name, r.Error, name)
		}
		if len(r.Missing) > 0 {
			project := "PROJECT"
			if resp, err := api.GetAppWithResponse(cmd.Context(), name); err == nil && resp.JSON200 != nil {
				project = resp.JSON200.Project
			}
			return fmt.Errorf("version %d of %s failed: %s. If you agree, use \"vfctl set project %s rights+=%s\", then \"vfctl deploy %s\"",
				r.Number, name, r.Error, project, joinRights(r.Missing), name)
		}
		return fmt.Errorf("version %d of %s failed: %s", r.Number, name, r.Error)
	}
}

// followRelease writes the log of a release as it comes.
func followRelease(ctx context.Context, api *client.Client, name string, number int, to io.Writer) (apiv1.Release, error) {
	last := ""
	for {
		broken := api.ReleaseLog(ctx, name, number, last, func(id string, l apiv1.LogLine) {
			last = id
			_, _ = fmt.Fprintln(to, clean(l.Text))
		})
		releases, err := getReleases(ctx, api, name)
		if err != nil {
			return apiv1.Release{Number: number}, err
		}
		i := slices.IndexFunc(releases, func(r apiv1.Release) bool { return r.Number == number })
		if i < 0 {
			return apiv1.Release{Number: number}, fmt.Errorf("%s has no version %d", name, number)
		}
		var failure *client.Error
		if isOver(releases[i].Status) && broken == nil || errors.As(broken, &failure) {
			return releases[i], broken
		}
		select {
		case <-ctx.Done():
			return releases[i], ctx.Err()
		case <-time.After(logRetry):
		}
	}
}

func newDeployCommand() *cobra.Command {
	var c change
	var accept bool
	cmd := &cobra.Command{
		Use:   "deploy APP [commit=COMMIT]",
		Short: "Build the last commit, tag or release of an app and put it online",
		Long: "Build the last commit, tag or release that an app follows, or the given commit, and put it online.\n" +
			"The version online stays until the new one is ready, and comes back if it fails. With a script that has\n" +
			"a data disk, it stops while the new one is made.\n\n" +
			"Who is not an administrator may only give one of the last 1000 commits of its branch, or one of the\n" +
			"tags that it follows.",
		Example: "  vfctl deploy shop\n  vfctl deploy shop --accept\n  vfctl deploy shop --no-wait",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := apiv1.Deployment{Accept: accept}
			if err := apply([]keyed[apiv1.Deployment]{{"commit", "", func(d *apiv1.Deployment, v string) error { d.Commit = v; return nil }}}, &body, args[1:]); err != nil {
				return usageError{err}
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			resp, err := api.DeployAppWithResponse(cmd.Context(), args[0], body)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON202 == nil {
				return errAnswer
			}
			return c.deployed(cmd, api, args[0], *resp.JSON202)
		},
		ValidArgsFunction: completeOneApp(&c.conn),
	}
	c.addWaitFlags(cmd)
	cmd.Flags().BoolVar(&accept, "accept", false, "give its VM all that its script asks for, now and later")
	return cmd
}

// addWaitFlags is for what has no plan.
func (c *change) addWaitFlags(cmd *cobra.Command) {
	c.conn.addFlags(cmd)
	c.out.addFlag(cmd)
	cmd.Flags().BoolVar(&c.noWait, "no-wait", false, "do not wait for the end")
}

func parseVersion(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, usageError{fmt.Errorf("%q is not the number of a version", s)}
	}
	return n, nil
}

func newRollbackCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "rollback APP [VERSION]",
		Short: "Put an earlier version of an app back online",
		Long: "Put an earlier version of an app back online, the one before by default.\n" +
			"The settings of its container stay as they are today, and so does its data.",
		Example: "  vfctl rollback shop\n  vfctl rollback shop 12",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			number := 0
			if len(args) == 2 {
				var err error
				if number, err = parseVersion(args[1]); err != nil {
					return err
				}
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			if number == 0 {
				releases, err := getReleases(cmd.Context(), api, args[0])
				if err != nil {
					return err
				}
				if number = before(releases); number == 0 {
					return fmt.Errorf("%s has no earlier version to go back to", args[0])
				}
			}
			resp, err := api.RestoreReleaseWithResponse(cmd.Context(), args[0], number)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON202 == nil {
				return errAnswer
			}
			return c.deployed(cmd, api, args[0], *resp.JSON202)
		},
		ValidArgsFunction: completeOneApp(&c.conn),
	}
	c.addWaitFlags(cmd)
	return cmd
}

// before finds the version before the one online. Going back twice goes back
// further, not to what was just left.
func before(releases []apiv1.Release) int {
	live := slices.IndexFunc(releases, func(r apiv1.Release) bool { return r.Status == apiv1.ReleaseLive })
	if live < 0 {
		return 0
	}
	origin := releases[live].Number
	if releases[live].Restores != 0 {
		origin = releases[live].Restores
	}
	for _, r := range releases {
		if r.Status == apiv1.ReleasePrevious && r.Number < origin && r.Restores == 0 && (r.Commit != releases[live].Commit || r.Tag != releases[live].Tag) {
			return r.Number
		}
	}
	return 0
}

func newCancelCommand() *cobra.Command {
	var conn connection
	var out output
	cmd := &cobra.Command{
		Use:     "cancel APP [VERSION]",
		Short:   "Give up the version of an app that is being built, or that waits",
		Example: "  vfctl cancel shop",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			var number int
			if len(args) == 2 {
				if number, err = parseVersion(args[1]); err != nil {
					return err
				}
			} else {
				releases, err := getReleases(cmd.Context(), api, args[0])
				if err != nil {
					return err
				}
				for _, r := range releases { // the oldest is the one being built
					if r.Status == apiv1.ReleaseWaiting || r.Status == apiv1.ReleaseBuilding {
						number = r.Number
					}
				}
				if number == 0 {
					return fmt.Errorf("no version of %s is being built, nor waits", args[0])
				}
			}
			resp, err := api.CancelReleaseWithResponse(cmd.Context(), args[0], number)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return out.print(cmd.OutOrStdout(), resp.JSON202, func(w io.Writer) { _, _ = fmt.Fprintf(w, "version %d of %s canceled\n", number, args[0]) })
		},
		ValidArgsFunction: completeOneApp(&conn),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}

func newDeployLogCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "deploy-log APP [VERSION]",
		Short:   "Show how a version was built and put online, the last one by default",
		Example: "  vfctl deploy-log shop\n  vfctl deploy-log shop 12",
		Long:    "Show how a version was built and put online, the last one by default. It goes on until the end of the version.",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			var number int
			if len(args) == 2 {
				if number, err = parseVersion(args[1]); err != nil {
					return err
				}
			} else {
				releases, err := getReleases(cmd.Context(), api, args[0])
				if err != nil {
					return err
				}
				if len(releases) == 0 {
					return fmt.Errorf("%s has no version yet", args[0])
				}
				number = releases[0].Number
			}
			_, err = followRelease(cmd.Context(), api, args[0], number, cmd.OutOrStdout())
			return err
		},
		ValidArgsFunction: completeOneApp(&conn),
	}
	conn.addFlags(cmd)
	return cmd
}

func completeOneApp(conn *connection) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return completeApps(cmd, conn)
	}
}

var completeProjects = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	list, err := getProjects(ctx, c)
	if err != nil {
		return nil
	}
	for _, p := range list.Items {
		out = append(out, cobra.CompletionWithDesc(p.Name, clean(p.Description)))
	}
	return out
})

var completeApps = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	list, err := getProjects(ctx, c)
	if err != nil {
		return nil
	}
	for _, p := range list.Items {
		for _, a := range p.Apps {
			out = append(out, cobra.CompletionWithDesc(a.Name, "project "+p.Name))
		}
	}
	return out
})

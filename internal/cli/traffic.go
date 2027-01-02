package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// entrypointWord stands where commands expect the type of an instance.
const entrypointWord = "entrypoint"

const (
	httpsPort = 443
)

// keyed is one "key=value" of an entrypoint or of a scaling. As for the
// instances, the server decides whether the value is acceptable.
type keyed[T any] struct {
	key  string
	hint string
	set  func(*T, string) error
}

// entry is an entrypoint as typed.
type entry struct {
	apiv1.EntrypointChange
	plain         bool // tls=off
	chain, key    string
	pause, resume []string
}

var entrySettings = []keyed[entry]{
	{"target", "api:8080, or api if it only has one port", func(e *entry, v string) error {
		name, port, found := strings.Cut(v, ":")
		e.Target = &name
		if !found {
			return nil
		}
		return setNumber(&e.TargetPort, port)
	}},
	{"proto", "https, http, tcp or udp", setText(func(e *entry) **apiv1.EntrypointProtocol { return &e.Protocol })},
	{"listen", ":443, or 127.0.0.1:8080 for one address of the node", func(e *entry, v string) error {
		address, port, err := net.SplitHostPort(v)
		if err != nil {
			address, port = "", v
		}
		e.Address = &address
		return setNumber(&e.Port, port)
	}},
	{"host", "shop.example.org, or empty for every domain", setText(func(e *entry) **string { return &e.Host })},
	{"dns", "off to leave the DNS of its domain alone. By default, VirtualFleet creates the subdomain when it manages the domain", func(e *entry, v string) error {
		if v != "on" && v != "off" {
			return errors.New("use on or off")
		}
		e.Dns = new(v == "on")
		return nil
	}},
	{"from", "web, the only isolated groups that may use it, separated by commas, or none for everybody", setNames(func(e *entry) **[]string { return &e.From })},
	{"allow", "203.0.113.7,2001:db8:1::/48, the only addresses and networks that may use it, or none for everybody", setNames(func(e *entry) **[]string { return &e.Allow })},
	{"password-file", "a file that holds the password that visitors must give, or /dev/stdin, or none to ask for none", func(e *entry, v string) error {
		if v == noneWord {
			e.Password = new("")
			return nil
		}
		password, err := readSecret(v)
		e.Password = &password
		return err
	}},
	{"visits", "on to count its visitors and the pages that they see, or off", func(e *entry, v string) error { return setSwitch(&e.Visits, v) }},
	{"uncounted", "203.0.113.7, the addresses and networks whose visits do not count, such as yours, or none", setNames(func(e *entry) **[]string { return &e.Uncounted })},
	{"relays", "cloudflare, or the addresses and networks of the relays that stand before it: they say where the visitors come from. none to believe nobody", setNames(func(e *entry) **[]string { return &e.Relays })},
	{"maintenance", "on to show a page that says so instead of the site, or off", func(e *entry, v string) error { return setSwitch(&e.Maintenance, v) }},
	{"message", "\"Back at 6 pm\", what the maintenance page says, or empty for the usual words", setText(func(e *entry) **string { return &e.Message })},
	{"visitor-limit", "300, the requests that one address may send in a minute, or none. Behind a relay, set relays= first", func(e *entry, v string) error {
		if v == noneWord {
			v = "0"
		}
		return setNumber(&e.VisitorLimit, v)
	}},
	{"tls", "auto for a certificate from Let's Encrypt, or off", func(e *entry, v string) error {
		switch v {
		case "auto":
			e.Certificate = &apiv1.CertificateSource{Auto: true}
		case "off":
			e.plain = true
		default:
			return errors.New("use auto or off, or cert= and key= for a certificate of yours")
		}
		return nil
	}},
	{"cert", "your certificate and the intermediate ones, a file in PEM", setFile(func(e *entry) *string { return &e.chain })},
	{"key", "its private key, a file in PEM", setFile(func(e *entry) *string { return &e.key })},
	{"redirect", "on to send port 80 to this HTTPS entrypoint, or off", func(e *entry, v string) error {
		if v != "on" && v != "off" {
			return errors.New("use on or off")
		}
		e.Redirect = new(v == "on")
		return nil
	}},
	{"algo", "least-conn, round-robin, weighted or sticky", setText(func(e *entry) **apiv1.BalancingAlgorithm { return &e.Algorithm })},
	{"weight", "2:1 to give the origin twice the share of a replica", func(e *entry, v string) error {
		origin, replica, found := strings.Cut(v, ":")
		if !found {
			return errors.New("use origin:replica, such as 2:1")
		}
		return errors.Join(setNumber(&e.OriginWeight, origin), setNumber(&e.ReplicaWeight, replica))
	}},
	{"rule", "\"maxconn=50 over=queue queue=100\", what one instance takes at once", setRule},
	{"health", "tcp, or a page such as /health. In UDP: udp, a port that does not refuse, or tcp", func(e *entry, v string) error {
		check := e.check()
		if check.Kind, check.Path = apiv1.HealthCheckKind(v), ""; v != "tcp" && v != "udp" {
			check.Kind, check.Path = apiv1.HealthCheckKindHttp, v
		}
		return nil
	}},
	{"every", "10s, between two health checks", func(e *entry, v string) error { return setSeconds(&e.check().Every, v) }},
}

// Only for an entrypoint that exists.
var liveSettings = []keyed[entry]{
	{"pause", "an instance that must receive nothing more", func(e *entry, v string) error { e.pause = append(e.pause, v); return nil }},
	{"resume", "an instance that may receive traffic again", func(e *entry, v string) error { e.resume = append(e.resume, v); return nil }},
}

func (e *entry) check() *apiv1.HealthCheck {
	if e.Check == nil {
		e.Check = &apiv1.HealthCheck{}
	}
	return e.Check
}

func setText[T any, S ~string](field func(*T) **S) func(*T, string) error {
	return func(t *T, v string) error {
		*field(t) = new(S(v))
		return nil
	}
}

// setNames reads names separated by commas.
func setNames(field func(*entry) **[]string) func(*entry, string) error {
	return func(e *entry, v string) error {
		names := []string{}
		if v != noneWord {
			names = strings.Split(v, ",")
		}
		*field(e) = &names
		return nil
	}
}

func setFile(field func(*entry) *string) func(*entry, string) error {
	return func(e *entry, v string) error {
		data, err := readOwn(v)
		if *field(e) = string(data); err == nil && len(data) == 0 {
			err = fmt.Errorf("%s is empty", v)
		}
		return err
	}
}

func setNumber(field **int, v string) error {
	n, err := strconv.Atoi(v)
	if err != nil {
		return fmt.Errorf("%q is not a whole number", v)
	}
	*field = &n
	return nil
}

func setSeconds(field *int, v string) error {
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Second || d%time.Second != 0 {
		return errors.New("use a duration such as 10s or 5m")
	}
	*field = int(d / time.Second)
	return nil
}

func setRule(e *entry, v string) error {
	for part := range strings.FieldsSeq(v) {
		key, value, _ := strings.Cut(part, "=")
		var err error
		switch key {
		case "maxconn":
			err = setNumber(&e.MaxActive, value)
		case "over":
			e.Over = new(apiv1.Overflow(value))
		case "queue":
			err = setNumber(&e.Queue, value)
		default:
			err = fmt.Errorf("unknown rule %q: use maxconn, over and queue", key)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// apply reads every "key=value" into a request.
func apply[T any](settings []keyed[T], to *T, args []string, repeat ...string) error {
	seen := map[string]bool{}
	for _, arg := range args {
		key, value, ok := strings.Cut(arg, "=")
		if !ok {
			return fmt.Errorf("unexpected argument %q: parameters look like key=value", arg)
		}
		i := slices.IndexFunc(settings, func(s keyed[T]) bool { return s.key == key })
		if i < 0 {
			var known []string
			for _, s := range settings {
				known = append(known, s.key)
			}
			return fmt.Errorf("unknown parameter %q: use %s", key, strings.Join(known, ", "))
		}
		if value == "" && key != "host" {
			return fmt.Errorf("%s has no value", key)
		}
		if seen[key] && !slices.Contains(repeat, key) {
			return fmt.Errorf("%s is given twice", key)
		}
		seen[key] = true
		if err := settings[i].set(to, value); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}
	return nil
}

func settingHelp[T any](settings []keyed[T]) string {
	var b strings.Builder
	var rows [][]string
	for _, s := range settings {
		rows = append(rows, []string{"  " + s.key + "=", s.hint})
	}
	table(&b, rows)
	return strings.TrimRight(b.String(), "\n")
}

func completeSettings[T any](settings []keyed[T]) []cobra.Completion {
	var out []cobra.Completion
	for _, s := range settings {
		out = append(out, cobra.CompletionWithDesc(s.key+"=", s.hint))
	}
	return out
}

// finish puts together what goes with each other.
func (e *entry) finish(existing *apiv1.Entrypoint) error {
	if (e.chain == "") != (e.key == "") {
		return errors.New("cert= and key= go together")
	}
	if e.chain != "" {
		if e.plain || e.Certificate != nil {
			return errors.New("tls= cannot be used with a certificate of yours")
		}
		e.Certificate = &apiv1.CertificateSource{Chain: e.chain, Key: e.key}
	}
	if e.Protocol != nil && *e.Protocol == apiv1.EntrypointProtocolHttp && !e.plain &&
		(e.Certificate != nil || e.Port != nil && *e.Port == httpsPort) {
		e.Protocol = new(apiv1.EntrypointProtocolHttps) // a certificate, or the port of HTTPS: this is what is meant
	}
	if existing == nil {
		if e.Protocol == nil && !e.plain && (e.Certificate != nil || e.Port != nil && *e.Port == httpsPort) {
			e.Protocol = new(apiv1.EntrypointProtocolHttps)
		} else if e.Protocol == nil {
			e.Protocol = new(apiv1.EntrypointProtocolHttp)
		}
	} else if e.Protocol == nil {
		if e.plain {
			e.Protocol = new(apiv1.EntrypointProtocolHttp)
		} else if e.Certificate != nil {
			e.Protocol = new(apiv1.EntrypointProtocolHttps)
		}
	}
	if e.plain && *e.Protocol == apiv1.EntrypointProtocolHttps {
		return errors.New("tls=off makes no sense with proto=https")
	}
	if c := e.Check; c != nil && c.Kind == "" { // only the delay was given
		c.Kind = apiv1.HealthCheckKindTcp
		udp := e.Protocol != nil && *e.Protocol == apiv1.EntrypointProtocolUdp
		if existing != nil && (e.Protocol == nil || udp == (existing.Protocol == apiv1.EntrypointProtocolUdp)) {
			c.Kind, c.Path = existing.Check.Kind, existing.Check.Path
		} else if udp {
			c.Kind = apiv1.HealthCheckKindUdp
		}
	} else if c != nil && c.Every == 0 && existing != nil {
		c.Every = existing.Check.Every
	}
	return nil
}

func addEntrypoint(cmd *cobra.Command, c *change, args []string) error {
	var e entry
	err := apply(entrySettings, &e, args[1:])
	if err == nil {
		err = e.finish(nil)
	}
	if err != nil {
		return usageError{err}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CreateEntrypointWithResponse(cmd.Context(), &apiv1.CreateEntrypointParams{DryRun: c.dryRun},
		apiv1.EntrypointCreate{Name: args[0], Entrypoint: e.EntrypointChange})
	if err != nil {
		return client.Check(err, nil, nil)
	}
	return c.done(cmd, resp.HTTPResponse, resp.JSON200, resp.JSON201, resp.JSONDefault, "listens on")
}

// done shows a change that is over as soon as the server answers.
func (c *change) done(cmd *cobra.Command, answer *http.Response, plan *apiv1.Plan, e *apiv1.Entrypoint, failure *apiv1.Error, verb string) error {
	if err := client.Check(nil, answer, failure); err != nil {
		return err
	}
	if plan != nil {
		return c.showPlan(cmd, plan)
	}
	if e == nil {
		return errors.New("the server gave an unexpected answer")
	}
	return c.out.print(cmd.OutOrStdout(), e, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s %s %s, for %s\n", e.Name, verb, listening(*e), e.Target)
		if e.Problem != "" {
			_, _ = fmt.Fprintf(w, "It is closed: %s\n", clean(e.Problem))
		}
	})
}

func listening(e apiv1.Entrypoint) string {
	host := e.Host
	if host == "" {
		host = e.Address
	}
	if host == "" {
		host = "*"
	}
	return string(e.Protocol) + "://" + net.JoinHostPort(host, strconv.Itoa(e.Port))
}

func listEntrypoints(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListEntrypointsWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	warn(cmd, resp.JSON200.Warnings)
	for _, p := range resp.JSON200.BusyPorts {
		holder := "another program"
		if p.Holder != "" {
			holder = clean(p.Holder)
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Warning: port %d is used by %s, no entrypoint can listen on it\n", p.Port, holder)
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "LISTENS", "TARGET", "READY", "STATE", "REQUESTS", "ERRORS", "CERTIFICATE"}}
		for _, e := range resp.JSON200.Items {
			ready := 0
			for _, i := range e.Instances {
				if i.State == apiv1.RoleReceiving {
					ready++
				}
			}
			certificate := ""
			if e.Certificate != nil {
				certificate = string(e.Certificate.State)
			}
			rows = append(rows, []string{
				e.Name, listening(e), e.Target + ":" + strconv.Itoa(e.TargetPort), fmt.Sprintf("%d/%d", ready, len(e.Instances)),
				string(e.State), frequency(e.Traffic.Requests), frequency(e.Traffic.Errors), certificate,
			})
		}
		table(w, rows)
	})
}

func frequency(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) + "/s" }

func milliseconds(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v*1000, 'f', 1, 64) + " ms"
}

func getEntrypoint(ctx context.Context, c *client.Client, name string) (*apiv1.Entrypoint, error) {
	resp, err := c.GetEntrypointWithResponse(ctx, name)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func showEntrypoint(cmd *cobra.Command, c *client.Client, out *output, name string) error {
	e, err := getEntrypoint(cmd.Context(), c, name)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), e, func(w io.Writer) { entrypointStatus(w, *e) })
}

func entrypointStatus(w io.Writer, e apiv1.Entrypoint) {
	state := string(e.State)
	if e.Problem != "" {
		state += ": " + e.Problem
	}
	limit := "none"
	if e.MaxActive > 0 {
		limit = fmt.Sprintf("%d for each instance, then %s", e.MaxActive, e.Over)
		if e.Over == apiv1.Queue {
			limit += fmt.Sprintf(" (%d at most)", e.Queue)
		}
	}
	algorithm := string(e.Algorithm)
	if e.Algorithm == apiv1.Weighted {
		algorithm += fmt.Sprintf(" (origin %d, replica %d)", e.OriginWeight, e.ReplicaWeight)
	}
	rows := [][]string{
		{"name", e.Name},
		{"state", state},
		{"listens", listening(e)},
		{"redirect", redirected(e)},
		{"target", e.Target + ":" + strconv.Itoa(e.TargetPort)},
		{"algorithm", algorithm},
		{"limit", limit},
		{"health check", strings.TrimSpace(fmt.Sprintf("%s %s", e.Check.Kind, e.Check.Path)) + fmt.Sprintf(" every %s", time.Duration(e.Check.Every)*time.Second)},
	}
	if d := e.Subdomain; d != nil {
		rows = append(rows, []string{"subdomain", subdomainState(*d) + ", leads to " + recordValues(*d)})
	}
	if len(e.From) > 0 {
		rows = append(rows, []string{"only for", "the group " + strings.Join(e.From, ", ")})
	}
	if len(e.Allow) > 0 {
		rows = append(rows, []string{"only from", strings.Join(e.Allow, ", ")})
	}
	if e.Password {
		rows = append(rows, []string{"password", "visitors must give one"})
	}
	if len(e.Relays) > 0 {
		rows = append(rows, []string{"behind the relays", strings.Join(e.Relays, ", ")})
	}
	if e.Visits {
		text := "counted, see \"vfctl visits " + e.Name + "\""
		if len(e.Uncounted) > 0 {
			text += ", but those of " + strings.Join(e.Uncounted, ", ")
		}
		rows = append(rows, []string{"visits", text})
	}
	if e.VisitorLimit > 0 {
		rows = append(rows, []string{"limit per visitor", fmt.Sprintf("%d requests a minute", e.VisitorLimit)})
	}
	if e.Message != "" {
		rows = append(rows, []string{"maintenance says", strings.Join(strings.Fields(e.Message), " ")})
	}
	if e.Reach != nil {
		rows = append(rows, []string{"from the Internet", reachable(e.Host, e.Reach)})
	}
	if c := e.Certificate; c != nil {
		text := string(c.State)
		if c.Issuer != "" {
			text += ", issued by " + c.Issuer
		}
		if c.ExpiresAt != nil {
			text += ", valid until " + moment(c.ExpiresAt)
		}
		rows = append(rows, []string{"certificate", text})
		if c.Failure != "" {
			rows = append(rows, []string{"last failure", c.Failure})
		}
		if c.NextTry != nil {
			rows = append(rows, []string{"next try", moment(c.NextTry)})
		}
	}
	table(w, append(rows, []string{"created", moment(&e.CreatedAt)}))

	_, _ = fmt.Fprintln(w)
	rows = [][]string{{"INSTANCE", "STATE", "IN PROGRESS", "REQUESTS", "ERRORS", "P95", "IN", "OUT"}}
	add := func(name, state string, t apiv1.Traffic) {
		active := strconv.Itoa(t.Active)
		if t.Waiting > 0 {
			active += fmt.Sprintf(" (+%d waiting)", t.Waiting)
		}
		rows = append(rows, []string{name, state, active, frequency(t.Requests), frequency(t.Errors), milliseconds(t.Latency), pace(&t.In), pace(&t.Out)})
	}
	for _, i := range e.Instances {
		state := string(i.State)
		if i.Failure != "" {
			state += ": " + i.Failure
		}
		add(i.Name, state, i.Traffic)
	}
	if len(e.Instances) > 1 {
		add("total", "", e.Traffic)
	}
	table(w, rows)
}

// reachable says whether the Internet reaches a domain, and else what to do.
func reachable(host string, r *apiv1.EntrypointReach) string {
	leads := host + " leads to " + strings.Join(r.Addresses, ", ")
	switch r.State {
	case apiv1.ReachConfirmed:
		if r.Found != apiv1.FoundSelf && r.VisitedAt != nil {
			return "confirmed, last visit " + moment(r.VisitedAt)
		}
		return "confirmed"
	case apiv1.ReachNowhere:
		return host + " leads nowhere yet"
	case apiv1.ReachElsewhere:
		return leads + ", which is not the address of this node: this is normal behind a relay"
	}
	ports := make([]string, 0, len(r.Ports))
	for _, p := range r.Ports {
		ports = append(ports, strconv.Itoa(p))
	}
	todo := "open the ports " + strings.Join(ports, " and ") + " from the Internet"
	if r.ForwardTo != "" {
		todo = "your router must send the ports " + strings.Join(ports, " and ") + " to " + r.ForwardTo
	}
	if len(ports) == 1 {
		todo = strings.Replace(todo, "the ports", "the port", 1)
	}
	return "not confirmed: " + todo
}

func deleteEntrypoint(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteEntrypointWithResponse(ctx, name, &apiv1.DeleteEntrypointParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func newSetCommand() *cobra.Command {
	var c setter
	settings := slices.Concat(entrySettings, liveSettings)
	cmd := &cobra.Command{
		Use:   "set [vm|ctr|entrypoint] NAME KEY=VALUE...\n  vfctl set account NAME role=ROLE\n  vfctl set app NAME KEY=VALUE...\n  vfctl set project NAME KEY=VALUE...\n  vfctl set group NAME KEY=VALUE...\n  vfctl set secret GROUP/NAME KEY=VALUE...\n  vfctl set routine NAME KEY=VALUE...\n  vfctl set domain DOMAIN [dns=NAME] [to=ADDRESSES]\n  vfctl set subdomain SUBDOMAIN to=ADDRESSES",
		Short: "Change an instance, an entrypoint without interrupting its traffic, or the role of an account",
		Long: "Change an instance, an entrypoint without interrupting its traffic, or the role of an account.\n" +
			"The parameters of an instance are those of \"vfctl add\". A container is recreated with its volumes when it must be, and a VM\n" +
			"gets most of its settings when it starts again: VirtualFleet asks before anything stops.\n\n" + partHelp + "\n\nParameters of an entrypoint:\n" +
			settingHelp(settings) + "\n\nParameters of an account:\n" + settingHelp(accountSettings) + "\n\n" + roleHelp +
			"\n\nParameters of an app. arg.NAME-= and secret-file.NAME-= take one away:\n" + settingHelp(laterSettings) + "\n" + buildHelp +
			"\n\nParameters of a project:\n" + settingHelp(projectChanges) +
			"\n\nParameters of a domain:\n" + settingHelp(domainSettings) + "\n\nParameters of a subdomain:\n" + settingHelp(subdomainSettings) +
			"\n\nParameters of a group:\n" + settingHelp(groupSettings) +
			"\n\nParameters of a secret:\n" + settingHelp(secretSettings) +
			"\n\nParameters of a routine. What is not given does not change:\n" + settingHelp(routineSettings),
		Example: "  vfctl set web mem=2G vcpu=2\n  vfctl set api image=nginx:1.29 port+=8443:443 env.TZ=Europe/Paris\n  vfctl set site-in host=www.example.org\n  vfctl set site-in algo=sticky rule=\"maxconn=50 over=reject\"\n" +
			"  vfctl set site-in pause=site-replica-0\n  vfctl set account dora role=viewer\n  vfctl set app front branch=stable",
		Args: usageArgs(cobra.MinimumNArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] == accountWord && len(args) > 1 && !strings.Contains(args[1], "=") { // else, an entrypoint with this name
				return changeAccount(cmd, &c.change, args[1:])
			}
			if args[0] == groupWord && len(args) > 1 && !strings.Contains(args[1], "=") {
				return c.changeGroup(cmd, args[1:])
			}
			if other := map[string]func(*cobra.Command, *change, []string) error{appWord: changeApp, projectWord: changeProject, secretWord: changeSecret, routineWord: changeRoutine, domainWord: changeDomain, subdomainWord: changeSubdomain}[args[0]]; other != nil && len(args) > 1 && !strings.Contains(args[1], "=") {
				return other(cmd, &c.change, args[1:])
			}
			word := ""
			if !strings.Contains(args[1], "=") {
				word, args = args[0], args[1:]
			}
			if len(args) < 2 {
				return usageError{errors.New("the name and what to change are required")}
			}
			t := target{name: args[0]}
			if word != "" && word != entrypointWord {
				var err error
				if t.kind, err = parseKind(word); err != nil {
					return err
				}
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			if word != entrypointWord {
				i, err := readInstance(cmd, api, t)
				if err == nil {
					if word == "" {
						if _, err := getEntrypoint(cmd.Context(), api, t.name); err == nil {
							return usageError{fmt.Errorf("%q is both an instance and an entrypoint: say which, as in vfctl set %s %s", t.name, i.Type, t.name)}
						}
					}
					return c.changeInstance(cmd, api, i, args[1:])
				}
				if word != "" || !isNotFound(err) {
					return err
				}
			}
			var e entry
			if err := apply(settings, &e, args[1:], "pause", "resume"); err != nil {
				return usageError{err}
			}
			return changeEntrypoint(cmd, &c.change, api, args[0], e)
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
			return completeSet(cmd, &c.conn, args, typed, completeSettings(settings))
		},
	}
	c.addFlags(cmd)
	c.timeout.addFlag(cmd)
	cmd.Flags().BoolVar(&c.restart, "restart", false, "restart the instance if that is what it takes, without asking")
	cmd.Flags().BoolVarP(&c.yes, "yes", "y", false, "do not ask before an instance stops for a while")
	return cmd
}

func completeSet(cmd *cobra.Command, conn *connection, args []string, typed string, entrypoint []cobra.Completion) ([]cobra.Completion, cobra.ShellCompDirective) {
	const names, keys = cobra.ShellCompDirectiveNoFileComp, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
	instances := completeNames(conn, apiv1.OwnershipManaged)
	if len(args) == 0 {
		out, _ := completeEntrypoints(cmd, conn)
		more, _ := instances(cmd, args, typed)
		return append(append(out, more...), cobra.CompletionWithDesc(accountWord, "then the name of an account"), cobra.CompletionWithDesc(appWord, "then the name of an app"), cobra.CompletionWithDesc(groupWord, "then the name of a group"), cobra.CompletionWithDesc(secretWord, "then its group and its name"), cobra.CompletionWithDesc(projectWord, "then the name of a project"), cobra.CompletionWithDesc(routineWord, "then the name of a routine"), cobra.CompletionWithDesc(domainWord, "then a domain"), cobra.CompletionWithDesc(subdomainWord, "then a subdomain")), names
	}
	word := args[0]
	kind, err := parseKind(word)
	isWord := err == nil || word == appWord || word == projectWord || word == groupWord || word == secretWord || word == routineWord || word == accountWord || word == entrypointWord || word == domainWord || word == subdomainWord
	switch {
	case isWord && len(args) == 1 && word == accountWord:
		return completeAccounts(cmd, conn)
	case isWord && len(args) == 1 && word == appWord:
		return completeApps(cmd, conn)
	case isWord && len(args) == 1 && word == projectWord:
		return completeProjects(cmd, conn)
	case isWord && len(args) == 1 && word == domainWord:
		return completeDomains(cmd, conn)
	case isWord && len(args) == 1 && word == subdomainWord:
		return completeSubdomains(cmd, conn)
	case isWord && len(args) == 1 && word == groupWord:
		return completeGroups(cmd, conn)
	case isWord && len(args) == 1 && word == secretWord:
		return completeSecrets(cmd, conn)
	case isWord && len(args) == 1 && word == routineWord:
		return completeRoutines(cmd, conn)
	case isWord && len(args) == 1 && word == entrypointWord:
		return completeEntrypoints(cmd, conn)
	case isWord && len(args) == 1:
		return instances(cmd, args, typed)
	case strings.Contains(typed, "="):
		return nil, cobra.ShellCompDirectiveDefault
	case word == appWord:
		return completeSettings(laterSettings), keys
	case word == projectWord:
		return completeSettings(projectChanges), keys
	case word == groupWord:
		return completeSettings(groupSettings), keys
	case word == secretWord:
		return completeSettings(secretSettings), keys
	case word == routineWord:
		return completeSettings(routineSettings), keys
	case word == accountWord:
		return completeSettings(accountSettings), keys
	case word == domainWord:
		return completeSettings(domainSettings), keys
	case word == subdomainWord:
		return completeSettings(subdomainSettings), keys
	case word == entrypointWord:
		return entrypoint, keys
	}
	var out []cobra.Completion
	for _, p := range params {
		if !p.initial && p.suits(kind) {
			out = append(out, cobra.CompletionWithDesc(p.key+"=", p.hint))
		}
	}
	if !isWord { // it may be either
		out = append(out, entrypoint...)
	}
	return out, keys
}

func changeEntrypoint(cmd *cobra.Command, c *change, api *client.Client, name string, e entry) error {
	ctx := cmd.Context()
	before, err := getEntrypoint(ctx, api, name)
	if err != nil {
		return err
	}
	if err := e.finish(before); err != nil {
		return usageError{err}
	}
	moves := len(e.pause) + len(e.resume)
	if e.EntrypointChange == (apiv1.EntrypointChange{}) && moves > 0 && c.dryRun {
		return usageError{errors.New("--dry-run does not apply to pause= and resume=")}
	}
	after := before
	if e.EntrypointChange != (apiv1.EntrypointChange{}) || moves == 0 {
		resp, err := api.ChangeEntrypointWithResponse(ctx, name, &apiv1.ChangeEntrypointParams{DryRun: c.dryRun}, e.EntrypointChange)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		if c.dryRun {
			plan, err := resp.JSON200.AsPlan()
			if err != nil {
				return err
			}
			return c.showPlan(cmd, &plan)
		}
		changed, err := resp.JSON200.AsEntrypoint()
		if err != nil {
			return err
		}
		after = &changed
	}
	for _, instance := range e.pause {
		resp, err := api.PauseInstanceWithResponse(ctx, name, instance)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		after = resp.JSON200
	}
	for _, instance := range e.resume {
		resp, err := api.ResumeInstanceWithResponse(ctx, name, instance)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		after = resp.JSON200
	}
	return c.out.print(cmd.OutOrStdout(), after, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s changed: it listens on %s, for %s\n", name, listening(*after), after.Target)
	})
}

func newRenewCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "renew ENTRYPOINT",
		Short: "Ask for a new automatic certificate at once",
		Long: "Ask for a new automatic certificate at once. VirtualFleet renews the certificates by itself when a third of their\n" +
			"validity is left, and tries again after a failure: use it once the cause of a failure is gone.",
		Example: "  vfctl renew site-in",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			resp, err := api.RenewCertificateWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return c.out.print(cmd.OutOrStdout(), resp.JSON202, func(w io.Writer) {
				_, _ = fmt.Fprintf(w, "A certificate was asked for, see \"vfctl status entrypoint %s\"\n", args[0])
			})
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeEntrypoints(cmd, &c.conn)
		},
	}
	c.conn.addFlags(cmd)
	c.out.addFlag(cmd)
	return cmd
}

// redirected says what becomes of the visitors in HTTP.
func redirected(e apiv1.Entrypoint) string {
	switch {
	case e.Protocol != apiv1.EntrypointProtocolHttps:
		return "none"
	case !e.Redirect:
		return "off"
	case e.RedirectProblem != "":
		return "not working: " + e.RedirectProblem
	default:
		return "port 80, in HTTP, leads here"
	}
}

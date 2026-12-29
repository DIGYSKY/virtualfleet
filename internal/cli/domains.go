package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/dns"
)

const (
	dnsWord       = "dns"
	domainWord    = "domain"
	subdomainWord = "subdomain"
)

// access is an access to a DNS provider as typed.
type access struct {
	apiv1.DnsAccessChange
	keys string // the text of the file
}

var dnsSettings = []keyed[access]{
	{"type", dns.KindList(), func(a *access, v string) error {
		if a.Type = apiv1.DnsProvider(v); !a.Type.Valid() {
			return errors.New("use " + dns.KindList())
		}
		return nil
	}},
	{"region", "of an account at OVH: eu by default, or ca", func(a *access, v string) error { a.Region = apiv1.DnsRegion(v); return nil }},
	{"keys-file", "a file with the keys of the provider, one per line, or /dev/stdin. " + dns.KeyList(), func(a *access, v string) (err error) {
		a.keys, err = readSecret(v)
		return err
	}},
}

const dnsHelp = "  \"vfctl dns-keys DOMAIN --type=PROVIDER\" gives the page of the provider that creates keys."

const toHelp = "192.0.2.1,2001:db8::1, or ipv4 and ipv6 for the addresses of the node, which VirtualFleet follows"

var domainSettings = []keyed[apiv1.DomainChange]{
	{"dns", "the access that opens it", setText(func(d *apiv1.DomainChange) **string { return &d.Access })},
	{"to", "where its subdomains lead: " + toHelp + ". ipv4,ipv6 by default", func(d *apiv1.DomainChange, v string) error {
		d.LeadsTo = new(leadsTo(v))
		return nil
	}},
}

var subdomainSettings = []keyed[apiv1.SubdomainChange]{
	{"to", toHelp + ". By default, or with to=" + domainWord + ", the addresses set for its domain in VirtualFleet", func(d *apiv1.SubdomainChange, v string) error {
		if v != domainWord {
			d.LeadsTo = leadsTo(v)
		}
		return nil
	}},
}

func leadsTo(v string) []string { return strings.Split(v, ",") }

func addDNS(cmd *cobra.Command, c *change, args []string) error {
	var typed access
	if err := apply(dnsSettings, &typed, args[1:]); err != nil {
		return usageError{err}
	}
	body := typed.DnsAccessChange
	if body.Type == "" || typed.keys == "" {
		return usageError{errors.New("an access to a DNS provider needs type= and keys-file=")}
	}
	keys, err := dns.ReadKeys(dns.Account{Kind: dns.Kind(body.Type)}, typed.keys)
	if err != nil {
		return usageError{err}
	}
	body.ApplicationKey, body.ApplicationSecret, body.ConsumerKey = keys.ApplicationKey, keys.ApplicationSecret, keys.ConsumerKey
	body.Token, body.KeyPrefix, body.KeySecret = keys.Token, keys.KeyPrefix, keys.KeySecret
	body.AccessKeyId, body.SecretAccessKey, body.ServiceAccount = keys.AccessKeyID, keys.SecretAccessKey, keys.ServiceAccount
	body.TenantId, body.ClientId, body.ClientSecret = keys.TenantID, keys.ClientID, keys.ClientSecret
	if c.dryRun {
		return usageError{errors.New("an access has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.SetDNSAccessWithResponse(cmd.Context(), args[0], body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errAnswer
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s works: see what it opens with \"vfctl domains %s\", then \"vfctl add domain DOMAIN dns=%s\"\n", args[0], args[0], args[0])
	})
}

func deleteDNS(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteDNSAccessWithResponse(ctx, name, &apiv1.DeleteDNSAccessParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func getDNS(ctx context.Context, api *client.Client) (*apiv1.DnsAccessList, error) {
	resp, err := api.ListDNSAccessesWithResponse(ctx)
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

func listDNS(cmd *cobra.Command, api *client.Client, out *output) error {
	list, err := getDNS(cmd.Context(), api)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"DNS", "TYPE", "REGION", "EXPIRES", "DOMAINS"}}
		for _, a := range list.Items {
			expires := ""
			if a.ExpiresAt != nil {
				expires = a.ExpiresAt.Local().Format(time.DateOnly)
			}
			rows = append(rows, []string{a.Name, string(a.Type), string(a.Region), expires, strings.Join(a.Domains, ", ")})
		}
		table(w, rows)
	})
}

func setDomain(cmd *cobra.Command, c *change, args []string, exists bool) error {
	var body apiv1.DomainChange
	if err := apply(domainSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if !exists && body.Access == nil {
		return usageError{errors.New("dns= is required: the access that opens the domain")}
	}
	if c.dryRun {
		return usageError{errors.New("a domain has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.SetDomainWithResponse(cmd.Context(), args[0], body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errAnswer
	}
	d := *resp.JSON200
	return c.out.print(cmd.OutOrStdout(), d, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "VirtualFleet manages %s, whose subdomains lead to %s\n", d.Name, domainAddresses(d))
		if d.Problem != "" {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Warning: an address of the node is not known: %s\n", clean(d.Problem))
		}
	})
}

func addDomain(cmd *cobra.Command, c *change, args []string) error {
	return setDomain(cmd, c, args, false)
}

func changeDomain(cmd *cobra.Command, c *change, args []string) error {
	return setDomain(cmd, c, args, true)
}

func domainAddresses(d apiv1.Domain) string {
	out := strings.Join(d.LeadsTo, ", ")
	if now := strings.Join(d.Addresses, ", "); now != "" && now != out {
		out += " (" + now + ")"
	}
	return strings.ReplaceAll(out, "*", "unknown ")
}

func getDomains(ctx context.Context, api *client.Client) (*apiv1.DomainList, error) {
	resp, err := api.ListDomainsWithResponse(ctx)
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

func listDomains(cmd *cobra.Command, api *client.Client, out *output) error {
	list, err := getDomains(cmd.Context(), api)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"DOMAIN", "DNS", "LEADS TO", "SUBDOMAINS"}}
		for _, d := range list.Items {
			rows = append(rows, []string{d.Name, d.Access, domainAddresses(d), strconv.Itoa(d.Subdomains)})
		}
		table(w, rows)
	})
}

func deleteDomain(forget bool) func(context.Context, *client.Client, string, bool) (*apiv1.Plan, error) {
	return func(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
		resp, err := api.DeleteDomainWithResponse(ctx, name, &apiv1.DeleteDomainParams{DryRun: dryRun, Forget: forget})
		if err != nil {
			return nil, client.Check(err, nil, nil)
		}
		return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	}
}

func getSubdomains(ctx context.Context, api *client.Client) (*apiv1.SubdomainList, error) {
	resp, err := api.ListSubdomainsWithResponse(ctx)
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

func addSubdomain(cmd *cobra.Command, c *change, args []string) error {
	var body apiv1.SubdomainChange
	if err := apply(subdomainSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.SetSubdomainWithResponse(cmd.Context(), args[0], &apiv1.SetSubdomainParams{DryRun: c.dryRun}, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errAnswer
	}
	if c.dryRun {
		plan, err := resp.JSON200.AsPlan()
		if err != nil {
			return err
		}
		return c.showPlan(cmd, &plan)
	}
	d, err := resp.JSON200.AsSubdomain()
	if err != nil {
		return err
	}
	return c.showSubdomain(cmd, d)
}

func changeSubdomain(cmd *cobra.Command, c *change, args []string) error {
	if len(args) < 2 {
		return usageError{errors.New("to= is required")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	list, err := getSubdomains(cmd.Context(), api)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list.Items, func(d apiv1.Subdomain) bool { return strings.EqualFold(d.Host, args[0]) }) {
		return fmt.Errorf("VirtualFleet does not look after %s: create it with \"vfctl add subdomain\"", args[0])
	}
	return addSubdomain(cmd, c, args)
}

func (c *change) showSubdomain(cmd *cobra.Command, d apiv1.Subdomain) error {
	if err := c.out.print(cmd.OutOrStdout(), d, func(w io.Writer) {
		switch d.State {
		case apiv1.SubdomainOnline:
			_, _ = fmt.Fprintf(w, "%s leads to %s. The rest of the Internet may take a few minutes to see it\n", d.Host, recordValues(d))
		case apiv1.SubdomainPending:
			_, _ = fmt.Fprintf(w, "%s is on its way: see \"vfctl list subdomain\"\n", d.Host)
		default:
		}
	}); err != nil {
		return err
	}
	if d.State == apiv1.SubdomainOnline || d.State == apiv1.SubdomainPending {
		return nil
	}
	return fmt.Errorf("%s: %s", d.Host, subdomainState(d))
}

func recordValues(d apiv1.Subdomain) string {
	var out []string
	for _, r := range d.Records {
		out = append(out, clean(r.Value))
	}
	return strings.Join(out, ", ")
}

func subdomainState(d apiv1.Subdomain) string {
	switch {
	case d.Problem != "":
		return string(d.State) + ": " + clean(d.Problem)
	case d.State == apiv1.SubdomainChanged:
		return "changed at the provider: \"vfctl repair " + d.Host + "\" puts it back"
	case d.State == apiv1.SubdomainForeign:
		return "VirtualFleet did not make its records, and leaves them"
	case d.Removing:
		return "removing"
	default:
		return string(d.State)
	}
}

func listSubdomains(cmd *cobra.Command, api *client.Client, out *output) error {
	list, err := getSubdomains(cmd.Context(), api)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"SUBDOMAIN", "RECORDS", "ENTRYPOINTS", "STATE"}}
		for _, d := range list.Items {
			rows = append(rows, []string{d.Host, recordValues(d), strings.Join(d.Entrypoints, ", "), subdomainState(d)})
		}
		table(w, rows)
	})
}

func deleteSubdomain(ctx context.Context, api *client.Client, host string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteSubdomainWithResponse(ctx, host, &apiv1.DeleteSubdomainParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func newDNSKeysCommand() *cobra.Command {
	var kind, region string
	cmd := &cobra.Command{
		Use:   "dns-keys DOMAIN...",
		Short: "Tell where to create the keys that open some domains",
		Long: "Tell where to create keys at a DNS provider that open some domains, and nothing else of the account when the provider allows it.\n" +
			"The page of OVH knows the domains. For the others, the command also says what to choose there, or that the keys open the whole account.\n" +
			"Put the keys in a file, one per line, for \"vfctl add dns\". At Google Cloud, it is the JSON file itself.",
		Example: "  vfctl dns-keys example.org\n  vfctl dns-keys example.org --type=cloudflare",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			page, advice, err := dns.KeysPage(dns.Kind(kind), region, args...)
			if err != nil {
				return usageError{err}
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), page); err != nil {
				return err
			}
			if advice != "" {
				_, err = fmt.Fprintln(cmd.ErrOrStderr(), advice)
			}
			return err
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	cmd.Flags().StringVar(&kind, "type", string(dns.OVH), "the provider: "+dns.KindList())
	cmd.Flags().StringVar(&region, "region", "", "the part of OVH that has the account: eu (by default) or ca")
	return cmd
}

func newDomainsCommand() *cobra.Command {
	var conn connection
	var out output
	cmd := &cobra.Command{
		Use:     "domains DNS",
		Short:   "List the domains that an access to a DNS provider opens",
		Long:    "List the domains that an access to a DNS provider opens, managed by VirtualFleet or not. \"vfctl list domain\" gives those that it manages.",
		Example: "  vfctl domains perso",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.ListOpenedDomainsWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
				for _, name := range resp.JSON200.Items {
					_, _ = fmt.Fprintln(w, clean(name))
				}
			})
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeDNS(cmd, &conn)
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}

func newRepairCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:     "repair SUBDOMAIN",
		Short:   "Put back the records of a subdomain, or try again",
		Long:    "Put back the records of a subdomain that were changed or deleted at the provider, or try again at once after a failure.",
		Example: "  vfctl repair blog.example.org",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			resp, err := api.RepairSubdomainWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			return c.showSubdomain(cmd, *resp.JSON200)
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeSubdomains(cmd, &c.conn)
		},
	}
	c.conn.addFlags(cmd)
	c.out.addFlag(cmd)
	return cmd
}

var completeDNS = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	list, err := getDNS(ctx, c)
	if err != nil {
		return nil
	}
	for _, a := range list.Items {
		out = append(out, cobra.CompletionWithDesc(a.Name, string(a.Type)))
	}
	return out
})

var completeDomains = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	list, err := getDomains(ctx, c)
	if err != nil {
		return nil
	}
	for _, d := range list.Items {
		out = append(out, cobra.CompletionWithDesc(d.Name, d.Access))
	}
	return out
})

var completeSubdomains = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	list, err := getSubdomains(ctx, c)
	if err != nil {
		return nil
	}
	for _, d := range list.Items {
		out = append(out, cobra.CompletionWithDesc(d.Host, recordValues(d)))
	}
	return out
})

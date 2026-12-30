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
)

// Words that stand where commands expect the type of an instance.
const (
	networkWord = "network"
	volumeWord  = "volume"
	poolWord    = "pool"
	imageWord   = "image"

	registryWord = "registry"
)

var networkSettings = []keyed[apiv1.NetworkCreate]{
	{"for", "vm or ctr, the instances that will be on it", setKind(func(n *apiv1.NetworkCreate) *apiv1.InstanceType { return &n.Type })},
	{"type", "nat (default), isolated, or bridge for the local network", func(n *apiv1.NetworkCreate, v string) error {
		n.Kind = apiv1.NetworkKind(v)
		return nil
	}},
	{"range", "10.84.1.0/24, a free one by default; on a bridge, the addresses that containers may take", func(n *apiv1.NetworkCreate, v string) error {
		n.Range = v
		return nil
	}},
	{"range6", "IPv6 addresses too: auto for a private range behind the node, or a public one such as 2001:db8:1::/64 that your router sends to it", func(n *apiv1.NetworkCreate, v string) error {
		n.Range6 = v
		return nil
	}},
	{"iface", "the network card of the node, for a bridge", func(n *apiv1.NetworkCreate, v string) error {
		n.Interface = v
		return nil
	}},
}

var poolSettings = []keyed[apiv1.PoolCreate]{
	{"path", "a directory of the node, such as /srv/vm", func(p *apiv1.PoolCreate, v string) error {
		p.Path = v
		return nil
	}},
}

var volumeSettings = []keyed[apiv1.VolumeCreate]{
	{"pool", "a storage pool, to keep its files on another disk; where docker keeps its own by default", func(b *apiv1.VolumeCreate, v string) error {
		b.Pool = v
		return nil
	}},
}

var imageSettings = []keyed[apiv1.ImageFetch]{
	{"for", "vm or ctr", setKind(func(i *apiv1.ImageFetch) *apiv1.InstanceType { return &i.Type })},
}

var registrySettings = []keyed[apiv1.RegistryChange]{
	{"user", "the name of the account", func(r *apiv1.RegistryChange, v string) error {
		r.Username = v
		return nil
	}},
	{"password-file", "a file that holds its password, or better, a token that can only read, or /dev/stdin", func(r *apiv1.RegistryChange, v string) error {
		password, err := readSecret(v)
		r.Password = password
		return err
	}},
}

func setKind[T any](field func(*T) *apiv1.InstanceType) func(*T, string) error {
	return func(t *T, v string) error {
		kind, err := parseKind(v)
		*field(t) = kind
		return err
	}
}

func addNetwork(cmd *cobra.Command, c *change, args []string) error {
	body := apiv1.NetworkCreate{Name: args[0], Kind: apiv1.NetworkNAT}
	if err := apply(networkSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if body.Type == "" {
		return usageError{errors.New("for= is missing: a network is for=vm or for=ctr")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CreateNetworkWithResponse(cmd.Context(), &apiv1.CreateNetworkParams{DryRun: c.dryRun}, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 != nil {
		return c.showPlan(cmd, resp.JSON200)
	}
	if resp.JSON201 == nil {
		return errAnswer
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON201, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s created", body.Name)
		if len(resp.JSON201.Subnets) > 0 {
			_, _ = fmt.Fprintf(w, ", with the addresses of %s", strings.Join(resp.JSON201.Subnets, ", "))
		}
		_, _ = fmt.Fprintln(w)
	})
}

var errAnswer = errors.New("the server gave an unexpected answer")

// deleteNetwork also reads vm/NAME and ctr/NAME, when both engines have one.
func deleteNetwork(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	p := apiv1.DeleteNetworkParams{DryRun: dryRun}
	if prefix, rest, found := strings.Cut(name, "/"); found {
		kind, err := parseKind(prefix)
		if err != nil {
			return nil, usageError{err}
		}
		p.Type, name = kind, rest
	}
	resp, err := api.DeleteNetworkWithResponse(ctx, name, &p)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func addVolume(cmd *cobra.Command, c *change, args []string) error {
	body := apiv1.VolumeCreate{Name: args[0]}
	if err := apply(volumeSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CreateVolumeWithResponse(cmd.Context(), &apiv1.CreateVolumeParams{DryRun: c.dryRun}, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 != nil {
		return c.showPlan(cmd, resp.JSON200)
	}
	if resp.JSON201 == nil {
		return errAnswer
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON201, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s created", body.Name)
		if resp.JSON201.Path != "" {
			_, _ = fmt.Fprintf(w, " in %s", resp.JSON201.Path)
		}
		_, _ = fmt.Fprintf(w, ". Give it to containers with volume=%s:/data\n", body.Name)
	})
}

// deleteVolume reads POOL/NAME for the disk of a VM.
func deleteVolume(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	p := apiv1.DeleteVolumeParams{DryRun: dryRun}
	if pool, rest, found := strings.Cut(name, "/"); found {
		p.Pool, name = pool, rest
	}
	resp, err := api.DeleteVolumeWithResponse(ctx, name, &p)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func addPool(cmd *cobra.Command, c *change, args []string) error {
	body := apiv1.PoolCreate{Name: args[0]}
	if err := apply(poolSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if body.Path == "" {
		return usageError{errors.New("path= is missing: it is a directory of the node, such as /srv/vm")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CreatePoolWithResponse(cmd.Context(), &apiv1.CreatePoolParams{DryRun: c.dryRun}, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 != nil {
		return c.showPlan(cmd, resp.JSON200)
	}
	if resp.JSON201 == nil {
		return errAnswer
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON201, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s created, with %s free\n", body.Name, size(resp.JSON201.Available))
	})
}

func deletePool(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeletePoolWithResponse(ctx, name, &apiv1.DeletePoolParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func addImage(cmd *cobra.Command, c *change, args []string) error {
	body := apiv1.ImageFetch{Name: args[0]}
	if err := apply(imageSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if body.Type == "" {
		return usageError{errors.New("for= is missing: an image is for=vm or for=ctr")}
	}
	if c.dryRun {
		return usageError{errors.New("a download has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.FetchImageWithResponse(cmd.Context(), body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return c.out.print(cmd.OutOrStdout(), struct {
		Downloading string `json:"downloading"`
	}{body.Name}, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s is being downloaded: \"vfctl list image\" tells when it is there\n", body.Name)
	})
}

func addRegistry(cmd *cobra.Command, c *change, args []string) error {
	var body apiv1.RegistryChange
	if err := apply(registrySettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if body.Username == "" || body.Password == "" {
		return usageError{errors.New("an account needs user= and password-file=")}
	}
	if c.dryRun {
		return usageError{errors.New("an account has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.SetRegistryWithResponse(cmd.Context(), args[0], body)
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
		_, _ = fmt.Fprintf(w, "the images of %s are now downloaded as %s\n", resp.JSON200.Host, clean(resp.JSON200.Username))
	})
}

func deleteRegistry(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteRegistryWithResponse(ctx, name, &apiv1.DeleteRegistryParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func listRegistries(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListRegistriesWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"REGISTRY", "USER", "CHANGED"}}
		for _, r := range resp.JSON200.Items {
			rows = append(rows, []string{r.Host, clean(r.Username), r.ChangedAt.Local().Format(time.DateTime)})
		}
		table(w, rows)
	})
}

// deleteImage finds the image first: its ID says nothing of its type.
func deleteImage(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	list, err := api.ListStoredImagesWithResponse(ctx)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	if err := client.Check(nil, list.HTTPResponse, list.JSONDefault); err != nil {
		return nil, err
	}
	if list.JSON200 == nil {
		return nil, errAnswer
	}
	found := slices.DeleteFunc(slices.Clone(list.JSON200.Items), func(i apiv1.StoredImage) bool { return i.Id != name })
	if len(found) == 0 {
		found = slices.DeleteFunc(list.JSON200.Items, func(i apiv1.StoredImage) bool { return i.Name != name })
	}
	if len(found) != 1 {
		if len(found) == 0 {
			return nil, fmt.Errorf("the node has no image %q: see \"vfctl list image\"", name)
		}
		return nil, fmt.Errorf("the node has %d versions of %s: use the ID that \"vfctl list image\" shows", len(found), name)
	}
	resp, err := api.DeleteImageWithResponse(ctx, &apiv1.DeleteImageParams{Type: found[0].Type, Id: found[0].Id, DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func deleteOldImages(ctx context.Context, api *client.Client, _ string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteOldImagesWithResponse(ctx, &apiv1.DeleteOldImagesParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func listNetworks(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListNetworksWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	warn(cmd, resp.JSON200.Warnings)
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "FOR", "TYPE", "OWNER", "SUBNETS", "INTERFACE", "INSTANCES"}}
		for _, n := range resp.JSON200.Items {
			kind := string(n.Kind)
			if kind == "" {
				kind = n.Driver
			}
			var members []string
			for _, m := range n.Members {
				members = append(members, m.Name)
			}
			rows = append(rows, []string{
				n.Name, kindOf(n.Engine), kind, string(n.Ownership), strings.Join(n.Subnets, ","), n.Interface, few(members),
			})
		}
		table(w, rows)
	})
}

func kindOf(e apiv1.Engine) string {
	if e == apiv1.EngineLibvirt {
		return string(apiv1.TypeVM)
	}
	return string(apiv1.TypeContainer)
}

// few keeps a column narrow.
func few(names []string) string {
	const most = 3
	if len(names) <= most {
		return strings.Join(names, ",")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:most], ","), len(names)-most)
}

func listVolumes(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListVolumesWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	warn(cmd, resp.JSON200.Warnings)
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "KIND", "POOL", "OWNER", "USED", "SIZE", "USED BY"}}
		for _, v := range resp.JSON200.Items {
			used := "?"
			if v.Used != nil {
				used = "0B"
				if *v.Used > 0 {
					used = size(*v.Used)
				}
			}
			rows = append(rows, []string{v.Name, string(v.Kind), v.Pool, string(v.Ownership), used, size(v.Capacity), few(v.UsedBy)})
		}
		table(w, rows)
	})
}

func listPools(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListPoolsWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "PATH", "OWNER", "FREE", "SIZE", "VOLUMES"}}
		for _, p := range resp.JSON200.Items {
			free := size(p.Available)
			if !p.Active {
				free = "stopped"
			}
			rows = append(rows, []string{p.Name, p.Path, string(p.Ownership), free, size(p.Capacity), strconv.Itoa(p.Volumes)})
		}
		table(w, rows)
	})
}

// listImages asks for the newer versions first, with check.
func listImages(cmd *cobra.Command, c *client.Client, out *output, check bool) error {
	var list *apiv1.StoredImageList
	if check {
		resp, err := c.CheckImagesWithResponse(cmd.Context())
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		list = resp.JSON200
	} else {
		resp, err := c.ListStoredImagesWithResponse(cmd.Context())
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		list = resp.JSON200
	}
	warn(cmd, list.Warnings)
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"ID", "FOR", "VERSION", "STATE", "SIZE", "USED BY"}}
		for _, i := range list.Items {
			state := string(i.State)
			switch {
			case i.State == apiv1.ImageReady && len(i.Outdated) > 0:
				state = "to update: " + few(i.Outdated)
			case i.State == apiv1.ImageReady && i.Update == apiv1.ImageAvailable:
				state = "newer available"
			case i.State == apiv1.ImageReady && i.Update != "":
				state = string(i.Update)
			case i.State == apiv1.ImageFailed:
				state += ": " + clean(i.Error)
			}
			rows = append(rows, []string{i.Id, string(i.Type), i.Version, state, size(i.Size), few(i.UsedBy)})
		}
		table(w, rows)
	})
}

// offer completes the names of what VirtualFleet may delete.
func offer(find func(ctx context.Context, c *client.Client) []cobra.Completion) func(*cobra.Command, *connection) ([]cobra.Completion, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, conn *connection) ([]cobra.Completion, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp
		c, err := conn.open()
		if err != nil {
			return nil, directive
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
		defer cancel()
		return find(ctx, c), directive
	}
}

var completeNetworks = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	resp, err := c.ListNetworksWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	for _, n := range resp.JSON200.Items {
		if n.Ownership == apiv1.OwnershipManaged && len(n.Members) == 0 {
			out = append(out, cobra.CompletionWithDesc(kindOf(n.Engine)+"/"+n.Name, string(n.Kind)))
		}
	}
	return out
})

var completeVolumes = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	resp, err := c.ListVolumesWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	for _, v := range resp.JSON200.Items {
		if v.Ownership != apiv1.OwnershipManaged || len(v.UsedBy) > 0 || v.Base {
			continue
		}
		name := v.Name
		if v.Pool != "" {
			name = v.Pool + "/" + v.Name
		}
		about := "for several containers"
		if v.MadeFor != "" {
			about = "made for " + v.MadeFor
		}
		out = append(out, cobra.CompletionWithDesc(name, about))
	}
	return out
})

var completePools = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	resp, err := c.ListPoolsWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	for _, p := range resp.JSON200.Items {
		if p.Ownership == apiv1.OwnershipManaged && !p.Default && p.Volumes == 0 {
			out = append(out, cobra.CompletionWithDesc(p.Name, p.Path))
		}
	}
	return out
})

var completeImages = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	resp, err := c.ListStoredImagesWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	for _, i := range resp.JSON200.Items {
		if len(i.UsedBy) == 0 {
			out = append(out, cobra.CompletionWithDesc(i.Id, string(i.Type)+", "+size(i.Size)))
		}
	}
	return out
})

var completeRegistries = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	resp, err := c.ListRegistriesWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	for _, r := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(r.Host, clean(r.Username)))
	}
	return out
})

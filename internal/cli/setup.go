package cli

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	osuser "os/user"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/credentials"
	"github.com/DIGYSKY/virtualfleet/internal/doctor"
	"github.com/DIGYSKY/virtualfleet/internal/driver/docker"
	"github.com/DIGYSKY/virtualfleet/internal/driver/libvirt"
	"github.com/DIGYSKY/virtualfleet/internal/setup"
)

const (
	startPatience = 45 * time.Second
	startPause    = 500 * time.Millisecond
	// Its unit gives VirtualFleet 60 seconds to stop, which the visitors of its entrypoints
	// can use, then 120 to start.
	restartPatience = 200 * time.Second
)

func newInstallCommand() *cobra.Command {
	var o setupOptions
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Finish the installation: engines, access to the interface, first account",
		Long: "Offer to install Docker and libvirt when they are missing, and to open the web interface to the local network.\n" +
			"Then show its address and the code that creates the first account. It can be run again at any time: it only asks about what is missing.\n" +
			"What already runs on this node does not change, and VirtualFleet only restarts when it has to.",
		Example: "  sudo vfctl setup\n  sudo vfctl setup --yes                     # accept what it advises\n  sudo vfctl setup --yes --vms=no --listen=local\n  sudo vfctl setup --show                    # only read the address and the code again",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			for _, f := range []struct{ name, value string }{{"docker", o.docker}, {"vms", o.vms}} {
				if f.value != "ask" && f.value != "yes" && f.value != "no" {
					return usageError{fmt.Errorf("--%s takes yes, no or ask", f.name)}
				}
			}
			if _, err := listenOf(o.listen); err != nil {
				return usageError{err}
			}
			if !isRoot() {
				return errors.New("this changes the node: run \"sudo vfctl setup\"")
			}
			if o.show {
				return o.welcome(cmd)
			}
			return o.run(cmd)
		},
	}
	cmd.Flags().StringVar(&o.docker, "docker", "ask", "install Docker if it is missing: yes, no or ask")
	cmd.Flags().StringVar(&o.vms, "vms", "ask", "install libvirt and QEMU if they are missing: yes, no or ask")
	cmd.Flags().StringVar(&o.listen, "listen", "", "where the interface answers: local, network, or an address such as 192.168.1.10:7443")
	cmd.Flags().BoolVar(&o.show, "show", false, "only show the address of the interface and the installation code: nothing changes, nothing restarts")
	cmd.Flags().BoolVarP(&o.yes, "yes", "y", false, "accept what VirtualFleet advises instead of asking")
	for _, other := range []string{"docker", "vms", "listen", "yes"} {
		cmd.MarkFlagsMutuallyExclusive("show", other)
	}
	return cmd
}

type setupOptions struct {
	docker, vms, listen string
	yes, show           bool
}

// welcome shows again what the end of the installation says.
func (o *setupOptions) welcome(cmd *cobra.Command) error {
	code, err := setupCode(cmd.Context())
	if err != nil {
		return err
	}
	w := cmd.OutOrStdout()
	showWelcome(w, setup.Listen(os.DirFS("/")), code)
	if code == "" {
		_, _ = fmt.Fprintln(w, "\nThe first account is there: the installation code no longer exists.")
	}
	return nil
}

// restart gives VirtualFleet its new rights and its new address, when there are some: the
// visitors of its entrypoints wait meanwhile.
func restart(ctx context.Context, w io.Writer, node doctor.Node) error {
	ctx, cancel := context.WithTimeout(ctx, restartPatience)
	defer cancel()
	systemctl := func(args ...string) error {
		out, err := node.Run(ctx, "systemctl", args...)
		if err == nil {
			return nil
		}
		if out = strings.TrimSpace(out); ctx.Err() != nil {
			out = fmt.Sprintf("it takes more than %s", restartPatience)
		} else if out == "" {
			out = err.Error()
		}
		return fmt.Errorf("start VirtualFleet: %s\nSee \"journalctl -u virtualfleet -n 50\"", out)
	}
	_, _ = fmt.Fprintln(w, "\nStarting VirtualFleet…")
	if err := systemctl("enable", "--now", setup.Service, "virtualfleet-firewall.service"); err != nil {
		return err
	}
	if !setup.Stale(ctx, node.Files, node.Run) {
		return nil
	}
	_, _ = fmt.Fprintln(w, "It restarts to use what changed. The connections in progress have 20 seconds to end.")
	return systemctl("restart", setup.Service)
}

// listenOf reads --listen. Empty means that nobody chose.
func listenOf(text string) (string, error) {
	switch text {
	case "":
		return "", nil
	case "local":
		return setup.LocalListen, nil
	case "network":
		return setup.OpenListen, nil
	}
	if _, port, err := net.SplitHostPort(text); err != nil || port == "" {
		return "", errors.New("--listen takes local, network, or an address such as 192.168.1.10:7443")
	}
	return text, nil
}

func (o *setupOptions) run(cmd *cobra.Command) error {
	ctx, w := cmd.Context(), cmd.OutOrStdout()
	node, closing, err := doctor.This()
	if err != nil {
		return err
	}
	defer closing()
	ask := &asker{in: bufio.NewReader(cmd.InOrStdin()), out: w, yes: o.yes}
	installer := &setup.Installer{
		Root: "/", System: doctor.ReadSystem(node.Files), Architecture: node.Architecture, Fetch: setup.Fetch, Run: apt(cmd),
		Quiet: func(ctx context.Context, name string, args ...string) error {
			_, err := node.Run(ctx, name, args...)
			return err
		},
	}

	if err := o.engines(ctx, w, node, installer, ask); err != nil {
		return err
	}
	if err := o.open(ctx, w, node, installer, ask); err != nil {
		return err
	}
	if err := restart(ctx, w, node); err != nil {
		return err
	}
	code, err := waitForServer(ctx)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(w)
	checks := doctor.Run(ctx, node, installed(node))
	showChecks(w, checks)
	if doctor.Worst(checks) == doctor.Problem {
		_, _ = fmt.Fprintln(w, "\nVirtualFleet is installed, but it cannot work yet: see what is marked with ✗.")
	} else {
		_, _ = fmt.Fprintln(w, "\nVirtualFleet is ready.")
	}
	showWelcome(w, setup.Listen(node.Files), code)
	return nil
}

// engines offers what is missing, and never touches what is there.
func (o *setupOptions) engines(ctx context.Context, w io.Writer, node doctor.Node, installer *setup.Installer, ask *asker) error {
	for _, e := range []struct {
		choice, name, use string
		there             bool
		packages          []string
		install           func(context.Context) error
	}{
		{
			o.docker, "Docker", "to run containers", node.Docker(ctx).Available || node.Has(docker.Programs...),
			setup.DockerPackages(), installer.InstallDocker,
		},
		{
			o.vms, "libvirt and QEMU", "to run virtual machines",
			node.Has(libvirt.Programs...) && node.Has(doctor.QEMU(node.Architecture)),
			installer.VMPackages(), installer.InstallVMs,
		},
	} {
		if e.there {
			_, _ = fmt.Fprintf(w, "✓ %s: already there, nothing changes\n", e.name)
			continue
		}
		if e.choice == "no" {
			continue
		}
		if !installer.System.Supported() {
			_, _ = fmt.Fprintf(w, "! %s: missing. VirtualFleet only installs it on Debian 13, Ubuntu 24.04 and 26.04\n", e.name)
			continue
		}
		_, _ = fmt.Fprintf(w, "\nMissing: %s, %s.\nPackages: %s\n", e.name, e.use, names(e.packages))
		if e.choice == "ask" {
			agreed, err := ask.yesNo(ctx, "Install it?", true)
			if err != nil {
				return err
			}
			if !agreed {
				continue
			}
		}
		if err := e.install(ctx); err != nil {
			return err
		}
	}
	return nil
}

// open asks who may open the interface, once.
func (o *setupOptions) open(ctx context.Context, w io.Writer, node doctor.Node, installer *setup.Installer, ask *asker) error {
	address, err := listenOf(o.listen)
	if err != nil {
		return err
	}
	if address == "" {
		if node.Has(setup.Environment) {
			return nil // chosen before
		}
		local, public := setup.Reachable(setup.Cards())
		advised := len(local) > 0 && len(public) == 0
		_, _ = fmt.Fprintln(w, "\nThe web interface can answer to this node only, or to the other computers of your network, over HTTPS.")
		if len(public) > 0 {
			_, _ = fmt.Fprintf(w, "Careful: this node has the address %s, which the whole Internet may reach.\n", public[0])
		}
		agreed, err := ask.yesNo(ctx, "Open it to your network?", advised)
		if err != nil {
			return err
		}
		if address = setup.LocalListen; agreed {
			address = setup.OpenListen
		}
	}
	return installer.SetListen(address)
}

// apt shows the administrator what the packages do.
func apt(cmd *cobra.Command) func(ctx context.Context, name string, args ...string) error {
	return func(ctx context.Context, name string, args ...string) error {
		run := exec.CommandContext(ctx, name, args...) //nolint:gosec // our own arguments
		run.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=l")
		run.Stdout, run.Stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()
		return run.Run()
	}
}

// waitForServer returns the code that creates the first account, or "" when there is
// one already.
func waitForServer(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, startPatience)
	defer cancel()
	for {
		code, err := setupCode(ctx)
		if err == nil || !errors.Is(err, client.ErrUnreachable) {
			return code, err
		}
		select {
		case <-ctx.Done():
			return "", errors.New("VirtualFleet does not answer: see \"journalctl -u virtualfleet -n 50\"")
		case <-time.After(startPause):
		}
	}
}

func setupCode(ctx context.Context) (string, error) {
	api, err := client.Unix(defaultSocket, "")
	if err != nil {
		return "", err
	}
	way, err := api.GetAccessWithResponse(ctx)
	if err != nil {
		return "", client.Check(err, nil, nil)
	}
	if err := client.Check(nil, way.HTTPResponse, way.JSONDefault); err != nil {
		return "", err
	}
	if way.JSON200 == nil {
		return "", errAnswer
	}
	if !way.JSON200.Setup {
		return "", nil
	}
	resp, err := api.GetSetupCodeWithResponse(ctx)
	if err != nil {
		return "", client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return "", err
	}
	if resp.JSON200 == nil {
		return "", errAnswer
	}
	return resp.JSON200.Code, nil
}

// sshWays says how another computer reaches this node by SSH. The name of the node is
// the last resort: another computer seldom knows it.
func sshWays(local, public []net.IP) []string {
	account := os.Getenv("SUDO_USER")
	if account == "" {
		account = "root"
		if u, err := osuser.Current(); err == nil {
			account = u.Username
		}
	}
	var out []string
	for _, a := range append(slices.Clone(local), public...) {
		out = append(out, account+"@"+a.String())
	}
	if len(out) == 0 {
		name, _ := os.Hostname()
		out = append(out, account+"@"+name)
	}
	return out
}

// showWelcome says how to open the interface.
func showWelcome(w io.Writer, listen, code string) {
	host, port, _ := net.SplitHostPort(listen)
	ip := net.ParseIP(host)
	switch {
	case ip != nil && ip.IsLoopback():
		_, _ = fmt.Fprintf(w, "  On this node:              https://%s\n", listen)
		for _, way := range sshWays(setup.Reachable(setup.Cards())) {
			_, _ = fmt.Fprintf(w, "  From another computer:     ssh -L %s:127.0.0.1:%s %s, then https://127.0.0.1:%s\n", port, port, way, port)
		}
	case host == "" || ip != nil && ip.IsUnspecified():
		local, public := setup.Reachable(setup.Cards())
		for _, a := range append(local, public...) {
			_, _ = fmt.Fprintf(w, "  Open:                      https://%s\n", net.JoinHostPort(a.String(), port))
		}
	default:
		_, _ = fmt.Fprintf(w, "  Open:                      https://%s\n", listen)
	}
	if code != "" {
		_, _ = fmt.Fprintf(w, "  Installation code:         %s\n", code)
	}
	if mark := fingerprint(); mark != "" {
		_, _ = fmt.Fprintf(w, "\nThe browser warns you the first time: the certificate comes from this node, not from an authority.\nIts SHA-256 fingerprint, to compare: %s\n", mark)
	}
	_, _ = fmt.Fprintf(w, "\nKeep a copy of these two files away from this node. Without them, nobody can read its secrets and its backups:\n  %s\n  %s\n",
		filepath.Join(defaultStateDir, credentials.SecretFile), filepath.Join(defaultStateDir, credentials.BackupKeyFile))
	_, _ = fmt.Fprintln(w, "\nThis node tells the project nothing unless you agree. To help with anonymous statistics, see what they hold with vfctl stats show, then vfctl stats on.")
}

func fingerprint() string {
	data, err := os.ReadFile(filepath.Join(defaultStateDir, credentials.CertificateFile))
	if err != nil {
		return ""
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return ""
	}
	return fmt.Sprintf("%X", sha256.Sum256(block.Bytes))
}

// asker asks questions, or takes the advice.
type asker struct {
	in  *bufio.Reader
	out io.Writer
	yes bool
}

func (a *asker) yesNo(ctx context.Context, question string, advised bool) (bool, error) {
	choices := "[y/N]"
	if advised {
		choices = "[Y/n]"
	}
	_, _ = fmt.Fprintf(a.out, "%s %s ", question, choices)
	if a.yes {
		_, _ = fmt.Fprintln(a.out, map[bool]string{true: "yes", false: "no"}[advised])
		return advised, nil
	}
	type line struct {
		text string
		err  error
	}
	for {
		reply := make(chan line, 1)
		go func() {
			text, err := a.in.ReadString('\n')
			reply <- line{text, err}
		}()
		var got line
		select {
		case <-ctx.Done():
			_, _ = fmt.Fprintln(a.out)
			return false, ctx.Err()
		case got = <-reply:
		}
		if got.err != nil && got.text == "" {
			_, _ = fmt.Fprintln(a.out)
			return false, usageError{errors.New("nobody is there to answer: use --yes, or --docker, --vms and --listen")}
		}
		switch strings.ToLower(strings.TrimSpace(got.text)) {
		case "":
			return advised, nil
		case "y", "yes", "o", "oui":
			return true, nil
		case "n", "no", "non":
			return false, nil
		}
		_, _ = fmt.Fprint(a.out, "Please answer yes or no: ")
	}
}

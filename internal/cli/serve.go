package cli

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/acme"

	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/api"
	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/credentials"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/driver/docker"
	"github.com/DIGYSKY/virtualfleet/internal/driver/libvirt"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/mcp"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/places"
	"github.com/DIGYSKY/virtualfleet/internal/proxy"
	"github.com/DIGYSKY/virtualfleet/internal/release"
	"github.com/DIGYSKY/virtualfleet/internal/server"
	"github.com/DIGYSKY/virtualfleet/internal/session"
	"github.com/DIGYSKY/virtualfleet/internal/sharing"
	"github.com/DIGYSKY/virtualfleet/internal/statefile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/systemd"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
	"github.com/DIGYSKY/virtualfleet/internal/version"
	"github.com/DIGYSKY/virtualfleet/internal/visits"
	"github.com/DIGYSKY/virtualfleet/internal/web"
)

const (
	defaultSocket   = "/run/virtualfleet/virtualfleet.sock"
	defaultStateDir = "/var/lib/virtualfleet"
	defaultListen   = "127.0.0.1:7443"
	stateFile       = statefile.Database
	historyFile     = "metrics.db"
	visitsFile      = "visits.db"
	placesDir       = "places"
	downloadDir     = "downloads"
	buildsDir       = "builds"    // the code, for the time of a build
	transfersDir    = "transfers" // the backups on their way to or from an S3 storage
	releasesDir     = "releases"  // the logs of the deployments
	firewallFile    = "firewall.nft"

	// trafficGrace is what the requests in progress have left when the server
	// stops. systemd waits longer.
	trafficGrace = 20 * time.Second
)

func newServeCommand() *cobra.Command {
	var o serveOptions
	var logLevel, logFormat string

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the server and the local agent",
		Args:  usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			o.journal = &sharing.Journal{}
			logger, err := newLogger(io.MultiWriter(cmd.ErrOrStderr(), o.journal), logLevel, logFormat)
			if err != nil {
				return usageError{err}
			}
			logger.Info("starting VirtualFleet", "version", version.Version(), "commit", version.Commit())
			return serve(cmd.Context(), logger, o)
		},
	}
	cmd.Flags().StringVar(&o.socket, "socket", defaultSocket, "path of the Unix socket to listen on")
	cmd.Flags().StringVar(&o.listen, "listen", defaultListen, "HTTPS address, empty to serve the socket only")
	cmd.Flags().StringVar(&o.networks, "interface-networks", "", "networks that may open the domain of the interface while it is closed to the Internet, such as 192.168.1.0/24,10.8.0.0/24 (default: the local ones, without those of the instances)")
	cmd.Flags().StringVar(&o.stateDir, "state-dir", defaultStateDir, "directory of the state, the keys, the token and the certificate")
	cmd.Flags().StringVar(&o.acmeDirectory, "acme-directory", acme.LetsEncryptURL, "address of the authority that issues the certificates of the entrypoints")
	cmd.Flags().StringVar(&o.acmeRoots, "acme-ca", "", "PEM file with the certificates that authenticate this authority, if the system does not know it")
	cmd.Flags().StringVar(&logLevel, "log-level", "info", "log level: debug, info, warn or error")
	cmd.Flags().StringVar(&logFormat, "log-format", "json", "log format: json or text")
	return cmd
}

type serveOptions struct {
	socket, listen, stateDir string
	acmeDirectory, acmeRoots string
	networks                 string
	journal                  *sharing.Journal
}

// near reads the networks of --interface-networks.
func (o serveOptions) near() ([]netip.Prefix, error) {
	var out []netip.Prefix
	for one := range strings.SplitSeq(o.networks, ",") {
		if one = strings.TrimSpace(one); one == "" {
			continue
		}
		network, err := netip.ParsePrefix(one)
		if err != nil {
			address, failed := netip.ParseAddr(one)
			if failed != nil {
				return nil, usageError{fmt.Errorf("invalid network %q: use an address or a range, such as 192.168.1.0/24", one)}
			}
			network = netip.PrefixFrom(address, address.BitLen())
		}
		out = append(out, network.Masked())
	}
	return out, nil
}

func (o serveOptions) authority() (certs.Authority, error) {
	out := certs.Authority{Directory: o.acmeDirectory}
	if o.acmeRoots == "" {
		return out, nil
	}
	data, err := os.ReadFile(o.acmeRoots)
	if err != nil {
		return out, err
	}
	out.Roots = x509.NewCertPool()
	if !out.Roots.AppendCertsFromPEM(data) {
		return out, fmt.Errorf("no certificate in %s", o.acmeRoots)
	}
	return out, nil
}

func serve(ctx context.Context, logger *slog.Logger, o serveOptions) error {
	stateDir, listen := o.stateDir, o.listen
	kept := systemd.Open()
	networks, err := o.near()
	if err != nil {
		return err
	}
	authority, err := o.authority()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	// What Go says of a crash goes to the log as well: this is for the reports.
	crash, crashed, err := core.KeepCrash(stateDir)
	if err != nil {
		return err
	}
	err = debug.SetCrashOutput(crash, debug.CrashOptions{})
	_ = crash.Close() // the runtime has its own copy
	if err != nil {
		return fmt.Errorf("keep what a crash says: %w", err)
	}
	token, err := credentials.Token(stateDir)
	if err != nil {
		return err
	}
	certificate, err := credentials.Certificate(stateDir)
	if err != nil {
		return err
	}
	if listen != "" {
		// What a remote client needs in its configuration, next to the token.
		logger.Info("certificate", "fingerprint", fmt.Sprintf("%x", sha256.Sum256(certificate.Certificate[0])))
	}
	if stateDir == defaultStateDir { // the server of the package, which the updates replace
		if err := followUpdate(ctx, logger, stateDir); err != nil {
			return err
		}
	}
	statePath := filepath.Join(stateDir, stateFile)
	if done, err := store.TakeOver(ctx, filepath.Join(stateDir, statefile.FormerDatabase), statePath); err != nil {
		return err
	} else if done {
		logger.Info("the state comes from Amiral, the former name of VirtualFleet", "now", statePath)
	}
	state, err := store.Open(ctx, statePath, func(sealed bool) (*vault.Vault, error) { return credentials.Vault(stateDir, sealed) })
	if err != nil {
		return err
	}
	if copies := store.ClearCopies(statePath); len(copies) > 0 {
		logger.Warn("these copies of the state hold secrets in clear: erase them once this version works as expected", "files", copies)
	}
	defer func() { _ = state.Close() }()
	history, aside, err := metrics.Open(ctx, filepath.Join(stateDir, historyFile))
	if err != nil {
		return err
	}
	defer func() { _ = history.Close() }()
	if aside != "" {
		logger.Warn("the history of the load was unreadable, it starts afresh", "old", aside)
	}
	seen, aside, err := visits.Open(ctx, filepath.Join(stateDir, visitsFile))
	if err != nil {
		return err
	}
	defer func() { _ = seen.Close() }()
	if aside != "" {
		logger.Warn("the history of the visits was unreadable, it starts afresh", "old", aside)
	}
	machines := libvirt.New(filepath.Join(stateDir, downloadDir))
	defer func() { _ = machines.Close() }()
	containers, err := docker.New("")
	if err != nil {
		return err
	}
	defer func() { _ = containers.Close() }()

	local := agent.NewLocal(logger, containers, machines)
	local.Inner = map[instance.Kind]func(agent.Dial) (driver.Driver, error){
		instance.Container: func(dial agent.Dial) (driver.Driver, error) { return docker.NewInside(dial) },
		instance.VM: func(dial agent.Dial) (driver.Driver, error) {
			return libvirt.NewInside(filepath.Join(stateDir, downloadDir), dial), nil
		},
	}
	local.Builds = filepath.Join(stateDir, buildsDir)
	local.Transfers = filepath.Join(stateDir, transfersDir)
	if err := os.RemoveAll(local.Transfers); err != nil { // what an interrupted one left
		return err
	}
	local.Firewall.File = filepath.Join(stateDir, firewallFile)
	local.Base = places.New(filepath.Join(stateDir, placesDir), places.Site, logger)
	local.KeepPorts(kept)
	service := core.New(state, history, seen, local, authority, version.Version(), logger)
	service.StateDir, service.ReleaseSite, service.ReportSite = stateDir, release.Site, sharing.Site
	service.Journal, service.Crashed = o.journal, crashed
	destinations, err := state.Destinations(ctx)
	if err != nil {
		return err
	}
	if service.BackupKey, err = credentials.BackupKey(stateDir, len(destinations) > 0); err != nil {
		return err
	}
	service.ReleaseLogs = filepath.Join(stateDir, releasesDir)
	sessions, err := session.New(ctx, state)
	if err != nil {
		return err
	}
	keeper := accounts.New(state, token, logger)
	handler := api.New(service, keeper, sessions, logger)
	service.OpenDoor = api.Doors(handler)
	if _, port, err := net.SplitHostPort(listen); err == nil {
		n, _ := strconv.ParseUint(port, 10, 16) // 0 for the name of a service: it only loses its label
		service.ListenPort = uint16(n)
	}
	needed, err := keeper.NeedsSetup(ctx)
	if err != nil {
		return err
	}
	if needed && listen != "" {
		// More people read the logs of the service than the state directory.
		const first = "there is no account yet: open the web interface to create the first one"
		if o.socket == defaultSocket {
			logger.Warn(first + ", with the code that \"sudo vfctl setup --show\" gives")
		} else { // that command would not find this server
			logger.Warn(first, "installation_code", keeper.SetupCode())
		}
	}
	pages, err := web.New()
	if err != nil {
		return err
	}
	remote := http.NewServeMux()
	remote.Handle(api.BasePath+"/", api.Protect(keeper, sessions, handler))
	remote.Handle(mcp.Path, api.Protect(keeper, sessions, mcp.Handler(handler, logger)))
	remote.Handle("/", pages)
	quick := server.Hurry(remote) // the proxy leaves its time to each program
	local.SetInterface(proxy.Interface{Handler: quick, Open: api.Outside(quick), Certificate: certificate, Networks: networks})
	daemon := server.New(server.Config{
		Socket:      o.socket,
		Local:       api.Local(server.PeerUser, keeper, sessions, handler),
		Listen:      listen,
		Certificate: certificate,
		Remote:      remote,
		OnReady:     func() { notify(logger, "READY=1") },
		OnShutdown:  func() { notify(logger, "STOPPING=1"); service.CloseStreams() },
		Logger:      logger,
	})

	// If the server cannot start, the work must stop as well, and the state must
	// stay open until the last operation has been recorded.
	ctx, cancel := context.WithCancel(ctx)
	var work sync.WaitGroup
	defer work.Wait()
	defer cancel()
	work.Go(func() { keeper.Run(ctx) })
	work.Go(func() {
		service.Run(ctx)
		grace, cancel := context.WithTimeout(context.WithoutCancel(ctx), trafficGrace)
		defer cancel()
		local.Close(grace)
	})
	return daemon.Run(ctx)
}

// followUpdate keeps the database that an update found, or puts it back.
func followUpdate(ctx context.Context, logger *slog.Logger, stateDir string) error {
	update, err := nodeupdate.Read(nodeupdate.Socket, nodeupdate.StateDir)
	if err != nil { // the server matters more than its last update
		logger.Error("cannot read the state of the last update", "error", err)
		return nil
	}
	did, path, err := statefile.FollowUpdate(ctx, stateDir, update.Attempt, nodeupdate.PackageVersion(version.Version()))
	switch {
	case err != nil:
		return err
	case did == statefile.Copied:
		logger.Info("the database was copied before this version opens it", "copy", path)
	case did == statefile.PutBack:
		logger.Warn("the update did not work: the database is the one from before it")
	}
	return nil
}

func notify(logger *slog.Logger, state string) {
	if err := systemd.Notify(state); err != nil {
		logger.Warn("cannot tell systemd", "state", state, "error", err)
	}
}

func newLogger(w io.Writer, level, format string) (*slog.Logger, error) {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("invalid log level %q", level)
	}
	opts := &slog.HandlerOptions{Level: l}
	switch format {
	case "json":
		return slog.New(slog.NewJSONHandler(w, opts)), nil
	case "text":
		return slog.New(slog.NewTextHandler(w, opts)), nil
	default:
		return nil, fmt.Errorf("invalid log format %q", format)
	}
}

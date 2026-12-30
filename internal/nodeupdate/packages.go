package nodeupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	osuser "os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/DIGYSKY/virtualfleet/internal/release"
	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

const (
	packageName = "virtualfleet"
	// The key comes with the package, so the version that runs says whom it trusts.
	trustedKey = "/usr/share/virtualfleet/apt-key.asc"

	sourcesDir  = "sources"
	listsDir    = "lists"
	cacheDir    = "cache"
	incomingDir = "incoming" // where apt writes, with an account that has no right
	packagesDir = "packages" // where only root does

	maxPackage = 1 << 30
)

// standing is what dpkg knows about the package.
type standing struct {
	Version, Architecture string
	Held, Whole           bool
}

var architectureForm = regexp.MustCompile(`^[a-z0-9]{1,16}$`)

func (h *Helper) standing(ctx context.Context) (standing, error) {
	out, err := h.Node.Run(ctx, "/", "dpkg-query", "--show",
		"--showformat=${db:Status-Want} ${db:Status-Status} ${db:Status-Eflag} ${Architecture} ${Version}\n", packageName)
	if err != nil {
		return standing{}, err
	}
	fields := strings.Fields(out)
	if len(fields) != 5 || !architectureForm.MatchString(fields[3]) {
		return standing{}, errors.New("dpkg does not know the package virtualfleet")
	}
	return standing{Version: fields[4], Architecture: fields[3], Held: fields[0] == "hold", Whole: fields[1] == "installed" && fields[2] == "ok"}, nil
}

func option(settings ...string) []string {
	out := make([]string, 0, 2*len(settings))
	for _, s := range settings {
		out = append(out, "--option", s)
	}
	return out
}

// ours makes apt see the repository of VirtualFleet and nothing else, whatever the
// settings of the node, and refuse what is not signed.
func (h *Helper) ours() []string {
	return option(
		"Dir::Etc::SourceList=/dev/null", "Dir::Etc::SourceParts="+h.path(sourcesDir),
		"Dir::Etc::Preferences=/dev/null", "Dir::Etc::PreferencesParts=/dev/null",
		"Dir::State::Lists="+h.path(listsDir), "Dir::State::status=/dev/null", "Dir::Cache="+h.path(cacheDir),
		"Acquire::AllowInsecureRepositories=false", "Acquire::AllowWeakRepositories=false", "Acquire::AllowDowngradeToInsecureRepositories=false",
		"APT::Get::AllowUnauthenticated=false", "APT::Update::Error-Mode=any",
		"Acquire::https::Verify-Peer=true", "Acquire::https::Verify-Host=true",
		"Acquire::Languages=none", "Acquire::Retries=3", "Acquire::https::Timeout=30",
	)
}

// fetch downloads both versions of the package, from the official repository only.
func (h *Helper) fetch(ctx context.Context, architecture string, versions ...string) error {
	h.tidy()
	for _, dir := range []string{sourcesDir, listsDir, cacheDir, incomingDir, packagesDir} {
		if err := os.Mkdir(h.path(dir), 0o755); err != nil { //nolint:gosec // what is there is public
			return err
		}
	}
	// apt downloads with an account that has no right, when it can write there.
	if account, err := osuser.Lookup("_apt"); err == nil && os.Geteuid() == 0 {
		id, err := strconv.Atoi(account.Uid)
		if err := errors.Join(err, os.Lchown(h.path(incomingDir), id, 0)); err != nil {
			return err
		}
	}
	source := fmt.Sprintf("Types: deb\nURIs: %s\nSuites: stable\nComponents: main\nArchitectures: %s\nSigned-By: %s\n", release.Site, architecture, trustedKey)
	if err := roothelper.Save(filepath.Join(h.path(sourcesDir), "virtualfleet.sources"), []byte(source), publicMode, 0); err != nil {
		return err
	}
	if _, err := h.Node.Run(ctx, "/", "apt-get", append(h.ours(), "update")...); err != nil {
		return err
	}
	records := map[string]record{}
	names := append(h.ours(), "download")
	for _, version := range versions {
		r, err := h.record(ctx, version)
		if err != nil {
			return err
		}
		if r.Architecture != architecture {
			return fmt.Errorf("the repository has no version %s for %s", version, architecture)
		}
		records[version] = r
		names = append(names, packageName+"="+version)
	}
	if _, err := h.Node.Run(ctx, h.path(incomingDir), "apt-get", names...); err != nil {
		return err
	}
	for _, version := range versions {
		if err := h.take(ctx, records[version]); err != nil {
			return fmt.Errorf("the package of the version %s: %w", version, err)
		}
	}
	return nil
}

// record is what the signed list says of a package.
type record struct {
	Version, Architecture string
	Size                  int64
	SHA256                string
}

func (h *Helper) record(ctx context.Context, version string) (record, error) {
	out, err := h.Node.Run(ctx, "/", "apt-cache", append(h.ours(), "show", packageName+"="+version)...)
	if err != nil {
		return record{}, fmt.Errorf("the repository does not have the version %s: %w", version, err)
	}
	fields := fieldsOf(out)
	r := record{Version: fields["Version"], Architecture: fields["Architecture"], SHA256: fields["SHA256"]}
	r.Size, err = strconv.ParseInt(fields["Size"], 10, 64)
	if err != nil || fields["Package"] != packageName || r.Version != version || len(r.SHA256) != sha256.Size*2 || r.Size <= 0 || r.Size > maxPackage {
		return record{}, fmt.Errorf("the repository does not say what the version %s is", version)
	}
	return r, nil
}

// fieldsOf reads the first paragraph of a control file, without the lines that follow
// the first one of a field.
func fieldsOf(text string) map[string]string {
	out := map[string]string{}
	first, _, _ := strings.Cut(strings.TrimLeft(text, "\n"), "\n\n")
	for line := range strings.SplitSeq(first, "\n") {
		if name, value, ok := strings.Cut(line, ":"); ok && !strings.HasPrefix(line, " ") {
			out[name] = strings.TrimSpace(value)
		}
	}
	return out
}

// deb is the name of the file of a version, the one that apt gives it.
func deb(version, architecture string) string {
	return fmt.Sprintf("%s_%s_%s.deb", packageName, version, architecture)
}

// take copies a package out of the directory that an account without rights can write,
// and checks the copy: what is installed is what was checked.
func (h *Helper) take(ctx context.Context, r record) error {
	name := deb(r.Version, r.Architecture)
	from, err := os.OpenFile(filepath.Join(h.path(incomingDir), name), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) //nolint:gosec // in our directory, and its content is checked
	if err != nil {
		return err
	}
	defer func() { _ = from.Close() }()
	if info, err := from.Stat(); err != nil || !info.Mode().IsRegular() {
		return errors.Join(err, errors.New("this is not a file"))
	}
	path := filepath.Join(h.path(packagesDir), name)
	to, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, publicMode) //nolint:gosec // in our directory
	if err != nil {
		return err
	}
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(to, sum), io.LimitReader(from, r.Size+1))
	if err := errors.Join(err, to.Sync(), to.Close()); err != nil {
		return err
	}
	if size != r.Size || hex.EncodeToString(sum.Sum(nil)) != r.SHA256 {
		return errors.New("it is not the one that the repository announces")
	}
	out, err := h.Node.Run(ctx, "/", "dpkg-deb", "--field", path, "Package", "Version", "Architecture")
	if err != nil {
		return err
	}
	if f := fieldsOf(out); f["Package"] != packageName || f["Version"] != r.Version || f["Architecture"] != r.Architecture {
		return errors.New("it holds something else")
	}
	return nil
}

// install is how apt installs one of the packages that were downloaded. The other
// repositories of the node only serve what the package depends on. When one of them has the
// same version, apt would download it again: the copies are also its cache, where it looks
// first. The usual cache of the node is not read: the server may write there.
func (h *Helper) install(version, architecture string, more ...string) []string {
	out := option(
		"DPkg::Lock::Timeout=300", "Dpkg::Use-Pty=0", "Dpkg::Options::=--force-confdef", "Dpkg::Options::=--force-confold",
		"APT::Get::AllowUnauthenticated=false", "APT::Get::AutomaticRemove=false",
		"Dir::Cache="+h.path(cacheDir), "Dir::Cache::archives="+h.path(packagesDir), "APT::Keep-Downloaded-Packages=true",
	)
	out = append(out, "install", "--yes", "--no-remove", "--no-install-recommends")
	return append(append(out, more...), filepath.Join(h.path(packagesDir), deb(version, architecture)))
}

// reinstall puts the old version back, by every means.
func (h *Helper) reinstall(ctx context.Context, version, architecture string) error {
	back := h.install(version, architecture, "--allow-downgrades", "--reinstall")
	_, err := h.Node.Run(ctx, "/", "apt-get", back...)
	if err == nil {
		return nil
	}
	h.Log.Error("apt cannot put the old version back yet", "error", err)
	if _, err := h.Node.Run(ctx, "/", "dpkg", "--configure", "--pending"); err != nil {
		h.Log.Error("dpkg cannot finish what it began", "error", err)
	}
	if _, err = h.Node.Run(ctx, "/", "apt-get", back...); err == nil {
		return nil
	}
	h.Log.Error("apt cannot put the old version back", "error", err)
	_, err = h.Node.Run(ctx, "/", "dpkg", "--install", filepath.Join(h.path(packagesDir), deb(version, architecture)))
	return err
}

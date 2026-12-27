package libvirt

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// source is where a cloud image comes from.
type source struct {
	url string
	// The checksum list is published next to the image and read again for each
	// new VM, so that new VMs get security updates.
	sums    string
	newHash func() hash.Hash
	sum     string // known already, or nothing, for an address given by the user
}

type image struct {
	name, title string
	user        string // the account of the image, when the user names none
	source
}

// images is the catalog, in the order of the suggestions. They all run
// cloud-init and get their address by DHCP.
var images = []image{
	debian("13", "trixie"),
	debian("12", "bookworm"),
	ubuntu("26.04", "resolute", " LTS"),
	ubuntu("25.10", "questing", ""),
	ubuntu("24.04", "noble", " LTS"),
	ubuntu("22.04", "jammy", " LTS"),
	fedora("45", "1.4"),
	fedora("44", "1.7"),
	rocky("10"),
	rocky("9"),
	alma("10"),
	alma("9"),
	leap("16.1"),
	leap("16.0"),
}

func debian(version, code string) image {
	return image{"debian-" + version, "Debian " + version, "debian", source{
		url:  "https://cloud.debian.org/images/cloud/" + code + "/latest/debian-" + version + "-genericcloud-amd64.qcow2",
		sums: "SHA512SUMS", newHash: sha512.New,
	}}
}

func ubuntu(version, code, support string) image {
	return image{"ubuntu-" + version, "Ubuntu " + version + support, "ubuntu", source{
		url:  "https://cloud-images.ubuntu.com/releases/" + code + "/release/ubuntu-" + version + "-server-cloudimg-amd64.img",
		sums: "SHA256SUMS", newHash: sha256.New,
	}}
}

// fedora publishes each version once, under the number of its last build.
func fedora(version, build string) image {
	return image{"fedora-" + version, "Fedora " + version, "fedora", source{
		url: "https://dl.fedoraproject.org/pub/fedora/linux/releases/" + version +
			"/Cloud/x86_64/images/Fedora-Cloud-Base-Generic-" + version + "-" + build + ".x86_64.qcow2",
		sums: "Fedora-Cloud-" + version + "-" + build + "-x86_64-CHECKSUM", newHash: sha256.New,
	}}
}

func rocky(version string) image {
	file := "Rocky-" + version + "-GenericCloud-Base.latest.x86_64.qcow2"
	return image{"rocky-" + version, "Rocky Linux " + version, "rocky", source{
		url: "https://dl.rockylinux.org/pub/rocky/" + version + "/images/x86_64/" + file, sums: file + ".CHECKSUM", newHash: sha256.New,
	}}
}

func alma(version string) image {
	return image{"almalinux-" + version, "AlmaLinux " + version, "almalinux", source{
		url:  "https://repo.almalinux.org/almalinux/" + version + "/cloud/x86_64/images/AlmaLinux-" + version + "-GenericCloud-latest.x86_64.qcow2",
		sums: "CHECKSUM", newHash: sha256.New,
	}}
}

func leap(version string) image {
	file := "Leap-" + version + "-Minimal-VM.x86_64-Cloud.qcow2"
	return image{"opensuse-" + version, "openSUSE Leap " + version, "sles", source{
		url: "https://download.opensuse.org/distribution/leap/" + version + "/appliances/" + file, sums: file + ".sha256", newHash: sha256.New,
	}}
}

const (
	headerTimeout = 30 * time.Second
	maxSums       = 1 << 20
	maxImage      = 64 << 30
	maxRedirects  = 10
)

// Images implements driver.Driver. "debian-13@" finds the versions that the node
// already has.
func (d *Driver) Images(ctx context.Context, query string) ([]instance.Image, error) {
	if name, version, ok := strings.Cut(strings.ToLower(strings.TrimSpace(query)), "@"); ok {
		stored, err := d.StoredImages(ctx)
		slices.SortFunc(stored, func(a, b instance.StoredImage) int { return b.CreatedAt.Compare(a.CreatedAt) })
		var out []instance.Image
		for _, i := range stored {
			if i.Name == name && strings.HasPrefix(i.Version, version) {
				out = append(out, instance.Image{Name: name + "@" + i.Version, Title: i.Title, Description: i.CreatedAt.Format(time.DateOnly)})
			}
		}
		return out, err
	}
	words := strings.Fields(strings.ToLower(query))
	var out []instance.Image
	for _, i := range images {
		text := strings.ToLower(i.name + " " + i.title)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			out = append(out, instance.Image{Name: i.name, Title: i.title, User: i.user})
		}
	}
	return out, nil
}

// splitVersion reads debian-13@0a1b2c3d4e5f, which names one version of an image
// of the catalog. The address of another image has its own ways to say it.
func splitVersion(name string) (image, version string) {
	if strings.Contains(name, "://") {
		return name, ""
	}
	image, version, _ = strings.Cut(name, "@")
	return image, version
}

var versionPattern = regexp.MustCompile(`^[0-9a-f]{12}$`)

// lookupImage finds an image of the catalog, or reads the address of another
// one. The key starts the names of its versions in the storage pool.
func lookupImage(name string) (src source, key string, err error) {
	if strings.Contains(name, "://") {
		return ownImage(name)
	}
	name, version := splitVersion(name)
	if version != "" && !versionPattern.MatchString(version) {
		return src, "", instance.Errorf(instance.CodeInvalid, "invalid version %q of the image %s: expected the 12 characters that the list of images gives", version, name)
	}
	i := slices.IndexFunc(images, func(i image) bool { return i.name == name })
	if i < 0 {
		names := make([]string, len(images))
		for i := range images {
			names[i] = images[i].name
		}
		return src, "", instance.Errorf(instance.CodeInvalid,
			"unknown VM image %q: use the https address of a qcow2 image, or one of %s", name, strings.Join(names, ", "))
	}
	return images[i].source, name, nil
}

// ownImage reads https://host/file.qcow2#sha256=HEX. The checksum is optional
// over HTTPS only: without either, anyone on the way could change the image.
func ownImage(address string) (src source, key string, err error) {
	invalid := func(why string) (source, string, error) {
		return source{}, "", instance.Errorf(instance.CodeInvalid, "invalid image address: %s", why)
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Path == "" {
		return invalid("expected https://host/file.qcow2")
	}
	if u.User != nil {
		return invalid("it cannot hold a password, since everyone can read the image of an instance")
	}
	if u.Fragment != "" {
		algorithm, sum, _ := strings.Cut(u.Fragment, "=")
		switch algorithm {
		case "sha256":
			src.newHash = sha256.New
		case "sha512":
			src.newHash = sha512.New
		default:
			return invalid("after #, expected sha256= or sha512=")
		}
		if data, err := hex.DecodeString(sum); err != nil || len(data) != src.newHash().Size() {
			return invalid("the checksum has a wrong length, or is not hexadecimal")
		}
		src.sum = strings.ToLower(sum)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || src.sum == "") {
		return invalid("use https, or http with a checksum: #sha256=HEX")
	}
	u.Fragment = ""
	src.url = u.String()
	return src, "own-" + digest(src.url)[:checksumChars], nil
}

func digest(parts ...string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\n"))))
}

func newHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // it is one
	transport.ResponseHeaderTimeout = headerTimeout
	return &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("too many redirections")
		}
		if req.URL.Scheme != "https" && via[0].URL.Scheme == "https" {
			return fmt.Errorf("%s leads to an address without https", via[0].URL)
		}
		return nil
	}}
}

func get(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("get %s: %s", url, resp.Status)
	}
	return resp, nil
}

// version tells the versions of an image apart, without downloading it. It also
// gives its checksum, unless nobody has published one.
func (s source) version(ctx context.Context, client *http.Client) (version, sum string, err error) {
	switch {
	case s.sum != "":
		return s.sum, s.sum, nil
	case s.sums != "":
		sum, err = s.checksum(ctx, client)
		return sum, sum, err
	}
	resp, err := get(ctx, client, s.url)
	if err != nil {
		return "", "", err
	}
	_ = resp.Body.Close() // only the headers matter
	h := resp.Header
	return digest(h.Get("Etag"), h.Get("Last-Modified"), h.Get("Content-Length")), "", nil
}

// checksum reads the expected checksum of the image, in a list written by
// sha256sum ("HEX  file") or in the BSD style ("SHA256 (file) = HEX").
func (s source) checksum(ctx context.Context, client *http.Client) (string, error) {
	dir, file := path.Split(s.url)
	resp, err := get(ctx, client, dir+s.sums)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	lines := bufio.NewScanner(io.LimitReader(resp.Body, maxSums))
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		sum := ""
		switch {
		case len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == file:
			sum = fields[0]
		case len(fields) == 4 && fields[1] == "("+file+")" && fields[2] == "=":
			sum = fields[3]
		default:
			continue
		}
		if data, err := hex.DecodeString(sum); err != nil || len(data) != s.newHash().Size() {
			break
		}
		return strings.ToLower(sum), nil
	}
	return "", errors.Join(fmt.Errorf("%s%s has no checksum for %s", dir, s.sums, file), lines.Err())
}

// download writes the image to a new file in dir, and keeps it only if its
// checksum is right, when there is one. The caller removes it.
func (s source) download(ctx context.Context, client *http.Client, dir, sum string) (file string, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	resp, err := get(ctx, client, s.url)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := os.CreateTemp(dir, "image-*")
	if err != nil {
		return "", err
	}
	defer func() {
		err = errors.Join(err, out.Close())
		if err != nil {
			_ = os.Remove(out.Name())
		}
	}()
	h := sha256.New()
	if s.newHash != nil {
		h = s.newHash()
	}
	size, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(resp.Body, maxImage))
	if err != nil {
		return "", fmt.Errorf("download %s: %w", s.url, err)
	}
	if size == maxImage {
		return "", fmt.Errorf("download %s: the image is too large", s.url)
	}
	if got := hex.EncodeToString(h.Sum(nil)); sum != "" && got != sum {
		return "", fmt.Errorf("download %s: the checksum is %s instead of %s", s.url, got, sum)
	}
	return out.Name(), nil
}

// virtualSize reads the size of the disk inside a qcow2 file. It refuses a file
// that names another one: that one would be a file of this host.
func virtualSize(r io.Reader) (uint64, error) {
	var header [80]byte
	if _, err := io.ReadFull(r, header[:]); err != nil || string(header[:4]) != "QFI\xfb" {
		return 0, errors.New("the image is not in qcow2 format")
	}
	const externalData = 1 << 2 // incompatible feature, since version 3
	if binary.BigEndian.Uint64(header[8:16]) != 0 ||
		binary.BigEndian.Uint32(header[4:8]) >= 3 && binary.BigEndian.Uint64(header[72:80])&externalData != 0 {
		return 0, errors.New("the image depends on another file")
	}
	return binary.BigEndian.Uint64(header[24:32]), nil
}

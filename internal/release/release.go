// Package release tells which version of VirtualFleet was published last.
package release

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// Site is the apt repository, which holds the published versions.
	Site = "https://apt.virtualfleet.fr"
	// SourceFile is what the installation script writes on a node, for apt to follow Site.
	SourceFile = "/etc/apt/sources.list.d/virtualfleet.sources"

	// index lists the packages. The versions are the same for every architecture.
	index     = "/dists/stable/main/binary-amd64/Packages"
	timeout   = 15 * time.Second
	indexSize = 4 << 20
)

var form = regexp.MustCompile(`^v?(\d{1,6})\.(\d{1,6})\.(\d{1,6})(-(?:alpha|beta|rc)\.\d+)?$`)

type number struct {
	parts [3]int
	trial bool // it comes before the version with the same numbers
}

func parse(version string) (number, bool) {
	found := form.FindStringSubmatch(version)
	if found == nil {
		return number{}, false
	}
	n := number{trial: found[4] != ""}
	for i := range n.parts {
		n.parts[i], _ = strconv.Atoi(found[i+1])
	}
	return n, true
}

func (n number) before(other number) bool {
	for i, part := range n.parts {
		if part != other.parts[i] {
			return part < other.parts[i]
		}
	}
	return n.trial && !other.trial
}

// Published says whether a version has the form of those that are published. What is
// built from any other commit has the name of this commit.
func Published(version string) bool {
	_, ok := parse(version)
	return ok
}

// Newer says whether latest comes after installed. It is false when one of them was not
// published, since nothing tells their order.
func Newer(latest, installed string) bool {
	a, known := parse(latest)
	b, numbered := parse(installed)
	return known && numbered && b.before(a)
}

// Latest reads the last version in the apt repository at site, such as 1.0.1. The request
// says nothing about this node.
func Latest(ctx context.Context, site string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, site+index, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "virtualfleet")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		var failed *url.Error // it repeats the address
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return "", fmt.Errorf("%s does not answer: %w", req.URL.Host, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s answers %s", req.URL.Host, resp.Status)
	}
	latest, err := last(io.LimitReader(resp.Body, indexSize))
	if err != nil {
		return "", fmt.Errorf("cannot read the versions of %s: %w", req.URL.Host, err)
	}
	return latest, nil
}

func last(packages io.Reader) (string, error) {
	latest, name := "", ""
	lines := bufio.NewScanner(packages)
	for lines.Scan() {
		key, value, _ := strings.Cut(lines.Text(), ":")
		switch value = strings.TrimSpace(value); key {
		case "Package":
			name = value
		case "Version":
			if name == "virtualfleet" && Published(value) && (latest == "" || Newer(value, latest)) {
				latest = value
			}
		}
	}
	if err := lines.Err(); err != nil {
		return "", err
	}
	if latest == "" {
		return "", errors.New("none was found")
	}
	return latest, nil
}

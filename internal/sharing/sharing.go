// Package sharing holds what a node may send to the project, and how. Nothing leaves
// without the agreement of an administrator: see internal/core/sharing.go.
package sharing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

const (
	// Site receives the reports. It belongs to the project, on a server of its own.
	Site = "https://virtualfleet.fr"

	// StatsFormat grows when more than before is sent: whoever agreed to the former list
	// is then asked again.
	StatsFormat = 1
	// ProblemFormat does the same for the errors.
	ProblemFormat = 1

	timeout    = 15 * time.Second
	answerSize = 64 << 10
)

// Node says where a report comes from, without telling which node it is.
type Node struct {
	Version      string `json:"version"`      // such as 1.2.0
	System       string `json:"system"`       // such as "debian 13"
	Architecture string `json:"architecture"` // such as amd64
}

// Stats is all that the weekly report holds.
type Stats struct {
	Format int `json:"format"`
	Node
	VMs        string   `json:"vms"` // a range: see Range
	Containers string   `json:"containers"`
	Apps       string   `json:"apps"`
	Features   []string `json:"features"` // those in use, among Features
	First      bool     `json:"first"`    // no report of this node was counted before
}

// Features are those that the statistics tell about, in this order.
var Features = []string{"git", "catalog", "backups", "groups", "routines", "internet"}

// Range replaces a number, which could tell a node from the others.
func Range(n int) string {
	switch {
	case n <= 0:
		return "0"
	case n <= 5:
		return "1-5"
	case n <= 20:
		return "6-20"
	}
	return "20+"
}

var (
	release = regexp.MustCompile(`^\d{1,3}(\.\d{1,2})?$`)
	// systems are those with enough users to say nothing about one of them.
	systems = map[string]bool{"debian": true, "ubuntu": true, "raspbian": true, "linuxmint": true, "fedora": true, "arch": true}
)

// System names a distribution, or says "other" for a rare one.
func System(id, version string) string {
	switch {
	case !systems[id]:
		return "other"
	case release.MatchString(version):
		return id + " " + version
	}
	return id
}

// Problem is an error that is sent without anyone reading it first. So it holds no free
// text: only words of the code of VirtualFleet, and places in it.
type Problem struct {
	Format int `json:"format"`
	Node
	Kind  string   `json:"kind"`
	Where []string `json:"where"` // the closest place first
}

// Key tells two problems of a version apart.
func (p Problem) Key() string {
	if len(p.Where) == 0 {
		return p.Kind
	}
	return p.Kind + " " + p.Where[0]
}

// Report is what a person wrote, read and sent.
type Report struct {
	Node
	Message  string `json:"message"`
	Details  string `json:"details"`
	Email    string `json:"email,omitempty"`
	Language string `json:"language"`
}

// SendStats sends the report of the week. It returns how many nodes sent theirs in the
// last full week, or 0 when they are too few to tell.
func SendStats(ctx context.Context, site string, s Stats) (int, error) {
	var answer struct {
		Installations int `json:"installations"`
	}
	err := send(ctx, site+"/api/statistiques", s, &answer)
	return max(answer.Installations, 0), err
}

// SendProblem sends an error.
func SendProblem(ctx context.Context, site string, p Problem) error {
	return send(ctx, site+"/api/erreurs", p, nil)
}

// SendReport sends what a person wrote.
func SendReport(ctx context.Context, site string, r Report) error {
	return send(ctx, site+"/api/rapports", r, nil)
}

// Refused is the answer of a site that got a report and does not take it.
type Refused struct {
	Host   string
	Status int
}

func (r *Refused) Error() string {
	return r.Host + " answers " + strconv.Itoa(r.Status) + " " + http.StatusText(r.Status)
}

// A redirection would send the report to someone who was not named to the person.
var sender = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func send(ctx context.Context, address string, body, answer any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "virtualfleet")
	req.Header.Set("Content-Type", "application/json")
	resp, err := sender.Do(req)
	if err != nil {
		var failed *url.Error // it repeats the address
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return fmt.Errorf("%s does not answer: %w", req.URL.Host, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return &Refused{req.URL.Host, resp.StatusCode}
	}
	if answer == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, answerSize)).Decode(answer); err != nil {
		return fmt.Errorf("cannot read the answer of %s: %w", req.URL.Host, err)
	}
	return nil
}

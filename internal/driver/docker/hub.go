package docker

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	hubTimeout  = 10 * time.Second
	hubAnswer   = 4 << 20
	minSearch   = 2 // letters
	searched    = 25
	suggestions = 10
	tagsRead    = 100
	tagsShown   = 20
	maxVersion  = 1000 // above, it is a date
)

// hub searches Docker Hub, which answers without an account.
type hub struct {
	http *http.Client
	url  string
}

func newHub() hub {
	return hub{http: &http.Client{Timeout: hubTimeout}, url: "https://hub.docker.com/v2"}
}

var (
	repository = regexp.MustCompile(`^[a-z0-9]+([._-]+[a-z0-9]+)*(/[a-z0-9]+([._-]+[a-z0-9]+)*)?$`)
	version    = regexp.MustCompile(`^v?\d+(\.\d+)*$`)
)

// Images implements driver.Driver. "ng" finds nginx, and "nginx:" its tags.
func (d *Driver) Images(ctx context.Context, query string) ([]instance.Image, error) {
	query = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(query)), "docker.io/")
	if host, _, ok := strings.Cut(query, "/"); ok && (strings.ContainsAny(host, ".:") || host == "localhost") {
		return nil, nil // another registry: there is no common way to search
	}
	if name, tag, ok := strings.Cut(query, ":"); ok {
		if !repository.MatchString(name) {
			return nil, nil
		}
		return d.hub.tags(ctx, name, tag)
	}
	if len(query) < minSearch {
		return nil, nil
	}
	return d.hub.search(ctx, query)
}

func (h hub) search(ctx context.Context, query string) ([]instance.Image, error) {
	type result struct {
		Name        string `json:"repo_name"`
		Description string `json:"short_description"`
		Pulls       int64  `json:"pull_count"`
		Official    bool   `json:"is_official"`
	}
	var found struct {
		Results []result `json:"results"`
	}
	params := url.Values{"query": {query}, "page_size": {strconv.Itoa(searched)}}
	if _, err := h.get(ctx, "/search/repositories/?"+params.Encode(), &found); err != nil {
		return nil, err
	}
	// The best known first: a search is also a way to be led to a false image.
	slices.SortStableFunc(found.Results, func(a, b result) int {
		if a.Official != b.Official {
			if a.Official {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.Pulls, a.Pulls)
	})
	var out []instance.Image
	for _, r := range found.Results {
		if repository.MatchString(r.Name) && len(out) < suggestions {
			out = append(out, instance.Image{Name: r.Name, Description: r.Description, Official: r.Official})
		}
	}
	return out, nil
}

// tags gives the versions of an image: "latest", the numbered ones from the
// newest, then the others from the last published.
func (h hub) tags(ctx context.Context, name, typed string) ([]instance.Image, error) {
	owner, repo, ok := strings.Cut(name, "/")
	if !ok {
		owner, repo = "library", name
	}
	var found struct {
		Results []struct {
			Name string `json:"name"`
		} `json:"results"`
	}
	params := url.Values{"page_size": {strconv.Itoa(tagsRead)}, "ordering": {"last_updated"}}
	if typed != "" {
		params.Set("name", typed)
	}
	status, err := h.get(ctx, "/repositories/"+owner+"/"+repo+"/tags?"+params.Encode(), &found)
	if status == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var tags []string
	for _, r := range found.Results {
		if strings.HasPrefix(r.Name, typed) {
			tags = append(tags, r.Name)
		}
	}
	slices.SortStableFunc(tags, func(a, b string) int {
		if c := cmp.Compare(tagRank(a), tagRank(b)); c != 0 || tagRank(a) != 1 {
			return c
		}
		return slices.Compare(numbers(b), numbers(a))
	})
	var out []instance.Image
	for _, tag := range tags[:min(len(tags), tagsShown)] {
		out = append(out, instance.Image{Name: name + ":" + tag})
	}
	return out, nil
}

func tagRank(tag string) int {
	switch n := numbers(tag); {
	case tag == "latest":
		return 0
	case len(n) > 0 && n[0] < maxVersion:
		return 1
	default:
		return 2
	}
}

// numbers reads a version such as v1.27.3, and gives nil for any other tag.
func numbers(tag string) []int {
	if !version.MatchString(tag) {
		return nil
	}
	var out []int
	for part := range strings.SplitSeq(strings.TrimPrefix(tag, "v"), ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

func (h hub) get(ctx context.Context, path string, into any) (status int, err error) {
	failed := func(why any) error {
		return instance.Errorf(instance.CodeUnavailable, "the search on Docker Hub failed: %v", why)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.url+path, nil)
	if err != nil {
		return 0, err
	}
	resp, err := h.http.Do(req)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		return 0, failed(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, failed(resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, hubAnswer)).Decode(into); err != nil {
		return resp.StatusCode, failed(fmt.Errorf("unexpected answer: %w", err))
	}
	return resp.StatusCode, nil
}

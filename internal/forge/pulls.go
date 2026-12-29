package forge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// PullRequest is an open one. GitLab calls it a merge request.
type PullRequest struct {
	Number    int
	Title     string
	Author    string
	URL       string // of its page
	Branch    string // that it wants to merge
	Commit    string // the last one of this branch
	Fork      bool   // it comes from another repository, or from one that is gone
	Draft     bool
	Labels    string // one per line
	UpdatedAt time.Time
}

// proposed is a pull request, as the forges describe it.
type proposed struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	URL       string    `json:"html_url"`
	UpdatedAt time.Time `json:"updated_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Draft  bool    `json:"draft"`
	Labels []label `json:"labels"`

	Head side `json:"head"`
	Base side `json:"base"`

	// GitLab has other names.
	IID     int    `json:"iid"`
	Address string `json:"web_url"`
	Author  struct {
		Name string `json:"username"`
	} `json:"author"`
	Commit string `json:"sha"`
	Branch string `json:"source_branch"`
	From   int64  `json:"source_project_id"`
	To     int64  `json:"target_project_id"`
}

// label is a name for GitLab, and an object for the others.
type label string

func (l *label) UnmarshalJSON(data []byte) error {
	var one struct {
		Name string `json:"name"`
	}
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, (*string)(l))
	}
	err := json.Unmarshal(data, &one)
	*l = label(one.Name)
	return err
}

// HasLabel ignores the case, as the forges do.
func (r PullRequest) HasLabel(name string) bool {
	return slices.ContainsFunc(strings.Split(r.Labels, "\n"), func(l string) bool { return strings.EqualFold(l, name) })
}

type side struct {
	Branch string `json:"ref"`
	Commit string `json:"sha"`
	RepoID int64  `json:"repo_id"` // of Gitea
	Repo   *struct {
		ID int64 `json:"id"`
	} `json:"repo"` // null once it is deleted
}

func (s side) repository() int64 {
	if s.Repo != nil {
		return s.Repo.ID
	}
	return s.RepoID
}

func (p proposed) read() PullRequest {
	out := PullRequest{
		Number: p.Number, Title: p.Title, Author: p.User.Login, URL: p.URL, Branch: p.Head.Branch, Commit: p.Head.Commit, UpdatedAt: p.UpdatedAt.UTC(), Draft: p.Draft,
	}
	var labels []string
	for _, l := range p.Labels {
		labels = append(labels, string(l))
	}
	out.Labels = strings.Join(labels, "\n")
	from, to := p.Head.repository(), p.Base.repository()
	if p.IID != 0 {
		out.Number, out.Author, out.URL, out.Branch, out.Commit = p.IID, p.Author.Name, p.Address, p.Branch, p.Commit
		from, to = p.From, p.To
	}
	out.Fork = from == 0 || from != to // when in doubt, it is not ours
	return out
}

// PullRequests lists all the open ones of a repository, the last changed first.
func (c *Client) PullRequests(ctx context.Context, address string) ([]PullRequest, error) {
	path, err := c.path(address)
	if err != nil {
		return nil, err
	}
	token := c.account.Token
	if c.account.App != nil {
		if token, err = c.pass(ctx, path, true); err != nil {
			return nil, err
		}
	}
	size := 100
	where := "/repos/" + (&url.URL{Path: path}).EscapedPath() + "/pulls?state=open&sort=updated&direction=desc&per_page=100"
	switch c.account.Kind {
	case Gitea:
		size = 50
		where = "/repos/" + (&url.URL{Path: path}).EscapedPath() + "/pulls?state=open&sort=recentupdate&limit=50"
	case GitLab:
		where = "/projects/" + url.PathEscape(path) + "/merge_requests?state=opened&order_by=updated_at&per_page=100"
	}
	list, more, err := pages(size, func(page int) (out []proposed, err error) {
		_, err = c.call(ctx, http.MethodGet, where+"&page="+strconv.Itoa(page), token, nil, &out)
		return out, err
	})
	switch code := codeOf(err); {
	case code == http.StatusForbidden || code == http.StatusNotFound:
		return nil, instance.Errorf(instance.CodeInvalid, "%s does not let this access read the pull requests of %s: check the rights that it has", c.host(), path)
	case err != nil:
		return nil, err
	case more: // one that is missing would look closed
		return nil, instance.Errorf(instance.CodeUnavailable, "%s has more than %d open pull requests: VirtualFleet does not go through that many", path, size*maxPages)
	}
	seen := map[int]bool{}
	var out []PullRequest
	for _, p := range list {
		if one := p.read(); one.Number > 0 && one.Commit != "" && one.Branch != "" && !seen[one.Number] { // the pages may move meanwhile
			seen[one.Number] = true
			out = append(out, one)
		}
	}
	return out, nil
}

// CommitTime says when a commit was made.
func (c *Client) CommitTime(ctx context.Context, address, hash string) (time.Time, error) {
	path, err := c.path(address)
	if err != nil {
		return time.Time{}, err
	}
	token := c.account.Token
	if c.account.App != nil {
		if token, err = c.pass(ctx, path, false); err != nil {
			return time.Time{}, err
		}
	}
	where := "/repos/" + (&url.URL{Path: path}).EscapedPath() + "/commits/" + hash
	switch c.account.Kind {
	case Gitea:
		where = "/repos/" + (&url.URL{Path: path}).EscapedPath() + "/git/commits/" + hash
	case GitLab:
		where = "/projects/" + url.PathEscape(path) + "/repository/commits/" + hash
	}
	var out struct {
		At     time.Time `json:"committed_date"` // of GitLab
		Commit struct {
			Committer struct {
				Date time.Time `json:"date"`
			} `json:"committer"`
		} `json:"commit"`
	}
	if _, err := c.call(ctx, http.MethodGet, where, token, nil, &out); err != nil {
		return time.Time{}, err
	}
	if out.At.IsZero() {
		out.At = out.Commit.Committer.Date
	}
	return out.At.UTC(), nil
}

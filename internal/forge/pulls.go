package forge

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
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
		Number: p.Number, Title: p.Title, Author: p.User.Login, URL: p.URL, Branch: p.Head.Branch, Commit: p.Head.Commit, UpdatedAt: p.UpdatedAt.UTC(),
	}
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

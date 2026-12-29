// Package source fetches the code to deploy from a Git repository, without any
// program of the node (ADR-0025).
package source

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/memory"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	remoteName = "origin"
	branchRef  = "refs/heads/"
	maxNesting = 5 // submodules of submodules
	answerWait = 30 * time.Second
	maxHops    = 5
)

func init() {
	// A repository chooses the addresses of its submodules: they must not reach the
	// files of the node, nor its SSH keys.
	for _, scheme := range []string{"file", "ssh", "git"} {
		client.InstallProtocol(scheme, nil)
	}
	over := githttp.NewClient(&http.Client{
		Transport: newRoad(),
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= maxHops {
				return errors.New("too many redirections")
			}
			if first := via[0].URL; r.URL.Scheme != first.Scheme && r.URL.Scheme != "https" {
				return errors.New("redirected to an address without encryption")
			}
			return nil
		},
	})
	client.InstallProtocol("http", over)
	client.InstallProtocol("https", over)
}

// Repository is where the code is. It holds a secret when it is private.
type Repository struct {
	URL      string `json:"url"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"` // or a token
}

// Commit is one version of the code.
type Commit struct {
	Hash    string    `json:"hash"`
	Message string    `json:"message,omitempty"` // its first line
	Author  string    `json:"author,omitempty"`
	Time    time.Time `json:"time,omitzero"`
}

// Refs is what a repository offers to deploy.
type Refs struct {
	Default  string            `json:"default"` // branch
	Branches map[string]string `json:"branches"`
	Tags     map[string]string `json:"tags"` // the commit of each
}

// CheckURL accepts the addresses that forges give to clone over HTTP. It returns
// the address without what must not be there.
func CheckURL(address string) (string, error) {
	address = strings.TrimSpace(address)
	u, err := url.Parse(address)
	switch {
	case err != nil || u.Host == "" || strings.Trim(u.Path, "/") == "":
		return "", instance.Errorf(instance.CodeInvalid, "invalid repository %q: use its address, such as https://github.com/team/project", withoutSecret(address))
	case u.User != nil:
		return "", instance.Errorf(instance.CodeInvalid, "the address of the repository must not hold a password or a token")
	case u.Scheme != "https" && u.Scheme != "http":
		return "", instance.Errorf(instance.CodeInvalid, "invalid repository %q: only https:// and http:// addresses work", address)
	}
	u.RawQuery, u.Fragment, u.Path, u.RawPath = "", "", strings.TrimRight(u.Path, "/"), ""
	return u.String(), nil
}

func withoutSecret(address string) string {
	if _, rest, found := strings.Cut(address, "@"); found {
		return rest
	}
	return address
}

func (r Repository) auth() transport.AuthMethod {
	if r.Password == "" {
		return nil
	}
	name := r.Username
	if name == "" {
		name = "git" // the forges only look at the token
	}
	return &githttp.BasicAuth{Username: name, Password: r.Password}
}

// List asks a repository for its branches and tags.
func List(ctx context.Context, r Repository) (Refs, error) {
	out := Refs{Branches: map[string]string{}, Tags: map[string]string{}}
	remote := git.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: remoteName, URLs: []string{r.URL}})
	list, err := remote.ListContext(ctx, &git.ListOptions{Auth: r.auth(), PeelingOption: git.AppendPeeled})
	if errors.Is(err, transport.ErrEmptyRemoteRepository) {
		return out, nil
	}
	if err != nil {
		return out, explain(ctx, r, err)
	}
	for _, ref := range list {
		name := ref.Name()
		switch {
		case name == plumbing.HEAD:
			out.Default = ref.Target().Short()
		case name.IsBranch():
			out.Branches[name.Short()] = ref.Hash().String()
		case name.IsTag():
			tag, peeled := strings.CutSuffix(name.Short(), "^{}")
			if _, known := out.Tags[tag]; !known || peeled {
				out.Tags[tag] = ref.Hash().String()
			}
		}
	}
	return out, nil
}

// Fetch writes one commit in an empty directory, with its submodules but without
// its history.
func Fetch(ctx context.Context, r Repository, hash, dir string) (Commit, error) {
	if !plumbing.IsHash(hash) {
		return Commit{}, instance.Errorf(instance.CodeInvalid, "invalid commit %q", hash)
	}
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		return Commit{}, err
	}
	home := &servers{}
	if err := checkout(home.learn(ctx), repo, r, plumbing.NewHash(hash)); err != nil {
		return Commit{}, err
	}
	found, err := repo.CommitObject(plumbing.NewHash(hash))
	if err != nil {
		return Commit{}, err
	}
	if err := submodules(home.only(ctx), repo, r, 1); err != nil {
		return Commit{}, err
	}
	if err := usualModes(dir); err != nil {
		return Commit{}, fmt.Errorf("give the files of the commit their usual rights: %w", err)
	}
	return describe(found), nil
}

// usualModes gives the files the rights of an ordinary clone, whatever the umask of this
// program: an image keeps them, and its account must read what COPY took. The directory
// itself stays closed.
func usualModes(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return nil // a link has no rights of its own
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if info.Mode()&0o100 != 0 {
			mode = 0o755
		}
		return root.Chmod(name, mode)
	})
}

func describe(c *object.Commit) Commit {
	title, _, _ := strings.Cut(strings.TrimSpace(c.Message), "\n")
	return Commit{Hash: c.Hash.String(), Message: title, Author: c.Author.Name, Time: c.Author.When.UTC()}
}

func checkout(ctx context.Context, repo *git.Repository, r Repository, hash plumbing.Hash) error {
	remote, err := repo.CreateRemote(&config.RemoteConfig{Name: remoteName, URLs: []string{r.URL}})
	if errors.Is(err, git.ErrRemoteExists) {
		remote, err = repo.Remote(remoteName)
	}
	if err != nil {
		return err
	}
	fetch := func(from string, depth int) error {
		return remote.FetchContext(ctx, &git.FetchOptions{
			RemoteName: remoteName, RemoteURL: r.URL, // a submodule has the one that it was given
			Auth: r.auth(), Depth: depth, Tags: git.NoTags, RefSpecs: []config.RefSpec{config.RefSpec(from)},
		})
	}
	err = fetch(hash.String()+":"+branchRef+"deployed", 1)
	if errors.Is(err, git.ErrExactSHA1NotSupported) {
		// The large forges give any commit, a plain Git server only branches and tags.
		var list []*plumbing.Reference
		if list, err = remote.ListContext(ctx, &git.ListOptions{Auth: r.auth()}); err != nil {
			return explain(ctx, r, err)
		}
		if i := slices.IndexFunc(list, func(ref *plumbing.Reference) bool { return ref.Hash() == hash && ref.Name() != plumbing.HEAD }); i >= 0 {
			err = fetch(list[i].Name().String()+":"+branchRef+"deployed", 1)
		} else {
			err = fetch("+"+branchRef+"*:refs/remotes/"+remoteName+"/*", 0)
		}
	}
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return explain(ctx, r, err)
	}
	tree, err := repo.Worktree()
	if err != nil {
		return err
	}
	if err := tree.Checkout(&git.CheckoutOptions{Hash: hash, Force: true}); err != nil {
		return fmt.Errorf("write the files of the commit: %w", err)
	}
	return nil
}

func submodules(ctx context.Context, repo *git.Repository, r Repository, depth int) error {
	tree, err := repo.Worktree()
	if err != nil {
		return err
	}
	list, err := tree.Submodules()
	if err != nil {
		return instance.Errorf(instance.CodeInvalid, "the submodules cannot be read: %s", err)
	}
	if len(list) > 0 && depth > maxNesting {
		return instance.Errorf(instance.CodeInvalid, "the submodules go deeper than %d levels", maxNesting)
	}
	for _, sub := range list {
		name := sub.Config().Name
		from, err := r.submodule(sub.Config().URL)
		if err != nil {
			return instance.Errorf(instance.CodeInvalid, "submodule %q: %s", name, err)
		}
		state, err := sub.Status()
		if err != nil {
			return fmt.Errorf("submodule %q: %w", name, err)
		}
		if err := sub.Init(); err != nil && !errors.Is(err, git.ErrSubmoduleAlreadyInitialized) {
			return fmt.Errorf("submodule %q: %w", name, err)
		}
		inner, err := sub.Repository()
		if err != nil {
			return fmt.Errorf("submodule %q: %w", name, err)
		}
		err = checkout(ctx, inner, from, state.Expected)
		if err == nil {
			err = submodules(ctx, inner, from, depth+1)
		}
		if err != nil {
			return fmt.Errorf("submodule %q: %w", name, err)
		}
	}
	return nil
}

// submodule finds where a submodule is. The access of the repository only follows
// to the same server: a repository must not send it elsewhere.
func (r Repository) submodule(address string) (Repository, error) {
	base, err := url.Parse(r.URL)
	if err != nil {
		return Repository{}, err
	}
	if strings.HasPrefix(address, "./") || strings.HasPrefix(address, "../") {
		joined := *base
		joined.Path = path.Join(base.Path, address)
		return Repository{URL: joined.String(), Username: r.Username, Password: r.Password}, nil
	}
	// git@github.com:team/project.git, which the forges also serve over HTTPS.
	if user, rest, found := strings.Cut(address, "@"); found && user == "git" && !strings.Contains(rest, "://") {
		if host, name, found := strings.Cut(rest, ":"); found {
			address = "https://" + host + "/" + name
		}
	}
	address, err = CheckURL(address)
	if err != nil {
		return Repository{}, err
	}
	out := Repository{URL: address}
	if u, err := url.Parse(address); err == nil && u.Host == base.Host && u.Scheme == base.Scheme {
		out.Username, out.Password = r.Username, r.Password
	}
	return out, nil
}

// explain says what a person can do about a failure.
func explain(ctx context.Context, r Repository, err error) error {
	host := r.URL
	if u, parsed := url.Parse(r.URL); parsed == nil {
		host = u.Host
	}
	refused := []error{transport.ErrAuthenticationRequired, transport.ErrAuthorizationFailed, transport.ErrRepositoryNotFound}
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case slices.ContainsFunc(refused, func(target error) bool { return errors.Is(err, target) }):
		if r.Password != "" {
			return instance.Errorf(instance.CodeInvalid, "%s does not give %s with this access: it may have expired, or not cover this repository", host, r.URL)
		}
		return instance.Errorf(instance.CodeInvalid, "%s has no public repository at %s: check the address, or give an access if it is private", host, r.URL)
	case errors.Is(err, errPrivate):
		return instance.Errorf(instance.CodeInvalid, "%s is on a private network: a submodule can only be there on the same server as its repository", host)
	case errors.Is(err, git.NoMatchingRefSpecError{}), errors.Is(err, plumbing.ErrObjectNotFound):
		return instance.Errorf(instance.CodeInvalid, "%s no longer has this commit", r.URL)
	default:
		return instance.Errorf(instance.CodeUnavailable, "cannot read %s: %s", r.URL, err)
	}
}

// Latest returns the last commit of a branch.
func Latest(ctx context.Context, r Repository, branch string) (string, error) {
	refs, err := List(ctx, r)
	if err != nil {
		return "", err
	}
	hash, found := refs.Branches[branch]
	if !found {
		return "", instance.Errorf(instance.CodeInvalid, "%s has no branch %q", r.URL, branch)
	}
	return hash, nil
}

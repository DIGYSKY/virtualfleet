package source

import (
	"context"
	"io"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/sideband"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// History is how far Holds looks back.
const History = 1000

// Holds says whether a commit is among the last ones of a branch: a forge also gives those
// that are only in a pull request, or in the fork of anyone. It writes the history in an
// empty directory, without the files when the server can leave them out.
func Holds(ctx context.Context, r Repository, branch, hash, dir string) (bool, error) {
	return holds(ctx, r, branch, hash, dir, History)
}

func holds(ctx context.Context, r Repository, branch, hash, dir string, depth int) (held bool, err error) {
	at, err := transport.NewEndpoint(r.URL)
	if err != nil {
		return false, err
	}
	c, err := client.NewClient(at)
	if err != nil {
		return false, err
	}
	session, err := c.NewUploadPackSession(at, r.auth())
	if err != nil {
		return false, explain(ctx, r, err)
	}
	defer func() { _ = session.Close() }()
	refs, err := session.AdvertisedReferencesContext(ctx)
	if err != nil {
		return false, explain(ctx, r, err)
	}
	tip, found := refs.References[branchRef+branch]
	if !found {
		return false, instance.Errorf(instance.CodeInvalid, "%s has no branch %q", r.URL, branch)
	}
	target := plumbing.NewHash(hash)
	if tip == target {
		return true, nil
	}

	ask := packp.NewUploadPackRequestFromCapabilities(refs.Capabilities)
	ask.Wants, ask.Depth = []plumbing.Hash{tip}, packp.DepthCommits(depth)
	if err := ask.Capabilities.Set(capability.Shallow); err != nil {
		return false, err
	}
	if refs.Capabilities.Supports(capability.Filter) {
		if err := ask.Capabilities.Set(capability.Filter); err != nil {
			return false, err
		}
		ask.Filter = packp.FilterTreeDepth(0)
	}
	answer, err := session.UploadPack(ctx, ask)
	if err != nil {
		return false, explain(ctx, r, err)
	}
	defer func() { _ = answer.Close() }()
	repo, err := git.PlainInit(dir, true)
	if err != nil {
		return false, err
	}
	var pack io.Reader = answer
	switch {
	case ask.Capabilities.Supports(capability.Sideband64k):
		pack = sideband.NewDemuxer(sideband.Sideband64k, answer)
	case ask.Capabilities.Supports(capability.Sideband):
		pack = sideband.NewDemuxer(sideband.Sideband, answer)
	}
	if err := packfile.UpdateObjectStorage(repo.Storer, pack); err != nil {
		return false, explain(ctx, r, err)
	}

	// What counts is the way from the branch, not what the server sent.
	seen, next := map[plumbing.Hash]bool{tip: true}, []plumbing.Hash{tip}
	for len(next) > 0 {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		one, err := object.GetCommit(repo.Storer, next[0])
		next = next[1:]
		if err != nil {
			continue // older than what was asked for
		}
		if one.Hash == target {
			return true, nil
		}
		for _, parent := range one.ParentHashes {
			if !seen[parent] {
				seen[parent] = true
				next = append(next, parent)
			}
		}
	}
	return false, nil
}

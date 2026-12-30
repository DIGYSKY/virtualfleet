package core

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	keptDownloads = 20 // that failed
	checkers      = 4
	latestTimeout = 20 * time.Second
	latestTag     = ":latest"
)

// ImageState says what is happening to an image.
type ImageState string

// The states of an image.
const (
	ImageReady       ImageState = "ready"
	ImageDownloading ImageState = "downloading"
	ImageFailed      ImageState = "failed"
)

// ImageUpdate says how an image compares with what is published.
type ImageUpdate string

// The results of a comparison. It is empty before one.
const (
	ImageCurrent   ImageUpdate = "current"
	ImageAvailable ImageUpdate = "available" // the node does not have the latest version
	ImageOld       ImageUpdate = "old"       // the node also has a newer version
)

// StoredImage is an image of the node, or one on its way.
type StoredImage struct {
	instance.StoredImage
	State  ImageState
	Update ImageUpdate
	Error  string // of the last download
	// Outdated names the containers that do not run the latest version of this
	// name. UpdateImage replaces them.
	Outdated []string
}

// ImageRequest names an image.
type ImageRequest struct {
	Kind instance.Kind
	Name string // or ID, for a deletion
}

func (r ImageRequest) key() string { return string(r.Kind) + " " + r.Name }

// tagged writes the tag that Docker assumes.
func (r ImageRequest) tagged() ImageRequest {
	r.Name = strings.TrimSpace(r.Name)
	if r.Kind == instance.Container && r.Name != "" && !strings.ContainsAny(r.Name[strings.LastIndexByte(r.Name, '/')+1:], ":@") {
		r.Name += latestTag
	}
	return r
}

// download is one in progress, or that failed.
type download struct {
	ImageRequest
	began time.Time
	err   string // empty while it runs
}

// imageKeeper downloads images, and remembers which versions are published. It
// stays in memory: a download that a restart cuts is asked for again.
type imageKeeper struct {
	start chan func(context.Context)

	mu        sync.Mutex
	downloads map[string]*download
	latest    map[string]string // the published version, by key
}

func newImageKeeper() *imageKeeper {
	return &imageKeeper{start: make(chan func(context.Context)), downloads: map[string]*download{}, latest: map[string]string{}}
}

func (k *imageKeeper) run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		select {
		case <-ctx.Done():
			return
		case work := <-k.start:
			wg.Go(func() { work(ctx) })
		}
	}
}

// StoredImages lists the images of the node.
func (s *Service) StoredImages(ctx context.Context) ([]StoredImage, []string, error) {
	// Before the list: an image whose download ends meanwhile is in one or the other.
	s.images.mu.Lock()
	downloads := make(map[string]download, len(s.images.downloads))
	for key, d := range s.images.downloads {
		downloads[key] = *d
	}
	s.images.mu.Unlock()
	list, failures := s.agent.StoredImages(ctx, instance.Managed{})
	instances, err := s.onNode(ctx)
	if err != nil {
		return nil, nil, err
	}
	stale, _, err := s.staleImages(ctx)
	if err != nil {
		return nil, nil, err
	}
	s.images.mu.Lock()
	defer s.images.mu.Unlock()
	has := map[string]bool{}
	for _, i := range list {
		for _, version := range append([]string{i.Version}, i.Also...) {
			has[ImageRequest{i.Kind, i.Name}.key()+" "+version] = true
		}
	}
	out := make([]StoredImage, 0, len(list))
	seen := map[string]bool{}
	for _, i := range list {
		item, key := StoredImage{StoredImage: i, State: ImageReady}, ImageRequest{i.Kind, i.Name}.key()
		if latest := s.images.latest[key]; i.Name != "" && latest != "" {
			switch {
			case latest == i.Version || slices.Contains(i.Also, latest):
				item.Update, item.Version = ImageCurrent, latest
			case has[key+" "+latest]:
				item.Update = ImageOld
			default:
				item.Update = ImageAvailable
			}
		}
		if i.Kind == instance.Container && i.Name != "" {
			for _, behind := range stale[i.Name] {
				item.Outdated = append(item.Outdated, behind.Name)
			}
		}
		if i.Old && item.Update != ImageCurrent { // known without asking anyone
			item.Update = ImageOld
		}
		if d, found := downloads[key]; found && i.Name != "" && item.Update != ImageOld && !seen[key] {
			item.State, item.Error = d.state(), d.err
			seen[key] = true
		}
		for _, one := range instances { // those that its engine lost, or does not have yet
			if one.Kind == i.Kind && one.Kind == instance.Container && (ImageRequest{one.Kind, one.Spec.Image}).tagged().Name == i.Name && !slices.Contains(item.UsedBy, one.Name) {
				item.UsedBy = append(item.UsedBy, one.Name)
			}
		}
		out = append(out, item)
	}
	for key, d := range downloads {
		if !seen[key] {
			out = append(out, StoredImage{StoredImage: instance.StoredImage{Kind: d.Kind, ID: d.Name, Name: d.Name}, State: d.state(), Error: d.err})
		}
	}
	slices.SortStableFunc(out, func(a, b StoredImage) int {
		return cmp.Or(cmp.Compare(b.Kind, a.Kind), cmp.Compare(a.Name+a.Title, b.Name+b.Title), b.CreatedAt.Compare(a.CreatedAt))
	})
	return out, warnings(ctx, s.agent, instances, failures), nil
}

func (d download) state() ImageState {
	if d.err != "" {
		return ImageFailed
	}
	return ImageDownloading
}

// latestImage asks for the published version of an image, and remembers it.
func (s *Service) latestImage(ctx context.Context, req ImageRequest) error {
	ctx, cancel := context.WithTimeout(ctx, latestTimeout)
	defer cancel()
	version, err := s.agent.LatestImage(ctx, req.Kind, req.Name)
	if err != nil {
		return err
	}
	s.images.mu.Lock()
	defer s.images.mu.Unlock()
	s.images.latest[req.key()] = version
	return nil
}

// FetchImage downloads the latest version of an image in the background. It
// first makes sure that the image exists.
func (s *Service) FetchImage(ctx context.Context, req ImageRequest) error {
	if req.Kind != instance.VM && req.Kind != instance.Container {
		return invalid("unknown type %q: use vm or ctr", req.Kind)
	}
	if req = req.tagged(); req.Name == "" {
		return invalid("the image is missing")
	}
	if err := s.latestImage(ctx, req); err != nil {
		if instance.CodeOf(err) == instance.CodeInternal {
			return invalid("cannot find the image %s: %s", req.Name, err)
		}
		return err
	}
	d := &download{ImageRequest: req, began: time.Now()}
	k := s.images
	k.mu.Lock()
	if old := k.downloads[req.key()]; old != nil && old.err == "" {
		k.mu.Unlock()
		return nil // on its way already
	}
	k.downloads[req.key()] = d
	k.mu.Unlock()
	work := func(ctx context.Context) {
		err := s.agent.FetchImage(ctx, req.Kind, req.Name)
		k.mu.Lock()
		if err != nil {
			d.err = err.Error()
			k.forgetOld()
		} else {
			delete(k.downloads, req.key())
		}
		k.mu.Unlock()
		signal(s.freshness.early)
		s.publish(StorageEvent, "image downloaded")
	}
	select {
	case k.start <- work:
	case <-ctx.Done():
		k.mu.Lock()
		delete(k.downloads, req.key())
		k.mu.Unlock()
		return ctx.Err()
	}
	s.publish(StorageEvent, "image downloading")
	return nil
}

// forgetOld must be called with the lock held.
func (k *imageKeeper) forgetOld() {
	var failed []*download
	for _, d := range k.downloads {
		if d.err != "" {
			failed = append(failed, d)
		}
	}
	slices.SortFunc(failed, func(a, b *download) int { return a.began.Compare(b.began) })
	for _, d := range failed[:max(0, len(failed)-keptDownloads)] {
		delete(k.downloads, d.key())
	}
}

// CheckImages asks which images have a newer version, then lists them. An image
// that nobody publishes, such as one built here, is left as it is.
func (s *Service) CheckImages(ctx context.Context) ([]StoredImage, []string, error) {
	list, _ := s.agent.StoredImages(ctx, instance.Managed{})
	wanted := map[string]ImageRequest{}
	for _, i := range list {
		if req := (ImageRequest{i.Kind, i.Name}); i.Name != "" && !strings.Contains(i.Name, "@") && !strings.HasPrefix(i.Name, compose.BuiltImages) {
			wanted[req.key()] = req
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed []string
	found := map[string]string{} // of containers
	slots := make(chan struct{}, checkers)
	for _, req := range wanted {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			err := s.latestImage(ctx, req)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = append(failed, req.Name)
			} else if req.Kind == instance.Container {
				s.images.mu.Lock()
				found[req.Name] = s.images.latest[req.key()]
				s.images.mu.Unlock()
			}
		})
	}
	wg.Wait()
	if err := s.notePublished(ctx, found, list, nil); err != nil {
		return nil, nil, err
	}
	signal(s.freshness.early)
	s.publish(StorageEvent, "images checked")
	out, warnings, err := s.StoredImages(ctx)
	if len(failed) > 0 {
		slices.Sort(failed)
		warnings = append(warnings, fmt.Sprintf("no published version was found for %s", strings.Join(failed, ", ")))
	}
	return out, warnings, err
}

func (s *Service) checkDeleteImage(ctx context.Context, req ImageRequest) (StoredImage, error) {
	list, failures, err := s.StoredImages(ctx)
	if err != nil {
		return StoredImage{}, err
	}
	i := slices.IndexFunc(list, func(i StoredImage) bool { return i.Kind == req.Kind && i.ID == req.Name })
	if i < 0 {
		err := instance.Errorf(instance.CodeNotFound, "the node has no image %q", req.Name)
		if len(failures) > 0 {
			err.Message += " (but some engines do not answer: " + strings.Join(failures, ", ") + ")"
		}
		return StoredImage{}, err
	}
	if by := list[i].UsedBy; len(by) > 0 {
		return list[i], inUse(by, "the image %s is used by %s", req.Name, strings.Join(by, ", "))
	}
	if list[i].State == ImageDownloading {
		return list[i], instance.Errorf(instance.CodeBusy, "the image %s is being downloaded", req.Name)
	}
	return list[i], nil
}

// oldImages lists the old versions that nothing uses.
func (s *Service) oldImages(ctx context.Context) ([]StoredImage, []string, error) {
	list, failures, err := s.StoredImages(ctx)
	return slices.DeleteFunc(list, func(i StoredImage) bool {
		return i.Update != ImageOld || i.State != ImageReady || len(i.UsedBy) > 0
	}), failures, err
}

// PlanDeleteOldImages says what DeleteOldImages would do.
func (s *Service) PlanDeleteOldImages(ctx context.Context) (Plan, error) {
	list, failures, err := s.oldImages(ctx)
	if err != nil {
		return Plan{}, err
	}
	out := Plan{Warnings: failures}
	var size int64
	for _, i := range list {
		size += i.Size
		out.Actions = append(out.Actions, fmt.Sprintf("delete the image %s, version %s, of %s", cmp.Or(i.Name, i.Title, i.ID), i.Version, units.FormatSize(i.Size)))
	}
	if len(list) == 0 {
		out.Actions = []string{"nothing: the node has no old version that is not used"}
	} else {
		out.Actions = append(out.Actions, "free "+units.FormatSize(size)+" at most: images may share a part of it")
	}
	return out, nil
}

// DeleteOldImages deletes every version that nothing uses and that a newer one
// replaced. Nobody but the user asks for it (ADR-0021).
func (s *Service) DeleteOldImages(ctx context.Context) error {
	list, _, err := s.oldImages(ctx)
	if err != nil {
		return err
	}
	var kept []string
	var cause error
	for _, i := range list {
		if err := s.agent.DeleteImage(ctx, instance.Managed{}, i.Kind, i.ID); err != nil {
			kept, cause = append(kept, i.ID), err
		}
	}
	s.publish(StorageEvent, "images deleted")
	switch {
	case cause == nil:
		return nil
	case len(kept) == 1 && len(list) == 1:
		return cause
	}
	return instance.Errorf(instance.CodeOf(cause), "%d of the %d old images are deleted, but not %s: %s", len(list)-len(kept), len(list), strings.Join(kept, ", "), cause)
}

// PlanDeleteImage says what DeleteImage would do.
func (s *Service) PlanDeleteImage(ctx context.Context, req ImageRequest) (Plan, error) {
	i, err := s.checkDeleteImage(ctx, req)
	return Plan{Actions: []string{fmt.Sprintf("delete the image %s, version %s", req.Name, i.Version)}}, err
}

// DeleteImage deletes an image that nothing uses, or forgets a download that
// failed.
func (s *Service) DeleteImage(ctx context.Context, req ImageRequest) error {
	i, err := s.checkDeleteImage(ctx, req)
	if err != nil {
		return err
	}
	if i.Version != "" { // else, it never came
		if err := s.agent.DeleteImage(ctx, instance.Managed{}, i.Kind, i.ID); err != nil {
			return err
		}
	}
	s.images.mu.Lock()
	delete(s.images.downloads, ImageRequest{i.Kind, i.Name}.key())
	s.images.mu.Unlock()
	s.publish(StorageEvent, "image deleted")
	return nil
}

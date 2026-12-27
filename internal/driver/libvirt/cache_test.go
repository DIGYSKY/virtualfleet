package libvirt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
)

// memoryShelf keeps the names of the images, the last one being the newest.
type memoryShelf struct {
	mu     sync.Mutex
	images []string
}

func (s *memoryShelf) find(_ context.Context, name string) (*golibvirt.StorageVol, error) {
	return s.last(func(i string) bool { return i == name })
}

func (s *memoryShelf) newest(_ context.Context, key, format string) (*golibvirt.StorageVol, error) {
	return s.last(func(i string) bool { return strings.HasPrefix(i, key+"-") && strings.HasSuffix(i, "."+format) })
}

func (s *memoryShelf) last(is func(string) bool) (*golibvirt.StorageVol, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for n := len(s.images) - 1; n >= 0; n-- {
		if is(s.images[n]) {
			return &golibvirt.StorageVol{Pool: fallbackPool, Name: s.images[n]}, nil
		}
	}
	return nil, nil
}

func (s *memoryShelf) add(_ context.Context, file, name, _ string) (golibvirt.StorageVol, error) {
	if _, err := os.Stat(file); err != nil {
		return golibvirt.StorageVol{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.images = append(s.images, name)
	return golibvirt.StorageVol{Pool: fallbackPool, Name: name}, nil
}

// publisher serves images. A download waits for hold, by path, when there is one.
type publisher struct {
	*httptest.Server
	downloads atomic.Int32
	content   atomic.Value // string
	hold      map[string]chan struct{}
}

func newPublisher(t *testing.T) (*publisher, *imageCache, *memoryShelf) {
	t.Helper()
	p := &publisher{hold: map[string]chan struct{}{}}
	p.content.Store("one")
	p.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content := p.content.Load().(string)
		w.Header().Set("Etag", content)
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush() // the version only takes the headers
		if hold := p.hold[r.URL.Path]; hold != nil {
			select {
			case <-hold:
			case <-r.Context().Done():
				return
			}
		}
		if _, err := fmt.Fprint(w, content); err == nil {
			p.downloads.Add(1)
		}
	}))
	t.Cleanup(p.Close)
	shelf := &memoryShelf{}
	return p, &imageCache{shelf: shelf, http: p.Client(), tempDir: t.TempDir()}, shelf
}

func TestImageIsReused(t *testing.T) {
	p, cache, shelf := newPublisher(t)
	first, err := cache.get(t.Context(), p.URL+"/a.qcow2", "qcow2")
	if err != nil {
		t.Fatal(err)
	}
	again, err := cache.get(t.Context(), p.URL+"/a.qcow2", "qcow2")
	if err != nil || again != first || len(shelf.images) != 1 {
		t.Errorf("again = %v %v, with %q", again, err, shelf.images)
	}
	p.content.Store("two")
	next, err := cache.get(t.Context(), p.URL+"/a.qcow2", "qcow2")
	if err != nil || next == first || len(shelf.images) != 2 {
		t.Errorf("a new version = %v %v, with %q", next, err, shelf.images)
	}
	if left, err := os.ReadDir(cache.tempDir); err != nil || len(left) > 0 {
		t.Errorf("left behind: %v %v", left, err)
	}
}

func TestChosenVersionOfAnImage(t *testing.T) {
	_, cache, shelf := newPublisher(t)
	shelf.images = []string{"debian-13-0123456789ab.qcow2", "debian-13-ba9876543210.qcow2"}
	cache.http = &http.Client{Transport: offline{}}
	got, err := cache.get(t.Context(), "debian-13@0123456789ab", "qcow2") // without asking anyone
	if err != nil || got.Name != shelf.images[0] {
		t.Errorf("get() = %v %v", got, err)
	}
	if _, err := cache.get(t.Context(), "debian-13@000000000000", "qcow2"); !errors.Is(err, errOffline) {
		t.Errorf("a version that is not there = %v", err)
	}
}

func TestOneDownloadForSeveralVMs(t *testing.T) {
	p, cache, shelf := newPublisher(t)
	release := make(chan struct{})
	p.hold["/a.qcow2"] = release
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if _, err := cache.get(t.Context(), p.URL+"/a.qcow2", "qcow2"); err != nil {
				t.Error(err)
			}
		})
	}
	close(release)
	wg.Wait()
	if len(shelf.images) != 1 {
		t.Errorf("images = %q", shelf.images)
	}
}

func TestAnImageDoesNotWaitForAnother(t *testing.T) {
	p, cache, _ := newPublisher(t)
	if _, err := cache.get(t.Context(), p.URL+"/ready.qcow2", "qcow2"); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	p.hold["/slow.qcow2"] = release
	done := make(chan error, 1)
	go func() {
		_, err := cache.get(t.Context(), p.URL+"/slow.qcow2", "qcow2")
		done <- err
	}()
	_, slow, _ := lookupImage(p.URL + "/slow.qcow2")
	for {
		unlock, free := cache.busy.try(slow)
		if !free {
			break
		}
		unlock()
		time.Sleep(time.Millisecond)
	}
	for _, name := range []string{"/ready.qcow2", "/other.qcow2"} {
		if _, err := cache.get(t.Context(), p.URL+name, "qcow2"); err != nil {
			t.Errorf("%s = %v", name, err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if _, err := cache.get(ctx, p.URL+"/slow.qcow2", "qcow2"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the same image = %v, want it to wait", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Error(err)
	}
}

var errOffline = errors.New("no route to host")

type offline struct{}

func (offline) RoundTrip(*http.Request) (*http.Response, error) { return nil, errOffline }

func TestImageWithoutInternet(t *testing.T) {
	p, cache, shelf := newPublisher(t)
	online := cache.http
	cache.http = &http.Client{Transport: offline{}}
	if _, err := cache.get(t.Context(), p.URL+"/a.qcow2", "qcow2"); !errors.Is(err, errOffline) {
		t.Errorf("without any version = %v", err)
	}
	cache.http = online
	for _, content := range []string{"one", "two"} {
		p.content.Store(content)
		if _, err := cache.get(t.Context(), p.URL+"/a.qcow2", "qcow2"); err != nil {
			t.Fatal(err)
		}
	}
	cache.http = &http.Client{Transport: offline{}}
	got, err := cache.get(t.Context(), p.URL+"/a.qcow2", "qcow2")
	if err != nil || got.Name != shelf.images[1] {
		t.Errorf("get() = %v %v, want the newest of %q", got, err, shelf.images)
	}
}

func TestDamagedImageIsNotKept(t *testing.T) {
	p, cache, shelf := newPublisher(t)
	wrong := sha256.Sum256([]byte("another"))
	if _, err := cache.get(t.Context(), p.URL+"/a.qcow2#sha256="+hex.EncodeToString(wrong[:]), "qcow2"); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("get() = %v", err)
	}
	if left, err := os.ReadDir(cache.tempDir); err != nil || len(left) > 0 || len(shelf.images) > 0 {
		t.Errorf("kept: %v %v %q", left, err, shelf.images)
	}
}

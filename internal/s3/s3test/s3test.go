// Package s3test is a small S3 storage for the tests, that checks the signatures.
package s3test

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/s3"
	"github.com/DIGYSKY/virtualfleet/internal/sigv4"
)

// The only keys, region and bucket that it knows.
const (
	AccessKey = "GK0123456789abcdef"
	SecretKey = "not-to-be-seen-anywhere"
	Region    = "garage"
	Name      = "backups"
)

type object struct {
	data     []byte
	modified time.Time
}

type pending struct {
	key     string
	started time.Time
	pieces  map[int][]byte
}

// Failure may refuse a request: with a status, a code of S3, and whether to cut the line
// instead.
type Failure func(r *http.Request) (status int, code string, cut bool)

// Away refuses everything for now.
func Away(*http.Request) (int, string, bool) { return http.StatusServiceUnavailable, "SlowDown", false }

// Server is the storage.
type Server struct {
	*httptest.Server

	mu      sync.Mutex
	fail    Failure
	objects map[string]object
	pending map[string]*pending
	count   int
	asked   []string
}

// New starts a storage that lasts as long as the test.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{objects: map[string]object{}, pending: map[string]*pending{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Bucket is how to reach it.
func (s *Server) Bucket() s3.Bucket {
	return s3.Bucket{Endpoint: s.URL, Region: Region, Name: Name, Prefix: "vf/node", AccessKey: AccessKey, SecretKey: SecretKey}
}

// Fail changes what goes wrong. With nil, all is well.
func (s *Server) Fail(how Failure) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = how
}

// Keys lists what it holds.
func (s *Server) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.objects))
}

// Pendings counts the uploads that nobody ended.
func (s *Server) Pendings() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending)
}

// Asked lists the requests so far.
func (s *Server) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

// Object gives the content of a file.
func (s *Server) Object(key string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.objects[key].data)
}

// Set writes a file behind the back of everyone, as if it was that old.
func (s *Server) Set(key string, data []byte, age time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = object{data, time.Now().Add(-age)}
}

// Remove deletes a file behind the back of everyone.
func (s *Server) Remove(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
}

// Forget begins an upload that nobody will end.
func (s *Server) Forget(key string, age time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.count++
	s.pending[strconv.Itoa(s.count)] = &pending{key: key, started: time.Now().Add(-age), pieces: map[int][]byte{}}
}

func refuse(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<?xml version=\"1.0\"?><Error><Code>%s</Code><Message>%s</Message><Region>%s</Region></Error>", code, message, Region)
}

func answer(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/xml")
	_ = xml.NewEncoder(w).Encode(body)
}

// signed signs the same request again, with the right keys.
func signed(r *http.Request, sum string) bool {
	again := r.Clone(r.Context())
	again.URL.Host = r.Host
	at, err := time.Parse("20060102T150405Z", r.Header.Get("X-Amz-Date"))
	if err != nil || time.Since(at).Abs() > 15*time.Minute || r.Header.Get("X-Amz-Content-Sha256") != sum {
		return false
	}
	sigv4.Sign(again, sum, sigv4.Keys{ID: AccessKey, Secret: SecretKey}, Region, "s3", at)
	return again.Header.Get("Authorization") == r.Header.Get("Authorization")
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, r.Method+" "+r.URL.RequestURI())
	if s.fail != nil {
		if status, code, cut := s.fail(r); cut {
			panic(http.ErrAbortHandler)
		} else if status != 0 {
			refuse(w, status, code, "the test said so")
			return
		}
	}
	said := r.Header.Get("Authorization")
	switch {
	case !strings.Contains(said, "Credential="+AccessKey+"/"):
		refuse(w, http.StatusForbidden, "InvalidAccessKeyId", "who is it?")
		return
	case !strings.Contains(said, "/"+Region+"/s3/"):
		refuse(w, http.StatusBadRequest, "AuthorizationHeaderMalformed", "unexpected scope")
		return
	case !signed(r, sigv4.Sum(body)):
		refuse(w, http.StatusForbidden, "SignatureDoesNotMatch", "no")
		return
	}
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if bucket != Name {
		refuse(w, http.StatusNotFound, "NoSuchBucket", "no such bucket")
		return
	}
	s.act(w, r, key, body)
}

func (s *Server) act(w http.ResponseWriter, r *http.Request, key string, body []byte) {
	query := r.URL.Query()
	id := query.Get("uploadId")
	if id != "" && (s.pending[id] == nil || s.pending[id].key != key) {
		refuse(w, http.StatusNotFound, "NoSuchUpload", "no such upload")
		return
	}
	switch {
	case key == "" && query.Has("uploads"):
		s.uploads(w, query.Get("prefix"))
	case key == "":
		s.list(w, query.Get("prefix"), query.Get("continuation-token"))
	case r.Method == http.MethodPost && query.Has("uploads"):
		s.count++
		id := strconv.Itoa(s.count)
		s.pending[id] = &pending{key: key, started: time.Now(), pieces: map[int][]byte{}}
		answer(w, struct {
			XMLName  xml.Name `xml:"InitiateMultipartUploadResult"`
			UploadID string   `xml:"UploadId"`
		}{UploadID: id})
	case r.Method == http.MethodPost:
		s.join(w, key, id, body)
	case r.Method == http.MethodPut && id != "":
		n, _ := strconv.Atoi(query.Get("partNumber"))
		s.pending[id].pieces[n] = body
		w.Header().Set("ETag", tag(body))
	case r.Method == http.MethodPut:
		s.objects[key] = object{body, time.Now()}
		w.Header().Set("ETag", tag(body))
	case r.Method == http.MethodDelete && id != "":
		delete(s.pending, id)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodDelete:
		delete(s.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		s.give(w, r, key)
	}
}

func tag(data []byte) string { return `"` + sigv4.Sum(data)[:32] + `"` }

func (s *Server) give(w http.ResponseWriter, r *http.Request, key string) {
	o, ok := s.objects[key]
	if !ok {
		refuse(w, http.StatusNotFound, "NoSuchKey", "no such key")
		return
	}
	if want := r.Header.Get("If-Match"); want != "" && want != tag(o.data) {
		refuse(w, http.StatusPreconditionFailed, "PreconditionFailed", "it changed")
		return
	}
	w.Header().Set("ETag", tag(o.data))
	data, status := o.data, http.StatusOK
	if from, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ok {
		at, _ := strconv.Atoi(strings.TrimSuffix(from, "-"))
		data, status = data[at:], http.StatusPartialContent
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (s *Server) join(w http.ResponseWriter, key, id string, body []byte) {
	var asked struct {
		Part []struct {
			PartNumber int
			ETag       string
		}
	}
	if err := xml.Unmarshal(body, &asked); err != nil {
		refuse(w, http.StatusBadRequest, "MalformedXML", "what?")
		return
	}
	var data []byte
	for n, p := range asked.Part {
		piece, ok := s.pending[id].pieces[p.PartNumber]
		if !ok || p.PartNumber != n+1 || tag(piece) != p.ETag {
			refuse(w, http.StatusBadRequest, "InvalidPart", "a piece is missing")
			return
		}
		data = append(data, piece...)
	}
	s.objects[key] = object{data, time.Now()}
	delete(s.pending, id)
	answer(w, struct {
		XMLName xml.Name `xml:"CompleteMultipartUploadResult"`
		Key     string
	}{Key: key})
}

const page = 3 // small, so that the tests see several of them

func (s *Server) list(w http.ResponseWriter, prefix, after string) {
	type content struct {
		Key          string
		Size         int
		LastModified time.Time
	}
	out := struct {
		XMLName               xml.Name `xml:"ListBucketResult"`
		Contents              []content
		IsTruncated           bool
		NextContinuationToken string `xml:",omitempty"`
	}{}
	for _, key := range slices.Sorted(maps.Keys(s.objects)) {
		if !strings.HasPrefix(key, prefix) || key <= after {
			continue
		}
		if len(out.Contents) == page {
			out.IsTruncated, out.NextContinuationToken = true, out.Contents[page-1].Key
			break
		}
		out.Contents = append(out.Contents, content{key, len(s.objects[key].data), s.objects[key].modified})
	}
	answer(w, out)
}

func (s *Server) uploads(w http.ResponseWriter, prefix string) {
	type upload struct {
		Key       string
		UploadID  string `xml:"UploadId"`
		Initiated time.Time
	}
	out := struct {
		XMLName xml.Name `xml:"ListMultipartUploadsResult"`
		Upload  []upload
	}{}
	for id, p := range s.pending {
		if strings.HasPrefix(p.key, prefix) {
			out.Upload = append(out.Upload, upload{p.key, id, p.started})
		}
	}
	slices.SortFunc(out.Upload, func(a, b upload) int { return cmp.Compare(a.UploadID, b.UploadID) })
	answer(w, out)
}

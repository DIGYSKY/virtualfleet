package s3

import (
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/sigv4"
)

const (
	dialTimeout = 10 * time.Second
	// stall is how long nothing may move before a request is given up. The whole
	// request has no limit: a slow line takes hours.
	stall     = 2 * time.Minute
	joinStall = 10 * time.Minute // to put the pieces of a file together
	maxAnswer = 8 << 20
	maxQuoted = 300 // characters of what a storage says
	maxPages  = 10_000

	// attempts of a request, whose waits double from firstWait to lastWait: about two
	// minutes in all.
	attempts  = 8
	firstWait = time.Second
	lastWait  = time.Minute
)

// Client reads and writes in one bucket. Its names are those of files under the prefix.
type Client struct {
	bucket Bucket
	http   *http.Client
	tries  int
	wait   time.Duration
	stall  time.Duration
}

var transport = &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext,
	ForceAttemptHTTP2:     true,
	MaxIdleConnsPerHost:   8,
	IdleConnTimeout:       time.Minute,
	TLSHandshakeTimeout:   dialTimeout,
	ExpectContinueTimeout: time.Second,
	DisableCompression:    true, // the files must come as they are
}

// New returns a client that tries again for about two minutes when the storage does not
// answer.
func New(b Bucket) *Client {
	return &Client{bucket: b, tries: attempts, wait: firstWait, stall: stall, http: &http.Client{
		Transport: transport,
		// What is signed must not follow to another server.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Once returns a client that says at once that the storage does not answer.
func (c *Client) Once() *Client {
	out := *c
	out.tries = 1
	return &out
}

// refusal is an answer that is not a success.
type refusal struct {
	status  int
	code    string
	message string
	region  string // the right one, when the storage tells it
}

func (r *refusal) Error() string {
	return cmp.Or(quoted(r.message), r.code, http.StatusText(r.status), strconv.Itoa(r.status))
}

func quoted(message string) string {
	message = strings.Join(strings.Fields(message), " ")
	if len(message) > maxQuoted {
		message = strings.ToValidUTF8(message[:maxQuoted], "")
	}
	return message
}

// passing says whether the same request may work a little later.
func (r *refusal) passing() bool {
	switch r.code {
	case "SlowDown", "RequestTimeout", "InternalError", "ServiceUnavailable":
		return true
	}
	switch r.status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// full says whether room is missing. Each storage has its own words for it, and Garage
// only has the message.
func (r *refusal) full() bool {
	return r.status == http.StatusInsufficientStorage || strings.Contains(r.code, "Quota") || strings.Contains(r.code, "StorageFull") ||
		strings.Contains(strings.ToLower(r.message), "quota")
}

func readRefusal(resp *http.Response) *refusal {
	out := &refusal{status: resp.StatusCode, region: resp.Header.Get("X-Amz-Bucket-Region")}
	var said struct {
		XMLName xml.Name
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
		Region  string `xml:"Region"`
	}
	if xml.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&said) == nil {
		out.code, out.message, out.region = said.Code, said.Message, cmp.Or(said.Region, out.region)
	}
	return out
}

// explain says what an error means for someone who gave an address and two keys.
func (c *Client) explain(err error) error {
	var r *refusal
	if !errors.As(err, &r) {
		return err
	}
	host := strings.TrimPrefix(strings.TrimPrefix(c.bucket.Endpoint, "https://"), "http://")
	switch r.code {
	case "NoSuchKey":
		return fs.ErrNotExist
	case "NoSuchBucket":
		return invalid("%s has no bucket named %q", host, c.bucket.Name)
	case "InvalidAccessKeyId":
		return invalid("%s does not know this access key", host)
	case "SignatureDoesNotMatch":
		return invalid("%s refuses the signature: check the secret key", host)
	case "RequestTimeTooSkewed", "RequestExpired":
		return instance.Errorf(instance.CodeUnavailable, "%s finds that the request has a wrong date: check the clock of the node", host)
	case "AuthorizationHeaderMalformed", "PermanentRedirect", "TemporaryRedirect", "IllegalLocationConstraintException":
		if r.region != "" && r.region != c.bucket.Region {
			return invalid("the region of this bucket is %q, not %q", r.region, c.bucket.Region)
		}
		return invalid("%s refuses this address or this region: %s", host, r)
	}
	switch {
	case r.full():
		return invalid("%s has no room left: %s", host, r)
	case r.status == http.StatusNotFound:
		return fs.ErrNotExist
	case r.status == http.StatusForbidden || r.status == http.StatusUnauthorized:
		return invalid("%s refuses this key here: %s", host, r)
	case r.passing():
		return instance.Errorf(instance.CodeUnavailable, "%s does not work for now: %s", host, r)
	}
	return invalid("%s refuses: %s", host, r)
}

func (c *Client) key(name string) string {
	if c.bucket.Prefix == "" {
		return name
	}
	return c.bucket.Prefix + "/" + name
}

// request is one that can be sent again.
type request struct {
	method string
	name   string // of a file; the bucket itself when empty
	query  url.Values
	header map[string]string
	body   []byte
	slow   bool // it goes at the speed that the bucket allows
	stall  time.Duration
}

// send returns an answer whose body is still to read, and to close.
func (c *Client) send(ctx context.Context, r request) (*http.Response, error) {
	sum := sigv4.Sum(r.body)
	wait := c.wait
	for try := 1; ; try++ {
		resp, err := c.sendOnce(ctx, r, sum)
		if err == nil {
			return resp, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var said *refusal
		if errors.As(err, &said) && !said.passing() || try >= c.tries {
			return nil, c.explain(err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		wait = min(2*wait, lastWait)
	}
}

func (c *Client) sendOnce(ctx context.Context, r request, sum string) (*http.Response, error) {
	address := c.bucket.Endpoint + "/" + c.bucket.Name
	if r.name != "" {
		address += "/" + c.key(r.name)
	}
	if len(r.query) > 0 {
		address += "?" + sigv4.Query(r.query)
	}
	ctx, w := watch(ctx, cmp.Or(r.stall, c.stall))
	var body io.Reader = bytes.NewReader(r.body)
	if r.slow {
		body = paced(ctx, c.bucket, body)
	}
	req, err := http.NewRequestWithContext(ctx, r.method, address, &moving{from: body, w: w})
	if err != nil {
		w.stop()
		return nil, invalid("the address of the storage cannot be used")
	}
	if req.ContentLength = int64(len(r.body)); len(r.body) == 0 {
		req.Body = http.NoBody
	}
	req.Header.Set("User-Agent", "virtualfleet")
	for name, value := range r.header {
		req.Header.Set(name, value)
	}
	req.Header.Set("X-Amz-Content-Sha256", sum)
	sigv4.Sign(req, sum, c.bucket.keys(), cmp.Or(c.bucket.Region, DefaultRegion), "s3", time.Now())
	resp, err := c.http.Do(req) //nolint:gosec // an administrator chose the address
	if err != nil {
		w.stop()
		return nil, c.unreachable(ctx, err)
	}
	resp.Body = &moving{from: resp.Body, w: w, close: resp.Body}
	if resp.StatusCode/100 != 2 {
		defer func() { _ = resp.Body.Close() }()
		return nil, readRefusal(resp)
	}
	return resp, nil
}

func (c *Client) unreachable(ctx context.Context, err error) error {
	var failed *url.Error // it repeats the address
	if errors.As(err, &failed) {
		err = failed.Err
	}
	if cause := context.Cause(ctx); errors.Is(cause, errStalled) {
		err = cause
	}
	return instance.Errorf(instance.CodeUnavailable, "cannot reach %s: %s", c.bucket.Endpoint, err)
}

// call reads a short answer, in into when it is not nil.
func (c *Client) call(ctx context.Context, r request, into any) (http.Header, error) {
	wait := c.wait
	for try := 1; ; try++ {
		resp, err := c.send(ctx, r)
		if err != nil {
			return nil, err
		}
		text, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
		_ = resp.Body.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil && into == nil {
			return resp.Header, nil
		}
		if err == nil && xml.Unmarshal(text, into) == nil {
			return resp.Header, nil
		}
		if try >= c.tries {
			return nil, instance.Errorf(instance.CodeUnavailable, "%s gives an answer that VirtualFleet does not understand: is it an S3 storage?", c.bucket.Endpoint)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		wait = min(2*wait, lastWait)
	}
}

// Put writes a small file, whole or not at all.
func (c *Client) Put(ctx context.Context, name string, data []byte) error {
	_, err := c.call(ctx, request{method: http.MethodPut, name: name, body: data, slow: true}, nil)
	return err
}

// Has says whether a file exists.
func (c *Client) Has(ctx context.Context, name string) (bool, error) {
	_, err := c.call(ctx, request{method: http.MethodHead, name: name}, nil)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Delete deletes a file. One that is not there is already deleted.
func (c *Client) Delete(ctx context.Context, name string) error {
	_, err := c.call(ctx, request{method: http.MethodDelete, name: name}, nil)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Region asks the storage for the region of the bucket, when it was not given.
func (c *Client) Region(ctx context.Context) (string, error) {
	if c.bucket.Region != "" {
		return c.bucket.Region, nil
	}
	resp, err := c.sendOnce(ctx, request{method: http.MethodGet, query: url.Values{"list-type": {"2"}, "max-keys": {"1"}}}, sigv4.Sum(nil))
	if err == nil {
		_ = resp.Body.Close()
		return DefaultRegion, nil
	}
	var said *refusal
	if errors.As(err, &said) && validRegion.MatchString(said.region) {
		return said.region, nil
	}
	return "", c.explain(err)
}

// Object is a file of the bucket.
type Object struct {
	Name     string
	Size     int64
	Modified time.Time
}

// List gives the files whose name starts like this.
func (c *Client) List(ctx context.Context, start string) ([]Object, error) {
	var out []Object
	query := url.Values{"list-type": {"2"}, "prefix": {c.key(start)}}
	for range maxPages {
		var got struct {
			XMLName  xml.Name `xml:"ListBucketResult"`
			Contents []struct {
				Key          string
				Size         int64
				LastModified time.Time
			}
			IsTruncated           bool
			NextContinuationToken string
		}
		if _, err := c.call(ctx, request{method: http.MethodGet, query: query}, &got); err != nil {
			return nil, c.noBucket(err)
		}
		for _, o := range got.Contents {
			if name, ours := strings.CutPrefix(o.Key, c.key("")); ours {
				out = append(out, Object{name, o.Size, o.LastModified})
			}
		}
		if !got.IsTruncated || got.NextContinuationToken == "" {
			return out, nil
		}
		query.Set("continuation-token", got.NextContinuationToken)
	}
	return out, nil
}

// noBucket is for the storages that only say 404.
func (c *Client) noBucket(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return c.explain(&refusal{status: http.StatusNotFound, code: "NoSuchBucket"})
	}
	return err
}

// Open reads a file. When the line is cut, it goes on from there.
func (c *Client) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	resp, err := c.send(ctx, request{method: http.MethodGet, name: name}) //nolint:bodyclose // the reader closes it
	if err != nil {
		return nil, err
	}
	return &reader{ctx: ctx, c: c, name: name, body: resp.Body, left: resp.ContentLength, tag: resp.Header.Get("ETag")}, nil
}

type reader struct {
	ctx  context.Context //nolint:containedctx // an io.Reader has no other way
	c    *Client
	name string
	body io.ReadCloser
	at   int64
	left int64 // -1 when the storage does not say it
	tag  string
	cuts int // since something came
}

func (r *reader) Read(p []byte) (int, error) {
	for {
		n, err := r.body.Read(p)
		r.at += int64(n)
		if r.left >= 0 {
			r.left -= int64(n)
		}
		if n > 0 {
			r.cuts = 0
			if err != nil && (r.left > 0 || !errors.Is(err, io.EOF)) {
				err = nil // the next read will find it again
			}
			return n, err
		}
		switch {
		case err == nil:
			return 0, nil
		case errors.Is(err, io.EOF) && r.left <= 0:
			return 0, io.EOF
		case r.ctx.Err() != nil:
			return 0, r.ctx.Err()
		case r.left < 0 || r.cuts >= r.c.tries:
			return 0, instance.Errorf(instance.CodeUnavailable, "%s was cut while it was read: %s", r.name, err)
		}
		r.cuts++
		if err := r.resume(); err != nil {
			return 0, err
		}
	}
}

func (r *reader) resume() error {
	_ = r.body.Close()
	r.body = http.NoBody
	header := map[string]string{"Range": fmt.Sprintf("bytes=%d-", r.at)}
	if r.tag != "" {
		header["If-Match"] = r.tag
	}
	resp, err := r.c.send(r.ctx, request{method: http.MethodGet, name: r.name, header: header})
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusPartialContent {
		_ = resp.Body.Close()
		return instance.Errorf(instance.CodeUnavailable, "%s was cut while it was read, and the storage cannot go on from there", r.name)
	}
	r.body = resp.Body
	return nil
}

func (r *reader) Close() error { return r.body.Close() }

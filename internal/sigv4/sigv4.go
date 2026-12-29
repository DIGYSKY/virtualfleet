// Package sigv4 signs requests with Signature Version 4, which AWS made and which the
// S3 storages of others want too.
package sigv4

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const stampFormat = "20060102T150405Z"

// Keys open an account.
type Keys struct{ ID, Secret string }

// Sum is how a signature names what a request sends.
func Sum(body []byte) string {
	s := sha256.Sum256(body)
	return hex.EncodeToString(s[:])
}

// Sign signs a request whose body has this sum. The headers that start with X-Amz- are
// signed too: they must be there before.
func Sign(req *http.Request, sum string, keys Keys, region, service string, at time.Time) {
	stamp := at.UTC().Format(stampFormat)
	day := stamp[:8]
	req.Header.Set("X-Amz-Date", stamp)
	path := req.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	names, values := []string{"host"}, map[string]string{"host": req.URL.Host}
	for name := range req.Header {
		if lower := strings.ToLower(name); strings.HasPrefix(lower, "x-amz-") {
			names, values[lower] = append(names, lower), strings.TrimSpace(req.Header.Get(name))
		}
	}
	slices.Sort(names)
	var headers strings.Builder
	for _, name := range names {
		headers.WriteString(name + ":" + values[name] + "\n")
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{req.Method, path, Query(req.URL.Query()), headers.String(), signed, sum}, "\n")
	scope := strings.Join([]string{day, region, service, "aws4_request"}, "/")
	key := []byte("AWS4" + keys.Secret)
	for _, part := range []string{day, region, service, "aws4_request", "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + Sum([]byte(canonical))} {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(part))
		key = mac.Sum(nil)
	}
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+keys.ID+"/"+scope+", SignedHeaders="+signed+", Signature="+hex.EncodeToString(key))
}

// Query writes the query of an address as the signature wants it.
func Query(q url.Values) string { return strings.ReplaceAll(q.Encode(), "+", "%20") }

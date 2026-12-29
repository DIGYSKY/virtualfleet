package dns

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const awsTime = "20060102T150405Z"

// signAWS signs a request of AWS (Signature Version 4). body is what it sends.
func signAWS(req *http.Request, body []byte, id, secret, region, service string, at time.Time) {
	stamp := at.UTC().Format(awsTime)
	day := stamp[:8]
	req.Header.Set("X-Amz-Date", stamp)
	sum := func(data []byte) string {
		s := sha256.Sum256(data)
		return hex.EncodeToString(s[:])
	}
	path := req.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	const signed = "host;x-amz-date"
	canonical := strings.Join([]string{
		req.Method, path, awsQuery(req.URL.Query()), "host:" + req.URL.Host, "x-amz-date:" + stamp, "", signed, sum(body),
	}, "\n")
	scope := strings.Join([]string{day, region, service, "aws4_request"}, "/")
	key := []byte("AWS4" + secret)
	for _, part := range []string{day, region, service, "aws4_request", "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + sum([]byte(canonical))} {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(part))
		key = mac.Sum(nil)
	}
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+id+"/"+scope+", SignedHeaders="+signed+", Signature="+hex.EncodeToString(key))
}

func awsQuery(q url.Values) string { return strings.ReplaceAll(q.Encode(), "+", "%20") }

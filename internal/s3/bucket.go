// Package s3 keeps files in a bucket of any storage that speaks S3: Garage, MinIO, or
// those of the hosting companies. It only knows what the backups need (ADR-0061).
package s3

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/sigv4"
)

// DefaultRegion is the one of a storage that does not say its own.
const DefaultRegion = "us-east-1"

const maxPrefix = 200

// Bucket is where files go, with the keys that open it.
type Bucket struct {
	Endpoint  string `json:"endpoint"` // https://s3.example.org
	Region    string `json:"region"`
	Name      string `json:"name"`
	Prefix    string `json:"prefix,omitempty"` // the directory, without a slash at its ends
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	// UploadLimit is in megabits each second, without any limit at zero.
	UploadLimit int `json:"upload_limit,omitempty"`
}

// String gives the address, which never has the keys.
func (b Bucket) String() string {
	_, host, _ := strings.Cut(b.Endpoint, "://")
	out := "s3://" + host + "/" + b.Name
	if b.Prefix != "" {
		out += "/" + b.Prefix
	}
	return out
}

// GoString keeps the keys out of %#v too.
func (b Bucket) GoString() string { return b.String() }

func (b Bucket) keys() sigv4.Keys { return sigv4.Keys{ID: b.AccessKey, Secret: b.SecretKey} }

var (
	validName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,61}[A-Za-z0-9]$`)
	validRegion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$`)
	validPart   = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	validKey    = regexp.MustCompile(`^[!-~]{1,512}$`)
)

func invalid(format string, args ...any) error {
	return instance.Errorf(instance.CodeInvalid, format, args...)
}

// Check gives the bucket in its usual form, or says what is wrong with it.
func Check(b Bucket) (Bucket, error) {
	b.Endpoint = strings.TrimSpace(b.Endpoint)
	if b.Endpoint == "" {
		return b, invalid("the address of the storage is missing, such as https://s3.example.org")
	}
	if !strings.Contains(b.Endpoint, "://") {
		b.Endpoint = "https://" + b.Endpoint
	}
	at, err := url.Parse(b.Endpoint)
	// The answer does not repeat the address: someone may have put a password in it.
	if err != nil || at.Hostname() == "" || at.User != nil || strings.Trim(at.Path, "/") != "" || at.RawQuery != "" || at.Fragment != "" {
		return b, invalid("the address of the storage must be like https://s3.example.org or http://192.168.1.20:3900, without the bucket nor any key")
	}
	at.Scheme = strings.ToLower(at.Scheme)
	switch at.Scheme {
	case "http":
		at.Host = strings.TrimSuffix(at.Host, ":80")
	case "https":
		at.Host = strings.TrimSuffix(at.Host, ":443")
	default:
		return b, invalid("the address of the storage starts with https:// or http://")
	}
	b.Endpoint = at.Scheme + "://" + strings.ToLower(at.Host)
	b.Region, b.Prefix = strings.TrimSpace(b.Region), strings.Trim(strings.TrimSpace(b.Prefix), "/")
	switch {
	case b.Region != "" && !validRegion.MatchString(b.Region):
		return b, invalid("invalid region %q", b.Region)
	case !validName.MatchString(b.Name) || strings.Contains(b.Name, ".."):
		return b, invalid("invalid bucket %q: give its name alone", b.Name)
	case len(b.Prefix) > maxPrefix:
		return b, invalid("the directory in the bucket has %d characters at most", maxPrefix)
	case !validKey.MatchString(b.AccessKey) || !validKey.MatchString(b.SecretKey):
		return b, invalid("the storage needs an access key and its secret key")
	case b.UploadLimit < 0 || b.UploadLimit > 1_000_000:
		return b, invalid("the limit goes from 1 to 1000000 megabits each second")
	}
	if b.Prefix != "" {
		for part := range strings.SplitSeq(b.Prefix, "/") {
			if !validPart.MatchString(part) || part == "." || part == ".." {
				return b, invalid("invalid directory %q in the bucket: use letters, digits, dots, dashes and slashes", b.Prefix)
			}
		}
	}
	return b, nil
}

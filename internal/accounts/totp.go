package accounts

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // what the authenticator apps expect, and safe in an HMAC
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// The parameters that every authenticator app knows (RFC 6238).
const (
	totpPeriod  = 30 // seconds
	totpDigits  = 6
	totpKeySize = 20
	totpDrift   = 1 // periods, before and after

	// maxPending is how many periods a key waits for its first code: 30 minutes.
	maxPending = 60
)

const (
	recoveryCodes = 10
	recoveryHalf  = 5 // characters: a code has two halves
)

var base32Text = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpCode(key []byte, step int64) string {
	mac := hmac.New(sha1.New, key)
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step)) //nolint:gosec // positive
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 0xf
	n := binary.BigEndian.Uint32(sum[at:]) & 0x7fffffff
	return fmt.Sprintf("%0*d", totpDigits, n%1_000_000)
}

// totpStep returns the step of a code, if it is right around now and newer than
// the last one that was used.
func totpStep(key []byte, code string, now time.Time, last int64) (int64, bool) {
	current := now.Unix() / totpPeriod
	found := int64(0)
	for step := current - totpDrift; step <= current+totpDrift; step++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(key, step)), []byte(code)) == 1 && step > last {
			found = step
		}
	}
	return found, found != 0
}

// oldestStep is the one of the oldest code that is right now.
func oldestStep(now time.Time) int64 { return now.Unix()/totpPeriod - totpDrift }

func newTOTPKey() []byte {
	key := make([]byte, totpKeySize)
	_, _ = rand.Read(key) // never fails
	return key
}

func totpURI(key []byte, node, account string) string {
	issuer := "VirtualFleet " + node
	uri := url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + issuer + ":" + account}
	query := url.Values{"secret": {base32Text.EncodeToString(key)}, "issuer": {issuer}}
	uri.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20") // some apps show the plus sign
	return uri.String()
}

// newRecoveryCodes returns codes and their hashes. Each one has 50 bits.
func newRecoveryCodes() (codes, hashes []string) {
	for range recoveryCodes {
		text := strings.ToLower(rand.Text()[:2*recoveryHalf])
		codes = append(codes, text[:recoveryHalf]+"-"+text[recoveryHalf:])
		hashes = append(hashes, hashSecret(text))
	}
	return codes, hashes
}

// plainCode removes what people add when they copy a code.
func plainCode(code string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "", " ", "", "\t", "").Replace(code))
}

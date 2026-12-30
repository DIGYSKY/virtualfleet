package notify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// CheckPing says what is wrong with an address that expects a sign of life. It never
// holds the address: it is a secret.
func CheckPing(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("invalid address: it begins with https:// or http://")
	}
	return nil
}

// Ping calls such an address. Nothing about the node goes with the call, and its errors
// never hold the address.
func Ping(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return errors.New("invalid address")
	}
	req.Header.Set("User-Agent", "virtualfleet")
	resp, err := client.Do(req)
	if err != nil {
		if wrapped, ok := errors.AsType[*url.Error](err); ok {
			err = wrapped.Err // the other one quotes the address
		}
		return fmt.Errorf("%s does not answer: %w", req.URL.Host, err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode < 300:
		return nil
	case resp.StatusCode < 400:
		return fmt.Errorf("%s redirects to another address (%s): give that one", req.URL.Host, resp.Status)
	default:
		return fmt.Errorf("%s refuses the call (%s)", req.URL.Host, resp.Status)
	}
}

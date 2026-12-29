package dns

import (
	"context"
	"net/http"
	"sync"
)

// zones remembers the ID that a provider gives to each domain.
type zones struct {
	find func(ctx context.Context, domain string) (id string, err error)

	mu    sync.Mutex
	known map[string]string
}

func (z *zones) id(ctx context.Context, domain string) (string, error) {
	z.mu.Lock()
	id := z.known[domain]
	z.mu.Unlock()
	if id != "" {
		return id, nil
	}
	id, err := z.find(ctx, domain)
	if err != nil {
		return "", err
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.known == nil {
		z.known = map[string]string{}
	}
	z.known[domain] = id
	return id, nil
}

// on asks something about a domain. After a refusal, the next request looks for
// the domain again: it may have been taken out of the provider and put back with
// another ID.
func (z *zones) on(ctx context.Context, domain string, ask func(id string) error) error {
	id, err := z.id(ctx, domain)
	if err != nil {
		return err
	}
	err = ask(id)
	if statusOf(err)/100 == 4 {
		z.mu.Lock()
		delete(z.known, domain)
		z.mu.Unlock()
	}
	return err
}

// onRecord asks something about one record. It only returns ErrNoRecord when the
// domain is still there: a domain that the key no longer opens proves nothing.
func (z *zones) onRecord(ctx context.Context, domain string, ask func(id string) error) error {
	err := z.on(ctx, domain, ask)
	if statusOf(err) != http.StatusNotFound {
		return err
	}
	if _, err := z.id(ctx, domain); err != nil {
		return err
	}
	return ErrNoRecord
}

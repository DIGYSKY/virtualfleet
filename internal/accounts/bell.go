package accounts

import "sync"

// bell wakes everyone who waits for a change.
type bell struct {
	mu sync.Mutex
	c  chan struct{}
}

// wait returns what closes at the next change.
func (b *bell) wait() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.c == nil {
		b.c = make(chan struct{})
	}
	return b.c
}

func (b *bell) change() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.c != nil {
		close(b.c)
		b.c = nil
	}
}

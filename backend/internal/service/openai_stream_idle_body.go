package service

import (
	"io"
	"sync"
	"time"
)

type openAIStreamIdleTimeoutError struct{}

func (openAIStreamIdleTimeoutError) Error() string   { return "upstream response stream idle timeout" }
func (openAIStreamIdleTimeoutError) Timeout() bool   { return true }
func (openAIStreamIdleTimeoutError) Temporary() bool { return true }

// The deadline only runs while reading upstream. Downstream backpressure and
// time spent processing a buffered event cannot trip it.
type openAIStreamIdleBody struct {
	io.ReadCloser
	timeout time.Duration
	abort   func()

	mu       sync.Mutex
	deadline time.Time
	timer    *time.Timer
	timedOut bool
}

func (b *openAIStreamIdleBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	if b.timedOut {
		b.mu.Unlock()
		return 0, openAIStreamIdleTimeoutError{}
	}
	b.deadline = time.Now().Add(b.timeout)
	if b.timer == nil {
		b.timer = time.AfterFunc(b.timeout, b.expire)
	} else {
		b.timer.Reset(b.timeout)
	}
	b.mu.Unlock()

	n, err := b.ReadCloser.Read(p)

	b.mu.Lock()
	b.deadline = time.Time{}
	b.timer.Stop()
	if b.timedOut {
		err = openAIStreamIdleTimeoutError{}
	}
	b.mu.Unlock()
	return n, err
}

func (b *openAIStreamIdleBody) expire() {
	b.mu.Lock()
	if b.deadline.IsZero() {
		b.mu.Unlock()
		return
	}
	if remaining := time.Until(b.deadline); remaining > 0 {
		b.timer.Reset(remaining)
		b.mu.Unlock()
		return
	}
	b.timedOut = true
	b.deadline = time.Time{}
	b.mu.Unlock()
	b.abort()
}

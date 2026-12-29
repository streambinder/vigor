// Package clock is the domain-time seam: production code that reasons
// about calendar days, recency windows, and completion timestamps reads
// the current time through Now instead of time.Now, so a lifecycle
// simulation can install a fake source and drive the domain through
// simulated days. Latency, budget, provider, logging, and auth timing
// stay on the real clock and never come through here.
//
// With no source installed, Now is exactly time.Now, so behaviour is
// identical to reading the wall clock directly.
package clock

import (
	"sync"
	"sync/atomic"
	"time"
)

// source wraps the installed function so it can be swapped atomically.
type source struct {
	fn func() time.Time
}

var current atomic.Pointer[source]

// Now returns the current domain time: the installed source when one is
// present, the real wall clock otherwise.
func Now() time.Time {
	if installed := current.Load(); installed != nil && installed.fn != nil {
		return installed.fn()
	}
	return time.Now()
}

// Install replaces the domain-time source with fn and returns a restore
// function that puts the previous source back. Installing nil restores
// real time. Restore is idempotent: only the first call takes effect,
// so a deferred restore cannot clobber a source installed after it.
// Install and restore are safe to call concurrently with Now.
func Install(fn func() time.Time) (restore func()) {
	previous := current.Load()
	if fn == nil {
		current.Store(nil)
	} else {
		current.Store(&source{fn: fn})
	}
	var once sync.Once
	return func() {
		once.Do(func() { current.Store(previous) })
	}
}

// Fake is a manually driven domain-time source for simulations and
// tests. Its zero value is not usable; construct it with NewFake.
// All methods are safe for concurrent use.
type Fake struct {
	mu sync.Mutex
	t  time.Time
}

// NewFake returns a Fake set to t. Install fake.Now to drive Now.
func NewFake(t time.Time) *Fake {
	return &Fake{t: t}
}

// Now returns the fake's current time.
func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

// Set moves the fake to t.
func (f *Fake) Set(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = t
}

// Advance moves the fake by d, which may be negative.
func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = f.t.Add(d)
}

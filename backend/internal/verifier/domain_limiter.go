package verifier

import (
	"context"
	"strings"
	"sync"
	"time"
)

// DomainLimiter manages per-domain concurrency and polite rate pacing
type DomainLimiter struct {
	mu           sync.Mutex
	domainSem    map[string]chan struct{}
	lastProbe    map[string]time.Time
	maxPerDomain int
	minInterval  time.Duration
}

// NewDomainLimiter initializes a domain concurrency and rate limiter
func NewDomainLimiter(maxPerDomain int, minInterval time.Duration) *DomainLimiter {
	if maxPerDomain <= 0 {
		maxPerDomain = 2 // Conservative default to avoid triggering MTA anti-abuse
	}
	if minInterval < 0 {
		minInterval = 50 * time.Millisecond
	}
	return &DomainLimiter{
		domainSem:    make(map[string]chan struct{}),
		lastProbe:    make(map[string]time.Time),
		maxPerDomain: maxPerDomain,
		minInterval:  minInterval,
	}
}

// Acquire waits for a slot for the given domain, respecting rate limits and context cancellation
func (l *DomainLimiter) Acquire(ctx context.Context, domain string) (func(), error) {
	key := strings.ToLower(strings.TrimSpace(domain))

	l.mu.Lock()
	sem, exists := l.domainSem[key]
	if !exists {
		sem = make(chan struct{}, l.maxPerDomain)
		l.domainSem[key] = sem
	}
	l.mu.Unlock()

	// 1. Wait for domain concurrency slot
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case sem <- struct{}{}:
	}

	// 2. Enforce minimum inter-probe delay per domain
	l.mu.Lock()
	last := l.lastProbe[key]
	elapsed := time.Since(last)
	var sleepDuration time.Duration
	if elapsed < l.minInterval && !last.IsZero() {
		sleepDuration = l.minInterval - elapsed
	}
	l.lastProbe[key] = time.Now().Add(sleepDuration)
	l.mu.Unlock()

	if sleepDuration > 0 {
		select {
		case <-ctx.Done():
			<-sem // Release acquired slot
			return nil, ctx.Err()
		case <-time.After(sleepDuration):
		}
	}

	// Release callback
	released := false
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() {
			if !released {
				released = true
				<-sem
			}
		})
	}

	return release, nil
}

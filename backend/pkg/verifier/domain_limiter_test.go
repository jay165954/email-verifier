package verifier

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestDomainLimiter_Concurrency(t *testing.T) {
	// Max concurrency of 2
	limiter := NewDomainLimiter(2, 0)
	ctx := context.Background()

	rel1, err1 := limiter.Acquire(ctx, "example.com")
	if err1 != nil {
		t.Fatalf("unexpected err1: %v", err1)
	}

	rel2, err2 := limiter.Acquire(ctx, "example.com")
	if err2 != nil {
		t.Fatalf("unexpected err2: %v", err2)
	}

	// Third acquire should block until one is released
	acquiredChan := make(chan bool)
	go func() {
		rel3, err3 := limiter.Acquire(ctx, "example.com")
		if err3 == nil && rel3 != nil {
			acquiredChan <- true
			rel3()
		}
	}()

	select {
	case <-acquiredChan:
		t.Fatalf("third acquire should have blocked due to concurrency limit")
	case <-time.After(50 * time.Millisecond):
		// Expected to block
	}

	// Release one slot
	rel1()

	select {
	case <-acquiredChan:
		// Succeeded
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("third acquire failed to proceed after release")
	}

	rel2()
}

func TestDomainLimiter_ContextCancellation(t *testing.T) {
	limiter := NewDomainLimiter(1, 0)
	ctx, cancel := context.WithCancel(context.Background())

	rel1, err := limiter.Acquire(ctx, "test.org")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer rel1()

	// Cancel context before second acquire
	cancel()
	_, err2 := limiter.Acquire(ctx, "test.org")
	if err2 == nil {
		t.Fatalf("expected context cancellation error, got nil")
	}
}

func TestDomainLimiter_DifferentDomainsIndependent(t *testing.T) {
	limiter := NewDomainLimiter(1, 0)
	ctx := context.Background()

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		rel, err := limiter.Acquire(ctx, "domain-a.com")
		if err != nil {
			t.Errorf("domain-a failed: %v", err)
			return
		}
		time.Sleep(20 * time.Millisecond)
		rel()
	}()

	go func() {
		defer wg.Done()
		rel, err := limiter.Acquire(ctx, "domain-b.com")
		if err != nil {
			t.Errorf("domain-b failed: %v", err)
			return
		}
		time.Sleep(20 * time.Millisecond)
		rel()
	}()

	wg.Wait()
}

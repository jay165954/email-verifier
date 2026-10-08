package main

import (
	"context"
	"testing"
	"time"

	"github.com/emailverifierpro/backend/pkg/queue"
	"github.com/emailverifierpro/worker/internal/consumer"
)

func TestDispatcherLifecycle(t *testing.T) {
	mockRedis := queue.NewMockRedisClient()
	jobQueue := queue.NewRedisJobQueue(mockRedis, queue.QueueConfig{})

	cfg := consumer.WorkerConfig{
		WorkerID:    "test-lifecycle-worker",
		Concurrency: 2,
	}

	d := consumer.NewDispatcher(cfg, jobQueue, nil, nil, nil)
	if d == nil {
		t.Fatal("expected non-nil dispatcher")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	err := d.Start(ctx)
	if err != nil {
		t.Errorf("expected clean exit from context cancellation, got error: %v", err)
	}
}

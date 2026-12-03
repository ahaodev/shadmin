package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"
)

// 使用长轮询间隔，仅验证生命周期。
const testInterval = time.Hour

func TestAuthorizationSyncSchedulerTriggerCoalesces(t *testing.T) {
	s := NewAuthorizationSyncScheduler(nil, testInterval)

	s.TriggerSync()
	s.TriggerSync()

	if got := len(s.triggerChan); got != 1 {
		t.Fatalf("queued trigger count = %d, want 1", got)
	}
}

func TestAuthorizationSyncSchedulerUsesHourlyFallbackByDefault(t *testing.T) {
	s := NewAuthorizationSyncScheduler(nil, 0)
	if s.interval != time.Hour {
		t.Fatalf("default interval = %v, want %v", s.interval, time.Hour)
	}
}

func schedulerRunning(s *AuthorizationSyncScheduler) bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return s.running
}

func TestAuthorizationSyncSchedulerStopIsIdempotent(t *testing.T) {
	s := NewAuthorizationSyncScheduler(nil, testInterval)
	s.Start(context.Background())

	s.Stop()
	s.Stop()

	if schedulerRunning(s) {
		t.Fatal("scheduler still running after Stop")
	}
}

func TestAuthorizationSyncSchedulerStopConcurrent(t *testing.T) {
	s := NewAuthorizationSyncScheduler(nil, testInterval)
	s.Start(context.Background())

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s.Stop()
		})
	}
	wg.Wait()

	if schedulerRunning(s) {
		t.Fatal("scheduler still running after concurrent Stop")
	}
}

func TestAuthorizationSyncSchedulerRestartAfterStop(t *testing.T) {
	s := NewAuthorizationSyncScheduler(nil, testInterval)
	ctx := context.Background()

	for round := range 3 {
		s.Start(ctx)
		if !schedulerRunning(s) {
			t.Fatalf("round %d: not running after Start", round)
		}

		s.Stop()
		if schedulerRunning(s) {
			t.Fatalf("round %d: still running after Stop", round)
		}
	}
}

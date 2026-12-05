package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"liberty.local/liberty/internal/domain"
)

type finalizationStore struct {
	executionRecorder
	failCalls int
	failErr   error
	lease     domain.RunLease
	onCommit  func()
	cleanupOK bool
}

func (s *finalizationStore) Complete(ctx context.Context, completion domain.Completion) error {
	if s.onCommit != nil {
		s.onCommit()
	}
	return s.executionRecorder.Complete(ctx, completion)
}

func (s *finalizationStore) Fail(ctx context.Context, lease domain.RunLease, finished int64, duration *uint32, reason, log string) error {
	s.failCalls++
	s.lease = lease
	deadline, bounded := ctx.Deadline()
	s.cleanupOK = ctx.Err() == nil && bounded && time.Until(deadline) > 0 && time.Until(deadline) <= 5*time.Second
	if s.failErr != nil {
		return s.failErr
	}
	return s.executionRecorder.Fail(ctx, lease, finished, duration, reason, log)
}

func TestExecutionPublicationFailureUsesOriginalLeaseAndFreshBoundedCleanup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	failure := errors.New("synthetic_publication_failure")
	store := &finalizationStore{executionRecorder: executionRecorder{commitErr: failure}, onCommit: cancel}
	runner := executorFunc(func(context.Context, domain.JobInput, domain.RunLease, ExecutionCallbacks) (domain.RunnerResult, error) {
		return domain.RunnerResult{}, nil
	})
	err := NewExecutor(store, runner, time.Now).Execute(ctx, "job-1700000000000-1")
	if !errors.Is(err, failure) || store.failCalls != 1 || store.state != "failed" || store.failReason != "runner_result_publication_failed" || !store.cleanupOK || store.lease != (domain.RunLease{JobID: "job-1700000000000-1", AttemptID: 1, Token: 1}) {
		t.Fatal("publication cleanup lost its fence, context, stable reason, or original error")
	}
}

func TestExecutionPublicationCleanupPreservesFailureAndNeverRetriesWork(t *testing.T) {
	for _, cleanupErr := range []error{domain.ErrStaleAttempt, errors.New("synthetic_cleanup_unavailable")} {
		store := &finalizationStore{executionRecorder: executionRecorder{commitErr: errors.New("synthetic_publication_failure")}, failErr: cleanupErr}
		calls := 0
		runner := executorFunc(func(context.Context, domain.JobInput, domain.RunLease, ExecutionCallbacks) (domain.RunnerResult, error) {
			calls++
			return domain.RunnerResult{}, nil
		})
		err := NewExecutor(store, runner, time.Now).Execute(context.Background(), "job-1700000000000-1")
		if !errors.Is(err, store.commitErr) || !errors.Is(err, cleanupErr) || store.failCalls != 1 || store.state != "running" || calls != 1 {
			t.Fatal("failed cleanup hid an error, overwrote a fence, or repeated work")
		}
		if _, deferred := err.(*executionAdmissionError); deferred {
			t.Fatal("publication failure was eligible for automatic execution retry")
		}
	}
}

func TestExecutionNeverFinalizesStaleOrUnverifiedTermination(t *testing.T) {
	for _, phase := range []string{"runner", "publication"} {
		for _, failure := range []error{domain.ErrStaleAttempt, domain.ErrTerminationUnverified} {
			store := &finalizationStore{}
			runner := executorFunc(func(context.Context, domain.JobInput, domain.RunLease, ExecutionCallbacks) (domain.RunnerResult, error) {
				if phase == "runner" {
					return domain.RunnerResult{}, failure
				}
				return domain.RunnerResult{}, nil
			})
			if phase == "publication" {
				store.commitErr = failure
			}
			err := NewExecutor(store, runner, time.Now).Execute(context.Background(), "job-1700000000000-1")
			if !errors.Is(err, failure) || store.failCalls != 0 || store.state != "running" {
				t.Fatal("stale lease or unverified termination was finalized")
			}
		}
	}
}

// Each outcome belongs to one terminal write. Tests observe fields only after
// the scheduler has released ownership, so the fixture also works under -race.
type retryFinalizationStore struct {
	finalizationStore
	outcomes []error
	entered  chan struct{}
	resume   chan struct{}
}

func (s *retryFinalizationStore) Fail(ctx context.Context, lease domain.RunLease, finished int64, duration *uint32, reason, log string) error {
	if s.failCalls > 0 && s.resume != nil {
		select {
		case <-s.resume:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s.failErr = nil
	if s.failCalls < len(s.outcomes) {
		s.failErr = s.outcomes[s.failCalls]
	}
	err := s.finalizationStore.Fail(ctx, lease, finished, duration, reason, log)
	if s.failCalls == 1 && s.entered != nil {
		close(s.entered)
	}
	return err
}

func waitFinalizationIdle(t *testing.T, scheduler *Scheduler) {
	t.Helper()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		scheduler.mu.Lock()
		idle, changed := len(scheduler.active)+len(scheduler.delayed)+len(scheduler.queue) == 0, scheduler.changed
		scheduler.mu.Unlock()
		if idle {
			return
		}
		select {
		case <-changed:
		case <-timer.C:
			t.Fatal("terminal write did not settle")
		}
	}
}

func TestSchedulerRecoversTerminalWritesWithoutReexecutingRunner(t *testing.T) {
	for _, phase := range []string{"runner", "publication"} {
		t.Run(phase, func(t *testing.T) {
			failure := errors.New("synthetic_database_unavailable")
			store := &retryFinalizationStore{outcomes: []error{failure, failure}, entered: make(chan struct{}), resume: make(chan struct{})}
			if phase == "publication" {
				store.commitErr = failure
			}
			calls := 0
			runner := executorFunc(func(context.Context, domain.JobInput, domain.RunLease, ExecutionCallbacks) (domain.RunnerResult, error) {
				calls++
				if phase == "runner" {
					return domain.RunnerResult{}, domain.ErrRuntime
				}
				return domain.RunnerResult{}, nil
			})
			scheduler := NewScheduler(NewExecutor(store, runner, time.Now), 1)
			t.Cleanup(func() { _ = scheduler.Shutdown(context.Background()) })
			id := "job-1700000000000-1"
			if err := scheduler.Enqueue(id); err != nil {
				t.Fatal(err)
			}
			select {
			case <-store.entered:
			case <-time.After(3 * time.Second):
				t.Fatal("terminal write did not start")
			}
			for range 10 {
				if err := scheduler.Enqueue(id); err != nil {
					t.Fatal(err)
				}
			}
			close(store.resume)
			waitFinalizationIdle(t, scheduler)
			if calls != 1 || store.failCalls != 3 || store.state != "failed" || !store.cleanupOK || store.lease != (domain.RunLease{JobID: id, AttemptID: 1, Token: 1}) {
				t.Fatal("terminal recovery replayed work, lost ownership, or failed to persist")
			}
			want := "runner_execution_failed"
			if phase == "publication" {
				want = "runner_result_publication_failed"
			}
			if store.failReason != want {
				t.Fatal("terminal recovery changed the stable failure reason")
			}
		})
	}
}

func TestSchedulerTerminalRecoveryStopsAtFenceOrUnverifiedTermination(t *testing.T) {
	for _, terminal := range []error{domain.ErrStaleAttempt, domain.ErrTerminationUnverified} {
		store := &retryFinalizationStore{outcomes: []error{errors.New("synthetic_busy"), terminal}}
		store.commitErr = errors.New("synthetic_publication_failure")
		runner := executorFunc(func(context.Context, domain.JobInput, domain.RunLease, ExecutionCallbacks) (domain.RunnerResult, error) {
			return domain.RunnerResult{}, nil
		})
		scheduler := NewScheduler(NewExecutor(store, runner, time.Now), 1)
		t.Cleanup(func() { _ = scheduler.Shutdown(context.Background()) })
		if err := scheduler.Enqueue("job-1700000000000-1"); err != nil {
			t.Fatal(err)
		}
		waitFinalizationIdle(t, scheduler)
		if store.failCalls != 2 || store.state != "running" {
			t.Fatal("terminal recovery wrote beyond its verified lease")
		}
	}
}

func TestSchedulerTerminalRecoveryRemainsCancellable(t *testing.T) {
	for _, action := range []string{"shutdown", "reservation"} {
		t.Run(action, func(t *testing.T) {
			store := &finalizationStore{executionRecorder: executionRecorder{commitErr: errors.New("synthetic_publication_failure")}, failErr: errors.New("synthetic_busy")}
			entered := make(chan struct{})
			executor := schedulerExecutorFunc(func(ctx context.Context, id string) error {
				err := NewExecutor(store, executorFunc(func(context.Context, domain.JobInput, domain.RunLease, ExecutionCallbacks) (domain.RunnerResult, error) {
					return domain.RunnerResult{}, nil
				}), time.Now).Execute(ctx, id)
				close(entered)
				return err
			})
			scheduler := NewScheduler(executor, 1)
			t.Cleanup(func() { _ = scheduler.Shutdown(context.Background()) })
			id := "job-1700000000000-1"
			if err := scheduler.Enqueue(id); err != nil {
				t.Fatal(err)
			}
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("terminal write did not start")
			}
			if release, err := scheduler.ReserveLive(); err != domain.ErrLiveBusy {
				if release != nil {
					release()
				}
				t.Fatal("pending terminal write lost scheduler ownership")
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if action == "shutdown" {
				if err := scheduler.Shutdown(ctx); err != nil {
					t.Fatal(err)
				}
			} else {
				reservation, err := scheduler.Reserve(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				reservation.Release(false)
			}
			waitFinalizationIdle(t, scheduler)
			if store.state != "running" {
				t.Fatal("cancellation fabricated a durable terminal state")
			}
		})
	}
}

type admissionStore struct {
	executionRecorder
	inputErr error
}

func (s *admissionStore) Input(context.Context, string) (domain.JobInput, error) {
	return domain.JobInput{}, s.inputErr
}

func TestExecutionAdmissionRetryIsStructuredAndEndsBeforeLeaseOwnership(t *testing.T) {
	for _, phase := range []string{"input", "begin"} {
		for _, failure := range []error{errors.New("synthetic_database_busy"), ErrJobNotFound, ErrWindowScope, domain.ErrConflict, domain.ErrJobID, domain.ErrLease, domain.ErrStaleAttempt, domain.ErrTerminationUnverified, context.Canceled, context.DeadlineExceeded} {
			store := &admissionStore{}
			if phase == "input" {
				store.inputErr = failure
			} else {
				store.beginErr = failure
			}
			calls := 0
			runner := executorFunc(func(context.Context, domain.JobInput, domain.RunLease, ExecutionCallbacks) (domain.RunnerResult, error) {
				calls++
				return domain.RunnerResult{}, nil
			})
			err := NewExecutor(store, runner, time.Now).Execute(context.Background(), "job-1700000000000-1")
			deferred, classified := err.(*executionAdmissionError)
			if !errors.Is(err, failure) || classified != (failure.Error() == "synthetic_database_busy") || calls != 0 || store.state != "" {
				t.Fatal("admission classification changed ownership, terminal semantics, or ran work")
			}
			if classified && deferred.Error() != "job_admission_deferred" {
				t.Fatal("admission error exposed its repository details")
			}
		}
	}
}

package messagio

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"
)

// The retry rule of generated operations. The contract's x-msgmcp-retry on the
// descriptor decides whether a call may repeat at all; this file never looks at the method or the
// key. Only 429, 5xx and network failures repeat, and maxRetries 0 is one attempt.
const (
	defaultMaxRetries   = 2
	maxMaxRetries       = 5
	defaultTotalTimeout = 60 * time.Second
	maxTotalTimeout     = 90 * time.Second
	// A longer Retry-After is not waited out: the failure returns at once, with RetryAfter.
	maxRetryAfterWait = 30 * time.Second
	backoffBase       = 500 * time.Millisecond
	backoffCap        = 8 * time.Second
)

// retryClock is the monotonic time, sleep, randomness and attempt timer the rule runs on.
type retryClock interface {
	now() time.Time
	sleep(ctx context.Context, wait time.Duration) error
	random() float64
	withTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc)
}

type systemClock struct{}

func (systemClock) now() time.Time  { return time.Now() }
func (systemClock) random() float64 { return rand.Float64() }
func (systemClock) withTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, timeout)
}
func (systemClock) sleep(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type retrySettings struct {
	maxRetries   *int
	totalTimeout *time.Duration
	fake         retryClock
}

func (s retrySettings) clock() retryClock {
	if s.fake != nil {
		return s.fake
	}
	return systemClock{}
}

// WithMaxRetries sets how many times a call the contract marks safe may be retried: 0-5, default
// 2. 0 is one attempt and also turns the total deadline off. A value outside the range refuses the
// call before it sends anything.
func WithMaxRetries(maxRetries int) Option {
	return func(s *settings) { s.retry.maxRetries = &maxRetries }
}

// WithTotalTimeout sets the deadline of a retried call from its first attempt: above 0 and at most
// 90 seconds, default 60 seconds. An attempt gets at most what remains of it.
func WithTotalTimeout(total time.Duration) Option {
	return func(s *settings) { s.retry.totalTimeout = &total }
}

type callMaxRetriesKey struct{}

// WithCallMaxRetries overrides the client's maxRetries for calls made with the returned context.
// It cannot make a call retry that the contract marks never.
func WithCallMaxRetries(ctx context.Context, maxRetries int) context.Context {
	return context.WithValue(ctx, callMaxRetriesKey{}, maxRetries)
}

// retryRun is the state of one call: how many attempts it started and when its deadline falls.
type retryRun struct {
	clock      retryClock
	timeout    time.Duration
	maxRetries int
	attempts   int
	deadline   time.Time
}

func newRetryRun(ctx context.Context, op *operation, t *transport) (*retryRun, error) {
	maxRetries, total := defaultMaxRetries, defaultTotalTimeout
	if t.retry.maxRetries != nil {
		maxRetries = *t.retry.maxRetries
	}
	if ctx != nil {
		if value, ok := ctx.Value(callMaxRetriesKey{}).(int); ok {
			maxRetries = value
		}
	}
	if t.retry.totalTimeout != nil {
		total = *t.retry.totalTimeout
	}
	if maxRetries < 0 || maxRetries > maxMaxRetries || total <= 0 || total > maxTotalTimeout {
		return nil, validation()
	}
	run := &retryRun{clock: t.retry.clock(), timeout: t.timeout}
	if op.retry == "safe" || op.retry == "keyed" {
		run.maxRetries = maxRetries
	}
	if run.maxRetries > 0 {
		run.deadline = run.clock.now().Add(total)
	}
	return run, nil
}

// begin starts an attempt and answers its timeout: the rest of the deadline when that is shorter.
func (run *retryRun) begin() time.Duration {
	run.attempts++
	if run.maxRetries == 0 {
		return run.timeout
	}
	return min(run.timeout, run.deadline.Sub(run.clock.now()))
}

// waitAfter answers how long to wait before the next attempt, or false when the failure is final.
func (run *retryRun) waitAfter(failure error) (time.Duration, bool) {
	target, ok := AsError(failure)
	if !ok || run.attempts > run.maxRetries || !retryable(target) {
		return 0, false
	}
	base := min(backoffCap, backoffBase<<(run.attempts-1))
	wait := max(target.RetryAfter, base/2+time.Duration(run.clock.random()*float64(base/2)))
	if wait > maxRetryAfterWait || wait >= run.deadline.Sub(run.clock.now()) {
		return 0, false
	}
	return wait, true
}

func retryable(target *Error) bool {
	switch target.Kind {
	case KindNetwork:
		return true
	case KindHTTP:
		return (target.Status == 429 || target.Status >= 500) && !target.noRetry
	}
	return false
}

// sleep waits, or answers the aborted failure when the caller's context ends first.
func (run *retryRun) sleep(ctx context.Context, wait time.Duration) error {
	if err := run.clock.sleep(ctx, wait); err != nil {
		return &Error{Kind: KindAborted, cause: err}
	}
	return nil
}

// expired reports that the deadline passed during a wait, so no new attempt may start.
func (run *retryRun) expired() bool {
	return run.maxRetries > 0 && !run.clock.now().Before(run.deadline)
}

// report adds the key the request carried and the attempts this call started.
func (run *retryRun) report(failure error, key string) error {
	var target *Error
	if errors.As(failure, &target) {
		target.Attempts = run.attempts
	}
	return keyed(failure, key)
}

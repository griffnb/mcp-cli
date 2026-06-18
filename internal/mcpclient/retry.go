package mcpclient

import (
	"context"
	"errors"
	"io"
	"math/rand"
	"net"
	"strings"
	"time"
)

// RetryConfig controls Retry's backoff behavior.
type RetryConfig struct {
	MaxRetries int
	BaseDelay  time.Duration
}

// Retry runs fn with exponential backoff and 25% jitter, retrying only on
// transient errors and respecting ctx's deadline (the global timeout budget).
// The last error is returned if all attempts fail.
func Retry[T any](ctx context.Context, cfg RetryConfig, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	var lastErr error

	for attempt := 0; attempt <= cfg.MaxRetries; attempt++ {
		if attempt > 0 {
			delay := backoff(cfg.BaseDelay, attempt)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return zero, ctx.Err()
			case <-timer.C:
			}
		}

		v, err := fn(ctx)
		if err == nil {
			return v, nil
		}
		lastErr = err
		if !isTransient(err) || ctx.Err() != nil {
			return zero, err
		}
	}
	return zero, lastErr
}

// backoff returns base * 2^(attempt-1) with +/-25% jitter.
func backoff(base time.Duration, attempt int) time.Duration {
	d := base << (attempt - 1)
	jitter := 1 + (rand.Float64()-0.5)/2 // 0.75..1.25
	return time.Duration(float64(d) * jitter)
}

// isTransient reports whether err is worth retrying (network blips, resets,
// EOF, timeouts) versus a deterministic failure.
func isTransient(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, frag := range []string{
		"connection reset", "connection refused", "broken pipe",
		"timeout", "temporarily unavailable", "eof", "no such host",
	} {
		if strings.Contains(msg, frag) {
			return true
		}
	}
	return false
}

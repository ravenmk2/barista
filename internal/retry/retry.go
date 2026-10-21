// Package retry provides a generic retry loop with exponential backoff for
// fallible operations; callers supply the error classification. Progress
// notes go through runner.Reportf.
package retry

import (
	"context"
	"fmt"
	"strings"
	"time"

	"barista/internal/runner"
)

const maxDelay = 30 * time.Second

// Do runs op until it succeeds, the retry budget is exhausted, or retryable
// reports the error as not worth retrying. retries counts retries, so op runs
// at most retries+1 times; the return value is the actual number of attempts
// (>= 1). Backoff doubles from base, capped at 30s, and aborts on ctx done.
func Do(ctx context.Context, retries int, base time.Duration, retryable func(error) bool, op func() error) (int, error) {
	attempts := 0
	for {
		attempts++
		err := op()
		if err == nil || attempts > retries || !retryable(err) {
			return attempts, err
		}
		delay := min(base<<(attempts-1), maxDelay)
		runner.Reportf(ctx, "attempt %d/%d failed (%s); retrying in %s",
			attempts, retries+1, firstLine(err.Error(), 120), delay)
		select {
		case <-ctx.Done():
			return attempts, ctx.Err()
		case <-time.After(delay):
		}
	}
}

// AttemptsNote suffixes a failure message when the operation was retried.
func AttemptsNote(attempts int) string {
	if attempts <= 1 {
		return ""
	}
	return fmt.Sprintf(" (failed after %d attempts)", attempts)
}

func firstLine(s string, maxLen int) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if len(s) > maxLen {
		s = s[:maxLen] + "..."
	}
	return s
}

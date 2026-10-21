package retry

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"barista/internal/runner"
)

func always(error) bool { return true }
func never(error) bool  { return false }

func errOp() func() error {
	return func() error { return errors.New("boom") }
}

func TestDoSucceedsAfterFailures(t *testing.T) {
	fails := 2
	calls := 0
	op := func() error {
		calls++
		if calls <= fails {
			return errors.New("boom")
		}
		return nil
	}
	var notes []string
	ctx := runner.WithProgress(context.Background(), func(note string) {
		notes = append(notes, note)
	})
	attempts, err := Do(ctx, 5, 0, always, op)
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
	if len(notes) != 2 {
		t.Fatalf("progress notes = %v, want 2 entries", notes)
	}
	for i, note := range notes {
		want := fmt.Sprintf("attempt %d/6 failed (boom); retrying in 0s", i+1)
		if note != want {
			t.Errorf("notes[%d] = %q, want %q", i, note, want)
		}
	}
}

func TestDoNonRetryableFailsImmediately(t *testing.T) {
	attempts, err := Do(context.Background(), 5, 0, never, errOp())
	if err == nil {
		t.Fatal("err = nil, want error")
	}
	if attempts != 1 {
		t.Errorf("attempts = %d, want 1", attempts)
	}
}

func TestDoExhaustsRetries(t *testing.T) {
	attempts, err := Do(context.Background(), 2, 0, always, errOp())
	if err == nil {
		t.Fatal("err = nil, want error")
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3 (1 try + 2 retries)", attempts)
	}
}

func TestDoZeroRetries(t *testing.T) {
	attempts, _ := Do(context.Background(), 0, 0, always, errOp())
	if attempts != 1 {
		t.Errorf("attempts = %d, want 1", attempts)
	}
}

func TestDoContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	attempts, err := Do(ctx, 5, time.Hour, always, errOp())
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if attempts != 1 {
		t.Errorf("attempts = %d, want 1", attempts)
	}
}

func TestAttemptsNote(t *testing.T) {
	if got := AttemptsNote(1); got != "" {
		t.Errorf("AttemptsNote(1) = %q, want empty", got)
	}
	if got := AttemptsNote(3); got != " (failed after 3 attempts)" {
		t.Errorf("AttemptsNote(3) = %q", got)
	}
}

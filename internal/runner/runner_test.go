package runner

import (
	"context"
	"slices"
	"testing"
)

func TestRunOrderAndLimit(t *testing.T) {
	started := make(chan int, 4)
	release := make(chan struct{})
	tasks := make([]Task[int], 4)
	for i := range tasks {
		tasks[i].Run = func(context.Context) int { started <- i; <-release; return i }
	}
	done := make(chan []int)
	var calls []int
	go func() {
		done <- Run(t.Context(), tasks, 2, func(i, v int) {
			if i != v {
				t.Errorf("index %d result %d", i, v)
			}
			calls = append(calls, i)
		})
	}()
	a, b := <-started, <-started
	if a+b != 1 {
		t.Errorf("expected first two tasks: %d,%d", a, b)
	}
	close(release)
	results := <-done
	slices.Sort(calls)
	if !slices.Equal(results, []int{0, 1, 2, 3}) || !slices.Equal(calls, results) {
		t.Fatalf("results=%v calls=%v", results, calls)
	}
}

func TestCancelStopsQueuedTasks(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tasks := []Task[int]{
		{Run: func(context.Context) int { cancel(); return 1 }},
		{Run: func(context.Context) int { t.Error("queued task started"); return 2 }},
	}
	if got := Run(ctx, tasks, 1, nil); !slices.Equal(got, []int{1}) {
		t.Errorf("got %v", got)
	}
	if got := Run(ctx, tasks, 10, nil); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

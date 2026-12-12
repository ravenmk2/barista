package git

import (
	"context"
	"testing"

	"barista/internal/output"
	"barista/internal/runner"
)

type interruptPanel struct{ start, interrupt chan struct{} }

func (p interruptPanel) Started() <-chan struct{}    { return p.start }
func (p interruptPanel) OnResult(int, output.Result) {}
func (p interruptPanel) Finish()                     {}
func (p interruptPanel) Wait() error                 { <-p.interrupt; return context.Canceled }

func TestInterruptedPanel(t *testing.T) {
	p := interruptPanel{make(chan struct{}), make(chan struct{})}
	close(p.start)
	stopped := false
	tasks := []runner.Task[output.Result]{
		{Run: func(ctx context.Context) output.Result {
			close(p.interrupt)
			<-ctx.Done()
			stopped = true
			return output.Result{Name: "running"}
		}},
		{Run: func(ctx context.Context) output.Result { t.Error("queued task started"); return output.Result{} }},
	}
	results, err := runPanel(t.Context(), p, tasks, 1)
	if err == nil || !stopped || len(results) != 1 {
		t.Fatalf("results=%v err=%v stopped=%v", results, err, stopped)
	}
}

func TestPanelStartupFailure(t *testing.T) {
	p := interruptPanel{make(chan struct{}), make(chan struct{})}
	close(p.interrupt)
	if _, err := runPanel(t.Context(), p, nil, 1); err == nil {
		t.Error("lost panel startup error")
	}
}

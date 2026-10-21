package runner

import (
	"context"
	"testing"
)

func TestReportfWithSink(t *testing.T) {
	var notes []string
	ctx := WithProgress(context.Background(), func(note string) {
		notes = append(notes, note)
	})
	Reportf(ctx, "attempt %d failed", 2)
	Reportf(ctx, "done")
	if len(notes) != 2 || notes[0] != "attempt 2 failed" || notes[1] != "done" {
		t.Errorf("notes = %v", notes)
	}
}

func TestReportfWithoutSink(t *testing.T) {
	Reportf(context.Background(), "must not panic")
}

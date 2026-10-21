package runner

import (
	"context"
	"fmt"
)

type progressKey struct{}

// WithProgress attaches a mid-task progress sink to ctx. Long-running
// operations (e.g. retry loops) report human-readable notes through it;
// the CLI layer decides where they go (stderr log, TTY panel).
func WithProgress(ctx context.Context, fn func(note string)) context.Context {
	return context.WithValue(ctx, progressKey{}, fn)
}

// Reportf emits a progress note if a sink is attached; otherwise it is a no-op.
func Reportf(ctx context.Context, format string, args ...any) {
	if fn, ok := ctx.Value(progressKey{}).(func(string)); ok && fn != nil {
		fn(fmt.Sprintf(format, args...))
	}
}

package runner

import (
	"context"
	"sync"
)

type Task[T any] struct {
	Name string
	Run  func(ctx context.Context) T
}

func Run[T any](ctx context.Context, tasks []Task[T], parallel int, onResult func(idx int, res T)) []T {
	results := make([]T, len(tasks))
	var wg sync.WaitGroup
	var dispatch, callback sync.Mutex
	next := 0
	for range min(max(1, parallel), len(tasks)) {
		wg.Go(func() {
			for {
				dispatch.Lock()
				if next >= len(tasks) || ctx.Err() != nil {
					dispatch.Unlock()
					return
				}
				i := next
				next++
				dispatch.Unlock()
				res := tasks[i].Run(ctx)
				results[i] = res
				if onResult != nil {
					callback.Lock()
					onResult(i, res)
					callback.Unlock()
				}
			}
		})
	}
	wg.Wait()
	return results[:next]
}

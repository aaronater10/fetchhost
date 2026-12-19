// Package jobman runs the same job for many items, a few at a time.
package jobman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
)

// Job says what to do for each item.
type Job[T, R any] struct {
	Do      func(ctx pkgman.Context_Context, item T) R
	Skipped func(item T) R // result for an item cancelled before it started
	Crashed func(item T) R // result for an item whose Do panicked
}

// Run does the job for every item, at most workers at a time. When one
// finishes, the next starts. Results come back in the order of items. After
// ctx is cancelled no new item starts, and Run returns once the running ones
// have stopped.
func Run[T, R any](ctx pkgman.Context_Context, items []T, workers int, job Job[T, R]) []R {
	workers = max(1, min(workers, len(items)))
	results := make([]R, len(items))

	// Each worker writes only to the index it took, so no lock is needed.
	next := make(chan int)
	var wg pkgman.Sync_WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range next {
				if ctx.Err() != nil {
					results[i] = job.Skipped(items[i])
					continue
				}
				results[i] = runOne(ctx, items[i], job)
			}
		})
	}
	for i := range items {
		next <- i
	}
	close(next)
	wg.Wait()
	return results
}

// runOne keeps a panic in one job from ending the whole run. The details go
// only to the debug log.
func runOne[T, R any](ctx pkgman.Context_Context, item T, job Job[T, R]) (result R) {
	defer func() {
		if p := recover(); p != nil {
			errman.Debug(pkgman.Fmt_Sprintf("a job crashed: %v\n%s", p, pkgman.Runtime_debug_Stack()))
			result = job.Crashed(item)
		}
	}()
	return job.Do(ctx, item)
}

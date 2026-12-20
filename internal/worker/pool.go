// Package worker provides a bounded, context-aware worker pool for batch jobs.
package worker

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrZeroWorkers = errors.New("worker: workers must be > 0")
	ErrNilJob      = errors.New("worker: job function is nil")
)

// Job processes the item at index i and returns a result or error.
type Job[T, R any] func(ctx context.Context, index int, item T) (R, error)

// Result pairs an input index with its output or error, preserving input order.
type Result[R any] struct {
	Index int
	Value R
	Err   error
}

// Pool executes jobs concurrently with a fixed upper bound on active workers.
type Pool struct {
	workers int
}

// New creates a bounded worker pool with the given maximum concurrency.
func New(workers int) (*Pool, error) {
	if workers <= 0 {
		return nil, ErrZeroWorkers
	}
	return &Pool{workers: workers}, nil
}

// Run applies job to every item in items using at most p.workers goroutines.
// Results are returned in the same order as items.
func Run[T, R any](ctx context.Context, p *Pool, items []T, job Job[T, R]) ([]Result[R], error) {
	if job == nil {
		return nil, ErrNilJob
	}
	if len(items) == 0 {
		return []Result[R]{}, nil
	}

	results := make([]Result[R], len(items))
	if p == nil || p.workers > len(items) {
		p = &Pool{workers: len(items)}
	}

	jobs := make(chan int, len(items))
	for i := range items {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	wg.Add(p.workers)

	for w := 0; w < p.workers; w++ {
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if err := ctx.Err(); err != nil {
					results[idx] = Result[R]{Index: idx, Err: err}
					continue
				}
				val, err := job(ctx, idx, items[idx])
				results[idx] = Result[R]{
					Index: idx,
					Value: val,
					Err:   err,
				}
			}
		}()
	}

	wg.Wait()

	if err := ctx.Err(); err != nil {
		return results, err
	}
	return results, nil
}

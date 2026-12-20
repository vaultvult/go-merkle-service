package worker

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestNew_InvalidWorkers(t *testing.T) {
	if _, err := New(0); !errors.Is(err, ErrZeroWorkers) {
		t.Fatalf("expected ErrZeroWorkers, got %v", err)
	}
	if _, err := New(-3); !errors.Is(err, ErrZeroWorkers) {
		t.Fatalf("expected ErrZeroWorkers, got %v", err)
	}
}

func TestRun_NilJob(t *testing.T) {
	p, _ := New(2)
	_, err := Run[int, int](context.Background(), p, []int{1, 2}, nil)
	if !errors.Is(err, ErrNilJob) {
		t.Fatalf("expected ErrNilJob, got %v", err)
	}
}

func TestRun_EmptyItems(t *testing.T) {
	p, _ := New(2)
	res, err := Run(context.Background(), p, []int{}, func(ctx context.Context, i int, x int) (int, error) {
		return x * 2, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 0 {
		t.Fatalf("expected 0 results, got %d", len(res))
	}
}

func TestRun_PreservesOrderAndResults(t *testing.T) {
	p, _ := New(4)
	items := make([]int, 50)
	for i := range items {
		items[i] = i
	}

	res, err := Run(context.Background(), p, items, func(ctx context.Context, i int, x int) (int, error) {
		time.Sleep(time.Duration(50-x) * time.Microsecond)
		return x * x, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != len(items) {
		t.Fatalf("expected %d results, got %d", len(items), len(res))
	}
	for i, r := range res {
		if r.Index != i {
			t.Fatalf("result %d has index %d", i, r.Index)
		}
		if r.Err != nil {
			t.Fatalf("unexpected error at %d: %v", i, r.Err)
		}
		if r.Value != i*i {
			t.Fatalf("index %d: expected %d, got %d", i, i*i, r.Value)
		}
	}
}

func TestRun_BoundedConcurrency(t *testing.T) {
	const workers = 3
	const total = 30

	p, _ := New(workers)
	var active int32
	var maxActive int32

	_, err := Run(context.Background(), p, make([]int, total), func(ctx context.Context, i int, x int) (int, error) {
		cur := atomic.AddInt32(&active, 1)
		for {
			prev := atomic.LoadInt32(&maxActive)
			if cur <= prev || atomic.CompareAndSwapInt32(&maxActive, prev, cur) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		return x, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if maxActive > workers {
		t.Fatalf("concurrency exceeded bound: max=%d, workers=%d", maxActive, workers)
	}
	if maxActive == 0 {
		t.Fatal("expected at least one active worker")
	}
}

func TestRun_ContextCancelledBeforeStart(t *testing.T) {
	p, _ := New(2)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	res, err := Run(ctx, p, []int{1, 2, 3}, func(ctx context.Context, i int, x int) (int, error) {
		return x, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	for i, r := range res {
		if !errors.Is(r.Err, context.Canceled) {
			t.Fatalf("result %d expected context.Canceled, got %v", i, r.Err)
		}
	}
}

func TestRun_JobErrorIsolated(t *testing.T) {
	p, _ := New(3)
	boom := errors.New("boom")

	res, err := Run(context.Background(), p, []int{0, 1, 2, 3}, func(ctx context.Context, i int, x int) (int, error) {
		if x == 2 {
			return 0, boom
		}
		return x * 10, nil
	})
	if err != nil {
		t.Fatalf("unexpected top-level error: %v", err)
	}
	if !errors.Is(res[2].Err, boom) {
		t.Fatalf("expected boom at index 2, got %v", res[2].Err)
	}
	if res[0].Err != nil || res[1].Err != nil || res[3].Err != nil {
		t.Fatal("other indices should not have errors")
	}
}

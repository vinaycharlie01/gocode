package main

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestForEach(t *testing.T) {
	errBoom := errors.New("boom")
	tests := []struct {
		name    string
		workers int
		n       int
		failAt  int // -1: none
		wantErr error
	}{
		{"all run", 4, 50, -1, nil},
		{"more workers than jobs", 8, 3, -1, nil},
		{"no jobs", 4, 0, -1, nil},
		{"first error returned", 3, 50, 7, errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := runtime.NumGoroutine()
			var ran, active, peak atomic.Int64
			err := forEach(context.Background(), tt.workers, tt.n, func(ctx context.Context, i int) error {
				ran.Add(1)
				a := active.Add(1)
				defer active.Add(-1)
				for p := peak.Load(); a > p && !peak.CompareAndSwap(p, a); p = peak.Load() {
				}
				if i == tt.failAt {
					return errBoom
				}
				time.Sleep(time.Millisecond)
				return nil
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && ran.Load() != int64(tt.n) {
				t.Errorf("ran %d of %d", ran.Load(), tt.n)
			}
			if tt.wantErr != nil && ran.Load() == int64(tt.n) {
				t.Errorf("all %d jobs ran after an error", tt.n)
			}
			if peak.Load() > int64(tt.workers) {
				t.Errorf("%d jobs ran at once, want at most %d", peak.Load(), tt.workers)
			}
			waitGoroutines(t, before)
		})
	}
}

func TestForEachCancelled(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := forEach(ctx, 4, 100, func(ctx context.Context, i int) error { return ctx.Err() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	waitGoroutines(t, before)
}

func waitGoroutines(t *testing.T, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > want {
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines left, want %d", runtime.NumGoroutine(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

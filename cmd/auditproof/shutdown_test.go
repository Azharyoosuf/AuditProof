package main

import (
	"context"
	"errors"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestCleanupAPICancelsBeforeClosingResources(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var cancellations, httpCloses atomic.Int32
	var storeCloses [2]atomic.Int32
	var closedBeforeCancellation atomic.Bool
	checkCancelled := func() {
		if ctx.Err() != context.Canceled {
			closedBeforeCancellation.Store(true)
		}
	}
	err := cleanupAPI(func() {
		cancellations.Add(1)
		cancel()
	}, func() error {
		checkCancelled()
		httpCloses.Add(1)
		return nil
	}, []func(){
		func() { checkCancelled(); storeCloses[0].Add(1) },
		func() { checkCancelled(); storeCloses[1].Add(1) },
	}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if closedBeforeCancellation.Load() {
		t.Fatal("resource close began before request cancellation")
	}
	if cancellations.Load() != 1 || httpCloses.Load() != 1 || storeCloses[0].Load() != 1 || storeCloses[1].Load() != 1 {
		t.Fatalf("cleanup must cancel and close each resource exactly once: cancel=%d HTTP=%d stores=%d,%d", cancellations.Load(), httpCloses.Load(), storeCloses[0].Load(), storeCloses[1].Load())
	}
}

func TestCleanupAPIStartupResourceSubsets(t *testing.T) {
	for _, count := range []int{0, 1, 2} {
		t.Run(strconv.Itoa(count)+" stores", func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var calls atomic.Int32
			var closedBeforeCancellation atomic.Bool
			var stores []func()
			for range count {
				stores = append(stores, func() {
					if ctx.Err() != context.Canceled {
						closedBeforeCancellation.Store(true)
					}
					calls.Add(1)
				})
			}
			if err := cleanupAPI(cancel, nil, stores, time.Second); err != nil {
				t.Fatal(err)
			}
			if ctx.Err() != context.Canceled || closedBeforeCancellation.Load() || calls.Load() != int32(count) {
				t.Fatalf("startup cleanup: cancellation=%v premature close=%t store calls=%d want=%d", ctx.Err(), closedBeforeCancellation.Load(), calls.Load(), count)
			}
		})
	}
}

func TestCleanupAPIPreservesCloseError(t *testing.T) {
	closeErr := errors.New("synthetic HTTP close failure")
	if err := cleanupAPI(func() {}, func() error { return closeErr }, nil, time.Second); !errors.Is(err, closeErr) {
		t.Fatalf("HTTP close error lost: %v", err)
	}
}

func TestCleanupAPIPreservesCloseErrorWithTimeout(t *testing.T) {
	closeErr := errors.New("synthetic HTTP close failure")
	release := make(chan struct{})
	finished := make(chan struct{})
	t.Cleanup(func() {
		close(release)
		select {
		case <-finished:
		case <-time.After(time.Second):
			t.Error("synthetic closer did not finish after release")
		}
	})
	err := cleanupAPI(func() {}, func() error { return closeErr }, []func(){func() {
		<-release
		close(finished)
	}}, 300*time.Millisecond)
	if !errors.Is(err, closeErr) || !errors.Is(err, errAPICleanupTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("HTTP close error and timeout must remain discoverable together: %v", err)
	}
}

func TestCleanupAPIBlockedResourcesShareOneBudget(t *testing.T) {
	const budget = 300 * time.Millisecond
	release := make(chan struct{})
	finished := make(chan struct{}, 3)
	started := make(chan string, 3)
	t.Cleanup(func() {
		close(release)
		for range 3 {
			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Error("synthetic closer did not finish after release")
			}
		}
	})
	block := func(name string) {
		started <- name
		<-release
		finished <- struct{}{}
	}
	begin := time.Now()
	err := cleanupAPI(func() {}, func() error { block("HTTP"); return nil }, []func(){
		func() { block("MFA store") },
		func() { block("ledger store") },
	}, budget)
	if !errors.Is(err, errAPICleanupTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cleanup timeout classification lost: %v", err)
	}
	if elapsed := time.Since(begin); elapsed >= 2*budget {
		t.Errorf("cleanup exceeded one shared budget: elapsed=%s budget=%s", elapsed, budget)
	}
	seen := make(map[string]bool)
	for range 3 {
		select {
		case name := <-started:
			if seen[name] {
				t.Errorf("closer invoked more than once: %s", name)
			}
			seen[name] = true
		case <-time.After(time.Second):
			t.Fatal("HTTP close blocked another resource from starting")
		}
	}
}

func TestCleanupAPIBudgetStartsBeforeCancellation(t *testing.T) {
	const budget = 200 * time.Millisecond
	release := make(chan struct{})
	finished := make(chan struct{})
	var cancellationReturned atomic.Bool
	var closeBeforeCancellation atomic.Bool
	t.Cleanup(func() {
		close(release)
		select {
		case <-finished:
			if closeBeforeCancellation.Load() {
				t.Error("HTTP close began before cancellation returned")
			}
		case <-time.After(time.Second):
			t.Error("synthetic closer did not finish after release")
		}
	})
	begin := time.Now()
	err := cleanupAPI(func() {
		time.Sleep(2 * budget)
		cancellationReturned.Store(true)
	}, func() error {
		if !cancellationReturned.Load() {
			closeBeforeCancellation.Store(true)
		}
		<-release
		close(finished)
		return nil
	}, nil, budget)
	if !errors.Is(err, errAPICleanupTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancellation consumed cleanup budget without a timeout: %v", err)
	}
	if elapsed := time.Since(begin); elapsed >= 3*budget {
		t.Errorf("cleanup started a fresh budget after cancellation: elapsed=%s budget=%s", elapsed, budget)
	}
}

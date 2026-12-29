package main

import (
	"context"
	"errors"
	"time"
)

const apiCleanupTimeout = 3 * time.Second

var errAPICleanupTimeout = errors.New("API shutdown cleanup deadline exceeded")

// Cleanup is process-owned: if its budget expires, main returns a failure and
// exits rather than waiting indefinitely for a connection or pool destructor.
func cleanupAPI(cancelRequests context.CancelFunc, closeHTTP func() error, stores []func(), timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cancelRequests()

	pending := len(stores)
	if closeHTTP != nil {
		pending++
	}
	results := make(chan error, pending)
	if closeHTTP != nil {
		go func() { results <- closeHTTP() }()
	}
	for _, closeStore := range stores {
		go func() {
			closeStore()
			results <- nil
		}()
	}
	var result error
	for pending > 0 {
		select {
		case err := <-results:
			result = errors.Join(result, err)
			pending--
		case <-ctx.Done():
			return errors.Join(result, errAPICleanupTimeout, ctx.Err())
		}
	}
	return result
}

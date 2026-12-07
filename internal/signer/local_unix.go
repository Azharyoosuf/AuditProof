//go:build darwin || linux

package signer

import (
	"context"
	"errors"
	"os"
	"syscall"
	"time"
)

func openNoFollow(path string, flags int, mode os.FileMode) (*os.File, error) {
	return os.OpenFile(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, mode)
}
func acquireLock(ctx context.Context, path string) (func(), error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if e := checkPaths(path); e != nil {
		return nil, e
	}
	f, e := openNoFollow(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, errors.New("open journal lock")
	}
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 {
		f.Close()
		return nil, errors.New("invalid journal lock")
	}
	for {
		if e = ctx.Err(); e != nil {
			f.Close()
			return nil, e
		}
		e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if e == nil {
			return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); _ = f.Close() }, nil
		}
		if !errors.Is(e, syscall.EWOULDBLOCK) && !errors.Is(e, syscall.EAGAIN) {
			f.Close()
			return nil, errors.New("lock journal")
		}
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			f.Close()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

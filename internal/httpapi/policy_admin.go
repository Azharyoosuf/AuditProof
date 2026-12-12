package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// UpdatePolicyFile serializes local operator changes. The callback may initialize
// a missing policy; callers must explicitly authorize that operation.
func UpdatePolicyFile(ctx context.Context, path string, update func(*AuthFile) error) error {
	if update == nil {
		return errors.New("invalid policy update")
	}
	path, err := filepath.Abs(path)
	if err != nil || ValidatePrivatePath(path) != nil {
		return errors.New("unsafe policy directory")
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return errors.New("policy lock unavailable")
	}
	defer lock.Close()
	info, err := lock.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || !policyOwned(info) {
		return errors.New("unsafe policy lock")
	}
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			return errors.New("policy lock unavailable")
		}
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	current, err := LoadPolicy(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("policy unavailable or invalid")
	}
	before := append([]Credential(nil), current.Credentials...)
	if err = update(&current); err != nil {
		return err
	}
	if err = ValidateCredentials(current.Credentials); err != nil {
		return errors.New("invalid updated policy")
	}
	for _, old := range before {
		if old.PrincipalID == "" {
			continue
		}
		found := false
		for _, next := range current.Credentials {
			if next.PrincipalID != old.PrincipalID {
				continue
			}
			found = true
			if next.TenantID != old.TenantID || next.Kind != old.Kind || (old.Revoked && !next.Revoked) {
				return errors.New("identity binding or revocation cannot change")
			}
		}
		if !found {
			return errors.New("identity records cannot be removed")
		}
	}
	data, err := json.MarshalIndent(current, "", "  ")
	if err != nil || len(data) > 1<<20 {
		return errors.New("updated policy exceeds bounds")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".auth-update-*")
	if err != nil {
		return errors.New("policy temporary file unavailable")
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(data); err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil || closeErr != nil {
		return errors.New("policy temporary write failed")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Rename(temp.Name(), path); err != nil {
		return errors.New("policy replacement failed")
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return errors.New("policy directory sync failed")
	}
	defer dir.Close()
	if err = dir.Sync(); err != nil {
		return errors.New("policy directory sync failed")
	}
	return nil
}

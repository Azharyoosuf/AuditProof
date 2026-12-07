package publication

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

// LocalJournal protects public trust references outside PostgreSQL. Operators
// must protect its directory/current pointer independently; it is not WORM or
// independent custody against its host administrator. Use one directory/tenant.
// Its signer.LocalStore contains only accepted PUBLIC states, never private keys.
type LocalJournal struct{ Dir, TenantID, GenesisStateSHA256 string }

func safePath(path string) error {
	absolute, e := filepath.Abs(path)
	if e != nil {
		return ErrInvalid
	}
	current := string(filepath.Separator)
	for _, part := range strings.Split(strings.TrimPrefix(absolute, string(filepath.Separator)), string(filepath.Separator)) {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, e := os.Lstat(current)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil || info.Mode()&os.ModeSymlink != 0 {
			return ErrTrust
		}
	}
	return nil
}

// ReadPublicFile bounds operator configuration/commitments, rejects symlinks and
// checks descriptor/path identity before and after reading. Trusted ancestor
// administration remains required; this is not a hostile-host filesystem.
func ReadPublicFile(path string, limit int64) ([]byte, error) {
	if limit < 1 || safePath(path) != nil {
		return nil, ErrInvalid
	}
	before, e := os.Lstat(path)
	if e != nil || !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > limit {
		return nil, ErrTrust
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, ErrTrust
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(before, opened) {
		return nil, ErrTrust
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, ErrTrust
	}
	after, e := os.Lstat(path)
	if e != nil || !os.SameFile(opened, after) || after.Mode()&os.ModeSymlink != 0 || after.Size() != opened.Size() || !after.ModTime().Equal(opened.ModTime()) {
		return nil, ErrTrust
	}
	return b, nil
}
func syncDir(dir string) error {
	f, e := os.Open(dir)
	if e != nil {
		return ErrTrust
	}
	defer f.Close()
	if f.Sync() != nil {
		return ErrTrust
	}
	return nil
}
func (j LocalJournal) check(create bool) error {
	if j.Dir == "" || ledger.ValidateTenant(j.TenantID) != nil || !validSHA(j.GenesisStateSHA256) || safePath(j.Dir) != nil {
		return ErrInvalid
	}
	info, e := os.Lstat(j.Dir)
	if errors.Is(e, os.ErrNotExist) && create {
		if e = os.Mkdir(j.Dir, 0700); e != nil && !errors.Is(e, os.ErrExist) {
			return ErrTrust
		}
		if e = syncDir(filepath.Dir(j.Dir)); e != nil {
			return e
		}
		info, e = os.Lstat(j.Dir)
	}
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return ErrTrust
	}
	return nil
}
func (j LocalJournal) file(stateSHA string) string {
	return filepath.Join(j.Dir, "accepted-"+stateSHA+".json")
}
func (j LocalJournal) save(ctx context.Context, a Accepted) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	b, e := EncodeAccepted(a)
	if e != nil {
		return e
	}
	d, e := truststate.Digest(a.State)
	if e != nil {
		return ErrTrust
	}
	path := j.file(d)
	if _, e = os.Lstat(path); e == nil {
		old, e := ReadPublicFile(path, MaxManifestBytes)
		if e != nil || !bytes.Equal(old, b) {
			return ErrConflict
		}
		return nil
	} else if !errors.Is(e, os.ErrNotExist) {
		return ErrTrust
	}
	f, e := os.CreateTemp(j.Dir, ".manifest-")
	if e != nil {
		return ErrTrust
	}
	name := f.Name()
	defer os.Remove(name)
	defer f.Close()
	if f.Chmod(0600) != nil {
		return ErrTrust
	}
	if _, e = f.Write(b); e != nil || f.Sync() != nil {
		return ErrTrust
	}
	if f.Close() != nil {
		return ErrTrust
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = os.Link(name, path); errors.Is(e, os.ErrExist) {
		old, e := ReadPublicFile(path, MaxManifestBytes)
		if e != nil || !bytes.Equal(old, b) {
			return ErrConflict
		}
	} else if e != nil {
		return ErrTrust
	}
	return syncDir(j.Dir)
}
func (j LocalJournal) Current(ctx context.Context, tenant string) (Accepted, error) {
	if ctx.Err() != nil {
		return Accepted{}, ctx.Err()
	}
	if tenant != j.TenantID || j.check(false) != nil {
		return Accepted{}, ErrTrust
	}
	b, e := ReadPublicFile(filepath.Join(j.Dir, "current"), 65)
	if e != nil || len(b) != 65 || b[64] != '\n' || !validSHA(string(b[:64])) {
		return Accepted{}, ErrTrust
	}
	d := string(b[:64])
	s, e := (signer.LocalStore{Dir: j.Dir}).Historical(d)
	if e != nil {
		return Accepted{}, ErrTrust
	}
	b, e = ReadPublicFile(j.file(d), MaxManifestBytes)
	if e != nil {
		return Accepted{}, e
	}
	a, e := DecodeAccepted(b)
	if e != nil || a.State.TenantID != tenant {
		return Accepted{}, ErrTrust
	}
	ad, _ := truststate.Digest(a.State)
	sd, _ := truststate.Digest(s)
	if ad != d || sd != d {
		return Accepted{}, ErrTrust
	}
	// Require the independently pinned genesis object to remain present. The
	// protected pointer, not an untrusted database/latest-object listing, selects
	// the accepted descendant; rollback of this trust directory is an owner limit.
	genesis, e := ReadPublicFile(j.file(j.GenesisStateSHA256), MaxManifestBytes)
	if e != nil {
		return Accepted{}, ErrTrust
	}
	g, e := DecodeAccepted(genesis)
	if e != nil || g.Result != nil || g.State.TenantID != tenant {
		return Accepted{}, ErrTrust
	}
	gd, _ := truststate.Digest(g.State)
	if gd != j.GenesisStateSHA256 {
		return Accepted{}, ErrTrust
	}
	return a, nil
}
func (j LocalJournal) Initialize(ctx context.Context, a Accepted) error {
	if j.check(true) != nil || a.Result != nil || a.State.TenantID != j.TenantID {
		return ErrTrust
	}
	d, e := truststate.Digest(a.State)
	if e != nil || d != j.GenesisStateSHA256 {
		return ErrTrust
	}
	if e = j.save(ctx, a); e != nil {
		return e
	}
	if e = (signer.LocalStore{Dir: j.Dir}).Initialize(ctx, a.State); e != nil {
		return ErrConflict
	}
	return nil
}
func (j LocalJournal) CompareAndSwap(ctx context.Context, tenant, expected string, next Accepted) error {
	if tenant != j.TenantID || next.State.TenantID != tenant || !validSHA(expected) || next.PreviousStateSHA256 != expected || next.Result == nil || j.check(false) != nil {
		return ErrTrust
	}
	if e := j.save(ctx, next); e != nil {
		return e
	}
	if e := (signer.LocalStore{Dir: j.Dir}).CompareAndSwap(ctx, expected, next.State); e != nil {
		return ErrConflict
	}
	return nil
}

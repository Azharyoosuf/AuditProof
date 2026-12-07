package signer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

const ResultFormat = "auditproof-signer-result-v1"
const maxResultBytes = 2 << 20

var ErrMissing = os.ErrNotExist
var ErrConflict = errors.New("local signer state or result conflicts")

type LocalStore struct{ Dir string }
type Result struct {
	Format              string             `json:"format"`
	PreviousStateSHA256 string             `json:"previous_state_sha256"`
	Receipts            []receipts.Receipt `json:"receipts"`
	State               truststate.State   `json:"state"`
}

func EncodeResult(r Result) ([]byte, error) {
	if r.Format != ResultFormat || !validSHA(r.PreviousStateSHA256) || len(r.Receipts) > 1000 {
		return nil, errors.New("invalid signer result")
	}
	if r.Receipts == nil {
		r.Receipts = []receipts.Receipt{}
	}
	if _, e := truststate.Encode(r.State); e != nil {
		return nil, errors.New("invalid result state")
	}
	for i, receipt := range r.Receipts {
		if _, e := receipts.Encode(receipt); e != nil {
			return nil, errors.New("invalid result receipt")
		}
		p := receipt.Payload
		if p.TenantID != r.State.TenantID || p.Domain != r.State.Domain {
			return nil, errors.New("result context mismatch")
		}
		key, err := truststate.ReceiptKey(r.State.Keyring, p.EventSequence)
		if err != nil || key.ID != p.KeyID {
			return nil, errors.New("result receipt key range mismatch")
		}
		if i > 0 {
			prev := r.Receipts[i-1]
			d, e := receipts.Digest(prev)
			if e != nil || prev.Payload.EventSequence == math.MaxInt64 || p.EventSequence != prev.Payload.EventSequence+1 || p.PreviousReceiptSHA256 != d {
				return nil, errors.New("result receipt chain mismatch")
			}
		}
	}
	if len(r.Receipts) > 0 {
		last := r.Receipts[len(r.Receipts)-1]
		d, e := receipts.Digest(last)
		cursor := r.State.Receipt
		if e != nil || cursor.ReceiptSHA256 != d || cursor.Sequence != last.Payload.EventSequence || cursor.HeadHash != last.Payload.HeadHash || cursor.KeyID != last.Payload.KeyID {
			return nil, errors.New("result receipt/state mismatch")
		}
	}
	if r.State.Checkpoint.RecordCount != r.State.Receipt.Sequence || r.State.Checkpoint.HeadHash != r.State.Receipt.HeadHash {
		return nil, errors.New("result checkpoint/receipt mismatch")
	}
	b, e := json.Marshal(r)
	if e != nil || len(b) > maxResultBytes {
		return nil, errors.New("result encoding or size")
	}
	return b, nil
}
func DecodeResult(b []byte) (Result, error) {
	var r Result
	if len(b) == 0 || len(b) > maxResultBytes || !utf8.Valid(b) {
		return r, errors.New("invalid result bytes")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&r); e != nil {
		return Result{}, errors.New("invalid result JSON")
	}
	canonical, e := EncodeResult(r)
	if e != nil || !bytes.Equal(canonical, b) {
		return Result{}, errors.New("noncanonical result")
	}
	return r, nil
}
func (s LocalStore) directory(create bool) error {
	if s.Dir == "" {
		return errors.New("journal directory required")
	}
	if e := checkPaths(s.Dir); e != nil {
		return e
	}
	st, e := os.Lstat(s.Dir)
	if errors.Is(e, os.ErrNotExist) && create {
		if e = os.Mkdir(s.Dir, 0700); e != nil && !errors.Is(e, os.ErrExist) {
			return errors.New("create journal directory")
		}
		if e = syncDirectory(filepath.Dir(s.Dir)); e != nil {
			return e
		}
		st, e = os.Lstat(s.Dir)
	}
	if errors.Is(e, os.ErrNotExist) {
		return ErrMissing
	}
	if e != nil || !st.IsDir() || st.Mode().Perm() != 0700 || st.Mode()&(os.ModeSymlink|os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return errors.New("journal must be a real directory with mode 0700")
	}
	return nil
}
func (s LocalStore) object(d string) string { return filepath.Join(s.Dir, "state-"+d+".json") }
func (s LocalStore) result(d, policy string) string {
	return filepath.Join(s.Dir, "result-"+d+"-"+policy+".json")
}
func (s LocalStore) pointer() (string, error) {
	path := filepath.Join(s.Dir, "current")
	if _, e := os.Lstat(path); errors.Is(e, os.ErrNotExist) {
		return "", ErrMissing
	}
	b, e := readRegular(path, 65, false)
	if e != nil {
		return "", e
	}
	if len(b) != 65 || b[64] != '\n' || !validSHA(string(b[:64])) {
		return "", errors.New("invalid current pointer")
	}
	return string(b[:64]), nil
}
func (s LocalStore) loadObject(expected string) (truststate.State, error) {
	b, e := readRegular(s.object(expected), 32<<10, false)
	if e != nil {
		return truststate.State{}, e
	}
	if sha(b) != expected {
		return truststate.State{}, errors.New("state digest mismatch")
	}
	return truststate.Decode(b)
}
func (s LocalStore) Load(expectedSHA string) (truststate.State, error) {
	if !validSHA(expectedSHA) {
		return truststate.State{}, errors.New("expected state digest required")
	}
	if e := s.directory(false); e != nil {
		return truststate.State{}, e
	}
	current, e := s.pointer()
	if e != nil {
		return truststate.State{}, e
	}
	if current != expectedSHA {
		return truststate.State{}, ErrConflict
	}
	return s.loadObject(expectedSHA)
}
func (s LocalStore) lock(ctx context.Context) (func(), error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if e := s.directory(true); e != nil {
		return nil, e
	}
	return acquireLock(ctx, filepath.Join(s.Dir, ".lock"))
}

// publish writes and fsyncs a private temporary inode then links it without
// replacing an existing immutable name. Existing exact bytes are idempotent.
func (s LocalStore) publish(ctx context.Context, name string, b []byte) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	path := filepath.Join(s.Dir, name)
	if _, e := os.Lstat(path); e == nil {
		old, e := readRegular(path, int64(maxResultBytes), false)
		if e != nil {
			return e
		}
		if !bytes.Equal(old, b) {
			return ErrConflict
		}
		return syncDirectory(s.Dir)
	} else if !errors.Is(e, os.ErrNotExist) {
		return errors.New("inspect immutable object")
	}
	tmp, e := os.CreateTemp(s.Dir, ".pending-")
	if e != nil {
		return errors.New("create immutable temporary")
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if e = tmp.Chmod(0600); e != nil {
		return errors.New("set immutable permissions")
	}
	if _, e = tmp.Write(b); e != nil {
		return errors.New("write immutable object")
	}
	if e = tmp.Sync(); e != nil {
		return errors.New("sync immutable object")
	}
	if e = tmp.Close(); e != nil {
		return errors.New("close immutable object")
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = os.Link(tmp.Name(), path); e != nil {
		return errors.New("publish immutable object")
	}
	return syncDirectory(s.Dir)
}
func (s LocalStore) setPointer(ctx context.Context, d string) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	path := filepath.Join(s.Dir, "current")
	if e := checkPaths(path); e != nil {
		return e
	}
	if st, e := os.Lstat(path); e == nil && !st.Mode().IsRegular() {
		return errors.New("invalid current pointer type")
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return errors.New("inspect current pointer")
	}
	tmp, e := os.CreateTemp(s.Dir, ".current-")
	if e != nil {
		return errors.New("create current temporary")
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, e = tmp.Write([]byte(d + "\n")); e != nil {
		return errors.New("write current pointer")
	}
	if e = tmp.Sync(); e != nil {
		return errors.New("sync current pointer")
	}
	if e = tmp.Close(); e != nil {
		return errors.New("close current pointer")
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = os.Rename(tmp.Name(), path); e != nil {
		return errors.New("publish current pointer")
	}
	return syncDirectory(s.Dir)
}
func (s LocalStore) Initialize(ctx context.Context, state truststate.State) error {
	b, e := truststate.Encode(state)
	if e != nil {
		return e
	}
	if state.Receipt.Sequence != 0 || state.Checkpoint.Sequence != 1 || state.Checkpoint.RecordCount != 0 {
		return errors.New("initial state must be genesis")
	}
	d := sha(b)
	unlock, e := s.lock(ctx)
	if e != nil {
		return e
	}
	defer unlock()
	current, e := s.pointer()
	if e == nil {
		if current != d {
			return ErrConflict
		}
		_, e = s.loadObject(d)
		return e
	}
	if !errors.Is(e, ErrMissing) {
		return e
	}
	if e = s.publish(ctx, filepath.Base(s.object(d)), b); e != nil {
		return e
	}
	return s.setPointer(ctx, d)
}
func transition(old, next truststate.State) error {
	if old.Domain != next.Domain || old.TenantID != next.TenantID || old.Checkpoint.Sequence == math.MaxInt64 || next.Checkpoint.Sequence != old.Checkpoint.Sequence+1 || next.Checkpoint.IssuedAt.Before(old.Checkpoint.IssuedAt) || next.Receipt.Sequence < old.Receipt.Sequence || next.Receipt.Sequence-old.Receipt.Sequence > 1000 {
		return errors.New("invalid state transition")
	}
	if old.Receipt.Sequence == next.Receipt.Sequence && old.Receipt != next.Receipt {
		return errors.New("idle state changes receipt cursor")
	}
	return nil
}
func (s LocalStore) casLocked(ctx context.Context, expected string, state truststate.State, b []byte) error {
	// A direct CAS must honor an existing exact reservation in this policy
	// context too; otherwise it could bypass CommitResult's retry identity.
	reserved, reservationErr := s.Result(expected, state.KeyringSHA256)
	if reservationErr == nil {
		reservedBytes, err := truststate.Encode(reserved.State)
		if err != nil || !bytes.Equal(reservedBytes, b) {
			return ErrConflict
		}
	} else if !errors.Is(reservationErr, ErrMissing) {
		return reservationErr
	}
	current, e := s.pointer()
	if e != nil {
		return e
	}
	next := sha(b)
	if current == next {
		if expected != next {
			old, e := s.loadObject(expected)
			if e != nil {
				return e
			}
			if e = transition(old, state); e != nil {
				return e
			}
		}
		stored, e := s.loadObject(next)
		if e != nil {
			return e
		}
		check, e := truststate.Encode(stored)
		if e != nil || !bytes.Equal(check, b) {
			return ErrConflict
		}
		return nil
	}
	if current != expected {
		return ErrConflict
	}
	old, e := s.loadObject(expected)
	if e != nil {
		return e
	}
	if e = transition(old, state); e != nil {
		return e
	}
	if e = s.publish(ctx, filepath.Base(s.object(next)), b); e != nil {
		return e
	}
	return s.setPointer(ctx, next)
}
func (s LocalStore) CompareAndSwap(ctx context.Context, expectedSHA string, state truststate.State) error {
	if !validSHA(expectedSHA) {
		return errors.New("expected state digest required")
	}
	b, e := truststate.Encode(state)
	if e != nil {
		return e
	}
	unlock, e := s.lock(ctx)
	if e != nil {
		return e
	}
	defer unlock()
	return s.casLocked(ctx, expectedSHA, state, b)
}
func (s LocalStore) Result(expectedPreviousSHA, policySHA string) (Result, error) {
	if !validSHA(expectedPreviousSHA) || !validSHA(policySHA) {
		return Result{}, errors.New("expected previous digest required")
	}
	if e := s.directory(false); e != nil {
		return Result{}, e
	}
	path := s.result(expectedPreviousSHA, policySHA)
	if _, e := os.Lstat(path); errors.Is(e, os.ErrNotExist) {
		return Result{}, ErrMissing
	}
	b, e := readRegular(path, maxResultBytes, false)
	if e != nil {
		return Result{}, e
	}
	r, e := DecodeResult(b)
	if e != nil {
		return Result{}, e
	}
	if r.PreviousStateSHA256 != expectedPreviousSHA || r.State.KeyringSHA256 != policySHA {
		return Result{}, errors.New("result previous digest mismatch")
	}
	return r, nil
}
func (s LocalStore) CommitResult(ctx context.Context, expectedPreviousSHA string, r Result) error {
	if !validSHA(expectedPreviousSHA) || r.PreviousStateSHA256 != expectedPreviousSHA {
		return errors.New("result previous digest mismatch")
	}
	b, e := EncodeResult(r)
	if e != nil {
		return e
	}
	stateBytes, e := truststate.Encode(r.State)
	if e != nil {
		return e
	}
	unlock, e := s.lock(ctx)
	if e != nil {
		return e
	}
	defer unlock()
	current, e := s.pointer()
	if e != nil {
		return e
	}
	next := sha(stateBytes)
	if current != expectedPreviousSHA && current != next {
		return ErrConflict
	}
	old, e := s.loadObject(expectedPreviousSHA)
	if e != nil {
		return e
	}
	if e = transition(old, r.State); e != nil {
		return e
	}
	if len(r.Receipts) == 0 {
		if old.Receipt != r.State.Receipt {
			return errors.New("missing result receipts")
		}
	} else {
		first := r.Receipts[0].Payload
		if old.Receipt.Sequence == math.MaxInt64 || first.EventSequence != old.Receipt.Sequence+1 || first.PreviousReceiptSHA256 != old.Receipt.ReceiptSHA256 {
			return errors.New("result predecessor mismatch")
		}
	}
	// The durable reservation is the exact immutable signed result; never create
	// or select fresh receipt bytes/timestamps after this publication succeeds.
	if e = s.publish(ctx, filepath.Base(s.result(expectedPreviousSHA, r.State.KeyringSHA256)), b); e != nil {
		return e
	}
	return s.casLocked(ctx, expectedPreviousSHA, r.State, stateBytes)
}

// Historical loads only the immutable object named by an independently supplied
// digest. It does not inspect/discover or assert the current/latest pointer.
func (s LocalStore) Historical(expectedStateSHA string) (truststate.State, error) {
	if !validSHA(expectedStateSHA) {
		return truststate.State{}, errors.New("expected state digest required")
	}
	if e := s.directory(false); e != nil {
		return truststate.State{}, e
	}
	return s.loadObject(expectedStateSHA)
}

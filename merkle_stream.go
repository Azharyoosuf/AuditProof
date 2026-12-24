package auditproof

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
)

var (
	// ErrCounterOverflow indicates a streaming accumulator or verifier reached its
	// maximum representable record count and refused to wrap or continue.
	ErrCounterOverflow = errors.New("auditproof: counter overflow")
	// ErrMerkleHasherFailed indicates a MerkleHasher entered a terminal failed
	// state and cannot accept further leaves or produce a valid root.
	ErrMerkleHasherFailed = errors.New("auditproof: merkle hasher is in a failed state")
)

// MerkleHasher incrementally computes a strict RFC 6962 Merkle Tree Hash matching
// CalculateMerkleRoot bit-for-bit for every non-negative leaf count, including
// empty and odd-count trees.
//
// Its subtree-peak array uses a fixed 2,048 bytes of raw digest storage
// ([64][32]byte), independent of total leaf count. Root is non-destructive so
// callers can sample intermediate prefix roots during a single streaming pass.
type MerkleHasher struct {
	peaks  [64][sha256.Size]byte
	count  int64
	failed bool
}

// NewMerkleHasher returns a ready-to-use streaming RFC 6962 Merkle accumulator.
func NewMerkleHasher() *MerkleHasher {
	return &MerkleHasher{}
}

// AddLeaf domain-separates entryHash with 0x00 and folds it into the running
// RFC 6962 Merkle accumulator. Once a counter overflow occurs, the hasher enters
// a terminal failed state.
func (h *MerkleHasher) AddLeaf(entryHash string) error {
	if h == nil || h.failed || h.count < 0 {
		return ErrMerkleHasherFailed
	}
	if h.count == math.MaxInt64 {
		h.failed = true
		return ErrCounterOverflow
	}

	node := hashLeafRaw([]byte(entryHash))
	bits := uint64(h.count)
	level := 0
	for bits&1 == 1 {
		node = hashNodeRaw(h.peaks[level], node)
		bits >>= 1
		level++
	}
	h.peaks[level] = node
	h.count++
	return nil
}

// Root non-destructively computes the RFC 6962 Merkle root for all leaves fed so
// far, returning SHA-256("") in lowercase hex for an empty accumulator.
func (h *MerkleHasher) Root() (string, error) {
	if h == nil || h.failed || h.count < 0 {
		return "", ErrMerkleHasherFailed
	}
	if h.count == 0 {
		sum := sha256.Sum256(nil)
		return hex.EncodeToString(sum[:]), nil
	}

	var acc [sha256.Size]byte
	hasAcc := false
	bits := uint64(h.count)
	for level := 0; bits != 0; bits >>= 1 {
		if bits&1 == 1 {
			if !hasAcc {
				acc = h.peaks[level]
				hasAcc = true
			} else {
				// Higher bit levels represent larger complete subtrees strictly to
				// the left of lower bit levels in RFC 6962's power-of-two split.
				acc = hashNodeRaw(h.peaks[level], acc)
			}
		}
		level++
	}
	return hex.EncodeToString(acc[:]), nil
}

// Count returns the number of leaves accepted by the hasher.
func (h *MerkleHasher) Count() int64 {
	if h == nil {
		return 0
	}
	return h.count
}

// Failed reports whether the hasher entered a terminal failed state.
func (h *MerkleHasher) Failed() bool {
	return h == nil || h.failed || h.count < 0
}

func hashLeafRaw(data []byte) [sha256.Size]byte {
	h := sha256.New()
	_, _ = h.Write([]byte{leafPrefix})
	_, _ = h.Write(data)
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

func hashNodeRaw(left, right [sha256.Size]byte) [sha256.Size]byte {
	h := sha256.New()
	_, _ = h.Write([]byte{nodePrefix})
	_, _ = h.Write(left[:])
	_, _ = h.Write(right[:])
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

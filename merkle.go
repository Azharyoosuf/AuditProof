package auditproof

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

const (
	leafPrefix byte = 0x00
	nodePrefix byte = 0x01
)

// ProofStep represents a single sibling node in an RFC 6962 Merkle inclusion proof.
// IsRight is true when the sibling belongs on the right side of HashNode(current, sibling),
// and false when the sibling belongs on the left side of HashNode(sibling, current).
type ProofStep struct {
	Hash    string `json:"hash"`
	IsRight bool   `json:"is_right"`
}

// HashLeaf computes the RFC 6962 domain-separated leaf hash: SHA-256(0x00 || data)
// encoded as lowercase hexadecimal.
func HashLeaf(data []byte) string {
	h := sha256.New()
	_, _ = h.Write([]byte{leafPrefix})
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// HashNode computes the RFC 6962 domain-separated internal node hash:
// SHA-256(0x01 || left || right) encoded as lowercase hexadecimal.
// Both leftHex and rightHex must be valid 32-byte (64-char) hex digests.
func HashNode(leftHex, rightHex string) (string, error) {
	if leftHex == "" || rightHex == "" {
		return "", errors.New("auditproof: empty child hash")
	}

	leftBytes, err := hex.DecodeString(leftHex)
	if err != nil {
		return "", fmt.Errorf("auditproof: invalid left hex hash: %w", err)
	}
	if len(leftBytes) != sha256.Size {
		return "", fmt.Errorf("auditproof: invalid left hash byte length %d (want %d)", len(leftBytes), sha256.Size)
	}

	rightBytes, err := hex.DecodeString(rightHex)
	if err != nil {
		return "", fmt.Errorf("auditproof: invalid right hex hash: %w", err)
	}
	if len(rightBytes) != sha256.Size {
		return "", fmt.Errorf("auditproof: invalid right hash byte length %d (want %d)", len(rightBytes), sha256.Size)
	}

	h := sha256.New()
	_, _ = h.Write([]byte{nodePrefix})
	_, _ = h.Write(leftBytes)
	_, _ = h.Write(rightBytes)
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CalculateMerkleRoot computes a strict RFC 6962 Merkle Tree Hash over leafHashes.
// Each entry in leafHashes (whether a "v2:..." string or a legacy 64-hex hash) is
// first domain-separated via HashLeaf([]byte(h)) so leaves and internal nodes can
// never collide, and odd-count trees split at the largest power of 2 < n without
// duplicating trailing leaves. An empty slice returns SHA-256("") in lowercase hex.
func CalculateMerkleRoot(leafHashes []string) string {
	if len(leafHashes) == 0 {
		sum := sha256.Sum256(nil)
		return hex.EncodeToString(sum[:])
	}

	digests := make([]string, len(leafHashes))
	for i, h := range leafHashes {
		digests[i] = HashLeaf([]byte(h))
	}

	root, err := RootFromLeafDigests(digests)
	if err != nil {
		// unreachable because HashLeaf always produces valid 32-byte hex digests
		return ""
	}
	return root
}

// RootFromLeafDigests computes an RFC 6962 Merkle root directly from pre-hashed
// 32-byte lowercase hex leaf digests without re-applying HashLeaf.
func RootFromLeafDigests(leafDigests []string) (string, error) {
	if len(leafDigests) == 0 {
		sum := sha256.Sum256(nil)
		return hex.EncodeToString(sum[:]), nil
	}
	if len(leafDigests) == 1 {
		b, err := hex.DecodeString(leafDigests[0])
		if err != nil {
			return "", fmt.Errorf("auditproof: invalid leaf digest: %w", err)
		}
		if len(b) != sha256.Size {
			return "", fmt.Errorf("auditproof: invalid leaf digest byte length %d (want %d)", len(b), sha256.Size)
		}
		return hex.EncodeToString(b), nil
	}

	k := largestPowerOf2LessThan(len(leafDigests))
	left, err := RootFromLeafDigests(leafDigests[:k])
	if err != nil {
		return "", err
	}
	right, err := RootFromLeafDigests(leafDigests[k:])
	if err != nil {
		return "", err
	}
	return HashNode(left, right)
}

// GenerateInclusionProof builds an RFC 6962 inclusion proof for leafHashes[targetIndex]
// matching CalculateMerkleRoot(leafHashes).
func GenerateInclusionProof(leafHashes []string, targetIndex int) ([]ProofStep, error) {
	if targetIndex < 0 || targetIndex >= len(leafHashes) {
		return nil, fmt.Errorf("auditproof: target index %d out of bounds for %d leaves", targetIndex, len(leafHashes))
	}

	digests := make([]string, len(leafHashes))
	for i, h := range leafHashes {
		digests[i] = HashLeaf([]byte(h))
	}

	return inclusionProofFromDigests(digests, targetIndex)
}

// VerifyInclusionProof verifies that entryHash belongs to expectedRoot using the
// ordered ProofStep slice produced by GenerateInclusionProof.
func VerifyInclusionProof(entryHash, expectedRoot string, proof []ProofStep) bool {
	if expectedRoot == "" {
		return false
	}

	current := HashLeaf([]byte(entryHash))
	for _, step := range proof {
		var (
			next string
			err  error
		)
		if step.IsRight {
			next, err = HashNode(current, step.Hash)
		} else {
			next, err = HashNode(step.Hash, current)
		}
		if err != nil {
			return false
		}
		current = next
	}

	return current == expectedRoot
}

// VerifyInclusionProofAt verifies membership and the exact audit-path shape for
// the expected zero-based index and tree size. The root and size must come from
// a trusted commitment. It does not establish append-only consistency between
// two different roots.
func VerifyInclusionProofAt(entryHash, expectedRoot string, proof []ProofStep, targetIndex, treeSize int) bool {
	if treeSize <= 0 || targetIndex < 0 || targetIndex >= treeSize {
		return false
	}
	// Generation appends siblings on the recursion's return path, so collect
	// root-to-leaf directions here and consume them in reverse order.
	directions := make([]bool, 0)
	for treeSize > 1 {
		k := largestPowerOf2LessThan(treeSize)
		if targetIndex < k {
			directions = append(directions, true)
			treeSize = k
		} else {
			directions = append(directions, false)
			targetIndex -= k
			treeSize -= k
		}
	}
	if len(directions) != len(proof) {
		return false
	}
	for i, step := range proof {
		if step.IsRight != directions[len(directions)-1-i] {
			return false
		}
	}
	return VerifyInclusionProof(entryHash, expectedRoot, proof)
}

func inclusionProofFromDigests(digests []string, targetIndex int) ([]ProofStep, error) {
	if len(digests) <= 1 {
		return []ProofStep{}, nil
	}

	k := largestPowerOf2LessThan(len(digests))
	if targetIndex < k {
		proof, err := inclusionProofFromDigests(digests[:k], targetIndex)
		if err != nil {
			return nil, err
		}
		siblingRoot, err := RootFromLeafDigests(digests[k:])
		if err != nil {
			return nil, err
		}
		return append(proof, ProofStep{Hash: siblingRoot, IsRight: true}), nil
	}

	proof, err := inclusionProofFromDigests(digests[k:], targetIndex-k)
	if err != nil {
		return nil, err
	}
	siblingRoot, err := RootFromLeafDigests(digests[:k])
	if err != nil {
		return nil, err
	}
	return append(proof, ProofStep{Hash: siblingRoot, IsRight: false}), nil
}

func largestPowerOf2LessThan(n int) int {
	k := 1
	for k <= (n-1)/2 {
		k <<= 1
	}
	return k
}

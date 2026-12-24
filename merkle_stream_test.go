package auditproof

import (
	"errors"
	"fmt"
	"math"
	"testing"
)

func TestMerkleHasherEquivalenceAllSizes(t *testing.T) {
	const maxLeaves = 1025
	leaves := make([]string, maxLeaves)
	prev := GenesisHash
	for i := range leaves {
		h := ComputeHashV2("auditproof-events-v1:tenant-stream", prev, fmt.Sprintf("evt-%d", i), fmt.Sprintf("%d", i+1))
		leaves[i] = h
		prev = h
	}

	hasher := NewMerkleHasher()
	// Check empty root (0 leaves) first.
	gotEmpty, err := hasher.Root()
	if err != nil {
		t.Fatalf("empty Root() failed: %v", err)
	}
	wantEmpty := CalculateMerkleRoot(nil)
	if gotEmpty != wantEmpty {
		t.Fatalf("empty root = %s, want %s", gotEmpty, wantEmpty)
	}

	// Sample Root() non-destructively at every single size 1..1025 and verify
	// bit-for-bit identity with CalculateMerkleRoot.
	for i := 0; i < maxLeaves; i++ {
		if err := hasher.AddLeaf(leaves[i]); err != nil {
			t.Fatalf("AddLeaf(%d) failed: %v", i, err)
		}
		if hasher.Count() != int64(i+1) {
			t.Fatalf("Count() = %d, want %d", hasher.Count(), i+1)
		}
		got, err := hasher.Root()
		if err != nil {
			t.Fatalf("Root() at %d failed: %v", i+1, err)
		}
		want := CalculateMerkleRoot(leaves[:i+1])
		if got != want {
			t.Fatalf("root mismatch at n=%d: got %s, want %s", i+1, got, want)
		}
	}
}

func TestMerkleHasherLargerPowerOfTwoBoundaries(t *testing.T) {
	boundaries := []int{2047, 2048, 2049, 4095, 4096, 4097}
	maxN := boundaries[len(boundaries)-1]
	leaves := make([]string, maxN)
	for i := range leaves {
		switch i % 3 {
		case 0:
			leaves[i] = ComputeHashV2("stream-domain", GenesisHash, fmt.Sprintf("id-%d", i))
		case 1:
			leaves[i] = HashLeaf([]byte(fmt.Sprintf("legacy-%d", i)))
		default:
			leaves[i] = ""
		}
	}

	hasher := NewMerkleHasher()
	nextBoundary := 0
	for i, leaf := range leaves {
		if err := hasher.AddLeaf(leaf); err != nil {
			t.Fatalf("AddLeaf(%d) failed: %v", i, err)
		}
		n := i + 1
		if nextBoundary < len(boundaries) && n == boundaries[nextBoundary] {
			got, err := hasher.Root()
			if err != nil {
				t.Fatalf("Root() at n=%d failed: %v", n, err)
			}
			want := CalculateMerkleRoot(leaves[:n])
			if got != want {
				t.Fatalf("root mismatch at n=%d: got %s, want %s", n, got, want)
			}
			nextBoundary++
		}
	}
}

func TestMerkleHasherGoldenVectors(t *testing.T) {
	suite := loadGoldenVectors(t)
	empty := NewMerkleHasher()
	gotEmpty, err := empty.Root()
	if err != nil || gotEmpty != suite.EmptyMerkleRoot {
		t.Fatalf("empty root = (%q, %v), want %q", gotEmpty, err, suite.EmptyMerkleRoot)
	}

	for _, tc := range suite.RFC6962OddLeafCases {
		t.Run(tc.Name, func(t *testing.T) {
			ha := NewMerkleHasher()
			for _, leaf := range tc.LeavesA {
				if err := ha.AddLeaf(leaf); err != nil {
					t.Fatalf("AddLeaf A failed: %v", err)
				}
			}
			hb := NewMerkleHasher()
			for _, leaf := range tc.LeavesB {
				if err := hb.AddLeaf(leaf); err != nil {
					t.Fatalf("AddLeaf B failed: %v", err)
				}
			}
			ra, err := ha.Root()
			if err != nil {
				t.Fatalf("Root A failed: %v", err)
			}
			rb, err := hb.Root()
			if err != nil {
				t.Fatalf("Root B failed: %v", err)
			}
			if ra != CalculateMerkleRoot(tc.LeavesA) {
				t.Fatalf("streaming root A = %s, want %s", ra, CalculateMerkleRoot(tc.LeavesA))
			}
			if rb != CalculateMerkleRoot(tc.LeavesB) {
				t.Fatalf("streaming root B = %s, want %s", rb, CalculateMerkleRoot(tc.LeavesB))
			}
			if (ra == rb) != tc.ExpectCollision {
				t.Fatalf("collision = %v, want %v", ra == rb, tc.ExpectCollision)
			}
		})
	}
}

func TestMerkleHasherOverflowAndFailureStates(t *testing.T) {
	var nilHasher *MerkleHasher
	if !nilHasher.Failed() || nilHasher.Count() != 0 {
		t.Fatal("nil MerkleHasher must report Failed=true and Count=0")
	}
	if err := nilHasher.AddLeaf("x"); !errors.Is(err, ErrMerkleHasherFailed) {
		t.Fatalf("nil AddLeaf error = %v, want ErrMerkleHasherFailed", err)
	}
	if _, err := nilHasher.Root(); !errors.Is(err, ErrMerkleHasherFailed) {
		t.Fatalf("nil Root error = %v, want ErrMerkleHasherFailed", err)
	}

	// Exercise max legal carry depth: (1<<62)-1 has 62 trailing 1-bits, merging peaks[0..61] into peaks[62].
	deep := NewMerkleHasher()
	deep.count = (1 << 62) - 1
	if err := deep.AddLeaf("deep-carry"); err != nil {
		t.Fatalf("AddLeaf at (1<<62)-1 failed: %v", err)
	}
	if deep.Count() != 1<<62 {
		t.Fatalf("Count after deep carry = %d, want %d", deep.Count(), int64(1<<62))
	}
	if root, err := deep.Root(); err != nil || len(root) != 64 {
		t.Fatalf("Root after deep carry = (%q, %v), want 64-hex root", root, err)
	}

	// Transition cleanly from MaxInt64-1 -> MaxInt64 (succeeds + Root valid) -> next AddLeaf overflows.
	edge := NewMerkleHasher()
	edge.count = math.MaxInt64 - 1
	if err := edge.AddLeaf("last-legal-leaf"); err != nil {
		t.Fatalf("AddLeaf at MaxInt64-1 failed: %v", err)
	}
	if edge.Count() != math.MaxInt64 || edge.Failed() {
		t.Fatalf("unexpected state at MaxInt64: count=%d failed=%v", edge.Count(), edge.Failed())
	}
	if root, err := edge.Root(); err != nil || len(root) != 64 {
		t.Fatalf("Root at MaxInt64 = (%q, %v), want 64-hex root", root, err)
	}
	if err := edge.AddLeaf("overflow-leaf"); !errors.Is(err, ErrCounterOverflow) {
		t.Fatalf("overflow AddLeaf error = %v, want ErrCounterOverflow", err)
	}
	if !edge.Failed() {
		t.Fatal("hasher must transition to terminal failed state after overflow")
	}
	if err := edge.AddLeaf("after-overflow"); !errors.Is(err, ErrMerkleHasherFailed) {
		t.Fatalf("post-overflow AddLeaf error = %v, want ErrMerkleHasherFailed", err)
	}
	if _, err := edge.Root(); !errors.Is(err, ErrMerkleHasherFailed) {
		t.Fatalf("post-overflow Root error = %v, want ErrMerkleHasherFailed", err)
	}

	neg := &MerkleHasher{count: -1}
	if !neg.Failed() {
		t.Fatal("negative count must report Failed=true")
	}
	if err := neg.AddLeaf("x"); !errors.Is(err, ErrMerkleHasherFailed) {
		t.Fatalf("negative AddLeaf error = %v, want ErrMerkleHasherFailed", err)
	}
	if _, err := neg.Root(); !errors.Is(err, ErrMerkleHasherFailed) {
		t.Fatalf("negative Root error = %v, want ErrMerkleHasherFailed", err)
	}
}

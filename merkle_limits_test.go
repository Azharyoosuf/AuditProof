package auditproof

import (
	"context"
	"math"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// Keep termination regressions in a bounded child so a broken split cannot
// hang the test runner or leave an unbounded goroutine behind.
func TestMerkleExtremeTreeSizes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestMerkleExtremeTreeSizesChild$", "-test.timeout=4s")
	cmd.Env = append(os.Environ(), "AUDITPROOF_MERKLE_LIMIT_CHILD=1")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("extreme tree sizes must terminate and reject invalid proofs: %v\n%s", err, output)
	}
}

func TestMerkleExtremeTreeSizesChild(t *testing.T) {
	if os.Getenv("AUDITPROOF_MERKLE_LIMIT_CHILD") != "1" {
		t.Skip("bounded parent subprocess helper")
	}
	split := 1 << (strconv.IntSize - 2)
	for _, size := range []int{split, split + 1, math.MaxInt} {
		want := split
		if size == split {
			want /= 2
		}
		if got := largestPowerOf2LessThan(size); got != want {
			t.Fatalf("size %d: split %d, want %d", size, got, want)
		}
		for _, index := range []int{0, size - 1} {
			if VerifyInclusionProofAt("invalid", "invalid", nil, index, size) {
				t.Fatalf("size %d index %d accepted invalid proof", size, index)
			}
		}
	}
}

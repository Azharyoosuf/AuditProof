package truststate

import (
	"strings"
	"testing"
)

func TestDirectEncodingBounds(t *testing.T) {
	huge := strings.Repeat("A", 4<<20)
	for _, s := range []string{"", strings.Repeat("a", 63), strings.Repeat("a", 65), huge} {
		if sha(s) {
			t.Fatal("bad SHA accepted")
		}
		if a := testing.AllocsPerRun(10, func() { _ = sha(s) }); a != 0 {
			t.Fatalf("SHA length reject allocated %v", a)
		}
	}
	for _, s := range []string{"", strings.Repeat("A", 42), strings.Repeat("A", 44), huge} {
		if raw(s, 32) {
			t.Fatal("bad public encoding accepted")
		}
		if a := testing.AllocsPerRun(10, func() { _ = raw(s, 32) }); a != 0 {
			t.Fatalf("base64 length reject allocated %v", a)
		}
	}
	for _, s := range []string{strings.Repeat("A", 85), strings.Repeat("A", 87), huge} {
		if raw(s, 64) {
			t.Fatal("bad signature encoding accepted")
		}
	}
	ring := fixtureRing(fixtureKey(1))
	ring.Keys[0].PublicKey = huge
	if _, e := EncodeKeyring(ring); e == nil {
		t.Fatal("oversized direct key policy accepted")
	}
}

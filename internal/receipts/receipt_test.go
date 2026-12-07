package receipts

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

// RFC8032 section7.1 test1: public SYNTHETIC fixture, never a live key.
func syntheticKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	seed, e := hex.DecodeString("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60")
	if e != nil {
		t.Fatal(e)
	}
	return ed25519.NewKeyFromSeed(seed)
}
func policy() Policy {
	return Policy{Domain: ledger.Domain("tenant-a"), TenantID: "tenant-a", KeyID: "synthetic-rfc8032-test1"}
}
func payload() Payload {
	p := policy()
	return Payload{Format: Format, Domain: p.Domain, TenantID: p.TenantID, KeyID: p.KeyID}
}

// This separate framing deliberately bypasses Sign and SigningBytes so malformed
// semantic payloads still bear authentic signatures during negative verification.
func authentic(t *testing.T, p Payload) Receipt {
	t.Helper()
	var b bytes.Buffer
	for _, s := range []string{p.Format, p.Domain, p.TenantID, strconv.FormatInt(p.EventSequence, 10), strconv.FormatInt(p.RecordCount, 10), p.EventID, p.HeadHash, p.PreviousReceiptSHA256, p.KeyID} {
		if e := binary.Write(&b, binary.BigEndian, uint32(len(s))); e != nil {
			t.Fatal(e)
		}
		b.WriteString(s)
	}
	return Receipt{Payload: p, Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(syntheticKey(t), b.Bytes()))}
}
func readVector(t *testing.T, name string) (Receipt, []byte) {
	t.Helper()
	b, e := os.ReadFile("testdata/" + name + ".json")
	if e != nil {
		t.Fatal(e)
	}
	r, e := Decode(b)
	if e != nil {
		t.Fatal(e)
	}
	return r, b
}
func TestIndependentLiteralVectors(t *testing.T) {
	var meta struct {
		Public  string `json:"public_key_hex"`
		Vectors map[string]struct {
			Digest    string `json:"sha256"`
			Signature string `json:"signature_hex"`
		} `json:"vectors"`
	}
	b, e := os.ReadFile("testdata/vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &meta); e != nil {
		t.Fatal(e)
	}
	pub, e := hex.DecodeString(meta.Public)
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"genesis", "head1"} {
		t.Run(name, func(t *testing.T) {
			r, raw := readVector(t, name)
			wantHex, e := os.ReadFile("testdata/" + name + ".signing.hex")
			if e != nil {
				t.Fatal(e)
			}
			want, e := hex.DecodeString(strings.TrimSpace(string(wantHex)))
			if e != nil {
				t.Fatal(e)
			}
			got, e := SigningBytes(r.Payload)
			if e != nil || !bytes.Equal(got, want) {
				t.Fatal("independent literal framing mismatch", e)
			}
			if e = Verify(r, ed25519.PublicKey(pub), policy()); e != nil {
				t.Fatal(e)
			}
			encoded, e := Encode(r)
			if e != nil || !bytes.Equal(raw, encoded) {
				t.Fatal("literal wire bytes", e)
			}
			digest, e := Digest(r)
			if e != nil || digest != meta.Vectors[name].Digest {
				t.Fatal("literal digest", e)
			}
			sig, e := base64.RawURLEncoding.DecodeString(r.Signature)
			if e != nil || hex.EncodeToString(sig) != meta.Vectors[name].Signature {
				t.Fatal("literal signature", e)
			}
			signed, e := Sign(r.Payload, syntheticKey(t))
			if e != nil || signed != r {
				t.Fatal("independent deterministic signature", e)
			}
		})
	}
}
func history(t *testing.T) []ledger.Event {
	t.Helper()
	var events []ledger.Event
	prev := auditproof.GenesisHash
	for i := int64(1); i <= 3; i++ {
		e := ledger.Event{TenantID: "tenant-a", Sequence: i, ID: "event-" + strconv.FormatInt(i, 10), Actor: "actor", Action: "action", Resource: "resource", OccurredAt: time.Date(2026, 12, 2, 1, 0, int(i), 0, time.UTC), Data: json.RawMessage(`{"x":1}`)}
		e.HashChain = auditproof.ComputeHashV2(ledger.Domain(e.TenantID), prev, e.Record().Fields...)
		prev = e.HashChain
		events = append(events, e)
	}
	if e := ledger.VerifyEvents("tenant-a", events); e != nil {
		t.Fatal(e)
	}
	return events
}
func genesis(t *testing.T) (Cursor, Receipt) {
	t.Helper()
	r := authentic(t, payload())
	d, e := Digest(r)
	if e != nil {
		t.Fatal(e)
	}
	c, e := Bootstrap(r, syntheticKey(t).Public().(ed25519.PublicKey), policy(), d)
	if e != nil {
		t.Fatal(e)
	}
	return c, r
}
func next(t *testing.T, c Cursor, events []ledger.Event) Receipt {
	t.Helper()
	p := payload()
	p.EventSequence = c.Sequence + 1
	p.RecordCount = p.EventSequence
	p.EventID = events[p.EventSequence-1].ID
	p.HeadHash = events[p.EventSequence-1].HashChain
	p.PreviousReceiptSHA256 = c.ReceiptSHA256
	return authentic(t, p)
}
func TestBootstrapAndAdvance(t *testing.T) {
	pub := syntheticKey(t).Public().(ed25519.PublicKey)
	c, g := genesis(t)
	events := history(t)
	if c.Sequence != 0 || c.HeadHash != "" || c.Format != CursorFormat {
		t.Fatal("genesis cursor")
	}
	if _, e := Bootstrap(g, pub, policy(), strings.Repeat("0", 64)); e == nil {
		t.Fatal("untrusted genesis accepted")
	}
	if _, e := Bootstrap(g, pub, policy(), ""); e == nil {
		t.Fatal("missing pin accepted")
	}
	r1 := next(t, c, events)
	c1, e := Advance(c, r1, events, pub, policy())
	if e != nil || c1.Sequence != 1 || c1.HeadHash != events[0].HashChain {
		t.Fatal("next with unanchored tail", e)
	}
	replay, e := Advance(c1, r1, events, pub, policy())
	if e != nil || replay != c1 {
		t.Fatal("exact replay", e)
	}
	r2 := next(t, c1, events)
	c2, e := Advance(c1, r2, events, pub, policy())
	if e != nil || c2.Sequence != 2 {
		t.Fatal(e)
	}
	if _, e = Advance(c2, r1, events, pub, policy()); e == nil {
		t.Fatal("rollback")
	}
	if _, e = Advance(c, r2, events, pub, policy()); e == nil {
		t.Fatal("gap")
	}
	if _, e = Bootstrap(r1, pub, policy(), c1.ReceiptSHA256); e == nil {
		t.Fatal("nonempty bootstrap")
	}
	if _, e = Advance(c, g, nil, pub, policy()); e != nil {
		t.Fatal("genesis replay", e)
	}
}
func TestAuthenticInvalidReceipts(t *testing.T) {
	c, _ := genesis(t)
	events := history(t)
	good := next(t, c, events)
	pub := syntheticKey(t).Public().(ed25519.PublicKey)
	changes := map[string]func(*Payload){"format": func(p *Payload) { p.Format = "wrong" }, "tenant": func(p *Payload) { p.TenantID = "tenant-b"; p.Domain = ledger.Domain(p.TenantID) }, "domain": func(p *Payload) { p.Domain = "wrong" }, "key": func(p *Payload) { p.KeyID = "other" }, "ID": func(p *Payload) { p.EventID = "other" }, "head": func(p *Payload) { p.HeadHash = "v2:" + base64.RawURLEncoding.EncodeToString(make([]byte, 32)) }, "count": func(p *Payload) { p.RecordCount++ }, "predecessor": func(p *Payload) { p.PreviousReceiptSHA256 = strings.Repeat("a", 64) }, "missing predecessor": func(p *Payload) { p.PreviousReceiptSHA256 = "" }, "negative": func(p *Payload) { p.EventSequence = -1; p.RecordCount = -1 }}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			p := good.Payload
			change(&p)
			bad := authentic(t, p)
			if _, e := Advance(c, bad, events, pub, policy()); e == nil {
				t.Fatal("authentic invalid receipt accepted")
			}
		})
	}
	c1, e := Advance(c, good, events, pub, policy())
	if e != nil {
		t.Fatal(e)
	}
	fork := good.Payload
	fork.PreviousReceiptSHA256 = strings.Repeat("b", 64)
	if _, e = Advance(c1, authentic(t, fork), events, pub, policy()); e == nil {
		t.Fatal("same sequence different authentic envelope")
	}
	for name, change := range map[string]func(*Payload){"count": func(p *Payload) { p.RecordCount = 1 }, "ID": func(p *Payload) { p.EventID = "unexpected" }, "head": func(p *Payload) { p.HeadHash = good.Payload.HeadHash }, "predecessor": func(p *Payload) { p.PreviousReceiptSHA256 = c.ReceiptSHA256 }} {
		t.Run("genesis-"+name, func(t *testing.T) {
			p := payload()
			change(&p)
			r := authentic(t, p)
			if e := Verify(r, pub, policy()); e == nil {
				t.Fatal("invalid signed genesis")
			}
		})
	}
}
func TestHistoryAndCursorFailures(t *testing.T) {
	c, _ := genesis(t)
	events := history(t)
	r1 := next(t, c, events)
	pub := syntheticKey(t).Public().(ed25519.PublicKey)
	c1, e := Advance(c, r1, events, pub, policy())
	if e != nil {
		t.Fatal(e)
	}
	r2 := next(t, c1, events)
	for name, evs := range map[string][]ledger.Event{"missing": nil, "truncated": events[:1], "missing prefix": events[1:]} {
		t.Run(name, func(t *testing.T) {
			if _, e := Advance(c1, r2, evs, pub, policy()); e == nil {
				t.Fatal("bad prefix")
			}
		})
	}
	for _, index := range []int{0, 1, 2} {
		changed := append([]ledger.Event{}, events...)
		changed[index].Actor = "rewritten"
		if _, e := Advance(c1, r2, changed, pub, policy()); e == nil {
			t.Fatalf("rewritten event %d", index)
		}
	}
	changes := map[string]func(*Cursor){"format": func(c *Cursor) { c.Format = "bad" }, "negative": func(c *Cursor) { c.Sequence = -1 }, "overflow": func(c *Cursor) { c.Sequence = math.MaxInt64 }, "tenant": func(c *Cursor) { c.TenantID = "tenant-b" }, "domain": func(c *Cursor) { c.Domain = "bad" }, "key": func(c *Cursor) { c.KeyID = "bad" }, "digest": func(c *Cursor) { c.ReceiptSHA256 = "bad" }, "uppercase digest": func(c *Cursor) { c.ReceiptSHA256 = strings.Repeat("A", 64) }, "head": func(c *Cursor) { c.HeadHash = "v2:bad" }, "different head": func(c *Cursor) { c.HeadHash = "v2:" + base64.RawURLEncoding.EncodeToString(make([]byte, 32)) }}
	for name, change := range changes {
		t.Run("cursor-"+name, func(t *testing.T) {
			bad := c1
			change(&bad)
			if _, e := Advance(bad, r2, events, pub, policy()); e == nil {
				t.Fatal("bad cursor")
			}
		})
	}
	badGenesis := c
	badGenesis.HeadHash = events[0].HashChain
	if _, e = Advance(badGenesis, r1, events, pub, policy()); e == nil {
		t.Fatal("genesis cursor has head")
	}
}
func TestStrictWireAndBounds(t *testing.T) {
	r, raw := readVector(t, "head1")
	pub := syntheticKey(t).Public().(ed25519.PublicKey)
	badWire := map[string][]byte{"leading": append([]byte(" "), raw...), "trailing whitespace": append(append([]byte{}, raw...), '\n'), "trailing document": append(append([]byte{}, raw...), []byte(`{}`)...), "unknown": bytes.Replace(raw, []byte(`"payload":`), []byte(`"unknown":1,"payload":`), 1), "duplicate": bytes.Replace(raw, []byte(`"event_sequence":1`), []byte(`"event_sequence":1,"event_sequence":1`), 1), "case folding": bytes.Replace(raw, []byte(`"tenant_id"`), []byte(`"TENANT_ID"`), 1), "missing key": bytes.Replace(raw, []byte(`"record_count":1,`), nil, 1), "exponent": bytes.Replace(raw, []byte(`"record_count":1`), []byte(`"record_count":1e0`), 1), "UTF8": bytes.Replace(raw, []byte(`tenant-a`), []byte{0xff}, 1), "surrogate": bytes.Replace(raw, []byte(`tenant-a`), []byte(`\ud800`), 1), "alternate escaping": bytes.Replace(raw, []byte(`tenant-a`), []byte(`tenant-\u0061`), 1), "oversize": bytes.Repeat([]byte(" "), 8193)}
	for name, b := range badWire {
		t.Run(name, func(t *testing.T) {
			if _, e := Decode(b); e == nil {
				t.Fatal("accepted noncanonical wire")
			}
		})
	}
	mutations := map[string]func(*Payload){"tenant empty": func(p *Payload) { p.TenantID = "" }, "tenant control": func(p *Payload) { p.TenantID = "a\nb" }, "tenant oversized": func(p *Payload) { p.TenantID = strings.Repeat("a", 129) }, "event empty": func(p *Payload) { p.EventID = "" }, "event blank": func(p *Payload) { p.EventID = " " }, "event control": func(p *Payload) { p.EventID = "x\ny" }, "event oversized": func(p *Payload) { p.EventID = strings.Repeat("a", 129) }, "key empty": func(p *Payload) { p.KeyID = "" }, "key oversized": func(p *Payload) { p.KeyID = strings.Repeat("a", 129) }, "key invalid UTF8": func(p *Payload) { p.KeyID = "\xff" }, "head padded": func(p *Payload) { p.HeadHash += "=" }, "head short": func(p *Payload) { p.HeadHash = "v2:bad" }, "head long": func(p *Payload) { p.HeadHash = "v2:" + base64.RawURLEncoding.EncodeToString(make([]byte, 33)) }, "head wrong prefix": func(p *Payload) { p.HeadHash = "v1:" + strings.TrimPrefix(p.HeadHash, "v2:") }, "hex predecessor uppercase": func(p *Payload) { p.PreviousReceiptSHA256 = strings.Repeat("A", 64) }}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			p := r.Payload
			mutate(&p)
			if _, e := SigningBytes(p); e == nil {
				t.Fatal("bad payload signing bytes")
			}
			if _, e := Sign(p, syntheticKey(t)); e == nil {
				t.Fatal("bad payload sign")
			}
			if e := Verify(authentic(t, p), pub, policy()); e == nil {
				t.Fatal("bad authentic payload verify")
			}
		})
	}
	for _, sig := range []string{"", r.Signature + "=", base64.RawURLEncoding.EncodeToString(make([]byte, 63)), base64.RawURLEncoding.EncodeToString(make([]byte, 65)), strings.Repeat("!", 86)} {
		bad := r
		bad.Signature = sig
		if e := Verify(bad, pub, policy()); e == nil {
			t.Fatal("bad signature")
		}
		if _, e := Encode(bad); e == nil {
			t.Fatal("bad signature encoding")
		}
	}
	for _, key := range []ed25519.PublicKey{nil, make([]byte, 31), make([]byte, 33), make([]byte, 32)} {
		if e := Verify(r, key, policy()); e == nil {
			t.Fatal("bad public key")
		}
	}
	for _, key := range []ed25519.PrivateKey{nil, make([]byte, 63), make([]byte, 65)} {
		if _, e := Sign(r.Payload, key); e == nil {
			t.Fatal("bad private key")
		}
	}
	p := r.Payload
	p.EventID = strings.Repeat("é", 64)
	p.KeyID = strings.Repeat("a", 128)
	p.TenantID = strings.Repeat("t", 128)
	p.Domain = ledger.Domain(p.TenantID)
	if _, e := SigningBytes(p); e != nil {
		t.Fatal("128-byte identifier bounds", e)
	}
}

func TestCanonicalBase64AndExplicitPolicy(t *testing.T) {
	r, _ := readVector(t, "head1")
	pub := syntheticKey(t).Public().(ed25519.PublicKey)
	// Nonzero unused trailing bits decode to the same bytes in permissive
	// base64 decoders but must never become a second canonical representation.
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	alternate := func(s string) string {
		i := strings.IndexByte(alphabet, s[len(s)-1])
		return s[:len(s)-1] + string(alphabet[i|1])
	}
	bad := r
	bad.Signature = alternate(r.Signature)
	if e := Verify(bad, pub, policy()); e == nil {
		t.Fatal("signature unused trailing bits")
	}
	b, _ := json.Marshal(bad)
	if _, e := Decode(b); e == nil {
		t.Fatal("signature noncanonical decode")
	}
	p := r.Payload
	p.HeadHash = alternate(p.HeadHash)
	if e := Verify(authentic(t, p), pub, policy()); e == nil {
		t.Fatal("head unused trailing bits")
	}
	for name, change := range map[string]func(*Policy){"domain": func(p *Policy) { p.Domain = "wrong" }, "tenant": func(p *Policy) { p.TenantID = "tenant-b"; p.Domain = ledger.Domain(p.TenantID) }, "key": func(p *Policy) { p.KeyID = "other" }} {
		t.Run(name, func(t *testing.T) {
			p := policy()
			change(&p)
			if e := Verify(r, pub, p); e == nil {
				t.Fatal("wrong externally pinned policy")
			}
		})
	}
}

func TestAcceptedPrefixCannotBeSelfConsistentlyRewritten(t *testing.T) {
	c, _ := genesis(t)
	events := history(t)
	pub := syntheticKey(t).Public().(ed25519.PublicKey)
	r1 := next(t, c, events)
	accepted, e := Advance(c, r1, events, pub, policy())
	if e != nil {
		t.Fatal(e)
	}
	rewritten := append([]ledger.Event{}, events...)
	rewritten[0].Actor = "replacement-actor"
	previous := auditproof.GenesisHash
	for i := range rewritten {
		rewritten[i].HashChain = auditproof.ComputeHashV2(ledger.Domain(rewritten[i].TenantID), previous, rewritten[i].Record().Fields...)
		previous = rewritten[i].HashChain
	}
	if e = ledger.VerifyEvents("tenant-a", rewritten); e != nil {
		t.Fatal("rewritten chain must be internally consistent", e)
	}
	matching := next(t, accepted, rewritten)
	if e = Verify(matching, pub, policy()); e != nil {
		t.Fatal("new receipt must be authentically signed", e)
	}
	if _, e = Advance(accepted, matching, rewritten, pub, policy()); e == nil {
		t.Fatal("self-consistent rewrite of independently accepted prefix accepted")
	}
}

func TestReplayStillValidatesHistoryAndTrustedKey(t *testing.T) {
	c, _ := genesis(t)
	events := history(t)
	pub := syntheticKey(t).Public().(ed25519.PublicKey)
	r1 := next(t, c, events)
	accepted, e := Advance(c, r1, events, pub, policy())
	if e != nil {
		t.Fatal(e)
	}
	damaged := append([]ledger.Event{}, events...)
	damaged[0].Actor = "damaged"
	if _, e = Advance(accepted, r1, damaged, pub, policy()); e == nil {
		t.Fatal("same receipt bypassed damaged history validation")
	}
	// This is another valid Ed25519 public key, not a malformed key-size case.
	otherSeed := bytes.Repeat([]byte{0x42}, ed25519.SeedSize)
	otherPub := ed25519.NewKeyFromSeed(otherSeed).Public().(ed25519.PublicKey)
	if _, e = Advance(accepted, r1, events, otherPub, policy()); e == nil {
		t.Fatal("same receipt bypassed trusted public key validation")
	}
}

func TestOversizedBase64RejectedDirectly(t *testing.T) {
	r, _ := readVector(t, "head1")
	pub := syntheticKey(t).Public().(ed25519.PublicKey)
	head := r
	head.Payload.HeadHash = "v2:" + strings.Repeat("A", 64<<10)
	if e := Verify(head, pub, policy()); e == nil {
		t.Fatal("oversized head accepted")
	}
	signature := r
	signature.Signature = strings.Repeat("A", 64<<10)
	if e := Verify(signature, pub, policy()); e == nil {
		t.Fatal("oversized signature accepted")
	}
}

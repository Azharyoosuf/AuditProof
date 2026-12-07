package truststate

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
)

func fixtureKey(index byte) ed25519.PrivateKey {
	seed := bytes.Repeat([]byte{index}, 32)
	return ed25519.NewKeyFromSeed(seed)
}
func fixtureRing(key ed25519.PrivateKey) Keyring {
	return Keyring{Format: KeyringFormat, Domain: ledger.Domain("tenant-a"), TenantID: "tenant-a", Keys: []Key{{ID: "key-1", PublicKey: base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)), Status: "active"}}}
}
func fixturePolicy(ring Keyring) Policy {
	return Policy{Keyring: ring, Now: time.Date(2026, 12, 2, 0, 0, 1, 0, time.UTC), MaxAge: time.Minute, MaxFutureSkew: 5 * time.Second}
}
func signCP(t *testing.T, key ed25519.PrivateKey, id string, cycle, count int64, events []ledger.Event, stamp time.Time) auditproof.Checkpoint {
	t.Helper()
	hashes := make([]string, count)
	head := ""
	for i := range hashes {
		hashes[i] = events[i].HashChain
		head = hashes[i]
	}
	cp, e := auditproof.SignCheckpoint(auditproof.Checkpoint{Domain: ledger.Domain("tenant-a"), TenantID: "tenant-a", Sequence: cycle, RecordCount: count, HeadHash: head, MerkleRoot: auditproof.CalculateMerkleRoot(hashes), IssuedAt: stamp, KeyID: id}, key)
	if e != nil {
		t.Fatal(e)
	}
	return cp
}
func genesisState(t *testing.T) (State, Policy, ed25519.PrivateKey) {
	t.Helper()
	key := fixtureKey(1)
	p := fixturePolicy(fixtureRing(key))
	r, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: p.Keyring.Domain, TenantID: p.Keyring.TenantID, KeyID: "key-1"}, key)
	if e != nil {
		t.Fatal(e)
	}
	pin, _ := receipts.Digest(r)
	cp := signCP(t, key, "key-1", 1, 0, nil, p.Now)
	s, e := Bootstrap(r, cp, nil, p, pin)
	if e != nil {
		t.Fatal(e)
	}
	return s, p, key
}
func eventHistory(n int) []ledger.Event {
	events := make([]ledger.Event, n)
	previous := ""
	for i := range events {
		e := ledger.Event{TenantID: "tenant-a", Sequence: int64(i) + 1, ID: "event-" + string(rune('1'+i)), Actor: "preparer", Action: "import", Resource: "file", OccurredAt: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Data: json.RawMessage(`{"amount":"100"}`)}
		e.HashChain = auditproof.ComputeHashV2(ledger.Domain("tenant-a"), previous, e.Record().Fields...)
		events[i] = e
		previous = e.HashChain
	}
	return events
}
func nextReceipt(t *testing.T, s State, events []ledger.Event, key ed25519.PrivateKey, keyID string) receipts.Receipt {
	t.Helper()
	n := s.Receipt.Sequence + 1
	e := events[n-1]
	r, err := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: s.Domain, TenantID: s.TenantID, EventSequence: n, RecordCount: n, EventID: e.ID, HeadHash: e.HashChain, PreviousReceiptSHA256: s.Receipt.ReceiptSHA256, KeyID: keyID}, key)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestIndependentLiteralVectors(t *testing.T) {
	var meta struct {
		Vectors map[string]string `json:"vectors"`
	}
	b, e := os.ReadFile("testdata/vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	if json.Unmarshal(b, &meta) != nil {
		t.Fatal("bad vectors")
	}
	for name, want := range meta.Vectors {
		b, e := os.ReadFile("testdata/" + name + ".json")
		if e != nil {
			t.Fatal(e)
		}
		if fingerprint(b) != want {
			t.Fatalf("literal digest changed %s", name)
		}
		switch {
		case name == "keyring":
			k, e := DecodeKeyring(b)
			if e != nil {
				t.Fatal(e)
			}
			got, _ := KeyringDigest(k)
			if got != want {
				t.Fatal(got)
			}
		case strings.HasPrefix(name, "checkpoint"):
			var cp auditproof.Checkpoint
			if json.Unmarshal(b, &cp) != nil {
				t.Fatal("bad cp")
			}
			got, e := CheckpointDigest(cp)
			if e != nil || got != want {
				t.Fatalf("checkpoint digest %s %v", got, e)
			}
			pub, _ := hex.DecodeString("d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a")
			if e = auditproof.VerifyCheckpoint(cp, pub); e != nil {
				t.Fatal(e)
			}
		case strings.HasPrefix(name, "state"):
			s, e := Decode(b)
			if e != nil {
				t.Fatal(e)
			}
			got, _ := Digest(s)
			if got != want {
				t.Fatal(got)
			}
			p := fixturePolicy(s.Keyring)
			p.Now = s.Checkpoint.IssuedAt
			if e = VerifyLive(s, nil, p); e != nil {
				t.Fatal(e)
			}
		}
	}
}
func TestBootstrapEventIdleReplayAndRecovery(t *testing.T) {
	s, p, key := genesisState(t)
	events := eventHistory(2)
	r := nextReceipt(t, s, events, key, "key-1")
	cp := signCP(t, key, "key-1", 2, 1, events, p.Now.Add(time.Second))
	next, e := Advance(s, []receipts.Receipt{r}, cp, events, p)
	if e != nil {
		t.Fatal(e)
	}
	if next.Receipt.Sequence != 1 {
		t.Fatal(next)
	}
	idleCP := signCP(t, key, "key-1", 3, 1, events, p.Now.Add(2*time.Second))
	idle, e := Advance(next, nil, idleCP, events, p)
	if e != nil {
		t.Fatal(e)
	}
	if idle.Receipt != next.Receipt || idle.Checkpoint.Sequence != 3 {
		t.Fatal("idle cursor changed")
	}
	replay, e := Advance(idle, nil, idleCP, events, p)
	if e != nil {
		t.Fatal(e)
	}
	a, _ := Digest(replay)
	b, _ := Digest(idle)
	if a != b {
		t.Fatal("replay changed state")
	}
	stale := p
	stale.Now = p.Now.Add(24 * time.Hour)
	if VerifyLive(idle, events, stale) == nil {
		t.Fatal("stale state live")
	}
	if VerifyHistorical(idle, events, stale.Keyring) != nil {
		t.Fatal("historical signature incorrectly expired")
	}
	if _, e = Advance(next, nil, idleCP, events, stale); e == nil {
		t.Fatal("new stale observation accepted")
	}
	recovered, e := RecoverAdvance(next, nil, idleCP, events, stale)
	if e != nil {
		t.Fatal(e)
	}
	got, _ := Digest(recovered)
	if got != b {
		t.Fatal("recovery refreshed immutable result")
	}
	if VerifyLive(recovered, events, stale) == nil {
		t.Fatal("recovered stale result became live")
	}
	freshCP := signCP(t, key, "key-1", 4, 1, events, stale.Now)
	if _, e = Advance(recovered, nil, freshCP, events, stale); e != nil {
		t.Fatalf("old freshness deadlock: %v", e)
	}
	if _, e = Advance(idle, nil, idleCP, events, stale); e == nil {
		t.Fatal("stale replay accepted live")
	}
}
func TestIdleRotationThenNewKeyReceipt(t *testing.T) {
	s, p, _ := genesisState(t)
	newKey := fixtureKey(2)
	p.Keyring.Keys = append([]Key(nil), p.Keyring.Keys...)
	p.Keyring.Keys[0].Status = "retired"
	p.Keyring.Keys[0].LastSequence = 0
	p.Keyring.Keys = append(p.Keyring.Keys, Key{ID: "key-2", PublicKey: base64.RawURLEncoding.EncodeToString(newKey.Public().(ed25519.PublicKey)), Status: "active", FirstSequence: 1})
	if VerifyHistorical(s, nil, p.Keyring) != nil {
		t.Fatal("retired issuer historical state failed")
	}
	if VerifyLive(s, nil, p) == nil {
		t.Fatal("retired issuer remained live before active-key heartbeat")
	}
	cp := signCP(t, newKey, "key-2", 2, 0, nil, p.Now)
	rotated, e := Advance(s, nil, cp, nil, p)
	if e != nil {
		t.Fatal(e)
	}
	if rotated.Receipt.KeyID != "key-1" || rotated.Checkpoint.KeyID != "key-2" {
		t.Fatal("idle rotation conflated issuer and receipt range")
	}
	events := eventHistory(1)
	r := nextReceipt(t, rotated, events, newKey, "key-2")
	cp = signCP(t, newKey, "key-2", 3, 1, events, p.Now)
	next, e := Advance(rotated, []receipts.Receipt{r}, cp, events, p)
	if e != nil {
		t.Fatal(e)
	}
	if next.Receipt.KeyID != "key-2" {
		t.Fatal("rotation did not advance")
	}
	// A receipt for an old identity cannot rebind that identity to the new key.
	old := rotated.Receipt
	oldPolicy := receipts.Policy{Domain: s.Domain, TenantID: s.TenantID, KeyID: "key-1"}
	newPolicy := oldPolicy
	newPolicy.KeyID = "key-2"
	genesis, _ := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: s.Domain, TenantID: s.TenantID, KeyID: "key-2"}, newKey)
	if _, e = receipts.AdvanceWithPolicies(old, genesis, events, newKey.Public().(ed25519.PublicKey), oldPolicy, newPolicy); e == nil {
		t.Fatal("key-rebinding replay accepted")
	}
}
func TestAuthenticCheckpointAndHistoryNegatives(t *testing.T) {
	s, p, key := genesisState(t)
	events := eventHistory(2)
	r := nextReceipt(t, s, events, key, "key-1")
	good := signCP(t, key, "key-1", 2, 1, events, p.Now)
	cases := map[string]func(*auditproof.Checkpoint){"root": func(c *auditproof.Checkpoint) { c.MerkleRoot = strings.Repeat("f", 64) }, "head": func(c *auditproof.Checkpoint) { c.HeadHash = events[1].HashChain }, "count": func(c *auditproof.Checkpoint) { c.RecordCount = 2 }, "tenant": func(c *auditproof.Checkpoint) { c.TenantID = "other" }, "domain": func(c *auditproof.Checkpoint) { c.Domain = "other" }, "key": func(c *auditproof.Checkpoint) { c.KeyID = "other" }, "rollback": func(c *auditproof.Checkpoint) { c.Sequence = 1 }, "gap": func(c *auditproof.Checkpoint) { c.Sequence = 3 }, "stale": func(c *auditproof.Checkpoint) { c.IssuedAt = p.Now.Add(-2 * time.Minute) }, "future": func(c *auditproof.Checkpoint) { c.IssuedAt = p.Now.Add(time.Minute) }}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cp := good
			mutate(&cp)
			cp, e := auditproof.SignCheckpoint(cp, key)
			if e != nil {
				t.Fatal(e)
			}
			if e = auditproof.VerifyCheckpoint(cp, key.Public().(ed25519.PublicKey)); e != nil {
				t.Fatal("negative not authentically signed")
			}
			if _, e = Advance(s, []receipts.Receipt{r}, cp, events, p); e == nil {
				t.Fatal("signed inconsistent checkpoint accepted")
			}
		})
	}
	next, e := Advance(s, []receipts.Receipt{r}, good, events, p)
	if e != nil {
		t.Fatal(e)
	}
	if VerifyLive(next, nil, p) == nil {
		t.Fatal("truncated history accepted")
	}
	rewritten := eventHistory(2)
	rewritten[0].Actor = "attacker"
	previous := ""
	for i := range rewritten {
		rewritten[i].HashChain = auditproof.ComputeHashV2(s.Domain, previous, rewritten[i].Record().Fields...)
		previous = rewritten[i].HashChain
	}
	if ledger.VerifyEvents(s.TenantID, rewritten) != nil {
		t.Fatal("rewrite fixture not self-consistent")
	}
	if VerifyLive(next, rewritten, p) == nil {
		t.Fatal("self-consistent prefix rewrite accepted")
	}
	cp := good
	cp.IssuedAt = cp.IssuedAt.Add(time.Nanosecond)
	if auditproof.VerifyCheckpoint(cp, key.Public().(ed25519.PublicKey)) != nil {
		t.Fatal("timestamp normalization fixture")
	}
	if _, e = Advance(s, []receipts.Receipt{r}, cp, events, p); e == nil {
		t.Fatal("sub-micro timestamp accepted")
	}
}
func cloneRing(k Keyring) Keyring { k.Keys = append([]Key(nil), k.Keys...); return k }
func TestKeyringContinuityAndMalformedInputs(t *testing.T) {
	s, p, key := genesisState(t)
	for name, mutate := range map[string]func(*Keyring){"replace_public": func(k *Keyring) {
		k.Keys[0].PublicKey = base64.RawURLEncoding.EncodeToString(fixtureKey(2).Public().(ed25519.PublicKey))
	}, "rename": func(k *Keyring) { k.Keys[0].ID = "replacement" }, "range_gap": func(k *Keyring) { k.Keys[0].FirstSequence = 1 }, "missing": func(k *Keyring) { k.Keys = nil }, "revoked_active": func(k *Keyring) { k.Keys[0].Status = "revoked" }} {
		t.Run(name, func(t *testing.T) {
			k := cloneRing(p.Keyring)
			mutate(&k)
			if VerifyHistorical(s, nil, k) == nil {
				t.Fatal("historical key replacement accepted")
			}
		})
	}
	bytesRing, _ := EncodeKeyring(p.Keyring)
	stateBytes, _ := Encode(s)
	for _, b := range [][]byte{append([]byte(" "), bytesRing...), bytes.Replace(bytesRing, []byte(`"format":`), []byte(`"unknown":0,"format":`), 1), bytes.Replace(bytesRing, []byte(`"keys":[`), []byte(`"keys":null,"keys":[`), 1), append([]byte{0xff}, bytesRing...)} {
		if _, e := DecodeKeyring(b); e == nil {
			t.Fatal("noncanonical ring accepted")
		}
	}
	for _, b := range [][]byte{append(stateBytes, '\n'), bytes.Replace(stateBytes, []byte(`"format":`), []byte(`"unknown":0,"format":`), 1), bytes.Replace(stateBytes, []byte(`"domain":`), []byte(`"domain":"evil","domain":`), 1), append([]byte{0xff}, stateBytes...)} {
		if _, e := Decode(b); e == nil {
			t.Fatal("noncanonical state accepted")
		}
	}
	for _, mutate := range []func(*Policy){func(p *Policy) { p.Now = time.Time{} }, func(p *Policy) { p.MaxAge = 0 }, func(p *Policy) { p.MaxFutureSkew = -1 }} {
		bad := p
		mutate(&bad)
		if VerifyLive(s, nil, bad) == nil {
			t.Fatal("missing freshness accepted")
		}
	}
	cp := signCP(t, key, "key-1", 2, 0, nil, p.Now)
	if _, e := Advance(s, make([]receipts.Receipt, 1001), cp, nil, p); e == nil {
		t.Fatal("unbounded receipts accepted")
	}
	changed := s
	changed.Checkpoint.Sequence = math.MaxInt64
	changed.Checkpoint, _ = auditproof.SignCheckpoint(changed.Checkpoint, key)
	changed.CheckpointSHA256, _ = CheckpointDigest(changed.Checkpoint)
	if _, e := Advance(changed, nil, cp, nil, p); e == nil {
		t.Fatal("cycle overflow accepted")
	}
}
func TestHistoricalRetirementRevocationAndMappingPreservation(t *testing.T) {
	s, p, key := genesisState(t)
	events := eventHistory(1)
	r := nextReceipt(t, s, events, key, "key-1")
	s, e := Advance(s, []receipts.Receipt{r}, signCP(t, key, "key-1", 2, 1, events, p.Now), events, p)
	if e != nil {
		t.Fatal(e)
	}
	key2 := fixtureKey(2)
	p.Keyring = cloneRing(p.Keyring)
	p.Keyring.Keys[0].Status = "revoked"
	p.Keyring.Keys[0].LastSequence = 1
	p.Keyring.Keys = append(p.Keyring.Keys, Key{ID: "key-2", PublicKey: base64.RawURLEncoding.EncodeToString(key2.Public().(ed25519.PublicKey)), Status: "active", FirstSequence: 2})
	rotated, e := Advance(s, nil, signCP(t, key2, "key-2", 3, 1, events, p.Now), events, p)
	if e != nil {
		t.Fatal(e)
	}
	if VerifyHistorical(rotated, events, p.Keyring) != nil {
		t.Fatal("finite revoked history rejected")
	}
	bad := cloneRing(p.Keyring)
	bad.Keys[0].Status = "retired"
	if VerifyHistorical(rotated, events, bad) == nil {
		t.Fatal("revocation undo accepted")
	}
	bad = cloneRing(p.Keyring)
	bad.Keys[0].LastSequence = 0
	bad.Keys[1].FirstSequence = 1
	if VerifyHistorical(rotated, events, bad) == nil {
		t.Fatal("finite historical cutoff changed")
	}
	bad = cloneRing(p.Keyring)
	bad.Keys[0].PublicKey = base64.RawURLEncoding.EncodeToString(fixtureKey(3).Public().(ed25519.PublicKey))
	if VerifyHistorical(rotated, events, bad) == nil {
		t.Fatal("old noncurrent key replaced")
	}
	// Authentic old-key receipt cannot authorize a new identity after revocation.
	events = eventHistory(2)
	oldR := nextReceipt(t, rotated, events, key, "key-1")
	if _, e = Advance(rotated, []receipts.Receipt{oldR}, signCP(t, key2, "key-2", 4, 2, events, p.Now), events, p); e == nil {
		t.Fatal("revoked signer appended")
	}
}

func TestConsecutiveIdleRotationAndEmptyRangeRevocation(t *testing.T) {
	s, p, _ := genesisState(t)
	key2 := fixtureKey(2)
	p.Keyring = cloneRing(p.Keyring)
	p.Keyring.Keys[0].Status = "retired"
	p.Keyring.Keys = append(p.Keyring.Keys, Key{ID: "key-2", PublicKey: base64.RawURLEncoding.EncodeToString(key2.Public().(ed25519.PublicKey)), Status: "active", FirstSequence: 1})
	first, e := Advance(s, nil, signCP(t, key2, "key-2", 2, 0, nil, p.Now), nil, p)
	if e != nil {
		t.Fatal(e)
	}
	key3 := fixtureKey(3)
	p.Keyring = cloneRing(p.Keyring)
	p.Keyring.Keys[1].Status = "revoked"
	p.Keyring.Keys[1].LastSequence = 0
	p.Keyring.Keys = append(p.Keyring.Keys, Key{ID: "key-3", PublicKey: base64.RawURLEncoding.EncodeToString(key3.Public().(ed25519.PublicKey)), Status: "active", FirstSequence: 1})
	if VerifyHistorical(first, nil, p.Keyring) != nil {
		t.Fatal("empty-range historical checkpoint issuer rejected")
	}
	if VerifyLive(first, nil, p) == nil {
		t.Fatal("revoked checkpoint issuer remained live")
	}
	second, e := Advance(first, nil, signCP(t, key3, "key-3", 3, 0, nil, p.Now), nil, p)
	if e != nil {
		t.Fatal(e)
	}
	if second.Receipt != s.Receipt || second.Checkpoint.KeyID != "key-3" {
		t.Fatal("second idle rotation changed receipt")
	}
	events := eventHistory(1)
	r := nextReceipt(t, second, events, key3, "key-3")
	if _, e = Advance(second, []receipts.Receipt{r}, signCP(t, key3, "key-3", 4, 1, events, p.Now), events, p); e != nil {
		t.Fatal(e)
	}
}

func TestReceiptBatchRequiresExactContinuityAndCheckpointCoupling(t *testing.T) {
	s, p, key := genesisState(t)
	events := eventHistory(2)
	r1 := nextReceipt(t, s, events, key, "key-1")
	rd, _ := receipts.Digest(r1)
	temporary := s
	temporary.Receipt = receipts.Cursor{Format: receipts.CursorFormat, Domain: s.Domain, TenantID: s.TenantID, KeyID: "key-1", Sequence: 1, ReceiptSHA256: rd, HeadHash: events[0].HashChain}
	r2 := nextReceipt(t, temporary, events, key, "key-1")
	cp := signCP(t, key, "key-1", 2, 2, events, p.Now)
	if _, e := Advance(s, []receipts.Receipt{r1, r2}, cp, events, p); e != nil {
		t.Fatal(e)
	}
	for _, rs := range [][]receipts.Receipt{nil, {r1}, {r2}, {r1, r1}, {r2, r1}} {
		if _, e := Advance(s, rs, cp, events, p); e == nil {
			t.Fatal("incomplete/duplicate/reordered receipt batch accepted")
		}
	}
	bad := r2.Payload
	bad.PreviousReceiptSHA256 = strings.Repeat("f", 64)
	badR, _ := receipts.Sign(bad, key)
	if _, e := Advance(s, []receipts.Receipt{r1, badR}, cp, events, p); e == nil {
		t.Fatal("authentic broken receipt predecessor accepted")
	}
	bad = r2.Payload
	bad.EventID = "different-event"
	badR, _ = receipts.Sign(bad, key)
	if _, e := Advance(s, []receipts.Receipt{r1, badR}, cp, events, p); e == nil {
		t.Fatal("authentic wrong event identity accepted")
	}
}
func TestStateEnvelopeCouplingAndPolicyBounds(t *testing.T) {
	s, p, key := genesisState(t)
	for name, change := range map[string]func(*State){"receipt_fingerprint": func(s *State) { s.ReceiptKeySHA256 = strings.Repeat("f", 64) }, "checkpoint_fingerprint": func(s *State) { s.CheckpointKeySHA256 = strings.Repeat("f", 64) }, "keyring_digest": func(s *State) { s.KeyringSHA256 = strings.Repeat("f", 64) }, "checkpoint_digest": func(s *State) { s.CheckpointSHA256 = strings.Repeat("f", 64) }, "receipt_key": func(s *State) { s.Receipt.KeyID = "unknown" }, "count": func(s *State) { s.Receipt.Sequence = 1 }, "receipt_hash": func(s *State) { s.Receipt.ReceiptSHA256 = "bad" }, "receipt_context": func(s *State) { s.Receipt.TenantID = "other" }} {
		t.Run(name, func(t *testing.T) {
			bad := s
			change(&bad)
			if VerifyLive(bad, nil, p) == nil {
				t.Fatal("state mutation accepted")
			}
		})
	}
	bad := s
	bad.Checkpoint.Signature = base64.RawURLEncoding.EncodeToString(make([]byte, 64))
	bad.CheckpointSHA256, _ = CheckpointDigest(bad.Checkpoint)
	if VerifyLive(bad, nil, p) == nil {
		t.Fatal("invalid signature accepted")
	}
	ring := cloneRing(p.Keyring)
	ring.Keys[0].ID = strings.Repeat("x", 129)
	if _, e := EncodeKeyring(ring); e == nil {
		t.Fatal("oversized identifier accepted")
	}
	ring = cloneRing(p.Keyring)
	ring.Keys[0].Status = "retired"
	ring.Keys[0].LastSequence = 0
	ring.Keys = append(ring.Keys, Key{ID: "second", PublicKey: ring.Keys[0].PublicKey, Status: "active", FirstSequence: 1})
	if _, e := EncodeKeyring(ring); e == nil {
		t.Fatal("duplicate fingerprint accepted")
	}
	if _, e := DecodeKeyring(bytes.Repeat([]byte{'x'}, 65537)); e == nil {
		t.Fatal("oversized ring accepted")
	}
	if _, e := Decode(bytes.Repeat([]byte{'x'}, 32769)); e == nil {
		t.Fatal("oversized state accepted")
	}
	// With a replaced valid signature and digest, inconsistent bootstrap roots
	// remain independently rejected; a pin is mandatory even for authentic genesis.
	r, _ := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: s.Domain, TenantID: s.TenantID, KeyID: "key-1"}, key)
	pin, _ := receipts.Digest(r)
	for _, wrongPin := range []string{"", strings.Repeat("0", 64)} {
		if _, e := Bootstrap(r, s.Checkpoint, nil, p, wrongPin); e == nil {
			t.Fatal("untrusted genesis accepted")
		}
	}
	cp := s.Checkpoint
	cp.MerkleRoot = strings.Repeat("f", 64)
	cp, _ = auditproof.SignCheckpoint(cp, key)
	if _, e := Bootstrap(r, cp, nil, p, pin); e == nil {
		t.Fatal("authentic invalid genesis root accepted")
	}
}

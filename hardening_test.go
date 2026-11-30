package auditproof

import (
	"crypto/ed25519"
	"strings"
	"testing"
	"time"
)

func checkpointFixture(t *testing.T) ([]ChainRecord, Checkpoint, ed25519.PublicKey, ed25519.PrivateKey, CheckpointPolicy) {
	t.Helper()
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	records := buildTestV2Chain("ledger", [][]string{{"id-1", "tenant-a", "100"}, {"id-2", "tenant-a", "200"}})
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	cp, err := SignCheckpoint(Checkpoint{Domain: "ledger", TenantID: "tenant-a", Sequence: 7, HeadHash: records[1].HashChain, MerkleRoot: CalculateMerkleRoot([]string{records[0].HashChain, records[1].HashChain}), RecordCount: 2, IssuedAt: now.Add(-time.Minute), KeyID: "key-a"}, priv)
	if err != nil {
		t.Fatal(err)
	}
	return records, cp, pub, priv, CheckpointPolicy{Domain: "ledger", TenantID: "tenant-a", KeyID: "key-a", MinSequence: 7, MaxAge: time.Hour, MaxFutureSkew: time.Second, Now: now}
}

func TestCheckpointRejectsSignedInconsistentCommitment(t *testing.T) {
	records, cp, pub, priv, policy := checkpointFixture(t)
	for _, tc := range []struct {
		name   string
		change func(*Checkpoint)
	}{
		{"wrong_domain", func(cp *Checkpoint) { cp.Domain = "another-ledger" }},
		{"wrong_tenant", func(cp *Checkpoint) { cp.TenantID = "tenant-b" }},
		{"wrong_key_id", func(cp *Checkpoint) { cp.KeyID = "key-b" }},
		{"wrong_root", func(cp *Checkpoint) { cp.MerkleRoot = strings.Repeat("f", 64) }},
		{"rollback_sequence", func(cp *Checkpoint) { cp.Sequence = 6 }},
		{"stale", func(cp *Checkpoint) { cp.IssuedAt = policy.Now.Add(-2 * time.Hour) }},
		{"future", func(cp *Checkpoint) { cp.IssuedAt = policy.Now.Add(time.Minute) }},
		{"zero_time", func(cp *Checkpoint) { cp.IssuedAt = time.Time{} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := cp
			tc.change(&changed)
			changed, err := SignCheckpoint(changed, priv)
			if err != nil {
				t.Fatal(err)
			}
			got := VerifyChainWithCheckpointPolicy("ledger", records, changed, pub, nil, policy)
			if got.Valid {
				t.Fatal("accepted inconsistent signed checkpoint")
			}
		})
	}
	if got := VerifyChainWithCheckpointPolicy("ledger", records, cp, pub, nil, policy); !got.Valid {
		t.Fatal(got.ErrorMessage)
	}
}

func TestCheckpointRootBindsOnlyItsCommittedPrefix(t *testing.T) {
	records, cp, pub, priv, policy := checkpointFixture(t)
	cp.RecordCount = 1
	cp.HeadHash = records[0].HashChain
	cp.MerkleRoot = CalculateMerkleRoot([]string{records[0].HashChain})
	cp, err := SignCheckpoint(cp, priv)
	if err != nil {
		t.Fatal(err)
	}
	if got := VerifyChainWithCheckpointPolicy("ledger", records, cp, pub, nil, policy); !got.Valid {
		t.Fatal(got.ErrorMessage)
	}
	cp.MerkleRoot = CalculateMerkleRoot([]string{records[0].HashChain, records[1].HashChain})
	cp, err = SignCheckpoint(cp, priv)
	if err != nil {
		t.Fatal(err)
	}
	if got := VerifyChainWithCheckpointPolicy("ledger", records, cp, pub, nil, policy); got.Valid {
		t.Fatal("accepted full-tree root for shorter checkpoint prefix")
	}
}

func TestCheckpointEmptyPrefixRequiresEmptyRoot(t *testing.T) {
	records, cp, pub, priv, _ := checkpointFixture(t)
	cp.RecordCount = 0
	cp.HeadHash = ""
	cp.MerkleRoot = CalculateMerkleRoot(nil)
	cp, err := SignCheckpoint(cp, priv)
	if err != nil {
		t.Fatal(err)
	}
	if got := VerifyChainWithCheckpoint("ledger", records, cp, pub, nil); !got.Valid {
		t.Fatal(got.ErrorMessage)
	}
	cp.MerkleRoot = strings.Repeat("f", 64)
	cp, err = SignCheckpoint(cp, priv)
	if err != nil {
		t.Fatal(err)
	}
	if got := VerifyChainWithCheckpoint("ledger", records, cp, pub, nil); got.Valid {
		t.Fatal("accepted nonempty root for empty prefix")
	}
}

func TestCheckpointPolicyFailsClosed(t *testing.T) {
	_, cp, pub, _, policy := checkpointFixture(t)
	for _, change := range []func(*CheckpointPolicy){func(p *CheckpointPolicy) { p.Domain = "" }, func(p *CheckpointPolicy) { p.TenantID = "" }, func(p *CheckpointPolicy) { p.KeyID = "" }, func(p *CheckpointPolicy) { p.MinSequence = -1 }, func(p *CheckpointPolicy) { p.MaxAge = 0 }, func(p *CheckpointPolicy) { p.MaxFutureSkew = -1 }, func(p *CheckpointPolicy) { p.Now = time.Time{} }} {
		p := policy
		change(&p)
		if VerifyCheckpointWithPolicy(cp, pub, p) == nil {
			t.Fatal("accepted incomplete trust policy")
		}
	}
	if VerifyCheckpointWithPolicy(cp, make([]byte, ed25519.PublicKeySize), policy) == nil {
		t.Fatal("accepted untrusted key")
	}
}

func TestEpochRejectsInvalidCalendarAndContext(t *testing.T) {
	base := EpochInput{TenantID: "tenant-a", Year: 2026, Month: 11, MerkleRoot: CalculateMerkleRoot(nil)}
	for _, change := range []func(*EpochInput){func(in *EpochInput) { in.Month = 0 }, func(in *EpochInput) { in.Month = 13 }, func(in *EpochInput) { in.Year = 0 }, func(in *EpochInput) { in.Year = 10000 }, func(in *EpochInput) { in.TenantID = "" }, func(in *EpochInput) { in.RecordCount = -1 }} {
		in := base
		change(&in)
		if ok, _ := VerifyEpoch(in, ComputeEpochHash(in), nil); ok {
			t.Fatalf("accepted invalid epoch %+v", in)
		}
	}
}

func TestProofAtBindsPathToPosition(t *testing.T) {
	for n := 1; n <= 65; n++ {
		leaves := make([]string, n)
		for i := range leaves {
			leaves[i] = string(rune(i + 32))
		}
		root := CalculateMerkleRoot(leaves)
		for i := range leaves {
			proof, err := GenerateInclusionProof(leaves, i)
			if err != nil {
				t.Fatal(err)
			}
			if !VerifyInclusionProofAt(leaves[i], root, proof, i, n) {
				t.Fatalf("n=%d index=%d valid proof rejected", n, i)
			}
			if VerifyInclusionProofAt(leaves[i], root, proof, -1, n) || VerifyInclusionProofAt(leaves[i], root, proof, n, n) {
				t.Fatal("accepted out-of-range position")
			}
			if n > 1 && VerifyInclusionProofAt(leaves[i], root, proof, (i+1)%n, n) {
				t.Fatalf("n=%d index=%d wrong position accepted", n, i)
			}
			if VerifyInclusionProofAt(leaves[i], root, append(proof, ProofStep{Hash: root}), i, n) {
				t.Fatal("accepted excess proof step")
			}
		}
	}
}

func TestAdvisoryLockTupleDoesNotAliasDelimiters(t *testing.T) {
	if AdvisoryLockKey("a:b", "c") == AdvisoryLockKey("a", "b:c") {
		t.Fatal("scope/tenant delimiter alias")
	}
}

func TestSchemaQualifiedGuardAndBodyEscaping(t *testing.T) {
	appendOnly := PostgresAppendOnlyTriggerSQL("public.events", "public.guard")
	if !strings.Contains(appendOnly, `ON "public"."events"`) || !strings.Contains(appendOnly, `FUNCTION "public"."guard"()`) {
		t.Fatal("schema qualification lost")
	}
	if !strings.Contains(appendOnly, "BEFORE TRUNCATE") || !strings.Contains(appendOnly, "FOR EACH STATEMENT") {
		t.Fatal("truncate guard missing")
	}
	freeze := PostgresSettledFreezeTriggerSQL("events", `settled$$';SELECT 1;--\column`, "freeze")
	if strings.Contains(freeze, "AS $$") || !strings.Contains(freeze, "AS E'") || !strings.Contains(freeze, "$$'';SELECT 1;--\\\\column") {
		t.Fatal("column can escape function body literal")
	}
}

func FuzzMalformedCheckpointSignature(f *testing.F) {
	priv := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	pub := priv.Public().(ed25519.PublicKey)
	f.Add("")
	f.Add("AAAA")
	f.Add(strings.Repeat("A", 86))
	f.Add("v2:bad")
	f.Fuzz(func(t *testing.T, signature string) {
		cp := Checkpoint{Signature: signature}
		_ = VerifyCheckpoint(cp, pub)
	})
}

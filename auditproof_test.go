package auditproof

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

type goldenVectorSuite struct {
	Version                 string                   `json:"version"`
	EmptyMerkleRoot         string                   `json:"empty_merkle_root"`
	DelimiterCollisionCases []delimiterCollisionCase `json:"delimiter_collision_cases"`
	TimestampRoundTripCases []timestampRoundTripCase `json:"timestamp_roundtrip_cases"`
	ChainTransitionCases    []chainTransitionCase    `json:"chain_transition_cases"`
	RFC6962OddLeafCases     []rfc6962OddLeafCase     `json:"rfc6962_odd_leaf_cases"`
}

type delimiterCollisionCase struct {
	Name        string   `json:"name"`
	DomainSep   string   `json:"domain_sep"`
	PrevHash    string   `json:"prev_hash"`
	FieldsA     []string `json:"fields_a"`
	FieldsB     []string `json:"fields_b"`
	ExpectEqual bool     `json:"expect_equal"`
}

type timestampRoundTripCase struct {
	Name              string `json:"name"`
	RawRFC3339A       string `json:"raw_rfc3339_a"`
	RawRFC3339B       string `json:"raw_rfc3339_b"`
	ExpectedFormatted string `json:"expected_formatted"`
	ExpectEqual       bool   `json:"expect_equal"`
}

type chainTransitionCase struct {
	Name                 string   `json:"name"`
	Sequence             []string `json:"sequence"`
	ExpectValid          bool     `json:"expect_valid"`
	ExpectDowngradeError bool     `json:"expect_downgrade_error"`
}

type rfc6962OddLeafCase struct {
	Name            string   `json:"name"`
	LeavesA         []string `json:"leaves_a"`
	LeavesB         []string `json:"leaves_b"`
	ExpectCollision bool     `json:"expect_collision"`
}

func loadGoldenVectors(t *testing.T) goldenVectorSuite {
	t.Helper()
	raw, err := os.ReadFile("testdata/v2_golden_vectors.json")
	if err != nil {
		t.Fatalf("failed to read golden vectors: %v", err)
	}
	var suite goldenVectorSuite
	if err := json.Unmarshal(raw, &suite); err != nil {
		t.Fatalf("failed to parse golden vectors: %v", err)
	}
	return suite
}

func legacyV1TestHash(prevHash string, rec ChainRecord) string {
	payload := prevHash + "|" + rec.ID + "|" + strings.Join(rec.Fields, "|")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func buildTestV2Chain(domainSep string, rows [][]string) []ChainRecord {
	records := make([]ChainRecord, len(rows))
	prev := GenesisHash
	for i, fields := range rows {
		id := fields[0]
		h := ComputeHashV2(domainSep, prev, fields...)
		records[i] = ChainRecord{
			ID:        id,
			HashChain: h,
			Fields:    fields,
		}
		prev = h
	}
	return records
}

func TestGoldenVectors(t *testing.T) {
	suite := loadGoldenVectors(t)
	if suite.Version != HashVersionV2 {
		t.Fatalf("unexpected golden vector version %q", suite.Version)
	}

	if got := CalculateMerkleRoot(nil); got != suite.EmptyMerkleRoot {
		t.Fatalf("empty merkle root = %q, want %q", got, suite.EmptyMerkleRoot)
	}

	for _, tc := range suite.DelimiterCollisionCases {
		t.Run("delimiter/"+tc.Name, func(t *testing.T) {
			ha := ComputeHashV2(tc.DomainSep, tc.PrevHash, tc.FieldsA...)
			hb := ComputeHashV2(tc.DomainSep, tc.PrevHash, tc.FieldsB...)
			if (ha == hb) != tc.ExpectEqual {
				t.Fatalf("hash equality = %v, want %v (a=%s b=%s)", ha == hb, tc.ExpectEqual, ha, hb)
			}
		})
	}

	for _, tc := range suite.TimestampRoundTripCases {
		t.Run("timestamp/"+tc.Name, func(t *testing.T) {
			ta, err := time.Parse(time.RFC3339Nano, tc.RawRFC3339A)
			if err != nil {
				t.Fatalf("parse raw_rfc3339_a: %v", err)
			}
			tb, err := time.Parse(time.RFC3339Nano, tc.RawRFC3339B)
			if err != nil {
				t.Fatalf("parse raw_rfc3339_b: %v", err)
			}
			fa := FormatTimestampUTC(ta)
			fb := FormatTimestampUTC(tb)
			if fa != tc.ExpectedFormatted || fb != tc.ExpectedFormatted {
				t.Fatalf("formatted timestamps (%q, %q), want %q", fa, fb, tc.ExpectedFormatted)
			}
			ha := ComputeHashV2("ts-test", GenesisHash, fa)
			hb := ComputeHashV2("ts-test", GenesisHash, fb)
			if (ha == hb) != tc.ExpectEqual {
				t.Fatalf("timestamp hash equality = %v, want %v", ha == hb, tc.ExpectEqual)
			}
		})
	}

	for _, tc := range suite.ChainTransitionCases {
		t.Run("transition/"+tc.Name, func(t *testing.T) {
			domain := "transition-test"
			records := make([]ChainRecord, len(tc.Sequence))
			prev := GenesisHash
			for i, ver := range tc.Sequence {
				rec := ChainRecord{
					ID:     "rec-" + string(rune('a'+i)),
					Fields: []string{"tenant-1", "1000"},
				}
				if ver == "v2" {
					rec.HashChain = ComputeHashV2(domain, prev, rec.Fields...)
				} else {
					rec.HashChain = legacyV1TestHash(prev, rec)
				}
				records[i] = rec
				prev = rec.HashChain
			}

			res := VerifyChain(domain, records, legacyV1TestHash)
			if res.Valid != tc.ExpectValid {
				t.Fatalf("VerifyChain Valid = %v, want %v (err=%q)", res.Valid, tc.ExpectValid, res.ErrorMessage)
			}
			hasDowngrade := strings.Contains(res.ErrorMessage, "DOWNGRADE_DETECTED")
			if hasDowngrade != tc.ExpectDowngradeError {
				t.Fatalf("downgrade error = %v, want %v (err=%q)", hasDowngrade, tc.ExpectDowngradeError, res.ErrorMessage)
			}
		})
	}

	for _, tc := range suite.RFC6962OddLeafCases {
		t.Run("rfc6962/"+tc.Name, func(t *testing.T) {
			ra := CalculateMerkleRoot(tc.LeavesA)
			rb := CalculateMerkleRoot(tc.LeavesB)
			if (ra == rb) != tc.ExpectCollision {
				t.Fatalf("collision = %v, want %v (ra=%s rb=%s)", ra == rb, tc.ExpectCollision, ra, rb)
			}
		})
	}
}

func TestNormalizeAndFormatTimestampUTC(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+30*60)
	tNano := time.Date(2026, 11, 24, 17, 37, 39, 123456789, ist)
	norm := NormalizeTimestampUTC(tNano)
	if norm.Location() != time.UTC {
		t.Fatalf("expected UTC location, got %v", norm.Location())
	}
	if norm.Nanosecond() != 123456000 {
		t.Fatalf("expected microsecond truncation 123456000, got %d", norm.Nanosecond())
	}

	formatted := FormatTimestampUTC(tNano)
	parsed, err := time.Parse(time.RFC3339Nano, formatted)
	if err != nil {
		t.Fatalf("failed to parse formatted UTC timestamp: %v", err)
	}
	if !NormalizeTimestampUTC(parsed).Equal(norm) {
		t.Fatalf("round-trip mismatch: %v vs %v", parsed, norm)
	}

	h1 := ComputeHashV2("ledger", GenesisHash, FormatTimestampUTC(tNano))
	h2 := ComputeHashV2("ledger", GenesisHash, FormatTimestampUTC(parsed))
	if h1 != h2 {
		t.Fatalf("round-trip hash mismatch: %s != %s", h1, h2)
	}
	if !IsV2Hash(h1) {
		t.Fatalf("expected v2 prefix on %q", h1)
	}
}

func TestComputeHashV2DelimiterAndDomainSeparation(t *testing.T) {
	if ComputeHashV2("dom", "prev", "a|b", "c") == ComputeHashV2("dom", "prev", "a", "b|c") {
		t.Fatal("delimiter injection must not collide")
	}
	if ComputeHashV2("dom-1", "prev", "x") == ComputeHashV2("dom-2", "prev", "x") {
		t.Fatal("domain separation must produce distinct hashes")
	}
	if ComputeHashV2("dom", "prev-1", "x") == ComputeHashV2("dom", "prev-2", "x") {
		t.Fatal("previous hash must affect v2 digest")
	}
}

func TestVerifyChainTamperDetection(t *testing.T) {
	domain := "finance-ledger-v2"
	rows := [][]string{
		{"id-1", "inst-1", "10000", "CREDIT"},
		{"id-2", "inst-1", "5000", "DEBIT"},
		{"id-3", "inst-1", "2500", "CREDIT"},
		{"id-4", "inst-1", "1000", "DEBIT"},
	}

	validChain := buildTestV2Chain(domain, rows)
	res := VerifyChain(domain, validChain, nil)
	if !res.Valid || res.VerifiedCount != 4 || res.TotalEntries != 4 {
		t.Fatalf("expected valid 4-entry chain, got %+v", res)
	}

	t.Run("field_mutation", func(t *testing.T) {
		tampered := append([]ChainRecord(nil), validChain...)
		tampered[1].Fields = []string{"id-2", "inst-1", "99999", "DEBIT"}
		got := VerifyChain(domain, tampered, nil)
		if got.Valid || got.BrokenIndex != 1 || got.BrokenEntryID != "id-2" {
			t.Fatalf("expected break at index 1, got %+v", got)
		}
	})

	t.Run("pk_id_swap", func(t *testing.T) {
		tampered := append([]ChainRecord(nil), validChain...)
		tampered[2].ID = "id-999"
		tampered[2].Fields = []string{"id-999", "inst-1", "2500", "CREDIT"}
		got := VerifyChain(domain, tampered, nil)
		if got.Valid || got.BrokenIndex != 2 || got.BrokenEntryID != "id-999" {
			t.Fatalf("expected break at index 2 on PK swap, got %+v", got)
		}
	})

	t.Run("deleted_middle_row", func(t *testing.T) {
		deleted := []ChainRecord{validChain[0], validChain[2], validChain[3]}
		got := VerifyChain(domain, deleted, nil)
		if got.Valid || got.BrokenIndex != 1 || got.BrokenEntryID != "id-3" {
			t.Fatalf("expected break at index 1 after middle deletion, got %+v", got)
		}
	})

	t.Run("inserted_row", func(t *testing.T) {
		inserted := []ChainRecord{
			validChain[0],
			{ID: "id-rogue", HashChain: ComputeHashV2(domain, validChain[0].HashChain, "id-rogue", "inst-1", "1", "CREDIT"), Fields: []string{"id-rogue", "inst-1", "1", "CREDIT"}},
			validChain[1],
			validChain[2],
			validChain[3],
		}
		got := VerifyChain(domain, inserted, nil)
		if got.Valid || got.BrokenIndex != 2 || got.BrokenEntryID != "id-2" {
			t.Fatalf("expected break at index 2 after rogue insertion, got %+v", got)
		}
	})

	t.Run("missing_legacy_verifier", func(t *testing.T) {
		v1Only := []ChainRecord{{ID: "legacy-1", HashChain: "abcdef", Fields: []string{"x"}}}
		got := VerifyChain(domain, v1Only, nil)
		if got.Valid || !strings.Contains(got.ErrorMessage, "LEGACY_V1_VERIFIER_MISSING") {
			t.Fatalf("expected LEGACY_V1_VERIFIER_MISSING, got %+v", got)
		}
	})

	t.Run("v2_to_v1_downgrade_rejected", func(t *testing.T) {
		downgraded := []ChainRecord{
			validChain[0],
			{ID: "id-downgrade", Fields: []string{"id-downgrade", "inst-1", "100", "DEBIT"}},
		}
		downgraded[1].HashChain = legacyV1TestHash(validChain[0].HashChain, downgraded[1])
		got := VerifyChain(domain, downgraded, legacyV1TestHash)
		if got.Valid || got.BrokenIndex != 1 || !strings.Contains(got.ErrorMessage, "DOWNGRADE_DETECTED") {
			t.Fatalf("expected DOWNGRADE_DETECTED at index 1, got %+v", got)
		}
	})
}

func TestRFC6962MerkleTreeAndInclusionProofs(t *testing.T) {
	// Leaf vs internal node domain separation
	leafA := HashLeaf([]byte("A"))
	leafB := HashLeaf([]byte("B"))
	nodeAB, err := HashNode(leafA, leafB)
	if err != nil {
		t.Fatalf("HashNode failed: %v", err)
	}
	leftBytes, _ := hex.DecodeString(leafA)
	rightBytes, _ := hex.DecodeString(leafB)
	if HashLeaf(append(leftBytes, rightBytes...)) == nodeAB {
		t.Fatal("leaf and internal node hashes must be domain-separated")
	}

	// Odd-leaf non-collision: [A,B,C] != [A,B,C,C]
	if CalculateMerkleRoot([]string{"A", "B", "C"}) == CalculateMerkleRoot([]string{"A", "B", "C", "C"}) {
		t.Fatal("RFC 6962 tree must not duplicate trailing odd leaf")
	}

	// Inclusion proofs across all tree sizes 1..9 and every leaf index
	for n := 1; n <= 9; n++ {
		leaves := make([]string, n)
		for i := 0; i < n; i++ {
			if i%2 == 0 {
				leaves[i] = ComputeHashV2("merkle-test", GenesisHash, "leaf", string(rune('0'+i)))
			} else {
				sum := sha256.Sum256([]byte{byte(i)})
				leaves[i] = hex.EncodeToString(sum[:])
			}
		}

		root := CalculateMerkleRoot(leaves)
		for idx := 0; idx < n; idx++ {
			proof, err := GenerateInclusionProof(leaves, idx)
			if err != nil {
				t.Fatalf("n=%d idx=%d GenerateInclusionProof error: %v", n, idx, err)
			}
			if !VerifyInclusionProof(leaves[idx], root, proof) {
				t.Fatalf("n=%d idx=%d VerifyInclusionProof returned false", n, idx)
			}
			if VerifyInclusionProof(leaves[idx]+"tampered", root, proof) {
				t.Fatalf("n=%d idx=%d VerifyInclusionProof accepted tampered leaf", n, idx)
			}
			if VerifyInclusionProof(leaves[idx], strings.Repeat("0", 64), proof) {
				t.Fatalf("n=%d idx=%d VerifyInclusionProof accepted tampered root", n, idx)
			}
			if len(proof) > 0 {
				badProof := append([]ProofStep(nil), proof...)
				badProof[0].Hash = strings.Repeat("f", 64)
				if VerifyInclusionProof(leaves[idx], root, badProof) {
					t.Fatalf("n=%d idx=%d VerifyInclusionProof accepted tampered proof step", n, idx)
				}
			}
		}
	}

	if _, err := GenerateInclusionProof([]string{"A"}, -1); err == nil {
		t.Fatal("expected error for negative targetIndex")
	}
	if _, err := GenerateInclusionProof([]string{"A"}, 1); err == nil {
		t.Fatal("expected error for out-of-range targetIndex")
	}
	if _, err := HashNode("badhex", leafB); err == nil {
		t.Fatal("expected error for invalid left hex")
	}
	if _, err := HashNode(leafA, "abcd"); err == nil {
		t.Fatal("expected error for wrong-length right hex")
	}
}

func TestEpochComputationAndVerification(t *testing.T) {
	entries := []string{"v2:e1", "v2:e2", "v2:e3"}
	root := CalculateMerkleRoot(entries)

	in := EpochInput{
		TenantID:          "inst-123",
		Year:              2026,
		Month:             11,
		PreviousEpochHash: "v2:prev-epoch",
		MerkleRoot:        root,
		RecordCount:       len(entries),
	}
	epochHash := ComputeEpochHash(in)
	if !IsV2Hash(epochHash) {
		t.Fatalf("expected v2 epoch hash, got %q", epochHash)
	}

	ok, msg := VerifyEpoch(in, epochHash, entries)
	if !ok || msg != "INTEGRITY_VERIFIED" {
		t.Fatalf("VerifyEpoch = (%v, %q), want (true, INTEGRITY_VERIFIED)", ok, msg)
	}

	if ok, msg := VerifyEpoch(in, epochHash, entries[:2]); ok || !strings.Contains(msg, "RECORD_COUNT_MISMATCH") {
		t.Fatalf("expected RECORD_COUNT_MISMATCH, got (%v, %q)", ok, msg)
	}

	tamperedEntries := []string{"v2:e1", "v2:TAMPERED", "v2:e3"}
	if ok, msg := VerifyEpoch(in, epochHash, tamperedEntries); ok || !strings.Contains(msg, "MERKLE_ROOT_MISMATCH") {
		t.Fatalf("expected MERKLE_ROOT_MISMATCH, got (%v, %q)", ok, msg)
	}

	wrongPrev := in
	wrongPrev.PreviousEpochHash = "v2:wrong-prev"
	if ok, msg := VerifyEpoch(wrongPrev, epochHash, entries); ok || !strings.Contains(msg, "EPOCH_HASH_MISMATCH") {
		t.Fatalf("expected EPOCH_HASH_MISMATCH, got (%v, %q)", ok, msg)
	}
}

func TestCheckpointSignAndVerifyChainWithCheckpoint(t *testing.T) {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair error: %v", err)
	}

	domain := "finance-ledger-v2"
	rows := [][]string{
		{"id-1", "inst-1", "100", "CREDIT"},
		{"id-2", "inst-1", "200", "CREDIT"},
		{"id-3", "inst-1", "50", "DEBIT"},
	}
	records := buildTestV2Chain(domain, rows)
	hashes := []string{records[0].HashChain, records[1].HashChain, records[2].HashChain}

	cp, err := SignCheckpoint(Checkpoint{
		Domain:      domain,
		TenantID:    "inst-1",
		Sequence:    1,
		HeadHash:    records[2].HashChain,
		MerkleRoot:  CalculateMerkleRoot(hashes),
		RecordCount: 3,
		IssuedAt:    time.Date(2026, 11, 24, 12, 7, 35, 987654321, time.UTC),
		KeyID:       "ed25519-key-1",
	}, priv)
	if err != nil {
		t.Fatalf("SignCheckpoint error: %v", err)
	}

	if err := VerifyCheckpoint(cp, pub); err != nil {
		t.Fatalf("VerifyCheckpoint failed: %v", err)
	}

	// Tampered checkpoint payload fails signature verification
	tamperedCP := cp
	tamperedCP.RecordCount = 2
	if err := VerifyCheckpoint(tamperedCP, pub); err == nil {
		t.Fatal("expected VerifyCheckpoint to reject tampered RecordCount")
	}

	tamperedSig := cp
	tamperedSig.Signature = "AAAA" + cp.Signature[4:]
	if err := VerifyCheckpoint(tamperedSig, pub); err == nil {
		t.Fatal("expected VerifyCheckpoint to reject tampered Signature")
	}

	// Valid exact-length chain passes
	res := VerifyChainWithCheckpoint(domain, records, cp, pub, nil)
	if !res.Valid || res.VerifiedCount != 3 {
		t.Fatalf("expected valid chain with checkpoint, got %+v", res)
	}

	// Extended chain (new record appended after checkpoint) still passes
	extended := append(append([]ChainRecord(nil), records...), ChainRecord{
		ID:        "id-4",
		HashChain: ComputeHashV2(domain, records[2].HashChain, "id-4", "inst-1", "25", "CREDIT"),
		Fields:    []string{"id-4", "inst-1", "25", "CREDIT"},
	})
	if res := VerifyChainWithCheckpoint(domain, extended, cp, pub, nil); !res.Valid || res.VerifiedCount != 4 {
		t.Fatalf("expected valid extended chain with checkpoint, got %+v", res)
	}

	// Tail deletion detected (2 records vs checkpoint RecordCount=3)
	tailDeleted := VerifyChainWithCheckpoint(domain, records[:2], cp, pub, nil)
	if tailDeleted.Valid || !strings.Contains(tailDeleted.ErrorMessage, "TAIL_DELETION_DETECTED") {
		t.Fatalf("expected TAIL_DELETION_DETECTED, got %+v", tailDeleted)
	}

	// Full wipe detected (0 records vs checkpoint RecordCount=3)
	fullWipe := VerifyChainWithCheckpoint(domain, nil, cp, pub, nil)
	if fullWipe.Valid || !strings.Contains(fullWipe.ErrorMessage, "TAIL_DELETION_DETECTED") {
		t.Fatalf("expected TAIL_DELETION_DETECTED on full wipe, got %+v", fullWipe)
	}

	// Rebuilt fork with different HeadHash at checkpoint index fails
	forkRows := [][]string{
		{"id-1", "inst-1", "100", "CREDIT"},
		{"id-2", "inst-1", "200", "CREDIT"},
		{"id-3", "inst-1", "999", "DEBIT"},
	}
	forkChain := buildTestV2Chain(domain, forkRows)
	forkRes := VerifyChainWithCheckpoint(domain, forkChain, cp, pub, nil)
	if forkRes.Valid || !strings.Contains(forkRes.ErrorMessage, "CHECKPOINT_HEAD_MISMATCH") {
		t.Fatalf("expected CHECKPOINT_HEAD_MISMATCH on forked chain, got %+v", forkRes)
	}
}

func TestSQLGuards(t *testing.T) {
	k1 := AdvisoryLockKey("finance_ledger", "tenant-a")
	k2 := AdvisoryLockKey("finance_ledger", "tenant-b")
	k3 := AdvisoryLockKey("security_audit", "tenant-a")

	if k1 < 0 || k2 < 0 || k3 < 0 {
		t.Fatalf("advisory lock keys must be non-negative: %d, %d, %d", k1, k2, k3)
	}
	if k1 != AdvisoryLockKey("finance_ledger", "tenant-a") {
		t.Fatal("AdvisoryLockKey must be deterministic")
	}
	if k1 == k2 || k1 == k3 {
		t.Fatal("AdvisoryLockKey should distinguish tenants and scopes")
	}

	appendSQL := PostgresAppendOnlyTriggerSQL("finance_ledgers", "prevent_finance_ledger_mutation")
	for _, want := range []string{
		`CREATE OR REPLACE FUNCTION "prevent_finance_ledger_mutation"()`,
		`BEFORE UPDATE OR DELETE ON "finance_ledgers"`,
		`RAISE EXCEPTION`,
	} {
		if !strings.Contains(appendSQL, want) {
			t.Fatalf("append-only SQL missing %q:\n%s", want, appendSQL)
		}
	}

	freezeSQL := PostgresSettledFreezeTriggerSQL("settlements", "is_settled", "freeze_settled_row")
	for _, want := range []string{
		`CREATE OR REPLACE FUNCTION "freeze_settled_row"()`,
		`OLD."is_settled" IS TRUE`,
		`BEFORE UPDATE OR DELETE ON "settlements"`,
		`RAISE EXCEPTION`,
	} {
		if !strings.Contains(freezeSQL, want) {
			t.Fatalf("settled-freeze SQL missing %q:\n%s", want, freezeSQL)
		}
	}
}

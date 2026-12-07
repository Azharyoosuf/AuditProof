package vault

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

func TestArtifactCanonicalTenantAndMutationBoundaries(t *testing.T) {
	for _, tc := range []struct{ kind, path, identity string }{
		{"receipt", "../receipts/testdata/genesis.json", "00000000000000000000"},
		{"state", "../truststate/testdata/state1.json", "00000000000000000001"},
		{"keyring", "../truststate/testdata/keyring.json", ""},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			b, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			expected := bodySHA(b)
			a, err := Prepare(tc.kind, "tenant-a", b, expected)
			if err != nil {
				t.Fatal(err)
			}
			id := tc.identity
			if id == "" {
				id = expected
			}
			if a.Identity != id {
				t.Fatal("incorrect stable identity")
			}
			key, err := ObjectKey(testConfig(), a)
			if err != nil || key != "commitments/v1/dGVuYW50LWE/"+tc.kind+"/"+id+".json" {
				t.Fatal(key, err)
			}
			for _, bad := range []struct {
				tenant string
				body   []byte
				sha    string
			}{
				{"tenant-b", b, expected},
				{"tenant-a", b, strings.Repeat("0", 64)},
				{"tenant-a", append(bytes.Clone(b), '\n'), bodySHA(append(bytes.Clone(b), '\n'))},
				{"tenant-a", []byte(`{"unknown":true}`), bodySHA([]byte(`{"unknown":true}`))},
			} {
				if _, err := Prepare(tc.kind, bad.tenant, bad.body, bad.sha); err == nil {
					t.Fatal("accepted invalid artifact")
				}
			}
			b[0] ^= 1
			if !bytes.Equal(a.Bytes, append([]byte{'{'}, b[1:]...)) {
				t.Fatal("Prepare retained caller alias")
			}
			a.Identity = strings.Repeat("1", len(id))
			if _, err := ObjectKey(testConfig(), a); err == nil {
				t.Fatal("accepted caller identity override")
			}
		})
	}
	a := testArtifact(t)
	a.Bytes[0] ^= 1
	if _, err := ObjectKey(testConfig(), a); err == nil {
		t.Fatal("accepted changed body")
	}
	if _, err := Prepare("bill", "tenant-a", []byte("private source"), bodySHA([]byte("private source"))); err == nil {
		t.Fatal("accepted raw source")
	}
}

func TestResultIdentityBindsPreviousStateAndPolicy(t *testing.T) {
	b, err := os.ReadFile("../truststate/testdata/state1.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := truststate.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	previous := strings.Repeat("0", 64)
	b, err = signer.EncodeResult(signer.Result{Format: signer.ResultFormat, PreviousStateSHA256: previous, State: s})
	if err != nil {
		t.Fatal(err)
	}
	a, err := Prepare("result", "tenant-a", b, bodySHA(b))
	if err != nil || a.Identity != bodySHA([]byte(previous+":"+s.KeyringSHA256)) {
		t.Fatal(a, err)
	}
	if _, err := Prepare("result", "tenant-b", b, bodySHA(b)); err == nil {
		t.Fatal("accepted wrong tenant result")
	}
}

func TestReferenceCanonicalVersionAndBounds(t *testing.T) {
	c := testConfig()
	a := testArtifact(t)
	key, _ := ObjectKey(c, a)
	r := Reference{Format: ReferenceFormat, Region: c.Region, OwnerAccount: c.OwnerAccount, Bucket: c.Bucket, Key: key, VersionID: "synthetic-version", TenantID: c.TenantID, Kind: a.Kind, Identity: a.Identity, SHA256: a.SHA256, RetainUntil: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), KMSKeyARN: c.KMSKeyARN}
	b, err := EncodeReference(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeReference(b)
	if err != nil || got != r {
		t.Fatal(got, err)
	}
	for _, bad := range [][]byte{append(bytes.Clone(b), '\n'), append([]byte(`{"extra":1,`), b[1:]...), bytes.Replace(b, []byte(`"version_id":"synthetic-version"`), []byte(`"version_id":"null"`), 1), bytes.Repeat([]byte("x"), 8193), {0xff}} {
		if _, err := DecodeReference(bad); err == nil {
			t.Fatal("accepted noncanonical or unsafe reference")
		}
	}
	for _, mutate := range []func(*Reference){
		func(v *Reference) { v.VersionID = "" },
		func(v *Reference) { v.Key = "prefix/../escape" },
		func(v *Reference) { v.RetainUntil = v.RetainUntil.Add(time.Nanosecond) },
		func(v *Reference) {
			v.KMSKeyARN = "arn:aws:kms:ap-south-1:999999999999:key/12345678-1234-1234-1234-123456789abc"
		},
	} {
		bad := r
		mutate(&bad)
		if _, err := EncodeReference(bad); err == nil {
			t.Fatal("accepted unsafe reference")
		}
	}
}

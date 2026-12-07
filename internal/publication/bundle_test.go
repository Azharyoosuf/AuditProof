package publication

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

func TestEncodedBundleLimitAndEscaping(t *testing.T) {
	f := workerTestFixtureNew(t, 0)
	b := Bundle{Format: BundleFormat, TenantID: "tenant-a", Events: []ledger.Event{}, Accepted: f.genesis}
	small, e := EncodeBundle(b)
	if e != nil {
		t.Fatal(e)
	}
	var decoded Bundle
	if json.Unmarshal(small, &decoded) != nil || VerifyBundle(decoded, "tenant-a", f.policy.Keyring, 1) != nil {
		t.Fatal("small valid export")
	}
	// Exercise the transport encoder separately from history authentication: valid
	// JSON records with schema-sized escaped strings must not create oversized output.
	for i := 0; i < 2500; i++ {
		b.Events = append(b.Events, ledger.Event{Actor: strings.Repeat("<", 512), Resource: strings.Repeat(">", 1024), Data: json.RawMessage(`{}`)})
	}
	if _, e = EncodeBundle(b); e == nil {
		t.Fatal("escaped output exceeded shared verifier bound")
	}
	// Exact byte-boundary test of the encoder, not acceptance of a valid history.
	b.Events = []ledger.Event{{Data: json.RawMessage(`{"p":""}`)}}
	base, e := EncodeBundle(b)
	if e != nil {
		t.Fatal(e)
	}
	padding := MaxBundleBytes - len(base)
	b.Events[0].Data = append(append([]byte(`{"p":"`), bytes.Repeat([]byte("a"), padding)...), []byte(`"}`)...)
	exact, e := EncodeBundle(b)
	if e != nil || len(exact) != MaxBundleBytes {
		t.Fatal("exact encoded limit", len(exact), e)
	}
	b.Events[0].Data = append(append([]byte(`{"p":"`), bytes.Repeat([]byte("a"), padding+1)...), []byte(`"}`)...)
	if _, e = EncodeBundle(b); e == nil {
		t.Fatal("accepted one byte beyond encoded bound")
	}
}

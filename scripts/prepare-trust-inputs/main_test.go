package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "truststate", "testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func inputFile(t *testing.T, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestKeyringMatchesCanonicalFixture(t *testing.T) {
	want := fixture(t, "keyring")
	ring, err := truststate.DecodeKeyring(want)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"keyring", "--tenant", ring.TenantID, "--key-id", ring.Keys[0].ID, "--public-key", inputFile(t, []byte(ring.Keys[0].PublicKey+"\n"))}, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatal("changed keyring bytes")
	}
}

func TestStateEnvelopePreservesCanonicalBytes(t *testing.T) {
	want := fixture(t, "state1")
	b, err := json.Marshal(map[string]any{"status": "locally_signed_pending_custody", "state": json.RawMessage(want), "live": true})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"state", "--input", inputFile(t, append(b, '\n'))}, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatal("changed state bytes or added newline")
	}
	// Publisher uses this strict decoder rather than accepting the envelope.
	if _, err := truststate.Decode(out.Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := truststate.Decode(b); err == nil {
		t.Fatal("full signer envelope unexpectedly accepted as canonical state")
	}
}

func TestReceiptEnvelopePreservesCanonicalBytes(t *testing.T) {
	// The existing public literal fixture contains a canonical signed genesis.
	want, err := os.ReadFile(filepath.Join("..", "..", "internal", "receipts", "testdata", "genesis.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := receipts.Decode(want); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"genesis_requires_independent_pin", "locally_signed_pending_custody"} {
		t.Run(status, func(t *testing.T) {
			b, err := json.Marshal(map[string]any{"status": status, "receipt": json.RawMessage(want)})
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := run([]string{"receipt", "--input", inputFile(t, b)}, &out); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(out.Bytes(), want) {
				t.Fatal("changed receipt bytes")
			}
		})
	}
}

func TestInvalidInputsProduceNoArtifact(t *testing.T) {
	state2 := fixture(t, "state2")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-mode", nil},
		{"unknown-mode", []string{"sign"}},
		{"missing-input", []string{"state"}},
		{"trailing-json", []string{"state", "--input", inputFile(t, []byte(`{} {}`))}},
		{"missing-field", []string{"state", "--input", inputFile(t, []byte(`{"status":"locally_signed_pending_custody"}`))}},
		{"not-bootstrap", []string{"state", "--input", inputFile(t, append(append([]byte(`{"status":"locally_signed_pending_custody","state":`), state2...), '}'))}},
		{"oversized", []string{"state", "--input", inputFile(t, bytes.Repeat([]byte(" "), (128<<10)+1))}},
		{"wrong-status", []string{"state", "--input", inputFile(t, []byte(`{"status":"ok"}`))}},
		{"wrong-flags", []string{"receipt", "--tenant", "tenant-a"}},
		{"private-key-as-public", []string{"keyring", "--tenant", "tenant-a", "--key-id", "key-1", "--public-key", inputFile(t, bytes.Repeat([]byte("a"), 86))}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := run(tc.args, &out); err == nil || out.Len() != 0 {
				t.Fatal("invalid input accepted or partial artifact emitted")
			}
		})
	}
}

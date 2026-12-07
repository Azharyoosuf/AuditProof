package ledger

// Phase 2.1 compatibility design (P1-C01): fixture hashes are independent,
// literal Python SHA-256/uint32-big-endian UTF-8 framing results, not values
// computed by the Go implementation during the test. Assert complete event
// field order, canonical JSON/time bytes, lexical numbers and predecessor
// continuity before changing persistence. These are offline tests: they cannot
// establish PostgreSQL timestamp roundtrips or independent checkpoint custody.

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
)

type eventCompatibilityVector struct {
	Sequence      int64    `json:"sequence"`
	ID            string   `json:"id"`
	Actor         string   `json:"actor"`
	Action        string   `json:"action"`
	Resource      string   `json:"resource"`
	InputTime     string   `json:"input_time"`
	CanonicalTime string   `json:"canonical_time"`
	InputData     string   `json:"input_data"`
	CanonicalData string   `json:"canonical_data"`
	Fields        []string `json:"fields"`
	Hash          string   `json:"hash"`
}

func TestCompleteEventCompatibilityVectors(t *testing.T) {
	data, err := os.ReadFile("testdata/event_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Schema    string `json:"schema"`
		Primitive string `json:"primitive"`
		Chains    []struct {
			Name   string                     `json:"name"`
			Tenant string                     `json:"tenant"`
			Domain string                     `json:"domain"`
			Events []eventCompatibilityVector `json:"events"`
		} `json:"chains"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Schema != "auditproof-events-v1" || fixture.Primitive != auditproof.HashVersionV2 || len(fixture.Chains) != 4 {
		t.Fatal("unexpected compatibility fixture schema, primitive or case count")
	}
	numberHashes := make(map[string]string)
	for _, chain := range fixture.Chains {
		t.Run(chain.Name, func(t *testing.T) {
			if Domain(chain.Tenant) != chain.Domain {
				t.Fatal("event domain changed")
			}
			if len(chain.Events) == 0 {
				t.Fatal("empty vector chain")
			}
			var events []Event
			previous := auditproof.GenesisHash
			for _, v := range chain.Events {
				occurred, err := time.Parse(time.RFC3339Nano, v.InputTime)
				if err != nil {
					t.Fatal(err)
				}
				if got := auditproof.FormatTimestampUTC(occurred); got != v.CanonicalTime {
					t.Fatalf("%s timestamp = %q, want %q", v.ID, got, v.CanonicalTime)
				}
				in, err := ValidateInput(chain.Tenant, Input{
					ID: v.ID, Actor: v.Actor, Action: v.Action, Resource: v.Resource,
					Data: json.RawMessage(v.InputData),
				})
				if err != nil {
					t.Fatal(err)
				}
				if string(in.Data) != v.CanonicalData {
					t.Fatalf("%s canonical data = %q, want %q", v.ID, in.Data, v.CanonicalData)
				}
				event := Event{
					TenantID: chain.Tenant, Sequence: v.Sequence, ID: in.ID,
					Actor: in.Actor, Action: in.Action, Resource: in.Resource,
					OccurredAt: auditproof.NormalizeTimestampUTC(occurred),
					Data:       in.Data, HashChain: v.Hash,
				}
				if got := event.Record().Fields; !reflect.DeepEqual(got, v.Fields) {
					t.Fatalf("%s committed fields = %#v, want %#v", v.ID, got, v.Fields)
				}
				if got := auditproof.ComputeHashV2(chain.Domain, previous, event.Record().Fields...); got != v.Hash {
					t.Fatalf("%s hash = %s, want literal %s", v.ID, got, v.Hash)
				}
				events = append(events, event)
				previous = v.Hash
			}
			if err := VerifyEvents(chain.Tenant, events); err != nil {
				t.Fatal(err)
			}
			for index := range events {
				mutations := map[string]func(*Event){
					"tenant":   func(e *Event) { e.TenantID = "tenant-other" },
					"sequence": func(e *Event) { e.Sequence++ },
					"id":       func(e *Event) { e.ID += "-changed" },
					"actor":    func(e *Event) { e.Actor += "-changed" },
					"action":   func(e *Event) { e.Action += "-changed" },
					"resource": func(e *Event) { e.Resource += "-changed" },
					"time":     func(e *Event) { e.OccurredAt = e.OccurredAt.Add(time.Microsecond) },
					"data":     func(e *Event) { e.Data = json.RawMessage(`{"changed":true}`) },
					"hash":     func(e *Event) { e.HashChain = "v2:changed" },
				}
				for name, mutate := range mutations {
					t.Run(events[index].ID+"/"+name, func(t *testing.T) {
						changed := append([]Event(nil), events...)
						mutate(&changed[index])
						if err := VerifyEvents(chain.Tenant, changed); !errors.Is(err, ErrIntegrity) {
							t.Fatalf("changed event accepted or wrong error: %v", err)
						}
					})
				}
			}
			if len(events) > 1 {
				// A retained prefix is locally valid; only independent trusted state
				// can establish that a newer committed tail has been omitted.
				if err := VerifyEvents(chain.Tenant, events[:1]); err != nil {
					t.Fatalf("valid prefix unexpectedly rejected: %v", err)
				}
				reordered := []Event{events[1], events[0]}
				if err := VerifyEvents(chain.Tenant, reordered); !errors.Is(err, ErrIntegrity) {
					t.Fatalf("reordered chain accepted: %v", err)
				}
			}
		})
		if chain.Name == "integer" || chain.Name == "decimal" || chain.Name == "exponent" {
			numberHashes[chain.Name] = chain.Events[0].Hash
		}
	}
	if len(numberHashes) != 3 || numberHashes["integer"] == numberHashes["decimal"] || numberHashes["integer"] == numberHashes["exponent"] || numberHashes["decimal"] == numberHashes["exponent"] {
		t.Fatal("numeric lexical forms must retain distinct commitments")
	}
}

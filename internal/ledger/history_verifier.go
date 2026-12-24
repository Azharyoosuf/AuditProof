package ledger

import (
	"bytes"
	"encoding/json"

	auditproof "github.com/azharyoosuf/auditproof"
)

// HistoryVerifier seals a bounded history only after every event passes validation.
type HistoryVerifier interface {
	Feed(Event) error
	Finish() (HistorySummary, error)
}

type historyVerifier struct {
	acc      *streamAccumulator
	terminal bool
}

func NewHistoryVerifier(tenant string, opts StreamOptions) (HistoryVerifier, error) {
	// Copy caller-owned targets before retaining options.
	opts.PrefixTargets = append([]int64(nil), opts.PrefixTargets...)
	acc, err := newStreamAccumulator(tenant, opts)
	if err != nil {
		return nil, err
	}
	return &historyVerifier{acc: acc}, nil
}

func (v *historyVerifier) Feed(e Event) error {
	if v.terminal {
		return ErrIntegrity
	}
	fail := func() error { v.terminal = true; return ErrIntegrity }
	// Reserved namespaces are valid stored domain events, although public ingest
	// rejects them. Validate their original text, then validate the shared payload.
	for _, f := range []struct {
		s   string
		max int
	}{{e.ID, 128}, {e.Action, 256}} {
		if !validText(f.s, f.max) {
			return fail()
		}
	}
	_, err := ValidateInput(e.TenantID, Input{ID: "history", Actor: e.Actor, Action: "history", Resource: e.Resource, Data: e.Data})
	// Stored domain events may use struct field order rather than sorted map
	// keys. Validate without substituting the ingestion canonicalization result.
	// Require exact RawMessage transport bytes so framing cannot rewrite the
	// data committed by Event.Record (including whitespace or HTML escaping).
	wire, wireErr := json.Marshal(json.RawMessage(e.Data))
	if err != nil || wireErr != nil || !bytes.Equal(wire, e.Data) || e.OccurredAt.IsZero() || e.OccurredAt.Year() < 1 || e.OccurredAt.Year() > 9999 || !e.OccurredAt.Equal(auditproof.NormalizeTimestampUTC(e.OccurredAt)) {
		return fail()
	}
	if err = v.acc.feed(e, nil); err != nil {
		v.terminal = true
		return err
	}
	return nil
}

func (v *historyVerifier) Finish() (HistorySummary, error) {
	if v.terminal {
		return HistorySummary{}, ErrIntegrity
	}
	v.terminal = true
	return v.acc.seal()
}

// Package financeevidence verifies selected-run financial evidence against an
// independently supplied trust policy. It never establishes live custody.
package financeevidence

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"unicode"
	"unicode/utf8"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

const BundleFormat = "auditproof-financial-evidence-v1"
const MaxBundleBytes = 32 << 20

var ErrInvalid = errors.New("invalid financial evidence")

type SourceProof struct {
	Manifest []byte `json:"manifest"`
	Original []byte `json:"original"`
}
type Bundle struct {
	Format    string             `json:"format"`
	TenantID  string             `json:"tenant_id"`
	RunID     string             `json:"run_id"`
	Evidence  publication.Bundle `json:"evidence"`
	Sources   []SourceProof      `json:"sources"`
	Run       []byte             `json:"run"`
	Reviews   [][]byte           `json:"reviews"`
	Approvals [][]byte           `json:"approvals"`
}

type Result struct {
	Scope                      string            `json:"scope"`
	LiveFreshnessVerified      bool              `json:"live_freshness_verified"`
	IndependentCustodyVerified bool              `json:"independent_custody_verified"`
	Run                        finance.Run       `json:"run"`
	Sources                    []finance.Source  `json:"sources"`
	Summary                    finance.Summary   `json:"summary"`
	ReviewHeadSHA256           string            `json:"review_head_sha256"`
	Reviews                    []finance.Review  `json:"reviews"`
	Approval                   *finance.Approval `json:"approval,omitempty"`
	Approved                   bool              `json:"approved"`
	ExceptionCount             int               `json:"exception_count"`
	UnresolvedCount            int               `json:"unresolved_count"`
}

func boundedText(s string, n int) bool {
	if s == "" || len(s) > n || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Encode bounds each already bounded component before copying it into the wire
// envelope. A large export fails rather than becoming a truncated proof.
func Encode(b Bundle) ([]byte, error) {
	if b.Format != BundleFormat || !boundedText(b.TenantID, 128) || !boundedText(b.RunID, 36) || len(b.Sources) != 2 || len(b.Run) == 0 || len(b.Run) > finance.MaxManifestBytes || len(b.Reviews)+len(b.Approvals) > 10000 {
		return nil, ErrInvalid
	}
	budget := 16 << 20
	consume := func(raw []byte) bool {
		if len(raw) > budget {
			return false
		}
		budget -= len(raw)
		return true
	}
	if !consume(b.Run) {
		return nil, ErrInvalid
	}
	for _, source := range b.Sources {
		if !consume(source.Manifest) || !consume(source.Original) {
			return nil, ErrInvalid
		}
	}
	for _, records := range [][][]byte{b.Reviews, b.Approvals} {
		for _, raw := range records {
			if !consume(raw) {
				return nil, ErrInvalid
			}
		}
	}
	// Event.Data is RawMessage. Outer re-encoding preserves its duplicate keys,
	// unlike typed fields, so validate this bounded JSON separately.
	if len(b.Evidence.Events) > 10000 {
		return nil, ErrInvalid
	}
	for _, event := range b.Evidence.Events {
		if len(event.Data) > ledger.MaxDataBytes || !uniqueEventJSON(event.Data) {
			return nil, ErrInvalid
		}
	}
	retained, e := publication.EncodeBundle(b.Evidence)
	if e != nil || !boundedDepthLimit(retained, 63) {
		return nil, ErrInvalid
	}
	var out bytes.Buffer
	put := func(raw []byte) error {
		if len(raw) > MaxBundleBytes-out.Len() {
			return ErrInvalid
		}
		_, _ = out.Write(raw)
		return nil
	}
	literal := func(s string) error { return put([]byte(s)) }
	value := func(v any) error {
		raw, e := json.Marshal(v)
		if e != nil {
			return ErrInvalid
		}
		return put(raw)
	}
	if literal(`{"format":`) != nil || value(b.Format) != nil || literal(`,"tenant_id":`) != nil || value(b.TenantID) != nil || literal(`,"run_id":`) != nil || value(b.RunID) != nil || literal(`,"evidence":`) != nil || put(retained) != nil || literal(`,"sources":[`) != nil {
		return nil, ErrInvalid
	}
	for i, s := range b.Sources {
		if len(s.Manifest) == 0 || len(s.Manifest) > finance.MaxManifestBytes || len(s.Original) == 0 || len(s.Original) > finance.MaxOriginalBytes {
			return nil, ErrInvalid
		}
		if i > 0 && literal(",") != nil {
			return nil, ErrInvalid
		}
		if value(s) != nil {
			return nil, ErrInvalid
		}
	}
	if literal(`],"run":`) != nil || value(b.Run) != nil {
		return nil, ErrInvalid
	}
	for _, part := range []struct {
		name    string
		records [][]byte
	}{{"reviews", b.Reviews}, {"approvals", b.Approvals}} {
		if literal(`,"`+part.name+`":[`) != nil {
			return nil, ErrInvalid
		}
		for i, record := range part.records {
			if len(record) == 0 || len(record) > finance.MaxManifestBytes {
				return nil, ErrInvalid
			}
			if i > 0 && literal(",") != nil {
				return nil, ErrInvalid
			}
			if value(record) != nil {
				return nil, ErrInvalid
			}
		}
		if literal("]") != nil {
			return nil, ErrInvalid
		}
	}
	if literal("}") != nil {
		return nil, ErrInvalid
	}
	return out.Bytes(), nil
}

func Decode(raw []byte) (Bundle, error) {
	var b Bundle
	if len(raw) == 0 || len(raw) > MaxBundleBytes || !utf8.Valid(raw) || !boundedDepth(raw) {
		return b, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&b) != nil {
		return Bundle{}, ErrInvalid
	}
	canonical, e := Encode(b)
	if e != nil || !bytes.Equal(raw, canonical) {
		return Bundle{}, ErrInvalid
	}
	return b, nil
}
func boundedDepth(raw []byte) bool { return boundedDepthLimit(raw, 64) }
func boundedDepthLimit(raw []byte, maxDepth int) bool {
	depth := 0
	quoted, escaped := false, false
	for _, c := range raw {
		if quoted {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				quoted = false
			}
			continue
		}
		switch c {
		case '"':
			quoted = true
		case '{', '[':
			depth++
			if depth > maxDepth {
				return false
			}
		case '}', ']':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0 && !quoted
}

func uniqueEventJSON(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if !uniqueJSONValue(d, 0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}
func uniqueJSONValue(d *json.Decoder, depth int) bool {
	if depth > 64 {
		return false
	}
	token, err := d.Token()
	if err != nil {
		return false
	}
	delimiter, compound := token.(json.Delim)
	if !compound {
		return true
	}
	switch delimiter {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			token, err = d.Token()
			if err != nil {
				return false
			}
			key, ok := token.(string)
			if !ok || seen[key] {
				return false
			}
			seen[key] = true
			if !uniqueJSONValue(d, depth+1) {
				return false
			}
		}
		token, err = d.Token()
		return err == nil && token == json.Delim('}')
	case '[':
		for d.More() {
			if !uniqueJSONValue(d, depth+1) {
				return false
			}
		}
		token, err = d.Token()
		return err == nil && token == json.Delim(']')
	default:
		return false
	}
}

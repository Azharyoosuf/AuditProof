// Package reportevidence authenticates historical report snapshots using
// independently supplied trust and recomputation from exact source bytes.
package reportevidence

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"io"
	"unicode/utf8"
)

const BundleFormat = "auditproof-report-evidence-v1"
const MaxBundleBytes = 32 << 20

var ErrInvalid = errors.New("invalid report evidence")

type SourceProof struct {
	Manifest []byte `json:"manifest"`
	Original []byte `json:"original"`
}
type Bundle struct {
	Format   string             `json:"format"`
	TenantID string             `json:"tenant_id"`
	ReportID string             `json:"report_id"`
	Evidence publication.Bundle `json:"evidence"`
	Reports  [][]byte           `json:"reports"`
	Sources  []SourceProof      `json:"sources"`
}
type Result struct {
	Report                     reports.Manifest `json:"report"`
	Scope                      string           `json:"scope"`
	LiveFreshnessVerified      bool             `json:"live_freshness_verified"`
	IndependentCustodyVerified bool             `json:"independent_custody_verified"`
}

func Encode(b Bundle) ([]byte, error) {
	if b.Format != BundleFormat || len(b.TenantID) == 0 || len(b.TenantID) > 128 || len(b.ReportID) != 36 || len(b.Reports) == 0 || len(b.Reports) > 1000 || len(b.Sources) > 10000 || len(b.Evidence.Events) > 10000 {
		return nil, ErrInvalid
	}
	budget := 16 << 20
	consume := func(raw []byte) bool { budget -= len(raw); return budget >= 0 }
	for _, r := range b.Reports {
		if len(r) == 0 || len(r) > reports.MaxManifestBytes || !consume(r) {
			return nil, ErrInvalid
		}
	}
	for _, s := range b.Sources {
		if len(s.Manifest) == 0 || len(s.Manifest) > finance.MaxManifestBytes || len(s.Original) > finance.MaxOriginalBytes || !consume(s.Manifest) || !consume(s.Original) {
			return nil, ErrInvalid
		}
	}
	for _, e := range b.Evidence.Events {
		if len(e.Data) > 64<<10 || !unique(e.Data) {
			return nil, ErrInvalid
		}
	}
	if retained, e := publication.EncodeBundle(b.Evidence); e != nil || !consume(retained) {
		return nil, ErrInvalid
	}
	raw, e := json.Marshal(b)
	if e != nil || len(raw) > MaxBundleBytes || !unique(raw) {
		return nil, ErrInvalid
	}
	return raw, nil
}
func Decode(raw []byte) (Bundle, error) {
	var b Bundle
	if len(raw) == 0 || len(raw) > MaxBundleBytes || !unique(raw) {
		return b, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&b) != nil {
		return Bundle{}, ErrInvalid
	}
	out, e := Encode(b)
	if e != nil || !bytes.Equal(raw, out) {
		return Bundle{}, ErrInvalid
	}
	return b, nil
}
func unique(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if !value(d, 0) {
		return false
	}
	_, e := d.Token()
	return e == io.EOF
}
func value(d *json.Decoder, depth int) bool {
	if depth > 64 {
		return false
	}
	v, e := d.Token()
	if e != nil {
		return false
	}
	delim, ok := v.(json.Delim)
	if !ok {
		return true
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			k, e := d.Token()
			s, ok := k.(string)
			if e != nil || !ok || seen[s] {
				return false
			}
			seen[s] = true
			if !value(d, depth+1) {
				return false
			}
		}
		v, e = d.Token()
		return e == nil && v == json.Delim('}')
	case '[':
		for d.More() {
			if !value(d, depth+1) {
				return false
			}
		}
		v, e = d.Token()
		return e == nil && v == json.Delim(']')
	}
	return false
}
func canonical(raw []byte, v any) bool {
	if !unique(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return false
	}
	b, e := json.Marshal(v)
	return e == nil && bytes.Equal(raw, b)
}

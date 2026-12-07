package publication

import (
	"bytes"
	"encoding/json"
)

// MaxBundleBytes is the shared encoded export/HTTP/offline verifier bound.
// The smaller export bound is deliberate: a 16MiB semantic snapshot is not
// necessarily exportable, particularly after JSON escaping. Never truncate it.
const MaxBundleBytes = 8 << 20

// EncodeBundle bounds output incrementally per event rather than marshalling
// an entire escaped snapshot before discovering it exceeds the limit. Trust
// authentication remains VerifyBundle/the caller's verified history policy.
func EncodeBundle(b Bundle) ([]byte, error) {
	if b.Format != BundleFormat || b.TenantID != b.Accepted.State.TenantID || len(b.Events) > 10000 {
		return nil, ErrInvalid
	}
	accepted, e := EncodeAccepted(b.Accepted)
	if e != nil {
		return nil, e
	}
	var out bytes.Buffer
	put := func(part []byte) error {
		if len(part) > MaxBundleBytes-out.Len() {
			return ErrInvalid
		}
		_, _ = out.Write(part)
		return nil
	}
	literal := func(s string) error { return put([]byte(s)) }
	format, _ := json.Marshal(b.Format)
	tenant, _ := json.Marshal(b.TenantID)
	for _, part := range [][]byte{[]byte(`{"format":`), format, []byte(`,"tenant_id":`), tenant, []byte(`,"events":[`)} {
		if put(part) != nil {
			return nil, ErrInvalid
		}
	}
	for i, event := range b.Events {
		if i > 0 {
			if literal(",") != nil {
				return nil, ErrInvalid
			}
		}
		encoded, e := json.Marshal(event)
		if e != nil || put(encoded) != nil {
			return nil, ErrInvalid
		}
	}
	if literal(`],"accepted":`) != nil || put(accepted) != nil || literal("}") != nil {
		return nil, ErrInvalid
	}
	return out.Bytes(), nil
}

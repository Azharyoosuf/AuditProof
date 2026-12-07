// Package receipts defines historical per-event commitments. It does not persist
// trust, discover latest state, establish freshness or provide vault custody.
package receipts

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

const Format = "auditproof-head-receipt-v1"
const CursorFormat = "auditproof-receipt-cursor-v1"
const maxWireBytes = 8192

type Payload struct {
	Format                string `json:"format"`
	Domain                string `json:"domain"`
	TenantID              string `json:"tenant_id"`
	EventSequence         int64  `json:"event_sequence"`
	RecordCount           int64  `json:"record_count"`
	EventID               string `json:"event_id"`
	HeadHash              string `json:"head_hash"`
	PreviousReceiptSHA256 string `json:"previous_receipt_sha256"`
	KeyID                 string `json:"key_id"`
}
type Receipt struct {
	Payload   Payload `json:"payload"`
	Signature string  `json:"signature"`
}

// Policy is supplied by independently trusted configuration, never the artifact.
type Policy struct{ Domain, TenantID, KeyID string }

// Cursor is caller-trusted state, not a self-authenticating artifact. Protect its
// identity/digest independently of PostgreSQL. It is not the complete accepted
// trust envelope, which must also bind checkpoints and enforce live freshness.
type Cursor struct {
	Format        string `json:"format"`
	Domain        string `json:"domain"`
	TenantID      string `json:"tenant_id"`
	KeyID         string `json:"key_id"`
	Sequence      int64  `json:"sequence"`
	ReceiptSHA256 string `json:"receipt_sha256"`
	HeadHash      string `json:"head_hash"`
}

func identifier(s string, max int) bool {
	if len(s) == 0 || len(s) > max || !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func sha(s string) bool {
	if len(s) != 64 {
		return false
	}
	b, e := hex.DecodeString(s)
	return e == nil && hex.EncodeToString(b) == s
}
func rawURL(s string, size int) bool {
	if len(s) != base64.RawURLEncoding.EncodedLen(size) {
		return false
	}
	b, e := base64.RawURLEncoding.DecodeString(s)
	return e == nil && len(b) == size && base64.RawURLEncoding.EncodeToString(b) == s
}
func head(s string) bool {
	return strings.HasPrefix(s, "v2:") && rawURL(strings.TrimPrefix(s, "v2:"), sha256.Size)
}
func policyValid(p Policy) bool {
	return ledger.ValidateTenant(p.TenantID) == nil && p.Domain == ledger.Domain(p.TenantID) && identifier(p.KeyID, 128)
}
func validate(p Payload) error {
	if p.Format != Format || !policyValid(Policy{p.Domain, p.TenantID, p.KeyID}) || p.EventSequence < 0 || p.RecordCount != p.EventSequence {
		return errors.New("invalid receipt context or count")
	}
	if p.EventSequence == 0 {
		if p.EventID != "" || p.HeadHash != "" || p.PreviousReceiptSHA256 != "" {
			return errors.New("invalid genesis receipt")
		}
	} else if !identifier(p.EventID, 128) || !head(p.HeadHash) || !sha(p.PreviousReceiptSHA256) {
		return errors.New("invalid receipt event or predecessor")
	}
	return nil
}

// SigningBytes is a versioned uint32-length-prefixed string encoding, distinct
// from checkpoint-v2. Wire JSON is not what Ed25519 signs.
func SigningBytes(p Payload) ([]byte, error) {
	if e := validate(p); e != nil {
		return nil, e
	}
	var out bytes.Buffer
	for _, s := range []string{p.Format, p.Domain, p.TenantID, strconv.FormatInt(p.EventSequence, 10), strconv.FormatInt(p.RecordCount, 10), p.EventID, p.HeadHash, p.PreviousReceiptSHA256, p.KeyID} {
		_ = binary.Write(&out, binary.BigEndian, uint32(len(s)))
		out.WriteString(s)
	}
	return out.Bytes(), nil
}

// Sign requires already stable payload/key selection. It does not authorize a
// signing operation, validate source history or establish independent retention.
func Sign(p Payload, key ed25519.PrivateKey) (Receipt, error) {
	if len(key) != ed25519.PrivateKeySize {
		return Receipt{}, errors.New("invalid receipt private key size")
	}
	b, e := SigningBytes(p)
	if e != nil {
		return Receipt{}, e
	}
	return Receipt{Payload: p, Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, b))}, nil
}
func Encode(r Receipt) ([]byte, error) {
	if e := validate(r.Payload); e != nil {
		return nil, e
	}
	if !rawURL(r.Signature, ed25519.SignatureSize) {
		return nil, errors.New("invalid receipt signature encoding")
	}
	b, e := json.Marshal(r)
	if e != nil || len(b) > maxWireBytes {
		return nil, errors.New("invalid receipt wire size")
	}
	return b, nil
}

// Decode enforces exact canonical envelope bytes as well as structural bounds.
// Decode/Encode do not authenticate a signature; Verify does.
func Decode(b []byte) (Receipt, error) {
	if len(b) == 0 || len(b) > maxWireBytes || !utf8.Valid(b) {
		return Receipt{}, errors.New("invalid receipt wire input")
	}
	var r Receipt
	if e := json.Unmarshal(b, &r); e != nil {
		return Receipt{}, errors.New("invalid receipt JSON")
	}
	canonical, e := Encode(r)
	if e != nil || !bytes.Equal(b, canonical) {
		return Receipt{}, errors.New("noncanonical receipt envelope")
	}
	return r, nil
}
func Digest(r Receipt) (string, error) {
	b, e := Encode(r)
	if e != nil {
		return "", e
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// Verify authenticates historical receipt context, without live freshness or
// discovery of the latest accepted state. The key and policy must be trusted.
func Verify(r Receipt, key ed25519.PublicKey, policy Policy) error {
	if !policyValid(policy) || len(key) != ed25519.PublicKeySize {
		return errors.New("invalid receipt verification policy or key")
	}
	b, e := SigningBytes(r.Payload)
	if e != nil {
		return e
	}
	if r.Payload.Domain != policy.Domain || r.Payload.TenantID != policy.TenantID || r.Payload.KeyID != policy.KeyID {
		return errors.New("receipt context differs from trusted policy")
	}
	if !rawURL(r.Signature, ed25519.SignatureSize) {
		return errors.New("invalid receipt signature encoding")
	}
	sig, _ := base64.RawURLEncoding.DecodeString(r.Signature)
	if !ed25519.Verify(key, b, sig) {
		return errors.New("receipt signature verification failed")
	}
	return nil
}
func cursor(r Receipt) (Cursor, error) {
	digest, e := Digest(r)
	if e != nil {
		return Cursor{}, e
	}
	p := r.Payload
	return Cursor{Format: CursorFormat, Domain: p.Domain, TenantID: p.TenantID, KeyID: p.KeyID, Sequence: p.EventSequence, ReceiptSHA256: digest, HeadHash: p.HeadHash}, nil
}

// Bootstrap accepts only an explicitly pinned signed empty-history receipt.
// Possession of a valid signature alone does not authorize a new trust root.
func Bootstrap(r Receipt, key ed25519.PublicKey, policy Policy, pinnedGenesisSHA string) (Cursor, error) {
	if !sha(pinnedGenesisSHA) {
		return Cursor{}, errors.New("independent genesis digest pin required")
	}
	if e := Verify(r, key, policy); e != nil {
		return Cursor{}, e
	}
	if r.Payload.EventSequence != 0 {
		return Cursor{}, errors.New("cannot bootstrap non-genesis receipt")
	}
	c, e := cursor(r)
	if e != nil {
		return Cursor{}, e
	}
	if c.ReceiptSHA256 != pinnedGenesisSHA {
		return Cursor{}, errors.New("genesis digest differs from trusted pin")
	}
	return c, nil
}

// Advance checks all supplied history, the current independently pinned prefix,
// and one receipt step. Extra events remain unanchored by the returned cursor.
// Same-identity replay still verifies signature/context/history before returning.
func Advance(current Cursor, r Receipt, events []ledger.Event, key ed25519.PublicKey, policy Policy) (Cursor, error) {
	if !policyValid(policy) || current.Format != CursorFormat || current.Domain != policy.Domain || current.TenantID != policy.TenantID || current.KeyID != policy.KeyID || current.Sequence < 0 || !sha(current.ReceiptSHA256) || (current.Sequence == 0 && current.HeadHash != "") || (current.Sequence > 0 && !head(current.HeadHash)) {
		return Cursor{}, errors.New("invalid trusted receipt cursor")
	}
	if e := Verify(r, key, policy); e != nil {
		return Cursor{}, e
	}
	if e := ledger.VerifyEvents(policy.TenantID, events); e != nil {
		return Cursor{}, fmt.Errorf("receipt history: %w", e)
	}
	if current.Sequence > int64(len(events)) || r.Payload.EventSequence > int64(len(events)) {
		return Cursor{}, errors.New("receipt history is truncated")
	}
	if current.Sequence > 0 && events[current.Sequence-1].HashChain != current.HeadHash {
		return Cursor{}, errors.New("history differs from trusted receipt head")
	}
	p := r.Payload
	if p.EventSequence > 0 {
		event := events[p.EventSequence-1]
		if event.ID != p.EventID || event.HashChain != p.HeadHash {
			return Cursor{}, errors.New("receipt does not match committed event")
		}
	}
	next, e := cursor(r)
	if e != nil {
		return Cursor{}, e
	}
	if next.Sequence < current.Sequence {
		return Cursor{}, errors.New("receipt rollback")
	}
	if next.Sequence == current.Sequence {
		if next != current {
			return Cursor{}, errors.New("receipt fork at accepted identity")
		}
		return current, nil
	}
	if current.Sequence == math.MaxInt64 || next.Sequence != current.Sequence+1 || p.PreviousReceiptSHA256 != current.ReceiptSHA256 {
		return Cursor{}, errors.New("receipt predecessor or sequence gap")
	}
	return next, nil
}

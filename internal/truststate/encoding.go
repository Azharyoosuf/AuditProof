package truststate

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
)

func invalid() error { return errors.New("invalid accepted trust state or policy") }
func identifier(s string) bool {
	if len(s) == 0 || len(s) > 128 || !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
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
	if len(s) != sha256.Size*2 {
		return false
	}
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && hex.EncodeToString(b) == s
}
func raw(s string, n int) bool {
	if n < 0 || len(s) != base64.RawURLEncoding.EncodedLen(n) {
		return false
	}
	b, e := base64.RawURLEncoding.DecodeString(s)
	return e == nil && len(b) == n && base64.RawURLEncoding.EncodeToString(b) == s
}
func fingerprint(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func keyringValid(k Keyring) error {
	if k.Format != KeyringFormat || ledger.ValidateTenant(k.TenantID) != nil || k.Domain != ledger.Domain(k.TenantID) || len(k.Keys) < 1 || len(k.Keys) > 16 {
		return invalid()
	}
	ids := map[string]bool{}
	pubs := map[string]bool{}
	first := int64(0)
	for i, key := range k.Keys {
		if !identifier(key.ID) || !raw(key.PublicKey, ed25519.PublicKeySize) || ids[key.ID] || pubs[key.PublicKey] || key.FirstSequence != first {
			return invalid()
		}
		ids[key.ID] = true
		pubs[key.PublicKey] = true
		if i == len(k.Keys)-1 {
			if key.Status != "active" || key.LastSequence != 0 {
				return invalid()
			}
		} else {
			if (key.Status != "retired" && key.Status != "revoked") || key.LastSequence < 0 || (key.LastSequence < key.FirstSequence && key.FirstSequence-key.LastSequence != 1) || key.LastSequence == math.MaxInt64 {
				return invalid()
			}
			first = key.LastSequence + 1
		}
	}
	return nil
}
func EncodeKeyring(k Keyring) ([]byte, error) {
	if e := keyringValid(k); e != nil {
		return nil, e
	}
	b, e := json.Marshal(k)
	if e != nil || len(b) > 65536 {
		return nil, invalid()
	}
	return b, nil
}
func DecodeKeyring(b []byte) (Keyring, error) {
	var k Keyring
	if len(b) == 0 || len(b) > 65536 || !utf8.Valid(b) || json.Unmarshal(b, &k) != nil {
		return k, invalid()
	}
	c, e := EncodeKeyring(k)
	if e != nil || !bytes.Equal(b, c) {
		return Keyring{}, invalid()
	}
	return k, nil
}
func KeyringDigest(k Keyring) (string, error) {
	b, e := EncodeKeyring(k)
	if e != nil {
		return "", e
	}
	return fingerprint(b), nil
}
func PublicKey(k Keyring, id string) (ed25519.PublicKey, error) {
	if e := keyringValid(k); e != nil {
		return nil, e
	}
	for _, key := range k.Keys {
		if key.ID == id {
			b, _ := base64.RawURLEncoding.DecodeString(key.PublicKey)
			return ed25519.PublicKey(b), nil
		}
	}
	return nil, invalid()
}
func ActiveKey(k Keyring) (Key, error) {
	if e := keyringValid(k); e != nil {
		return Key{}, e
	}
	return k.Keys[len(k.Keys)-1], nil
}
func ReceiptKey(k Keyring, sequence int64) (Key, error) {
	if sequence < 0 {
		return Key{}, invalid()
	}
	if e := keyringValid(k); e != nil {
		return Key{}, e
	}
	for _, key := range k.Keys {
		if sequence >= key.FirstSequence && (key.Status == "active" || sequence <= key.LastSequence) {
			return key, nil
		}
	}
	return Key{}, invalid()
}
func checkpointShape(cp auditproof.Checkpoint) error {
	if ledger.ValidateTenant(cp.TenantID) != nil || cp.Domain != ledger.Domain(cp.TenantID) || cp.Sequence < 1 || cp.RecordCount < 0 || !identifier(cp.KeyID) || !sha(cp.MerkleRoot) || !raw(cp.Signature, ed25519.SignatureSize) || cp.IssuedAt.IsZero() || cp.IssuedAt.Location() != time.UTC || cp.IssuedAt.Nanosecond()%1000 != 0 {
		return invalid()
	}
	if cp.RecordCount == 0 {
		if cp.HeadHash != "" {
			return invalid()
		}
	} else if !strings.HasPrefix(cp.HeadHash, "v2:") || !raw(strings.TrimPrefix(cp.HeadHash, "v2:"), 32) {
		return invalid()
	}
	return nil
}

// CheckpointDigest hashes the actual canonical checkpoint envelope, including
// its signature. It does not change checkpoint-v2's signed framing.
func CheckpointDigest(cp auditproof.Checkpoint) (string, error) {
	if e := checkpointShape(cp); e != nil {
		return "", e
	}
	b, e := json.Marshal(cp)
	if e != nil {
		return "", e
	}
	return fingerprint(b), nil
}
func stateShape(s State) error {
	if s.Format != Format || s.Domain != ledger.Domain(s.TenantID) || ledger.ValidateTenant(s.TenantID) != nil || s.Keyring.Domain != s.Domain || s.Keyring.TenantID != s.TenantID {
		return invalid()
	}
	kd, e := KeyringDigest(s.Keyring)
	if e != nil || kd != s.KeyringSHA256 {
		return invalid()
	}
	if s.Receipt.Format != receipts.CursorFormat || s.Receipt.Domain != s.Domain || s.Receipt.TenantID != s.TenantID || !sha(s.Receipt.ReceiptSHA256) || s.Receipt.Sequence < 0 || s.Receipt.Sequence != s.Checkpoint.RecordCount || s.Receipt.HeadHash != s.Checkpoint.HeadHash {
		return invalid()
	}
	cd, e := CheckpointDigest(s.Checkpoint)
	if e != nil || cd != s.CheckpointSHA256 || s.Checkpoint.Domain != s.Domain || s.Checkpoint.TenantID != s.TenantID {
		return invalid()
	}
	rk, e := ReceiptKey(s.Keyring, s.Receipt.Sequence)
	if e != nil || rk.ID != s.Receipt.KeyID {
		return invalid()
	}
	pub, e := PublicKey(s.Keyring, rk.ID)
	if e != nil || fingerprint(pub) != s.ReceiptKeySHA256 {
		return invalid()
	}
	active, e := ActiveKey(s.Keyring)
	if e != nil || active.ID != s.Checkpoint.KeyID {
		return invalid()
	}
	pub, e = PublicKey(s.Keyring, s.Checkpoint.KeyID)
	if e != nil || fingerprint(pub) != s.CheckpointKeySHA256 {
		return invalid()
	}
	return nil
}
func Encode(s State) ([]byte, error) {
	if e := stateShape(s); e != nil {
		return nil, e
	}
	b, e := json.Marshal(s)
	if e != nil || len(b) > 32768 {
		return nil, invalid()
	}
	return b, nil
}
func Decode(b []byte) (State, error) {
	var s State
	if len(b) == 0 || len(b) > 32768 || !utf8.Valid(b) || json.Unmarshal(b, &s) != nil {
		return State{}, invalid()
	}
	c, e := Encode(s)
	if e != nil || !bytes.Equal(b, c) {
		return State{}, invalid()
	}
	return s, nil
}
func Digest(s State) (string, error) {
	b, e := Encode(s)
	if e != nil {
		return "", e
	}
	return fingerprint(b), nil
}

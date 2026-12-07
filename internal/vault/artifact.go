// Package vault retains compact, version-pinned commitments. It does not discover
// trusted latest state or replace signature/history verification by the caller.
package vault

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

const ReferenceFormat = "auditproof-s3-version-v1"

var ErrInvalid = errors.New("invalid vault input or configuration")
var ErrConflict = errors.New("vault identity conflicts with retained content")
var ErrUnverified = errors.New("vault version retention or integrity unverified")
var ErrUnavailable = errors.New("vault unavailable")

type Artifact struct {
	Kind, TenantID, Identity, SHA256 string
	Bytes                            []byte
}
type Reference struct {
	Format       string    `json:"format"`
	Region       string    `json:"region"`
	OwnerAccount string    `json:"owner_account"`
	Bucket       string    `json:"bucket"`
	Key          string    `json:"key"`
	VersionID    string    `json:"version_id"`
	TenantID     string    `json:"tenant_id"`
	Kind         string    `json:"kind"`
	Identity     string    `json:"identity"`
	SHA256       string    `json:"sha256"`
	RetainUntil  time.Time `json:"retain_until"`
	KMSKeyARN    string    `json:"kms_key_arn"`
}

func validDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	b, e := hex.DecodeString(s)
	return e == nil && hex.EncodeToString(b) == s
}
func digest(b []byte) string          { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }
func sequenceIdentity(n int64) string { return fmt.Sprintf("%020d", n) }
func identityValid(kind, id string) bool {
	switch kind {
	case "receipt", "state":
		n, e := strconv.ParseInt(id, 10, 64)
		return e == nil && n >= 0 && (kind != "state" || n > 0) && sequenceIdentity(n) == id
	case "result", "keyring":
		return validDigest(id)
	}
	return false
}

// Prepare validates compact canonical artifact shape and independently expected
// bytes. It does not authenticate a signature or source history; truststate does.
func Prepare(kind, tenant string, body []byte, expectedSHA string) (Artifact, error) {
	if ledger.ValidateTenant(tenant) != nil || len(body) == 0 || len(body) > maxObjectBytes || !validDigest(expectedSHA) || digest(body) != expectedSHA {
		return Artifact{}, ErrInvalid
	}
	identity := ""
	switch kind {
	case "receipt":
		v, e := receipts.Decode(body)
		if e != nil || v.Payload.TenantID != tenant {
			return Artifact{}, ErrInvalid
		}
		identity = sequenceIdentity(v.Payload.EventSequence)
	case "state":
		v, e := truststate.Decode(body)
		if e != nil || v.TenantID != tenant {
			return Artifact{}, ErrInvalid
		}
		identity = sequenceIdentity(v.Checkpoint.Sequence)
	case "result":
		v, e := signer.DecodeResult(body)
		if e != nil || v.State.TenantID != tenant {
			return Artifact{}, ErrInvalid
		}
		identity = digest([]byte(v.PreviousStateSHA256 + ":" + v.State.KeyringSHA256))
	case "keyring":
		v, e := truststate.DecodeKeyring(body)
		if e != nil || v.TenantID != tenant {
			return Artifact{}, ErrInvalid
		}
		identity = expectedSHA
	default:
		return Artifact{}, ErrInvalid
	}
	return Artifact{Kind: kind, TenantID: tenant, Identity: identity, SHA256: expectedSHA, Bytes: bytes.Clone(body)}, nil
}
func ObjectKey(c Config, a Artifact) (string, error) {
	if validateConfig(c) != nil || a.TenantID != c.TenantID {
		return "", ErrInvalid
	}
	checked, e := Prepare(a.Kind, a.TenantID, a.Bytes, a.SHA256)
	if e != nil || checked.Identity != a.Identity {
		return "", ErrInvalid
	}
	key := c.Prefix + "/v1/" + base64.RawURLEncoding.EncodeToString([]byte(a.TenantID)) + "/" + a.Kind + "/" + a.Identity + ".json"
	if len(key) > 1024 {
		return "", ErrInvalid
	}
	return key, nil
}
func referenceShape(r Reference) error {
	c := Config{Region: r.Region, OwnerAccount: r.OwnerAccount, Bucket: r.Bucket, Prefix: "shape", KMSKeyARN: r.KMSKeyARN, PublisherRole: "publisher", VerifierRole: "verifier", Profile: "shape", TenantID: r.TenantID}
	if validateConfig(c) != nil || r.Format != ReferenceFormat || !safeText(r.Key, 1024) || strings.HasPrefix(r.Key, "/") || !safeText(r.VersionID, 1024) || r.VersionID == "null" || !identityValid(r.Kind, r.Identity) || !validDigest(r.SHA256) || r.RetainUntil.IsZero() || r.RetainUntil.Unix() < 0 || r.RetainUntil.Location() != time.UTC || !r.RetainUntil.Equal(r.RetainUntil.Truncate(time.Second)) {
		return ErrInvalid
	}
	for _, part := range strings.Split(r.Key, "/") {
		if part == "" || part == "." || part == ".." {
			return ErrInvalid
		}
	}
	return nil
}
func EncodeReference(r Reference) ([]byte, error) {
	if referenceShape(r) != nil {
		return nil, ErrInvalid
	}
	b, e := json.Marshal(r)
	if e != nil || len(b) > 8192 {
		return nil, ErrInvalid
	}
	return b, nil
}
func DecodeReference(b []byte) (Reference, error) {
	if len(b) == 0 || len(b) > 8192 || !utf8.Valid(b) {
		return Reference{}, ErrInvalid
	}
	var r Reference
	if json.Unmarshal(b, &r) != nil {
		return Reference{}, ErrInvalid
	}
	canonical, e := EncodeReference(r)
	if e != nil || !bytes.Equal(b, canonical) {
		return Reference{}, ErrInvalid
	}
	return r, nil
}

// Package mfa integrates an established WebAuthn verifier with durable auth state.
package mfa

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrDenied      = errors.New("MFA verification denied")
	ErrUnavailable = errors.New("MFA unavailable")
	ErrCapacity    = errors.New("MFA capacity reached")
)

const (
	Login           = "login"
	Registration    = "registration"
	MaxPayloadBytes = 64 << 10
)

type Subject struct {
	TenantID    string `json:"tenant_id"`
	PrincipalID string `json:"principal_id"`
	TokenHash   string `json:"token_hash"`
}
type Realm struct {
	RPID    string `json:"rp_id"`
	Origin  string `json:"origin"`
	KeyHash string `json:"key_hash"`
}
type CredentialRecord struct {
	ID         string `json:"id"`
	Ciphertext []byte `json:"ciphertext"`
	SignCount  uint32 `json:"sign_count"`
}
type User struct {
	Subject     Subject            `json:"subject"`
	Handle      []byte             `json:"handle"`
	Epoch       int64              `json:"epoch"`
	Credentials []CredentialRecord `json:"credentials"`
}
type Ceremony struct {
	IDHash      string          `json:"id_hash"`
	Subject     Subject         `json:"subject"`
	Kind        string          `json:"kind"`
	Epoch       int64           `json:"epoch"`
	SessionData json.RawMessage `json:"session_data"`
	CookieHash  string          `json:"cookie_hash"`
	CSRFHash    string          `json:"csrf_hash"`
	ExpiresAt   time.Time       `json:"expires_at"`
}
type Binding struct {
	CredentialID string `json:"credential_id"`
	Epoch        int64  `json:"epoch"`
}
type Verified struct {
	Subject      Subject
	Binding      Binding
	Registration bool
}

// VerifyFunc runs while the repository holds the current user's auth-state locks.
// It must be bounded and perform no network calls or repository recursion.
type VerifyFunc func(User, Ceremony) (CredentialRecord, error)
type Repository interface {
	Realm(context.Context) (Realm, error)
	GetUser(context.Context, Subject) (User, error)
	Begin(context.Context, Ceremony, string) error
	LoadCeremony(context.Context, string) (Ceremony, error)
	Finish(context.Context, string, string, string, VerifyFunc) (Verified, error)
	CheckBinding(context.Context, Subject, Binding) error
}
type Config struct {
	RPID     string
	Origin   string
	StateKey []byte
}
type BeginResult struct {
	CeremonyID  string          `json:"ceremony_id"`
	CSRFToken   string          `json:"csrf_token"`
	Options     json.RawMessage `json:"options"`
	CookieToken string          `json:"-"`
}

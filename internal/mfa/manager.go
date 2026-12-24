package mfa

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	wa "github.com/go-webauthn/webauthn/webauthn"
)

const ceremonyTTL = 5 * time.Minute

type Manager struct {
	repo   Repository
	engine *wa.WebAuthn
	aead   cipher.AEAD
	realm  Realm
}
type libraryUser struct {
	User
	credentials []wa.Credential
}

func (u libraryUser) WebAuthnID() []byte                   { return u.Handle }
func (u libraryUser) WebAuthnName() string                 { return u.Subject.PrincipalID }
func (u libraryUser) WebAuthnDisplayName() string          { return u.Subject.PrincipalID }
func (u libraryUser) WebAuthnCredentials() []wa.Credential { return u.credentials }

func validRPID(id string) bool {
	if id == "" || len(id) > 253 {
		return false
	}
	for _, label := range strings.Split(id, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

// ConfigRealm validates installation configuration without accessing persistent state.
func ConfigRealm(cfg Config) (Realm, error) {
	origin, err := url.Parse(cfg.Origin)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" || origin.ForceQuery || strings.Contains(cfg.Origin, "#") || origin.Fragment != "" || origin.Path != "" || origin.RawPath != "" || !validRPID(cfg.RPID) || cfg.RPID != strings.ToLower(cfg.RPID) || strings.ContainsAny(cfg.RPID, "/:?#@ \\ \t\n") || net.ParseIP(cfg.RPID) != nil || (origin.Hostname() != cfg.RPID && !strings.HasSuffix(origin.Hostname(), "."+cfg.RPID)) || (origin.Scheme != "https" && !(origin.Scheme == "http" && cfg.RPID == "localhost")) || len(cfg.StateKey) != 32 {
		return Realm{}, ErrUnavailable
	}
	keyHash := sha256.Sum256(cfg.StateKey)
	return Realm{cfg.RPID, cfg.Origin, hex.EncodeToString(keyHash[:])}, nil
}

func New(ctx context.Context, repo Repository, cfg Config) (*Manager, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if repo == nil {
		return nil, ErrUnavailable
	}
	realm, err := ConfigRealm(cfg)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cfg.StateKey)
	if err != nil {
		return nil, ErrUnavailable
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrUnavailable
	}
	stored, err := repo.Realm(ctx)
	if err != nil {
		return nil, err
	}
	if stored != realm {
		return nil, ErrUnavailable
	}
	engine, err := wa.New(&wa.Config{RPID: cfg.RPID, RPDisplayName: "Auditproof", RPOrigins: []string{cfg.Origin}, AttestationPreference: protocol.PreferNoAttestation, AuthenticatorSelection: protocol.AuthenticatorSelection{UserVerification: protocol.VerificationRequired}})
	if err != nil {
		return nil, ErrUnavailable
	}
	return &Manager{repo: repo, engine: engine, aead: aead, realm: realm}, ctx.Err()
}
func (m *Manager) Realm() Realm { return m.realm }
func hash(s string) string      { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }
func capability() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", ErrUnavailable
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func validCapability(s string) bool {
	b, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil && len(b) == 32 && base64.RawURLEncoding.EncodeToString(b) == s
}
func aad(u User, id string) []byte {
	b, _ := json.Marshal([]string{"auditproof-mfa-credential-v1", u.Subject.TenantID, u.Subject.PrincipalID, base64.RawURLEncoding.EncodeToString(u.Handle), id})
	return b
}
func (m *Manager) decode(u User) (libraryUser, error) {
	v := libraryUser{User: u}
	if len(u.Handle) != 32 || u.Epoch < 1 || len(u.Credentials) > 8 {
		return v, ErrDenied
	}
	seen := map[string]bool{}
	for _, r := range u.Credentials {
		if seen[r.ID] || len(r.Ciphertext) > MaxPayloadBytes || len(r.Ciphertext) < m.aead.NonceSize()+m.aead.Overhead() {
			return v, ErrDenied
		}
		seen[r.ID] = true
		n := m.aead.NonceSize()
		plain, err := m.aead.Open(nil, r.Ciphertext[:n], r.Ciphertext[n:], aad(u, r.ID))
		if err != nil {
			return v, ErrDenied
		}
		var c wa.Credential
		if json.Unmarshal(plain, &c) != nil || base64.RawURLEncoding.EncodeToString(c.ID) != r.ID || len(c.ID) == 0 || c.Authenticator.SignCount != r.SignCount || c.Authenticator.CloneWarning {
			return v, ErrDenied
		}
		v.credentials = append(v.credentials, c)
	}
	return v, nil
}
func (m *Manager) seal(u User, c *wa.Credential) (CredentialRecord, error) {
	if c == nil || len(c.ID) == 0 || c.Authenticator.CloneWarning {
		return CredentialRecord{}, ErrDenied
	}
	p, err := json.Marshal(c)
	if err != nil || len(p) > MaxPayloadBytes-64 {
		return CredentialRecord{}, ErrDenied
	}
	id := base64.RawURLEncoding.EncodeToString(c.ID)
	n := make([]byte, m.aead.NonceSize())
	if _, err = rand.Read(n); err != nil {
		return CredentialRecord{}, ErrUnavailable
	}
	return CredentialRecord{ID: id, Ciphertext: m.aead.Seal(n, n, p, aad(u, id)), SignCount: c.Authenticator.SignCount}, nil
}
func (m *Manager) Begin(ctx context.Context, s Subject, kind, ticket string) (BeginResult, error) {
	var out BeginResult
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if s.TenantID == "" || s.PrincipalID == "" || s.TokenHash == "" || (kind != Login && kind != Registration) || (kind == Registration && !validCapability(ticket)) || (kind == Login && ticket != "") {
		return out, ErrDenied
	}
	u, err := m.repo.GetUser(ctx, s)
	if err != nil {
		return out, err
	}
	if u.Subject != s {
		return out, ErrDenied
	}
	v, err := m.decode(u)
	if err != nil {
		return out, err
	}
	var options any
	var session *wa.SessionData
	if kind == Registration {
		if len(u.Credentials) >= 8 {
			return out, ErrCapacity
		}
		exclude := make([]protocol.CredentialDescriptor, 0, len(v.credentials))
		for _, c := range v.credentials {
			exclude = append(exclude, c.Descriptor())
		}
		options, session, err = m.engine.BeginRegistration(v, wa.WithExclusions(exclude), wa.WithCredentialParameters([]protocol.CredentialParameter{{Type: protocol.PublicKeyCredentialType, Algorithm: webauthncose.AlgES256}, {Type: protocol.PublicKeyCredentialType, Algorithm: webauthncose.AlgEdDSA}}))
	} else {
		options, session, err = m.engine.BeginLogin(v, wa.WithUserVerification(protocol.VerificationRequired))
	}
	if err != nil {
		return out, ErrDenied
	}
	out.CeremonyID, err = capability()
	if err != nil {
		return out, err
	}
	out.CSRFToken, err = capability()
	if err != nil {
		return out, err
	}
	out.CookieToken, err = capability()
	if err != nil {
		return out, err
	}
	session.Expires = time.Now().Add(ceremonyTTL)
	data, err := json.Marshal(session)
	if err != nil || len(data) > MaxPayloadBytes {
		return BeginResult{}, ErrUnavailable
	}
	out.Options, err = json.Marshal(options)
	if err != nil {
		return BeginResult{}, ErrUnavailable
	}
	c := Ceremony{IDHash: hash(out.CeremonyID), Subject: s, Kind: kind, Epoch: u.Epoch, SessionData: data, CookieHash: hash(out.CookieToken), CSRFHash: hash(out.CSRFToken), ExpiresAt: session.Expires}
	if err = ctx.Err(); err != nil {
		return BeginResult{}, err
	}
	ticketHash := ""
	if ticket != "" {
		ticketHash = hash(ticket)
	}
	if err = m.repo.Begin(ctx, c, ticketHash); err != nil {
		return BeginResult{}, err
	}
	return out, nil
}
func (m *Manager) Finish(ctx context.Context, kind, id, cookie, csrf string, payload []byte, recheck func(context.Context, Subject) error) (Verified, error) {
	var zero Verified
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if (kind != Login && kind != Registration) || !validCapability(id) || !validCapability(cookie) || !validCapability(csrf) || len(payload) == 0 || len(payload) > MaxPayloadBytes || recheck == nil {
		return zero, ErrDenied
	}
	initial, err := m.repo.LoadCeremony(ctx, hash(id))
	if err != nil {
		return zero, err
	}
	if err = recheck(ctx, initial.Subject); err != nil {
		return zero, err
	}
	verified, err := m.repo.Finish(ctx, hash(id), hash(cookie), hash(csrf), func(u User, c Ceremony) (CredentialRecord, error) {
		if err := ctx.Err(); err != nil {
			return CredentialRecord{}, err
		}
		if c.IDHash != hash(id) || c.Kind != kind || c.Subject != initial.Subject || u.Subject != c.Subject || c.Epoch != u.Epoch || c.CookieHash != hash(cookie) || c.CSRFHash != hash(csrf) || !c.ExpiresAt.After(time.Now()) || len(c.SessionData) > MaxPayloadBytes {
			return CredentialRecord{}, ErrDenied
		}
		if err := recheck(ctx, c.Subject); err != nil {
			return CredentialRecord{}, err
		}
		v, err := m.decode(u)
		if err != nil {
			return CredentialRecord{}, err
		}
		var session wa.SessionData
		if json.Unmarshal(c.SessionData, &session) != nil || !bytes.Equal(session.UserID, u.Handle) || session.UserVerification != protocol.VerificationRequired || session.RelyingPartyID != m.realm.RPID || !session.Expires.After(time.Now()) {
			return CredentialRecord{}, ErrDenied
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.realm.Origin, bytes.NewReader(payload))
		if err != nil {
			return CredentialRecord{}, ErrDenied
		}
		var credential *wa.Credential
		// Parse with the established library; enforce the configured origin literally
		// in addition to its canonical-origin validation.
		if kind == Registration {
			parsed, parseErr := protocol.ParseCredentialCreationResponseBytes(payload)
			if parseErr != nil || parsed.Response.CollectedClientData.Origin != m.realm.Origin || parsed.Response.CollectedClientData.CrossOrigin {
				return CredentialRecord{}, ErrDenied
			}
		} else {
			parsed, parseErr := protocol.ParseCredentialRequestResponseBytes(payload)
			if parseErr != nil || parsed.Response.CollectedClientData.Origin != m.realm.Origin || parsed.Response.CollectedClientData.CrossOrigin {
				return CredentialRecord{}, ErrDenied
			}
		}
		if kind == Registration {
			credential, err = m.engine.FinishRegistration(v, session, req)
		} else {
			credential, err = m.engine.FinishLogin(v, session, req)
		}
		if err != nil {
			return CredentialRecord{}, ErrDenied
		}
		if err = ctx.Err(); err != nil {
			return CredentialRecord{}, err
		}
		return m.seal(u, credential)
	})
	if err != nil {
		return zero, err
	}
	if verified.Subject != initial.Subject || verified.Registration != (kind == Registration) {
		return zero, ErrDenied
	}
	if err = ctx.Err(); err != nil {
		return zero, err
	}
	if err = recheck(ctx, verified.Subject); err != nil {
		return zero, err
	}
	return verified, nil
}
func (m *Manager) CheckBinding(ctx context.Context, s Subject, b Binding) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.TenantID == "" || s.PrincipalID == "" || s.TokenHash == "" || b.Epoch < 1 || b.CredentialID == "" {
		return ErrDenied
	}
	return m.repo.CheckBinding(ctx, s, b)
}

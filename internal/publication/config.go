package publication

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

const ConfigFormat = "auditproof-runtime-trust-v1"

type TenantConfig struct {
	TenantID           string       `json:"tenant_id"`
	JournalDir         string       `json:"journal_dir"`
	GenesisStateSHA256 string       `json:"genesis_state_sha256"`
	PolicyPath         string       `json:"policy_path"`
	PolicySHA256       string       `json:"policy_sha256"`
	MinimumRetention   time.Time    `json:"minimum_retention"`
	MaxAgeSeconds      int64        `json:"max_age_seconds"`
	FutureSkewSeconds  int64        `json:"future_skew_seconds"`
	Vault              vault.Config `json:"vault"`
}
type RuntimeConfig struct {
	Format  string         `json:"format"`
	Tenants []TenantConfig `json:"tenants"`
}

func LoadConfig(path string) (RuntimeConfig, error) {
	b, e := ReadPublicFile(path, 256<<10)
	if e != nil {
		return RuntimeConfig{}, ErrInvalid
	}
	var c RuntimeConfig
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || c.Format != ConfigFormat || len(c.Tenants) < 1 || len(c.Tenants) > 32 {
		return RuntimeConfig{}, ErrInvalid
	}
	var more any
	if d.Decode(&more) != io.EOF {
		return RuntimeConfig{}, ErrInvalid
	}
	// Reject duplicate JSON keys using the existing strict canonical data parser.
	if _, e = ledger.ValidateInput("config", ledger.Input{ID: "config", Actor: "operator", Action: "configure", Resource: "trust", Data: b}); e != nil {
		return RuntimeConfig{}, ErrInvalid
	}
	seen := map[string]bool{}
	for _, v := range c.Tenants {
		if ledger.ValidateTenant(v.TenantID) != nil || seen[v.TenantID] || v.Vault.TenantID != v.TenantID || !validSHA(v.GenesisStateSHA256) || !validSHA(v.PolicySHA256) || v.PolicyPath == "" || v.JournalDir == "" || v.MaxAgeSeconds < 1 || v.MaxAgeSeconds > 86400 || v.FutureSkewSeconds < 0 || v.FutureSkewSeconds > 300 || v.MinimumRetention.IsZero() || v.MinimumRetention.Location() != time.UTC || v.MinimumRetention.Nanosecond() != 0 {
			return RuntimeConfig{}, ErrInvalid
		}
		seen[v.TenantID] = true
	}
	return c, nil
}
func (c RuntimeConfig) Tenant(tenant string) (TenantConfig, error) {
	for _, v := range c.Tenants {
		if v.TenantID == tenant {
			return v, nil
		}
	}
	return TenantConfig{}, ErrInvalid
}
func (c TenantConfig) Policy() (truststate.Policy, error) {
	ring, e := signer.LoadKeyring(c.PolicyPath, c.PolicySHA256)
	if e != nil || ring.TenantID != c.TenantID {
		return truststate.Policy{}, ErrTrust
	}
	return truststate.Policy{Keyring: ring, Now: time.Now().UTC(), MaxAge: time.Duration(c.MaxAgeSeconds) * time.Second, MaxFutureSkew: time.Duration(c.FutureSkewSeconds) * time.Second}, nil
}
func (c TenantConfig) Journal() LocalJournal {
	return LocalJournal{Dir: c.JournalDir, TenantID: c.TenantID, GenesisStateSHA256: c.GenesisStateSHA256}
}
func NewProviders(ctx context.Context, c RuntimeConfig) (Providers, error) {
	out := Providers{}
	for _, v := range c.Tenants {
		policy, e := v.Policy()
		if e != nil {
			return nil, e
		}
		verifier, e := vault.NewVerifier(ctx, v.Vault)
		if e != nil {
			return nil, ErrTrust
		}
		out[v.TenantID] = &Provider{Journal: v.Journal(), Custody: verifier, Keyring: policy.Keyring, MinimumRetention: v.MinimumRetention, MaxAge: policy.MaxAge, MaxFutureSkew: policy.MaxFutureSkew}
	}
	return out, nil
}

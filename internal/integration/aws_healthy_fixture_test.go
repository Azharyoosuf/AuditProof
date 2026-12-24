package integration_test

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

// These opt-in tests are only for an explicitly approved disposable fixture.
// Publisher admissions are persisted before cloud calls, including failed calls.
type healthyAWSInput struct {
	Vault               vault.Config      `json:"vault"`
	PublisherProfile    string            `json:"publisher_profile"`
	RetainUntil         time.Time         `json:"retain_until"`
	Inventory           string            `json:"inventory"`
	MaxPublications     int               `json:"max_publications"`
	MaxBytes            int               `json:"max_bytes"`
	RecoveredReferences []vault.Reference `json:"recovered_references,omitempty"`
}
type healthyAdmission struct {
	Key       string           `json:"key"`
	SHA       string           `json:"sha256"`
	Bytes     int              `json:"bytes"`
	Reference *vault.Reference `json:"reference,omitempty"`
}
type healthyBudget struct {
	custody    publication.Custody
	config     vault.Config
	until      time.Time
	path       string
	admissions []healthyAdmission
	bytes      int
	maxCalls   int
	maxBytes   int
}

func (b *healthyBudget) Publish(ctx context.Context, a vault.Artifact, until time.Time) (vault.Reference, error) {
	if b.maxCalls < 1 || b.maxCalls > 20 || b.maxBytes < 1 || b.maxBytes > 2<<20 || !until.Equal(b.until) || a.TenantID != b.config.TenantID || len(b.admissions) >= b.maxCalls || len(a.Bytes) == 0 || len(a.Bytes) > b.maxBytes-b.bytes {
		return vault.Reference{}, errors.New("healthy fixture publish budget or scope exceeded")
	}
	key, err := vault.ObjectKey(b.config, a)
	if err != nil {
		return vault.Reference{}, err
	}
	b.admissions = append(b.admissions, healthyAdmission{Key: key, SHA: a.SHA256, Bytes: len(a.Bytes)})
	b.bytes += len(a.Bytes)
	if err = b.save(); err != nil {
		return vault.Reference{}, err
	}
	ref, err := b.custody.Publish(ctx, a, until)
	if err != nil {
		return vault.Reference{}, err
	}
	b.admissions[len(b.admissions)-1].Reference = &ref
	if err = b.save(); err != nil {
		return vault.Reference{}, err
	}
	return ref, nil
}
func (b *healthyBudget) save() error {
	raw, err := json.MarshalIndent(b.admissions, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(b.path), ".healthy-admissions-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = f.Chmod(0600); err != nil {
		return err
	}
	if _, err = f.Write(raw); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), b.path); err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(b.path))
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func healthyClaimInventory(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.Write([]byte("[]\n")); err != nil {
		return err
	}
	return f.Sync()
}

func healthyExportJournal(t *testing.T, source, destination string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		t.Fatal("create healthy export parent")
	}
	backup63CopyTree(t, source, destination)
}
func (b *healthyBudget) Verify(ctx context.Context, r vault.Reference, sha string, until time.Time) ([]byte, error) {
	return b.custody.Verify(ctx, r, sha, until)
}

func TestAWSHealthyDeploymentFixture(t *testing.T) {
	if os.Getenv("AUDITPROOF_AWS_HEALTHY_APPROVED") != "1" {
		t.Skip("requires explicit bounded live-AWS fixture approval")
	}
	dir := os.Getenv("AUDITPROOF_LINUX64_DIR")
	if err := linux64ValidateRoot(dir); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(os.Getenv("AUDITPROOF_AWS_HEALTHY_INPUT"))
	if err != nil {
		t.Fatal("read private healthy fixture input")
	}
	var input healthyAWSInput
	if json.Unmarshal(raw, &input) != nil || input.Vault.Profile != "verifier" || input.PublisherProfile != "publisher" || !strings.Contains(input.Vault.Prefix, "/v1/healthy-") || input.Inventory == "" || input.MaxPublications < 1 || input.MaxPublications > 20 || input.MaxBytes < 1 || input.MaxBytes > 2<<20 {
		t.Fatal("invalid healthy fixture scope")
	}
	remaining := time.Until(input.RetainUntil)
	if input.RetainUntil.Location() != time.UTC || input.RetainUntil.Nanosecond() != 0 || remaining < 47*time.Hour+45*time.Minute || remaining > 48*time.Hour {
		t.Fatal("retention outside approved 48-hour window")
	}
	if err = healthyClaimInventory(input.Inventory); err != nil {
		t.Fatal("refuse reused or unwritable cloud admission inventory")
	}
	f := newRecoveryFixture(t)
	if input.Vault.TenantID != f.Tenant {
		t.Fatal("fixture tenant mismatch")
	}
	genesis, err := f.Journal.Current(f.Ctx, f.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	pc := input.Vault
	pc.Profile = input.PublisherProfile
	publisher, err := vault.NewPublisher(f.Ctx, pc)
	if err != nil {
		t.Fatal("publisher configuration", err)
	}
	verifier, err := vault.NewVerifier(f.Ctx, input.Vault)
	if err != nil {
		t.Fatal("verifier configuration", err)
	}
	if err = publisher.Preflight(f.Ctx); err != nil {
		t.Fatal("publisher preflight", err)
	}
	if err = verifier.Preflight(f.Ctx); err != nil {
		t.Fatal("verifier preflight", err)
	}
	custody := &healthyBudget{custody: publication.S3Custody{Publisher: publisher, Verifier: verifier}, config: pc, until: input.RetainUntil, path: input.Inventory, maxCalls: input.MaxPublications, maxBytes: input.MaxBytes}
	journal := publication.LocalJournal{Dir: filepath.Join(f.Root, "aws-accepted"), TenantID: f.Tenant, GenesisStateSHA256: f.GenesisStateSHA}
	receiptSHA, err := receipts.Digest(genesis.Receipt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = publication.Bootstrap(f.Ctx, journal, custody, genesis.State, genesis.Receipt, f.Policy, f.GenesisStateSHA, receiptSHA, input.RetainUntil); err != nil {
		t.Fatal("real AWS genesis bootstrap", err)
	}
	f.Journal = journal
	f.Until = input.RetainUntil
	f.Provider = &publication.Provider{Journal: journal, Custody: verifier, Keyring: f.Policy.Keyring, MinimumRetention: f.Until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	f.Server, err = httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, Credentials: []httpapi.Credential{{TenantID: f.Tenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-integration-writer")}}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	event := f.Append(t, "healthy-deployment-one")
	f.Sign(t, true)
	worker := f.Worker(strings.Repeat("c", 64))
	worker.Custody = custody
	worker.LeaseTTL = 2 * time.Minute
	accepted, err := worker.RunOnce(f.Ctx)
	if err != nil {
		t.Fatal("real AWS event publication", err)
	}
	if accepted.State.Checkpoint.RecordCount != 1 || accepted.State.Checkpoint.HeadHash != event.HashChain {
		t.Fatal("retained event identity mismatch")
	}
	events, pending, complete := f.Counts(t)
	if events != 1 || pending != 0 || complete != 1 {
		t.Fatal("publication accounting mismatch")
	}
	write := func(name string, body []byte) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	copiedJournal := filepath.Join(dir, "trust", "accepted")
	healthyExportJournal(t, journal.Dir, copiedJournal)
	ring, err := truststate.EncodeKeyring(f.Policy.Keyring)
	if err != nil {
		t.Fatal(err)
	}
	policyPath := write("trust/keyring.json", ring)
	policySHA, err := truststate.KeyringDigest(f.Policy.Keyring)
	if err != nil {
		t.Fatal(err)
	}
	cfg := publication.RuntimeConfig{Format: publication.ConfigFormat, Tenants: []publication.TenantConfig{{TenantID: f.Tenant, JournalDir: copiedJournal, GenesisStateSHA256: f.GenesisStateSHA, PolicyPath: policyPath, PolicySHA256: policySHA, MinimumRetention: f.Until, MaxAgeSeconds: 3600, FutureSkewSeconds: 5, Vault: input.Vault}}}
	raw, err = json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	write("runtime-trust.json", raw)
	auth := fin45Server(t, f)
	authRaw, err := os.ReadFile(auth.policy)
	if err != nil {
		t.Fatal(err)
	}
	write("auth/auth.json", authRaw)
	write("auth/public.key", []byte(base64.RawURLEncoding.EncodeToString(f.Private.Public().(ed25519.PublicKey))))
	cert, key, _ := deploy61Certificate(t)
	write("server-cert.pem", cert)
	write("private/tls-key.pem", key)
	write("private/database-url", []byte(f.AppURL))
	write("private/probe-token", []byte("fin45-auditor"))
	write("private/writer-token", []byte("fin45-legacy"))
	write("separate-signer/private.key", []byte(base64.RawURLEncoding.EncodeToString(f.Private)))
	metadata := map[string]any{"tenant_id": f.Tenant, "event_id": event.ID, "record_count": int64(1), "head_hash": event.HashChain, "min_cycle": accepted.State.Checkpoint.Sequence, "policy_sha256": policySHA, "publication_pending": pending, "publication_completions": complete, "admitted_calls": len(custody.admissions), "admitted_bytes": custody.bytes, "retain_until": input.RetainUntil}
	raw, err = json.Marshal(metadata)
	if err != nil {
		t.Fatal(err)
	}
	write("expected.json", raw)
	write("ready", []byte("ready\n"))
	deadline := time.Now().Add(150 * time.Second)
	for time.Now().Before(deadline) {
		if info, e := os.Lstat(filepath.Join(dir, "done")); e == nil && info.Mode().IsRegular() {
			// Prove denied API requests did not append or alter publication accounting.
			n, p, c := f.Counts(t)
			if n != 1 || p != 0 || c != 1 {
				t.Fatal("negative checks changed durable state")
			}
			t.Log("real AWS retained one-event fixture and unchanged final accounting verified")
			return
		}
		if f.Ctx.Err() != nil {
			t.Fatal("healthy fixture context expired")
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("healthy deployment driver did not complete")
}

func TestAWSHealthyVerifierOnly(t *testing.T) {
	path := os.Getenv("AUDITPROOF_AWS_VERIFY_CONFIG")
	if path == "" {
		t.Skip("requires approved verifier-only live-AWS configuration")
	}
	deadline := time.Minute
	if configured := os.Getenv("AUDITPROOF_AWS_VERIFY_DEADLINE"); configured != "" {
		var err error
		deadline, err = time.ParseDuration(configured)
		if err != nil || deadline < time.Second || deadline > time.Minute {
			t.Fatal("invalid diagnostic deadline")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	cfg, err := publication.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	providers, err := publication.NewProviders(ctx, cfg)
	if err != nil {
		t.Fatal("verifier-only configuration rejected", err)
	}
	if len(cfg.Tenants) != 1 || cfg.Tenants[0].Vault.Profile != "verifier" {
		t.Fatal("unexpected verifier configuration")
	}
	started := time.Now()
	view, err := providers.Load(ctx, cfg.Tenants[0].TenantID)
	t.Logf("retained load duration=%s deadline_exceeded=%v", time.Since(started), errors.Is(err, context.DeadlineExceeded))
	if err != nil {
		t.Fatal("verifier-only readback", err)
	}
	if view.Accepted.State.Checkpoint.RecordCount != 1 {
		t.Fatal("verifier-only record count")
	}
}

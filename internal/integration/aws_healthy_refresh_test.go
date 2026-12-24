package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
	"github.com/jackc/pgx/v5"
)

// Refresh only this source-known synthetic fixture; never sign arbitrary tenant data.
type healthyRefreshCustody struct {
	budget   *healthyBudget
	verifier publication.CustodyVerifier
	current  publication.Accepted
	minimum  time.Time
}

func (c healthyRefreshCustody) Verify(ctx context.Context, r vault.Reference, sha string, until time.Time) ([]byte, error) {
	return c.verifier.Verify(ctx, r, sha, until)
}
func (c healthyRefreshCustody) Publish(ctx context.Context, a vault.Artifact, until time.Time) (vault.Reference, error) {
	if !until.Equal(c.minimum) {
		return vault.Reference{}, errors.New("refresh minimum changed")
	}
	if a.Kind == "keyring" {
		for _, ref := range c.current.References {
			if ref.Kind != "keyring" || ref.SHA256 != a.SHA256 {
				continue
			}
			body, err := c.verifier.Verify(ctx, ref.Reference, a.SHA256, c.minimum)
			if err != nil || !bytes.Equal(body, a.Bytes) {
				return vault.Reference{}, errors.New("existing keyring not verified")
			}
			return ref.Reference, nil
		}
		return vault.Reference{}, errors.New("existing keyring missing")
	}
	if a.Kind != "state" && a.Kind != "result" {
		return vault.Reference{}, errors.New("only two new heartbeat artifacts allowed")
	}
	return c.budget.Publish(ctx, a, c.budget.until)
}
func TestAWSHealthyRefreshFixture(t *testing.T) { healthyResumeFixture(t, false) }
func TestAWSHealthyRecoverFixture(t *testing.T) { healthyResumeFixture(t, true) }
func healthyResumeFixture(t *testing.T, recoverOnly bool) {
	flag := "AUDITPROOF_AWS_REFRESH"
	if recoverOnly {
		flag = "AUDITPROOF_AWS_RECOVER"
	}
	if os.Getenv("AUDITPROOF_AWS_HEALTHY_APPROVED") != "1" || os.Getenv(flag) != "1" {
		t.Skip("requires explicitly approved synthetic checkpoint continuation")
	}
	root := os.Getenv("AUDITPROOF_LINUX64_DIR")
	if root != "/var/lib/auditproof-api" {
		t.Fatal("unexpected continuation root")
	}
	raw, err := os.ReadFile(os.Getenv("AUDITPROOF_AWS_HEALTHY_INPUT"))
	if err != nil {
		t.Fatal(err)
	}
	var input healthyAWSInput
	if json.Unmarshal(raw, &input) != nil || !strings.Contains(input.Vault.Prefix, "/v1/healthy-") || (!recoverOnly && (input.MaxPublications != 2 || input.MaxBytes < 1 || input.MaxBytes > 2<<20)) || (recoverOnly && (input.MaxPublications != 0 || (len(input.RecoveredReferences) != 2 && len(input.RecoveredReferences) != 4))) {
		t.Fatal("invalid two-object continuation scope")
	}
	if left := time.Until(input.RetainUntil); !recoverOnly && (left < 47*time.Hour+45*time.Minute || left > 48*time.Hour) {
		t.Fatal("invalid new-object retention")
	}
	if err = healthyClaimInventory(input.Inventory); err != nil {
		t.Fatal("refresh inventory already used")
	}
	cfg, err := publication.LoadConfig(filepath.Join(root, "runtime-trust.json"))
	if err != nil || len(cfg.Tenants) != 1 {
		t.Fatal("continuation config", err)
	}
	tenant := cfg.Tenants[0]
	if tenant.TenantID != "synthetic-pipeline" || tenant.Vault != input.Vault || input.PublisherProfile != "publisher" || tenant.MaxAgeSeconds != 3600 {
		t.Fatal("continuation target/policy changed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	journal := tenant.Journal()
	current, err := journal.Current(ctx, tenant.TenantID)
	if err != nil || current.Result == nil || current.State.Checkpoint.Sequence != 2 || current.State.Checkpoint.RecordCount != 1 {
		t.Fatal("expected original one-event checkpoint", err)
	}
	policy, err := tenant.Policy()
	if err != nil {
		t.Fatal(err)
	}
	private := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x56}, 32))
	if len(policy.Keyring.Keys) != 1 || policy.Keyring.Keys[0].PublicKey != base64.RawURLEncoding.EncodeToString(private.Public().(ed25519.PublicKey)) {
		t.Fatal("not source-known synthetic signing key")
	}
	dsn, err := os.ReadFile(filepath.Join(root, "private/database-url"))
	if err != nil {
		t.Fatal(err)
	}
	appURL, err := url.Parse(string(dsn))
	if err != nil || !strings.HasPrefix(appURL.User.Username(), "ap_rec_app_") {
		t.Fatal("not isolated synthetic DB identity")
	}
	f := &recoveryFixture{Ctx: ctx, Tenant: tenant.TenantID, Root: root, AppURL: string(dsn), Journal: journal, Policy: policy, Private: private, Until: tenant.MinimumRetention, GenesisStateSHA: tenant.GenesisStateSHA256}
	f.App, err = ledger.New(ctx, f.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer f.App.Close()
	password, _ := appURL.User.Password()
	suffix := strings.TrimPrefix(appURL.User.Username(), "ap_rec_app_")
	roleURL := func(role string) string {
		u := *appURL
		u.User = url.UserPassword("ap_rec_"+role+"_"+suffix, password)
		return u.String()
	}
	f.Reader, err = ledger.NewReader(ctx, roleURL("reader"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Reader.Close()
	f.Publisher, err = ledger.NewPublisher(ctx, roleURL("pub"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Publisher.Close()
	adminURL, err := url.Parse(os.Getenv("AUDITPROOF_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	adminURL.Path = appURL.Path
	f.Admin, err = pgx.Connect(ctx, adminURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer f.Admin.Close(context.Background())
	genesisRaw, err := os.ReadFile(filepath.Join(journal.Dir, "accepted-"+tenant.GenesisStateSHA256+".json"))
	if err != nil {
		t.Fatal(err)
	}
	genesis, err := publication.DecodeAccepted(genesisRaw)
	if err != nil {
		t.Fatal(err)
	}
	f.Source = signer.LocalStore{Dir: filepath.Join(t.TempDir(), "public-results")}
	if err = f.Source.Initialize(ctx, genesis.State); err != nil {
		t.Fatal(err)
	}
	if err = f.Source.CommitResult(ctx, current.PreviousStateSHA256, *current.Result); err != nil {
		t.Fatal(err)
	}
	verifier, err := vault.NewVerifier(ctx, input.Vault)
	if err != nil {
		t.Fatal(err)
	}
	expectedCompletions := int64(2)
	// Restore the already-pinned historical heartbeat before issuing a fresh one.
	// Historical verification here never enables the live API.
	if (!recoverOnly && len(input.RecoveredReferences) > 0) || (recoverOnly && len(input.RecoveredReferences) == 4) {
		historicalRefs := input.RecoveredReferences
		if recoverOnly {
			historicalRefs = historicalRefs[:2]
		}
		restored := healthyRecoverAccepted(t, ctx, current, historicalRefs, verifier, tenant.MinimumRetention)
		events, e := f.Reader.ReaderSnapshot(ctx, f.Tenant, 10000, 16<<20)
		if e != nil {
			t.Fatal(e)
		}
		if e = publication.ValidateHistory(restored, events, policy, false); e != nil {
			t.Fatal("historical continuation", e)
		}
		previous, e := truststate.Digest(current.State)
		if e != nil {
			t.Fatal(e)
		}
		if e = journal.CompareAndSwap(ctx, f.Tenant, previous, restored); e != nil {
			t.Fatal(e)
		}
		recovery := f.Worker(strings.Repeat("e", 64))
		recovery.Custody = healthyReadOnlyCustody{verifier}
		recovery.LeaseTTL = 2 * time.Minute
		if _, e = recovery.RunOnce(ctx); e != nil {
			t.Fatal("historical floor reconciliation", e)
		}
		if e = f.Source.CommitResult(ctx, restored.PreviousStateSHA256, *restored.Result); e != nil {
			t.Fatal(e)
		}
		current = restored
		expectedCompletions = 3
	}
	worker := f.Worker(strings.Repeat("d", 64))
	var budget *healthyBudget
	if recoverOnly {
		recoveryRefs := input.RecoveredReferences
		if len(recoveryRefs) == 4 {
			recoveryRefs = recoveryRefs[2:]
		}
		next := healthyRecoverAccepted(t, ctx, current, recoveryRefs, verifier, tenant.MinimumRetention)
		events, e := f.Reader.ReaderSnapshot(ctx, f.Tenant, 10000, 16<<20)
		if e != nil {
			t.Fatal(e)
		}
		if e = publication.ValidateHistory(next, events, policy, true); e != nil {
			t.Fatal("recovered live history policy", e)
		}
		previous, e := truststate.Digest(current.State)
		if e != nil {
			t.Fatal(e)
		}
		if e = journal.CompareAndSwap(ctx, f.Tenant, previous, next); e != nil {
			t.Fatal("recover pinned accepted state", e)
		}
		worker.Custody = healthyReadOnlyCustody{verifier}
	} else {
		f.Sign(t, false)
		pc := input.Vault
		pc.Profile = input.PublisherProfile
		pub, e := vault.NewPublisher(ctx, pc)
		if e != nil {
			t.Fatal(e)
		}
		budget = &healthyBudget{custody: publication.S3Custody{Publisher: pub, Verifier: verifier}, config: pc, until: input.RetainUntil, path: input.Inventory, maxCalls: 2, maxBytes: input.MaxBytes}
		worker.Custody = healthyRefreshCustody{budget: budget, verifier: verifier, current: current, minimum: tenant.MinimumRetention}
	}
	worker.LeaseTTL = 2 * time.Minute
	accepted, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatal("fresh heartbeat", err)
	}
	n, p, c := f.Counts(t)
	if n != 1 || p != 0 || c != expectedCompletions || accepted.State.Checkpoint.Sequence != current.State.Checkpoint.Sequence+1 || accepted.State.Checkpoint.RecordCount != 1 || accepted.State.Checkpoint.HeadHash != current.State.Checkpoint.HeadHash || (!recoverOnly && len(budget.admissions) != 2) {
		t.Fatal("heartbeat changed events or accounting")
	}
	expectedPath := filepath.Join(root, "expected.json")
	raw, err = os.ReadFile(expectedPath)
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string]any
	if json.Unmarshal(raw, &expected) != nil {
		t.Fatal("invalid expected state")
	}
	expected["min_cycle"] = accepted.State.Checkpoint.Sequence
	expected["publication_completions"] = c
	raw, err = json.Marshal(expected)
	if err != nil || os.WriteFile(expectedPath, raw, 0600) != nil {
		t.Fatal("record refreshed floor")
	}
	healthySignerOracle(t, root, []byte(base64.RawURLEncoding.EncodeToString(private)))
	// The restored audit state is immutable; local test transport credentials
	// are regenerated because their one-hour lifetime may expire during a pause.
	cert, tlsKey, _ := deploy61Certificate(t)
	if err = os.WriteFile(filepath.Join(root, "server-cert.pem"), cert, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, "private", "tls-key.pem"), tlsKey, 0600); err != nil {
		t.Fatal(err)
	}
	healthyProbeAssets(t, ctx, root, tenant.TenantID, cert)
	if err = os.WriteFile(filepath.Join(root, "ready"), []byte("fresh heartbeat\n"), 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(150 * time.Second)
	for time.Now().Before(deadline) {
		if info, e := os.Lstat(filepath.Join(root, "done")); e == nil && info.Mode().IsRegular() {
			n, p, c = f.Counts(t)
			if n != 1 || p != 0 || c != expectedCompletions {
				t.Fatal("negative requests changed heartbeat accounting")
			}
			if recoverOnly {
				t.Log("read-only recovery of pinned heartbeat; unchanged events; no uploads")
			} else {
				t.Log("genuine fresh heartbeat; events unchanged; two new retained objects")
			}
			return
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("continuation driver did not finish")
}

// The recover lane cannot upload, even if worker behavior unexpectedly changes.
type healthyReadOnlyCustody struct{ publication.CustodyVerifier }

func (healthyReadOnlyCustody) Publish(context.Context, vault.Artifact, time.Time) (vault.Reference, error) {
	return vault.Reference{}, errors.New("read-only recovery forbids publication")
}
func healthyRecoverAccepted(t *testing.T, ctx context.Context, current publication.Accepted, refs []vault.Reference, v publication.CustodyVerifier, minimum time.Time) publication.Accepted {
	t.Helper()
	next := publication.Accepted{Format: publication.Format, Receipt: current.Receipt}
	var err error
	next.PreviousStateSHA256, err = truststate.Digest(current.State)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]publication.ArtifactRef{}
	for _, r := range current.References {
		if r.Kind == "keyring" || r.Kind == "receipt" {
			all[r.Kind] = r
		}
	}
	for _, r := range refs {
		if (r.Kind != "state" && r.Kind != "result") || all[r.Kind].Kind != "" {
			t.Fatal("unexpected recovered artifact")
		}
		body, e := v.Verify(ctx, r, r.SHA256, minimum)
		if e != nil {
			t.Fatal("pinned retained recovery", e)
		}
		if r.Kind == "state" {
			next.State, e = truststate.Decode(body)
		} else {
			var result signer.Result
			result, e = signer.DecodeResult(body)
			next.Result = &result
		}
		if e != nil {
			t.Fatal(e)
		}
		all[r.Kind] = publication.ArtifactRef{Kind: r.Kind, SHA256: r.SHA256, Reference: r}
	}
	for _, kind := range []string{"result", "keyring", "receipt", "state"} {
		r, ok := all[kind]
		if !ok {
			t.Fatal("incomplete recovered manifest")
		}
		next.References = append(next.References, r)
	}
	if next.State.Checkpoint.Sequence != current.State.Checkpoint.Sequence+1 || next.State.Checkpoint.RecordCount != 1 || next.State.Checkpoint.HeadHash != current.State.Checkpoint.HeadHash {
		t.Fatal("unexpected recovered checkpoint")
	}
	if err = publication.VerifyAccepted(ctx, next, v, minimum); err != nil {
		t.Fatal("recovered manifest", err)
	}
	return next
}
func healthySignerOracle(t *testing.T, root string, body []byte) {
	t.Helper()
	dir := filepath.Join(root, "separate-signer")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "private.key"), body, 0600); err != nil {
		t.Fatal(err)
	}
}

func healthyProbeAssets(t *testing.T, ctx context.Context, root, tenant string, cert []byte) {
	t.Helper()
	private := filepath.Join(root, "private")
	for _, dir := range []string{private, filepath.Join(root, "auth")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	token := strings.Repeat("healthy-readiness-probe-", 3)
	for name, body := range map[string][]byte{"probe-ca.pem": cert, "cli-probe-token": []byte(token)} {
		if err := os.WriteFile(filepath.Join(private, name), body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := httpapi.UpdatePolicyFile(ctx, filepath.Join(root, "auth", "auth.json"), func(p *httpapi.AuthFile) error {
		hash := httpapi.TokenHash(token)
		for _, c := range p.Credentials {
			if c.TokenHash == hash {
				return nil
			}
		}
		p.Credentials = append(p.Credentials, httpapi.Credential{TenantID: tenant, Role: "reader", TokenHash: hash})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

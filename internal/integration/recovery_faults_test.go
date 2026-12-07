package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
	"github.com/jackc/pgx/v5"
)

func faultCounts(t *testing.T, f *recoveryFixture, events, pending, completed int64) {
	t.Helper()
	a, b, c := f.Counts(t)
	if a != events || b != pending || c != completed {
		t.Fatalf("durable counts events/pending/completed: got %d/%d/%d want %d/%d/%d", a, b, c, events, pending, completed)
	}
}
func faultCurrent(t *testing.T, f *recoveryFixture) publication.Accepted {
	t.Helper()
	a, e := f.Journal.Current(f.Ctx, f.Tenant)
	if e != nil {
		t.Fatal(e)
	}
	return a
}
func faultUnchanged(t *testing.T, f *recoveryFixture, before publication.Accepted) {
	t.Helper()
	a, e := publication.EncodeAccepted(before)
	if e != nil {
		t.Fatal(e)
	}
	b, e := publication.EncodeAccepted(faultCurrent(t, f))
	if e != nil || !bytes.Equal(a, b) {
		t.Fatal("failed operation changed accepted state or exact artifact references", e)
	}
}
func faultStatus(t *testing.T, f *recoveryFixture, valid bool) {
	t.Helper()
	r := integrationRequest(f.Server, "GET", "/api/status", "")
	var s struct {
		Verification struct {
			Valid bool `json:"valid"`
		} `json:"verification"`
		Independent bool `json:"independent_custody_verified"`
	}
	if e := json.Unmarshal(r.Body.Bytes(), &s); e != nil {
		t.Fatal(e)
	}
	// A structurally broken database chain fails the bounded reader itself and
	// returns a sanitized 503, rather than a 200 status containing valid:false.
	if (r.Code != 200 && (valid || r.Code != http.StatusServiceUnavailable)) || s.Verification.Valid != valid || s.Independent {
		t.Fatalf("status validity/independence mismatch: status %d body %s", r.Code, r.Body.String())
	}
}
func faultRefuses(t *testing.T, f *recoveryFixture) {
	t.Helper()
	faultStatus(t, f, false)
	for _, request := range []struct{ method, path, body string }{{"POST", "/api/events", `{"id":"refused-fault-event","actor":"fixture","action":"append","resource":"fixture","data":{}}`}, {"GET", "/api/export", ""}} {
		r := integrationRequest(f.Server, request.method, request.path, request.body)
		if r.Code != http.StatusConflict && r.Code != http.StatusServiceUnavailable {
			t.Fatalf("required trust not refused: %s status %d", request.path, r.Code)
		}
	}
}
func faultExport(t *testing.T, f *recoveryFixture, count int) {
	t.Helper()
	r := integrationRequest(f.Server, "GET", "/api/export", "")
	var b publication.Bundle
	if e := json.Unmarshal(r.Body.Bytes(), &b); e != nil || r.Code != 200 || len(b.Events) != count {
		t.Fatalf("retained export count/status mismatch: %d %v", r.Code, e)
	}
	if e := publication.VerifyBundle(b, f.Tenant, f.Policy.Keyring, b.Accepted.State.Checkpoint.Sequence); e != nil {
		t.Fatal("offline exported evidence", e)
	}
	current, _ := publication.EncodeAccepted(faultCurrent(t, f))
	exported, _ := publication.EncodeAccepted(b.Accepted)
	if !bytes.Equal(current, exported) {
		t.Fatal("export changed signed state/receipt or exact version references")
	}
}

// Only uploads fail here: old retained references remain readable. This
// distinguishes a write outage from the shared fixture's complete read outage.
type faultWriteOutage struct{ *recoveryCustody }

func (c faultWriteOutage) Publish(context.Context, vault.Artifact, time.Time) (vault.Reference, error) {
	return vault.Reference{}, vault.ErrUnavailable
}

func TestRecoveryFaultF1CustodyOutages(t *testing.T) {
	f := newRecoveryFixture(t)
	f.Append(t, "custody-pending")
	frozen := f.Sign(t, true)
	before := faultCurrent(t, f)
	writes := f.Custody.Writes()
	worker := f.Worker(strings.Repeat("a", 64))
	worker.Custody = faultWriteOutage{f.Custody}
	if _, e := worker.RunOnce(f.Ctx); e == nil {
		t.Fatal("write outage completed publication")
	}
	faultCounts(t, f, 1, 1, 0)
	faultUnchanged(t, f, before)
	if f.Custody.Writes() != writes {
		t.Fatal("write outage created retained artifacts")
	}
	// Read outage must also deny intake/export and never claim verification.
	f.Custody.SetUnavailable(true)
	faultRefuses(t, f)
	if _, e := f.Worker(strings.Repeat("b", 64)).RunOnce(f.Ctx); e == nil {
		t.Fatal("read outage completed publication")
	}
	faultCounts(t, f, 1, 1, 0)
	faultUnchanged(t, f, before)
	f.Custody.SetUnavailable(false)
	accepted, e := f.Worker(strings.Repeat("c", 64)).RunOnce(f.Ctx)
	if e != nil {
		t.Fatal("restored custody recovery", e)
	}
	if integrationStateSHA(t, accepted.State) != integrationStateSHA(t, frozen.State) || accepted.Result == nil {
		t.Fatal("recovery changed frozen signer result")
	}
	faultCounts(t, f, 1, 0, 1)
	faultStatus(t, f, true)
	faultExport(t, f, 1)
	if _, e = f.Worker(strings.Repeat("d", 64)).RunOnce(f.Ctx); !errors.Is(e, publication.ErrPending) {
		t.Fatal("retry must await a new signing result", e)
	}
	faultCounts(t, f, 1, 0, 1)
}

// Test-only bounded HTTP transport for PUBLIC frozen signer results. Neither
// endpoint nor client receives a private key, and it is never a runtime fallback.
type faultHTTPSource struct {
	endpoint string
	client   *http.Client
}

func (s faultHTTPSource) Result(previous, policy string) (signer.Result, error) {
	u := s.endpoint + "?previous=" + url.QueryEscape(previous) + "&policy=" + url.QueryEscape(policy)
	response, e := s.client.Get(u)
	if e != nil {
		return signer.Result{}, publication.ErrTrust
	}
	defer response.Body.Close()
	if response.StatusCode == 404 {
		return signer.Result{}, signer.ErrMissing
	}
	if response.StatusCode != 200 {
		return signer.Result{}, publication.ErrTrust
	}
	b, e := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if e != nil {
		return signer.Result{}, e
	}
	return signer.DecodeResult(b)
}
func TestRecoveryFaultF2SignerMissingAndIdleRenewal(t *testing.T) {
	t.Run("missing-public-result", func(t *testing.T) {
		f := newRecoveryFixture(t)
		f.Append(t, "signer-pending")
		before := faultCurrent(t, f)
		writes := f.Custody.Writes()
		var unavailable atomic.Bool
		endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if unavailable.Load() {
				http.Error(w, "synthetic signer outage", 503)
				return
			}
			result, e := f.Source.Result(r.URL.Query().Get("previous"), r.URL.Query().Get("policy"))
			if e != nil {
				http.NotFound(w, r)
				return
			}
			b, e := signer.EncodeResult(result)
			if e != nil {
				w.WriteHeader(500)
				return
			}
			_, _ = w.Write(b)
		}))
		defer endpoint.Close()
		worker := f.Worker(strings.Repeat("e", 64))
		worker.Source = faultHTTPSource{endpoint.URL, &http.Client{Timeout: 2 * time.Second}}
		if _, e := worker.RunOnce(f.Ctx); !errors.Is(e, publication.ErrPending) {
			t.Fatal("missing signer result did not remain pending", e)
		}
		faultCounts(t, f, 1, 1, 0)
		faultUnchanged(t, f, before)
		if f.Custody.Writes() != writes {
			t.Fatal("missing result used signing fallback")
		}
		// Claim with another owner proves the failed worker released its generation.
		lease, e := f.Publisher.Claim(f.Ctx, f.Tenant, strings.Repeat("f", 64), 30*time.Second)
		if e != nil {
			t.Fatal("missing-result lease was not released", e)
		}
		if e = f.Publisher.Release(f.Ctx, lease); e != nil {
			t.Fatal(e)
		}
		frozen := f.Sign(t, true)
		unavailable.Store(true)
		if _, e = worker.RunOnce(f.Ctx); e == nil {
			t.Fatal("HTTP signer outage accepted")
		}
		faultCounts(t, f, 1, 1, 0)
		faultUnchanged(t, f, before)
		unavailable.Store(false)
		accepted, e := worker.RunOnce(f.Ctx)
		if e != nil {
			t.Fatal(e)
		}
		if integrationStateSHA(t, accepted.State) != integrationStateSHA(t, frozen.State) {
			t.Fatal("restored public result changed")
		}
		faultCounts(t, f, 1, 0, 1)
		faultExport(t, f, 1)
	})
	t.Run("authentic-stale-to-fresh-idle", func(t *testing.T) {
		f := newRecoveryFixtureAt(t, time.Now().Add(-time.Minute))
		f.Provider.MaxAge = 30 * time.Second
		before := faultCurrent(t, f)
		if e := publication.ValidateHistory(before, nil, f.Policy, false); e != nil {
			t.Fatal("stale state must remain authentic", e)
		}
		faultRefuses(t, f)
		faultCounts(t, f, 0, 0, 0)
		frozen := f.Sign(t, false)
		accepted, e := f.Worker(strings.Repeat("1", 64)).RunOnce(f.Ctx)
		if e != nil {
			t.Fatal("stale authentic idle recovery", e)
		}
		if accepted.State.Checkpoint.Sequence != before.State.Checkpoint.Sequence+1 || !accepted.State.Checkpoint.IssuedAt.After(before.State.Checkpoint.IssuedAt) || accepted.State.Receipt != before.State.Receipt || integrationStateSHA(t, accepted.State) != integrationStateSHA(t, frozen.State) {
			t.Fatal("idle recovery changed event receipt or failed freshness renewal")
		}
		faultCounts(t, f, 0, 0, 1)
		faultStatus(t, f, true)
		faultExport(t, f, 0)
	})
}

// Privileged operations below are confined to newRecoveryFixture's disposable
// database. Disabling ALWAYS triggers is deliberate DBA fault injection, never
// a supported runtime mutation or recovery procedure.
func faultAdminTx(t *testing.T, f *recoveryFixture, fn func(pgx.Tx)) {
	t.Helper()
	tx, e := f.Admin.Begin(f.Ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(f.Ctx)
	for _, sql := range []string{`SET LOCAL session_replication_role=replica`, `ALTER TABLE auditproof.events DISABLE TRIGGER auditproof_immutable_rows`, `ALTER TABLE auditproof.events DISABLE TRIGGER auditproof_immutable_table`, `ALTER TABLE auditproof.publication_tasks DISABLE TRIGGER auditproof_immutable_rows`, `ALTER TABLE auditproof.publication_completions DISABLE TRIGGER auditproof_immutable_rows`} {
		if _, e = tx.Exec(f.Ctx, sql); e != nil {
			t.Fatal(e)
		}
	}
	fn(tx)
	for _, sql := range []string{`ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_rows`, `ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_table`, `ALTER TABLE auditproof.publication_tasks ENABLE ALWAYS TRIGGER auditproof_immutable_rows`, `ALTER TABLE auditproof.publication_completions ENABLE ALWAYS TRIGGER auditproof_immutable_rows`} {
		if _, e = tx.Exec(f.Ctx, sql); e != nil {
			t.Fatal(e)
		}
	}
	if e = tx.Commit(f.Ctx); e != nil {
		t.Fatal(e)
	}
}

var faultTables = []string{"events", "publication_tasks", "publication_work", "publication_admission", "publication_tenants", "publication_completions"}

func faultCapture(t *testing.T, f *recoveryFixture, prefix string) {
	t.Helper()
	for _, table := range faultTables {
		if _, e := f.Admin.Exec(f.Ctx, "CREATE TEMP TABLE "+prefix+table+" AS TABLE auditproof."+table); e != nil {
			t.Fatal(e)
		}
	}
}
func faultRestore(t *testing.T, f *recoveryFixture, prefix string) {
	t.Helper()
	faultAdminTx(t, f, func(tx pgx.Tx) {
		for _, table := range faultTables {
			if _, e := tx.Exec(f.Ctx, "DELETE FROM auditproof."+table); e != nil {
				t.Fatal(e)
			}
			if _, e := tx.Exec(f.Ctx, "INSERT INTO auditproof."+table+" SELECT * FROM "+prefix+table); e != nil {
				t.Fatal(e)
			}
		}
	})
}
func TestRecoveryFaultF3PrivilegedHistoryDamage(t *testing.T) {
	for _, kind := range []string{"semantic-tamper", "self-consistent-rewrite", "head-truncation", "database-snapshot-rollback"} {
		t.Run(kind, func(t *testing.T) {
			f := newRecoveryFixture(t)
			f.Append(t, "retained-first")
			f.Sign(t, true)
			if _, e := f.Worker(strings.Repeat("2", 64)).RunOnce(f.Ctx); e != nil {
				t.Fatal(e)
			}
			faultCapture(t, f, "earlier_")
			f.Append(t, "retained-second")
			f.Sign(t, true)
			if _, e := f.Worker(strings.Repeat("3", 64)).RunOnce(f.Ctx); e != nil {
				t.Fatal(e)
			}
			before := faultCurrent(t, f)
			faultCapture(t, f, "exact_")
			writes := f.Custody.Writes()
			if kind == "database-snapshot-rollback" {
				faultRestore(t, f, "earlier_")
			} else {
				faultAdminTx(t, f, func(tx pgx.Tx) {
					exec := func(sql string, args ...any) {
						if _, e := tx.Exec(f.Ctx, sql, args...); e != nil {
							t.Fatal(e)
						}
					}
					switch kind {
					case "semantic-tamper":
						exec(`UPDATE auditproof.events SET actor='privileged-fixture-tamper' WHERE tenant_id=$1 AND sequence=1`, f.Tenant)
					case "head-truncation":
						exec(`DELETE FROM auditproof.events WHERE tenant_id=$1 AND sequence=2`, f.Tenant)
					case "self-consistent-rewrite":
						events, e := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10000, 16<<20)
						if e != nil {
							t.Fatal(e)
						}
						events[0].Actor = "privileged-fixture-rewrite"
						previous := proof.GenesisHash
						for i := range events {
							events[i].HashChain = proof.ComputeHashV2(ledger.Domain(f.Tenant), previous, events[i].Record().Fields...)
							previous = events[i].HashChain
							exec(`UPDATE auditproof.events SET actor=$1,hash_chain=$2 WHERE tenant_id=$3 AND sequence=$4`, events[i].Actor, events[i].HashChain, f.Tenant, events[i].Sequence)
							exec(`UPDATE auditproof.publication_tasks SET event_hash=$1 WHERE tenant_id=$2 AND event_sequence=$3`, events[i].HashChain, f.Tenant, events[i].Sequence)
						}
						if e = ledger.VerifyEvents(f.Tenant, events); e != nil {
							t.Fatal("rewrite must be self-consistent without retained anchor", e)
						}
					}
				})
			}
			eventsBefore, pendingBefore, completedBefore := f.Counts(t)
			faultRefuses(t, f)
			if _, e := f.Worker(strings.Repeat("4", 64)).RunOnce(f.Ctx); e == nil {
				t.Fatal("worker accepted privileged damaged/rolled-back history")
			}
			faultUnchanged(t, f, before)
			faultCounts(t, f, eventsBefore, pendingBefore, completedBefore)
			if f.Custody.Writes() != writes {
				t.Fatal("damaged history published new artifacts")
			}
			// Restore only the exact captured fixture state, including operational rows.
			faultRestore(t, f, "exact_")
			faultCounts(t, f, 2, 0, 2)
			faultStatus(t, f, true)
			faultExport(t, f, 2)
			if _, e := f.Worker(strings.Repeat("5", 64)).RunOnce(f.Ctx); !errors.Is(e, publication.ErrPending) {
				t.Fatal("restored history did not resume normal pending result behavior", e)
			}
			faultCounts(t, f, 2, 0, 2)
		})
	}
}

func faultProvider(f *recoveryFixture) *publication.Provider {
	return &publication.Provider{Journal: f.Journal, Custody: f.Custody, Keyring: f.Policy.Keyring, MinimumRetention: f.Until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
}
func faultPublishManifest(t *testing.T, f *recoveryFixture, a publication.Accepted) publication.Accepted {
	t.Helper()
	bodies, e := publication.Artifacts(a)
	if e != nil {
		t.Fatal(e)
	}
	a.References = nil
	kinds := []string{}
	for kind := range bodies {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		b := bodies[kind]
		artifact, e := vault.Prepare(kind, f.Tenant, b, integrationSHA(b))
		if e != nil {
			t.Fatal(e)
		}
		ref, e := f.Custody.Publish(f.Ctx, artifact, f.Until)
		if e != nil {
			t.Fatal(e)
		}
		a.References = append(a.References, publication.ArtifactRef{Kind: kind, SHA256: artifact.SHA256, Reference: ref})
	}
	if e = publication.VerifyAccepted(f.Ctx, a, f.Custody, f.Until); e != nil {
		t.Fatal(e)
	}
	return a
}
func TestRecoveryFaultF4ContextAndObservedPointer(t *testing.T) {
	t.Run("policy-context-and-reference-substitution", func(t *testing.T) {
		f := newRecoveryFixture(t)
		before := faultCurrent(t, f)
		writes := f.Custody.Writes()
		for _, kind := range []string{"tenant", "domain", "key", "revoked", "retention"} {
			t.Run(kind, func(t *testing.T) {
				original := f.Provider.Keyring
				original.Keys = append([]truststate.Key(nil), original.Keys...)
				f.Provider.Keyring = original
				f.Provider.Keyring.Keys = append([]truststate.Key(nil), original.Keys...)
				until := f.Provider.MinimumRetention
				switch kind {
				case "tenant":
					f.Provider.Keyring.TenantID = "other-tenant"
				case "domain":
					f.Provider.Keyring.Domain = ledger.Domain("other-tenant")
				case "key":
					f.Provider.Keyring.Keys[0].PublicKey = strings.Repeat("A", 43)
				case "revoked":
					f.Provider.Keyring.Keys[0].Status = "revoked"
				case "retention":
					f.Provider.MinimumRetention = f.Until.Add(time.Hour)
				}
				faultRefuses(t, f)
				worker := f.Worker(strings.Repeat("0", 64))
				worker.Keyring = f.Provider.Keyring
				worker.RetainUntil = f.Provider.MinimumRetention
				if _, err := worker.RunOnce(f.Ctx); err == nil {
					t.Fatal("worker accepted substituted policy/context")
				}
				f.Provider.Keyring = original
				f.Provider.MinimumRetention = until
				faultStatus(t, f, true)
				faultCounts(t, f, 0, 0, 0)
			})
		}
		// Valid JSON with substituted public locator metadata must fail exact readback.
		manifest := filepath.Join(f.Journal.Dir, "accepted-"+f.GenesisStateSHA+".json")
		original, e := os.ReadFile(manifest)
		if e != nil {
			t.Fatal(e)
		}
		var changed publication.Accepted
		if e = json.Unmarshal(original, &changed); e != nil {
			t.Fatal(e)
		}
		changed.References[0].Reference.VersionID = "synthetic-substituted-version"
		b, e := json.Marshal(changed)
		if e != nil {
			t.Fatal(e)
		}
		if e = recoveryWrite(manifest, b); e != nil {
			t.Fatal(e)
		}
		faultRefuses(t, f)
		if _, e = f.Worker(strings.Repeat("6", 64)).RunOnce(f.Ctx); e == nil {
			t.Fatal("worker accepted substituted retained reference")
		}
		if e = recoveryWrite(manifest, original); e != nil {
			t.Fatal(e)
		}
		faultUnchanged(t, f, before)
		faultStatus(t, f, true)
		faultCounts(t, f, 0, 0, 0)
		if f.Custody.Writes() != writes {
			t.Fatal("substitution produced accepted publication")
		}
	})
	t.Run("confirmed-rollback-fork-and-restart-limit", func(t *testing.T) {
		f := newRecoveryFixture(t)
		genesis := faultCurrent(t, f)
		f.Sign(t, false)
		latest, e := f.Worker(strings.Repeat("7", 64)).RunOnce(f.Ctx)
		if e != nil {
			t.Fatal(e)
		}
		faultStatus(t, f, true) // HTTP validates history/policy before Confirm.
		currentPath := filepath.Join(f.Journal.Dir, "current")
		latestPointer, e := os.ReadFile(currentPath)
		if e != nil {
			t.Fatal(e)
		}
		if e = recoveryWrite(currentPath, []byte(f.GenesisStateSHA+"\n")); e != nil {
			t.Fatal(e)
		}
		faultRefuses(t, f)
		if _, e = f.Worker(strings.Repeat("8", 64)).RunOnce(f.Ctx); e == nil {
			t.Fatal("worker accepted pointer behind SQL acknowledgment floor")
		}
		faultCounts(t, f, 0, 0, 1)
		// A fresh verifier has no confirmed latest floor. The authentic old genesis
		// still validates: independently protected latest custody remains necessary.
		restarted := faultProvider(f)
		view, e := restarted.Load(f.Ctx, f.Tenant)
		if e != nil {
			t.Fatal("expected documented fresh-provider rollback limitation", e)
		}
		if e = publication.ValidateHistory(view.Accepted, nil, view.Policy, true); e != nil {
			t.Fatal(e)
		}
		if e = view.Confirm(); e != nil {
			t.Fatal(e)
		}
		if view.Accepted.State.Checkpoint.Sequence != 1 {
			t.Fatal("restart limitation oracle did not observe old pointer")
		}
		if e = recoveryWrite(currentPath, latestPointer); e != nil {
			t.Fatal(e)
		}
		// Construct an authentic same-cycle idle fork with a synthetic parent key,
		// retain exact artifacts, then select it through a separate public journal.
		result := integrationSign(t, genesis, nil, f.Private, f.Policy, false)
		cp := result.State.Checkpoint
		cp.IssuedAt = latest.State.Checkpoint.IssuedAt.Add(time.Microsecond)
		cp, e = proof.SignCheckpoint(cp, f.Private)
		if e != nil {
			t.Fatal(e)
		}
		result.State, e = truststate.RecoverAdvance(genesis.State, nil, cp, nil, f.Policy)
		if e != nil {
			t.Fatal(e)
		}
		fork := faultPublishManifest(t, f, publication.Accepted{Format: publication.Format, PreviousStateSHA256: f.GenesisStateSHA, State: result.State, Receipt: genesis.Receipt, Result: &result})
		forkJournal := publication.LocalJournal{Dir: filepath.Join(f.Root, "fork-journal"), TenantID: f.Tenant, GenesisStateSHA256: f.GenesisStateSHA}
		if e = forkJournal.Initialize(f.Ctx, genesis); e != nil {
			t.Fatal(e)
		}
		if e = forkJournal.CompareAndSwap(f.Ctx, f.Tenant, f.GenesisStateSHA, fork); e != nil {
			t.Fatal(e)
		}
		f.Provider.Journal = forkJournal
		faultRefuses(t, f)
		worker := f.Worker(strings.Repeat("9", 64))
		worker.Journal = forkJournal
		if _, e = worker.RunOnce(f.Ctx); e == nil {
			t.Fatal("worker accepted authentic same-cycle fork against SQL floor")
		}
		// Loading alone cannot establish an observation floor; confirmation follows
		// successful caller validation. An unconfirmed fork must not poison it.
		unconfirmed := faultProvider(f)
		unconfirmed.Journal = forkJournal
		if _, e = unconfirmed.Load(f.Ctx, f.Tenant); e != nil {
			t.Fatal(e)
		}
		unconfirmed.Journal = f.Journal
		if _, e = unconfirmed.Load(f.Ctx, f.Tenant); e != nil {
			t.Fatal("unconfirmed observation poisoned floor", e)
		}
		f.Provider.Journal = f.Journal
		faultUnchanged(t, f, latest)
		faultStatus(t, f, true)
		faultExport(t, f, 0)
		faultCounts(t, f, 0, 0, 1)
		t.Log("confirmed process-local rollback/fork rejection observed; fresh verifier accepted authentic older pointer without independent latest floor; same-account synthetic custody does not establish independent administration")
	})
}

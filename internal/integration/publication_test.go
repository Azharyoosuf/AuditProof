package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
)

func integrationSHA(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }

// The custody fake is test-only transport storage. Actual PostgreSQL, signed
// trust verification, filesystem journal, worker and HTTP paths remain real.
// No independent administration/S3 retention guarantee is inferred from it.
type integrationCustody struct {
	config     vault.Config
	objects    map[string][]byte
	references map[string]vault.Reference
	uploads    int
	fail       bool
}

func (c *integrationCustody) Publish(ctx context.Context, a vault.Artifact, until time.Time) (vault.Reference, error) {
	if e := ctx.Err(); e != nil {
		return vault.Reference{}, e
	}
	c.uploads++
	if c.fail {
		return vault.Reference{}, vault.ErrUnavailable
	}
	identity := a.Kind + ":" + a.SHA256
	if r, ok := c.references[identity]; ok {
		return r, nil
	}
	key, e := vault.ObjectKey(c.config, a)
	if e != nil {
		return vault.Reference{}, e
	}
	r := vault.Reference{Format: vault.ReferenceFormat, Region: c.config.Region, OwnerAccount: c.config.OwnerAccount, Bucket: c.config.Bucket, Key: key, VersionID: "synthetic-" + a.SHA256, TenantID: a.TenantID, Kind: a.Kind, Identity: a.Identity, SHA256: a.SHA256, RetainUntil: until, KMSKeyARN: c.config.KMSKeyARN}
	c.references[identity] = r
	c.objects[r.VersionID] = bytes.Clone(a.Bytes)
	return r, nil
}
func (c *integrationCustody) Verify(ctx context.Context, r vault.Reference, expected string, until time.Time) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if c.fail {
		return nil, vault.ErrUnavailable
	}
	b, ok := c.objects[r.VersionID]
	if !ok || r.SHA256 != expected || integrationSHA(b) != expected || r.RetainUntil.Before(until) || r.TenantID != c.config.TenantID {
		return nil, vault.ErrUnverified
	}
	return bytes.Clone(b), nil
}

// Failure is injected inside the actual SQL transaction's LOCAL callback, after
// the actual journal CAS. The SQL transaction rolls back; filesystem CAS cannot.
type integrationQueue struct {
	store        *ledger.PublicationStore
	last         ledger.PublicationLease
	failAfterCAS bool
}

func (q *integrationQueue) Release(ctx context.Context, l ledger.PublicationLease) error {
	return q.store.Release(ctx, l)
}
func (q *integrationQueue) Snapshot(ctx context.Context, tenant string) ([]ledger.Event, error) {
	return q.store.Snapshot(ctx, tenant)
}
func (q *integrationQueue) Claim(ctx context.Context, tenant, owner string, ttl time.Duration) (ledger.PublicationLease, error) {
	l, e := q.store.Claim(ctx, tenant, owner, ttl)
	q.last = l
	return l, e
}
func (q *integrationQueue) Complete(ctx context.Context, l ledger.PublicationLease, c ledger.PublicationCompletion, promote func(context.Context) error) error {
	return q.store.Complete(ctx, l, c, func(ctx context.Context) error {
		if e := promote(ctx); e != nil {
			return e
		}
		if q.failAfterCAS {
			return errors.New("synthetic failure after protected CAS before SQL acknowledgment")
		}
		return nil
	})
}
func integrationRequest(server *httpapi.Server, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer synthetic-integration-writer")
	if method != "GET" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	server.ServeHTTP(w, r)
	return w
}
func integrationStateSHA(t *testing.T, s truststate.State) string {
	t.Helper()
	d, e := truststate.Digest(s)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func integrationSign(t *testing.T, current publication.Accepted, events []ledger.Event, key ed25519.PrivateKey, policy truststate.Policy, event bool) signer.Result {
	t.Helper()
	cp := current.State.Checkpoint
	cp.Sequence++
	cp.IssuedAt = proof.NormalizeTimestampUTC(time.Now())
	if cp.IssuedAt.Before(current.State.Checkpoint.IssuedAt) {
		cp.IssuedAt = current.State.Checkpoint.IssuedAt
	}
	additions := []receipts.Receipt{}
	if event {
		sequence := current.State.Receipt.Sequence + 1
		e := events[sequence-1]
		r, err := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: current.State.Domain, TenantID: current.State.TenantID, EventSequence: sequence, RecordCount: sequence, EventID: e.ID, HeadHash: e.HashChain, PreviousReceiptSHA256: current.State.Receipt.ReceiptSHA256, KeyID: current.State.Receipt.KeyID}, key)
		if err != nil {
			t.Fatal(err)
		}
		additions = append(additions, r)
		cp.RecordCount = sequence
		cp.HeadHash = e.HashChain
		leaves := []string{}
		for _, e := range events[:sequence] {
			leaves = append(leaves, e.HashChain)
		}
		cp.MerkleRoot = proof.CalculateMerkleRoot(leaves)
	}
	cp, e := proof.SignCheckpoint(cp, key)
	if e != nil {
		t.Fatal(e)
	}
	next, e := truststate.RecoverAdvance(current.State, additions, cp, events, policy)
	if e != nil {
		t.Fatal(e)
	}
	return signer.Result{Format: signer.ResultFormat, PreviousStateSHA256: integrationStateSHA(t, current.State), Receipts: additions, State: next}
}

func TestPublicationPostgresPipeline(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("requires explicitly approved disposable AUDITPROOF_TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	control, e := pgx.Connect(ctx, base)
	if e != nil {
		t.Fatal("connect approved disposable PostgreSQL fixture")
	}
	random := make([]byte, 10)
	if _, e = rand.Read(random); e != nil {
		t.Fatal(e)
	}
	suffix := hex.EncodeToString(random)
	database := "ap_pipeline_" + suffix
	roles := []string{"ap_pipe_app_" + suffix, "ap_pipe_pub_" + suffix, "ap_pipe_reader_" + suffix}
	password := suffix + "_synthetic"
	if _, e = control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{database}.Sanitize()); e != nil {
		control.Close(context.Background())
		t.Fatal("create isolated integration database", e)
	}
	var admin *pgx.Conn
	var app, reader *ledger.Store
	var publisher *ledger.PublicationStore
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 25*time.Second)
		defer stop()
		if app != nil {
			app.Close()
		}
		if reader != nil {
			reader.Close()
		}
		if publisher != nil {
			publisher.Close()
		}
		if admin != nil {
			admin.Close(cleanup)
		}
		if _, e := control.Exec(cleanup, "DROP DATABASE "+pgx.Identifier{database}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error("cleanup isolated integration database", e)
		}
		for _, role := range roles {
			if _, e := control.Exec(cleanup, "DROP ROLE IF EXISTS "+pgx.Identifier{role}.Sanitize()); e != nil {
				t.Error("cleanup isolated integration role", e)
			}
		}
		control.Close(cleanup)
	})
	u, e := url.Parse(base)
	if e != nil {
		t.Fatal("parse fixture DSN")
	}
	u.Path = "/" + database
	admin, e = pgx.Connect(ctx, u.String())
	if e != nil {
		t.Fatal("connect isolated integration database")
	}
	if e = migrations.Apply(ctx, admin); e != nil {
		t.Fatal("apply registered schema4", e)
	}
	for i, role := range roles {
		if _, e = control.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" LOGIN INHERIT PASSWORD '"+password+"'"); e != nil {
			t.Fatal("create isolated restricted login", e)
		}
		group := []string{"auditproof_app", "auditproof_publisher", "auditproof_reader"}[i]
		if _, e = control.Exec(ctx, "GRANT "+group+" TO "+pgx.Identifier{role}.Sanitize()); e != nil {
			t.Fatal("grant isolated restricted role", e)
		}
	}
	login := func(i int) string { v := *u; v.User = url.UserPassword(roles[i], password); return v.String() }
	app, e = ledger.New(ctx, login(0))
	if e != nil {
		t.Fatal("construct restricted app store", e)
	}
	publisher, e = ledger.NewPublisher(ctx, login(1))
	if e != nil {
		t.Fatal("construct restricted publisher store", e)
	}
	reader, e = ledger.NewReader(ctx, login(2))
	if e != nil {
		t.Fatal("construct restricted signer reader", e)
	}
	now := proof.NormalizeTimestampUTC(time.Now())
	tenant := "synthetic-pipeline"
	domain := ledger.Domain(tenant)
	private := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x56}, 32))
	public := private.Public().(ed25519.PublicKey)
	ring := truststate.Keyring{Format: truststate.KeyringFormat, Domain: domain, TenantID: tenant, Keys: []truststate.Key{{ID: "synthetic-pipeline-key", PublicKey: base64.RawURLEncoding.EncodeToString(public), Status: "active"}}}
	policy := truststate.Policy{Keyring: ring, Now: now, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	genesis, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: domain, TenantID: tenant, KeyID: ring.Keys[0].ID}, private)
	if e != nil {
		t.Fatal(e)
	}
	genesisReceiptSHA, e := receipts.Digest(genesis)
	if e != nil {
		t.Fatal(e)
	}
	cp, e := proof.SignCheckpoint(proof.Checkpoint{Domain: domain, TenantID: tenant, Sequence: 1, MerkleRoot: proof.CalculateMerkleRoot(nil), IssuedAt: now, KeyID: ring.Keys[0].ID}, private)
	if e != nil {
		t.Fatal(e)
	}
	state, e := truststate.Bootstrap(genesis, cp, nil, policy, genesisReceiptSHA)
	if e != nil {
		t.Fatal(e)
	}
	genesisStateSHA := integrationStateSHA(t, state)
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	journal := publication.LocalJournal{Dir: filepath.Join(root, "accepted"), TenantID: tenant, GenesisStateSHA256: genesisStateSHA}
	source := signer.LocalStore{Dir: filepath.Join(root, "public-signer-results")}
	if e = source.Initialize(ctx, state); e != nil {
		t.Fatal(e)
	}
	custody := &integrationCustody{config: vault.Config{Region: "us-east-1", OwnerAccount: "123456789012", Bucket: "synthetic-integration-vault", Prefix: "commitments", KMSKeyARN: "arn:aws:kms:us-east-1:123456789012:key/00000000-0000-4000-8000-000000000001", PublisherRole: "synthetic-publisher", VerifierRole: "synthetic-verifier", Profile: "synthetic-profile", TenantID: tenant}, objects: map[string][]byte{}, references: map[string]vault.Reference{}}
	until := now.Add(24 * time.Hour).Truncate(time.Second)
	accepted, e := publication.Bootstrap(ctx, journal, custody, state, genesis, policy, genesisStateSHA, genesisReceiptSHA, until)
	if e != nil {
		t.Fatal("real local bootstrap", e)
	}
	provider := &publication.Provider{Journal: journal, Custody: custody, Keyring: ring, MinimumRetention: until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	server, e := httpapi.New(httpapi.Config{Store: app, Retained: publication.Providers{tenant: provider}, Credentials: []httpapi.Credential{{TenantID: tenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-integration-writer")}}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}
	queue := &integrationQueue{store: publisher}
	worker := &publication.Worker{Queue: queue, Journal: journal, Source: source, Custody: custody, TenantID: tenant, GenesisStateSHA256: genesisStateSHA, Owner: strings.Repeat("a", 64), Keyring: ring, RetainUntil: until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	pending := func() int64 {
		var count int64
		if e := admin.QueryRow(ctx, `SELECT pending_count FROM auditproof.publication_admission WHERE id=1`).Scan(&count); e != nil {
			t.Fatal(e)
		}
		return count
	}
	status := func(expectedRetained, expectedPending int64) {
		t.Helper()
		response := integrationRequest(server, "GET", "/api/status", "")
		var st struct {
			Unanchored   int64 `json:"unanchored_count"`
			Independent  bool  `json:"independent_custody_verified"`
			Verification struct {
				Valid bool `json:"valid"`
			} `json:"verification"`
			Checkpoint proof.Checkpoint `json:"checkpoint"`
			Custody    string           `json:"custody_status"`
		}
		if e := json.Unmarshal(response.Body.Bytes(), &st); e != nil {
			t.Fatal(e)
		}
		if response.Code != 200 || !st.Verification.Valid || st.Independent || st.Unanchored != expectedPending || st.Checkpoint.RecordCount != expectedRetained || st.Custody != publication.CustodyStatus {
			t.Fatal("actual HTTP retained status mismatch", response.Code, response.Body.String())
		}
	}
	appendEvent := func(id string) {
		t.Helper()
		body := fmt.Sprintf(`{"id":%q,"actor":"synthetic-actor","action":"synthetic.append","resource":"synthetic-resource","data":{"pipeline":true}}`, id)
		response := integrationRequest(server, "POST", "/api/events", body)
		if response.Code != 201 {
			t.Fatal("actual HTTP checked append", response.Code, response.Body.String())
		}
	}
	appendEvent("pipeline-event-1")
	if pending() != 1 {
		t.Fatal("HTTP append did not create real pending admission")
	}
	status(0, 1)
	events, e := reader.ReaderSnapshot(ctx, tenant, 10000, 16<<20)
	if e != nil || len(events) != 1 {
		t.Fatal("restricted actual reader snapshot", e)
	}
	result := integrationSign(t, accepted, events, private, policy, true)
	if e = source.CommitResult(ctx, result.PreviousStateSHA256, result); e != nil {
		t.Fatal("persist actual frozen signer result", e)
	}
	accepted, e = worker.RunOnce(ctx)
	if e != nil {
		t.Fatal("actual publication pipeline", e)
	}
	if pending() != 0 {
		t.Fatal("completed event failed to release real admission")
	}
	status(1, 0)
	export := integrationRequest(server, "GET", "/api/export", "")
	var bundle publication.Bundle
	if e = json.Unmarshal(export.Body.Bytes(), &bundle); e != nil || export.Code != 200 || len(bundle.Events) != 1 {
		t.Fatal("actual retained export", export.Code, e)
	}
	if e = publication.VerifyBundle(bundle, tenant, ring, 1); e != nil {
		t.Fatal("offline retained bundle verification", e)
	}
	// Idle cycles do not create audit events or change admission accounting.
	idle := integrationSign(t, accepted, events, private, policy, false)
	if e = source.CommitResult(ctx, idle.PreviousStateSHA256, idle); e != nil {
		t.Fatal(e)
	}
	accepted, e = worker.RunOnce(ctx)
	if e != nil || accepted.State.Receipt.Sequence != 1 || accepted.State.Checkpoint.Sequence != 3 || pending() != 0 {
		t.Fatal("actual idle renewal", e)
	}
	// Freshness/provider failure gates the HTTP append before durable acceptance.
	provider.MaxAge = time.Nanosecond
	rejected := integrationRequest(server, "POST", "/api/events", `{"id":"must-not-append","actor":"actor","action":"action","resource":"resource","data":{}}`)
	if rejected.Code != 409 || pending() != 0 {
		t.Fatal("stale trust accepted write", rejected.Code)
	}
	provider.MaxAge = time.Hour
	custody.fail = true
	rejected = integrationRequest(server, "POST", "/api/events", `{"id":"must-not-append-custody","actor":"actor","action":"action","resource":"resource","data":{}}`)
	if rejected.Code != 409 || pending() != 0 {
		t.Fatal("unavailable custody accepted write", rejected.Code)
	}
	custody.fail = false
	appendEvent("pipeline-event-2")
	events, e = reader.ReaderSnapshot(ctx, tenant, 10000, 16<<20)
	if e != nil || len(events) != 2 {
		t.Fatal(e)
	}
	frozen := integrationSign(t, accepted, events, private, policy, true)
	if e = source.CommitResult(ctx, frozen.PreviousStateSHA256, frozen); e != nil {
		t.Fatal(e)
	}
	queue.failAfterCAS = true
	previousSHA := integrationStateSHA(t, accepted.State)
	if _, e = worker.RunOnce(ctx); e == nil {
		t.Fatal("injected post-CAS transaction failure was ignored")
	}
	if pending() != 1 {
		t.Fatal("SQL rollback lost pending admission")
	}
	promoted, e := journal.Current(ctx, tenant)
	if e != nil || integrationStateSHA(t, promoted.State) == previousSHA || promoted.State.Receipt.Sequence != 2 {
		t.Fatal("protected CAS did not survive SQL rollback", e)
	}
	promotedBytes, e := publication.EncodeAccepted(promoted)
	if e != nil {
		t.Fatal(e)
	}
	uploads := custody.uploads
	// Worker releases only after Complete has unwound/rolled back. A second
	// release must be fenced/lost and cannot acknowledge or decrement work.
	if e = publisher.Release(ctx, queue.last); !errors.Is(e, ledger.ErrLeaseLost) {
		t.Fatal("failed worker did not release its generation", e)
	}
	if pending() != 1 {
		t.Fatal("release changed admission")
	}
	queue.failAfterCAS = false
	reconciled, e := worker.RunOnce(ctx)
	if e != nil {
		t.Fatal("actual fenced reconciliation", e)
	}
	reconciledBytes, e := publication.EncodeAccepted(reconciled)
	if e != nil || !bytes.Equal(promotedBytes, reconciledBytes) || custody.uploads != uploads || pending() != 0 {
		t.Fatal("reconciliation changed refs/uploaded/decremented incorrectly", e)
	}
	status(2, 0)
	var eventCount, completionCount int64
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.events WHERE tenant_id=$1`, tenant).Scan(&eventCount); e != nil {
		t.Fatal(e)
	}
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.publication_completions WHERE tenant_id=$1`, tenant).Scan(&completionCount); e != nil {
		t.Fatal(e)
	}
	if eventCount != 2 || completionCount != 3 {
		t.Fatal("failed/stale/retry paths created duplicate durable records", eventCount, completionCount)
	}

	// An idle CAS may survive SQL rollback, then a new HTTP event may arrive
	// before reconciliation. A fresh event lease must first acknowledge only the
	// interrupted idle cycle without consuming the event's pending admission.
	interruptedIdle := integrationSign(t, reconciled, events, private, policy, false)
	if e = source.CommitResult(ctx, interruptedIdle.PreviousStateSHA256, interruptedIdle); e != nil {
		t.Fatal(e)
	}
	queue.failAfterCAS = true
	if _, e = worker.RunOnce(ctx); e == nil {
		t.Fatal("interrupted idle acknowledgment unexpectedly succeeded")
	}
	idlePromoted, e := journal.Current(ctx, tenant)
	if e != nil || idlePromoted.State.Receipt.Sequence != 2 || idlePromoted.State.Checkpoint.Sequence != 5 || pending() != 0 {
		t.Fatal("idle pointer did not advance independently of SQL", e)
	}
	idleBytes, e := publication.EncodeAccepted(idlePromoted)
	if e != nil {
		t.Fatal(e)
	}
	queue.failAfterCAS = false
	appendEvent("pipeline-event-3-after-interrupted-idle")
	if pending() != 1 {
		t.Fatal("new event after idle CAS did not create pending admission")
	}
	uploadsBeforeIdleRecovery := custody.uploads
	idleRecovered, e := worker.RunOnce(ctx)
	if e != nil {
		t.Fatal("recover idle checkpoint under newly pending event lease", e)
	}
	idleRecoveredBytes, e := publication.EncodeAccepted(idleRecovered)
	if e != nil || !bytes.Equal(idleBytes, idleRecoveredBytes) || custody.uploads != uploadsBeforeIdleRecovery || pending() != 1 {
		t.Fatal("idle recovery uploaded/changed refs/decremented pending event", e)
	}
	status(2, 1)
	events, e = reader.ReaderSnapshot(ctx, tenant, 10000, 16<<20)
	if e != nil || len(events) != 3 {
		t.Fatal(e)
	}
	third := integrationSign(t, idleRecovered, events, private, policy, true)
	if e = source.CommitResult(ctx, third.PreviousStateSHA256, third); e != nil {
		t.Fatal(e)
	}
	final, e := worker.RunOnce(ctx)
	if e != nil || final.State.Receipt.Sequence != 3 || final.State.Checkpoint.Sequence != 6 || pending() != 0 {
		t.Fatal("event after recovered idle did not complete exactly once", e)
	}
	status(3, 0)
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.events WHERE tenant_id=$1`, tenant).Scan(&eventCount); e != nil {
		t.Fatal(e)
	}
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.publication_completions WHERE tenant_id=$1`, tenant).Scan(&completionCount); e != nil {
		t.Fatal(e)
	}
	if eventCount != 3 || completionCount != 5 {
		t.Fatal("idle recovery/event completion durable count mismatch", eventCount, completionCount)
	}
	t.Log("real PostgreSQL/app+publisher+reader, frozen signer journal, protected CAS recovery and HTTP append/status/export pipeline passed; custody transport synthetic only")
}

package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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

type recoveryFixture struct {
	Ctx                                                     context.Context
	Tenant, Root, AdminURL, AppURL, ReaderURL, PublisherURL string
	Admin                                                   *pgx.Conn
	App, Reader                                             *ledger.Store
	Publisher                                               *ledger.PublicationStore
	Journal                                                 publication.LocalJournal
	Source                                                  signer.LocalStore
	Custody                                                 *recoveryCustody
	Policy                                                  truststate.Policy
	Provider                                                *publication.Provider
	Server                                                  *httpapi.Server
	Private                                                 ed25519.PrivateKey
	Until                                                   time.Time
	GenesisStateSHA                                         string
}

func newRecoveryFixture(t *testing.T) *recoveryFixture { return newRecoveryFixtureAt(t, time.Now()) }
func newRecoveryFixtureAt(t *testing.T, issued time.Time) *recoveryFixture {
	t.Helper()
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("requires explicitly approved disposable AUDITPROOF_TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	t.Cleanup(cancel)
	control, e := pgx.Connect(ctx, base)
	if e != nil {
		t.Fatal("connect approved disposable PostgreSQL fixture")
	}
	random := make([]byte, 10)
	if _, e = rand.Read(random); e != nil {
		t.Fatal(e)
	}
	suffix := hex.EncodeToString(random)
	database := "ap_recovery_" + suffix
	roles := []string{"ap_rec_app_" + suffix, "ap_rec_pub_" + suffix, "ap_rec_reader_" + suffix}
	password := suffix + "_synthetic"
	if _, e = control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{database}.Sanitize()); e != nil {
		control.Close(context.Background())
		t.Fatal("create isolated integration database", e)
	}
	var admin *pgx.Conn
	var app, reader *ledger.Store
	var publisher *ledger.PublicationStore
	f := &recoveryFixture{Ctx: ctx, Tenant: "synthetic-pipeline"}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 25*time.Second)
		defer stop()
		if f.App != nil {
			f.App.Close()
		}
		if f.Reader != nil {
			f.Reader.Close()
		}
		if f.Publisher != nil {
			f.Publisher.Close()
		}
		if f.Admin != nil {
			f.Admin.Close(cleanup)
		}
		// Docker may assign a new ephemeral published port on restart. Keep the
		// original control database/credentials, using this fixture's current host.
		controlURL := base
		if current, parseErr := url.Parse(f.AdminURL); parseErr == nil && current.Host != "" {
			if original, parseErr := url.Parse(base); parseErr == nil {
				original.Host = current.Host
				controlURL = original.String()
			}
		}
		control, err := pgx.Connect(cleanup, controlURL)
		if err != nil {
			t.Error("fresh cleanup control connection failed")
			return
		}
		defer control.Close(cleanup)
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
	defer control.Close(context.Background())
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
	now := proof.NormalizeTimestampUTC(issued)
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
	custody := &recoveryCustody{Config: vault.Config{Region: "us-east-1", OwnerAccount: "123456789012", Bucket: "synthetic-integration-vault", Prefix: "commitments", KMSKeyARN: "arn:aws:kms:us-east-1:123456789012:key/00000000-0000-4000-8000-000000000001", PublisherRole: "synthetic-publisher", VerifierRole: "synthetic-verifier", Profile: "synthetic-profile", TenantID: tenant}}
	custody.Dir = filepath.Join(root, "custody")
	until := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	_, e = publication.Bootstrap(ctx, journal, custody, state, genesis, policy, genesisStateSHA, genesisReceiptSHA, until)
	if e != nil {
		t.Fatal("real local bootstrap", e)
	}
	provider := &publication.Provider{Journal: journal, Custody: custody, Keyring: ring, MinimumRetention: until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	server, e := httpapi.New(httpapi.Config{Store: app, Retained: publication.Providers{tenant: provider}, Credentials: []httpapi.Credential{{TenantID: tenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-integration-writer")}}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}

	f.Root = root
	f.AdminURL = u.String()
	f.AppURL = login(0)
	f.PublisherURL = login(1)
	f.ReaderURL = login(2)
	f.Admin = admin
	f.App = app
	f.Reader = reader
	f.Publisher = publisher
	f.Journal = journal
	f.Source = source
	f.Custody = custody
	f.Policy = policy
	f.Provider = provider
	f.Server = server
	f.Private = private
	f.Until = until
	f.GenesisStateSHA = genesisStateSHA
	return f
}
func (f *recoveryFixture) Append(t *testing.T, id string) ledger.Event {
	t.Helper()
	body := fmt.Sprintf(`{"id":%q,"actor":"synthetic-actor","action":"synthetic.append","resource":"synthetic-resource","data":{"pipeline":true}}`, id)
	r := integrationRequest(f.Server, "POST", "/api/events", body)
	if r.Code != 201 {
		t.Fatalf("append: status %d %s", r.Code, r.Body.String())
	}
	events, e := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10000, 16<<20)
	if e != nil {
		t.Fatal(e)
	}
	return events[len(events)-1]
}
func (f *recoveryFixture) Sign(t *testing.T, event bool) signer.Result {
	t.Helper()
	current, e := f.Journal.Current(f.Ctx, f.Tenant)
	if e != nil {
		t.Fatal(e)
	}
	events, e := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10000, 16<<20)
	if e != nil {
		t.Fatal(e)
	}
	result := integrationSign(t, current, events, f.Private, f.Policy, event)
	if e = f.Source.CommitResult(f.Ctx, result.PreviousStateSHA256, result); e != nil {
		t.Fatal(e)
	}
	return result
}
func (f *recoveryFixture) Worker(owner string) *publication.Worker {
	return &publication.Worker{Queue: f.Publisher, Journal: f.Journal, Source: f.Source, Custody: f.Custody, TenantID: f.Tenant, GenesisStateSHA256: f.GenesisStateSHA, Owner: owner, Keyring: f.Policy.Keyring, RetainUntil: f.Until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second, LeaseTTL: 30 * time.Second}
}
func (f *recoveryFixture) Counts(t *testing.T) (events, pending, completions int64) {
	t.Helper()
	for _, q := range []struct {
		sql string
		out *int64
	}{
		{`SELECT count(*) FROM auditproof.events WHERE tenant_id=$1`, &events},
		{`SELECT pending_count FROM auditproof.publication_admission WHERE id=1 AND $1::text<>''`, &pending},
		{`SELECT count(*) FROM auditproof.publication_completions WHERE tenant_id=$1`, &completions},
	} {
		if e := f.Admin.QueryRow(f.Ctx, q.sql, f.Tenant).Scan(q.out); e != nil {
			t.Fatal(e)
		}
	}
	return
}
func (f *recoveryFixture) Reconnect(t *testing.T) {
	t.Helper()
	f.App.Close()
	f.Reader.Close()
	f.Publisher.Close()
	f.Admin.Close(context.Background())
	var e error
	f.Admin, e = pgx.Connect(f.Ctx, f.AdminURL)
	if e != nil {
		t.Fatal("reconnect admin")
	}
	f.App, e = ledger.New(f.Ctx, f.AppURL)
	if e != nil {
		t.Fatal(e)
	}
	f.Reader, e = ledger.NewReader(f.Ctx, f.ReaderURL)
	if e != nil {
		t.Fatal(e)
	}
	f.Publisher, e = ledger.NewPublisher(f.Ctx, f.PublisherURL)
	if e != nil {
		t.Fatal(e)
	}
	f.Provider = &publication.Provider{Journal: f.Journal, Custody: f.Custody, Keyring: f.Policy.Keyring, MinimumRetention: f.Until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	f.Server, e = httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, Credentials: []httpapi.Credential{{TenantID: f.Tenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-integration-writer")}}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}
}

// recoveryCustody is TEST-ONLY durable transport, not WORM or independently administered custody.
// Each immutable envelope is fsynced before publication returns, permitting process replacement.
type recoveryCustody struct {
	Config vault.Config
	Dir    string
	hook   func(string)
}
type recoveryObject struct {
	Reference vault.Reference
	Bytes     []byte
}

func recoveryWrite(path string, b []byte) error {
	return recoveryWriteMode(path, b, false)
}
func recoveryWriteMode(path string, b []byte, createOnly bool) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	file, e := os.CreateTemp(filepath.Dir(path), ".durable-")
	if e != nil {
		return e
	}
	name := file.Name()
	defer os.Remove(name)
	if e = file.Chmod(0600); e == nil {
		_, e = file.Write(b)
	}
	if e == nil {
		e = file.Sync()
	}
	closeErr := file.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if createOnly {
		e = os.Link(name, path)
	} else {
		e = os.Rename(name, path)
	}
	if e != nil {
		return e
	}
	dir, e := os.Open(filepath.Dir(path))
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}
func (c *recoveryCustody) SetUnavailable(fail bool) {
	path := filepath.Join(c.Dir, "unavailable")
	if fail {
		_ = recoveryWrite(path, []byte("test-only outage"))
	} else {
		_ = os.Remove(path)
	}
}
func (c *recoveryCustody) Writes() int {
	entries, _ := filepath.Glob(filepath.Join(c.Dir, "*.object"))
	return len(entries)
}
func (c *recoveryCustody) Publish(ctx context.Context, a vault.Artifact, until time.Time) (vault.Reference, error) {
	if e := ctx.Err(); e != nil {
		return vault.Reference{}, e
	}
	if _, e := os.Stat(filepath.Join(c.Dir, "unavailable")); e == nil {
		return vault.Reference{}, vault.ErrUnavailable
	}
	if c.hook != nil {
		c.hook("before-upload")
	}
	path := filepath.Join(c.Dir, a.Kind+"-"+a.SHA256+".object")
	if b, e := os.ReadFile(path); e == nil {
		var o recoveryObject
		if json.Unmarshal(b, &o) != nil || !bytes.Equal(o.Bytes, a.Bytes) {
			return vault.Reference{}, vault.ErrConflict
		}
		return o.Reference, nil
	}
	key, e := vault.ObjectKey(c.Config, a)
	if e != nil {
		return vault.Reference{}, e
	}
	r := vault.Reference{Format: vault.ReferenceFormat, Region: c.Config.Region, OwnerAccount: c.Config.OwnerAccount, Bucket: c.Config.Bucket, Key: key, VersionID: "synthetic-" + a.SHA256, TenantID: a.TenantID, Kind: a.Kind, Identity: a.Identity, SHA256: a.SHA256, RetainUntil: until, KMSKeyARN: c.Config.KMSKeyARN}
	b, e := json.Marshal(recoveryObject{r, bytes.Clone(a.Bytes)})
	if e != nil {
		return vault.Reference{}, e
	}
	if e = recoveryWriteMode(path, b, true); e != nil {
		if os.IsExist(e) {
			existing, readErr := os.ReadFile(path)
			if readErr == nil {
				var o recoveryObject
				if json.Unmarshal(existing, &o) == nil && bytes.Equal(o.Bytes, a.Bytes) {
					return o.Reference, nil
				}
			}
			return vault.Reference{}, vault.ErrConflict
		}
		return vault.Reference{}, e
	}
	if c.hook != nil {
		c.hook("after-upload")
	}
	return r, nil
}
func (c *recoveryCustody) Verify(ctx context.Context, r vault.Reference, expected string, until time.Time) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if _, e := os.Stat(filepath.Join(c.Dir, "unavailable")); e == nil {
		return nil, vault.ErrUnavailable
	}
	b, e := os.ReadFile(filepath.Join(c.Dir, r.Kind+"-"+r.SHA256+".object"))
	if e != nil {
		return nil, vault.ErrUnavailable
	}
	var o recoveryObject
	if json.Unmarshal(b, &o) != nil || o.Reference != r || r.SHA256 != expected || integrationSHA(o.Bytes) != expected || r.RetainUntil.Before(until) || r.TenantID != c.Config.TenantID {
		return nil, vault.ErrUnverified
	}
	return bytes.Clone(o.Bytes), nil
}

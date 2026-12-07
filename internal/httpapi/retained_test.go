package httpapi

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/evidence"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

// Fakes below exercise authenticated HTTP integration only. They are neither
// persistent store alternatives nor simulations of PostgreSQL/S3 guarantees.
type retainedHTTPStore struct {
	events                                     map[string][]ledger.Event
	checked, unchecked, legacyReads, snapshots int
	tenant                                     string
	maxEvents                                  int
	maxBytes                                   int64
	beforeCheck                                func()
}

func (s *retainedHTTPStore) Append(context.Context, string, ledger.Input) (ledger.Event, error) {
	s.unchecked++
	return ledger.Event{}, errors.New("unchecked append refused in test")
}
func (s *retainedHTTPStore) AppendChecked(ctx context.Context, tenant string, in ledger.Input, check func([]ledger.Event) error) (ledger.Event, error) {
	s.checked++
	s.tenant = tenant
	if s.beforeCheck != nil {
		s.beforeCheck()
	}
	events := s.events[tenant]
	if e := check(events); e != nil {
		return ledger.Event{}, e
	}
	previous := proof.GenesisHash
	if len(events) > 0 {
		previous = events[len(events)-1].HashChain
	}
	event := ledger.Event{TenantID: tenant, Sequence: int64(len(events) + 1), ID: in.ID, Actor: in.Actor, Action: in.Action, Resource: in.Resource, OccurredAt: proof.NormalizeTimestampUTC(time.Now()), Data: bytes.Clone(in.Data)}
	event.HashChain = proof.ComputeHashV2(ledger.Domain(tenant), previous, event.Record().Fields...)
	s.events[tenant] = append(events, event)
	return event, nil
}
func (s *retainedHTTPStore) List(_ context.Context, tenant string, after int64, limit int) ([]ledger.Event, error) {
	result := []ledger.Event{}
	for _, event := range s.events[tenant] {
		if event.Sequence > after {
			result = append(result, event)
			if len(result) == limit {
				break
			}
		}
	}
	return result, nil
}
func (s *retainedHTTPStore) Records(context.Context, string) ([]ledger.Event, error) {
	s.legacyReads++
	return nil, errors.New("legacy records fallback must not run")
}
func (s *retainedHTTPStore) ReaderSnapshot(ctx context.Context, tenant string, maxEvents int, maxBytes int64) ([]ledger.Event, error) {
	s.snapshots++
	s.tenant = tenant
	s.maxEvents = maxEvents
	s.maxBytes = maxBytes
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	return append([]ledger.Event{}, s.events[tenant]...), nil
}
func (*retainedHTTPStore) Ping(context.Context) error { return nil }

type retainedHTTPTrust struct {
	views  map[string]publication.View
	rings  map[string]truststate.Keyring
	err    error
	loads  int
	tenant string
	onLoad func()
}

func (t *retainedHTTPTrust) Load(ctx context.Context, tenant string) (publication.View, error) {
	t.loads++
	t.tenant = tenant
	if e := ctx.Err(); e != nil {
		return publication.View{}, e
	}
	if t.onLoad != nil {
		t.onLoad()
	}
	if t.err != nil {
		return publication.View{}, t.err
	}
	v, ok := t.views[tenant]
	if !ok {
		return publication.View{}, publication.ErrTrust
	}
	return v, nil
}
func (t *retainedHTTPTrust) Keyring(tenant string) (truststate.Keyring, error) {
	r, ok := t.rings[tenant]
	if !ok {
		return truststate.Keyring{}, publication.ErrTrust
	}
	return r, nil
}
func retainedHTTPDigest(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

type retainedHTTPFixture struct {
	server   *Server
	store    *retainedHTTPStore
	trust    *retainedHTTPTrust
	accepted publication.Accepted
	key      ed25519.PrivateKey
	now      time.Time
}

func retainedHTTPFixtureNew(t *testing.T, total, retained int) *retainedHTTPFixture {
	return retainedHTTPFixtureAt(t, total, retained, proof.NormalizeTimestampUTC(time.Now().Add(-time.Second)))
}
func retainedHTTPFixtureAt(t *testing.T, total, retained int, now time.Time) *retainedHTTPFixture {
	t.Helper()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x63}, 32))
	public := key.Public().(ed25519.PublicKey)
	tenant := "synthetic-retained"
	domain := ledger.Domain(tenant)
	ring := truststate.Keyring{Format: truststate.KeyringFormat, Domain: domain, TenantID: tenant, Keys: []truststate.Key{{ID: "synthetic-http-test-key", PublicKey: base64.RawURLEncoding.EncodeToString(public), Status: "active"}}}
	policy := truststate.Policy{Keyring: ring, Now: now, MaxAge: 72 * time.Hour, MaxFutureSkew: 5 * time.Second}
	genesis, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: domain, TenantID: tenant, KeyID: ring.Keys[0].ID}, key)
	if e != nil {
		t.Fatal(e)
	}
	genesisSHA, e := receipts.Digest(genesis)
	if e != nil {
		t.Fatal(e)
	}
	cp, e := proof.SignCheckpoint(proof.Checkpoint{Domain: domain, TenantID: tenant, Sequence: 1, MerkleRoot: proof.CalculateMerkleRoot(nil), IssuedAt: now, KeyID: ring.Keys[0].ID}, key)
	if e != nil {
		t.Fatal(e)
	}
	state, e := truststate.Bootstrap(genesis, cp, nil, policy, genesisSHA)
	if e != nil {
		t.Fatal(e)
	}
	events := []ledger.Event{}
	previous := proof.GenesisHash
	for i := 0; i < total; i++ {
		event := ledger.Event{TenantID: tenant, Sequence: int64(i + 1), ID: fmt.Sprintf("synthetic-event-%d", i+1), Actor: "synthetic-actor", Action: "synthetic.action", Resource: "synthetic-resource", OccurredAt: now, Data: json.RawMessage(`{"source":"synthetic"}`)}
		event.HashChain = proof.ComputeHashV2(domain, previous, event.Record().Fields...)
		previous = event.HashChain
		events = append(events, event)
	}
	accepted := publication.Accepted{Format: publication.Format, State: state, Receipt: genesis, References: []publication.ArtifactRef{}}
	for i := 0; i < retained; i++ {
		old := accepted.State
		event := events[i]
		r, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: domain, TenantID: tenant, EventSequence: event.Sequence, RecordCount: event.Sequence, EventID: event.ID, HeadHash: event.HashChain, PreviousReceiptSHA256: old.Receipt.ReceiptSHA256, KeyID: ring.Keys[0].ID}, key)
		if e != nil {
			t.Fatal(e)
		}
		leaves := []string{}
		for _, event := range events[:i+1] {
			leaves = append(leaves, event.HashChain)
		}
		cp := old.Checkpoint
		cp.Sequence++
		cp.RecordCount = int64(i + 1)
		cp.HeadHash = event.HashChain
		cp.MerkleRoot = proof.CalculateMerkleRoot(leaves)
		cp, e = proof.SignCheckpoint(cp, key)
		if e != nil {
			t.Fatal(e)
		}
		next, e := truststate.RecoverAdvance(old, []receipts.Receipt{r}, cp, events, policy)
		if e != nil {
			t.Fatal(e)
		}
		oldSHA, e := truststate.Digest(old)
		if e != nil {
			t.Fatal(e)
		}
		result := signer.Result{Format: signer.ResultFormat, PreviousStateSHA256: oldSHA, Receipts: []receipts.Receipt{r}, State: next}
		accepted = publication.Accepted{Format: publication.Format, PreviousStateSHA256: oldSHA, State: next, Receipt: r, Result: &result, References: []publication.ArtifactRef{}}
	}
	config := vault.Config{Region: "us-east-1", OwnerAccount: "123456789012", Bucket: "synthetic-http-vault", Prefix: "commitments", KMSKeyARN: "arn:aws:kms:us-east-1:123456789012:key/00000000-0000-4000-8000-000000000001", PublisherRole: "synthetic-publisher", VerifierRole: "synthetic-verifier", Profile: "synthetic-profile", TenantID: tenant}
	bodies, e := publication.Artifacts(accepted)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"keyring", "receipt", "result", "state"} {
		body, ok := bodies[kind]
		if !ok {
			continue
		}
		sha := retainedHTTPDigest(body)
		a, e := vault.Prepare(kind, tenant, body, sha)
		if e != nil {
			t.Fatal(e)
		}
		objectKey, e := vault.ObjectKey(config, a)
		if e != nil {
			t.Fatal(e)
		}
		reference := vault.Reference{Format: vault.ReferenceFormat, Region: config.Region, OwnerAccount: config.OwnerAccount, Bucket: config.Bucket, Key: objectKey, VersionID: "synthetic-" + sha, TenantID: tenant, Kind: kind, Identity: a.Identity, SHA256: sha, RetainUntil: now.Add(7 * 24 * time.Hour).Truncate(time.Second), KMSKeyARN: config.KMSKeyARN}
		accepted.References = append(accepted.References, publication.ArtifactRef{Kind: kind, SHA256: sha, Reference: reference})
	}
	if e = publication.ValidateAccepted(accepted); e != nil {
		t.Fatal(e)
	}
	if e = publication.ValidateHistory(accepted, events, policy, true); e != nil {
		t.Fatal(e)
	}
	store := &retainedHTTPStore{events: map[string][]ledger.Event{tenant: events}}
	trust := &retainedHTTPTrust{views: map[string]publication.View{tenant: {Accepted: accepted, Policy: policy, CustodyStatus: publication.CustodyStatus}}, rings: map[string]truststate.Keyring{tenant: ring}}
	server, e := New(Config{Store: store, Retained: trust, Credentials: []Credential{{TenantID: tenant, Role: "writer", TokenHash: TokenHash("synthetic-retained-writer")}, {TenantID: tenant, Role: "reader", TokenHash: TokenHash("synthetic-retained-reader")}, {TenantID: "other-tenant", Role: "writer", TokenHash: TokenHash("synthetic-other-tenant")}}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}
	return &retainedHTTPFixture{server: server, store: store, trust: trust, accepted: accepted, key: key, now: now}
}
func retainedHTTPRequest(server *Server, method, path, body, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if method != "GET" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	return response
}

const retainedHTTPEvent = `{"id":"new-synthetic-event","actor":"operator-assertion","action":"synthetic.append","resource":"synthetic-resource","data":{"x":1}}`

func TestRetainedHTTPAppendStatusAndBoundedPrefixExport(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 2, 1)
	response := retainedHTTPRequest(f.server, "GET", "/api/status?tenant_id=other-tenant", "", "synthetic-retained-reader")
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var st status
	if e := json.Unmarshal(response.Body.Bytes(), &st); e != nil {
		t.Fatal(e)
	}
	if st.TenantID != "synthetic-retained" || st.RecordCount != 2 || st.UnanchoredCount != 1 || st.CheckpointStatus != "retained" || st.TrustMode != "retained_manifest" || st.CustodyStatus != publication.CustodyStatus || !st.Verification.Valid {
		t.Fatal("retained/pending status", response.Body.String())
	}
	var fields map[string]json.RawMessage
	json.Unmarshal(response.Body.Bytes(), &fields)
	if string(fields["independent_custody_verified"]) != "false" {
		t.Fatal("independence must be explicit false", response.Body.String())
	}
	if f.store.maxEvents != 10000 || f.store.maxBytes != 16<<20 || f.store.legacyReads != 0 || f.trust.tenant != "synthetic-retained" {
		t.Fatal("bounded tenant-scoped retained read")
	}
	response = retainedHTTPRequest(f.server, "GET", "/api/export", "", "synthetic-retained-reader")
	if response.Code != 200 || !strings.Contains(response.Header().Get("Content-Disposition"), "retained-evidence") {
		t.Fatal("export", response.Code, response.Body.String())
	}
	var bundle publication.Bundle
	if e := json.Unmarshal(response.Body.Bytes(), &bundle); e != nil {
		t.Fatal(e)
	}
	if len(bundle.Events) != 1 || bundle.Events[0].Sequence != 1 || bundle.Accepted.State.Receipt.Sequence != 1 {
		t.Fatal("export leaked unretained tail")
	}
	if e := publication.VerifyBundle(bundle, "synthetic-retained", f.trust.rings["synthetic-retained"], 1); e != nil {
		t.Fatal("offline bundle acceptance", e)
	}
	response = retainedHTTPRequest(f.server, "POST", "/api/events", retainedHTTPEvent, "synthetic-retained-writer")
	if response.Code != 201 {
		t.Fatal("append", response.Code, response.Body.String())
	}
	if f.store.checked != 1 || f.store.unchecked != 0 || f.store.tenant != "synthetic-retained" || len(f.store.events["synthetic-retained"]) != 3 {
		t.Fatal("append bypassed retained checked boundary")
	}
	response = retainedHTTPRequest(f.server, "GET", "/api/status", "", "synthetic-retained-writer")
	json.Unmarshal(response.Body.Bytes(), &st)
	if st.UnanchoredCount != 2 || !st.Verification.Valid {
		t.Fatal("new commit was mislabeled retained", response.Body.String())
	}
}

func TestRetainedHTTPMissingTrustNeverFallsBackToLegacy(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 0, 0)
	directory := evidence.Directory{Path: t.TempDir()}
	public := f.key.Public().(ed25519.PublicKey)
	if _, e := directory.Seal("synthetic-retained", nil, public, f.key, time.Now().UTC()); e != nil {
		t.Fatal(e)
	}
	f.server.cfg.PublicKey = public
	f.server.cfg.Checkpoints = directory
	f.server.cfg.MaxCheckpointAge = time.Hour
	f.trust.err = errors.New("synthetic private cloud response secret-marker")
	response := retainedHTTPRequest(f.server, "GET", "/api/status", "", "synthetic-retained-reader")
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var st status
	json.Unmarshal(response.Body.Bytes(), &st)
	if st.Verification.Valid || st.CheckpointStatus != "unavailable" || strings.Contains(response.Body.String(), "secret-marker") {
		t.Fatal("missing trust status", response.Body.String())
	}
	for _, route := range []string{"/api/export", "/api/events"} {
		method, body := "GET", ""
		if route == "/api/events" {
			method = "POST"
			body = retainedHTTPEvent
		}
		response = retainedHTTPRequest(f.server, method, route, body, "synthetic-retained-writer")
		if response.Code != 409 || strings.Contains(response.Body.String(), "secret-marker") {
			t.Fatal("missing retained trust fell back or leaked", route, response.Code, response.Body.String())
		}
	}
	if f.store.checked != 0 || f.store.legacyReads != 0 || len(f.store.events["synthetic-retained"]) != 0 {
		t.Fatal("legacy path or unchecked write reached")
	}
}

func TestRetainedHTTPInvalidHistoryAndFreshnessFailClosed(t *testing.T) {
	for _, name := range []string{"stale", "tampered", "truncated", "self-consistent-rewrite", "malformed-state", "future"} {
		t.Run(name, func(t *testing.T) {
			f := retainedHTTPFixtureNew(t, 2, 1)
			if name == "future" {
				f = retainedHTTPFixtureAt(t, 2, 1, proof.NormalizeTimestampUTC(time.Now().Add(time.Hour)))
			}
			view := f.trust.views["synthetic-retained"]
			switch name {
			case "stale":
				view.Policy.MaxAge = time.Nanosecond
			case "tampered":
				f.store.events["synthetic-retained"][0].Actor = "changed"
			case "truncated":
				f.store.events["synthetic-retained"] = nil
			case "self-consistent-rewrite":
				events := f.store.events["synthetic-retained"]
				events[0].Actor = "rewritten"
				previous := proof.GenesisHash
				for i := range events {
					events[i].HashChain = proof.ComputeHashV2(ledger.Domain("synthetic-retained"), previous, events[i].Record().Fields...)
					previous = events[i].HashChain
				}
				if e := ledger.VerifyEvents("synthetic-retained", events); e != nil {
					t.Fatal("rewrite should pass internal verification", e)
				}
			case "malformed-state":
				view.Accepted.State.CheckpointSHA256 = strings.Repeat("0", 64)
			}
			f.trust.views["synthetic-retained"] = view
			response := retainedHTTPRequest(f.server, "GET", "/api/status", "", "synthetic-retained-reader")
			if response.Code != 200 {
				t.Fatal(response.Code, response.Body.String())
			}
			var st status
			json.Unmarshal(response.Body.Bytes(), &st)
			if st.Verification.Valid || st.UnanchoredCount < 0 || st.CheckpointStatus == "retained" {
				t.Fatal("false retained success", response.Body.String())
			}
			if name == "stale" && st.CheckpointStatus != "stale" {
				t.Fatal("stale status", response.Body.String())
			}
			response = retainedHTTPRequest(f.server, "POST", "/api/events", retainedHTTPEvent, "synthetic-retained-writer")
			if response.Code != 409 {
				t.Fatal("invalid trust allowed append", response.Code, response.Body.String())
			}
			response = retainedHTTPRequest(f.server, "GET", "/api/export", "", "synthetic-retained-reader")
			if response.Code != 409 {
				t.Fatal("invalid trust allowed export", response.Code, response.Body.String())
			}
			if len(f.store.events["synthetic-retained"]) > 2 {
				t.Fatal("failed request changed history")
			}
		})
	}
}

func TestRetainedHTTPHistoricalBundleUsesPinnedTenantPolicy(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 2, 1)
	response := retainedHTTPRequest(f.server, "GET", "/api/export", "", "synthetic-retained-reader")
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	body := response.Body.String()
	f.trust.err = publication.ErrTrust
	view := f.trust.views["synthetic-retained"]
	view.Policy.MaxAge = time.Nanosecond
	f.trust.views["synthetic-retained"] = view
	response = retainedHTTPRequest(f.server, "POST", "/api/verify-bundle", body, "synthetic-retained-reader")
	var result verification
	json.Unmarshal(response.Body.Bytes(), &result)
	if response.Code != 200 || !result.Valid || result.VerifiedCount != 1 {
		t.Fatal("historical verification incorrectly required live custody/freshness", response.Code, response.Body.String())
	}
	var bundle publication.Bundle
	json.Unmarshal([]byte(body), &bundle)
	bundle.Events[0].Actor = "edited-after-export"
	changed, _ := json.Marshal(bundle)
	response = retainedHTTPRequest(f.server, "POST", "/api/verify-bundle", string(changed), "synthetic-retained-reader")
	json.Unmarshal(response.Body.Bytes(), &result)
	if response.Code != 200 || result.Valid {
		t.Fatal("tampered historical bundle accepted", response.Body.String())
	}
	ring := f.trust.rings["synthetic-retained"]
	ring.TenantID = "other-tenant"
	ring.Domain = ledger.Domain(ring.TenantID)
	f.trust.rings["other-tenant"] = ring
	response = retainedHTTPRequest(f.server, "POST", "/api/verify-bundle", body, "synthetic-other-tenant")
	json.Unmarshal(response.Body.Bytes(), &result)
	if response.Code != 200 || result.Valid {
		t.Fatal("cross-tenant bundle accepted", response.Body.String())
	}
	delete(f.trust.rings, "synthetic-retained")
	response = retainedHTTPRequest(f.server, "POST", "/api/verify-bundle", body, "synthetic-retained-reader")
	if response.Code != 503 {
		t.Fatal("artifact supplied its own trusted policy", response.Code, response.Body.String())
	}
}

func TestRetainedHTTPAuthTenantAndCookieCSRF(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 0, 0)
	for _, token := range []string{"", "invalid-token"} {
		response := retainedHTTPRequest(f.server, "POST", "/api/events", retainedHTTPEvent, token)
		if response.Code != 401 {
			t.Fatal("unauthenticated append", response.Code)
		}
	}
	response := retainedHTTPRequest(f.server, "POST", "/api/events", retainedHTTPEvent, "synthetic-retained-reader")
	if response.Code != 403 {
		t.Fatal("reader append", response.Code)
	}
	response = retainedHTTPRequest(f.server, "POST", "/api/events", strings.Replace(retainedHTTPEvent, `"id":`, `"tenant_id":"other-tenant","id":`, 1), "synthetic-retained-writer")
	if response.Code != 400 {
		t.Fatal("browser tenant override", response.Code)
	}
	response = retainedHTTPRequest(f.server, "POST", "/api/events", retainedHTTPEvent, "synthetic-other-tenant")
	if response.Code != 409 || f.trust.tenant != "other-tenant" {
		t.Fatal("credential tenant did not control trust resolution", response.Code)
	}
	response = retainedHTTPRequest(f.server, "POST", "/api/session", `{"token":"synthetic-retained-writer"}`, "")
	if response.Code != 200 {
		t.Fatal("login", response.Code, response.Body.String())
	}
	var session identity
	json.Unmarshal(response.Body.Bytes(), &session)
	cookies := response.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("session cookie missing")
	}
	request := httptest.NewRequest("POST", "http://localhost/api/events", strings.NewReader(retainedHTTPEvent))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(cookies[0])
	recorder := httptest.NewRecorder()
	f.server.ServeHTTP(recorder, request)
	if recorder.Code != 403 || f.store.checked != 0 {
		t.Fatal("cookie write without CSRF", recorder.Code)
	}
	request = httptest.NewRequest("POST", "http://localhost/api/events", strings.NewReader(retainedHTTPEvent))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-CSRF-Token", session.CSRF)
	request.Header.Set("Origin", "https://evil.invalid")
	request.AddCookie(cookies[0])
	recorder = httptest.NewRecorder()
	f.server.ServeHTTP(recorder, request)
	if recorder.Code != 403 {
		t.Fatal("cross-origin cookie write")
	}
	request = httptest.NewRequest("POST", "http://localhost/api/events", strings.NewReader(retainedHTTPEvent))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-CSRF-Token", session.CSRF)
	request.Header.Set("Origin", "http://localhost")
	request.AddCookie(cookies[0])
	recorder = httptest.NewRecorder()
	f.server.ServeHTTP(recorder, request)
	if recorder.Code != 201 || f.store.checked != 1 {
		t.Fatal("valid CSRF session write", recorder.Code, recorder.Body.String())
	}
}

func TestRetainedHTTPUsesCurrentClockInsideCheckedAppend(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 0, 0)
	view := f.trust.views["synthetic-retained"]
	view.Policy.Now = time.Unix(1, 0).UTC()
	f.trust.views["synthetic-retained"] = view
	response := retainedHTTPRequest(f.server, "POST", "/api/events", retainedHTTPEvent, "synthetic-retained-writer")
	if response.Code != 201 {
		t.Fatal("API used stale provider clock", response.Code, response.Body.String())
	}
	fresh := retainedHTTPFixtureAt(t, 0, 0, proof.NormalizeTimestampUTC(time.Now()))
	v := fresh.trust.views["synthetic-retained"]
	v.Policy.MaxAge = 500 * time.Millisecond
	v.Policy.Now = time.Unix(1, 0).UTC()
	fresh.trust.views["synthetic-retained"] = v
	fresh.store.beforeCheck = func() {
		policy := v.Policy
		policy.Now = time.Now().UTC()
		if e := truststate.VerifyLive(v.Accepted.State, nil, policy); e != nil {
			t.Fatal("checkpoint must initially be fresh", e)
		}
		time.Sleep(600 * time.Millisecond)
	}
	response = retainedHTTPRequest(fresh.server, "POST", "/api/events", retainedHTTPEvent, "synthetic-retained-writer")
	if response.Code != 409 || fresh.store.checked != 1 || len(fresh.store.events["synthetic-retained"]) != 0 {
		t.Fatal("freshness not rechecked at checked append", response.Code, response.Body.String())
	}
}

func TestRetainedHTTPRequiresBoundedStore(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 0, 0)
	cfg := f.server.cfg
	cfg.Store = &capacityTestStore{}
	if _, e := New(cfg); e == nil {
		t.Fatal("retained mode accepted unbounded store")
	}
}

package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/evidence"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/jackc/pgx/v5"
)

// These acceptance tests require the owner's disposable PostgreSQL fixture and
// local listener permission. Custody is the existing synthetic local transport.
func TestDeploymentReadinessPostgres(t *testing.T) {
	f := newRecoveryFixture(t)
	check := func(server *httpapi.Server, token, host string, want int) []byte {
		t.Helper()
		req := httptest.NewRequest("GET", "http://localhost/api/readiness", nil)
		req.Host = host
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("readiness status=%d want=%d body=%s", w.Code, want, w.Body.String())
		}
		for _, forbidden := range []string{"head_hash", "synthetic-resource", "synthetic-actor", "synthetic-integration-writer", "checkpoint\":{", "reference\":"} {
			if strings.Contains(w.Body.String(), forbidden) {
				t.Fatalf("readiness exposes unnecessary evidence field %q", forbidden)
			}
		}
		return w.Body.Bytes()
	}
	const writer = "synthetic-integration-writer"
	check(f.Server, "", "localhost", 401)
	check(f.Server, writer, "attacker.invalid", 400)
	check(f.Server, writer, "localhost", 200)
	f.Append(t, "deployment-pending")
	check(f.Server, writer, "localhost", 503)
	f.Sign(t, true)
	if _, err := f.Worker(strings.Repeat("6", 64)).RunOnce(f.Ctx); err != nil {
		t.Fatal("publish pending readiness record", err)
	}
	check(f.Server, writer, "localhost", 200)

	newAPI := func(retained httpapi.RetainedTrust, credentials []httpapi.Credential) *httpapi.Server {
		t.Helper()
		server, err := httpapi.New(httpapi.Config{Store: f.App, Retained: retained, Credentials: credentials, Origin: "http://localhost", Static: http.NotFoundHandler(), PublicKey: f.Private.Public().(ed25519.PublicKey), Checkpoints: evidence.Directory{Path: filepath.Join(f.Root, "empty-checkpoints")}, MaxCheckpointAge: time.Hour})
		if err != nil {
			t.Fatal(err)
		}
		return server
	}
	retained := publication.Providers{f.Tenant: f.Provider}
	restricted := newAPI(retained, []httpapi.Credential{
		{TenantID: f.Tenant, PrincipalID: "deployment-ingest", Kind: httpapi.KindMachine, Scopes: []string{httpapi.ScopeFinanceImport}, TokenHash: httpapi.TokenHash("deployment-import-only")},
		{TenantID: "other-tenant", PrincipalID: "deployment-other", Kind: httpapi.KindHuman, Roles: []string{"auditor"}, TokenHash: httpapi.TokenHash("deployment-other-reader")},
	})
	check(restricted, "deployment-import-only", "localhost", 403)
	raw := check(restricted, "deployment-other-reader", "localhost", 503)
	if bytes.Contains(raw, []byte(f.Tenant)) {
		t.Fatal("foreign tenant readiness leaked fixture tenant")
	}
	legacy := newAPI(nil, []httpapi.Credential{{TenantID: f.Tenant, Role: "reader", TokenHash: httpapi.TokenHash("deployment-legacy-reader")}})
	check(legacy, "deployment-legacy-reader", "localhost", 503)
	f.Provider.MaxAge = time.Nanosecond
	check(f.Server, writer, "localhost", 503)
	f.Provider.MaxAge = time.Hour
	check(f.Server, writer, "localhost", 200)
	original := f.Custody.Dir
	f.Custody.Dir = filepath.Join(f.Root, "missing-custody")
	check(f.Server, writer, "localhost", 503)
	// Required custody failure also continues to block business writes.
	refused := integrationRequest(f.Server, "POST", "/api/events", `{"id":"deployment-refused","actor":"fixture","action":"append","resource":"fixture","data":{}}`)
	if refused.Code != 409 && refused.Code != 503 {
		t.Fatalf("custody outage accepted write: %d", refused.Code)
	}
	f.Custody.Dir = original
	check(f.Server, writer, "localhost", 200)
	faultAdminTx(t, f, func(tx pgx.Tx) {
		if _, err := tx.Exec(f.Ctx, `UPDATE auditproof.events SET actor='deployment-privileged-tamper' WHERE tenant_id=$1`, f.Tenant); err != nil {
			t.Fatal("deliberate isolated history tamper", err)
		}
	})
	check(f.Server, writer, "localhost", 503)
	t.Log("Actual restricted PostgreSQL and synthetic retained custody: fresh/pending/published/stale/outage/tamper/tenant/scope/Host readiness boundaries verified")
}

func deploy61Certificate(t *testing.T) ([]byte, []byte, *x509.CertPool) {
	t.Helper()
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(61), Subject: pkix.Name{CommonName: "localhost synthetic deployment fixture"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, private)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("append fixture CA")
	}
	return certPEM, keyPEM, roots
}

func TestDeploymentServeTLSProcessPostgres(t *testing.T) {
	f := newRecoveryFixture(t)
	if err := os.Chmod(f.Root, 0700); err != nil {
		t.Fatal("make owned fixture secret directory private", err)
	}
	certPEM, keyPEM, roots := deploy61Certificate(t)
	config := filepath.Join(f.Root, "api-config")
	if err := os.Mkdir(config, 0700); err != nil {
		t.Fatal(err)
	}
	token := "deployment-fixture-reviewer-token"
	if err := httpapi.UpdatePolicyFile(f.Ctx, filepath.Join(config, "auth.json"), func(policy *httpapi.AuthFile) error {
		policy.Credentials = []httpapi.Credential{{TenantID: f.Tenant, PrincipalID: "deployment-reviewer", Kind: httpapi.KindHuman, Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash(token)}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(f.Root, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("api-config/public.key", []byte(base64.RawURLEncoding.EncodeToString(f.Private.Public().(ed25519.PublicKey))))
	certPath := write("server-cert.pem", certPEM)
	keyPath := write("server-key.pem", keyPEM)
	dsnPath := write("database-url", []byte(f.AppURL))
	binary := filepath.Join(f.Root, "auditproof-deployment")
	build := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, "./cmd/auditproof")
	build.Dir = "../.."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build production serve executable: %v %s", err, output)
	}
	reserved, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := reserved.Addr().String()
	if err = reserved.Close(); err != nil {
		t.Fatal(err)
	}
	origin := "https://" + addr
	cmd := exec.CommandContext(f.Ctx, binary, "serve", "--deployment-mode", "reference", "--hsts-include-subdomains", "--addr", addr, "--origin", origin, "--config", config, "--checkpoints", filepath.Join(f.Root, "legacy-checkpoints"), "--database-url-file", dsnPath, "--tls-cert", certPath, "--tls-key", keyPath)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir()}
	var logs bytes.Buffer
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if err = cmd.Start(); err != nil {
		t.Fatal("start owned serve fixture", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stopped := false
	stop := func() error {
		if stopped {
			return nil
		}
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case e := <-done:
			stopped = true
			return e
		case <-time.After(12 * time.Second):
			_ = cmd.Process.Kill()
			<-done
			stopped = true
			return errors.New("serve fixture did not shut down gracefully")
		}
	}
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Error(err)
		}
	})
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second}
	deadline := time.Now().Add(15 * time.Second)
	for {
		resp, e := client.Get(origin + "/healthz")
		if e == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
		}
		select {
		case e := <-done:
			stopped = true
			safeLogs := logs.String()
			for _, secret := range []string{f.AppURL, token, string(keyPEM)} {
				safeLogs = strings.ReplaceAll(safeLogs, secret, "[REDACTED]")
			}
			t.Fatalf("serve exited before health: %v; sanitized child log: %s", e, safeLogs)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("owned serve TLS readiness timeout")
		}
		time.Sleep(30 * time.Millisecond)
	}
	for _, version := range []uint16{tls.VersionTLS12, tls.VersionTLS13} {
		conn, e := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", addr, &tls.Config{RootCAs: roots, ServerName: "localhost", MinVersion: version, MaxVersion: version})
		if e != nil {
			t.Fatalf("supported TLS %x refused: %v", version, e)
		}
		conn.Close()
	}
	for _, tc := range []struct {
		name string
		cfg  *tls.Config
	}{
		{"wrong CA", &tls.Config{RootCAs: x509.NewCertPool(), ServerName: "localhost", MinVersion: tls.VersionTLS12}},
		{"wrong hostname", &tls.Config{RootCAs: roots, ServerName: "wrong.invalid", MinVersion: tls.VersionTLS12}},
		{"obsolete TLS", &tls.Config{RootCAs: roots, ServerName: "localhost", MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11}},
	} {
		conn, e := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", addr, tc.cfg)
		if e == nil {
			conn.Close()
			t.Errorf("%s unexpectedly accepted", tc.name)
		}
	}
	request := func(method, path, body, host, requestOrigin string, cookie *http.Cookie, headers map[string]string) (int, http.Header, []byte, []*http.Cookie) {
		t.Helper()
		req, e := http.NewRequestWithContext(f.Ctx, method, origin+path, strings.NewReader(body))
		if e != nil {
			t.Fatal(e)
		}
		if host != "" {
			req.Host = host
		}
		if requestOrigin != "" {
			req.Header.Set("Origin", requestOrigin)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, e := client.Do(req)
		if e != nil {
			t.Fatal("TLS HTTP request", e)
		}
		defer resp.Body.Close()
		raw, e := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if e != nil {
			t.Fatal(e)
		}
		return resp.StatusCode, resp.Header, raw, resp.Cookies()
	}
	status, _, _, _ := request("GET", "/healthz", "", "spoof.invalid", "", nil, map[string]string{"X-Forwarded-Host": addr, "X-Forwarded-Proto": "https"})
	if status != 400 {
		t.Fatalf("forwarded Host bypass: %d", status)
	}
	status, _, _, _ = request("POST", "/api/session", fmt.Sprintf(`{"token":%q}`, token), "", "https://attacker.invalid", nil, nil)
	if status != 403 {
		t.Fatalf("cross-origin login: %d", status)
	}
	status, headers, raw, cookies := request("POST", "/api/session", fmt.Sprintf(`{"token":%q}`, token), "", origin, nil, map[string]string{"X-Forwarded-Proto": "http"})
	if status != 200 || len(cookies) != 1 {
		t.Fatalf("TLS login status=%d cookies=%d", status, len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != "__Host-auditproof_session" || cookie.Domain != "" || cookie.Path != "/" || !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("TLS session cookie missing protection")
	}
	if headers.Get("Strict-Transport-Security") != "max-age=31536000; includeSubDomains" || headers.Get("Cache-Control") != "no-store" {
		t.Fatal("TLS response missing security/cache headers")
	}
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	if err = json.Unmarshal(raw, &session); err != nil || session.CSRF == "" {
		t.Fatal("login did not supply CSRF token")
	}
	status, _, _, _ = request("DELETE", "/api/session", "", "", origin, cookie, nil)
	if status != 403 {
		t.Fatalf("cookie logout without CSRF: %d", status)
	}
	status, _, _, _ = request("GET", "/api/readiness", "", "", "", cookie, nil)
	if status != 503 {
		t.Fatalf("reference startup claimed production readiness: %d", status)
	}
	probeTokenPath := write("probe-token", []byte(token))
	for _, mode := range []string{"liveness", "readiness"} {
		args := []string{"probe", "--origin", origin, "--mode", mode, "--ca-file", certPath}
		if mode == "readiness" {
			args = append(args, "--token-file", probeTokenPath)
		}
		probe := exec.CommandContext(f.Ctx, binary, args...)
		probe.Env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir()}
		output, probeErr := probe.CombinedOutput()
		if mode == "liveness" {
			if probeErr != nil || !bytes.Contains(output, []byte(`"status":"ok"`)) {
				t.Fatal("source-built TLS liveness probe failed")
			}
		} else if probeErr == nil {
			t.Fatal("source-built probe accepted legacy readiness")
		}
		if bytes.Contains(output, []byte(token)) || bytes.Contains(output, []byte(f.AppURL)) {
			t.Fatal("source-built probe exposed credentials")
		}
	}
	status, _, _, _ = request("DELETE", "/api/session", "", "", origin, cookie, map[string]string{"X-CSRF-Token": session.CSRF})
	if status != 204 {
		t.Fatalf("authorized logout: %d", status)
	}
	if err = stop(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), f.AppURL) || strings.Contains(logs.String(), string(keyPEM)) || strings.Contains(logs.String(), token) {
		t.Fatal("serve logs exposed private fixture credentials")
	}
	t.Log("Source-built serve process: reference-mode TLS1.2/1.3, CA/name/obsolete-version negatives, private DSN input, HTTPS cookie/Host/CSRF boundaries and graceful shutdown verified; hardened retained/cloud deployment is separate")
}

// The CA path is opt-in because this check requires the root-owned PostgreSQL
// fixture to have TLS enabled before execution. It never changes that service.
func TestDeploymentDatabaseTLSPostgres(t *testing.T) {
	caFile := os.Getenv("AUDITPROOF_TEST_DATABASE_CA_FILE")
	if caFile == "" {
		t.Skip("requires root-coordinated PostgreSQL TLS fixture and CA")
	}
	f := newRecoveryFixture(t)
	u, err := url.Parse(f.AppURL)
	if err != nil {
		t.Fatal("parse private fixture connection configuration")
	}
	q := u.Query()
	q.Set("sslmode", "verify-full")
	q.Set("sslrootcert", caFile)
	q.Set("application_name", "auditproof-deployment-tls")
	u.RawQuery = q.Encode()
	store, err := ledger.New(f.Ctx, u.String())
	if err != nil {
		t.Fatal("verified TLS restricted database connection failed")
	}
	defer store.Close()
	if err = store.Ping(f.Ctx); err != nil {
		t.Fatal("verified TLS restricted database ping failed")
	}
	var count, encrypted int
	if err = f.Admin.QueryRow(f.Ctx, `SELECT count(*),count(*) FILTER (WHERE s.ssl) FROM pg_stat_activity a JOIN pg_stat_ssl s ON s.pid=a.pid WHERE a.datname=current_database() AND a.application_name='auditproof-deployment-tls' AND a.usename=$1`, u.User.Username()).Scan(&count, &encrypted); err != nil || count == 0 || encrypted != count {
		t.Fatalf("database TLS observation count=%d encrypted=%d error=%v", count, encrypted, err)
	}
	badCert, _, _ := deploy61Certificate(t)
	wrongCA := filepath.Join(f.Root, "wrong-database-ca.pem")
	if err = os.WriteFile(wrongCA, badCert, 0600); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"wrong-ca", "wrong-hostname"} {
		bad := *u
		bq := bad.Query()
		if kind == "wrong-ca" {
			bq.Set("sslrootcert", wrongCA)
		} else {
			bad.Host = net.JoinHostPort("localhost", u.Port())
		}
		bad.RawQuery = bq.Encode()
		ctx, cancel := context.WithTimeout(f.Ctx, 5*time.Second)
		rejected, e := pgx.Connect(ctx, bad.String())
		if e == nil {
			rejected.Close(ctx)
		}
		cancel()
		if e == nil {
			t.Fatalf("verified PostgreSQL TLS accepted %s", kind)
		}
		var hostnameError x509.HostnameError
		var authorityError x509.UnknownAuthorityError
		if kind == "wrong-hostname" && !errors.As(e, &hostnameError) {
			t.Fatal("wrong-hostname database attempt failed before certificate hostname validation")
		}
		if kind == "wrong-ca" && !errors.As(e, &authorityError) {
			t.Fatal("wrong-CA database attempt failed before certificate authority validation")
		}
	}
	t.Log("Actual pg_stat_ssl confirms encrypted restricted connection; verify-full wrong-CA and wrong-hostname connections reject without plaintext fallback")
}

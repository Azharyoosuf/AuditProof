// Command auditproof runs the API, publishes independent checkpoints, or verifies exports.
package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/evidence"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/mfa"
	"github.com/azharyoosuf/auditproof/internal/mfastore"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/azharyoosuf/auditproof/web"
	"github.com/jackc/pgx/v5"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("auditproof stopped", "error", err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: auditproof <serve|migrate|init|identity|mfa|checkpoint|verify|verify-retained|verify-financial|verify-report|schedule-worker|probe> [flags]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch args[0] {
	case "serve":
		return serve(ctx, args[1:])
	case "probe":
		return runProbe(ctx, args[1:], os.Stdout)
	case "schedule-worker":
		return runScheduleWorker(ctx, args[1:], os.Stdout)
	case "mfa":
		return runMFA(ctx, args[1:], os.Stdout)
	case "identity":
		return runIdentity(ctx, args[1:], os.Stdout)
	case "init":
		return initialize(args[1:])
	case "migrate":
		return migrate(ctx, args[1:])
	case "checkpoint":
		return checkpoint(ctx, args[1:])
	case "verify":
		return verify(args[1:])
	case "verify-retained":
		return verifyRetained(args[1:])
	case "verify-report":
		return verifyReport(ctx, args[1:], os.Stdout)
	case "verify-financial":
		return verifyFinancial(ctx, args[1:], os.Stdout)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}
func loadKey(path string, n int) ([]byte, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	key, e := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(b)))
	if e != nil || len(key) != n {
		return nil, errors.New("invalid key file")
	}
	return key, nil
}
func writeNew(path string, data []byte, mode os.FileMode) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	return closeErr
}

func initialize(args []string) error {
	f := flag.NewFlagSet("init", flag.ContinueOnError)
	keys := f.String("keys", ".local/keys", "private signer key directory")
	config := f.String("config", ".local/config", "server public key and credential policy directory")
	anchors := f.String("checkpoints", ".local/checkpoints", "independent checkpoint directory")
	credentialsPath := f.String("credentials-file", ".local/operator-credentials.json", "operator-only initial credential output")
	tenant := f.String("tenant", "demo", "initial tenant")
	if e := f.Parse(args); e != nil {
		return e
	}
	if e := ledger.ValidateTenant(*tenant); e != nil {
		return e
	}
	// Initialization never overwrites a key or an existing policy.
	if _, e := os.Stat(filepath.Join(*config, "auth.json")); e == nil {
		return errors.New("already initialized; refusing to overwrite credentials")
	}
	for _, p := range []string{*keys, *config, *anchors} {
		if e := os.MkdirAll(p, 0700); e != nil {
			return e
		}
	}
	pub, priv, e := proof.GenerateKeyPair()
	if e != nil {
		return e
	}
	writer, e := httpapi.RandomToken()
	if e != nil {
		return e
	}
	reader, e := httpapi.RandomToken()
	if e != nil {
		return e
	}
	policy := httpapi.AuthFile{Credentials: []httpapi.Credential{{TenantID: *tenant, Role: "writer", TokenHash: httpapi.TokenHash(writer)}, {TenantID: *tenant, Role: "reader", TokenHash: httpapi.TokenHash(reader)}}}
	b, e := json.MarshalIndent(policy, "", "  ")
	if e != nil {
		return e
	}
	if e = writeNew(filepath.Join(*keys, "private.key"), []byte(base64.RawURLEncoding.EncodeToString(priv)+"\n"), 0600); e != nil {
		return e
	}
	if e = writeNew(filepath.Join(*config, "public.key"), []byte(base64.RawURLEncoding.EncodeToString(pub)+"\n"), 0644); e != nil {
		return e
	}
	if e = writeNew(filepath.Join(*config, "auth.json"), b, 0600); e != nil {
		return e
	}
	creds, e := json.MarshalIndent(map[string]string{"writer": writer, "reader": reader}, "", "  ")
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(*credentialsPath), 0700); e != nil {
		return e
	}
	if e = writeNew(*credentialsPath, creds, 0600); e != nil {
		return e
	}
	if _, e = (evidence.Directory{Path: *anchors}).Seal(*tenant, nil, pub, priv, time.Now().UTC()); e != nil {
		return e
	}
	fmt.Printf("Initialized tenant %s. Credentials are in %s; protect this file. No secrets were printed.\n", *tenant, *credentialsPath)
	return nil
}

func migrate(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("migrate", flag.ContinueOnError)
	if e := f.Parse(args); e != nil {
		return e
	}
	dsn := os.Getenv("AUDITPROOF_ADMIN_DATABASE_URL")
	if dsn == "" {
		return errors.New("AUDITPROOF_ADMIN_DATABASE_URL is required only for migration")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, e := pgx.Connect(ctx, dsn)
	if e != nil {
		return e
	}
	defer conn.Close(context.Background())
	e = migrations.Apply(ctx, conn)
	if e != nil {
		return e
	}
	fmt.Println("PostgreSQL schema and append-only roles installed")
	return nil
}

func serve(ctx context.Context, args []string) (result error) {
	f := flag.NewFlagSet("serve", flag.ContinueOnError)
	mfaRequired := f.Bool("mfa-required", false, "require built-in human MFA; must match protected live policy")
	mfaRPID := f.String("mfa-rp-id", "", "stable MFA relying party ID")
	mfaKeyFile := f.String("mfa-key-file", "", "private MFA state encryption key file")
	addr := f.String("addr", "127.0.0.1:8080", "listen address")
	origin := f.String("origin", "http://127.0.0.1:8080", "exact browser origin; HTTPS required outside loopback")
	hstsIncludeSubDomains := f.Bool("hsts-include-subdomains", false, "include descendant hosts in HSTS; requires HTTPS control for all descendants")
	config := f.String("config", ".local/config", "public key and credential policy directory")
	anchors := f.String("checkpoints", ".local/checkpoints", "legacy read-only checkpoint reference")
	retainedConfig := f.String("retained-config", "", "operator retained trust configuration; no legacy fallback")
	maxAge := f.Duration("max-checkpoint-age", 24*time.Hour, "maximum trusted checkpoint age")
	mode := f.String("deployment-mode", "reference", "reference or hardened deployment")
	databaseFile := f.String("database-url-file", "", "private database URL file, exclusive with AUDITPROOF_DATABASE_URL")
	certificateFile := f.String("tls-cert", "", "direct TLS certificate PEM file")
	keyFile := f.String("tls-key", "", "private direct TLS key PEM file")
	if e := f.Parse(args); e != nil {
		return e
	}
	if f.NArg() != 0 {
		return errors.New("unexpected serve arguments")
	}
	if *hstsIncludeSubDomains && !strings.HasPrefix(*origin, "https://") {
		return errors.New("HSTS includeSubDomains requires HTTPS origin")
	}
	dsn, transport, e := prepareDeployment(deploymentOptions{mode: *mode, origin: *origin, retainedConfig: *retainedConfig, databaseFile: *databaseFile, certificateFile: *certificateFile, keyFile: *keyFile}, os.Getenv("AUDITPROOF_DATABASE_URL"))
	if e != nil {
		return e
	}
	var pub ed25519.PublicKey
	var retained httpapi.RetainedTrust
	if *retainedConfig != "" {
		cfg, err := publication.LoadConfig(*retainedConfig)
		if err != nil {
			return err
		}
		providers, err := publication.NewProviders(ctx, cfg)
		if err != nil {
			return err
		}
		retained = providers
	} else {
		pub, e = loadKey(filepath.Join(*config, "public.key"), ed25519.PublicKeySize)
		if e != nil {
			return e
		}
	}
	policy := httpapi.FilePolicy{Path: filepath.Join(*config, "auth.json")}
	_, e = policy.Credentials(ctx)
	if e != nil {
		return e
	}
	// Requests may drain after the signal context is cancelled. Cancel them only
	// when HTTP shutdown returns, before bounded process-owned cleanup.
	requestCtx, cancelRequests := context.WithCancel(context.Background())
	var closeHTTP func() error
	var closeStores []func()
	defer func() {
		result = errors.Join(result, cleanupAPI(cancelRequests, closeHTTP, closeStores, apiCleanupTimeout))
	}()
	mfaConfig, e := prepareMFA(ctx, policy, *mfaRequired, *mfaRPID, *mfaKeyFile, *origin)
	if e != nil {
		return e
	}
	var manager *mfa.Manager
	if mfaConfig != nil {
		authStore, err := mfastore.New(ctx, dsn)
		if err != nil {
			return errors.New("MFA database unavailable or runtime role unsafe")
		}
		closeStores = append(closeStores, authStore.Close)
		manager, err = mfa.New(ctx, authStore, *mfaConfig)
		if err != nil {
			return errors.New("MFA startup failed; verify protected state key, RP configuration and schema")
		}
	}
	store, e := ledger.New(ctx, dsn)
	if e != nil {
		return errors.New("database startup failed; verify connectivity, schema and restricted role")
	}
	closeStores = append(closeStores, store.Close)
	handler, e := httpapi.New(httpapi.Config{MFA: manager, HSTSIncludeSubDomains: *hstsIncludeSubDomains, Store: store, Retained: retained, PolicySource: policy, PublicKey: pub, Checkpoints: evidence.Directory{Path: *anchors}, Origin: *origin, MaxCheckpointAge: *maxAge, Static: web.Handler()})
	if e != nil {
		return e
	}
	server := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384, TLSConfig: transport}
	server.BaseContext = func(net.Listener) context.Context { return requestCtx }
	closeHTTP = server.Close
	errs := make(chan error, 1)
	go func() {
		if transport != nil {
			errs <- server.ListenAndServeTLS("", "")
		} else {
			errs <- server.ListenAndServe()
		}
	}()
	slog.Info("Auditproof starting", "origin", *origin, "deployment_mode", *mode, "direct_tls", transport != nil)
	select {
	case e = <-errs:
		if errors.Is(e, http.ErrServerClosed) {
			return nil
		}
		return e
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func checkpoint(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("checkpoint", flag.ContinueOnError)
	tenant := f.String("tenant", "demo", "tenant to commit")
	key := f.String("private-key", ".local/keys/private.key", "signer-only private key")
	pubPath := f.String("public-key", ".local/config/public.key", "pinned public key")
	anchors := f.String("checkpoints", ".local/checkpoints", "checkpoint publication directory")
	watch := f.Duration("watch", 0, "repeat interval; zero signs once")
	if e := f.Parse(args); e != nil {
		return e
	}
	if *watch < 0 || (*watch > 0 && *watch < time.Second) {
		return errors.New("watch interval must be zero or at least one second")
	}
	pub, e := loadKey(*pubPath, ed25519.PublicKeySize)
	if e != nil {
		return e
	}
	priv, e := loadKey(*key, ed25519.PrivateKeySize)
	if e != nil {
		return e
	}
	dsn := os.Getenv("AUDITPROOF_DATABASE_URL")
	if dsn == "" {
		return errors.New("AUDITPROOF_DATABASE_URL reader connection is required")
	}
	store, e := ledger.New(ctx, dsn)
	if e != nil {
		return e
	}
	defer store.Close()
	directory := evidence.Directory{Path: *anchors}
	seal := func() error {
		cycle, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		events, e := store.Records(cycle, *tenant)
		if e != nil {
			return e
		}
		cp, e := directory.Seal(*tenant, events, pub, priv, time.Now().UTC())
		if e == nil {
			slog.Info("checkpoint published", "tenant", *tenant, "sequence", cp.Sequence, "record_count", cp.RecordCount)
		}
		return e
	}
	if e = seal(); e != nil {
		return e
	}
	if *watch == 0 {
		return nil
	}
	ticker := time.NewTicker(*watch)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if e = seal(); e != nil {
				return e
			}
		}
	}
}

func verify(args []string) error {
	f := flag.NewFlagSet("verify", flag.ContinueOnError)
	file := f.String("bundle", "", "JSON export to verify")
	pubPath := f.String("public-key", ".local/config/public.key", "trusted public key file")
	tenant := f.String("tenant", "", "expected tenant, never inferred from untrusted export")
	minimum := f.Int64("min-sequence", 0, "independently retained minimum checkpoint sequence")
	if e := f.Parse(args); e != nil {
		return e
	}
	if *file == "" || *tenant == "" || *minimum < 0 {
		return errors.New("bundle and expected tenant are required; minimum sequence must be nonnegative")
	}
	pub, e := loadKey(*pubPath, ed25519.PublicKeySize)
	if e != nil {
		return e
	}
	input, e := os.Open(*file)
	if e != nil {
		return e
	}
	defer input.Close()
	var b evidence.Bundle
	dec := json.NewDecoder(io.LimitReader(input, 64<<20))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&b); e != nil {
		return e
	}
	var extra any
	if e = dec.Decode(&extra); e != io.EOF {
		return errors.New("trailing or oversized export")
	}
	if e = evidence.VerifyBundle(b, *tenant, pub, *minimum); e != nil {
		return e
	}
	fmt.Printf("Verified %d committed events for tenant %s at checkpoint %d. Historical integrity verified; completeness after this checkpoint is not asserted.\n", len(b.Events), *tenant, b.Checkpoint.Sequence)
	return nil
}

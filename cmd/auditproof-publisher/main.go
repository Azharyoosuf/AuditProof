// Command auditproof-publisher consumes public immutable signer results. It has
// no signing-key option and never signs or provisions cloud infrastructure.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if e := run(ctx, os.Args[1:], os.Stdout); e != nil {
		_, _ = io.WriteString(os.Stderr, "auditproof-publisher: operation unavailable or invalid; no live/independent-custody claim established\n")
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return publication.ErrInvalid
	}
	if args[0] == "help" || args[0] == "--help" {
		_, e := io.WriteString(out, "auditproof-publisher <bootstrap|run-once|run> --config FILE --tenant TENANT --publisher-profile PROFILE\nbootstrap: --state FILE --receipt FILE --genesis-sha SHA --confirm-retained-writes\nrun-once/run: --signer-journal DIR --confirm-retained-writes; run: --poll 5s\nAUDITPROOF_PUBLISHER_DATABASE_URL must select a restricted publisher login. No signing key or provisioning. All uploads use the explicit configured absolute retain-until.\n")
		return e
	}
	mode := args[0]
	if mode != "bootstrap" && mode != "run-once" && mode != "run" {
		return publication.ErrInvalid
	}
	f := flag.NewFlagSet("publisher", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	config := f.String("config", "", "operator retained-trust configuration")
	tenant := f.String("tenant", "", "configured tenant")
	profile := f.String("publisher-profile", "", "separate publisher AWS profile")
	source := f.String("signer-journal", "", "read-only public signer result journal")
	statePath := f.String("state", "", "independently pinned canonical genesis state")
	receiptPath := f.String("receipt", "", "independently pinned canonical genesis receipt")
	genesis := f.String("genesis-sha", "", "independent genesis receipt digest")
	confirm := f.Bool("confirm-retained-writes", false, "explicitly authorize configured retained commitment writes")
	poll := f.Duration("poll", 5*time.Second, "bounded polling interval")
	if f.Parse(args[1:]) != nil || f.NArg() != 0 || !*confirm || *profile == "" || *tenant == "" || *poll < time.Second || *poll > time.Minute {
		return publication.ErrInvalid
	}
	cfg, e := publication.LoadConfig(*config)
	if e != nil {
		return e
	}
	c, e := cfg.Tenant(*tenant)
	if e != nil || *profile == c.Vault.Profile {
		return publication.ErrInvalid
	}
	if !c.MinimumRetention.After(time.Now().UTC()) {
		return publication.ErrInvalid
	}
	policy, e := c.Policy()
	if e != nil {
		return e
	}
	dsn := os.Getenv("AUDITPROOF_PUBLISHER_DATABASE_URL")
	if dsn == "" {
		return publication.ErrInvalid
	}
	queue, e := ledger.NewPublisher(ctx, dsn)
	if e != nil {
		return e
	}
	defer queue.Close()
	pubConfig := c.Vault
	pubConfig.Profile = *profile
	pub, e := vault.NewPublisher(ctx, pubConfig)
	if e != nil {
		return publication.ErrTrust
	}
	verifier, e := vault.NewVerifier(ctx, c.Vault)
	if e != nil {
		return publication.ErrTrust
	}
	custody := publication.S3Custody{Publisher: pub, Verifier: verifier}
	journal := c.Journal()
	if mode == "bootstrap" {
		summary, e := queue.StreamVerify(ctx, *tenant, ledger.StreamOptions{
			PrefixTargets: []int64{0},
			MaxEvents:     1,
			MaxBytes:      ledger.DefaultStreamMaxBytes,
		})
		if e != nil || !summary.IsSealed() || summary.TenantID() != *tenant || summary.VerifiedCount() != 0 {
			return publication.ErrTrust
		}
		b, e := publication.ReadPublicFile(*statePath, 32<<10)
		if e != nil {
			return e
		}
		state, e := truststate.Decode(b)
		if e != nil {
			return publication.ErrTrust
		}
		b, e = publication.ReadPublicFile(*receiptPath, 8192)
		if e != nil {
			return e
		}
		receipt, e := receipts.Decode(b)
		if e != nil {
			return publication.ErrTrust
		}
		bootCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		a, e := publication.Bootstrap(bootCtx, journal, custody, state, receipt, policy, c.GenesisStateSHA256, *genesis, c.MinimumRetention)
		if e != nil {
			return e
		}
		return report(out, a, policy)
	}
	if *source == "" {
		return publication.ErrInvalid
	}
	var token [32]byte
	if _, e = rand.Read(token[:]); e != nil {
		return e
	}
	worker := publication.Worker{Queue: queue, Journal: journal, Source: signer.LocalStore{Dir: *source}, Custody: custody, TenantID: *tenant, GenesisStateSHA256: c.GenesisStateSHA256, Owner: hex.EncodeToString(token[:]), Keyring: policy.Keyring, RetainUntil: c.MinimumRetention, LeaseTTL: 10 * time.Minute, MaxAge: policy.MaxAge, MaxFutureSkew: policy.MaxFutureSkew}
	for {
		a, e := worker.RunOnce(ctx)
		if e == nil {
			if e = report(out, a, policy); e != nil {
				return e
			}
		} else if !errors.Is(e, publication.ErrPending) && !errors.Is(e, ledger.ErrLeaseBusy) {
			return e
		} else if mode == "run-once" {
			return json.NewEncoder(out).Encode(map[string]string{"status": "pending_publication"})
		}
		if mode == "run-once" {
			return nil
		}
		timer := time.NewTimer(*poll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
func report(out io.Writer, a publication.Accepted, p truststate.Policy) error {
	sha, e := truststate.Digest(a.State)
	if e != nil {
		return e
	}
	live := false
	active, e := truststate.ActiveKey(p.Keyring)
	if e == nil && active.ID == a.State.Checkpoint.KeyID {
		pub, e := truststate.PublicKey(p.Keyring, active.ID)
		if e == nil {
			live = proof.VerifyCheckpointWithPolicy(a.State.Checkpoint, pub, proof.CheckpointPolicy{Domain: p.Keyring.Domain, TenantID: p.Keyring.TenantID, KeyID: active.ID, MinSequence: 1, Now: time.Now().UTC(), MaxAge: p.MaxAge, MaxFutureSkew: p.MaxFutureSkew}) == nil
		}
	}
	return json.NewEncoder(out).Encode(struct {
		Status      string `json:"status"`
		StateSHA256 string `json:"state_sha256"`
		Live        bool   `json:"freshness_within_policy"`
		Independent bool   `json:"independent_custody_verified"`
	}{publication.CustodyStatus, sha, live, false})
}

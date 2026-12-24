package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/mfa"
	"github.com/azharyoosuf/auditproof/internal/mfastore"
)

func prepareMFA(ctx context.Context, policy httpapi.FilePolicy, required bool, rpID, keyFile, origin string) (*mfa.Config, error) {
	marked, err := policy.HumanMFARequired(ctx)
	if err != nil || marked != required {
		return nil, errors.New("MFA flag and protected live policy marker must match")
	}
	if !required {
		if rpID != "" || keyFile != "" {
			return nil, errors.New("MFA configuration requires --mfa-required and matching live policy")
		}
		return nil, nil
	}
	if rpID == "" || keyFile == "" {
		return nil, errors.New("MFA RP ID and private state key file required")
	}
	key, err := readMFAKey(keyFile)
	if err != nil {
		return nil, err
	}
	cfg := mfa.Config{RPID: rpID, Origin: origin, StateKey: key}
	if _, err = mfa.ConfigRealm(cfg); err != nil {
		return nil, errors.New("invalid MFA installation configuration")
	}
	return &cfg, nil
}

func readMFAKey(path string) ([]byte, error) {
	data, err := readDeploymentFile(path, 16<<10, true)
	if err != nil {
		return nil, errors.New("MFA key file unavailable or unsafe")
	}
	key, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid MFA key file")
	}
	return key, nil
}
func writeMFASecret(path, secret string) error {
	absolute, err := filepath.Abs(path)
	if err != nil || path == "" || httpapi.ValidatePrivatePath(absolute) != nil {
		return errors.New("unsafe MFA output directory")
	}
	if err = writeNew(absolute, []byte(secret+"\n"), 0600); err != nil {
		return errors.New("MFA secret output failed; existing files are never overwritten")
	}
	dir, err := os.Open(filepath.Dir(absolute))
	if err != nil {
		return errors.New("MFA output directory unavailable")
	}
	defer dir.Close()
	if dir.Sync() != nil {
		return errors.New("MFA output directory sync failed")
	}
	return nil
}
func mfaHuman(ctx context.Context, policy, tenant, id string) (mfa.Subject, error) {
	if tenant == "" || id == "" {
		return mfa.Subject{}, errors.New("tenant and principal ID required")
	}
	credentials, err := (httpapi.FilePolicy{Path: policy}).Credentials(ctx)
	if err != nil {
		return mfa.Subject{}, errors.New("policy unavailable or invalid")
	}
	for _, c := range credentials {
		if c.TenantID == tenant && c.PrincipalID == id && c.Kind == httpapi.KindHuman && !c.Revoked {
			return mfa.Subject{TenantID: c.TenantID, PrincipalID: c.PrincipalID, TokenHash: c.TokenHash}, nil
		}
	}
	return mfa.Subject{}, errors.New("active named human identity required")
}
func runMFA(ctx context.Context, args []string, stdout io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(args) == 0 {
		return errors.New("usage: mfa <keygen|enable|enroll> [flags]")
	}
	command := args[0]
	if command != "keygen" && command != "enable" && command != "enroll" {
		return errors.New("unknown MFA command")
	}
	f := flag.NewFlagSet("mfa", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	policy := f.String("policy", "", "protected live credential policy")
	keyFile := f.String("key-file", "", "private MFA state key file")
	rp := f.String("rp-id", "", "stable relying party ID")
	origin := f.String("origin", "", "exact browser origin")
	tenant := f.String("tenant", "", "tenant")
	principal := f.String("principal-id", "", "named human principal")
	ticket := f.String("ticket-file", "", "new private enrollment capability file")
	verified := f.Bool("identity-verified", false, "operator independently verified this person's identity")
	reference := f.String("verification-reference", "", "non-secret identity verification reference")
	recovery := f.Bool("recovery", false, "revoke existing credentials and issue replacement enrollment authorization")
	adminFile := f.String("admin-database-url-file", "", "private MFA admin database URL file, exclusive with AUDITPROOF_MFA_ADMIN_DATABASE_URL")
	if f.Parse(args[1:]) != nil || f.NArg() != 0 {
		return errors.New("invalid MFA arguments")
	}
	allowed := map[string]bool{}
	switch command {
	case "keygen":
		allowed["key-file"] = true
	case "enable":
		for _, s := range []string{"policy", "key-file", "rp-id", "origin", "admin-database-url-file"} {
			allowed[s] = true
		}
	case "enroll":
		for _, s := range []string{"policy", "tenant", "principal-id", "ticket-file", "identity-verified", "verification-reference", "recovery", "admin-database-url-file"} {
			allowed[s] = true
		}
	}
	invalid := false
	f.Visit(func(v *flag.Flag) {
		if !allowed[v.Name] {
			invalid = true
		}
	})
	if invalid {
		return errors.New("flag is not allowed for MFA command")
	}
	if command == "keygen" {
		if *keyFile == "" {
			return errors.New("key file required")
		}
		secret, err := httpapi.RandomToken()
		if err != nil {
			return errors.New("MFA key generation failed")
		}
		if err = writeMFASecret(*keyFile, secret); err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, "MFA state key written to private file; protect it separately from signing keys and PostgreSQL.")
		return err
	}
	if *policy == "" {
		return errors.New("policy required")
	}
	current, err := httpapi.LoadPolicy(*policy)
	if err != nil {
		return errors.New("policy unavailable or invalid")
	}
	var realm mfa.Realm
	var subject mfa.Subject
	if command == "enable" {
		if *keyFile == "" || *rp == "" || *origin == "" {
			return errors.New("key file, RP ID and exact origin required")
		}
		key, e := readMFAKey(*keyFile)
		if e != nil {
			return e
		}
		realm, err = mfa.ConfigRealm(mfa.Config{RPID: *rp, Origin: *origin, StateKey: key})
		if err != nil {
			return errors.New("invalid MFA installation configuration")
		}
	} else {
		if !current.HumanMFARequired {
			return errors.New("enable human MFA before enrollment")
		}
		if !*verified || strings.TrimSpace(*reference) == "" || len(*reference) > 512 || strings.ContainsAny(*reference, "\r\n\x00") || *ticket == "" {
			return errors.New("new ticket file and independent identity verification acknowledgement/reference required")
		}
		subject, err = mfaHuman(ctx, *policy, *tenant, *principal)
		if err != nil {
			return err
		}
		absolute, e := filepath.Abs(*ticket)
		policyAbs, pe := filepath.Abs(*policy)
		if e != nil || pe != nil || absolute == policyAbs || absolute == policyAbs+".lock" || httpapi.ValidatePrivatePath(absolute) != nil {
			return errors.New("unsafe enrollment output path")
		}
		if _, e = os.Lstat(absolute); !errors.Is(e, os.ErrNotExist) {
			return errors.New("enrollment output must be a new file")
		}
	}
	dsn := os.Getenv("AUDITPROOF_MFA_ADMIN_DATABASE_URL")
	if *adminFile != "" {
		if dsn != "" {
			return errors.New("MFA admin database URL sources are exclusive")
		}
		data, e := readDeploymentFile(*adminFile, 16<<10, true)
		if e != nil {
			return errors.New("MFA admin database URL file unavailable")
		}
		dsn = strings.TrimSpace(string(data))
	}
	if dsn == "" {
		return errors.New("separate AUDITPROOF_MFA_ADMIN_DATABASE_URL or private admin database URL file required")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	admin, err := mfastore.NewAdmin(ctx, dsn)
	if err != nil {
		return errors.New("MFA admin database unavailable or role unsafe")
	}
	defer admin.Close()
	if command == "enable" {
		err = enableMFAPolicy(ctx, *policy, realm, admin.Initialize)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, "Human MFA required in live policy. Stop old replicas; restart with matching MFA configuration before enrollment.")
		return err
	}
	// Preserve the only capability copy even if the transaction outcome is uncertain.
	secret, err := httpapi.RandomToken()
	if err != nil {
		return errors.New("enrollment capability generation failed")
	}
	if err = writeMFASecret(*ticket, secret); err != nil {
		return err
	}
	latest, err := mfaHuman(ctx, *policy, *tenant, *principal)
	if err != nil || latest != subject {
		return errors.New("identity changed; enrollment not issued")
	}
	if _, err = admin.Grant(ctx, subject, httpapi.TokenHash(secret), *reference, *recovery); err != nil {
		return errors.New("enrollment issuance failed or outcome uncertain; output file retained, verify operator state before delivery")
	}
	_, err = fmt.Fprintln(stdout, "Enrollment authorization committed; deliver the private file separately from the human token. It expires in 15 minutes. Registration requires a subsequent MFA login.")
	return err
}

// Initialization and the policy replacement use separate durable stores.
func enableMFAPolicy(ctx context.Context, policy string, realm mfa.Realm, initialize func(context.Context, mfa.Realm) error) error {
	initialized := false
	err := httpapi.UpdatePolicyFile(ctx, policy, func(p *httpapi.AuthFile) error {
		if len(p.Credentials) == 0 {
			return errors.New("existing credential policy required")
		}
		if err := initialize(ctx, realm); err != nil {
			return errors.New("MFA realm initialization failed")
		}
		initialized = true
		p.HumanMFARequired = true
		return nil
	})
	if err != nil && initialized {
		return errors.New("MFA realm initialized; policy activation failed or its outcome is uncertain. Preserve the MFA state key, inspect human_mfa_required in the live policy, and retry enable with the same RP ID, origin and state key before restarting servers")
	}
	return err
}

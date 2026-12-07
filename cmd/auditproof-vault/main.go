// Command auditproof-vault is an operator-only S3 retention client. It never
// creates infrastructure, chooses retention or declares accepted/latest history.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/azharyoosuf/auditproof/internal/vault"
)

type output struct {
	Status    string           `json:"status"`
	Reference *vault.Reference `json:"reference,omitempty"`
	SHA256    string           `json:"sha256,omitempty"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if e := run(ctx, os.Args[1:], os.Stdout); e != nil {
		// No SDK payloads, request IDs, profile details or credentials in errors.
		code := "unverified"
		switch {
		case errors.Is(e, vault.ErrInvalid):
			code = "invalid_input"
		case errors.Is(e, vault.ErrConflict):
			code = "conflict"
		case errors.Is(e, vault.ErrUnavailable):
			code = "unavailable"
		}
		_, _ = io.WriteString(os.Stderr, "auditproof-vault: "+code+"; no retention acceptance established\n")
		os.Exit(1)
	}
}
func readBounded(path string, limit int64) ([]byte, error) {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 1 || info.Size() > limit {
		return nil, vault.ErrInvalid
	}
	file, e := os.Open(path)
	if e != nil {
		return nil, vault.ErrInvalid
	}
	defer file.Close()
	opened, e := file.Stat()
	if e != nil || !os.SameFile(info, opened) {
		return nil, vault.ErrInvalid
	}
	b, e := io.ReadAll(io.LimitReader(file, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, vault.ErrInvalid
	}
	after, e := os.Lstat(path)
	if e != nil || !os.SameFile(opened, after) || after.Size() != opened.Size() || after.ModTime() != opened.ModTime() {
		return nil, vault.ErrInvalid
	}
	return b, nil
}
func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return vault.ErrInvalid
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, e := io.WriteString(out, "auditproof-vault <preflight|put|verify> --region REGION --owner ACCOUNT --bucket BUCKET --prefix PREFIX --kms-key ARN --publisher-role ROLE --verifier-role ROLE --profile PROFILE --tenant TENANT\nput: --artifact FILE --kind receipt|state|result|keyring --expected-sha SHA --retain-until UTC --confirm-upload\nverify: --reference FILE --expected-sha SHA --retain-until UTC\npreflight: --as publisher|verifier\nNo resources are created. Real uploads create owner-selected COMPLIANCE retention.\n")
		return e
	}
	mode := args[0]
	if mode != "preflight" && mode != "put" && mode != "verify" {
		return vault.ErrInvalid
	}
	f := flag.NewFlagSet("auditproof-vault", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	var c vault.Config
	f.StringVar(&c.Region, "region", "", "AWS region")
	f.StringVar(&c.OwnerAccount, "owner", "", "expected bucket owner account")
	f.StringVar(&c.Bucket, "bucket", "", "customer bucket")
	f.StringVar(&c.Prefix, "prefix", "", "operator namespace")
	f.StringVar(&c.KMSKeyARN, "kms-key", "", "full customer KMS key ARN")
	f.StringVar(&c.PublisherRole, "publisher-role", "", "expected publisher role")
	f.StringVar(&c.VerifierRole, "verifier-role", "", "expected verifier role")
	f.StringVar(&c.Profile, "profile", "", "explicit credential profile")
	f.StringVar(&c.TenantID, "tenant", "", "operator tenant policy")
	as := f.String("as", "", "preflight identity: publisher or verifier")
	artifactPath := f.String("artifact", "", "canonical commitment file")
	kind := f.String("kind", "", "artifact kind")
	referencePath := f.String("reference", "", "canonical pinned-version reference")
	expected := f.String("expected-sha", "", "independently expected payload SHA256")
	untilText := f.String("retain-until", "", "owner-selected UTC second retention minimum")
	confirm := f.Bool("confirm-upload", false, "explicitly authorize this irreversible retained upload")
	if f.Parse(args[1:]) != nil || f.NArg() != 0 {
		return vault.ErrInvalid
	}
	if mode == "preflight" {
		switch *as {
		case "publisher":
			p, e := vault.NewPublisher(ctx, c)
			if e != nil {
				return e
			}
			if e = p.Preflight(ctx); e != nil {
				return e
			}
		case "verifier":
			v, e := vault.NewVerifier(ctx, c)
			if e != nil {
				return e
			}
			if e = v.Preflight(ctx); e != nil {
				return e
			}
		default:
			return vault.ErrInvalid
		}
		return json.NewEncoder(out).Encode(output{Status: "configuration_preflight_verified_not_custody"})
	}
	until, e := time.Parse(time.RFC3339, *untilText)
	if e != nil || until.IsZero() || !until.Equal(until.Truncate(time.Second)) || until.Format(time.RFC3339) != *untilText || until.Location() != time.UTC {
		return vault.ErrInvalid
	}
	if mode == "put" {
		if !*confirm {
			return vault.ErrInvalid
		}
		body, e := readBounded(*artifactPath, 2<<20)
		if e != nil {
			return e
		}
		a, e := vault.Prepare(*kind, c.TenantID, body, *expected)
		if e != nil {
			return e
		}
		p, e := vault.NewPublisher(ctx, c)
		if e != nil {
			return e
		}
		ref, e := p.Publish(ctx, a, until)
		if e != nil {
			return e
		}
		// stdout is the exact canonical locator, suitable for redirecting to a file.
		// This proves this version's retention only, not latest/accepted history.
		encoded, e := vault.EncodeReference(ref)
		if e != nil {
			return e
		}
		_, e = out.Write(encoded)
		return e
	}
	b, e := readBounded(*referencePath, 8192)
	if e != nil {
		return e
	}
	ref, e := vault.DecodeReference(b)
	if e != nil {
		return e
	}
	v, e := vault.NewVerifier(ctx, c)
	if e != nil {
		return e
	}
	if _, e = v.Verify(ctx, ref, *expected, until); e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(output{Status: "version_retention_verified_not_latest_or_anchored", Reference: &ref, SHA256: *expected})
}

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/azharyoosuf/auditproof/internal/financeevidence"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
)

func verifyFinancial(ctx context.Context, args []string, out io.Writer) error {
	f := flag.NewFlagSet("verify-financial", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	file := f.String("bundle", "", "financial JSON evidence file")
	tenant := f.String("tenant", "", "independently expected tenant")
	runID := f.String("run", "", "independently expected run ID")
	policy := f.String("keyring", "", "trusted public keyring file")
	sha := f.String("policy-sha", "", "independent trusted policy SHA256")
	minimum := f.Int64("min-cycle", 0, "independently retained minimum checkpoint cycle, not event count")
	if f.Parse(args) != nil || f.NArg() != 0 || *file == "" || *tenant == "" || *runID == "" || *policy == "" || *sha == "" || *minimum < 0 {
		return errors.New("invalid financial verification configuration")
	}
	if e := ctx.Err(); e != nil {
		return errors.New("financial verification canceled")
	}
	ring, e := signer.LoadKeyring(*policy, *sha)
	if e != nil || ring.TenantID != *tenant {
		return errors.New("trusted financial policy unavailable")
	}
	raw, e := publication.ReadPublicFile(*file, financeevidence.MaxBundleBytes)
	if e != nil {
		return errors.New("invalid financial evidence input")
	}
	bundle, e := financeevidence.Decode(raw)
	if e != nil {
		return errors.New("invalid financial evidence input")
	}
	result, e := financeevidence.Verify(ctx, bundle, *tenant, *runID, ring, *minimum)
	if e != nil {
		return errors.New("historical financial evidence verification failed")
	}
	_, e = fmt.Fprintf(out, "Verified financial run %s across %d retained events. Due=%s paise; applied=%s paise; variance=%s paise. Approved=%t; exceptions=%d; unresolved=%d.\nHistorical selected-run evidence only: latest state, live freshness, independent custody and source truth are not established.\n", result.Run.ID, len(bundle.Evidence.Events), result.Summary.DuePaise, result.Summary.AppliedPaise, result.Summary.VariancePaise, result.Approved, result.ExceptionCount, result.UnresolvedCount)
	return e
}

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
	"github.com/azharyoosuf/auditproof/internal/signer"
)

func verifyReport(ctx context.Context, args []string, out io.Writer) error {
	f := flag.NewFlagSet("verify-report", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	file := f.String("bundle", "", "report JSON evidence file")
	tenant := f.String("tenant", "", "independently expected tenant")
	id := f.String("report", "", "independently expected report ID")
	policy := f.String("keyring", "", "trusted public keyring file")
	sha := f.String("policy-sha", "", "independently pinned policy SHA256")
	minimum := f.Int64("min-cycle", 0, "independently retained minimum checkpoint cycle")
	if f.Parse(args) != nil || f.NArg() != 0 || *file == "" || *tenant == "" || *id == "" || *policy == "" || *sha == "" || *minimum < 0 {
		return errors.New("invalid report verification configuration")
	}
	if ctx.Err() != nil {
		return errors.New("report verification canceled")
	}
	ring, e := signer.LoadKeyring(*policy, *sha)
	if e != nil || ring.TenantID != *tenant {
		return errors.New("trusted report policy unavailable")
	}
	raw, e := publication.ReadPublicFile(*file, reportevidence.MaxBundleBytes)
	if e != nil {
		return errors.New("invalid report evidence input")
	}
	bundle, e := reportevidence.Decode(raw)
	if e != nil {
		return errors.New("invalid report evidence input")
	}
	result, e := reportevidence.Verify(ctx, bundle, *tenant, *id, ring, *minimum)
	if e != nil {
		return errors.New("historical report verification failed")
	}
	if result.Report.Summary == nil {
		_, e = fmt.Fprintf(out, "Verified historical report %s version %d: missing input; financial totals unavailable.\n", result.Report.ID, result.Report.Version)
	} else {
		_, e = fmt.Fprintf(out, "Verified historical report %s version %d. Due=%s paise; applied=%s paise; variance=%s paise.\n", result.Report.ID, result.Report.Version, result.Report.Summary.DuePaise, result.Report.Summary.AppliedPaise, result.Report.Summary.VariancePaise)
	}
	if e != nil {
		return e
	}
	_, e = fmt.Fprintln(out, "Unapproved; review status not assessed. Historical selected-report evidence only: latest state, live freshness, independent custody and source truth are not established.")
	return e
}

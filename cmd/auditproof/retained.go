package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

func verifyRetained(args []string) error {
	return verifyRetainedOutput(context.Background(), args, os.Stdout)
}

func verifyRetainedOutput(ctx context.Context, args []string, out io.Writer) error {
	f := flag.NewFlagSet("verify-retained", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	file := f.String("bundle", "", "retained evidence export")
	tenant := f.String("tenant", "", "independently expected tenant")
	policy := f.String("keyring", "", "trusted public keyring file")
	sha := f.String("policy-sha", "", "independent public policy digest")
	format := f.String("format", "json", "evidence format: json or stream-v1")
	limits := publication.DefaultStreamLimits()
	maxEvents := f.Int64("max-events", limits.MaxEvents, "stream event limit")
	maxBytes := f.Int64("max-bytes", limits.MaxBytes, "stream byte limit")
	minimum := f.Int64("min-sequence", 0, "independently retained minimum checkpoint cycle")
	if f.Parse(args) != nil || f.NArg() != 0 || *file == "" || *tenant == "" || *policy == "" || *sha == "" || *minimum < 0 {
		return errors.New("invalid retained verification configuration")
	}
	explicitLimits := false
	f.Visit(func(v *flag.Flag) {
		if v.Name == "max-events" || v.Name == "max-bytes" {
			explicitLimits = true
		}
	})
	if (*format != "json" && *format != "stream-v1") || (*format == "json" && explicitLimits) || *maxEvents < 1 || *maxEvents > 1000000 || *maxBytes < 1 || *maxBytes > 1<<30 {
		return errors.New("invalid retained verification configuration")
	}
	if ctx.Err() != nil {
		return errors.New("retained verification canceled")
	}
	ring, e := signer.LoadKeyring(*policy, *sha)
	if e != nil || ring.TenantID != *tenant {
		return errors.New("trusted retained policy unavailable")
	}
	if *format == "stream-v1" {
		count, err := verifyRetainedStreamFile(ctx, *file, *tenant, ring, *minimum, publication.StreamLimits{MaxEvents: *maxEvents, MaxBytes: *maxBytes})
		if err != nil {
			return errors.New("historical retained evidence verification failed")
		}
		return writeRetainedVerified(out, count)
	}
	b, e := publication.ReadPublicFile(*file, publication.MaxBundleBytes)
	if e != nil {
		return errors.New("invalid retained evidence input")
	}
	var bundle publication.Bundle
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&bundle) != nil {
		return errors.New("invalid retained evidence input")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("invalid retained evidence input")
	}
	if publication.VerifyBundle(bundle, *tenant, ring, *minimum) != nil {
		return errors.New("historical retained evidence verification failed")
	}
	return writeRetainedVerified(out, int64(len(bundle.Events)))
}

func writeRetainedVerified(out io.Writer, count int64) error {
	_, err := fmt.Fprintf(out, "Verified %d historical retained events. Latest state, live freshness, independent custody and uncaptured events are not established.\n", count)
	return err
}

// Like ReadPublicFile, this requires trusted ancestor administration and rejects
// symlinks and descriptor/path changes. Verification consumes bounded input directly.
func retainedStreamPathSafe(path string) bool {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for current := absolute; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
		if filepath.Dir(current) == current {
			return true
		}
	}
}

func verifyRetainedStreamFile(ctx context.Context, path, tenant string, ring truststate.Keyring, minimum int64, limits publication.StreamLimits) (int64, error) {
	if !retainedStreamPathSafe(path) {
		return 0, errors.New("invalid retained evidence input")
	}
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > limits.MaxBytes {
		return 0, errors.New("invalid retained evidence input")
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, errors.New("invalid retained evidence input")
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		return 0, errors.New("invalid retained evidence input")
	}
	count, err := publication.VerifyStream(ctx, file, tenant, ring, minimum, limits)
	if err != nil {
		return 0, err
	}
	after, err := os.Lstat(path)
	if err != nil || !retainedStreamPathSafe(path) || !os.SameFile(opened, after) || after.Size() != opened.Size() || !after.ModTime().Equal(opened.ModTime()) {
		return 0, errors.New("invalid retained evidence input")
	}
	return count, nil
}

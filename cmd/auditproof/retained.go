package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
)

func verifyRetained(args []string) error {
	f := flag.NewFlagSet("verify-retained", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	file := f.String("bundle", "", "retained evidence export")
	tenant := f.String("tenant", "", "independently expected tenant")
	policy := f.String("keyring", "", "trusted public keyring file")
	sha := f.String("policy-sha", "", "independent public policy digest")
	minimum := f.Int64("min-sequence", 0, "independently retained minimum checkpoint cycle")
	if f.Parse(args) != nil || f.NArg() != 0 || *file == "" || *tenant == "" || *policy == "" || *sha == "" || *minimum < 0 {
		return errors.New("invalid retained verification configuration")
	}
	ring, e := signer.LoadKeyring(*policy, *sha)
	if e != nil || ring.TenantID != *tenant {
		return errors.New("trusted retained policy unavailable")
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
	fmt.Printf("Verified %d historical retained events. Latest state, live freshness, independent custody and uncaptured events are not established.\n", len(bundle.Events))
	return nil
}

package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func TestVerifyFinancialConfiguration(t *testing.T) {
	for _, args := range [][]string{nil, {"--bundle", "x"}, {"--unknown", "x"}, {"--bundle", "x", "--tenant", "t", "--run", "r", "--keyring", "k", "--policy-sha", "h", "--min-cycle", "-1"}, {"--bundle", "x", "--tenant", "t", "--run", "r", "--keyring", "k", "--policy-sha", "h", "extra"}} {
		var out bytes.Buffer
		if e := verifyFinancial(context.Background(), args, &out); e == nil || out.Len() != 0 {
			t.Fatalf("invalid configuration accepted: %v", args)
		}
	}
}
func TestVerifyFinancialCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	e := verifyFinancial(ctx, []string{"--bundle", "x", "--tenant", "t", "--run", "r", "--keyring", "k", "--policy-sha", "h"}, &out)
	if e == nil || !strings.Contains(e.Error(), "canceled") || out.Len() != 0 {
		t.Fatal("cancellation not honored")
	}
}

func TestVerifyFinancialSignedFixture(t *testing.T) {
	const fixture = "../../internal/financeevidence/testdata/"
	sha, e := os.ReadFile(fixture + "policy.sha256")
	if e != nil {
		t.Fatal(e)
	}
	args := []string{"--bundle", fixture + "bundle.json", "--tenant", "synthetic-finance-evidence", "--run", "019b0000-0000-7000-8000-000000000003", "--keyring", fixture + "keyring.json", "--policy-sha", strings.TrimSpace(string(sha)), "--min-cycle", "7"}
	var out bytes.Buffer
	if e := verifyFinancial(context.Background(), args, &out); e != nil {
		t.Fatal(e)
	}
	for _, text := range []string{"Due=1000 paise", "applied=400 paise", "variance=600 paise", "Approved=true", "unresolved=1", "Historical selected-run evidence only"} {
		if !strings.Contains(out.String(), text) {
			t.Fatalf("missing verified output %q", text)
		}
	}
	for _, change := range []struct {
		index int
		value string
	}{{3, "wrong-tenant"}, {5, "019b0000-0000-7000-8000-000000000009"}, {9, strings.Repeat("0", 64)}, {11, "8"}} {
		bad := append([]string(nil), args...)
		bad[change.index] = change.value
		out.Reset()
		if e := verifyFinancial(context.Background(), bad, &out); e == nil || out.Len() != 0 {
			t.Fatalf("invalid trusted expectation accepted at %d", change.index)
		}
	}
}

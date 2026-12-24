package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/vault"
)

type healthyBudgetFake struct{ calls int }

func (f *healthyBudgetFake) Publish(_ context.Context, _ vault.Artifact, _ time.Time) (vault.Reference, error) {
	f.calls++
	return vault.Reference{}, nil
}
func (f *healthyBudgetFake) Verify(context.Context, vault.Reference, string, time.Time) ([]byte, error) {
	return nil, nil
}
func TestHealthyAWSBudget(t *testing.T) {
	body, err := os.ReadFile("../receipts/testdata/genesis.json")
	if err != nil {
		t.Fatal(err)
	}
	artifact, err := vault.Prepare("receipt", "tenant-a", body, integrationSHA(body))
	if err != nil {
		t.Fatal(err)
	}
	cfg := vault.Config{Region: "ap-southeast-2", OwnerAccount: "123456789012", Bucket: "synthetic-budget-vault", Prefix: "test/v1/healthy-unit", KMSKeyARN: "arn:aws:kms:ap-southeast-2:123456789012:key/00000000-0000-4000-8000-000000000001", PublisherRole: "publisher", VerifierRole: "verifier", Profile: "publisher", TenantID: "tenant-a"}
	until := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	fresh := func() (*healthyBudget, *healthyBudgetFake) {
		f := &healthyBudgetFake{}
		return &healthyBudget{custody: f, config: cfg, until: until, path: filepath.Join(t.TempDir(), "admissions.json"), maxCalls: 20, maxBytes: 2 << 20}, f
	}
	t.Run("admission_persisted_before_publish", func(t *testing.T) {
		b, f := fresh()
		if _, err := b.Publish(context.Background(), artifact, until); err != nil || f.calls != 1 {
			t.Fatal(err)
		}
		if _, err := os.Stat(b.path); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("twenty_attempt_cap", func(t *testing.T) {
		b, f := fresh()
		for i := 0; i < 20; i++ {
			if _, err := b.Publish(context.Background(), artifact, until); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := b.Publish(context.Background(), artifact, until); err == nil || f.calls != 20 {
			t.Fatal("publish beyond count budget")
		}
	})
	t.Run("remaining_budget_is_enforced", func(t *testing.T) {
		b, f := fresh()
		b.maxCalls = 1
		if _, err := b.Publish(context.Background(), artifact, until); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Publish(context.Background(), artifact, until); err == nil || f.calls != 1 {
			t.Fatal("remaining invocation budget ignored")
		}
	})
	t.Run("byte_cap", func(t *testing.T) {
		b, f := fresh()
		b.bytes = (2 << 20) - len(body)
		if _, err := b.Publish(context.Background(), artifact, until); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Publish(context.Background(), artifact, until); err == nil || f.calls != 1 {
			t.Fatal("publish beyond byte budget")
		}
	})
	t.Run("retention_and_tenant_bound", func(t *testing.T) {
		b, f := fresh()
		if _, err := b.Publish(context.Background(), artifact, until.Add(time.Second)); err == nil {
			t.Fatal("different retention allowed")
		}
		foreign := artifact
		foreign.TenantID = "foreign"
		if _, err := b.Publish(context.Background(), foreign, until); err == nil || f.calls != 0 {
			t.Fatal("foreign scope admitted")
		}
	})
	t.Run("inventory_failure_prevents_cloud_call", func(t *testing.T) {
		b, f := fresh()
		b.path = filepath.Join(t.TempDir(), "missing", "admissions.json")
		if _, err := b.Publish(context.Background(), artifact, until); err == nil || f.calls != 0 {
			t.Fatal("cloud call without durable admission")
		}
	})
}

func TestHealthyAWSInventoryCannotBeReused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admissions.json")
	if err := healthyClaimInventory(path); err != nil {
		t.Fatal(err)
	}
	if err := healthyClaimInventory(path); err == nil {
		t.Fatal("existing cloud budget inventory reused")
	}
}

func TestHealthyAWSJournalExportCreatesParent(t *testing.T) {
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "current"), []byte("synthetic-public-pointer\n"), 0600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "trust", "accepted")
	healthyExportJournal(t, source, destination)
	body, err := os.ReadFile(filepath.Join(destination, "current"))
	if err != nil || string(body) != "synthetic-public-pointer\n" {
		t.Fatal("journal bytes not preserved", err)
	}
	for _, path := range []string{filepath.Dir(destination), destination} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0700 {
			t.Fatal("journal directory privacy not preserved", err)
		}
	}
	info, err := os.Stat(filepath.Join(destination, "current"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("journal file privacy not preserved", err)
	}
}

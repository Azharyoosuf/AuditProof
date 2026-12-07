package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/vault"
)

func TestCLIRejectsBeforeAnyAWSAccess(t *testing.T) {
	for _, args := range [][]string{
		nil, {"unknown"}, {"put", "--unknown"}, {"put", "extra"},
		{"preflight", "--as", "root"}, {"preflight", "--as", "publisher"},
		{"put", "--retain-until", "2027-01-01T00:00:00Z"},
		{"put", "--retain-until", "2027-01-01T00:00:00+01:00", "--confirm-upload"},
		{"verify", "--retain-until", "2027-01-01T00:00:00.1Z"},
		{"verify", "--retain-until", "2027-01-01T00:00:00Z", "--reference", filepath.Join(t.TempDir(), "missing")},
	} {
		var out bytes.Buffer
		if err := run(context.Background(), args, &out); !errors.Is(err, vault.ErrInvalid) || out.Len() != 0 {
			t.Fatalf("%v: %v, %q", args, err, out.String())
		}
	}
	var out bytes.Buffer
	if err := run(context.Background(), []string{"help"}, &out); err != nil || !bytes.Contains(out.Bytes(), []byte("COMPLIANCE")) {
		t.Fatal(err, out.String())
	}
}

func TestInputFilesBoundedRegularAndNoSymlinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "artifact")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := readBounded(path, 4)
	if err != nil || string(b) != "test" {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{link, dir, filepath.Join(dir, "missing")} {
		if _, err := readBounded(p, 4); !errors.Is(err, vault.ErrInvalid) {
			t.Fatal(p, err)
		}
	}
	if _, err := readBounded(path, 3); !errors.Is(err, vault.ErrInvalid) {
		t.Fatal("oversize accepted")
	}
}

//go:build darwin || linux

package main

import (
	"os"
	"syscall"
	"testing"
)

type deploymentOwnershipInfo struct {
	os.FileInfo
	metadata any
}

func (info deploymentOwnershipInfo) Sys() any { return info.metadata }

func TestDeploymentFileOwnershipPolicy(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "owner-policy-")
	if err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	original, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatal("missing Unix file ownership metadata")
	}
	current := uint32(os.Geteuid())
	foreign := current + 1
	if foreign == 0 {
		foreign = 1
	}
	if foreign == current {
		t.Fatal("foreign UID fixture must differ")
	}
	for _, test := range []struct {
		name    string
		uid     uint32
		allowed bool
	}{
		{"root", 0, true}, {"current-user", current, true}, {"foreign-user", foreign, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			metadata := *original
			metadata.Uid = test.uid
			if got := deploymentFileOwned(deploymentOwnershipInfo{FileInfo: info, metadata: &metadata}); got != test.allowed {
				t.Fatalf("owner policy result %t, expected %t", got, test.allowed)
			}
		})
	}
	if deploymentFileOwned(deploymentOwnershipInfo{FileInfo: info}) {
		t.Fatal("missing ownership metadata accepted")
	}
}

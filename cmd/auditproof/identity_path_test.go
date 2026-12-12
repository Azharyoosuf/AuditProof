package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestIdentityRejectsWritableTokenAncestors(t *testing.T) {
	root := identityTestDir(t)
	unsafe := filepath.Join(root, "untrusted")
	private := filepath.Join(unsafe, "private")
	if err := os.MkdirAll(private, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unsafe, 0777); err != nil {
		t.Fatal(err)
	}
	token := filepath.Join(private, "token")
	var output bytes.Buffer
	err := runIdentity(context.Background(), []string{"add", "--policy", filepath.Join(root, "auth.json"), "--principal-id", "alice", "--tenant", "tenant", "--kind", "human", "--roles", "auditor", "--token-file", token}, &output)
	if err == nil {
		t.Fatal("created credential beneath a directory writable by an untrusted user")
	}
	if _, err := os.Stat(token); !os.IsNotExist(err) {
		t.Fatal("unsafe path left a generated credential file")
	}
}

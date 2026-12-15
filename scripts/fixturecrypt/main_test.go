package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestAuthenticatedRecoveryEnvelope(t *testing.T) {
	k := bytes.Repeat([]byte{7}, 32)
	aad := []byte("tenant:source:manifest-sha256")
	plain := []byte("synthetic only")
	encrypted, e := transform("encrypt", k, plain, aad)
	if e != nil {
		t.Fatal(e)
	}
	got, e := transform("decrypt", k, encrypted, aad)
	if e != nil || !bytes.Equal(got, plain) {
		t.Fatal("roundtrip")
	}
	second, _ := transform("encrypt", k, plain, aad)
	if bytes.Equal(encrypted, second) {
		t.Fatal("nonce reused")
	}
	for _, n := range []int{0, len(magic) + 4, len(encrypted) - 1} {
		bad := append([]byte{}, encrypted...)
		bad[n] ^= 1
		if _, e = transform("decrypt", k, bad, aad); e == nil {
			t.Fatal("tampered accepted")
		}
	}
	for _, bad := range [][]byte{nil, encrypted[:5], encrypted[:len(encrypted)-1]} {
		if _, e = transform("decrypt", k, bad, aad); e == nil {
			t.Fatal("truncated accepted")
		}
	}
	if _, e = transform("decrypt", bytes.Repeat([]byte{8}, 32), encrypted, aad); e == nil {
		t.Fatal("wrongkey accepted")
	}
	if _, e = transform("decrypt", k, encrypted, []byte("foreign")); e == nil {
		t.Fatal("wrongmetadata accepted")
	}
}
func TestFileFailuresNeverPublishPlaintext(t *testing.T) {
	d := t.TempDir()
	os.Chmod(d, 0700)
	key := filepath.Join(d, "key")
	in := filepath.Join(d, "input")
	out := filepath.Join(d, "output")
	os.WriteFile(key, bytes.Repeat([]byte{7}, 32), 0600)
	os.WriteFile(in, []byte("not an envelope"), 0600)
	if run([]string{"--mode", "decrypt", "--key", key, "--input", in, "--output", out, "--metadata", "expected"}) == nil {
		t.Fatal("bad accepted")
	}
	if _, e := os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("plaintext published")
	}
	os.Chmod(key, 0644)
	if _, e := privateRead(key, 32); e == nil {
		t.Fatal("publickey accepted")
	}
	os.Chmod(key, 0600)
	link := filepath.Join(d, "link")
	os.Symlink(key, link)
	if _, e := privateRead(link, 32); e == nil {
		t.Fatal("symlink accepted")
	}
	if e := writePrivate(key, []byte("replace")); e == nil {
		t.Fatal("overwrite")
	}
}

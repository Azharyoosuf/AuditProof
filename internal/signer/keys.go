// Package signer implements local operator key files and a reference fsync/CAS
// journal. It provides neither independent custody nor protection from the host
// administrator or a compromised signer. Callers must verify truststate policy
// and history before committing a state.
package signer

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azharyoosuf/auditproof/internal/truststate"
)

func validSHA(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func sha(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

// checkPaths rejects symlinks in existing components. Open uses O_NOFOLLOW and
// descriptor/lstat identity checks too; hostile ancestor renames by an account
// controlling the parent directories remain outside this local adapter's trust.
func checkPaths(path string) error {
	absolute, e := filepath.Abs(path)
	if e != nil {
		return errors.New("invalid path")
	}
	clean := filepath.Clean(absolute)
	current := string(filepath.Separator)
	for _, part := range strings.Split(strings.TrimPrefix(clean, string(filepath.Separator)), string(filepath.Separator)) {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, e := os.Lstat(current)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return errors.New("inspect path")
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("symlink path refused")
		}
	}
	return nil
}
func readRegular(path string, limit int64, private bool) ([]byte, error) {
	if e := checkPaths(path); e != nil {
		return nil, e
	}
	f, e := openNoFollow(path, os.O_RDONLY, 0)
	if e != nil {
		return nil, errors.New("open regular file")
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, errors.New("invalid regular file")
	}
	if private && (st.Mode().Perm() != 0600 && st.Mode().Perm() != 0400 || st.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0) {
		return nil, errors.New("private key permissions must be 0600 or 0400")
	}
	before, e := os.Lstat(path)
	if e != nil || !os.SameFile(st, before) || before.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("file identity changed")
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, errors.New("bounded file read failed")
	}
	after, e := os.Lstat(path)
	post, e2 := f.Stat()
	if e != nil || e2 != nil || !os.SameFile(st, after) || !os.SameFile(st, post) || post.Size() != st.Size() || post.ModTime() != st.ModTime() || post.Mode() != st.Mode() {
		return nil, errors.New("file changed during read")
	}
	return b, nil
}
func LoadKeyring(path, expectedSHA string) (truststate.Keyring, error) {
	if !validSHA(expectedSHA) {
		return truststate.Keyring{}, errors.New("pinned keyring digest required")
	}
	b, e := readRegular(path, 64<<10, false)
	if e != nil {
		return truststate.Keyring{}, e
	}
	if sha(b) != expectedSHA {
		return truststate.Keyring{}, errors.New("keyring digest mismatch")
	}
	return truststate.DecodeKeyring(b)
}
func LoadPrivate(path string, expected ed25519.PublicKey) (ed25519.PrivateKey, error) {
	if len(expected) != ed25519.PublicKeySize {
		return nil, errors.New("pinned public key required")
	}
	b, e := readRegular(path, 128, true)
	if e != nil {
		return nil, e
	}
	b = bytes.TrimSuffix(b, []byte{'\n'})
	if len(b) != base64.RawURLEncoding.EncodedLen(ed25519.PrivateKeySize) {
		return nil, errors.New("invalid private key encoding")
	}
	key, e := base64.RawURLEncoding.Strict().DecodeString(string(b))
	if e != nil || len(key) != ed25519.PrivateKeySize || base64.RawURLEncoding.EncodeToString(key) != string(b) {
		return nil, errors.New("invalid private key encoding")
	}
	derived := ed25519.NewKeyFromSeed(key[:ed25519.SeedSize])
	if !bytes.Equal(derived, key) || !bytes.Equal(derived[ed25519.SeedSize:], expected) {
		return nil, errors.New("private key does not match pinned public key")
	}
	return ed25519.PrivateKey(derived), nil
}
func writeExclusive(path string, b []byte, mode os.FileMode) error {
	if e := checkPaths(path); e != nil {
		return e
	}
	f, e := openNoFollow(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if e != nil {
		return errors.New("exclusive file creation failed")
	}
	defer f.Close()
	if e = f.Chmod(mode); e != nil {
		return errors.New("set file permissions")
	}
	if _, e = f.Write(b); e != nil {
		return errors.New("write file")
	}
	if e = f.Sync(); e != nil {
		return errors.New("sync file")
	}
	if e = f.Close(); e != nil {
		return errors.New("close file")
	}
	return syncDirectory(filepath.Dir(path))
}
func GenerateKeyFiles(privatePath, publicPath string) error {
	privateAbsolute, privateErr := filepath.Abs(privatePath)
	publicAbsolute, publicErr := filepath.Abs(publicPath)
	if privateErr != nil || publicErr != nil || privateAbsolute == publicAbsolute {
		return errors.New("private and public paths must differ")
	}
	for _, p := range []string{privatePath, publicPath} {
		if e := checkPaths(p); e != nil {
			return e
		}
		if _, e := os.Lstat(p); !errors.Is(e, os.ErrNotExist) {
			return errors.New("key output already exists or cannot be inspected")
		}
	}
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return errors.New("generate key")
	}
	if e = writeExclusive(privatePath, []byte(base64.RawURLEncoding.EncodeToString(priv)+"\n"), 0600); e != nil {
		return e
	}
	if e = writeExclusive(publicPath, []byte(base64.RawURLEncoding.EncodeToString(pub)+"\n"), 0644); e != nil {
		return fmt.Errorf("private file created; public file not created: %w", e)
	}
	return nil
}
func syncDirectory(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return errors.New("open directory for sync")
	}
	defer f.Close()
	if e = f.Sync(); e != nil {
		return errors.New("sync directory")
	}
	return nil
}

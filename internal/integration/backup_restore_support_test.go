package integration_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/jackc/pgx/v5"
)

func backup63Mark(t *testing.T, dir, name string, value any) {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal("encode backup handshake")
	}
	if err = os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
		t.Fatal("write backup handshake")
	}
}

func backup63Wait(t *testing.T, ctx context.Context, dir, name string) {
	t.Helper()
	deadline := time.Now().Add(100 * time.Second)
	for {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err == nil {
			if !info.Mode().IsRegular() {
				t.Fatal("invalid backup handshake")
			}
			return
		}
		if !os.IsNotExist(err) || ctx.Err() != nil || time.Now().After(deadline) {
			t.Fatal("backup coordinator handshake failed")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func backup63DB(t *testing.T, databaseURL string) string {
	t.Helper()
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal("invalid private fixture URL")
	}
	return strings.TrimPrefix(u.Path, "/")
}

func backup63URL(t *testing.T, databaseURL, database string) string {
	t.Helper()
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal("invalid private fixture URL")
	}
	u.Path = "/" + database
	return u.String()
}

func backup63CopyTree(t *testing.T, source, destination string) {
	t.Helper()
	if err := os.Mkdir(destination, 0700); err != nil {
		t.Fatal("create recovered artifact directory")
	}
	err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == source {
			return nil
		}
		relative, err := filepath.Rel(source, path)
		if err != nil || entry.Type()&os.ModeSymlink != 0 {
			t.Fatal("unsafe fixture artifact copy")
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.Mkdir(target, 0700)
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			t.Fatal("nonregular fixture artifact")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0600)
	})
	if err != nil {
		t.Fatal("copy protected fixture artifacts")
	}
}

// Global capability roles remain in the cluster. These are new restricted logins.
func backup63FreshLogins(t *testing.T, f *recoveryFixture) {
	t.Helper()
	controlURL := backup63URL(t, f.AdminURL, "postgres")
	control, err := pgx.Connect(f.Ctx, controlURL)
	if err != nil {
		t.Fatal("connect isolated control for restored logins")
	}
	defer control.Close(f.Ctx)
	random := make([]byte, 10)
	if _, err = rand.Read(random); err != nil {
		t.Fatal("create restored login identity")
	}
	suffix := hex.EncodeToString(random)
	roles := []string{"ap_b63_app_" + suffix, "ap_b63_reader_" + suffix, "ap_b63_pub_" + suffix}
	groups := []string{"auditproof_app", "auditproof_reader", "auditproof_publisher"}
	password := suffix + "_synthetic"
	for n, role := range roles {
		if _, err = control.Exec(f.Ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" LOGIN INHERIT PASSWORD '"+password+"'"); err != nil {
			t.Fatal("create restored restricted login")
		}
		if _, err = control.Exec(f.Ctx, "GRANT "+pgx.Identifier{groups[n]}.Sanitize()+" TO "+pgx.Identifier{role}.Sanitize()); err != nil {
			t.Fatal("grant restored restricted capabilities")
		}
	}
	t.Cleanup(func() {
		f.App.Close()
		f.Reader.Close()
		f.Publisher.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		conn, err := pgx.Connect(ctx, controlURL)
		if err != nil {
			t.Error("connect restored login cleanup")
			return
		}
		defer conn.Close(ctx)
		for _, role := range roles {
			if _, err = conn.Exec(ctx, "DROP ROLE IF EXISTS "+pgx.Identifier{role}.Sanitize()); err != nil {
				t.Error("cleanup restored restricted login")
			}
		}
	})
	for n, target := range []*string{&f.AppURL, &f.ReaderURL, &f.PublisherURL} {
		u, err := url.Parse(*target)
		if err != nil {
			t.Fatal("invalid restored login URL")
		}
		u.User = url.UserPassword(roles[n], password)
		*target = u.String()
	}
}

func backup63Reconnect(t *testing.T, f *recoveryFixture, h *fin45HTTP, database string) {
	t.Helper()
	for _, target := range []*string{&f.AdminURL, &f.AppURL, &f.ReaderURL, &f.PublisherURL} {
		*target = backup63URL(t, *target, database)
	}
	f.Reconnect(t)
	h.providers[f.Tenant] = f.Provider
	var err error
	h.api, err = httpapi.New(httpapiConfigForFin45(h))
	if err != nil {
		t.Fatal("reconstruct restored authenticated API")
	}
}

func backup63RecoverKey(t *testing.T, root, backup string, expected ed25519.PublicKey) ed25519.PrivateKey {
	t.Helper()
	dir := filepath.Join(root, "recovered-private-key")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal("create private recovered key directory")
	}
	path := filepath.Join(dir, "signer.key")
	data, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal("read protected synthetic key backup")
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal("restore synthetic private key")
	}
	key, err := signer.LoadPrivate(path, expected)
	if err != nil {
		t.Fatal("recover private key against independent public pin")
	}
	if _, err = signer.LoadPrivate(filepath.Join(dir, "missing.key"), expected); err == nil {
		t.Fatal("missing recovered private key accepted")
	}
	wrong := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x57}, 32))
	wrongPath := filepath.Join(dir, "wrong.key")
	if err = os.WriteFile(wrongPath, []byte(base64.RawURLEncoding.EncodeToString(wrong)), 0600); err != nil {
		t.Fatal("write wrong synthetic key")
	}
	if _, err = signer.LoadPrivate(wrongPath, expected); err == nil {
		t.Fatal("wrong recovered key accepted")
	}
	if err = os.Chmod(path, 0644); err != nil {
		t.Fatal("key permission fixture")
	}
	if _, err = signer.LoadPrivate(path, expected); err == nil {
		t.Fatal("publicly readable recovered private key accepted")
	}
	if err = os.Chmod(path, 0600); err != nil {
		t.Fatal("restore private key permissions")
	}
	link := filepath.Join(dir, "key-link")
	if err = os.Symlink(path, link); err != nil {
		t.Fatal("key symlink fixture")
	}
	if _, err = signer.LoadPrivate(link, expected); err == nil {
		t.Fatal("symlink recovered key accepted")
	}
	return key
}

// Switch only after the coordinator restored globals and data in a distinct cluster.
// Original fixture cleanup must still address the source control endpoint.
func backup64SwitchCluster(t *testing.T, f *recoveryFixture) {
	t.Helper()
	target, err := url.Parse(os.Getenv("AUDITPROOF_RESTORE64_DATABASE_URL"))
	source, sourceErr := url.Parse(f.AdminURL)
	if err != nil || sourceErr != nil || target.Scheme != "postgres" || target.Hostname() != "127.0.0.1" || target.Host == source.Host || target.User == nil || target.User.Username() != "postgres" || target.Path != "/postgres" || target.RawQuery != "sslmode=disable" {
		t.Fatal("distinct approved target control endpoint required")
	}
	originals := []string{f.AdminURL, f.AppURL, f.ReaderURL, f.PublisherURL}
	t.Cleanup(func() {
		f.AdminURL, f.AppURL, f.ReaderURL, f.PublisherURL = originals[0], originals[1], originals[2], originals[3]
	})
	for i, dst := range []*string{&f.AdminURL, &f.AppURL, &f.ReaderURL, &f.PublisherURL} {
		u, e := url.Parse(*dst)
		if e != nil {
			t.Fatal("invalid source fixture endpoint")
		}
		u.Host = target.Host
		if i == 0 {
			u.User = target.User
		}
		*dst = u.String()
	}
}

// Test-only artifact recovery proves authentication before consuming recovered files.
func backup64ProtectArtifacts(t *testing.T, root, source string) string {
	t.Helper()
	key := make([]byte, 32)
	if _, e := rand.Read(key); e != nil {
		t.Fatal("artifact encryption randomness")
	}
	if e := os.WriteFile(filepath.Join(root, "independent-artifact-decryption.key"), key, 0600); e != nil {
		t.Fatal("protect artifact decryption key")
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		t.Fatal("artifact cipher")
	}
	g, e := cipher.NewGCM(block)
	if e != nil {
		t.Fatal("artifact cipher")
	}
	recovered := source + "-decrypted"
	if e = os.Mkdir(recovered, 0700); e != nil {
		t.Fatal("artifact recovery root")
	}
	e = filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == source {
			return nil
		}
		rel, e := filepath.Rel(source, path)
		if e != nil {
			return e
		}
		if entry.IsDir() {
			return os.Mkdir(filepath.Join(recovered, rel), 0700)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			t.Fatal("artifact backup symlink")
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		if len(raw) > 32<<20 {
			t.Fatal("artifact too large")
		}
		nonce := make([]byte, g.NonceSize())
		if _, e = rand.Read(nonce); e != nil {
			return e
		}
		sealed := g.Seal(append([]byte{}, nonce...), nonce, raw, []byte(rel))
		encrypted := path + ".encrypted"
		if e = os.WriteFile(encrypted, sealed, 0600); e != nil {
			return e
		}
		if e = os.Remove(path); e != nil {
			return e
		}
		bad := append([]byte{}, sealed...)
		bad[len(bad)-1] ^= 1
		if _, err := g.Open(nil, bad[:g.NonceSize()], bad[g.NonceSize():], []byte(rel)); err == nil {
			t.Fatal("tampered artifact accepted")
		}
		wrongBlock, _ := aes.NewCipher(make([]byte, 32))
		wrongGCM, _ := cipher.NewGCM(wrongBlock)
		if _, err := wrongGCM.Open(nil, sealed[:g.NonceSize()], sealed[g.NonceSize():], []byte(rel)); err == nil {
			t.Fatal("wrong artifact key accepted")
		}
		if _, err := os.ReadFile(filepath.Join(root, "missing-artifact-key")); !os.IsNotExist(err) {
			t.Fatal("missing artifact key fixture")
		}

		disk, e := os.ReadFile(encrypted)
		if e != nil {
			return e
		}
		plain, e := g.Open(nil, disk[:g.NonceSize()], disk[g.NonceSize():], []byte(rel))
		if e != nil {
			return e
		}
		return os.WriteFile(filepath.Join(recovered, rel), plain, 0600)
	})
	if e != nil {
		t.Fatal("authenticated artifact backup recovery")
	}
	return recovered
}

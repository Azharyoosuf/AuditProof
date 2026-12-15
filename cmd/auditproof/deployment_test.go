package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func deploymentFixture(t *testing.T) (deploymentOptions, string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"}, DNSNames: []string{"localhost"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, public, private)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	certificateFile, keyFile, databaseFile := filepath.Join(dir, "cert"), filepath.Join(dir, "key"), filepath.Join(dir, "dsn")
	for path, data := range map[string][]byte{certificateFile: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), keyFile: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), databaseFile: []byte("postgres://user:synthetic-password@localhost/database?sslmode=verify-full\n")} {
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return deploymentOptions{mode: "hardened", origin: "https://localhost:8443", retainedConfig: "/operator/trust.json", databaseFile: databaseFile, certificateFile: certificateFile, keyFile: keyFile}, dir
}

func TestPrepareHardenedDeployment(t *testing.T) {
	o, _ := deploymentFixture(t)
	dsn, config, err := prepareDeployment(o, "")
	if err != nil || dsn != "postgres://user:synthetic-password@localhost/database?sslmode=verify-full" || config == nil || config.MinVersion != tls.VersionTLS12 || len(config.Certificates) != 1 {
		t.Fatalf("unexpected deployment preparation: %v", err)
	}
}
func TestDeploymentConfigurationRejectsUnsafeInputs(t *testing.T) {
	for _, name := range []string{"mode", "http", "nonloopback-http", "partial-tls", "tls-http", "no-trust", "no-file", "two-secrets", "origin-path", "origin-user", "origin-query", "trailing-query", "invalid-key", "missing-cert"} {
		t.Run(name, func(t *testing.T) {
			o, _ := deploymentFixture(t)
			environment := ""
			switch name {
			case "mode":
				o.mode = "unknown"
			case "http":
				o.origin = "http://localhost"
			case "nonloopback-http":
				o.mode = "reference"
				o.origin = "http://audit.example"
			case "partial-tls":
				o.keyFile = ""
			case "tls-http":
				o.mode = "reference"
				o.origin = "http://localhost"
			case "no-trust":
				o.retainedConfig = ""
			case "no-file":
				o.databaseFile = ""
				environment = "synthetic-secret"
			case "two-secrets":
				environment = "synthetic-secret"
			case "origin-path":
				o.origin = "https://localhost/path"
			case "origin-user":
				o.origin = "https://synthetic-secret@localhost"
			case "origin-query":
				o.origin = "https://localhost?secret=synthetic-secret"
			case "trailing-query":
				o.origin = "https://localhost?"
			case "invalid-key":
				if err := os.WriteFile(o.keyFile, []byte("synthetic-secret invalid private material"), 0600); err != nil {
					t.Fatal(err)
				}
			case "missing-cert":
				o.certificateFile += "-missing"
			}
			_, _, err := prepareDeployment(o, environment)
			if err == nil {
				t.Fatal("unsafe configuration accepted")
			}
			if strings.Contains(err.Error(), "synthetic-secret") {
				t.Fatal("secret exposed in diagnostic")
			}
		})
	}
}
func TestDeploymentPrivateFiles(t *testing.T) {
	for _, name := range []string{"mode", "symlink", "parent-mode", "parent-symlink", "oversized", "directory", "empty", "embedded-newline"} {
		t.Run(name, func(t *testing.T) {
			o, dir := deploymentFixture(t)
			switch name {
			case "mode":
				if err := os.Chmod(o.databaseFile, 0644); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				link := filepath.Join(dir, "link")
				if err := os.Symlink(o.databaseFile, link); err != nil {
					t.Fatal(err)
				}
				o.databaseFile = link
			case "parent-mode":
				if err := os.Chmod(dir, 0770); err != nil {
					t.Fatal(err)
				}
			case "parent-symlink":
				actual := filepath.Join(dir, "actual")
				if err := os.Mkdir(actual, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(o.databaseFile, filepath.Join(actual, "dsn")); err != nil {
					t.Fatal(err)
				}
				link := filepath.Join(dir, "linked")
				if err := os.Symlink(actual, link); err != nil {
					t.Fatal(err)
				}
				o.databaseFile = filepath.Join(link, "dsn")
			case "oversized":
				if err := os.WriteFile(o.databaseFile, []byte(strings.Repeat("x", deploymentSecretLimit+1)), 0600); err != nil {
					t.Fatal(err)
				}
			case "directory":
				o.databaseFile = dir
			case "empty":
				if err := os.WriteFile(o.databaseFile, nil, 0600); err != nil {
					t.Fatal(err)
				}
			case "embedded-newline":
				if err := os.WriteFile(o.databaseFile, []byte("postgres://localhost/db\nsynthetic-secret"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			_, _, err := prepareDeployment(o, "")
			if err == nil {
				t.Fatal("unsafe secret accepted")
			}
			if strings.Contains(err.Error(), "synthetic-secret") {
				t.Fatal("secret exposed")
			}
		})
	}
}
func TestHardenedDatabaseTransport(t *testing.T) {
	// Explicit URI values override insecure environmental defaults; there is no fallback endpoint.
	t.Setenv("PGHOST", "malicious.example,127.0.0.1")
	t.Setenv("PGSSLMODE", "disable")
	t.Setenv("PGSERVICE", "")
	t.Setenv("PGSERVICEFILE", "")
	for _, dsn := range []string{"postgres://user@db.example/db?sslmode=verify-full", "postgresql://user@127.0.0.1/db?sslmode=verify-full", "postgres://user@/db?host=%2Fprivate%2Ftmp&sslmode=disable"} {
		if err := validateHardenedDatabaseURL(dsn); err != nil {
			t.Fatalf("explicit secure endpoint rejected: %v", err)
		}
	}
	for _, dsn := range []string{
		"postgres://localhost/db", "postgres://localhost/db?sslmode=disable", "postgres://localhost/db?sslmode=prefer", "postgres://localhost/db?sslmode=require", "postgres://localhost/db?sslmode=verify-ca",
		"postgres://localhost,other/db?sslmode=verify-full", "postgres://localhost/db?host=other&sslmode=verify-full", "postgres:///db?sslmode=verify-full", "postgres:///db?host=relative&sslmode=disable", "postgres:///db?host=%2Fprivate%2Ftmp,localhost&sslmode=disable", "postgres:///db?host=%2Fprivate%2Ftmp", "postgres://localhost/db?sslmode=verify-full&sslmode=disable", "postgres://localhost/db?ssl=true&sslmode=verify-full", "postgres://localhost/db?sslmode=verify-full&service=example", "host=localhost sslmode=verify-full", "http://localhost/db?sslmode=verify-full", "postgres://localhost/db?sslmode=verify-full#fragment",
	} {
		if err := validateHardenedDatabaseURL(dsn); err == nil {
			t.Fatalf("unsafe transport accepted: %q", dsn)
		}
	}
}
func TestReferenceDeploymentCompatibility(t *testing.T) {
	for _, origin := range []string{"http://127.0.0.1:8080", "https://audit.example"} {
		dsn, config, err := prepareDeployment(deploymentOptions{mode: "reference", origin: origin}, "host=localhost user=reference")
		if err != nil || dsn != "host=localhost user=reference" || config != nil {
			t.Fatalf("reference deployment changed: %v", err)
		}
	}
}

func TestDeploymentPrivateKeyAndReadOnlySecret(t *testing.T) {
	o, dir := deploymentFixture(t)
	if err := os.Chmod(o.databaseFile, 0400); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareDeployment(o, ""); err != nil {
		t.Fatalf("readonly secret refused: %v", err)
	}
	if err := os.Chmod(o.keyFile, 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareDeployment(o, ""); err == nil {
		t.Fatal("public TLS private key accepted")
	}
	if err := os.Chmod(o.keyFile, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "key-link")
	if err := os.Symlink(o.keyFile, link); err != nil {
		t.Fatal(err)
	}
	o.keyFile = link
	if _, _, err := prepareDeployment(o, ""); err == nil {
		t.Fatal("symlink TLS private key accepted")
	}
}

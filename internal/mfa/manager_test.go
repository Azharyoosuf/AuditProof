package mfa

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"testing"

	wa "github.com/go-webauthn/webauthn/webauthn"
)

func testManager(t *testing.T, key byte) *Manager {
	t.Helper()
	k := make([]byte, 32)
	k[0] = key
	b, err := aes.NewCipher(k)
	if err != nil {
		t.Fatal(err)
	}
	a, err := cipher.NewGCM(b)
	if err != nil {
		t.Fatal(err)
	}
	return &Manager{aead: a}
}
func TestCredentialEnvelopeBindings(t *testing.T) {
	m := testManager(t, 1)
	u := User{Subject: Subject{TenantID: "tenant", PrincipalID: "person", TokenHash: "token"}, Handle: make([]byte, 32), Epoch: 1}
	c := &wa.Credential{ID: []byte("credential")}
	c.Authenticator.SignCount = 3
	r, err := m.seal(u, c)
	if err != nil {
		t.Fatal(err)
	}
	u.Credentials = []CredentialRecord{r}
	if _, err = m.decode(u); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tenant", "principal", "handle", "id", "counter", "ciphertext", "key"} {
		t.Run(name, func(t *testing.T) {
			v := u
			v.Handle = append([]byte(nil), u.Handle...)
			v.Credentials = append([]CredentialRecord(nil), u.Credentials...)
			v.Credentials[0].Ciphertext = append([]byte(nil), r.Ciphertext...)
			manager := m
			switch name {
			case "tenant":
				v.Subject.TenantID = "other"
			case "principal":
				v.Subject.PrincipalID = "other"
			case "handle":
				v.Handle[0] = 1
			case "id":
				v.Credentials[0].ID = "other"
			case "counter":
				v.Credentials[0].SignCount++
			case "ciphertext":
				v.Credentials[0].Ciphertext[len(r.Ciphertext)-1] ^= 1
			case "key":
				manager = testManager(t, 2)
			}
			if _, err := manager.decode(v); err == nil {
				t.Fatal("accepted substituted credential state")
			}
		})
	}
	u.Epoch++
	u.Subject.TokenHash = "rotated"
	if _, err = m.decode(u); err != nil {
		t.Fatalf("epoch/token rotation must not require rewrapping: %v", err)
	}
}
func TestRejectCloneWarningAllowZeroCounter(t *testing.T) {
	m := testManager(t, 1)
	u := User{Handle: make([]byte, 32), Epoch: 1}
	c := &wa.Credential{ID: []byte("id")}
	if _, err := m.seal(u, c); err != nil {
		t.Fatal(err)
	}
	c.Authenticator.CloneWarning = true
	if _, err := m.seal(u, c); err == nil {
		t.Fatal("clone warning accepted")
	}
}
func TestCancellationBeforeRepository(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m := &Manager{}
	if _, err := m.Begin(ctx, Subject{}, Login, ""); err != context.Canceled {
		t.Fatal(err)
	}
	if _, err := m.Finish(ctx, Login, "", "", "", nil, nil); err != context.Canceled {
		t.Fatal(err)
	}
	if err := m.CheckBinding(ctx, Subject{}, Binding{}); err != context.Canceled {
		t.Fatal(err)
	}
}
func TestCapabilityCanonicalEncoding(t *testing.T) {
	s, err := capability()
	if err != nil {
		t.Fatal(err)
	}
	if !validCapability(s) || validCapability(s+"=") || validCapability("") {
		t.Fatal("invalid capability handling")
	}
}

func TestConfigRealmStableExactOrigin(t *testing.T) {
	key := make([]byte, 32)
	for _, c := range []Config{{RPID: "localhost", Origin: "http://localhost:8080", StateKey: key}, {RPID: "example.com", Origin: "https://audit.example.com", StateKey: key}} {
		if _, err := ConfigRealm(c); err != nil {
			t.Fatalf("valid config denied: %v", err)
		}
	}
	for _, c := range []Config{{RPID: "localhost", Origin: "http://localhost:8080?", StateKey: key}, {RPID: "localhost", Origin: "http://localhost:8080#", StateKey: key}, {RPID: "localhost", Origin: "http://localhost:8080/", StateKey: key}, {RPID: "example.com", Origin: "http://example.com", StateKey: key}, {RPID: "example.com", Origin: "https://other.example", StateKey: key}, {RPID: "example.com.", Origin: "https://example.com.", StateKey: key}, {RPID: "bad_host", Origin: "https://bad_host", StateKey: key}, {RPID: "-bad.example", Origin: "https://-bad.example", StateKey: key}, {RPID: "127.0.0.1", Origin: "https://127.0.0.1", StateKey: key}, {RPID: "localhost", Origin: "http://localhost:8080", StateKey: key[:31]}} {
		if _, err := ConfigRealm(c); err == nil {
			t.Fatalf("invalid installation config accepted: %+v", c)
		}
	}
}

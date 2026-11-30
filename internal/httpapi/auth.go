package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"time"
)

type Credential struct {
	TenantID  string `json:"tenant_id"`
	Role      string `json:"role"`
	TokenHash string `json:"token_hash"`
}
type AuthFile struct {
	Credentials []Credential `json:"credentials"`
}
type identity struct {
	TenantID string `json:"tenant_id"`
	Role     string `json:"role"`
	CSRF     string `json:"csrf_token"`
}
type session struct {
	Who     identity
	Expires time.Time
}
type auth struct {
	credentials []Credential
	mu          sync.Mutex
	sessions    map[[32]byte]session
	attempts    map[string]attempt
}
type attempt struct {
	Count int
	Until time.Time
}

func RandomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func TokenHash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func LoadCredentials(path string) ([]Credential, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f AuthFile
	if err = json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	if len(f.Credentials) == 0 {
		return nil, errors.New("no configured credentials")
	}
	for _, c := range f.Credentials {
		h, e := hex.DecodeString(c.TokenHash)
		if e != nil || len(h) != 32 || c.TenantID == "" || (c.Role != "reader" && c.Role != "writer") {
			return nil, errors.New("invalid credential policy")
		}
	}
	return f.Credentials, nil
}

func (a *auth) authenticate(token string) (identity, bool) {
	h := TokenHash(token)
	var who identity
	found := false
	for _, c := range a.credentials {
		if subtle.ConstantTimeCompare([]byte(h), []byte(c.TokenHash)) == 1 {
			who = identity{TenantID: c.TenantID, Role: c.Role}
			found = true
		}
	}
	return who, found
}

func (a *auth) newSession(who identity) (string, error) {
	token, err := RandomToken()
	if err != nil {
		return "", err
	}
	who.CSRF, err = RandomToken()
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, s := range a.sessions {
		if !now.Before(s.Expires) {
			delete(a.sessions, k)
		}
	}
	if len(a.sessions) >= 1000 {
		return "", errors.New("session capacity reached")
	}
	a.sessions[sha256.Sum256([]byte(token))] = session{Who: who, Expires: now.Add(8 * time.Hour)}
	return token, nil
}

func (a *auth) getSession(token string) (identity, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	k := sha256.Sum256([]byte(token))
	s, ok := a.sessions[k]
	if !ok || !time.Now().Before(s.Expires) {
		delete(a.sessions, k)
		return identity{}, false
	}
	return s.Who, true
}

func (a *auth) allowLogin(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, v := range a.attempts {
		if now.After(v.Until) {
			delete(a.attempts, k)
		}
	}
	v := a.attempts[ip]
	if v.Count >= 10 {
		return false
	}
	if len(a.attempts) >= 4096 && v.Count == 0 {
		return false
	}
	if v.Count == 0 {
		v.Until = now.Add(time.Minute)
	}
	v.Count++
	a.attempts[ip] = v
	return true
}

package httpapi

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	KindHuman            = "human"
	KindMachine          = "machine"
	ScopeEventsRead      = "events:read"
	ScopeEventsAppend    = "events:append"
	ScopeEvidenceExport  = "evidence:export"
	ScopeFinanceReport   = "finance:report"
	ScopeFinanceSchedule = "finance:schedule"
	ScopeFinanceView     = "finance:view"
	ScopeFinanceImport   = "finance:import"
	ScopeFinanceRun      = "finance:run"
	ScopeFinancePropose  = "finance:propose"
	ScopeFinanceReview   = "finance:review"
	ScopeFinanceApprove  = "finance:approve"
	ScopeFinanceExport   = "finance:export"
	maxPolicyBytes       = 1 << 20
)

type Credential struct {
	TenantID    string   `json:"tenant_id"`
	Role        string   `json:"role,omitempty"`
	TokenHash   string   `json:"token_hash"`
	PrincipalID string   `json:"principal_id,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	Roles       []string `json:"roles,omitempty"`
	Scopes      []string `json:"scopes,omitempty"`
	Revoked     bool     `json:"revoked,omitempty"`
}
type AuthFile struct {
	Credentials      []Credential `json:"credentials"`
	HumanMFARequired bool         `json:"human_mfa_required,omitempty"`
}

// PolicySource implementations must honor context cancellation and deadlines.
type PolicySource interface {
	Credentials(context.Context) ([]Credential, error)
}
type FilePolicy struct{ Path string }

func (p FilePolicy) HumanMFARequired(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	f, err := LoadPolicy(p.Path)
	if err != nil {
		return false, err
	}
	return f.HumanMFARequired, ctx.Err()
}

func (p FilePolicy) Credentials(ctx context.Context) ([]Credential, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := LoadPolicy(p.Path)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return f.Credentials, nil
}

var errPolicy = errors.New("invalid credential policy")

func policyID(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if c < 33 || c > 126 {
			return false
		}
	}
	return true
}
func ValidateCredentials(cs []Credential) error {
	if len(cs) == 0 || len(cs) > 1000 {
		return errPolicy
	}
	ids, hashes := map[string]bool{}, map[string]bool{}
	for _, c := range cs {
		if len(c.TokenHash) != 64 {
			return errPolicy
		}
		h, err := hex.DecodeString(c.TokenHash)
		if err != nil || len(h) != 32 || c.TokenHash != strings.ToLower(c.TokenHash) || hashes[c.TokenHash] || !policyID(c.TenantID) {
			return errPolicy
		}
		hashes[c.TokenHash] = true
		if c.PrincipalID == "" {
			if c.Kind != "" || len(c.Roles) != 0 || len(c.Scopes) != 0 || (c.Role != "reader" && c.Role != "writer") {
				return errPolicy
			}
			continue
		}
		if !policyID(c.PrincipalID) || ids[c.PrincipalID] || c.Role != "" {
			return errPolicy
		}
		ids[c.PrincipalID] = true
		seen := map[string]bool{}
		switch c.Kind {
		case KindHuman:
			if len(c.Roles) == 0 || len(c.Roles) > 3 || len(c.Scopes) != 0 {
				return errPolicy
			}
			for _, r := range c.Roles {
				if seen[r] || (r != "preparer" && r != "reviewer" && r != "auditor") {
					return errPolicy
				}
				seen[r] = true
			}
		case KindMachine:
			if len(c.Roles) != 0 || len(c.Scopes) == 0 || len(c.Scopes) > 3 {
				return errPolicy
			}
			for _, s := range c.Scopes {
				if seen[s] || (s != ScopeEventsAppend && s != ScopeFinanceImport && s != ScopeFinanceRun && s != ScopeFinanceSchedule && s != ScopeFinanceReport) {
					return errPolicy
				}
				seen[s] = true
			}
		default:
			return errPolicy
		}
	}
	return nil
}

func LoadCredentials(path string) ([]Credential, error) {
	f, err := LoadPolicy(path)
	return f.Credentials, err
}
func LoadPolicy(path string) (AuthFile, error) {
	var f AuthFile
	absolute, err := filepath.Abs(path)
	if err != nil {
		return f, errPolicy
	}
	path = absolute
	if err := safePolicyPath(path); err != nil {
		return f, err
	}
	// Resolve no symlinks at the authority file or its containing directory.
	parent, err := os.Lstat(filepath.Dir(path))
	if err != nil || !parent.IsDir() || parent.Mode().Perm()&0077 != 0 {
		return f, errPolicy
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return f, os.ErrNotExist
	}
	if err != nil || !info.Mode().IsRegular() || (info.Mode().Perm() != 0600 && info.Mode().Perm() != 0400) || info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 || info.Size() > maxPolicyBytes {
		return f, errPolicy
	}
	if !policyOwned(info) {
		return f, errPolicy
	}
	file, err := os.Open(path)
	if err != nil {
		return f, errPolicy
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return f, errPolicy
	}
	b, err := io.ReadAll(io.LimitReader(file, maxPolicyBytes+1))
	if err != nil || len(b) > maxPolicyBytes {
		return f, errPolicy
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if err = policyJSON(d, 0); err != nil {
		return f, errPolicy
	}
	if _, err = d.Token(); err != io.EOF {
		return f, errPolicy
	}
	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(&f); err != nil {
		return AuthFile{}, errPolicy
	}
	if err = ValidateCredentials(f.Credentials); err != nil {
		return AuthFile{}, err
	}
	return f, nil
}

// Check duplicate and exact field names before decoding into Go structs.
func policyJSON(d *json.Decoder, depth int) error {
	if depth > 5 {
		return errPolicy
	}
	tok, err := d.Token()
	if err != nil || tok == nil {
		return errPolicy
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return errPolicy
			}
			key, ok := k.(string)
			allowed := (key == "credentials" || key == "human_mfa_required") && depth == 0
			if depth == 2 {
				switch key {
				case "tenant_id", "role", "token_hash", "principal_id", "kind", "roles", "scopes", "revoked":
					allowed = true
				}
			}
			if !ok || seen[key] || !allowed {
				return errPolicy
			}
			seen[key] = true
			if err := policyJSON(d, depth+1); err != nil {
				return err
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim('}') {
			return errPolicy
		}
	case '[':
		for d.More() {
			if err := policyJSON(d, depth+1); err != nil {
				return err
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim(']') {
			return errPolicy
		}
	default:
		return errPolicy
	}
	return nil
}

// A private policy directory must sit beneath trusted, nonsymlink directories.
// Sticky temporary roots are permitted for isolated operator/test fixtures.
func safePolicyPath(path string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return errPolicy
	}
	dir := filepath.Dir(absolute)
	for {
		info, err := os.Lstat(dir)
		if err != nil {
			return errPolicy
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(dir)
			allowed := runtime.GOOS == "darwin" && ((dir == "/var" && target == "private/var") || (dir == "/tmp" && target == "private/tmp") || (dir == "/etc" && target == "private/etc"))
			if err != nil || !allowed {
				return errPolicy
			}
			info, err = os.Stat(dir)
			if err != nil {
				return errPolicy
			}
		}
		if !info.IsDir() || !policyOwned(info) {
			return errPolicy
		}
		if info.Mode().Perm()&0022 != 0 && info.Mode()&os.ModeSticky == 0 {
			return errPolicy
		}
		if dir == filepath.Dir(absolute) && info.Mode().Perm()&0077 != 0 {
			return errPolicy
		}
		if dir == "/" {
			break
		}
		dir = filepath.Dir(dir)
	}
	return nil
}

// ValidatePrivatePath checks the trusted ancestry and private containing
// directory of a local policy or token file. The file itself may not exist.
// Callers must use the same cleaned absolute path for subsequent file operations.
func ValidatePrivatePath(path string) error { return safePolicyPath(path) }

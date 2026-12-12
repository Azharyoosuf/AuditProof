package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
)

func runIdentity(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: identity <add|rotate|revoke|update|list> [flags]")
	}
	command := args[0]
	switch command {
	case "add", "rotate", "revoke", "update", "list":
	default:
		return errors.New("unknown identity command")
	}
	flags := flag.NewFlagSet("identity", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	policy := flags.String("policy", "", "private credential policy")
	id := flags.String("principal-id", "", "immutable principal ID")
	tenant := flags.String("tenant", "", "tenant binding")
	kind := flags.String("kind", "", "human or machine")
	roles := flags.String("roles", "", "comma-separated human roles")
	scopes := flags.String("scopes", "", "comma-separated machine scopes")
	tokenFile := flags.String("token-file", "", "new private token file")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || *policy == "" {
		return errors.New("invalid identity arguments")
	}
	supplied := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { supplied[f.Name] = true })
	allowed := map[string]bool{"policy": true}
	if command != "list" {
		allowed["principal-id"] = true
		if *id == "" {
			return errors.New("principal ID required")
		}
	}
	if command == "add" {
		allowed["tenant"] = true
		allowed["kind"] = true
	}
	if command == "add" || command == "update" {
		allowed["roles"] = true
		allowed["scopes"] = true
	}
	if command == "add" || command == "rotate" {
		allowed["token-file"] = true
		if *tokenFile == "" {
			return errors.New("new token file required")
		}
	}
	for key := range supplied {
		if !allowed[key] {
			return errors.New("flag is not allowed for identity command")
		}
	}
	if command == "add" && (*tenant == "" || *kind == "") {
		return errors.New("tenant and kind required")
	}
	if command == "update" && !supplied["roles"] && !supplied["scopes"] {
		return errors.New("roles or scopes update required")
	}
	if absolute, err := filepath.Abs(*policy); err != nil {
		return errors.New("invalid policy path")
	} else {
		*policy = absolute
	}
	if *tokenFile != "" {
		if absolute, err := filepath.Abs(*tokenFile); err != nil {
			return errors.New("invalid token path")
		} else {
			*tokenFile = absolute
		}
	}
	if command == "list" {
		current, err := httpapi.LoadPolicy(*policy)
		if err != nil {
			return errors.New("policy unavailable or invalid")
		}
		return writeIdentityMetadata(stdout, current.Credentials)
	}
	var created *os.File
	var createdInfo os.FileInfo
	var hash string
	var result httpapi.Credential
	err := httpapi.UpdatePolicyFile(ctx, *policy, func(current *httpapi.AuthFile) error {
		if command != "add" && len(current.Credentials) == 0 {
			return errors.New("policy does not exist")
		}
		index := -1
		for i, c := range current.Credentials {
			if c.PrincipalID == *id {
				index = i
				break
			}
		}
		if command == "add" {
			if index >= 0 {
				return errors.New("principal ID already exists")
			}
			result = httpapi.Credential{PrincipalID: *id, TenantID: *tenant, Kind: *kind, Roles: identityCSV(*roles), Scopes: identityCSV(*scopes)}
		} else {
			if index < 0 {
				return errors.New("principal ID not found")
			}
			result = current.Credentials[index]
			if result.Revoked && command != "revoke" {
				return errors.New("principal ID is revoked")
			}
		}
		switch command {
		case "update":
			if supplied["roles"] {
				result.Roles = identityCSV(*roles)
			}
			if supplied["scopes"] {
				result.Scopes = identityCSV(*scopes)
			}
		case "revoke":
			result.Revoked = true
		case "add", "rotate":
			token, err := httpapi.RandomToken()
			if err != nil {
				return errors.New("token generation failed")
			}
			hash = httpapi.TokenHash(token)
			result.TokenHash = hash
			// Validate the complete prospective policy before creating secret material.
			prospective := append([]httpapi.Credential(nil), current.Credentials...)
			if index < 0 {
				prospective = append(prospective, result)
			} else {
				prospective[index] = result
			}
			if httpapi.ValidateCredentials(prospective) != nil {
				return errors.New("invalid identity grants or binding")
			}
			path, err := filepath.Abs(*tokenFile)
			policyPath, policyErr := filepath.Abs(*policy)
			if policyErr != nil || path == policyPath || path == policyPath+".lock" {
				return errors.New("token file must differ from policy and lock")
			}
			if err != nil || httpapi.ValidatePrivatePath(path) != nil {
				return errors.New("unsafe token directory")
			}
			created, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return errors.New("token file unavailable; existing files are never overwritten")
			}
			createdInfo, err = created.Stat()
			if err == nil {
				_, err = created.WriteString(token + "\n")
			}
			if err == nil {
				err = created.Sync()
			}
			closeErr := created.Close()
			if err != nil || closeErr != nil {
				return errors.New("token file write failed")
			}
			dir, err := os.Open(filepath.Dir(path))
			if err != nil {
				return errors.New("token directory sync failed")
			}
			err = dir.Sync()
			dir.Close()
			if err != nil {
				return errors.New("token directory sync failed")
			}
		}
		if index < 0 {
			current.Credentials = append(current.Credentials, result)
		} else {
			current.Credentials[index] = result
		}
		return nil
	})
	if err != nil {
		if created != nil && createdInfo != nil {
			// A directory-sync error can occur after policy rename. Preserve the only
			// token copy whenever the committed policy might already reference it.
			current, loadErr := httpapi.LoadPolicy(*policy)
			referenced := false
			for _, c := range current.Credentials {
				if c.TokenHash == hash {
					referenced = true
				}
			}
			if !referenced && (loadErr == nil || errors.Is(loadErr, os.ErrNotExist)) {
				info, statErr := os.Lstat(*tokenFile)
				if statErr == nil && os.SameFile(info, createdInfo) {
					_ = os.Remove(*tokenFile)
				}
			}
		}
		return err
	}
	return writeIdentityMetadata(stdout, []httpapi.Credential{result})
}

func identityCSV(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

func writeIdentityMetadata(out io.Writer, credentials []httpapi.Credential) error {
	type metadata struct {
		PrincipalID string   `json:"principal_id,omitempty"`
		TenantID    string   `json:"tenant_id"`
		Kind        string   `json:"kind,omitempty"`
		Role        string   `json:"role,omitempty"`
		Roles       []string `json:"roles,omitempty"`
		Scopes      []string `json:"scopes,omitempty"`
		Revoked     bool     `json:"revoked"`
	}
	rows := make([]metadata, 0, len(credentials))
	for _, c := range credentials {
		rows = append(rows, metadata{c.PrincipalID, c.TenantID, c.Kind, c.Role, c.Roles, c.Scopes, c.Revoked})
	}
	if json.NewEncoder(out).Encode(rows) != nil {
		return errors.New("identity metadata output failed")
	}
	return nil
}

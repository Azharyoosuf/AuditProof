package httpapi

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ReadMachineToken reads a private, owner-controlled token for the local worker.
// No credential value is included in returned errors.
func ReadMachineToken(path string) (string, error) {
	path, e := filepath.Abs(path)
	if e != nil || ValidatePrivatePath(path) != nil {
		return "", errors.New("unsafe worker token path")
	}
	before, e := os.Lstat(path)
	if e != nil || !before.Mode().IsRegular() || before.Mode().Perm() != 0600 || !policyOwned(before) {
		return "", errors.New("worker token unavailable")
	}
	f, e := os.Open(path)
	if e != nil {
		return "", errors.New("worker token unavailable")
	}
	defer f.Close()
	after, e := f.Stat()
	if e != nil || !os.SameFile(before, after) || !policyOwned(after) || after.Mode().Perm() != 0600 {
		return "", errors.New("worker token changed")
	}
	b, e := io.ReadAll(io.LimitReader(f, 4097))
	token := strings.TrimSpace(string(b))
	if e != nil || len(b) > 4096 || len(token) < 32 || strings.ContainsAny(token, " \t\r\n") {
		return "", errors.New("invalid worker token")
	}
	return token, nil
}

//go:build !darwin && !linux

package httpapi

import "os"

// Unsupported ownership models cannot establish trusted local policy custody.
func policyOwned(os.FileInfo) bool { return false }

//go:build darwin || linux

package httpapi

import (
	"os"
	"syscall"
)

func policyOwned(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && (stat.Uid == 0 || stat.Uid == uint32(os.Geteuid()))
}

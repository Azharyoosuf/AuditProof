//go:build darwin || linux

package main

import (
	"os"
	"syscall"
)

func deploymentFileOwned(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && (stat.Uid == 0 || stat.Uid == uint32(os.Geteuid()))
}

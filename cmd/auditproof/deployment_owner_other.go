//go:build !darwin && !linux

package main

import "os"

// Unsupported ownership models cannot establish private deployment-file custody.
func deploymentFileOwned(os.FileInfo) bool { return false }

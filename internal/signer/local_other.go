//go:build !darwin && !linux

package signer

import (
	"context"
	"errors"
	"os"
)

func openNoFollow(string, int, os.FileMode) (*os.File, error) {
	return nil, errors.New("signer local files unsupported on this OS")
}
func acquireLock(context.Context, string) (func(), error) {
	return nil, errors.New("signer local locks unsupported on this OS")
}

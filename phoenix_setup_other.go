//go:build !windows

package main

import (
	"context"
	"errors"
)

func unlockPhoenix(_ context.Context, _ string, _ func(string)) error {
	return errors.New("automated Phoenix setup currently supports Windows x64 only")
}

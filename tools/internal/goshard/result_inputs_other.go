//go:build !linux

package goshard

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
)

var errResultCachePlatform = errors.New("development result reuse is supported only on Linux")

func lockResultCache(string) (*os.File, error) { return nil, errResultCachePlatform }

func resultInputKey(context.Context, string, Options) ([sha256.Size]byte, error) {
	return [sha256.Size]byte{}, errResultCachePlatform
}

//go:build !unix

package driver

import "os"

func openProfileInput(path string) (*os.File, error) { return os.Open(path) }

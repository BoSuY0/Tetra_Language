//go:build !linux || !amd64

package main

import "errors"

func traceWorkerDescriptor(bool) error {
	return errors.New("syscall validation requires Linux x86-64")
}

func markCompilerStart() {}

func runWorkerDescriptor() (bool, error) { return false, nil }

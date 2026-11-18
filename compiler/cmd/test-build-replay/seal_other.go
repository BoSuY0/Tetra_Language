//go:build !linux

package main

import (
	"errors"
	"os"
)

func verifySealedImage(string) error {
	return errors.New("sealed-image validation requires Linux Btrfs")
}

func verifyNestedImage(string, os.FileInfo) error {
	return errors.New("sealed-image validation requires Linux Btrfs")
}

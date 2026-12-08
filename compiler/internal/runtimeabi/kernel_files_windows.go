//go:build windows

package runtimeabi

import "errors"

const runtimeHasUnixFDs = false

var errKernelFDUnsupported = errors.New("runtime ABI: Unix descriptors unsupported on this host")

func closeRuntimeFD(int) error {
	return errKernelFDUnsupported
}

func verifyTransientMemfd(int, *TransientDataFdLeaseV1) error {
	return errKernelFDUnsupported
}

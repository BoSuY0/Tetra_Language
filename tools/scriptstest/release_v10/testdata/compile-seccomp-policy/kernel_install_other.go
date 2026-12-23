//go:build !linux || !amd64

package main

import "errors"

func kernelInstallChildRequested(arguments []string) bool {
	return len(arguments) > 0 && arguments[0] == "__tetra_seccomp_kernel_install_child_v1"
}

func runKernelInstallChild([]string) int {
	return 120
}

func installOneKernelProgram([]byte) (string, error) {
	return "", errors.New("real seccomp installation requires Linux x86-64")
}

func rejectOneKernelProgram([]byte, int) error {
	return errors.New("real seccomp installation requires Linux x86-64")
}

func installKernelProgramInventory([]finalProgram) ([]map[string]any, error) {
	return nil, errors.New("real seccomp installation requires Linux x86-64")
}

func runKernelRejectCampaign() ([]map[string]any, error) {
	return nil, errors.New("real seccomp installation requires Linux x86-64")
}

func kernelPlatformIdentity() (map[string]any, error) {
	return nil, errors.New("real seccomp installation requires Linux x86-64")
}

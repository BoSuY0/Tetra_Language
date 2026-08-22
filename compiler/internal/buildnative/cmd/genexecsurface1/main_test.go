package main

import "testing"

func TestValidateExecutionKernelSurfaceAssemblyReservesR15(t *testing.T) {
	valid := []byte("\tmovq\t%r15, %rcx\n")
	if err := validateExecutionKernelSurfaceAssemblyV1(valid); err != nil {
		t.Fatalf("valid WorkerLocal read rejected: %v", err)
	}

	for name, assembly := range map[string][]byte{
		"missing identity read": []byte("\tretq\n"),
		"general r15 write":     []byte("\tmovq\t%rax, %r15\n"),
		"r15d write":            []byte("\txorl\t%r15d, %r15d\n"),
		"r15 address":           []byte("\tmovq\t8(%r15), %rax\n"),
		"duplicate read":        []byte("\tmovq\t%r15, %rax\n\tmovq\t%r15, %rcx\n"),
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateExecutionKernelSurfaceAssemblyV1(assembly); err == nil {
				t.Fatal("unsafe r15 assembly accepted")
			}
		})
	}
}

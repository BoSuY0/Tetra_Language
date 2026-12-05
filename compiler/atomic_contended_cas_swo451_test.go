//go:build linux && amd64 && tetra_local_atomic_cas

package compiler

import (
	"os"
	"runtime"
	"testing"
)

func TestLocalLinuxX64AtomicContendedCAS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Fatal("local contended CAS requires Linux amd64")
	}
	if _, overridden := os.LookupEnv("TETRA_ATOMIC_STRESS_ITERS"); overridden {
		t.Fatal("local contended CAS requires the stock default iteration count")
	}
	const iterations = 128
	got, err := runAtomicContendedCAS64(iterations)
	t.Logf("{\"schema\":\"tetra.atomic-contended-cas.local.v1\",\"test\":%q,\"ta"+
		"rget\":\"linux-x64\",\"workers\":%d,\"iterations\":%d,\"expected\":%"+
		"d,\"observed\":%d}",
		t.Name(), atomicContendedCASWorkers, iterations, atomicContendedCASWorkers*iterations, got)
	if err != nil {
		t.Fatal(err)
	}
}

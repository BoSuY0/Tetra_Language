//go:build linux && amd64

package memrt

import "testing"

// This isolated ELF tests only rejection before authority. It has no genuine
// attached frame, charge, clone, FD, join or startup-success fixture. Execution
// must be selected separately from every pure test by the sole runner.
func TestLinuxX64KernelPartialStartupReclaimCandidateV3NativeWrongOriginBeforeAuthority(
	t *testing.T,
) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64KernelPartialStartupReclaimCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	actorNativeRunWrongOriginForTestV2(
		t,
		actorNativeWrongOriginELFForTestV2(t, object, []string{KernelPartialStartupReclaimSymbolV3}),
	)
}

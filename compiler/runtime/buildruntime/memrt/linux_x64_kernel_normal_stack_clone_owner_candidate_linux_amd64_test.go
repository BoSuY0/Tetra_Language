//go:build linux && amd64

package memrt

import "testing"

func TestLinuxX64KernelNormalStackCloneOwnerCandidateV2NativeWrongOriginBeforeAuthority(
	t *testing.T,
) {
	identity, bindings := actorNativeCatalogsForTestV2(t)
	object, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	actorNativeRunWrongOriginForTestV2(t, actorNativeWrongOriginELFForTestV2(t, object, []string{
		KernelNormalStackCloneOwnerCreateSymbolV2, KernelNormalStackCloneOwnerArmSymbolV2,
		KernelNormalStackCloneOwnerResultSymbolV2, KernelNormalStackCloneOwnerAbortSymbolV2,
		KernelNormalStackCloneOwnerReclaimSymbolV2, KernelNormalStackCloneOwnerBindChildrenSymbolV2,
	}))
}

package linkcore

import (
	"fmt"

	buildruntime "tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

// PrepareRuntimeTrustPlanStandaloneStaticV2 is the versioned plan constructor
// for the closed Auto Island route. It selects only the compiled Standalone V2
// root and exact V2 trusted-unit constructor. Source origin, final placement,
// and the host-build receipt require separate checks.
func PrepareRuntimeTrustPlanStandaloneStaticV2(
	providerSourceObject *tobj.Object,
) (*RuntimeTrustPlanV1, error) {
	if providerSourceObject == nil {
		return nil, fmt.Errorf("standalone static V2: exact full Memory provider is absent")
	}
	bundle, err := runtimeobjecttrust.EmbeddedLinuxX64StandaloneStaticBundleV2()
	if err != nil {
		return nil, err
	}
	invocation, err := newLinkInvocationV1(bundle.Manifest, runtimeobjecttrust.ProfileStandalone)
	if err != nil {
		return nil, err
	}
	fail := true
	defer func() {
		if fail {
			invocation.closeFailureV1()
		}
	}()
	produced, err := buildruntime.BuildRuntimeTrustedUnitsStandaloneStaticV2(providerSourceObject)
	if err != nil {
		return nil, err
	}
	if len(produced) != 4 {
		return nil, fmt.Errorf("standalone static V2: exact four-role producer inventory changed")
	}
	providerSource, providerDecl, err := selectedRuntimeUnitV1(
		produced,
		buildruntime.RuntimeTrustedRoleProviderV1,
		uint32(runtimeobjecttrust.ProfileStandalone),
	)
	if err != nil {
		return nil, err
	}
	coordinatorSource, coordinatorDecl, err := selectedRuntimeUnitV1(
		produced,
		buildruntime.RuntimeTrustedRoleCoordinatorV1,
		uint32(runtimeobjecttrust.ProfileStandalone),
	)
	if err != nil {
		return nil, err
	}
	if providerDecl.GeneratorVersion != 2 || coordinatorDecl.GeneratorVersion != 1 {
		return nil, fmt.Errorf("standalone static V2: generated role versions changed")
	}
	providerWire, err := tobj.MarshalObject(providerSource.Object)
	if err != nil {
		return nil, err
	}
	coordinatorWire, err := tobj.MarshalObject(coordinatorSource.Object)
	if err != nil {
		return nil, err
	}
	providerTrusted, err := newTrustedRuntimeUnitV1(
		invocation, invocation.providerPermit, providerWire, providerDecl,
	)
	if err != nil {
		return nil, err
	}
	coordinatorTrusted, err := newTrustedRuntimeUnitV1(
		invocation, invocation.coordinatorPermit, coordinatorWire, coordinatorDecl,
	)
	if err != nil {
		return nil, err
	}
	provider, err := providerTrusted.placeV1()
	if err != nil {
		return nil, err
	}
	coordinator, err := coordinatorTrusted.placeV1()
	if err != nil {
		return nil, err
	}
	plan := &RuntimeTrustPlanV1{
		invocation: invocation, profile: runtimeobjecttrust.ProfileStandalone,
		manifestBytes:  append([]byte(nil), bundle.ManifestBytes...),
		manifestDigest: bundle.ManifestDigest,
		provider:       provider, coordinator: coordinator,
		providerDecl:       cloneDeclarationV1(providerDecl),
		coordinatorDecl:    cloneDeclarationV1(coordinatorDecl),
		providerFreezeCode: providerSource.FreezeHelperCodeOffset,
	}
	plan.state.Store(runtimeTrustPlanReadyV1)
	fail = false
	return plan, nil
}

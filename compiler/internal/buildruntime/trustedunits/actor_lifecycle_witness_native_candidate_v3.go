package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorLifecycleWitnessDataSymbolV3                = "__rtm_actor_lifecycle_enter_witness_v3"
	ActorLifecycleWitnessGetterSymbolV3              = "__rtm_actor_lifecycle_enter_witness_get_v3"
	ActorLifecycleDeadlineOwnerWitnessGetterSymbolV3 = "__rtm_actor_lifecycle_deadline_owner_" +
		"witness_get_v3"
	ActorLifecycleAttachedBindWitnessGetterSymbolV3 = "__rtm_actor_lifecycle_attached_bind_" +
		"witness_get_v3"
	ActorLifecycleDeadlineLiveWitnessGetterSymbolV3 = "__rtm_actor_lifecycle_deadline_live_" +
		"witness_get_v3"
	ActorLifecycleCoordinatorOwnerLiveWitnessGetterSymbolV3 = "__rtm_actor_lifecycle_coordinator_" +
		"owner_live_witness_get_v3"
	ActorLifecycleWitnessBytesV3     = 128
	ActorLifecycleWitnessAlignmentV3 = 64
	ActorLifecycleWitnessPublishedV3 = uint64(2)

	actorLifecycleWitnessDiagnosticSymbolV3 = "__rtm_actor_lifecycle_witness_" +
		"diagnostic_v3"
	actorLifecycleWitnessGetterFrameDeltaV3               = 88
	actorLifecycleDeadlineOwnerWitnessFrameDeltaV3        = 184
	actorLifecycleWitnessFailedV3                         = uint64(3)
	actorLifecycleDeadlineLiveContinuationCountV3         = 13
	actorLifecycleCoordinatorOwnerLiveContinuationCountV3 = 4
	actorLifecycleDeadlineLiveCloneBytesV3                = 512
	actorLifecycleDeadlineLiveOuterBytesV3                = 2112
	actorLifecycleDeadlineLiveCapturedHeaderBytesV3       = 128
	actorLifecycleDeadlineLiveActivationV3                = uint64(0x0000010000000001)
	actorLifecycleDeadlineLiveContextV3                   = uint64(0x0000020000000001)
)

// ActorLifecycleWitnessNativeCandidateV3 owns a complete, program-independent
// LifecycleCoordinator source. Its finite continuation fields are emitted by
// this constructor, initially zero. This type has no origin setter or caller
// list. The private linker candidate must issue the actual role permit, bind
// the admitted fields to their canonical E8s and audit final RX bytes. The
// legacy preattach-bind gate stays zero in the real composition. One separate
// shared RX Data gate binds only the exact ordinary Kernel Global origin.
// Until then, enter and the live getter refuse their zero-default origins.
//
// The128-byte publication is RW under the current image layout. It is not an
// immutable native seal or a terminal/admission capability. The getter checks
// live protected fields and the actual caller stack on every use; final alias,
// race and sealing obligations still belong to the closed native composition.
type ActorLifecycleWitnessNativeCandidateV3 struct {
	unit                         RuntimeTrustedUnitV1
	enterImmediate               uint32
	captureImmediate             uint32
	bindImmediate                uint32
	getterOffset                 uint32
	deadlineImmediate            uint32
	deadlineGetterOffset         uint32
	attachedBindImmediate        uint32
	attachedBindGetterOffset     uint32
	attachedGlobalImmediate      uint32
	deadlineLiveGetterOffset     uint32
	deadlineLiveEndOffset        uint32
	deadlineLiveCloneImmediate   uint32
	deadlineLiveCaptureImmediate uint32
	// line-length: ignore-next-line
	deadlineLiveContinuations        [actorLifecycleDeadlineLiveContinuationCountV3]ActorLifecycleDeadlineLiveContinuationSiteV3
	coordinatorOwnerLiveGetterOffset uint32
	coordinatorOwnerLiveEndOffset    uint32
	// line-length: ignore-next-line
	coordinatorOwnerLiveContinuations [actorLifecycleCoordinatorOwnerLiveContinuationCountV3]ActorLifecycleCoordinatorOwnerLiveContinuationSiteV3
}

// These detached rows describe only this constructor's thirteen fixed cold
// owner E8 origins. They grant no binding permit or caller-chosen target.
type ActorLifecycleDeadlineLiveContinuationSiteV3 struct {
	ReturnSymbol    string
	ImmediateOffset uint32
}

// These four detached rows belong only to the one-use coordinator issuer and
// its genuine Kernel binder. They never widen the thirteen cold FD-owner rows.
type ActorLifecycleCoordinatorOwnerLiveContinuationSiteV3 struct {
	ReturnSymbol    string
	ImmediateOffset uint32
}

// ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3 owns the separate
// complete coordinator-owner witness source. It cannot be converted into the
// fixed cold-owner candidate through a public API. A closed inventory chooses
// exactly one of these two role-compatible sources, before any gate is bound.
type ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3 struct {
	source ActorLifecycleWitnessNativeCandidateV3
}

type actorLifecycleWitnessVariantV3 uint8

const (
	actorLifecycleWitnessFixed05V3 actorLifecycleWitnessVariantV3 = iota + 1
	actorLifecycleWitnessCoordinatorOwner07V3
	actorLifecycleCoordinatorOwnerWitnessCompilerVersionV3 = "tetra-actor-lifecycle-coordinator-" +
		"owner-witness-native-candidate-v3"
)

// BuildActorLifecycleWitnessNativeCandidateV3 emits a distinct unselected
// coordinator. It executes real provider initialization and bootstrap handoff
// checks. It reads authority fields only through the existing class3 tuples.
// It continues to reject every shutdown request; there is no terminal success.
func BuildActorLifecycleWitnessNativeCandidateV3() (
	*ActorLifecycleWitnessNativeCandidateV3,
	error,
) {
	return buildActorLifecycleWitnessNativeCandidateV3()
}

// BuildActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3 emits the
// complete separate source with the four real issuer/binder origins. It does
// not widen the old constructor, its validator, or its thirteen cold origins.
func BuildActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3() (
	*ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
	error,
) {
	source, err := buildActorLifecycleWitnessSourceV3(actorLifecycleWitnessCoordinatorOwner07V3)
	if err != nil {
		return nil, err
	}
	return &ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3{source: *source}, nil
}

// VerifyV3 replays the exact native constructor, including ordinary targets,
// privileged fields, all gates and all zero initial Data bytes.
func (candidate *ActorLifecycleWitnessNativeCandidateV3) VerifyV3() error {
	return verifyActorLifecycleWitnessSourceV3(candidate, actorLifecycleWitnessFixed05V3)
}

func (candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3) VerifyV3() error {
	if candidate == nil {
		return fmt.Errorf("Actor coordinator-owner lifecycle witness v3 is absent")
	}
	return verifyActorLifecycleWitnessSourceV3(
		&candidate.source,
		actorLifecycleWitnessCoordinatorOwner07V3,
	)
}

func verifyActorLifecycleWitnessSourceV3(
	candidate *ActorLifecycleWitnessNativeCandidateV3,
	variant actorLifecycleWitnessVariantV3,
) error {
	if candidate == nil {
		return fmt.Errorf("Actor lifecycle witness v3 is absent")
	}
	want, err := buildActorLifecycleWitnessSourceV3(variant)
	if err != nil {
		return err
	}
	if candidate.enterImmediate != want.enterImmediate ||
		candidate.captureImmediate != want.captureImmediate ||
		candidate.bindImmediate != want.bindImmediate || candidate.getterOffset != want.getterOffset ||
		candidate.deadlineImmediate != want.deadlineImmediate ||
		candidate.deadlineGetterOffset != want.deadlineGetterOffset ||
		candidate.attachedBindImmediate != want.attachedBindImmediate ||
		candidate.attachedBindGetterOffset != want.attachedBindGetterOffset ||
		candidate.attachedGlobalImmediate != want.attachedGlobalImmediate ||
		candidate.deadlineLiveGetterOffset != want.deadlineLiveGetterOffset ||
		candidate.deadlineLiveEndOffset != want.deadlineLiveEndOffset ||
		candidate.deadlineLiveCloneImmediate != want.deadlineLiveCloneImmediate ||
		candidate.deadlineLiveCaptureImmediate != want.deadlineLiveCaptureImmediate ||
		candidate.deadlineLiveContinuations != want.deadlineLiveContinuations ||
		candidate.coordinatorOwnerLiveGetterOffset != want.coordinatorOwnerLiveGetterOffset ||
		candidate.coordinatorOwnerLiveEndOffset != want.coordinatorOwnerLiveEndOffset ||
		candidate.coordinatorOwnerLiveContinuations != want.coordinatorOwnerLiveContinuations ||
		!reflect.DeepEqual(candidate.unit, want.unit) {
		return fmt.Errorf("Actor lifecycle witness v3 differs from its complete constructor")
	}
	return nil
}

// SourceUnitV3 returns a detached source copy. It carries no native role permit.
func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) SourceUnitV3() (RuntimeTrustedUnitV1, error) {
	if err := candidate.VerifyV3(); err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	return cloneActorLifecycleWitnessUnitV3(candidate.unit), nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) SourceUnitV3() (RuntimeTrustedUnitV1, error) {
	if err := candidate.VerifyV3(); err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	return cloneActorLifecycleWitnessUnitV3(candidate.source.unit), nil
}

func cloneActorLifecycleWitnessUnitV3(unit RuntimeTrustedUnitV1) RuntimeTrustedUnitV1 {
	object := *unit.Object
	object.Code = append([]byte(nil), object.Code...)
	object.RData = append([]byte(nil), object.RData...)
	object.Data = append([]byte(nil), object.Data...)
	object.Symbols = append([]tobj.Symbol(nil), object.Symbols...)
	object.Relocs = append([]tobj.Reloc(nil), object.Relocs...)
	profile := tobj.CloneObjectRequirementProfileV1(*object.RequirementProfile)
	object.RequirementProfile = &profile
	unit.Object = &object
	unit.Sites = append([]RuntimeTrustedSiteV1(nil), unit.Sites...)
	unit.ClosedTargets = append([]RuntimeTrustedClosedTargetV1(nil), unit.ClosedTargets...)
	return unit
}

// Each accessor identifies one constructor-owned field. Returning its offset
// does not grant a patch permit or authenticate any incoming native Code.
func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) EntryContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.enterImmediate, nil
}

func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) GetterCaptureContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.captureImmediate, nil
}

func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) GetterBindContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.bindImmediate, nil
}

func (candidate *ActorLifecycleWitnessNativeCandidateV3) GetterCodeOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.getterOffset, nil
}

func ActorLifecycleWitnessGetterDigestsV3() (contract, callABI [32]byte) {
	contract = sha256.Sum256([]byte("schema=tetra.actor.lifecycle-witness-getter.v3\n" +
		"bytes=128\nalignment=64\nsource=live-coordinator-class3\n" +
		"origin=canonical-retained-main-capture-or-bind\n" +
		"frame=actual-getter-rsp-plus-88-and-caller-r12\n" +
		"fields=full-active-control,full-root-generation,main-tid,kernel-handle\n" +
		"publication=rw-not-an-immutable-seal\nresult=own-live-witness-or-zero\n"))
	callABI = sha256.Sum256([]byte("schema=tetra.actor.lifecycle-witness-getter.callabi.v3\n" +
		"platform=linux-x64\nparameters=0\nreturns=rax\n" +
		"preserves=rbx,rbp,r12,r13,r14,r15\n"))
	return contract, callABI
}

func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) DeadlineOwnerGetterContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.deadlineImmediate, nil
}

func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) DeadlineOwnerGetterCodeOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.deadlineGetterOffset, nil
}

// This is a distinct noarg source contract. It preserves the existing88-byte
// getter and owns one finite exact owner-create/getter continuation gate.
func ActorLifecycleDeadlineOwnerWitnessGetterDigestsV3() (contract, callABI [32]byte) {
	contract = sha256.Sum256([]byte("schema=tetra.actor.lifecycle-deadline-owner-witness-getter.v3\n" +
		"bytes=128\nalignment=64\nsource=live-coordinator-class3\n" +
		"origin=canonical-private-deadline-owner-create-getter-E8\n" +
		"frame=actual-getter-rsp-plus-184-and-caller-r12\n" +
		"chain=coordinator-five-pushes,reactor-start-five-pushes,owner-five-pushes-plus32\n" +
		"phase=attached-main-before-Kernel-init\n" +
		"kernel-global=one-constructor-owned-RX-native-Data-origin\n" +
		"tls=real-ARCH_GET_FS-and-exact-FS-self-id-domain-local-allocator-route-equalities\n" +
		"Memory-private-control=opaque-and-not-authority\n" +
		"fields=full-active-control,full-root-generation,main-tid,kernel-handle\n" +
		"publication=rw-not-an-immutable-seal\nresult=own-live-witness-or-zero\n"))
	_, callABI = ActorLifecycleWitnessGetterDigestsV3()
	return contract, callABI
}

func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) AttachedBindGetterContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.attachedBindImmediate, nil
}

func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) AttachedBindGetterCodeOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.attachedBindGetterOffset, nil
}

// This finite RX field is bound only to the canonical ordinary Kernel Global
// Data origin by the closed successor plan. The accessor grants no permit.
func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) AttachedKernelGlobalImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.attachedGlobalImmediate, nil
}

func ActorLifecycleAttachedBindWitnessGetterDigestsV3() (contract, callABI [32]byte) {
	contract = sha256.Sum256([]byte("schema=tetra.actor.lifecycle-attached-bind-witness-getter.v3\n" +
		"phase=attached-main-before-Kernel-init\n" +
		"origin=canonical-retained-bind-getter-E8\n" +
		"frame=actual-getter-rsp-plus-88-and-caller-r12\n" +
		"kernel-global=one-constructor-owned-RX-native-Data-origin\n" +
		"tls=real-ARCH_GET_FS-and-exact-FS-self-id-domain-local-allocator-route-equalities\n" +
		"Memory-private-control=opaque-and-not-authority\n" +
		"live=exact-ACTIVE-full-control-root-generation-MainTID-KernelHandle-PID-TID\n" +
		"publication=own-RW-witness-rechecked-not-immutable-seal\n"))
	_, callABI = ActorLifecycleWitnessGetterDigestsV3()
	return contract, callABI
}

func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) DeadlineLiveGetterCodeOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.deadlineLiveGetterOffset, nil
}

func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) DeadlineLiveCloneSourceImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.deadlineLiveCloneImmediate, nil
}

func (
	candidate *ActorLifecycleWitnessNativeCandidateV3,
) DeadlineLiveCapturedSourceImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.deadlineLiveCaptureImmediate, nil
}

func (candidate *ActorLifecycleWitnessNativeCandidateV3) DeadlineLiveContinuationSitesV3() (
	[]ActorLifecycleDeadlineLiveContinuationSiteV3,
	error,
) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return append(
		[]ActorLifecycleDeadlineLiveContinuationSiteV3(nil),
		candidate.deadlineLiveContinuations[:]...), nil
}

func ActorLifecycleDeadlineLiveWitnessGetterDigestsV3() (contract, callABI [32]byte) {
	contract = sha256.Sum256([]byte("schema=tetra.actor.lifecycle-deadline-live-witness-getter.v3\n" +
		"origin=thirteen-fixed-constructor-owned-private-Deadline-E8-continuations\n" +
		"data=exact-RX-bound-Kernel-Global,clone512-in-own2112,capture-header128\n" +
		"phase=ACTIVE3,COLD0,CAPTURED2-cold-startup-only\n" +
		"fields=full-active-control,full-root-generation,main-tid,kernel-handle\n" +
		"parent=actual-PID-TID-and-installed-public-FS-canonical-main-binding4-local\n" +
		"child=actual-non-main-TID,zero-FS-R15,owned-clone2or3-proof2-exit0-full-ThreadStart\n" +
		"after-join=parent-only-owned-clone5-proof2-exit2-clear-TID0-retained-full-ThreadStart\n" +
		"create-end=no-virgin-clone-ThreadStart-or-private-owner-read\n" +
		"reads=opaque-header-Runtime-generation-only-no-frame-Runtime-arena-or-six-map-dereference\n" +
		"publication=live-rechecked-RW-not-an-immutable-seal\n" +
		"result=own-current-witness-or-zero-no-general-shutdown-or-terminal-authority\n"))
	_, callABI = ActorLifecycleWitnessGetterDigestsV3()
	return contract, callABI
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) CoordinatorOwnerLiveGetterCodeOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.coordinatorOwnerLiveGetterOffset, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) CoordinatorOwnerLiveContinuationSitesV3() (
	[]ActorLifecycleCoordinatorOwnerLiveContinuationSiteV3,
	error,
) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return append(
		[]ActorLifecycleCoordinatorOwnerLiveContinuationSiteV3(nil),
		candidate.source.coordinatorOwnerLiveContinuations[:]...), nil
}

// This private implementation checkpoint uses the existing four-field role.
// It grants no Runtime/six-map, writer-exclusion, seal or terminal authority.
func ActorLifecycleCoordinatorOwnerLiveWitnessGetterDigestsV3() (contract, callABI [32]byte) {
	contract = sha256.Sum256(
		[]byte("schema=tetra.actor.lifecycle-coordinator-owner-live-witness-getter.v3\n" +
			"origin=four-fixed-coordinator-issuer-and-Kernel-binder-E8-continuations\n" +
			"data=exact-RX-bound-Kernel-Global-and-capture-header128\n" +
			"phase=ACTIVE3,COLD0,CAPTURED2\n" +
			"fields=full-active-control,full-root-generation,main-tid,kernel-handle\n" +
			"parent=actual-PID-TID-and-installed-public-FS-canonical-main-binding4-local\n" +
			"reads=opaque-capture-scalars-no-retained-frame-Runtime-arena-or-six-child-mapping\n" +
			"publication=live-rechecked-RW-not-immutable-seal\n" +
			"result=own-current-witness-or-zero-no-terminal-authority\n"),
	)
	_, callABI = ActorLifecycleWitnessGetterDigestsV3()
	return contract, callABI
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) EntryContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.enterImmediate, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) GetterCaptureContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.captureImmediate, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) GetterBindContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.bindImmediate, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) GetterCodeOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.getterOffset, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) DeadlineOwnerGetterContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.deadlineImmediate, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) DeadlineOwnerGetterCodeOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.deadlineGetterOffset, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) AttachedBindGetterContinuationImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.attachedBindImmediate, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) AttachedBindGetterCodeOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.attachedBindGetterOffset, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) AttachedKernelGlobalImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.attachedGlobalImmediate, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) DeadlineLiveGetterCodeOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.deadlineLiveGetterOffset, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) DeadlineLiveCloneSourceImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.deadlineLiveCloneImmediate, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) DeadlineLiveCapturedSourceImmediateOffsetV3() (uint32, error) {
	if err := candidate.VerifyV3(); err != nil {
		return 0, err
	}
	return candidate.source.deadlineLiveCaptureImmediate, nil
}

func (
	candidate *ActorLifecycleCoordinatorOwnerWitnessNativeCandidateV3,
) DeadlineLiveContinuationSitesV3() ([]ActorLifecycleDeadlineLiveContinuationSiteV3, error) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return append(
		[]ActorLifecycleDeadlineLiveContinuationSiteV3(nil),
		candidate.source.deadlineLiveContinuations[:]...), nil
}

func buildActorLifecycleWitnessNativeCandidateV3() (
	*ActorLifecycleWitnessNativeCandidateV3,
	error,
) {
	return buildActorLifecycleWitnessSourceV3(actorLifecycleWitnessFixed05V3)
}

// The private variants are selected only by the two fixed constructors and
// validators. No public mode, supplied object, or cached wire reaches emission.
func buildActorLifecycleWitnessSourceV3(
	variant actorLifecycleWitnessVariantV3,
) (*ActorLifecycleWitnessNativeCandidateV3, error) {
	if variant != actorLifecycleWitnessFixed05V3 &&
		variant != actorLifecycleWitnessCoordinatorOwner07V3 {
		return nil, fmt.Errorf("Actor lifecycle witness v3 variant is absent")
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	unit := RuntimeTrustedUnitV1{
		Role: RuntimeTrustedRoleCoordinatorV1, Profile: RuntimeTrustedProfileKernelCombinedV1,
		Target: RuntimeTrustedTargetLinuxX64V1, GeneratorVersion: 3,
	}
	emitter := runtimeTrustedCoordinatorEmitterV1{
		gate: runtimeTrustedGateEmitterV1{labels: make(map[string]int)},
	}
	e := &emitter.gate
	x := runtimeTrustedSHA256X64EmitterV1{gate: e}
	var relocs []tobj.Reloc
	candidate := &ActorLifecycleWitnessNativeCandidateV3{}
	// Validate original saved RIP and the real retained frame before pushes or
	// any frame dereference. An unbound origin cannot initialize Memory.
	candidate.enterImmediate = actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R10V1, "fatal")
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 0)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	e.jne("fatal")
	actorLifecycleWitnessRequireIncomingE8V3(x, 0, "fatal")
	x.lea64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 8)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RSIV1)
	e.jne("fatal")
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64RSIV1, 63, "fatal")
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64R15V1)
	e.jne("fatal")
	e.code = append(e.code, 0x83, 0xff, 1) // Only real enter is available.
	e.jne("fatal")
	actorLifecycleWitnessSaveV3(x)
	e.code = append(e.code, 0xfc)
	x.mov64(runtimeTrustedX64R12V1, runtimeTrustedX64RSIV1)
	x.load64(runtimeTrustedX64RBPV1, runtimeTrustedX64RSPV1, 40)
	actorLifecycleWitnessOwnDataV3(x, &relocs)
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64R13V1, 63, "fatal")
	for offset := 0; offset < ActorLifecycleWitnessBytesV3; offset += 8 {
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, offset)
		actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, "fatal")
	}
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x.mov32Imm(runtimeTrustedX64R10V1, 1)
	appendRuntimeTrustedLockCmpxchgDispV1(x, true, runtimeTrustedX64R13V1, runtimeTrustedX64R10V1, 0)
	e.jne("fatal")
	emitter.requireProfileFieldV1(0, 1)
	emitter.requireProfileFieldV1(4, 256)
	emitter.requireProfileFieldV1(8, RuntimeTrustedProfileKernelCombinedV1)
	emitter.authorityCASV1(runtimeTrustedMemrtControlUnclaimedV1, runtimeTrustedMemrtControlClaimingV1)
	emitter.publishBootstrapIdentityV1(RuntimeTrustedProfileKernelCombinedV1)
	x.mov64(runtimeTrustedX64RSIV1, runtimeTrustedX64R12V1)
	initAt := emitter.providerCallV1(1)
	x.mov64(runtimeTrustedX64R14V1, runtimeTrustedX64RAXV1)
	emitter.verifyBootstrapHandoffV1()
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64R14V1)
	e.jne("enter_failed")
	actorLifecycleWitnessObserveMainV3(x, "fatal")
	actorLifecycleWitnessAuthorityFieldsV3(&emitter, true, "fatal")
	actorLifecycleWitnessCanonicalFieldsV3(x, "fatal")
	x.store64(runtimeTrustedX64R13V1, 40, runtimeTrustedX64R12V1)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 0)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, 0x0000000100000001)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x.store64(runtimeTrustedX64R13V1, 48, runtimeTrustedX64RAXV1)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 8)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, "fatal")
	x.store64(runtimeTrustedX64R13V1, 56, runtimeTrustedX64RAXV1)
	x.store64(runtimeTrustedX64R13V1, 64, runtimeTrustedX64RBPV1)
	appendRuntimeTrustedStoreDwordImmV1(
		x,
		runtimeTrustedX64R13V1,
		28,
		RuntimeTrustedProfileKernelCombinedV1,
	)
	actorLifecycleWitnessCheckFrameV3(x, "fatal")
	actorLifecycleWitnessAuthorityFieldsV3(&emitter, false, "fatal")
	actorLifecycleWitnessRequireTailZeroV3(x, "fatal")
	x.mov32Imm(runtimeTrustedX64RAXV1, 1)
	x.mov32Imm(runtimeTrustedX64R10V1, uint32(ActorLifecycleWitnessPublishedV3))
	appendRuntimeTrustedLockCmpxchgDispV1(x, true, runtimeTrustedX64R13V1, runtimeTrustedX64R10V1, 0)
	e.jne("fatal")
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	actorLifecycleWitnessRestoreReturnV3(x)

	e.label("enter_failed")
	x.mov64(runtimeTrustedX64R12V1, runtimeTrustedX64R14V1)
	emitter.storeLastStatusV1()
	emitter.authorityCASV1(
		runtimeTrustedMemrtControlClaimingV1,
		runtimeTrustedMemrtControlInitializationAbort,
	)
	x.mov32Imm(runtimeTrustedX64RAXV1, 1)
	x.mov32Imm(runtimeTrustedX64R10V1, uint32(actorLifecycleWitnessFailedV3))
	appendRuntimeTrustedLockCmpxchgDispV1(x, true, runtimeTrustedX64R13V1, runtimeTrustedX64R10V1, 0)
	e.jne("fatal")
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	actorLifecycleWitnessRestoreReturnV3(x)

	candidate.getterOffset = uint32(len(e.code))
	// Both real consumers have the same source-owned native prologue: five
	// pushes and32 bytes of scratch. At this E8, getterRSP+88 is the actual
	// retained frame. R12 must independently hold that same stack address.
	candidate.captureImmediate = actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 0)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64R10V1)
	e.je("getter_try_bind")
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	e.je("getter_origin_ok")
	e.label("getter_try_bind")
	candidate.bindImmediate = actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R10V1, "getter_origin_refuse")
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	e.jne("getter_origin_refuse")
	e.label("getter_origin_ok")
	actorLifecycleWitnessRequireIncomingE8V3(x, int(candidate.getterOffset), "getter_origin_refuse")
	x.lea64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, actorLifecycleWitnessGetterFrameDeltaV3)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1)
	e.jne("getter_origin_refuse")
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64R12V1, 63, "getter_origin_refuse")
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64R15V1)
	e.jne("getter_origin_refuse")
	actorLifecycleWitnessSaveV3(x)
	actorLifecycleWitnessOwnDataV3(x, &relocs)
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64R13V1, 63, "getter_refuse")
	actorLifecycleWitnessRequirePublicationV3(x, "getter_refuse")
	actorLifecycleWitnessObserveMainV3(x, "getter_refuse")
	actorLifecycleWitnessAuthorityFieldsV3(&emitter, false, "getter_refuse")
	actorLifecycleWitnessCanonicalFieldsV3(x, "getter_refuse")
	x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 28)
	x.mov32Imm(runtimeTrustedX64RDXV1, RuntimeTrustedProfileKernelCombinedV1)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("getter_refuse")
	actorLifecycleWitnessCheckFrameV3(x, "getter_refuse")
	// Read the entry gate's actual RX literal; a caller cannot supply an
	// expected publication continuation through RW witness Data.
	at := len(e.code)
	e.code = append(e.code, 0x48, 0x8b, 0x05)
	e.code = binary.LittleEndian.AppendUint32(e.code,
		uint32(int32(candidate.enterImmediate)-int32(at+7)))
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, "getter_refuse")
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, 64)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("getter_refuse")
	actorLifecycleWitnessRequireTailZeroV3(x, "getter_refuse")
	actorLifecycleWitnessAuthorityFieldsV3(&emitter, false, "getter_refuse")
	actorLifecycleWitnessCheckFrameV3(x, "getter_refuse")
	actorLifecycleWitnessRequirePublicationV3(x, "getter_refuse")
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1)
	actorLifecycleWitnessRestoreReturnV3(x)
	e.label("getter_refuse")
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	actorLifecycleWitnessRestoreReturnV3(x)
	e.label("getter_origin_refuse")
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	e.code = append(e.code, 0xc3)

	actorLifecycleWitnessAttachedGetterV3(&emitter, &relocs, candidate,
		actorLifecycleWitnessGetterFrameDeltaV3, "attached_bind", &candidate.attachedBindImmediate,
		&candidate.attachedBindGetterOffset, true)
	// The exact coordinator -> reactor -> owner CALL stack still derives184.
	// Its parent main is attached. It must not use the preattach R15zero rule.
	actorLifecycleWitnessAttachedGetterV3(&emitter, &relocs, candidate,
		actorLifecycleDeadlineOwnerWitnessFrameDeltaV3, "deadline_getter", &candidate.deadlineImmediate,
		&candidate.deadlineGetterOffset, false)
	actorLifecycleWitnessDeadlineLiveGetterV3(&emitter, &relocs, candidate)
	if variant == actorLifecycleWitnessCoordinatorOwner07V3 {
		actorLifecycleWitnessCoordinatorOwnerLiveGetterV3(&emitter, &relocs, candidate)
	}

	// ManifestV1 requires a real private freeze-helper CALL and the evidence
	// stop instruction. Retain both behind an unconditional refusal, as V2
	// does. Neither operation is reachable from either admitted native entry.
	e.label("unavailable_terminal")
	e.jmp("fatal")
	emitter.freezeCallV1()
	appendRuntimeEvidenceStopBlockV1(&e.code, &unit)
	e.jmp("fatal")
	e.label("fatal")
	diagnosticAt := e.appendFatalBytesV1(len(runtimeTrustedCoordinatorDiagnosticV1))
	e.label("coordinator_sha256")
	shaCode, err := buildRuntimeTrustedSHA256V1()
	if err != nil {
		return nil, err
	}
	e.code = append(e.code, shaCode...)
	if err := e.patch(); err != nil {
		return nil, err
	}
	coordinatorContract, coordinatorABI := runtimeTrustedCoordinatorEntryDigestsV1()
	providerContract, providerABI := runtimeTrustedProviderEntryDigestsV1()
	getterContract, getterABI := ActorLifecycleWitnessGetterDigestsV3()
	deadlineContract, deadlineABI := ActorLifecycleDeadlineOwnerWitnessGetterDigestsV3()
	attachedContract, attachedABI := ActorLifecycleAttachedBindWitnessGetterDigestsV3()
	liveContract, liveABI := ActorLifecycleDeadlineLiveWitnessGetterDigestsV3()
	relocs = append(
		relocs,
		tobj.Reloc{Kind: tobj.RelocCallRel32, At: initAt, Name: "__rtm_memrt_provider_entry_v1"},
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(diagnosticAt),
			Name: actorLifecycleWitnessDiagnosticSymbolV3,
		},
	)
	unit.Object = &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_lifecycle_coordinator",
		CompilerVersion:    "tetra-actor-lifecycle-witness-native-candidate-v3",
		RequirementProfile: &profile,
		Code:               e.code,
		Data: append(
			make([]byte, ActorLifecycleWitnessBytesV3),
			[]byte(runtimeTrustedCoordinatorDiagnosticV1)...),
		Symbols: []tobj.Symbol{
			{Name: "__rtm_lifecycle_coordinator_entry_v1", Section: tobj.SymbolSectionCodeV1,
				HasSignature: true, ParamSlots: 2, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: coordinatorContract,
				HasCallABIDigest: true, CallABIDigest: coordinatorABI},
			{Name: ActorLifecycleWitnessGetterSymbolV3, Section: tobj.SymbolSectionCodeV1,
				Offset: candidate.getterOffset, HasSignature: true, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: getterContract,
				HasCallABIDigest: true, CallABIDigest: getterABI},
			{Name: ActorLifecycleDeadlineOwnerWitnessGetterSymbolV3, Section: tobj.SymbolSectionCodeV1,
				Offset: candidate.deadlineGetterOffset, HasSignature: true, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: deadlineContract,
				HasCallABIDigest: true, CallABIDigest: deadlineABI},
			{Name: ActorLifecycleAttachedBindWitnessGetterSymbolV3, Section: tobj.SymbolSectionCodeV1,
				Offset: candidate.attachedBindGetterOffset, HasSignature: true, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: attachedContract,
				HasCallABIDigest: true, CallABIDigest: attachedABI},
			{Name: ActorLifecycleDeadlineLiveWitnessGetterSymbolV3, Section: tobj.SymbolSectionCodeV1,
				Offset: candidate.deadlineLiveGetterOffset, HasSignature: true, ReturnSlots: 1,
				HasContractDigest: true, ContractDigest: liveContract,
				HasCallABIDigest: true, CallABIDigest: liveABI},
			{Name: ActorLifecycleWitnessDataSymbolV3, Section: tobj.SymbolSectionDataV1},
			{Name: actorLifecycleWitnessDiagnosticSymbolV3, Section: tobj.SymbolSectionDataV1,
				Offset: ActorLifecycleWitnessBytesV3},
		},
		Relocs: relocs,
	}
	if variant == actorLifecycleWitnessCoordinatorOwner07V3 {
		contract, callABI := ActorLifecycleCoordinatorOwnerLiveWitnessGetterDigestsV3()
		// ModuleForRoleV1 remains exact. The complete source variant has its
		// own compiler identity and freshly derived whole-wire provenance.
		unit.Object.CompilerVersion = actorLifecycleCoordinatorOwnerWitnessCompilerVersionV3
		dataSymbols := append([]tobj.Symbol(nil), unit.Object.Symbols[len(unit.Object.Symbols)-2:]...)
		unit.Object.Symbols = append(unit.Object.Symbols[:len(unit.Object.Symbols)-2], tobj.Symbol{
			Name:              ActorLifecycleCoordinatorOwnerLiveWitnessGetterSymbolV3,
			Section:           tobj.SymbolSectionCodeV1,
			Offset:            candidate.coordinatorOwnerLiveGetterOffset,
			HasSignature:      true,
			ReturnSlots:       1,
			HasContractDigest: true,
			ContractDigest:    contract,
			HasCallABIDigest:  true,
			CallABIDigest:     callABI,
		})
		unit.Object.Symbols = append(unit.Object.Symbols, dataSymbols...)
	}
	unit.ClosedTargets = []RuntimeTrustedClosedTargetV1{
		{Namespace: 1, RelocKindMask: 1 << 7, Name: ActorLifecycleWitnessDataSymbolV3, UseMask: 4},
		{Namespace: 1, RelocKindMask: 1 << 7, Name: actorLifecycleWitnessDiagnosticSymbolV3, UseMask: 4},
		{Namespace: 2, RelocKindMask: 1, Name: "__rtm_memrt_provider_entry_v1", UseMask: 1,
			ContractDigest: providerContract, CallABIDigest: providerABI},
	}
	sortRuntimeTrustedClosedTargetsV1(unit.ClosedTargets)
	unit.Sites = emitter.sites
	if _, err := tobj.MarshalObject(unit.Object); err != nil {
		return nil, fmt.Errorf("Actor lifecycle witness v3 object: %w", err)
	}
	candidate.unit = unit
	return candidate, nil
}

func actorLifecycleCoordinatorOwnerLiveReturnSymbolsV3() (
	symbols [actorLifecycleCoordinatorOwnerLiveContinuationCountV3]string,
) {
	return [actorLifecycleCoordinatorOwnerLiveContinuationCountV3]string{
		"__rtm_actor_coordinator_owner_live_begin_return_v3",
		"__rtm_actor_coordinator_owner_live_end_return_v3",
		"__tetra_actor_deadline_coordinator_bind_live_begin_return_v3",
		"__tetra_actor_deadline_coordinator_bind_live_end_return_v3",
	}
}

// Only the actual one-use issuer and Kernel binder can call this source. All
// four origins must be complete before any source read. The current parent
// identity is derived from native FS/PID/TID and the exact bound Global rows;
// a retained RW frame and a caller's R12 are never used as fresh authority.
func actorLifecycleWitnessCoordinatorOwnerLiveGetterV3(emitter *runtimeTrustedCoordinatorEmitterV1,
	relocs *[]tobj.Reloc, candidate *ActorLifecycleWitnessNativeCandidateV3,
) {
	x, g := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}, &emitter.gate
	const originBad, bad = "coordinator_owner_live_origin_refuse", "coordinator_owner_live_refuse"
	candidate.coordinatorOwnerLiveGetterOffset = uint32(len(g.code))
	x.xor32(runtimeTrustedX64R8V1, runtimeTrustedX64R8V1)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 0)
	for index, name := range actorLifecycleCoordinatorOwnerLiveReturnSymbolsV3() {
		at := actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
		candidate.coordinatorOwnerLiveContinuations[index] =
			ActorLifecycleCoordinatorOwnerLiveContinuationSiteV3{
				name,
				at,
			}
		actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R10V1, originBad)
		// Reject every duplicate gate, including two that do not match this call.
		for previous := 0; previous < index; previous++ {
			actorLifecycleWitnessReadImmediateV3(x, runtimeTrustedX64RDXV1,
				candidate.coordinatorOwnerLiveContinuations[previous].ImmediateOffset)
			appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64R10V1, runtimeTrustedX64RDXV1)
			g.je(originBad)
		}
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
		next := fmt.Sprintf("coordinator_owner_live_origin_next_%d", index)
		g.jne(next)
		actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64R8V1, originBad)
		x.mov32Imm(runtimeTrustedX64R8V1, uint32(index+1))
		g.label(next)
	}
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R8V1, originBad)
	x.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	actorLifecycleWitnessRequireIncomingE8V3(
		x,
		int(candidate.coordinatorOwnerLiveGetterOffset),
		originBad,
	)
	actorLifecycleWitnessReadImmediateV3(x, runtimeTrustedX64R10V1, candidate.attachedGlobalImmediate)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R10V1,
		runtimeabi.KernelRuntimeGlobalBytesV1,
		64,
		originBad,
	)
	x.mov64(runtimeTrustedX64R11V1, runtimeTrustedX64R10V1)
	actorLifecycleWitnessReadImmediateV3(
		x,
		runtimeTrustedX64R10V1,
		candidate.deadlineLiveCaptureImmediate,
	)
	actorLifecycleWitnessSpanV3(x, runtimeTrustedX64R10V1, 128, 64, originBad)
	x.mov64(runtimeTrustedX64RSIV1, runtimeTrustedX64R10V1)
	actorLifecycleWitnessReadImmediateV3(x, runtimeTrustedX64RAXV1, candidate.enterImmediate)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, originBad)
	actorLifecycleWitnessSaveV3(x)
	x.sub64Imm32(runtimeTrustedX64RSPV1, 64)
	x.mov64(runtimeTrustedX64RBPV1, runtimeTrustedX64R11V1)
	x.mov64(runtimeTrustedX64R12V1, runtimeTrustedX64RSIV1)
	actorLifecycleWitnessOwnDataV3(x, relocs)
	actorLifecycleWitnessSpanV3(x, runtimeTrustedX64R13V1, 128, 64, bad)
	actorLifecycleWitnessSpanV3(x, runtimeTrustedX64RSPV1, 112, 8, bad)
	for index, pair := range []struct{ first, firstBytes, second, secondBytes int }{
		{runtimeTrustedX64RBPV1, runtimeabi.KernelRuntimeGlobalBytesV1, runtimeTrustedX64R12V1, 128},
		{runtimeTrustedX64RBPV1, runtimeabi.KernelRuntimeGlobalBytesV1, runtimeTrustedX64R13V1, 128},
		{runtimeTrustedX64R12V1, 128, runtimeTrustedX64R13V1, 128},
		{runtimeTrustedX64RBPV1, runtimeabi.KernelRuntimeGlobalBytesV1, runtimeTrustedX64RSPV1, 112},
		{runtimeTrustedX64R12V1, 128, runtimeTrustedX64RSPV1, 112},
		{runtimeTrustedX64R13V1, 128, runtimeTrustedX64RSPV1, 112},
	} {
		actorLifecycleWitnessDisjointV3(x, pair.first, pair.firstBytes, pair.second, pair.secondBytes,
			bad, fmt.Sprintf("coordinator_owner_live_preflight_%d", index))
	}
	for pass := 0; pass < 2; pass++ {
		actorLifecycleWitnessRequirePublicationV3(x, bad)
		actorLifecycleWitnessObserveMainV3(x, bad)
		actorLifecycleWitnessAuthorityFieldsV3(emitter, false, bad)
		actorLifecycleWitnessCanonicalFieldsV3(x, bad)
		actorLifecycleWitnessAttachedPublicationFieldsV3(x, candidate.enterImmediate, bad)
		actorLifecycleWitnessCoordinatorOwnerScalarsV3(x, bad)
		actorLifecycleWitnessCoordinatorOwnerParentV3(
			x,
			bad,
			fmt.Sprintf("coordinator_owner_live_%d", pass),
		)
	}
	// A last full acquire/publication check does not seal the returned RW bytes.
	actorLifecycleWitnessAuthorityFieldsV3(emitter, false, bad)
	actorLifecycleWitnessRequirePublicationV3(x, bad)
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1)
	g.jmp("coordinator_owner_live_return")
	g.label(bad)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	g.label("coordinator_owner_live_return")
	x.add64Imm32(runtimeTrustedX64RSPV1, 64)
	actorLifecycleWitnessRestoreReturnV3(x)
	g.label(originBad)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	g.code = append(g.code, 0xc3)
	candidate.coordinatorOwnerLiveEndOffset = uint32(len(g.code))
}

func actorLifecycleWitnessCoordinatorOwnerScalarsV3(
	x runtimeTrustedSHA256X64EmitterV1,
	failure string,
) {
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R12V1, 0, 2, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64RBPV1, 0, 0, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64RBPV1, 144, 15, failure)
	for _, field := range []struct{ at, other, otherAt int }{
		{16, runtimeTrustedX64RBPV1, -1}, {40, runtimeTrustedX64R13V1, -1},
		{48, runtimeTrustedX64R13V1, 8}, {56, runtimeTrustedX64R13V1, 16},
		{80, runtimeTrustedX64R13V1, 48}, {88, runtimeTrustedX64R13V1, 56},
	} {
		actorLifecycleWitnessDeadlineLiveSameV3(
			x,
			runtimeTrustedX64R12V1,
			field.at,
			field.other,
			field.otherAt,
			failure,
		)
	}
	x.lea64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
	)
	x.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1,
	)
	actorLifecycleWitnessDeadlineLiveSameV3(
		x,
		runtimeTrustedX64R12V1,
		24,
		runtimeTrustedX64R10V1,
		-1,
		failure,
	)
	actorLifecycleWitnessDeadlineLiveSameV3(
		x,
		runtimeTrustedX64R12V1,
		32,
		runtimeTrustedX64R11V1,
		-1,
		failure,
	)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R13V1, 48, 0x0000000100000001, failure)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 56)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 72)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	x.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBXV1)
	x.rex(true, 0, 0, runtimeTrustedX64RDXV1)
	x.gate.code = append(x.gate.code, 0xc1, 0xe2, 32)
	x.rex(true, runtimeTrustedX64RDXV1, 0, runtimeTrustedX64RAXV1)
	x.gate.code = append(x.gate.code, 0x09, 0xd0)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R12V1, 120)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessCoordinatorOwnerParentV3(
	x runtimeTrustedSHA256X64EmitterV1,
	failure, suffix string,
) {
	g := x.gate
	x.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
	)
	x.lea64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64R15V1, runtimeTrustedX64R9V1)
	g.jne(failure)
	x.mov32Imm(runtimeTrustedX64RAXV1, 158)
	x.mov32Imm(runtimeTrustedX64RDIV1, 0x1003)
	x.lea64(runtimeTrustedX64RSIV1, runtimeTrustedX64RSPV1, 0)
	g.code = append(g.code, 0x0f, 0x05)
	actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64R10V1, runtimeTrustedX64RSPV1, 0)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R10V1,
		runtimeabi.MemrtTLSSlotBytesV1,
		runtimeabi.MemrtTLSSlotAlignV1,
		failure,
	)
	for index, pair := range []struct{ base, extent int }{
		{runtimeTrustedX64RBPV1, runtimeabi.KernelRuntimeGlobalBytesV1},
		{runtimeTrustedX64R12V1, 128}, {runtimeTrustedX64R13V1, 128}, {runtimeTrustedX64RSPV1, 112},
	} {
		actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R10V1, runtimeabi.MemrtTLSSlotBytesV1,
			pair.base, pair.extent, failure, fmt.Sprintf("%s_tls_%d", suffix, index))
	}
	for _, field := range []struct {
		base, at int
		value    uint32
	}{
		{runtimeTrustedX64R8V1, 0, 1}, {
			runtimeTrustedX64R8V1,
			4,
			192,
		}, {runtimeTrustedX64R8V1, 8, 4}, {runtimeTrustedX64R8V1, 12, 1},
		{runtimeTrustedX64R9V1, 76, 1}, {runtimeTrustedX64R9V1, 80, 192}, {runtimeTrustedX64R9V1, 84, 0},
	} {
		x.load32(runtimeTrustedX64RAXV1, field.base, field.at)
		x.mov32Imm(runtimeTrustedX64RDXV1, field.value)
		appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	for _, field := range []struct {
		base, at int
		value    uint64
	}{
		{runtimeTrustedX64R8V1, 16, 0}, {runtimeTrustedX64R8V1, 24, 1}, {runtimeTrustedX64R8V1, 72, 1}, {
			runtimeTrustedX64R8V1,
			184,
			0,
		},
		{runtimeTrustedX64R9V1, 24, 1},
	} {
		actorLifecycleWitnessDeadlineLiveWordV3(x, field.base, field.at, field.value, failure)
	}
	for _, field := range []struct{ base, at, other, otherAt int }{
		{
			runtimeTrustedX64R8V1,
			32,
			runtimeTrustedX64R13V1,
			32,
		}, {runtimeTrustedX64R8V1, 40, runtimeTrustedX64R10V1, -1},
		{
			runtimeTrustedX64R8V1,
			56,
			runtimeTrustedX64R15V1,
			-1,
		}, {runtimeTrustedX64R8V1, 64, runtimeTrustedX64R12V1, 80},
		{
			runtimeTrustedX64R9V1,
			0,
			runtimeTrustedX64R15V1,
			-1,
		}, {runtimeTrustedX64R9V1, 8, runtimeTrustedX64RBPV1, -1},
		{runtimeTrustedX64R9V1, 16, runtimeTrustedX64R8V1, -1}, {
			runtimeTrustedX64R9V1,
			88,
			runtimeTrustedX64R12V1,
			80,
		},
	} {
		actorLifecycleWitnessDeadlineLiveSameV3(
			x,
			field.base,
			field.at,
			field.other,
			field.otherAt,
			failure,
		)
	}
	for _, field := range []struct {
		fs        uint32
		other, at int
	}{
		{0, runtimeTrustedX64R10V1, -1}, {16, runtimeTrustedX64R9V1, 24}, {
			24,
			runtimeTrustedX64R12V1,
			80,
		}, {32, runtimeTrustedX64R15V1, -1},
		{8, runtimeTrustedX64R8V1, 48}, {8, runtimeTrustedX64R9V1, 56}, {368, runtimeTrustedX64R8V1, 176},
	} {
		actorLifecycleWitnessFSWordV3(x, field.fs)
		actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
		if field.at < 0 {
			x.mov64(runtimeTrustedX64RDXV1, field.other)
		} else {
			x.load64(runtimeTrustedX64RDXV1, field.other, field.at)
		}
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
}

func actorLifecycleDeadlineLiveReturnSymbolsV3() (
	symbols [actorLifecycleDeadlineLiveContinuationCountV3]string,
) {
	return [actorLifecycleDeadlineLiveContinuationCountV3]string{
		"__tetra_kernel_deadline_internal_owner_live_create_end_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_control_admit_begin_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_control_admit_end_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_timer_admit_begin_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_timer_admit_end_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_verify_begin_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_verify_end_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_quiesce_begin_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_quiesce_end_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_retire_begin_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_retire_end_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_source_get_begin_return_candidate_v2",
		"__tetra_kernel_deadline_internal_owner_live_source_get_end_return_candidate_v2",
	}
}

// This cold-only accessor does not derive authority from a retained RW frame.
// All thirteen fixed E8 gates and exact Data gates must be bound before any
// source read. A partial constructor inventory refuses. The issued owner keeps
// operation controls, sequence/CAS, resource census and clone-join ownership.
func actorLifecycleWitnessDeadlineLiveGetterV3(emitter *runtimeTrustedCoordinatorEmitterV1,
	relocs *[]tobj.Reloc, candidate *ActorLifecycleWitnessNativeCandidateV3,
) {
	x, g := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}, &emitter.gate
	const originBad, bad = "deadline_live_origin_refuse", "deadline_live_refuse"
	candidate.deadlineLiveGetterOffset = uint32(len(g.code))
	x.xor32(runtimeTrustedX64R8V1, runtimeTrustedX64R8V1)
	x.xor32(runtimeTrustedX64R9V1, runtimeTrustedX64R9V1)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 0)
	for index, name := range actorLifecycleDeadlineLiveReturnSymbolsV3() {
		next := fmt.Sprintf("deadline_live_origin_next_%02d", index)
		at := actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
		candidate.deadlineLiveContinuations[index] = ActorLifecycleDeadlineLiveContinuationSiteV3{
			name,
			at,
		}
		actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R10V1, originBad)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
		g.jne(next)
		// Ambiguous aliases of the actual saved continuation grant no phase.
		actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64R8V1, originBad)
		x.mov32Imm(runtimeTrustedX64R8V1, uint32(index+1))
		x.mov64(runtimeTrustedX64R9V1, runtimeTrustedX64R10V1)
		g.label(next)
	}
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R8V1, originBad)
	x.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64R9V1)
	actorLifecycleWitnessRequireIncomingE8V3(x, int(candidate.deadlineLiveGetterOffset), originBad)
	actorLifecycleWitnessReadImmediateV3(x, runtimeTrustedX64R10V1, candidate.attachedGlobalImmediate)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R10V1,
		runtimeabi.KernelRuntimeGlobalBytesV1,
		64,
		originBad,
	)
	x.mov64(runtimeTrustedX64R11V1, runtimeTrustedX64R10V1)
	candidate.deadlineLiveCloneImmediate = actorLifecycleWitnessOriginImmediateV3(
		x,
		runtimeTrustedX64R10V1,
	)
	x.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R10V1)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64RDIV1,
		actorLifecycleDeadlineLiveCloneBytesV3,
		64,
		originBad,
	)
	x.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64RDIV1)
	x.sub64Imm32(runtimeTrustedX64R10V1, 192)
	g.jb(originBad)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R10V1,
		actorLifecycleDeadlineLiveOuterBytesV3,
		64,
		originBad,
	)
	candidate.deadlineLiveCaptureImmediate = actorLifecycleWitnessOriginImmediateV3(
		x,
		runtimeTrustedX64R10V1,
	)
	x.mov64(runtimeTrustedX64RSIV1, runtimeTrustedX64R10V1)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64RSIV1,
		actorLifecycleDeadlineLiveCapturedHeaderBytesV3,
		64,
		originBad,
	)
	actorLifecycleWitnessReadImmediateV3(x, runtimeTrustedX64RAXV1, candidate.enterImmediate)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, originBad)
	actorLifecycleWitnessSaveV3(x)
	x.sub64Imm32(runtimeTrustedX64RSPV1, 64)
	x.store64(runtimeTrustedX64RSPV1, 8, runtimeTrustedX64R8V1)
	x.mov64(runtimeTrustedX64RBPV1, runtimeTrustedX64R11V1)
	x.mov64(runtimeTrustedX64R14V1, runtimeTrustedX64RDIV1)
	x.mov64(runtimeTrustedX64R12V1, runtimeTrustedX64RSIV1)
	actorLifecycleWitnessOwnDataV3(x, relocs)
	actorLifecycleWitnessSpanV3(x, runtimeTrustedX64R13V1, 128, 64, bad)
	x.lea64(runtimeTrustedX64R10V1, runtimeTrustedX64R14V1, -192)
	// Validate all physical source and private-stack separation before reads.
	for index, pair := range []struct{ first, firstBytes, second, secondBytes int }{
		{
			runtimeTrustedX64RBPV1,
			runtimeabi.KernelRuntimeGlobalBytesV1,
			runtimeTrustedX64R10V1,
			actorLifecycleDeadlineLiveOuterBytesV3,
		},
		{runtimeTrustedX64RBPV1, runtimeabi.KernelRuntimeGlobalBytesV1, runtimeTrustedX64R12V1, 128},
		{runtimeTrustedX64RBPV1, runtimeabi.KernelRuntimeGlobalBytesV1, runtimeTrustedX64R13V1, 128},
		{runtimeTrustedX64R10V1, actorLifecycleDeadlineLiveOuterBytesV3, runtimeTrustedX64R12V1, 128},
		{runtimeTrustedX64R10V1, actorLifecycleDeadlineLiveOuterBytesV3, runtimeTrustedX64R13V1, 128},
		{runtimeTrustedX64R12V1, 128, runtimeTrustedX64R13V1, 128},
		{runtimeTrustedX64RBPV1, runtimeabi.KernelRuntimeGlobalBytesV1, runtimeTrustedX64RSPV1, 112},
		{runtimeTrustedX64R10V1, actorLifecycleDeadlineLiveOuterBytesV3, runtimeTrustedX64RSPV1, 112},
		{runtimeTrustedX64R12V1, 128, runtimeTrustedX64RSPV1, 112},
		{runtimeTrustedX64R13V1, 128, runtimeTrustedX64RSPV1, 112},
	} {
		actorLifecycleWitnessDisjointV3(x, pair.first, pair.firstBytes, pair.second, pair.secondBytes,
			bad, fmt.Sprintf("deadline_live_preflight_%02d", index))
	}
	for pass := 0; pass < 2; pass++ {
		suffix := fmt.Sprintf("deadline_live_%d", pass)
		actorLifecycleWitnessRequirePublicationV3(x, bad)
		actorLifecycleWitnessDeadlineLiveObserveV3(x, bad)
		actorLifecycleWitnessAuthorityFieldsV3(emitter, false, bad)
		actorLifecycleWitnessCanonicalFieldsV3(x, bad)
		actorLifecycleWitnessAttachedPublicationFieldsV3(x, candidate.enterImmediate, bad)
		actorLifecycleWitnessDeadlineLiveScalarsV3(x, bad)
		actorLifecycleWitnessDeadlineLiveCallerV3(x, bad, suffix)
	}
	// Final full protected acquire and publication recheck. The returned RW
	// pointer still has a late mutation/QUIESCING race; it is not a seal.
	actorLifecycleWitnessAuthorityFieldsV3(emitter, false, bad)
	actorLifecycleWitnessRequirePublicationV3(x, bad)
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1)
	g.jmp("deadline_live_return")
	g.label(bad)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	g.label("deadline_live_return")
	x.add64Imm32(runtimeTrustedX64RSPV1, 64)
	actorLifecycleWitnessRestoreReturnV3(x)
	g.label(originBad)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	g.code = append(g.code, 0xc3)
	candidate.deadlineLiveEndOffset = uint32(len(g.code))
}

func actorLifecycleWitnessDeadlineLiveWordV3(
	x runtimeTrustedSHA256X64EmitterV1,
	base, at int,
	value uint64,
	failure string,
) {
	x.load64(runtimeTrustedX64RAXV1, base, at)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, value)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessDeadlineLiveSameV3(x runtimeTrustedSHA256X64EmitterV1,
	base, at, other, otherAt int, failure string,
) {
	x.load64(runtimeTrustedX64RAXV1, base, at)
	if otherAt == -1 {
		x.mov64(runtimeTrustedX64RDXV1, other)
	} else {
		x.load64(runtimeTrustedX64RDXV1, other, otherAt)
	}
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessDeadlineLiveObserveV3(
	x runtimeTrustedSHA256X64EmitterV1,
	failure string,
) {
	x.mov32Imm(runtimeTrustedX64RAXV1, 39)
	x.gate.code = append(x.gate.code, 0x0f, 0x05)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
	x.gate.js(failure)
	x.gate.je(failure)
	x.mov64(runtimeTrustedX64RBXV1, runtimeTrustedX64RAXV1)
	x.store64(runtimeTrustedX64RSPV1, 16, runtimeTrustedX64RAXV1)
	x.mov32Imm(runtimeTrustedX64RAXV1, 186)
	x.gate.code = append(x.gate.code, 0x0f, 0x05)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
	x.gate.js(failure)
	x.gate.je(failure)
	x.store64(runtimeTrustedX64RSPV1, 24, runtimeTrustedX64RAXV1)
}

func actorLifecycleWitnessDeadlineLiveScalarsV3(
	x runtimeTrustedSHA256X64EmitterV1,
	failure string,
) {
	// R12 is the exact bound capture header, never its frame or Runtime pointer.
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R12V1, 0, 2, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64RBPV1, 0, 0, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64RBPV1, 144, 15, failure)
	for _, field := range []struct{ at, other, otherAt int }{
		{16, runtimeTrustedX64RBPV1, -1}, {40, runtimeTrustedX64R13V1, -1},
		{48, runtimeTrustedX64R13V1, 8}, {56, runtimeTrustedX64R13V1, 16},
		{80, runtimeTrustedX64R13V1, 48}, {88, runtimeTrustedX64R13V1, 56},
	} {
		actorLifecycleWitnessDeadlineLiveSameV3(
			x,
			runtimeTrustedX64R12V1,
			field.at,
			field.other,
			field.otherAt,
			failure,
		)
	}
	x.lea64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
	)
	x.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1,
	)
	actorLifecycleWitnessDeadlineLiveSameV3(
		x,
		runtimeTrustedX64R12V1,
		24,
		runtimeTrustedX64R10V1,
		-1,
		failure,
	)
	actorLifecycleWitnessDeadlineLiveSameV3(
		x,
		runtimeTrustedX64R12V1,
		32,
		runtimeTrustedX64R11V1,
		-1,
		failure,
	)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R13V1, 48, 0x0000000100000001, failure)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 56)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	x.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBXV1)
	x.rex(true, 0, 0, runtimeTrustedX64RDXV1)
	x.gate.code = append(x.gate.code, 0xc1, 0xe2, 32)
	x.rex(true, runtimeTrustedX64RDXV1, 0, runtimeTrustedX64RAXV1)
	x.gate.code = append(x.gate.code, 0x09, 0xd0)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R12V1, 120)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
	actorLifecycleWitnessDeadlineLiveSameV3(
		x,
		runtimeTrustedX64R14V1,
		-16,
		runtimeTrustedX64R12V1,
		120,
		failure,
	)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, -64, 2, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(
		x,
		runtimeTrustedX64R14V1,
		-56,
		actorLifecycleDeadlineLiveActivationV3,
		failure,
	)
	actorLifecycleWitnessDeadlineLiveWordV3(
		x,
		runtimeTrustedX64R14V1,
		-48,
		actorLifecycleDeadlineLiveContextV3,
		failure,
	)
	actorLifecycleWitnessDeadlineLiveSameV3(
		x,
		runtimeTrustedX64R14V1,
		-32,
		runtimeTrustedX64R12V1,
		-1,
		failure,
	)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, -8, 0, failure)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 72)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	actorLifecycleWitnessDeadlineLiveSameV3(
		x,
		runtimeTrustedX64R14V1,
		-40,
		runtimeTrustedX64R12V1,
		72,
		failure,
	)
	x.load64(runtimeTrustedX64R10V1, runtimeTrustedX64R12V1, 96)
	actorLifecycleWitnessSpanV3(x, runtimeTrustedX64R10V1, 8192, 4096, failure)
	actorLifecycleWitnessDeadlineLiveSameV3(
		x,
		runtimeTrustedX64RBPV1,
		48,
		runtimeTrustedX64R10V1,
		-1,
		failure,
	)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64RBPV1, 56, 8192, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64RBPV1, 64, 1, failure)
	x.lea64(runtimeTrustedX64R10V1, runtimeTrustedX64R10V1, 4096)
	actorLifecycleWitnessDeadlineLiveSameV3(
		x,
		runtimeTrustedX64R14V1,
		-24,
		runtimeTrustedX64R10V1,
		-1,
		failure,
	)
	for _, field := range []struct{ at, otherAt int }{
		{-184, 72},
		{-176, -56},
		{-168, -48},
		{-160, -24},
	} {
		other := runtimeTrustedX64R14V1
		if field.otherAt == 72 {
			other = runtimeTrustedX64R12V1
		}
		actorLifecycleWitnessDeadlineLiveSameV3(
			x,
			runtimeTrustedX64R14V1,
			field.at,
			other,
			field.otherAt,
			failure,
		)
	}
}

func actorLifecycleWitnessDeadlineLiveCallerV3(
	x runtimeTrustedSHA256X64EmitterV1,
	failure, suffix string,
) {
	g := x.gate
	x.load64(runtimeTrustedX64R8V1, runtimeTrustedX64RSPV1, 8)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 24)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	g.jne(suffix + "_child")
	for _, index := range []uint32{1, 6, 7} {
		x.mov32Imm(runtimeTrustedX64RDXV1, index)
		appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
		g.je(suffix + "_parent")
	}
	x.mov32Imm(runtimeTrustedX64RDXV1, 10)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	g.jb(failure)
	g.label(suffix + "_parent")
	actorLifecycleWitnessDeadlineLiveParentV3(x, failure, suffix)
	x.load64(runtimeTrustedX64R8V1, runtimeTrustedX64RSPV1, 8)
	x.mov32Imm(runtimeTrustedX64RDXV1, 1)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	g.je(suffix + "_create")
	actorLifecycleWitnessDeadlineLiveCloneV3(x, false, failure, suffix+"_parent_clone")
	g.jmp(suffix + "_done")
	g.label(suffix + "_create")
	// create_end occurs before owner issuance and clone/ThreadStart writes.
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, -192, 1, failure)
	g.jmp(suffix + "_done")
	g.label(suffix + "_child")
	x.mov32Imm(runtimeTrustedX64RDXV1, 2)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	g.jb(failure)
	x.mov32Imm(runtimeTrustedX64RDXV1, 10)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	g.ja(failure)
	g.je(failure)
	actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64R15V1, failure)
	x.mov32Imm(runtimeTrustedX64RAXV1, 158)
	x.mov32Imm(runtimeTrustedX64RDIV1, 0x1003)
	x.lea64(runtimeTrustedX64RSIV1, runtimeTrustedX64RSPV1, 0)
	g.code = append(g.code, 0x0f, 0x05)
	actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 0)
	actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	actorLifecycleWitnessDeadlineLiveCloneV3(x, true, failure, suffix+"_child_clone")
	g.label(suffix + "_done")
}

func actorLifecycleWitnessDeadlineLivePhaseV3(x runtimeTrustedSHA256X64EmitterV1,
	base, at int, values []uint64, failure, accepted string,
) {
	for _, value := range values {
		x.load64(runtimeTrustedX64RAXV1, base, at)
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, value)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		x.gate.je(accepted)
	}
	x.gate.jmp(failure)
	x.gate.label(accepted)
}

func actorLifecycleWitnessDeadlineLiveCloneV3(
	x runtimeTrustedSHA256X64EmitterV1,
	child bool,
	failure, suffix string,
) {
	g := x.gate
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, 160, uint64(64)<<32|1, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, 168, uint64(64)<<32|2, failure)
	for _, pair := range [][2]int{{176, -56}, {184, -24}, {192, -48}} {
		actorLifecycleWitnessDeadlineLiveSameV3(
			x,
			runtimeTrustedX64R14V1,
			pair[0],
			runtimeTrustedX64R14V1,
			pair[1],
			failure,
		)
	}
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, 200, 0, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, 48, 2, failure)
	x.load64(runtimeTrustedX64R8V1, runtimeTrustedX64RSPV1, 8)
	x.mov32Imm(runtimeTrustedX64RDXV1, 10)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	g.ja(suffix + "_joined")
	g.je(suffix + "_joined")
	actorLifecycleWitnessDeadlineLivePhaseV3(
		x,
		runtimeTrustedX64R14V1,
		0,
		[]uint64{2, 3},
		failure,
		suffix+"_live_phase",
	)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, 56, 0, failure)
	x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1, 20)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	g.je(failure)
	x.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R14V1, 28)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	g.jne(failure)
	if child {
		x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, 24)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	x.mov32Imm(runtimeTrustedX64RDXV1, 6)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	g.jb(suffix + "_admit")
	x.mov32Imm(runtimeTrustedX64RDXV1, 8)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	g.ja(suffix + "_quiesce")
	g.je(suffix + "_quiesce")
	actorLifecycleWitnessDeadlineLivePhaseV3(
		x,
		runtimeTrustedX64R14V1,
		-192,
		[]uint64{1, 2, 4},
		failure,
		suffix+"_verify_phase",
	)
	g.jmp(suffix + "_done")
	g.label(suffix + "_admit")
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, -192, 1, failure)
	g.jmp(suffix + "_done")
	g.label(suffix + "_quiesce")
	actorLifecycleWitnessDeadlineLivePhaseV3(
		x,
		runtimeTrustedX64R14V1,
		-192,
		[]uint64{5, 6},
		failure,
		suffix+"_quiesce_phase",
	)
	g.jmp(suffix + "_done")
	g.label(suffix + "_joined")
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, 0, 5, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, 56, 2, failure)
	x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1, 20)
	actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64R10V1, runtimeTrustedX64R14V1, 8)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R10V1, failure)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, 0x7fffffff)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64R10V1, runtimeTrustedX64RDXV1)
	g.ja(failure)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64R10V1, runtimeTrustedX64RBXV1)
	g.je(failure)
	for _, at := range []int{16, 24, 28} {
		x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1, at)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
		g.jne(failure)
	}
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, -192, 6, failure)
	actorLifecycleWitnessDeadlineLiveWordV3(x, runtimeTrustedX64R14V1, 704, 2, failure)
	for _, pair := range [][2]int{{712, -40}, {720, -56}, {728, -48}} {
		actorLifecycleWitnessDeadlineLiveSameV3(
			x,
			runtimeTrustedX64R14V1,
			pair[0],
			runtimeTrustedX64R14V1,
			pair[1],
			failure,
		)
	}
	g.label(suffix + "_done")
}

func actorLifecycleWitnessDeadlineLiveParentV3(
	x runtimeTrustedSHA256X64EmitterV1,
	failure, suffix string,
) {
	g := x.gate
	x.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
	)
	x.lea64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64R15V1, runtimeTrustedX64R9V1)
	g.jne(failure)
	x.mov32Imm(runtimeTrustedX64RAXV1, 158)
	x.mov32Imm(runtimeTrustedX64RDIV1, 0x1003)
	x.lea64(runtimeTrustedX64RSIV1, runtimeTrustedX64RSPV1, 0)
	g.code = append(g.code, 0x0f, 0x05)
	actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64R10V1, runtimeTrustedX64RSPV1, 0)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R10V1,
		runtimeabi.MemrtTLSSlotBytesV1,
		runtimeabi.MemrtTLSSlotAlignV1,
		failure,
	)
	x.lea64(runtimeTrustedX64R11V1, runtimeTrustedX64R14V1, -192)
	for index, pair := range []struct{ base, extent int }{
		{runtimeTrustedX64RBPV1, runtimeabi.KernelRuntimeGlobalBytesV1},
		{runtimeTrustedX64R11V1, actorLifecycleDeadlineLiveOuterBytesV3},
		{runtimeTrustedX64R12V1, 128}, {runtimeTrustedX64R13V1, 128}, {runtimeTrustedX64RSPV1, 112},
	} {
		actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R10V1, runtimeabi.MemrtTLSSlotBytesV1,
			pair.base, pair.extent, failure, fmt.Sprintf("%s_tls_%d", suffix, index))
	}
	for _, field := range []struct {
		base, at int
		value    uint32
	}{
		{runtimeTrustedX64R8V1, 0, 1}, {
			runtimeTrustedX64R8V1,
			4,
			192,
		}, {runtimeTrustedX64R8V1, 8, 4}, {runtimeTrustedX64R8V1, 12, 1},
		{runtimeTrustedX64R9V1, 76, 1}, {runtimeTrustedX64R9V1, 80, 192}, {runtimeTrustedX64R9V1, 84, 0},
	} {
		x.load32(runtimeTrustedX64RAXV1, field.base, field.at)
		x.mov32Imm(runtimeTrustedX64RDXV1, field.value)
		appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	for _, field := range []struct {
		base, at int
		value    uint64
	}{
		{runtimeTrustedX64R8V1, 16, 0}, {runtimeTrustedX64R8V1, 24, 1}, {runtimeTrustedX64R8V1, 72, 1}, {
			runtimeTrustedX64R8V1,
			184,
			0,
		},
		{runtimeTrustedX64R9V1, 24, 1},
	} {
		actorLifecycleWitnessDeadlineLiveWordV3(x, field.base, field.at, field.value, failure)
	}
	for _, field := range []struct{ base, at, other, otherAt int }{
		{
			runtimeTrustedX64R8V1,
			32,
			runtimeTrustedX64R13V1,
			32,
		}, {runtimeTrustedX64R8V1, 40, runtimeTrustedX64R10V1, -1},
		{
			runtimeTrustedX64R8V1,
			56,
			runtimeTrustedX64R15V1,
			-1,
		}, {runtimeTrustedX64R8V1, 64, runtimeTrustedX64R12V1, 80},
		{
			runtimeTrustedX64R9V1,
			0,
			runtimeTrustedX64R15V1,
			-1,
		}, {runtimeTrustedX64R9V1, 8, runtimeTrustedX64RBPV1, -1},
		{runtimeTrustedX64R9V1, 16, runtimeTrustedX64R8V1, -1}, {
			runtimeTrustedX64R9V1,
			88,
			runtimeTrustedX64R12V1,
			80,
		},
	} {
		actorLifecycleWitnessDeadlineLiveSameV3(
			x,
			field.base,
			field.at,
			field.other,
			field.otherAt,
			failure,
		)
	}
	for _, field := range []struct {
		fs        uint32
		other, at int
	}{
		{0, runtimeTrustedX64R10V1, -1}, {16, runtimeTrustedX64R9V1, 24}, {
			24,
			runtimeTrustedX64R12V1,
			80,
		}, {32, runtimeTrustedX64R15V1, -1},
		{8, runtimeTrustedX64R8V1, 48}, {8, runtimeTrustedX64R9V1, 56}, {368, runtimeTrustedX64R8V1, 176},
	} {
		actorLifecycleWitnessFSWordV3(x, field.fs)
		actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
		if field.at < 0 {
			x.mov64(runtimeTrustedX64RDXV1, field.other)
		} else {
			x.load64(runtimeTrustedX64RDXV1, field.other, field.at)
		}
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
}

// The caller never supplies a context or an address. These two finite entries
// derive the frame from their real stacks and the Kernel rows from one exact
// native Data binding. This is a live RW check, not a terminal seal.
func actorLifecycleWitnessAttachedGetterV3(emitter *runtimeTrustedCoordinatorEmitterV1,
	relocs *[]tobj.Reloc, candidate *ActorLifecycleWitnessNativeCandidateV3,
	frameDelta int, prefix string, continuation, entry *uint32, emitGlobalGate bool,
) {
	x, g := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}, &emitter.gate
	originBad, bad := prefix+"_origin_refuse", prefix+"_refuse"
	*entry = uint32(len(g.code))
	*continuation = actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R10V1, originBad)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 0)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	g.jne(originBad)
	actorLifecycleWitnessRequireIncomingE8V3(x, int(*entry), originBad)
	x.lea64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, frameDelta)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1)
	g.jne(originBad)
	actorLifecycleWitnessSpanV3(x, runtimeTrustedX64R12V1, 1152, 64, originBad)
	if emitGlobalGate {
		candidate.attachedGlobalImmediate = actorLifecycleWitnessOriginImmediateV3(
			x,
			runtimeTrustedX64R10V1,
		)
	} else {
		actorLifecycleWitnessReadImmediateV3(x, runtimeTrustedX64R10V1, candidate.attachedGlobalImmediate)
	}
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R10V1,
		runtimeabi.KernelRuntimeGlobalBytesV1,
		64,
		originBad,
	)
	x.lea64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R10V1,
		runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	g.jne(originBad)
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64R15V1, 63, originBad)
	actorLifecycleWitnessSaveV3(x)
	x.sub64Imm32(runtimeTrustedX64RSPV1, 32)
	x.store64(runtimeTrustedX64RSPV1, 8, runtimeTrustedX64R10V1)
	actorLifecycleWitnessOwnDataV3(x, relocs)
	actorLifecycleWitnessSpanV3(x, runtimeTrustedX64R13V1, 128, 64, bad)
	actorLifecycleWitnessRequirePublicationV3(x, bad)
	actorLifecycleWitnessAttachedContextV3(x, bad, prefix+"_initial")
	actorLifecycleWitnessObserveMainV3(x, bad)
	actorLifecycleWitnessAuthorityFieldsV3(emitter, false, bad)
	actorLifecycleWitnessCanonicalFieldsV3(x, bad)
	actorLifecycleWitnessCheckFrameV3(x, bad)
	actorLifecycleWitnessAttachedPublicationFieldsV3(x, candidate.enterImmediate, bad)
	// Observe the live attached context and process again after the first full
	// protected tuple. A published snapshot cannot replace these reads.
	actorLifecycleWitnessAttachedContextV3(x, bad, prefix+"_final")
	actorLifecycleWitnessObserveMainV3(x, bad)
	actorLifecycleWitnessAuthorityFieldsV3(emitter, false, bad)
	actorLifecycleWitnessCanonicalFieldsV3(x, bad)
	actorLifecycleWitnessCheckFrameV3(x, bad)
	actorLifecycleWitnessAttachedPublicationFieldsV3(x, candidate.enterImmediate, bad)
	actorLifecycleWitnessRequirePublicationV3(x, bad)
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1)
	g.jmp(prefix + "_return")
	g.label(bad)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	g.label(prefix + "_return")
	x.add64Imm32(runtimeTrustedX64RSPV1, 32)
	actorLifecycleWitnessRestoreReturnV3(x)
	g.label(originBad)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	g.code = append(g.code, 0xc3)
}

func actorLifecycleWitnessAttachedPublicationFieldsV3(
	x runtimeTrustedSHA256X64EmitterV1,
	entryImmediate uint32,
	failure string,
) {
	x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 28)
	x.mov32Imm(runtimeTrustedX64RDXV1, RuntimeTrustedProfileKernelCombinedV1)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
	actorLifecycleWitnessReadImmediateV3(x, runtimeTrustedX64RAXV1, entryImmediate)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, 64)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
	actorLifecycleWitnessRequireTailZeroV3(x, failure)
}

func actorLifecycleWitnessReadImmediateV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
	target uint32,
) {
	at := len(x.gate.code)
	x.rex(true, register, 0, 5)
	x.gate.code = append(x.gate.code, 0x8b)
	x.modRM(0, register, 5)
	x.gate.code = binary.LittleEndian.AppendUint32(x.gate.code, uint32(int32(target)-int32(at+7)))
}

func actorLifecycleWitnessSpanV3(
	x runtimeTrustedSHA256X64EmitterV1,
	base, extent, alignment int,
	failure string,
) {
	actorLifecycleWitnessRequireNonzeroV3(x, base, failure)
	actorLifecycleWitnessRequireAlignedV3(x, base, uint32(alignment-1), failure)
	x.mov64(runtimeTrustedX64RAXV1, base)
	x.add64Imm32(runtimeTrustedX64RAXV1, extent)
	x.gate.jb(failure)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, uint64(1)<<47)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.ja(failure)
}

func actorLifecycleWitnessDisjointV3(
	x runtimeTrustedSHA256X64EmitterV1,
	first, firstBytes, second, secondBytes int,
	failure, suffix string,
) {
	x.mov64(runtimeTrustedX64RAXV1, first)
	x.add64Imm32(runtimeTrustedX64RAXV1, firstBytes)
	x.gate.jb(failure)
	x.mov64(runtimeTrustedX64RDXV1, second)
	x.add64Imm32(runtimeTrustedX64RDXV1, secondBytes)
	x.gate.jb(failure)
	appendRuntimeTrustedCmp64V1(x, first, runtimeTrustedX64RDXV1)
	x.gate.ja("attached_disjoint_" + suffix)
	x.gate.je("attached_disjoint_" + suffix)
	appendRuntimeTrustedCmp64V1(x, second, runtimeTrustedX64RAXV1)
	x.gate.jb(failure)
	x.gate.label("attached_disjoint_" + suffix)
}

func actorLifecycleWitnessFSWordV3(x runtimeTrustedSHA256X64EmitterV1, offset uint32) {
	// mov rax,qword fs:[disp32]. This observes the actual current FS base.
	x.gate.code = append(x.gate.code, 0x64, 0x48, 0x8b, 0x04, 0x25)
	x.gate.code = binary.LittleEndian.AppendUint32(x.gate.code, offset)
}

func actorLifecycleWitnessAttachedContextV3(
	x runtimeTrustedSHA256X64EmitterV1,
	failure, suffix string,
) {
	g := x.gate
	x.mov32Imm(runtimeTrustedX64RAXV1, 158)
	x.mov32Imm(runtimeTrustedX64RDIV1, 0x1003) // ARCH_GET_FS; never changes FS.
	x.lea64(runtimeTrustedX64RSIV1, runtimeTrustedX64RSPV1, 0)
	g.code = append(g.code, 0x0f, 0x05)
	actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64R14V1, runtimeTrustedX64RSPV1, 0)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R14V1,
		runtimeabi.MemrtTLSSlotBytesV1,
		runtimeabi.MemrtTLSSlotAlignV1,
		failure,
	)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 40)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	g.jne(failure)
	x.load64(runtimeTrustedX64R10V1, runtimeTrustedX64RSPV1, 8)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 568)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	g.jne(failure)
	x.lea64(8, runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1)
	x.lea64(9, runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	for _, field := range []struct{ frame, expected int }{
		{128, 8},
		{136, 9},
		{144, runtimeTrustedX64R10V1},
	} {
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, field.frame)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, field.expected)
		g.jne(failure)
	}
	appendRuntimeTrustedCmp64V1(x, 9, runtimeTrustedX64R15V1)
	g.jne(failure)
	// Check numeric separation before reading the actual TLS or Global rows.
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalBytesV1,
		runtimeTrustedX64R14V1, runtimeabi.MemrtTLSSlotBytesV1, failure, suffix+"_global_tls")
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalBytesV1,
		runtimeTrustedX64R12V1, 1152, failure, suffix+"_global_frame")
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R14V1, runtimeabi.MemrtTLSSlotBytesV1,
		runtimeTrustedX64R12V1, 1152, failure, suffix+"_tls_frame")
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R13V1, 128,
		runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalBytesV1, failure, suffix+"_witness_global")
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R13V1, 128,
		runtimeTrustedX64R14V1, runtimeabi.MemrtTLSSlotBytesV1, failure, suffix+"_witness_tls")
	actorLifecycleWitnessFSWordV3(x, 0)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	g.jne(failure)
	actorLifecycleWitnessFSWordV3(x, 16)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, 1)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	g.jne(failure)
	actorLifecycleWitnessFSWordV3(x, 24)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R12V1, 0)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	g.jne(failure)
	actorLifecycleWitnessFSWordV3(x, 32)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	g.jne(failure)
	for _, field := range []struct {
		base, offset int
		value        uint32
	}{
		{
			runtimeTrustedX64R10V1,
			0,
			0,
		}, {8, 0, 1}, {8, 4, 192}, {8, 8, 4}, {8, 12, 1}, {9, 76, 1}, {9, 80, 192},
	} {
		x.load32(runtimeTrustedX64RAXV1, field.base, field.offset)
		x.mov32Imm(runtimeTrustedX64RDXV1, field.value)
		appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	for _, field := range []struct{ base, offset int }{{8, 24}, {9, 24}} {
		x.load64(runtimeTrustedX64RAXV1, field.base, field.offset)
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, 1)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	for _, field := range []struct{ base, at, other, otherAt int }{
		{8, 32, runtimeTrustedX64R13V1, 32}, {8, 40, runtimeTrustedX64R14V1, -1},
		{8, 56, runtimeTrustedX64R15V1, -1}, {8, 64, runtimeTrustedX64R12V1, 0},
		{9, 0, runtimeTrustedX64R15V1, -1}, {9, 8, runtimeTrustedX64R10V1, -1},
		{9, 16, 8, -1}, {9, 88, runtimeTrustedX64R12V1, 0},
	} {
		x.load64(runtimeTrustedX64RAXV1, field.base, field.at)
		if field.otherAt < 0 {
			x.mov64(runtimeTrustedX64RDXV1, field.other)
		} else {
			x.load64(runtimeTrustedX64RDXV1, field.other, field.otherAt)
		}
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	// Memory owns these opaque values and its private ACTIVE/full-generation
	// check. Equality here never substitutes for that native Memory service.
	actorLifecycleWitnessFSWordV3(x, 8)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	for _, field := range []struct{ base, at int }{{8, 48}, {9, 56}} {
		x.load64(runtimeTrustedX64RDXV1, field.base, field.at)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	actorLifecycleWitnessFSWordV3(x, 368)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64RDXV1, 8, 176)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	g.jne(failure)
}

func actorLifecycleWitnessOriginImmediateV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
) uint32 {
	x.rex(true, 0, 0, register)
	x.gate.code = append(x.gate.code, byte(0xb8|register&7))
	at := uint32(len(x.gate.code))
	x.gate.code = binary.LittleEndian.AppendUint64(x.gate.code, 0)
	return at
}

func actorLifecycleWitnessRequireIncomingE8V3(
	x runtimeTrustedSHA256X64EmitterV1,
	target int,
	failure string,
) {
	// R10 is the exact bound continuation. Check the actual E8 rel32 target.
	x.gate.code = append(x.gate.code, 0x41, 0x80, 0x7a, 0xfb, 0xe8)
	x.gate.jne(failure)
	x.gate.code = append(x.gate.code, 0x49, 0x63, 0x42, 0xfc)
	appendRuntimeTrustedAdd64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	at := len(x.gate.code)
	x.gate.code = append(x.gate.code, 0x4c, 0x8d, 0x0d)
	x.gate.code = binary.LittleEndian.AppendUint32(x.gate.code, uint32(int32(target-at-7)))
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessOwnDataV3(x runtimeTrustedSHA256X64EmitterV1, relocs *[]tobj.Reloc) {
	x.gate.code = append(x.gate.code, 0x4c, 0x8d, 0x2d, 0, 0, 0, 0)
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(len(x.gate.code) - 4), Name: ActorLifecycleWitnessDataSymbolV3})
}

func actorLifecycleWitnessSaveV3(x runtimeTrustedSHA256X64EmitterV1) {
	for _, register := range []int{runtimeTrustedX64RBPV1, runtimeTrustedX64RBXV1,
		runtimeTrustedX64R12V1, runtimeTrustedX64R13V1, runtimeTrustedX64R14V1} {
		x.push(register)
	}
}

func actorLifecycleWitnessRestoreReturnV3(x runtimeTrustedSHA256X64EmitterV1) {
	for _, register := range []int{runtimeTrustedX64R14V1, runtimeTrustedX64R13V1,
		runtimeTrustedX64R12V1, runtimeTrustedX64RBXV1, runtimeTrustedX64RBPV1} {
		x.pop(register)
	}
	x.gate.code = append(x.gate.code, 0xc3)
}

func actorLifecycleWitnessRequireNonzeroV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
	failure string,
) {
	appendRuntimeTrustedTest64V1(x, register)
	x.gate.je(failure)
}

func actorLifecycleWitnessRequireZeroV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
	failure string,
) {
	appendRuntimeTrustedTest64V1(x, register)
	x.gate.jne(failure)
}

func actorLifecycleWitnessRequireAlignedV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
	mask uint32,
	failure string,
) {
	x.rex(true, 0, 0, register)
	x.gate.code = append(x.gate.code, 0xf7)
	x.modRM(3, 0, register)
	x.gate.code = binary.LittleEndian.AppendUint32(x.gate.code, mask)
	x.gate.jne(failure)
}

func actorLifecycleWitnessObserveMainV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	x.mov32Imm(runtimeTrustedX64RAXV1, 39)
	x.gate.code = append(x.gate.code, 0x0f, 0x05)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
	x.gate.js(failure)
	x.gate.je(failure)
	x.mov32(runtimeTrustedX64RBXV1, runtimeTrustedX64RAXV1)
	x.mov32Imm(runtimeTrustedX64RAXV1, 186)
	x.gate.code = append(x.gate.code, 0x0f, 0x05)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessAuthorityFieldsV3(
	emitter *runtimeTrustedCoordinatorEmitterV1,
	capture bool,
	failure string,
) {
	x := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	for _, field := range []struct {
		authority uint64
		own       int
		width     uint32
	}{{0, 8, 8}, {40, 16, 8}, {28, 24, 4}, {32, 32, 8}} {
		emitter.privilegedLEAV1(runtimeTrustedTargetLifecycleAuthorityV1,
			field.authority, runtimeTrustedAccessAuthorityFieldAtomicV1, field.width)
		if field.width == 4 {
			x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
		} else {
			x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
		}
		x.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
		if capture {
			if field.width == 4 {
				x.store32(runtimeTrustedX64R13V1, field.own, runtimeTrustedX64RAXV1)
			} else {
				x.store64(runtimeTrustedX64R13V1, field.own, runtimeTrustedX64RAXV1)
			}
		} else {
			if field.width == 4 {
				x.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, field.own)
				appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
			} else {
				x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, field.own)
				appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
			}
			emitter.gate.jne(failure)
		}
	}
	// Acquire-recheck the full packed control after the other protected reads.
	emitter.privilegedLEAV1(runtimeTrustedTargetLifecycleAuthorityV1, 0,
		runtimeTrustedAccessAuthorityFieldAtomicV1, 8)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	x.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, 8)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.gate.jne(failure)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, runtimeTrustedMemrtControlActiveV1)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.gate.jne(failure)
}

func actorLifecycleWitnessCanonicalFieldsV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 8)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, runtimeTrustedMemrtControlActiveV1)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 16)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 24)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	x.gate.jne(failure)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 32)
	x.mov32Imm(runtimeTrustedX64RDXV1, 1)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessCheckFrameV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 40)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1)
	x.gate.jne(failure)
	for _, pair := range []struct{ frame, own int }{{0, 48}, {8, 56}} {
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, pair.frame)
		actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
		x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, pair.own)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		x.gate.jne(failure)
	}
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 48)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessRequireTailZeroV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	for offset := 72; offset < ActorLifecycleWitnessBytesV3; offset += 8 {
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, offset)
		actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	}
}

func actorLifecycleWitnessRequirePublicationV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 0)
	x.mov32Imm(runtimeTrustedX64RDXV1, uint32(ActorLifecycleWitnessPublishedV3))
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
}

// ValidateActorLifecycleWitnessUnitV3 compares the entire detached source.
// It intentionally rejects final patched Code as a source preimage.
func ValidateActorLifecycleWitnessUnitV3(unit RuntimeTrustedUnitV1) error {
	return validateActorLifecycleWitnessUnitSourceV3(unit, actorLifecycleWitnessFixed05V3)
}

// ValidateActorLifecycleCoordinatorOwnerWitnessUnitV3 accepts only the new
// complete source. The old fixed05 validator rejects it and vice versa.
func ValidateActorLifecycleCoordinatorOwnerWitnessUnitV3(unit RuntimeTrustedUnitV1) error {
	return validateActorLifecycleWitnessUnitSourceV3(unit, actorLifecycleWitnessCoordinatorOwner07V3)
}

func validateActorLifecycleWitnessUnitSourceV3(
	unit RuntimeTrustedUnitV1,
	variant actorLifecycleWitnessVariantV3,
) error {
	want, err := buildActorLifecycleWitnessSourceV3(variant)
	if err != nil {
		return err
	}
	if unit.Object == nil {
		return fmt.Errorf("Actor lifecycle witness v3 source object is absent")
	}
	actualWire, err := tobj.MarshalObject(unit.Object)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want.unit.Object)
	if err != nil {
		return err
	}
	actual, expected := unit, want.unit
	actual.Object, expected.Object = nil, nil
	if !bytes.Equal(actualWire, wantWire) || !reflect.DeepEqual(actual, expected) {
		return fmt.Errorf("Actor lifecycle witness v3 source unit was substituted")
	}
	return nil
}

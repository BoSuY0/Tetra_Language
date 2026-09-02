package actorsrt

import (
	"crypto/sha256"
	"errors"
	"math"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestSupervisorOneForOneAndRestForOneRestartOrderV1(t *testing.T) {
	for _, test := range []struct {
		name     string
		strategy runtimeabi.SupervisorStrategyV1
		wantStop []uint32
		wantRun  []uint32
	}{
		{"one-for-one", runtimeabi.SupervisorStrategyOneForOneV1, []uint32{}, []uint32{1}},
		{"rest-for-one", runtimeabi.SupervisorStrategyRestForOneV1, []uint32{2}, []uint32{1, 2}},
	} {
		t.Run(test.name, func(t *testing.T) {
			supervisor := newSupervisorStateForTestV1(t, test.strategy, 3)
			for ordinal := uint32(0); ordinal < 3; ordinal++ {
				ref, monitor := supervisorChildIdentityForTestV1(t, ordinal, 1)
				if err := supervisor.PublishChildV1(ordinal, ref, monitor, uint64(ordinal+10)); err != nil {
					t.Fatal(err)
				}
			}
			ref := supervisor.Slots[1].ChildRef
			monitor := supervisor.Slots[1].MonitorHandle
			accepted, err := supervisor.HandleChildDownV1(1, ref, monitor, 11, false)
			if err != nil || !accepted {
				t.Fatalf("HandleChildDownV1 = %v, %v", accepted, err)
			}
			if err := supervisor.MergePendingFailuresV1(); err != nil {
				t.Fatal(err)
			}
			if got := supervisor.StopOrderV1(); !reflect.DeepEqual(got, test.wantStop) {
				t.Fatalf("stop order = %v, want %v", got, test.wantStop)
			}
			if got := supervisor.RestartOrderV1(); !reflect.DeepEqual(got, test.wantRun) {
				t.Fatalf("restart order = %v, want %v", got, test.wantRun)
			}
		})
	}
}

func TestSupervisorRejectsStaleDownAndRetiresNoRestartPolicyV1(t *testing.T) {
	supervisor := newSupervisorStateForTestV1(t, runtimeabi.SupervisorStrategyOneForOneV1, 3)
	for ordinal := uint32(0); ordinal < 3; ordinal++ {
		ref, monitor := supervisorChildIdentityForTestV1(t, ordinal, 1)
		if err := supervisor.PublishChildV1(ordinal, ref, monitor, uint64(ordinal+10)); err != nil {
			t.Fatal(err)
		}
	}
	before := supervisor.Runtime
	current := supervisor.Slots[0]
	stale := current.ChildRef
	stale.Generation++
	accepted, err := supervisor.HandleChildDownV1(
		0, stale, current.MonitorHandle, current.Incarnation, false,
	)
	if err != nil || accepted {
		t.Fatalf("stale down = %v, %v", accepted, err)
	}
	if supervisor.Runtime != before {
		t.Fatal("stale child event mutated supervisor runtime")
	}
	accepted, err = supervisor.HandleChildDownV1(
		2, supervisor.Slots[2].ChildRef, supervisor.Slots[2].MonitorHandle, 12, false,
	)
	if err != nil || !accepted {
		t.Fatalf("temporary down = %v, %v", accepted, err)
	}
	if supervisor.Runtime.ChildRetiredBitmap != 1<<2 || supervisor.Runtime.PendingFailureBitmap != 0 {
		t.Fatalf("temporary child did not retire: %#v", supervisor.Runtime)
	}
	accepted, err = supervisor.HandleChildDownV1(
		1, supervisor.Slots[1].ChildRef, supervisor.Slots[1].MonitorHandle, 11, true,
	)
	if err != nil || !accepted {
		t.Fatalf("transient normal down = %v, %v", accepted, err)
	}
	if supervisor.Runtime.ChildRetiredBitmap != (1<<1)|(1<<2) {
		t.Fatalf("transient normal child did not retire: %#x", supervisor.Runtime.ChildRetiredBitmap)
	}
}

func TestSupervisorRestartIntensityAllowsFiveAndBoundaryV1(t *testing.T) {
	supervisor := newSupervisorStateForTestV1(t, runtimeabi.SupervisorStrategyOneForOneV1, 1)
	for index := uint64(0); index < 5; index++ {
		if err := supervisor.RecordReplacementStartV1(index * 1_000_000_000); err != nil {
			t.Fatalf("replacement %d: %v", index, err)
		}
	}
	if err := supervisor.RecordReplacementStartV1(9_999_999_999); !errors.Is(
		err, ErrSupervisorRestartIntensityV1,
	) {
		t.Fatalf("sixth replacement = %v", err)
	}
	if supervisor.Runtime.Lifecycle != uint64(runtimeabi.SupervisorLifecycleEscalatingV1) {
		t.Fatalf("lifecycle = %d", supervisor.Runtime.Lifecycle)
	}

	supervisor = newSupervisorStateForTestV1(t, runtimeabi.SupervisorStrategyOneForOneV1, 1)
	for index := uint64(0); index < 5; index++ {
		if err := supervisor.RecordReplacementStartV1(index); err != nil {
			t.Fatal(err)
		}
	}
	if err := supervisor.RecordReplacementStartV1(10_000_000_000); err != nil {
		t.Fatalf("ten-second boundary rejected: %v", err)
	}
	if supervisor.Runtime.RestartCount != 5 || supervisor.Runtime.RestartSequence != 6 {
		t.Fatalf(
			"restart history = count %d sequence %d",
			supervisor.Runtime.RestartCount,
			supervisor.Runtime.RestartSequence,
		)
	}
}

func TestSupervisorDeadlineFailStopsWithoutReclaimV1(t *testing.T) {
	supervisor := newSupervisorStateForTestV1(t, runtimeabi.SupervisorStrategyOneForOneV1, 1)
	ref, monitor := supervisorChildIdentityForTestV1(t, 0, 1)
	if err := supervisor.PublishChildV1(0, ref, monitor, 19); err != nil {
		t.Fatal(err)
	}
	actorDigest := sha256.Sum256([]byte("actor-runtime-physical-abi"))
	diagnostic, err := supervisor.ChildDeadlineV1(0, 1_000, 1_000, actorDigest)
	if err != nil {
		t.Fatal(err)
	}
	if diagnostic.Reason != runtimeabi.SupervisorFailStopChildTimeoutV1 ||
		diagnostic.ChildRef != ref || diagnostic.DeadlineNS != 1_000 {
		t.Fatalf("diagnostic = %#v", diagnostic)
	}
	if supervisor.Runtime.ChildLiveBitmap != 1 || supervisor.Slots[0].ChildRef != ref {
		t.Fatal("deadline reclaimed an unproved-live child")
	}
}

func TestSupervisorFactoryCallSequenceNeverReusesV1(t *testing.T) {
	supervisor := newSupervisorStateForTestV1(t, runtimeabi.SupervisorStrategyOneForOneV1, 1)
	first, err := supervisor.NextFactoryCallSequenceV1(false)
	if err != nil || first != 1 {
		t.Fatalf("first sequence = %d, %v", first, err)
	}
	if nested, err := supervisor.NextFactoryCallSequenceV1(true); err != nil ||
		nested != 0 || supervisor.Runtime.FactoryCallSequence != 1 {
		t.Fatalf(
			"nested sequence = %d, %v, runtime=%d",
			nested,
			err,
			supervisor.Runtime.FactoryCallSequence,
		)
	}
	supervisor.Runtime.FactoryCallSequence = math.MaxUint64
	if _, err := supervisor.NextFactoryCallSequenceV1(false); !errors.Is(
		err, ErrSupervisorResourceLimitV1,
	) {
		t.Fatalf("overflow = %v", err)
	}
}

func TestSupervisorRegistryIsBoundedAndGenerationSafeV1(t *testing.T) {
	registry, err := NewSupervisorNameRegistryV1([]string{"worker.1", "worker.2"})
	if err != nil {
		t.Fatal(err)
	}
	actor := runtimeabi.ActorRefV1{ActorSlot: 7, Generation: 11}
	oldActor := actor
	owner := runtimeabi.ActorRefV1{ActorSlot: 1, Generation: 3}
	handle1, err := registry.BindV1("worker.1", actor, owner)
	if err != nil {
		t.Fatal(err)
	}
	got, status := registry.LookupV1("worker.1")
	if status != SupervisorRegistryBoundV1 || got != actor {
		t.Fatalf("lookup = %#v, %v", got, status)
	}
	if err := registry.UnbindV1(handle1, actor, owner); err != nil {
		t.Fatal(err)
	}
	actor.Generation++
	handle2, err := registry.BindV1("worker.1", actor, owner)
	if err != nil {
		t.Fatal(err)
	}
	if handle2 != handle1 {
		t.Fatal("permanent registry record handle changed across binding generations")
	}
	if err := registry.UnbindV1(handle1, oldActor, owner); !errors.Is(
		err, ErrSupervisorRegistryStaleV1,
	) {
		t.Fatalf("stale handle = %v", err)
	}
	if _, err := NewSupervisorNameRegistryV1([]string{"Bad"}); err == nil {
		t.Fatal("invalid registry name accepted")
	}
	tooMany := make([]string, runtimeabi.SupervisorMaxRegistryNamesV1+1)
	for index := range tooMany {
		tooMany[index] = "n" + supervisorDecimalForTestV1(index)
	}
	if _, err := NewSupervisorNameRegistryV1(tooMany); !errors.Is(err, ErrSupervisorRegistryFullV1) {
		t.Fatalf("4,097 names = %v", err)
	}
}

func newSupervisorStateForTestV1(
	t *testing.T,
	strategy runtimeabi.SupervisorStrategyV1,
	childCount int,
) *SupervisorStateV1 {
	t.Helper()
	header, children := supervisorSpecForTestV1(strategy, childCount)
	supervisor, err := NewSupervisorStateV1(
		header,
		children,
		runtimeabi.ActorRefV1{ActorSlot: 1, Generation: 7},
		runtimeabi.ActorRefV1{},
	)
	if err != nil {
		t.Fatal(err)
	}
	return supervisor
}

func supervisorSpecForTestV1(
	strategy runtimeabi.SupervisorStrategyV1,
	childCount int,
) (runtimeabi.SupervisorSpecHeaderV1, []runtimeabi.SupervisorChildSpecV1) {
	children := make([]runtimeabi.SupervisorChildSpecV1, childCount)
	childBytes := make([]byte, 0, childCount*runtimeabi.SupervisorChildSpecBytesV1)
	for index := range children {
		digest := sha256.Sum256([]byte{byte(index + 1)})
		policy := runtimeabi.SupervisorRestartPermanentV1
		if index == 1 {
			policy = runtimeabi.SupervisorRestartTransientV1
		} else if index == 2 {
			policy = runtimeabi.SupervisorRestartTemporaryV1
		}
		children[index] = runtimeabi.SupervisorChildSpecV1{
			ChildIDDigest: digest, FactoryDigest: digest, EntryDigest: digest,
			StateDescriptorDigest: digest, MessageDescriptorDigest: digest,
			PackagedConfigDigest: digest, Ordinal: uint32(index),
			RestartPolicy:         uint32(policy),
			ShutdownTimeoutMillis: runtimeabi.SupervisorShutdownTimeoutMillisV1,
			MaxStateBytes:         1,
			MaxMailboxBytes:       64,
			FactoryRegistryID:     runtimeabi.SupervisorFactoryFirstIDV1,
		}
		childBytes = append(childBytes, encodeSupervisorChildSpecForTestV1(children[index])...)
	}
	header := runtimeabi.SupervisorSpecHeaderV1{
		ApplicationIDDigest: sha256.Sum256([]byte("app")), Strategy: uint32(strategy),
		ChildCount: uint32(childCount), TreeDepth: 1, ChildSpecsImageOffset: 64,
		ChildSpecsBytes: uint64(len(childBytes)), RootNameDigest: sha256.Sum256([]byte("root")),
	}
	header.SpecDigest = runtimeabi.SupervisorSpecDigestV1(header, childBytes)
	return header, children
}

func encodeSupervisorChildSpecForTestV1(value runtimeabi.SupervisorChildSpecV1) []byte {
	out := make([]byte, runtimeabi.SupervisorChildSpecBytesV1)
	for index, digest := range [][32]byte{
		value.ChildIDDigest, value.FactoryDigest, value.EntryDigest,
		value.StateDescriptorDigest, value.MessageDescriptorDigest,
		value.PackagedConfigDigest, value.RegistryNameDigest,
	} {
		copy(out[index*32:(index+1)*32], digest[:])
	}
	putU32SupervisorTestV1(out[224:228], value.Ordinal)
	putU32SupervisorTestV1(out[228:232], value.RestartPolicy)
	putU32SupervisorTestV1(out[232:236], value.ShutdownTimeoutMillis)
	putU32SupervisorTestV1(out[236:240], value.Flags)
	putU64SupervisorTestV1(out[240:248], value.MaxStateBytes)
	putU64SupervisorTestV1(out[248:256], value.MaxMailboxBytes)
	putU32SupervisorTestV1(out[256:260], value.RegistryNameLength)
	putU32SupervisorTestV1(out[260:264], value.FactoryRegistryID)
	copy(out[264:328], value.RegistryNameBytes[:])
	return out
}

func supervisorChildIdentityForTestV1(
	t *testing.T,
	ordinal uint32,
	generation uint32,
) (runtimeabi.ActorRefV1, runtimeabi.RelationHandleV1) {
	t.Helper()
	handle, err := runtimeabi.EncodeRelationHandleV1(
		ordinal,
		runtimeabi.RelationKindMonitorV1,
		generation,
	)
	if err != nil {
		t.Fatal(err)
	}
	return runtimeabi.ActorRefV1{ActorSlot: ordinal + 10, Generation: uint64(generation)}, handle
}

func putU32SupervisorTestV1(out []byte, value uint32) {
	for index := range out {
		out[index] = byte(value >> (8 * index))
	}
}

func putU64SupervisorTestV1(out []byte, value uint64) {
	for index := range out {
		out[index] = byte(value >> (8 * index))
	}
}

func supervisorDecimalForTestV1(value int) string {
	if value == 0 {
		return "0"
	}
	raw := make([]byte, 0, 8)
	for value != 0 {
		raw = append(raw, byte('0'+value%10))
		value /= 10
	}
	for left, right := 0, len(raw)-1; left < right; left, right = left+1, right-1 {
		raw[left], raw[right] = raw[right], raw[left]
	}
	return string(raw)
}

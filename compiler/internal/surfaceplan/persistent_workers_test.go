package surfaceplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"unsafe"
)

type persistentPatternEntryV1 struct {
	mu     sync.Mutex
	slices map[uint32][]string
}

type persistentInvalidOutputEntryV1 struct{}

func (*persistentInvalidOutputEntryV1) ExecuteSurfaceSliceV1(
	view *SurfaceSliceViewV1,
) (uint32, error) {
	return 0, view.WriteOutputV1(^uint64(0), []byte{0xff})
}

type persistentFailingEntryV1 struct{}

func (*persistentFailingEntryV1) ExecuteSurfaceSliceV1(
	*SurfaceSliceViewV1,
) (uint32, error) {
	return 0, fmt.Errorf("generated slice failure")
}

type persistentNilMapEntryV1 map[string]uint64

func (persistentNilMapEntryV1) ExecuteSurfaceSliceV1(
	*SurfaceSliceViewV1,
) (uint32, error) {
	return 1, nil
}

func (entry *persistentPatternEntryV1) ExecuteSurfaceSliceV1(
	view *SurfaceSliceViewV1,
) (uint32, error) {
	node := view.NodeV1()
	pixelOffset, pixelCount := view.PixelOffsetV1(), view.PixelCountV1()
	if pixelCount == 0 || pixelCount > SurfaceSliceMaximumPixelsV1 {
		return 0, fmt.Errorf("slice pixels = %d", pixelCount)
	}
	payload := make([]byte, int(pixelCount)*4)
	for index := uint32(0); index < pixelCount; index++ {
		pixel := pixelOffset + index
		x := node.TileX + pixel%node.TileWidth
		y := node.TileY + pixel/node.TileWidth
		at := int(index) * 4
		payload[at] = byte(x)
		payload[at+1] = byte(y)
		payload[at+2] = byte(x ^ y)
		payload[at+3] = 0xff
	}
	if err := view.WriteOutputV1(uint64(pixelOffset)*4, payload); err != nil {
		return 0, err
	}
	entry.mu.Lock()
	if entry.slices == nil {
		entry.slices = make(map[uint32][]string)
	}
	entry.slices[view.LaneIDV1()] = append(
		entry.slices[view.LaneIDV1()],
		fmt.Sprintf(
			"tile=%d pass=%d offset=%d count=%d",
			node.TileY/64,
			node.PassID,
			pixelOffset,
			pixelCount,
		),
	)
	entry.mu.Unlock()
	return pixelCount * 4, nil
}

func TestPersistentSurfaceWorkersV1AreKernelOwnedAndReusedAcrossFrames(t *testing.T) {
	pool, mapping, kernel, privacy := openPersistentWorkersForTestV1(t, 64)
	defer closePersistentWorkersForTestV1(t, pool, mapping, kernel)

	before := pool.SnapshotV1()
	if before.WorkerCount != 4 || before.WorkerStarts != 4 ||
		before.UsableScratchBytes != SurfaceScratchMaximumV1 ||
		before.GuardBytes != 4*2*SurfacePageBytesV1 {
		t.Fatalf("initial persistent worker snapshot = %#v", before)
	}

	plan := persistentPlanForTestV1(t, 64, 4)
	snapshot := persistentCacheSnapshotForTestV1(t, privacy)
	entry := &persistentPatternEntryV1{}
	var finalPixels []byte
	for frameIndex := 0; frameIndex < 2; frameIndex++ {
		pixels := bytes.Repeat([]byte{0xa5}, 64*256*4)
		result, err := pool.RenderV1(SurfacePersistentRenderRequestV1{
			Plan:                    plan,
			CacheSnapshot:           snapshot,
			PrivacyDescriptorDigest: privacy,
			Entry:                   entry,
			AcquireHostFrame: func(request SurfaceHostAcquireRequestV1) (SurfaceHostFrameLeaseV1, error) {
				if request.RequiredBytes != uint64(len(pixels)) || request.Generation != 11 ||
					request.PrivacyDescriptorDigest != privacy {
					return SurfaceHostFrameLeaseV1{}, fmt.Errorf(
						"wrong acquire request: %#v",
						request,
					)
				}
				return SurfaceHostFrameLeaseV1{
					Handle:                  uint64(frameIndex + 1),
					Generation:              request.Generation,
					PrivacyDescriptorDigest: privacy,
					Mapping:                 pixels,
				}, nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := persistentPixelsForTestV1()
		if !bytes.Equal(pixels, want) {
			t.Fatalf("frame %d pixels differ", frameIndex)
		}
		if result.PixelDigest != sha256.Sum256(want) || result.CopiedBytes != uint64(len(want)) {
			t.Fatalf("frame %d result = %#v", frameIndex, result)
		}
		finalPixels = append(finalPixels[:0], pixels...)
	}

	after := pool.SnapshotV1()
	if after.WorkerStarts != before.WorkerStarts || after.WorkerCount != before.WorkerCount ||
		after.CompletedFrames != 2 || after.CompletedBatches != 2 || after.LaneDispatches != 8 {
		t.Fatalf("workers were recreated or counts are wrong: before=%#v after=%#v", before, after)
	}
	if !bytes.Equal(finalPixels, persistentPixelsForTestV1()) {
		t.Fatal("final persistent frame changed")
	}
}

func TestPersistentSurfaceWorkersV1P1P2P64PixelsAreIdentical(t *testing.T) {
	var canonical []byte
	for _, pLive := range []uint32{1, 2, 64} {
		pool, mapping, kernel, privacy := openPersistentWorkersForTestV1(t, pLive)
		laneCount := pLive
		if laneCount > SurfaceMaximumLanesV1 {
			laneCount = SurfaceMaximumLanesV1
		}
		plan := persistentPlanForTestV1(t, pLive, laneCount)
		snapshot := persistentCacheSnapshotForTestV1(t, privacy)
		pixels := make([]byte, 64*256*4)
		_, err := pool.RenderV1(SurfacePersistentRenderRequestV1{
			Plan: plan, CacheSnapshot: snapshot, PrivacyDescriptorDigest: privacy,
			Entry: &persistentPatternEntryV1{},
			AcquireHostFrame: func(request SurfaceHostAcquireRequestV1) (SurfaceHostFrameLeaseV1, error) {
				return SurfaceHostFrameLeaseV1{
					Handle: 1, Generation: request.Generation,
					PrivacyDescriptorDigest: privacy, Mapping: pixels,
				}, nil
			},
		})
		if err != nil {
			closePersistentWorkersForTestV1(t, pool, mapping, kernel)
			t.Fatalf("P_live=%d: %v", pLive, err)
		}
		if canonical == nil {
			canonical = append([]byte(nil), pixels...)
		} else if !bytes.Equal(pixels, canonical) {
			t.Fatalf("P_live=%d output differs from P_live=1", pLive)
		}
		closePersistentWorkersForTestV1(t, pool, mapping, kernel)
	}
	if !bytes.Equal(canonical, persistentPixelsForTestV1()) {
		t.Fatal("parallel result differs from the independent canonical pixels")
	}
}

func TestPersistentSurfaceWorkersV1KeepFusedClosureOrderAndBoundSlices(t *testing.T) {
	pool, mapping, kernel, privacy := openPersistentWorkersForTestV1(t, 64)
	defer closePersistentWorkersForTestV1(t, pool, mapping, kernel)
	entry := &persistentPatternEntryV1{}
	pixels := make([]byte, 64*256*4)
	_, err := pool.RenderV1(SurfacePersistentRenderRequestV1{
		Plan:                    persistentFusedPlanForTestV1(t, 64, 4),
		CacheSnapshot:           persistentCacheSnapshotForTestV1(t, privacy),
		PrivacyDescriptorDigest: privacy, Entry: entry,
		AcquireHostFrame: func(request SurfaceHostAcquireRequestV1) (SurfaceHostFrameLeaseV1, error) {
			return SurfaceHostFrameLeaseV1{
				Handle: 1, Generation: request.Generation,
				PrivacyDescriptorDigest: privacy, Mapping: pixels,
			}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	for lane := uint32(0); lane < 4; lane++ {
		want := []string{
			fmt.Sprintf("tile=%d pass=0 offset=0 count=1024", lane),
			fmt.Sprintf("tile=%d pass=0 offset=1024 count=1024", lane),
			fmt.Sprintf("tile=%d pass=0 offset=2048 count=1024", lane),
			fmt.Sprintf("tile=%d pass=0 offset=3072 count=1024", lane),
			fmt.Sprintf("tile=%d pass=1 offset=0 count=1024", lane),
			fmt.Sprintf("tile=%d pass=1 offset=1024 count=1024", lane),
			fmt.Sprintf("tile=%d pass=1 offset=2048 count=1024", lane),
			fmt.Sprintf("tile=%d pass=1 offset=3072 count=1024", lane),
		}
		if !reflect.DeepEqual(entry.slices[lane], want) {
			t.Fatalf("lane %d closure order = %#v, want %#v", lane, entry.slices[lane], want)
		}
	}
}

func TestPersistentSurfaceWorkersV1LaneDispatchCannotCarryFramebuffer(t *testing.T) {
	for _, value := range []any{SurfaceSliceViewV1{}, surfacePersistentLaneDispatchV1{}} {
		typeOf := reflect.TypeOf(value)
		for index := 0; index < typeOf.NumField(); index++ {
			field := typeOf.Field(index)
			name := strings.ToLower(field.Name)
			if strings.Contains(name, "framebuffer") || strings.Contains(name, "destination") ||
				strings.Contains(
					name,
					"hostlease",
				) || field.Type == reflect.TypeOf(SurfaceHostFrameLeaseV1{}) {
				t.Fatalf("%s exposes forbidden field %s %s", typeOf, field.Name, field.Type)
			}
		}
	}
}

func TestPersistentScratchAndCacheCapPlusOneRejectBeforeHostAcquireV1(t *testing.T) {
	pool, mapping, kernel, privacy := openPersistentWorkersForTestV1(t, 64)
	defer closePersistentWorkersForTestV1(t, pool, mapping, kernel)
	plan := persistentPlanForTestV1(t, 64, 4)
	snapshot := persistentCacheSnapshotForTestV1(t, privacy)
	acquires := 0
	acquire := func(request SurfaceHostAcquireRequestV1) (SurfaceHostFrameLeaseV1, error) {
		acquires++
		return SurfaceHostFrameLeaseV1{
			Handle: 1, Generation: request.Generation,
			PrivacyDescriptorDigest: request.PrivacyDescriptorDigest,
			Mapping:                 make([]byte, request.RequiredBytes),
		}, nil
	}

	badPlanRaw := plan.Bytes()
	batchOffset := sectionOffsetForTestV1(t, badPlanRaw, SectionBatchV1)
	putU64V1(badPlanRaw, batchOffset+40, SurfaceScratchMaximumV1+1)
	writePlanDigestV1(badPlanRaw)
	badPlan := &PreparedRasterPlanV1{raw: badPlanRaw}
	copy(badPlan.digest[:], badPlanRaw[176:208])
	if _, err := pool.RenderV1(SurfacePersistentRenderRequestV1{
		Plan: badPlan, CacheSnapshot: snapshot, PrivacyDescriptorDigest: privacy,
		Entry: &persistentPatternEntryV1{}, AcquireHostFrame: acquire,
	}); err == nil || !strings.Contains(err.Error(), "scratch") {
		t.Fatalf("scratch cap+1 error = %v", err)
	}

	otherPrivacy := digestForTestV1("other persistent privacy")
	otherSnapshot := persistentCacheSnapshotForTestV1(t, otherPrivacy)
	if _, err := pool.RenderV1(SurfacePersistentRenderRequestV1{
		Plan: plan, CacheSnapshot: otherSnapshot, PrivacyDescriptorDigest: privacy,
		Entry: &persistentPatternEntryV1{}, AcquireHostFrame: acquire,
	}); err == nil || !strings.Contains(err.Error(), "privacy") {
		t.Fatalf("privacy substitution error = %v", err)
	}

	badCacheRaw := persistentOneEntryCacheSnapshotForTestV1(t, privacy).Bytes()
	putU64V1(badCacheRaw, CacheSnapshotHeaderBytesV1+40, MaxGlyphCacheBytesV1+1)
	writeCacheSnapshotDigestV1(badCacheRaw)
	badCache := &PreparedCacheSnapshotV1{raw: badCacheRaw}
	copy(badCache.digest[:], badCacheRaw[64:96])
	if _, err := pool.RenderV1(SurfacePersistentRenderRequestV1{
		Plan: plan, CacheSnapshot: badCache, PrivacyDescriptorDigest: privacy,
		Entry: &persistentPatternEntryV1{}, AcquireHostFrame: acquire,
	}); err == nil || !strings.Contains(err.Error(), "cache") {
		t.Fatalf("cache cap+1 error = %v", err)
	}
	if acquires != 0 {
		t.Fatalf("Host acquired %d times for pre-admission failures", acquires)
	}
}

func TestPersistentOutputOffsetOverflowRejectsAndCancelsWithoutMutationV1(t *testing.T) {
	pool, mapping, kernel, privacy := openPersistentWorkersForTestV1(t, 64)
	defer closePersistentWorkersForTestV1(t, pool, mapping, kernel)
	pixels := bytes.Repeat([]byte{0xa5}, 64*256*4)
	cache := persistentCacheSnapshotForTestV1(t, privacy)
	cacheDigest := sha256.Sum256(cache.Bytes())
	cancels := 0
	_, err := pool.RenderV1(SurfacePersistentRenderRequestV1{
		Plan: persistentPlanForTestV1(t, 64, 4), CacheSnapshot: cache,
		PrivacyDescriptorDigest: privacy, Entry: &persistentInvalidOutputEntryV1{},
		AcquireHostFrame: func(request SurfaceHostAcquireRequestV1) (SurfaceHostFrameLeaseV1, error) {
			return SurfaceHostFrameLeaseV1{
				Handle: 1, Generation: request.Generation,
				PrivacyDescriptorDigest: privacy, Mapping: pixels,
				Cancel: func() error { cancels++; return nil },
			}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "outside the exact node span") {
		t.Fatalf("output overflow error = %v", err)
	}
	if cancels != 1 {
		t.Fatalf("Host cancellation count = %d", cancels)
	}
	if !bytes.Equal(pixels, make([]byte, len(pixels))) {
		t.Fatal("failed frame left destination bytes mutable")
	}
	if sha256.Sum256(cache.Bytes()) != cacheDigest {
		t.Fatal("failed frame changed immutable cache snapshot")
	}
}

func TestPersistentOutputOffsetArithmeticCannotUnderflowV1(t *testing.T) {
	output := []byte{0xa5}
	execution := &surfacePersistentLaneExecutionV1{
		laneID: 0,
		input: &RasterPlanInputV1{Spans: []SpanInputV1{{
			Space: SpanLaneOutputV1, OwnerLane: 0, Offset: 0, Bytes: 1,
		}}},
		output: output, writePrefix: ^uint64(0),
	}
	view := &SurfaceSliceViewV1{execution: execution, node: NodeInputV1{OutputSpan: 0}}
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Errorf("overflowing output offset panicked: %v", recovered)
		}
	}()
	if err := view.WriteOutputV1(^uint64(0), []byte{0xff}); err == nil ||
		!strings.Contains(err.Error(), "outside the exact node span") {
		t.Fatalf("output arithmetic error = %v", err)
	}
	if !bytes.Equal(output, []byte{0xa5}) {
		t.Fatal("overflowing output offset changed guarded output")
	}
}

func TestPersistentGeneratedFailureCancelsWithoutDestinationOrCacheMutationV1(t *testing.T) {
	pool, mapping, kernel, privacy := openPersistentWorkersForTestV1(t, 64)
	defer closePersistentWorkersForTestV1(t, pool, mapping, kernel)
	pixels := bytes.Repeat([]byte{0xa5}, 64*256*4)
	cache := persistentCacheSnapshotForTestV1(t, privacy)
	cacheDigest := sha256.Sum256(cache.Bytes())
	cancels := 0
	_, err := pool.RenderV1(SurfacePersistentRenderRequestV1{
		Plan: persistentPlanForTestV1(t, 64, 4), CacheSnapshot: cache,
		PrivacyDescriptorDigest: privacy, Entry: &persistentFailingEntryV1{},
		AcquireHostFrame: func(request SurfaceHostAcquireRequestV1) (SurfaceHostFrameLeaseV1, error) {
			return SurfaceHostFrameLeaseV1{
				Handle: 1, Generation: request.Generation,
				PrivacyDescriptorDigest: privacy, Mapping: pixels,
				Cancel: func() error { cancels++; return nil },
			}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "generated slice failure") {
		t.Fatalf("generated failure error = %v", err)
	}
	if cancels != 1 {
		t.Fatalf("Host cancellation count = %d", cancels)
	}
	if !bytes.Equal(pixels, make([]byte, len(pixels))) {
		t.Fatal("failed frame left destination bytes mutable")
	}
	if sha256.Sum256(cache.Bytes()) != cacheDigest {
		t.Fatal("failed frame changed immutable cache snapshot")
	}
}

func TestPersistentTypedNilAndDuplicatePoolRejectBeforeHostAcquireV1(t *testing.T) {
	pool, mapping, kernel, privacy := openPersistentWorkersForTestV1(t, 64)
	defer closePersistentWorkersForTestV1(t, pool, mapping, kernel)
	acquires := 0
	var nilEntry persistentNilMapEntryV1
	_, err := pool.RenderV1(SurfacePersistentRenderRequestV1{
		Plan:                    persistentPlanForTestV1(t, 64, 4),
		CacheSnapshot:           persistentCacheSnapshotForTestV1(t, privacy),
		PrivacyDescriptorDigest: privacy, Entry: nilEntry,
		AcquireHostFrame: func(SurfaceHostAcquireRequestV1) (SurfaceHostFrameLeaseV1, error) {
			acquires++
			return SurfaceHostFrameLeaseV1{}, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "incomplete render request") {
		t.Fatalf("typed-nil entry error = %v", err)
	}
	if acquires != 0 {
		t.Fatalf("Host acquired %d times for typed-nil entry", acquires)
	}
	if _, err := mapping.OpenPersistentWorkersV1(kernel, 0, privacy); err == nil ||
		!strings.Contains(err.Error(), "ownership is unavailable") {
		t.Fatalf("duplicate pool error = %v", err)
	}
	if err := mapping.ShutdownV1(kernel); err == nil ||
		!strings.Contains(err.Error(), "busy or not ACTIVE") {
		t.Fatalf("live-pool shutdown error = %v", err)
	}
}

func TestPersistentScratchGuardFaultsAreFatalAndParentStateIsUnchangedV1(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux guard-page contract")
	}
	front := bytes.Repeat([]byte{0x41}, 4096)
	cache := bytes.Repeat([]byte{0x52}, 4096)
	frontDigest, cacheDigest := sha256.Sum256(front), sha256.Sum256(cache)
	for _, probe := range []string{"base-minus-one", "end", "far", "adjacent"} {
		command := exec.Command(os.Args[0], "-test.run=^TestPersistentScratchGuardFaultChildV1$")
		command.Env = append(os.Environ(), "TETRA_SURFACE_GUARD_PROBE="+probe)
		err := command.Run()
		exitError, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("probe %s did not fail by signal: %v", probe, err)
		}
		waitStatus, ok := exitError.ProcessState.Sys().(syscall.WaitStatus)
		if !ok || !waitStatus.Signaled() || waitStatus.Signal() != syscall.SIGSEGV {
			t.Fatalf("probe %s status = %v", probe, exitError.ProcessState)
		}
		if sha256.Sum256(front) != frontDigest || sha256.Sum256(cache) != cacheDigest {
			t.Fatalf("probe %s changed parent front/cache", probe)
		}
	}
}

func TestPersistentScratchGuardFaultChildV1(t *testing.T) {
	probe := os.Getenv("TETRA_SURFACE_GUARD_PROBE")
	if probe == "" {
		return
	}
	pool, _, _, _ := openPersistentWorkersForTestV1(t, 64)
	first := &pool.lanes[0].arena
	var address uintptr
	switch probe {
	case "base-minus-one":
		address = uintptr(unsafe.Pointer(&first.usable[0])) - 1
	case "end":
		address = uintptr(unsafe.Pointer(&first.usable[0])) + uintptr(len(first.usable))
	case "far":
		address = uintptr(unsafe.Pointer(&first.raw[len(first.raw)-1]))
	case "adjacent":
		address = uintptr(unsafe.Pointer(&pool.lanes[1].arena.raw[0]))
	default:
		t.Fatalf("unknown guard probe %q", probe)
	}
	resetSurfaceSIGSEGVForTestV1()
	*(*byte)(unsafe.Pointer(address)) = 0xff
	os.Exit(99)
}

func resetSurfaceSIGSEGVForTestV1() {
	action := struct {
		handler  uintptr
		flags    uintptr
		restorer uintptr
		mask     uintptr
	}{}
	_, _, errno := syscall.RawSyscall6(
		syscall.SYS_RT_SIGACTION,
		uintptr(syscall.SIGSEGV),
		uintptr(unsafe.Pointer(&action)),
		0,
		8,
		0,
		0,
	)
	if errno != 0 {
		os.Exit(98)
	}
	runtime.KeepAlive(&action)
}

func openPersistentWorkersForTestV1(
	t *testing.T,
	pLive uint32,
) (*SurfacePersistentWorkersV1, *SurfaceExecDomainMapArenaV1, *SurfaceKernelDomainV1, [32]byte) {
	t.Helper()
	registry := surfacePrivacyRegistryForTestV1()
	memory, err := NewSurfaceMemoryDomainV1(1, registry)
	if err != nil {
		t.Fatal(err)
	}
	kernel, err := NewSurfaceKernelDomainV1(pLive, 3)
	if err != nil {
		t.Fatal(err)
	}
	mapping := NewSurfaceExecDomainMapArenaV1()
	privacy := registry.Digests[0]
	if _, err := mapping.ResolveV1(memory, kernel, 0, privacy); err != nil {
		t.Fatal(err)
	}
	pool, err := mapping.OpenPersistentWorkersV1(kernel, 0, privacy)
	if err != nil {
		t.Fatal(err)
	}
	return pool, mapping, kernel, privacy
}

func closePersistentWorkersForTestV1(
	t *testing.T,
	pool *SurfacePersistentWorkersV1,
	mapping *SurfaceExecDomainMapArenaV1,
	kernel *SurfaceKernelDomainV1,
) {
	t.Helper()
	if err := pool.CloseV1(); err != nil {
		t.Error(err)
	}
	if err := mapping.ShutdownV1(kernel); err != nil {
		t.Error(err)
	}
}

func persistentPlanForTestV1(t *testing.T, pLive, laneCount uint32) *PreparedRasterPlanV1 {
	t.Helper()
	return preparePersistentPlanForTestV1(t, pLive, laneCount, false)
}

func persistentFusedPlanForTestV1(t *testing.T, pLive, laneCount uint32) *PreparedRasterPlanV1 {
	t.Helper()
	return preparePersistentPlanForTestV1(t, pLive, laneCount, true)
}

func preparePersistentPlanForTestV1(
	t *testing.T,
	pLive, laneCount uint32,
	fused bool,
) *PreparedRasterPlanV1 {
	t.Helper()
	if laneCount == 0 || laneCount > 4 || 4%laneCount != 0 {
		t.Fatalf("unsupported test lane count %d", laneCount)
	}
	privacy := surfacePrivacyRegistryForTestV1().Digests[0]
	source := sourceBundleForTestV1(t, privacy)
	binary.LittleEndian.PutUint32(source[68:72], 64)
	binary.LittleEndian.PutUint32(source[72:76], 256)
	rewriteSourceContentDigestV1(source)
	input := RasterPlanInputV1{
		Generation: 11, TopologyGeneration: 3, PLive: pLive, LaneCount: laneCount,
		LogicalWidth: 64, LogicalHeight: 256, DeviceWidth: 64, DeviceHeight: 256,
		DPR: 1, PixelFormat: PixelFormatBGRA8PremultipliedV1,
		ColorSpace: ColorSpaceSRGBV1, AlphaMode: AlphaModePremultipliedV1,
		SourceBundle: source, PrivacyDescriptorDigest: privacy,
		ClipSnapshots: []ClipSnapshotInputV1{{
			ParentClipSnapshotID: NoneIDV1, Kind: ClipRootV1,
			PrivacyClass:       PrivacyPublicV1,
			TransformQ16_16:    [6]int32{65536, 0, 0, 65536, 0, 0},
			BoundsDeviceI32:    [4]int32{0, 0, 64, 256},
			SourceRecordOffset: 0, SourceRecordBytes: 16,
		}},
		Immutable: RasterImmutableInputV1{
			AggregatePrivacyClass: PrivacyPublicV1, SourceCommandCount: 1,
			SourceSpanCount: 1, ClipSnapshotCount: 1,
			PrivacyDescriptorDigest: privacy,
		},
		ImmutablePayload: []byte{0, 0, 0, 0},
	}
	passCount := 1
	if fused {
		passCount = 2
	}
	input.Passes = make([]PassInputV1, passCount)
	input.Passes[0] = PassInputV1{Kind: PassRasterV1, FirstDependencyEdge: 0}
	if fused {
		input.Passes[1] = PassInputV1{
			Kind: PassCompositeV1, Flags: PassFlagFinalOutputV1,
			FirstDependencyEdge: 0, DependencyEdgeCount: 1,
		}
		input.Edges = []EdgeInputV1{{
			FromPass: 0, ToPass: 1, Kind: EdgeOrderV1,
			ProducerSpan: NoneIDV1, ConsumerSpan: NoneIDV1,
		}}
	} else {
		input.Passes[0].Flags = PassFlagFinalOutputV1
	}
	input.Spans = append(input.Spans, SpanInputV1{
		Space: SpanImmutableInputV1, AccessFlags: SpanAccessReadV1,
		OwnerLane: NoneIDV1, Bytes: 256, Alignment: 16,
		RowBytes: 16, RowStride: 16, RowCount: 1, Generation: 11,
	})
	tilesPerLane := uint32(4) / laneCount
	outputCursor := make([]uint64, laneCount)
	scratchCursor := make([]uint64, laneCount)
	terminalSpan := make([]uint32, 4)
	for lane := uint32(0); lane < laneCount; lane++ {
		for localTile := uint32(0); localTile < tilesPerLane; localTile++ {
			tile := lane*tilesPerLane + localTile
			for pass := 0; pass < passCount; pass++ {
				outputSpan := uint32(len(input.Spans))
				input.Spans = append(input.Spans, SpanInputV1{
					Space: SpanLaneOutputV1, AccessFlags: SpanAccessWriteV1,
					OwnerLane: lane, Offset: outputCursor[lane], Bytes: 64 * 64 * 4,
					Alignment: 64, RowBytes: 64 * 4, RowStride: 64 * 4,
					RowCount: 64, Generation: 11, Flags: SpanFlagExactOutputV1,
				})
				outputCursor[lane] += 64 * 64 * 4
				scratchSpan := uint32(len(input.Spans))
				input.Spans = append(input.Spans, SpanInputV1{
					Space:       SpanLaneScratchV1,
					AccessFlags: SpanAccessReadV1 | SpanAccessWriteV1,
					OwnerLane:   lane, Offset: scratchCursor[lane], Bytes: 64 * 64 * 4,
					Alignment: 64, RowBytes: 64 * 4, RowStride: 64 * 4,
					RowCount: 64, Generation: 11,
				})
				scratchCursor[lane] += 64 * 64 * 4
				node := NodeInputV1{
					PassID: uint32(pass), BatchID: 0, LaneID: lane,
					Kind: NodeRasterTileV1, Flags: NodeFlagZeroPadOutputV1,
					TileY: tile * 64, TileWidth: 64, TileHeight: 64,
					InputSpan: 0, OutputSpan: outputSpan, ScratchSpan: scratchSpan,
					FirstEdge: NoneIDV1, ClipSnapshotID: 0,
					PrivacyClass: PrivacyPublicV1, SourceRecordOffset: 0,
					SourceRecordBytes: 16, DiagnosticID: 0x53560002, SourceOpcode: 7,
				}
				if pass == 1 {
					node.Kind = NodeCompositeTileV1
					node.FirstEdge = 0
					node.SourceOpcode = 20
				}
				input.Nodes = append(input.Nodes, node)
				if pass == passCount-1 {
					terminalSpan[tile] = outputSpan
				}
			}
		}
	}
	for pass := range input.Passes {
		input.Passes[pass].FirstNode = 0
		input.Passes[pass].NodeCount = uint32(len(input.Nodes))
	}
	for tile := uint32(0); tile < 4; tile++ {
		destinationSpan := uint32(len(input.Spans))
		input.Spans = append(input.Spans, SpanInputV1{
			Space: SpanFrameDestinationV1, AccessFlags: SpanAccessWriteV1,
			OwnerLane: NoneIDV1, Offset: uint64(tile) * 64 * 64 * 4,
			Bytes: 64 * 64 * 4, Alignment: 64,
			RowBytes: 64 * 4, RowStride: 64 * 4, RowCount: 64,
			Generation: 11, Flags: SpanFlagExactOutputV1,
		})
		input.Commits = append(input.Commits, CommitInputV1{
			Kind: CommitCopyRowsV1, Flags: CommitFlagAfterBatchV1,
			LaneID: tile / tilesPerLane, SourceSpan: terminalSpan[tile],
			DestinationSpan: destinationSpan, CacheRef: NoneIDV1,
			CounterID: NoneIDV1, ByteCount: 64 * 64 * 4,
		})
	}
	var outputBytes, scratchBytes uint64
	for lane := uint32(0); lane < laneCount; lane++ {
		if outputCursor[lane] > outputBytes {
			outputBytes = outputCursor[lane]
		}
		if scratchCursor[lane] > scratchBytes {
			scratchBytes = scratchCursor[lane]
		}
	}
	input.Batches = []BatchInputV1{{
		TerminalPassID: uint32(passCount - 1), LaneCount: laneCount,
		Flags: BatchFlagLastInPlanV1, FirstNode: 0, NodeCount: uint32(len(input.Nodes)),
		FirstCommit: 0, CommitCount: uint32(len(input.Commits)),
		OutputBytes: outputBytes, ScratchBytes: scratchBytes,
	}}
	plan, err := PrepareRasterPlanV1(input)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func persistentCacheSnapshotForTestV1(t *testing.T, privacy [32]byte) *PreparedCacheSnapshotV1 {
	t.Helper()
	snapshot, err := PrepareCacheSnapshotV1(CacheSnapshotInputV1{
		Generation: 17, DescriptorDigest: DescriptorContractDigestV1,
		PrivacyDescriptorDigest: privacy,
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func persistentOneEntryCacheSnapshotForTestV1(
	t *testing.T,
	privacy [32]byte,
) *PreparedCacheSnapshotV1 {
	t.Helper()
	payload := []byte("persistent-cache-entry")
	snapshot, err := PrepareCacheSnapshotV1(CacheSnapshotInputV1{
		Generation: 17, DescriptorDigest: DescriptorContractDigestV1,
		PrivacyDescriptorDigest: privacy,
		Entries: []CacheSnapshotEntryInputV1{{
			SlotPlusOne: 1, Class: CacheGlyphV1, SlotGeneration: 1,
			LastUsedGeneration: 17, AccountedBytes: uint64(len(payload)),
			SourceIdentityDigest:    sha256.Sum256(payload),
			PrivacyDescriptorDigest: privacy, Payload: payload,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func persistentPixelsForTestV1() []byte {
	pixels := make([]byte, 64*256*4)
	for y := uint32(0); y < 256; y++ {
		for x := uint32(0); x < 64; x++ {
			at := int((y*64 + x) * 4)
			pixels[at] = byte(x)
			pixels[at+1] = byte(y)
			pixels[at+2] = byte(x ^ y)
			pixels[at+3] = 0xff
		}
	}
	return pixels
}

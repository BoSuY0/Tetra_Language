//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

func TestTaskScopeWaitNativeV1ClosedConstructor(t *testing.T) {
	code, entries := tswnCodeV1(t)
	second, err := execkernel.BuildTaskScopeWaitNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(code.Code)
	if hex.EncodeToString(sum[:]) != execkernel.TaskScopeWaitNativeCodeSHA256V1 ||
		!bytes.Equal(code.Code, second.Code) {
		t.Fatal("constructor digest or determinism changed")
	}
	for _, offset := range entries {
		if offset%16 != 0 || int(offset) >= len(code.Code) {
			t.Fatalf("entry offset %d", offset)
		}
	}
	g := execkernel.TaskScopeWaitNativeLayoutV1()
	var reg ActorScopeRegistryV1
	var owner ActorScopeOwnerV1
	var row TaskScopeRowV1
	var slot ActorSlotV1
	var image StructuredScopeMappingImageV1
	for _, check := range []struct {
		name   string
		want   uintptr
		native int
	}{
		{"registry control", unsafe.Offsetof(reg.Control), g.RegistryControl},
		{"registry root", unsafe.Offsetof(reg.RuntimeRootGeneration), g.RegistryRoot},
		{"registry bytes", unsafe.Offsetof(reg.MappingBytes), g.RegistryBytes},
		{"registry owners", unsafe.Offsetof(reg.OwnerCount), g.RegistryOwners},
		{"registry per owner", unsafe.Offsetof(reg.ScopesPerOwner), g.RegistryPerOwner},
		{"registry rows", unsafe.Offsetof(reg.ScopeRowCount), g.RegistryRows},
		{"registry digests", unsafe.Offsetof(reg.SourceAPIDigest), g.RegistryDigests},
		{"owner control", unsafe.Offsetof(owner.Control), g.OwnerControl},
		{"owner identity", unsafe.Offsetof(owner.OwnerIdentity), g.OwnerIdentity},
		{"owner generation", unsafe.Offsetof(owner.OwnerGeneration), g.OwnerGeneration},
		{"owner kind", unsafe.Offsetof(owner.OwnerKind), g.OwnerKind},
		{"owner digest", unsafe.Offsetof(owner.OwnerContractDigest), g.OwnerDigest},
		{"row control", unsafe.Offsetof(row.Control), g.RowControl},
		{"row generation", unsafe.Offsetof(row.ScopeGeneration), g.RowGeneration},
		{"row ref", unsafe.Offsetof(row.SelfRef), g.RowRef},
		{"row epoch", unsafe.Offsetof(row.CompletionEpoch), g.RowEpoch},
		{"slot generation", unsafe.Offsetof(slot.Generation), g.SlotGeneration},
		{"slot waiter", unsafe.Offsetof(slot.WaiterWord), g.SlotWaiter},
		{"slot flags", unsafe.Offsetof(slot.SlotFlags), g.SlotFlags},
		{"slot target", unsafe.Offsetof(slot.WaitTarget), g.SlotTarget},
		{"owner rows", unsafe.Offsetof(image.Owners),
			execkernel.TaskScopeWaitNativeOwnerOffsetV1},
		{"scope rows", unsafe.Offsetof(image.Scopes),
			execkernel.TaskScopeWaitNativeScopeOffsetV1},
		{"mapping bytes", unsafe.Sizeof(image),
			execkernel.TaskScopeWaitNativeMappingBytesV1},
		{"slot bytes", unsafe.Sizeof(slot), execkernel.TaskScopeWaitNativeSlotBytesV1},
	} {
		if check.want != uintptr(check.native) {
			t.Fatalf("%s: model %d native %d", check.name, check.want, check.native)
		}
	}
	if g.AuthControl != 0 || g.AuthKind != 8 || g.AuthRoot != 16 ||
		g.AuthIdentity != 24 || g.AuthGeneration != 32 || g.AuthDigest != 40 ||
		g.AuthRegistryDigests != 72 || g.ArgOwnerGeneration != 0 ||
		g.ArgActorGeneration != 8 || g.ArgExpected != 16 || g.ArgTarget != 24 ||
		unsafe.Sizeof(ActorWaitTargetV1{}) != 32 {
		t.Fatal("authority or argument geometry changed")
	}
	t.Logf("bytes=%d sha256=%x entries=%v layout=exact", len(code.Code), sum, entries)
}

func TestTaskScopeWaitNativeV1HasNoProductionCaller(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	owner := filepath.Join(root, "internal", "buildruntime", "execkernel",
		"task_scope_wait_native_v1.go")
	files, refs := 0, 0
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			path == owner {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files++
		if !bytes.Contains(raw, []byte("TaskScopeWaitNative")) &&
			!bytes.Contains(raw, []byte("tsw")) {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, raw, 0)
		if err != nil {
			return err
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if ident, ok := node.(*ast.Ident); ok &&
				(strings.Contains(ident.Name, "TaskScopeWaitNative") ||
					strings.HasPrefix(ident.Name, "tsw")) {
				refs++
				t.Errorf("%s names %s", path, ident.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 || refs != 0 {
		t.Fatalf("production files=%d references=%d", files, refs)
	}
	t.Logf("production files=%d references=%d", files, refs)
}

func TestTaskScopeWaitNativeV1MatchesGoModel(t *testing.T) {
	f := tswnNewFixtureV1(t)
	if f.ad.ref.OwnerMajorOrdinalPlusOne != 34 || f.ad.ref.Generation != 1 {
		t.Fatalf("unexpected fixture scope %+v", f.ad.ref)
	}
	type expectation struct {
		item tswnCaseV1
		want [2]uint64
	}
	var cases []expectation
	add := func(name string, entry int, status, value uint64, change func(*tswnCaseV1)) {
		item := f.base(entry)
		item.name = name
		if change != nil {
			change(&item)
		}
		cases = append(cases, expectation{item: item, want: [2]uint64{status, value}})
	}
	const (
		ok        = uint64(execkernel.TaskScopeWaitNativeAppliedV1)
		no        = uint64(execkernel.TaskScopeWaitNativeRefusedV1)
		invalid   = uint64(execkernel.TaskScopeWaitNativeReasonInvalidV1)
		stale     = uint64(execkernel.TaskScopeWaitNativeReasonStaleV1)
		corrupt   = uint64(execkernel.TaskScopeWaitNativeReasonCorruptV1)
		notready  = uint64(execkernel.TaskScopeWaitNativeReasonNotReadyV1)
		exhausted = uint64(execkernel.TaskScopeWaitNativeReasonExhaustedV1)
	)
	row := tswnRowCellV1 + int(tsadRowAddrV1-tsadRowPageV1)
	slot := tswnSlotCellV1 + tswnSlotOffsetV1
	args := tswnAuthCellV1 + tswnArgsOffsetV1
	ownerGeneration := tswnPageV1 + tsadOwnerV1*256 + ActorScopeOwnerV1OwnerGenerationOffsetV1
	for _, state := range []TaskScopeStateV1{
		TaskScopeOpenV1, TaskScopeCancelingV1, TaskScopeDrainingV1, TaskScopeClosedV1,
	} {
		for entry := tswnArmV1; entry <= tswnClearV1; entry++ {
			status, value := ok, []uint64{0x2d, 0x2e, 0x2f, 0x20}[entry]
			if state == TaskScopeClosedV1 && entry != tswnClearV1 {
				status, value = no, stale
				if entry == tswnNotifyV1 {
					value = notready
				}
			}
			add(fmt.Sprintf("state %d entry %d", state, entry), entry, status, value,
				func(item *tswnCaseV1) {
					control, err := EncodeTaskScopeControlV1(state, 0, 1)
					if err != nil {
						t.Fatal(err)
					}
					acndPutV1(item.cell, row+TaskScopeRowV1ControlOffsetV1,
						control)
				})
		}
	}
	add("park changed epoch", tswnParkV1, ok, 0x2f, func(c *tswnCaseV1) {
		acndPutV1(c.cell, row+TaskScopeRowV1CompletionEpochOffsetV1, 1)
	})
	add("notify unchanged epoch", tswnNotifyV1, no, notready, func(c *tswnCaseV1) {
		acndPutV1(c.cell, row+TaskScopeRowV1CompletionEpochOffsetV1, 0)
	})
	add("park after notification", tswnParkV1, no, corrupt, func(c *tswnCaseV1) {
		acndPutV1(c.cell, row+TaskScopeRowV1CompletionEpochOffsetV1, 1)
		acndPutV1(c.cell, slot+ActorSlotWaiterWordOffsetV1, 0x2f)
	})
	add("notify parked", tswnNotifyV1, ok, 0x2f, func(c *tswnCaseV1) {
		acndPutV1(c.cell, slot+ActorSlotWaiterWordOffsetV1, 0x2e)
	})
	add("notify already notified", tswnNotifyV1, no, stale, func(c *tswnCaseV1) {
		acndPutV1(c.cell, slot+ActorSlotWaiterWordOffsetV1, 0x2f)
	})
	add("arm max minus one", tswnArmV1, ok, 0xfffffffffffffffd, func(c *tswnCaseV1) {
		acndPutV1(c.cell, slot+ActorSlotWaiterWordOffsetV1, 0xffffffffffffffe0)
	})
	add("arm exhausted", tswnArmV1, no, exhausted, func(c *tswnCaseV1) {
		acndPutV1(c.cell, slot+ActorSlotWaiterWordOffsetV1, 0xfffffffffffffff0)
	})
	add("actor generation max", tswnArmV1, ok, 0x2d, func(c *tswnCaseV1) {
		acndPutV1(c.cell, slot+ActorSlotGenerationOffsetV1, ^uint64(0))
		acndPutV1(c.cell, args+8, ^uint64(0))
	})
	add("actor generation mismatch", tswnArmV1, no, invalid, func(c *tswnCaseV1) {
		acndPutV1(c.cell, args+8, 502)
	})
	add("actor kind mismatch", tswnArmV1, no, invalid, func(c *tswnCaseV1) {
		acndPutV1(c.cell, slot+ActorSlotSlotFlagsOffsetV1, 1)
	})
	add("scope generation max", tswnArmV1, ok, 0x2d, func(c *tswnCaseV1) {
		max := uint64(1<<56) - 1
		c.args[3] = max
		control, err := EncodeTaskScopeControlV1(TaskScopeOpenV1, 0, max)
		if err != nil {
			t.Fatal(err)
		}
		acndPutV1(c.cell, row+TaskScopeRowV1ControlOffsetV1, control)
		acndPutV1(c.cell, row+TaskScopeRowV1ScopeGenerationOffsetV1, max)
		acndPutV1(c.cell, row+TaskScopeRowV1SelfRefOffsetV1+8, max)
	})
	for entry := tswnArmV1; entry <= tswnClearV1; entry++ {
		status, value := no, stale
		if entry == tswnNotifyV1 {
			value = notready
		} else if entry == tswnClearV1 {
			status, value = ok, 0x20
		}
		name := fmt.Sprintf("stale owner %d", entry)
		add(name, entry, status, value, func(c *tswnCaseV1) {
			acndPutV1(c.cell, ownerGeneration, tsadOwnerGenV1+1)
		})
		name = fmt.Sprintf("stale scope %d", entry)
		add(name, entry, status, value, func(c *tswnCaseV1) {
			acndPutV1(c.cell, row+TaskScopeRowV1ScopeGenerationOffsetV1, 2)
		})
	}
	add("invalid arm ref", tswnArmV1, no, invalid, func(c *tswnCaseV1) { c.args[2] = 0 })
	add("invalid park ref", tswnParkV1, no, invalid, func(c *tswnCaseV1) {
		for i := 0; i < 4; i++ {
			c.cell[args+24+i] = 0
		}
	})
	add("invalid notify ref", tswnNotifyV1, no, notready, func(c *tswnCaseV1) {
		for i := 0; i < 4; i++ {
			c.cell[args+24+i] = 0
		}
	})
	for _, entry := range []int{tswnParkV1, tswnNotifyV1, tswnClearV1} {
		value := stale
		if entry == tswnClearV1 {
			value = invalid
		}
		name := fmt.Sprintf("target mismatch %d", entry)
		add(name, entry, no, value, func(c *tswnCaseV1) {
			c.cell[args+24+4] ^= 1
		})
	}
	for entry := tswnArmV1; entry <= tswnNotifyV1; entry++ {
		name := fmt.Sprintf("owner high byte %d", entry)
		add(name, entry, no, stale, func(c *tswnCaseV1) {
			c.cell[tswnPageV1+tsadOwnerV1*256+ActorScopeOwnerV1OwnerKindOffsetV1+1] = 1
			c.force = tswnForcedV1(no, stale)
		})
		model := cases[len(cases)-1].item
		model.force = nil
		wantWord := []uint64{0x2d, 0x2e, 0x2f}[entry]
		if got := tswnModelV1(t, f, model).result; got != [2]uint64{ok, wantWord} {
			t.Fatalf("owner high byte model entry %d: got %v", entry, got)
		}
	}
	for start := 0; start < len(cases); start += tswnBatchV1 {
		end := min(start+tswnBatchV1, len(cases))
		batch := make([]tswnCaseV1, end-start)
		for i, item := range cases[start:end] {
			if model := tswnModelV1(t, f, item.item); model.result != item.want {
				t.Fatalf("%s: model %v expected %v",
					item.item.name, model.result, item.want)
			}
			batch[i] = item.item
		}
		tswnDiffBatchV1(t, f, batch)
	}
	tswnTraceArmRecheckV1(t, f)
	tswnTraceNotifyRetryV1(t, f)
	tswnAuthorityDivergenceV1(t, f)
	t.Logf("model cases=%d; arm=0x2d park=0x2e changed=0x2f clear=0x20", len(cases))
}

func tswnAuthorityDivergenceV1(t *testing.T, f *tswnFixtureV1) {
	t.Helper()
	forged := f.base(tswnArmV1)
	regDigest := ActorScopeRegistryV1SourceAPIDigestOffsetV1
	authDigest := tswnAuthCellV1 + tswnAuthOffsetV1 + 72
	forged.cell[regDigest] ^= 1
	forged.cell[authDigest] ^= 1
	model := tswnModelV1(t, f, forged)
	if model.result != [2]uint64{execkernel.TaskScopeWaitNativeRefusedV1,
		execkernel.TaskScopeWaitNativeReasonStaleV1} {
		t.Fatalf("forged authority model result=%v", model.result)
	}
	native := tswnRunBatchV1(t, []tswnCaseV1{forged})[0]
	baseline := tswnModelV1(t, f, f.base(tswnArmV1))
	baseline.cell[regDigest] ^= 1
	baseline.cell[authDigest] ^= 1
	if native.result != [2]uint64{execkernel.TaskScopeWaitNativeAppliedV1, 0x2d} ||
		!bytes.Equal(native.cell, baseline.cell) {
		t.Fatalf("forged authority native=%v imageEqual=%v", native.result,
			bytes.Equal(native.cell, baseline.cell))
	}

	item := f.base(tswnArmV1)
	native = tswnRunBatchV1(t, []tswnCaseV1{item})[0]
	f.load(item.cell)
	rows := f.ad.runtime.scopeRows[tsadOwnerV1]
	f.ad.runtime.scopeRows[tsadOwnerV1] = nil
	_, _, err := f.kernel.ArmActorScopeWaitV1(f.actor, 501, f.ad.ref, tsadOwnerGenV1)
	f.ad.runtime.scopeRows[tsadOwnerV1] = rows
	if err != ErrStructuredScopeStaleV1 ||
		native.result != [2]uint64{execkernel.TaskScopeWaitNativeAppliedV1, 0x2d} {
		t.Fatalf("private scopeRows model=%v native=%v", err, native.result)
	}
	t.Log("native-only divergences: high OwnerKind, trusted digest and scopeRows assertion")
}

func TestTaskScopeWaitNativeV1RefusalsDoNotWrite(t *testing.T) {
	start := time.Now()
	f := tswnNewFixtureV1(t)
	count, applied, refused, forced := 0, 0, 0, 0
	batch := make([]tswnCaseV1, 0, tswnBatchV1)
	kind := tswnPageV1 + tsadOwnerV1*256 + ActorScopeOwnerV1OwnerKindOffsetV1
	stale := uint64(execkernel.TaskScopeWaitNativeReasonStaleV1)
	notready := uint64(execkernel.TaskScopeWaitNativeReasonNotReadyV1)
	refusedStatus := uint64(execkernel.TaskScopeWaitNativeRefusedV1)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		a, r := tswnDiffBatchV1(t, f, batch)
		applied += a
		refused += r
		batch = batch[:0]
	}
	for entry := tswnArmV1; entry <= tswnClearV1; entry++ {
		base := f.base(entry)
		for offset := 0; offset < tswnCellV1; offset++ {
			for _, mask := range []byte{0x01, 0x80} {
				item := base
				item.cell = acndCloneV1(base.cell)
				item.cell[offset] ^= mask
				item.name = tswnNameV1(entry, offset, mask)
				block := offset >= tswnAuthCellV1+tswnAuthOffsetV1 &&
					offset < tswnAuthCellV1+tswnAuthOffsetV1+
						execkernel.TaskScopeWaitNativeAuthorityBytesV1
				highKind := offset > kind && offset < kind+4
				if entry != tswnClearV1 && (block || highKind) {
					reason := stale
					if entry == tswnNotifyV1 && block {
						reason = notready
					}
					item.force = tswnForcedV1(refusedStatus, reason)
					forced++
				}
				batch = append(batch, item)
				count++
				if len(batch) == cap(batch) {
					flush()
				}
			}
		}
	}
	flush()
	if count != 163840 || applied == 0 || refused == 0 || applied+refused != count {
		t.Fatalf("flips=%d applied=%d refused=%d forced=%d",
			count, applied, refused, forced)
	}
	t.Logf("flips=%d applied=%d refused=%d native-only=%d elapsed=%s",
		count, applied, refused, forced, time.Since(start))
}

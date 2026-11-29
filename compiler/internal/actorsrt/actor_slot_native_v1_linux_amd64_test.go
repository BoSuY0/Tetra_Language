//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

// This differential suite runs the unselected V1-063A ActorSlot native Code
// in static ELF executables and compares every slot or ACTOR_TASK record
// image, status and returned word with the generated Go model.
const (
	asndCodeV1      = uint64(0x401000)
	asndControlV1   = uint64(0x1000000)
	asndArenaV1     = uint64(0x2000000)
	asndResultsV1   = uint64(0x3000000)
	asndBatchCaseV1 = 4096
	asndBatchStepV1 = 8192
	asndSlotV1      = 512
	asndRecordV1    = 1024
)

const (
	asndLifecycleV1 = iota
	asndRetireV1
	asndArmV1
	asndParkV1
	asndNotifyV1
	asndClearV1
	asndPublishV1
)

type asndStepV1 struct {
	entry   int
	rawBase bool
	args    [6]uint64
}

type asndCaseV1 struct {
	name  string
	image []byte
	steps []asndStepV1
}

type asndOutcomeV1 struct {
	image   []byte
	results [][2]uint64
}

type asndRegionV1 struct {
	base uint64
	size int
	data []byte
}

func asndPutV1(raw []byte, offset int, value uint64) {
	binary.LittleEndian.PutUint64(raw[offset:], value)
}

func asndGetV1(raw []byte, offset int) uint64 {
	return binary.LittleEndian.Uint64(raw[offset:])
}

func asndMagicV1(reg int) uint64 { return 0x6b17c0de00000000 + uint64(reg)<<8 }

var asndCalleeV1 = []int{3, 5, 12, 13, 14, 15}

// asndAsmV1 is the fixture driver encoder.
type asndAsmV1 struct {
	code  []byte
	calls [][2]int
	fails []int
}

func (a *asndAsmV1) emit(raw ...byte) { a.code = append(a.code, raw...) }

func (a *asndAsmV1) u32(value uint32) {
	a.code = binary.LittleEndian.AppendUint32(a.code, value)
}

func (a *asndAsmV1) movabs(reg int, value uint64) {
	a.emit(0x48|byte(reg>>3), 0xb8|byte(reg&7))
	a.code = binary.LittleEndian.AppendUint64(a.code, value)
}

// storeR11 emits mov [r11+disp32], src.
func (a *asndAsmV1) storeR11(disp uint32, src int) {
	a.emit(0x49|byte(src>>3)<<2, 0x89, 0x80|byte(src&7)<<3|3)
	a.u32(disp)
}

func (a *asndAsmV1) jneFail() {
	a.emit(0x0f, 0x85)
	a.fails = append(a.fails, len(a.code))
	a.u32(0)
}

func (a *asndAsmV1) call(entry int) {
	a.emit(0xe8)
	a.calls = append(a.calls, [2]int{len(a.code), entry})
	a.u32(0)
}

func (a *asndAsmV1) exit(status uint32) {
	a.emit(0xb8, 0xe7, 0, 0, 0, 0xbf)
	a.u32(status)
	a.emit(0x0f, 0x05, 0x0f, 0x0b)
}

func asndEntriesV1(code execkernel.ActorSlotNativeCodeV1) []uint32 {
	return []uint32{
		code.LifecycleCASOffset, code.RetireOffset, code.ArmOffset, code.ParkOffset,
		code.NotifyOffset, code.ClearOffset, code.PublishOffset,
	}
}

func asndELFV1(t *testing.T, code []byte, regions []asndRegionV1) []byte {
	t.Helper()
	image := make([]byte, 4096+len(code))
	copy(image[4096:], code)
	type segment struct {
		flags                uint32
		offset, base, nbytes uint64
	}
	segments := []segment{{5, 0, 0x400000, uint64(len(image))}}
	for _, region := range regions {
		offset := (len(image) + 4095) &^ 4095
		image = append(image, make([]byte, offset-len(image)+region.size)...)
		copy(image[offset:], region.data)
		segments = append(segments,
			segment{6, uint64(offset), region.base, uint64(region.size)})
	}
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:18], 2)
	binary.LittleEndian.PutUint16(image[18:20], 62)
	binary.LittleEndian.PutUint32(image[20:24], 1)
	binary.LittleEndian.PutUint64(image[24:32], asndCodeV1)
	binary.LittleEndian.PutUint64(image[32:40], 64)
	binary.LittleEndian.PutUint16(image[52:54], 64)
	binary.LittleEndian.PutUint16(image[54:56], 56)
	binary.LittleEndian.PutUint16(image[56:58], uint16(len(segments)))
	for index, segment := range segments {
		ph := image[64+index*56:][:56]
		binary.LittleEndian.PutUint32(ph[0:4], 1)
		binary.LittleEndian.PutUint32(ph[4:8], segment.flags)
		binary.LittleEndian.PutUint64(ph[8:16], segment.offset)
		binary.LittleEndian.PutUint64(ph[16:24], segment.base)
		binary.LittleEndian.PutUint64(ph[24:32], segment.base)
		binary.LittleEndian.PutUint64(ph[32:40], segment.nbytes)
		binary.LittleEndian.PutUint64(ph[40:48], segment.nbytes)
		binary.LittleEndian.PutUint64(ph[48:56], 4096)
	}
	return image
}

// asndRunBatchV1 places case i at arena+i*stride, calls every step from
// one thread, checks the callee-saved registers, RSP and DF, and dumps the
// arena and the per-step RAX/RDX results.
func asndRunBatchV1(
	t *testing.T, slot execkernel.ActorSlotNativeCodeV1, stride int, cases []asndCaseV1,
) []asndOutcomeV1 {
	t.Helper()
	a := &asndAsmV1{}
	a.movabs(11, asndControlV1)
	a.emit(0x49, 0x89, 0x23) // mov [r11], rsp
	for _, reg := range asndCalleeV1 {
		a.movabs(reg, asndMagicV1(reg))
	}
	arena := make([]byte, stride*len(cases))
	step := 0
	for index, item := range cases {
		if len(item.image) != stride {
			t.Fatalf("%s: image is %d bytes, want %d", item.name, len(item.image), stride)
		}
		copy(arena[index*stride:], item.image)
		for _, call := range item.steps {
			args := call.args
			if !call.rawBase {
				args[0] = asndArenaV1 + uint64(index*stride)
			}
			for arg, reg := range []int{7, 6, 2, 1, 8, 9} {
				a.movabs(reg, args[arg])
			}
			a.call(call.entry)
			a.movabs(11, asndResultsV1+uint64(step)*16)
			a.storeR11(0, 0)
			a.storeR11(8, 2)
			step++
		}
	}
	for _, reg := range asndCalleeV1 {
		a.movabs(11, asndMagicV1(reg))
		a.emit(0x4c|byte(reg>>3), 0x39, 0xd8|byte(reg&7)) // cmp reg, r11
		a.jneFail()
	}
	a.movabs(11, asndControlV1)
	a.emit(0x49, 0x3b, 0x23) // cmp rsp, [r11]
	a.jneFail()
	a.emit(0x9c, 0x58, 0x25, 0x00, 0x04, 0x00, 0x00) // pushfq; pop rax; and eax, DF
	a.jneFail()
	results := make([]byte, 16*step)
	dumps := []asndRegionV1{
		{asndArenaV1, len(arena), arena},
		{asndResultsV1, len(results), results},
	}
	for _, dump := range dumps {
		a.emit(0xb8, 1, 0, 0, 0, 0xbf, 1, 0, 0, 0)
		a.movabs(6, dump.base)
		a.emit(0xba)
		a.u32(uint32(dump.size))
		a.emit(0x0f, 0x05, 0x48, 0x3d)
		a.u32(uint32(dump.size))
		a.jneFail()
	}
	a.exit(0)
	failure := len(a.code)
	a.exit(99)
	for len(a.code)%16 != 0 {
		a.emit(0xcc)
	}
	start := len(a.code)
	a.code = append(a.code, slot.Code...)
	entries := asndEntriesV1(slot)
	for _, call := range a.calls {
		target := start + int(entries[call[1]])
		binary.LittleEndian.PutUint32(a.code[call[0]:], uint32(int32(target-call[0]-4)))
	}
	for _, at := range a.fails {
		binary.LittleEndian.PutUint32(a.code[at:], uint32(int32(failure-at-4)))
	}
	regions := append([]asndRegionV1{{asndControlV1, 4096, nil}}, dumps...)
	if asndArenaV1+uint64(len(arena)) > asndResultsV1 {
		t.Fatal("fixture arena overlaps the results")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "actor-slot-diff")
	if err := os.WriteFile(path, asndELFV1(t, a.code, regions), 0o755); err != nil {
		t.Fatal(err)
	}
	stdout, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	var stderr bytes.Buffer
	command.Stdout, command.Stderr = stdout, &stderr
	if err := command.Run(); err != nil || stderr.Len() != 0 {
		t.Fatalf("native ActorSlot batch: %v (timeout %v) stderr %q",
			err, ctx.Err(), stderr.String())
	}
	out, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(arena)+len(results) {
		t.Fatalf("native ActorSlot dump = %d bytes, want %d", len(out), len(arena)+len(results))
	}
	gotArena, gotResults := out[:len(arena)], out[len(arena):]
	outcomes := make([]asndOutcomeV1, len(cases))
	step = 0
	for index, item := range cases {
		outcomes[index].image = append([]byte(nil), gotArena[index*stride:][:stride]...)
		for range item.steps {
			outcomes[index].results = append(outcomes[index].results, [2]uint64{
				asndGetV1(gotResults, step*16), asndGetV1(gotResults, step*16+8),
			})
			step++
		}
	}
	return outcomes
}

var asndExecutablesV1 int

func runActorSlotNativeCasesV1(t *testing.T, stride int, cases []asndCaseV1) []asndOutcomeV1 {
	t.Helper()
	slot, err := execkernel.BuildActorSlotNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateActorSlotNativeCodeV1(slot); err != nil {
		t.Fatal(err)
	}
	var outcomes []asndOutcomeV1
	for start := 0; start < len(cases); {
		end, steps := start, 0
		for end < len(cases) && end-start < asndBatchCaseV1 &&
			steps+len(cases[end].steps) <= asndBatchStepV1 {
			steps += len(cases[end].steps)
			end++
		}
		outcomes = append(outcomes, asndRunBatchV1(t, slot, stride, cases[start:end])...)
		asndExecutablesV1++
		start = end
	}
	return outcomes
}

// asndCompareV1 requires byte-identical images and equal results, and that
// every single-step refusal leaves the image unchanged. It returns the
// REFUSED, APPLIED and LOST counts.
func asndCompareV1(
	t *testing.T, cases []asndCaseV1, want, got []asndOutcomeV1,
) [3]int {
	t.Helper()
	var counts [3]int
	for index, item := range cases {
		if !bytes.Equal(want[index].image, got[index].image) {
			for offset := range want[index].image {
				if want[index].image[offset] != got[index].image[offset] {
					t.Fatalf("%s: image byte %d native %#x, model %#x", item.name, offset,
						got[index].image[offset], want[index].image[offset])
				}
			}
		}
		for step := range item.steps {
			if got[index].results[step] != want[index].results[step] {
				t.Fatalf("%s: step %d native %#x, model %#x", item.name, step,
					got[index].results[step], want[index].results[step])
			}
			status := got[index].results[step][0]
			if status > 2 {
				t.Fatalf("%s: status %d", item.name, status)
			}
			counts[status]++
			if status == execkernel.ActorSlotNativeRefusedV1 &&
				(got[index].results[step][1] != 0 ||
					(len(item.steps) == 1 && !bytes.Equal(item.image, got[index].image))) {
				t.Fatalf("%s: refusal returned a word or changed the image", item.name)
			}
		}
	}
	return counts
}

func asndStatusV1(err error, applied, observed uint64) [2]uint64 {
	switch {
	case err == nil:
		return [2]uint64{execkernel.ActorSlotNativeAppliedV1, applied}
	case strings.Contains(err.Error(), "CAS lost"):
		return [2]uint64{execkernel.ActorSlotNativeLostV1, observed}
	default:
		return [2]uint64{execkernel.ActorSlotNativeRefusedV1, 0}
	}
}

func asndTargetV1(args [6]uint64) ActorWaitTargetV1 {
	return ActorWaitTargetV1{
		TargetPlusOne:    uint32(args[2]),
		TargetKind:       uint32(args[2] >> 32),
		TargetGeneration: args[3],
		WaiterGeneration: args[4],
		ObservedEpoch:    args[5],
	}
}

// asndModelSlotStepV1 runs one slot step on the generated Go model.
func asndModelSlotStepV1(t *testing.T, slot *ActorSlotV1, step asndStepV1) [2]uint64 {
	t.Helper()
	args := step.args
	target := asndTargetV1(args)
	switch step.entry {
	case asndLifecycleV1:
		err := slot.CompareAndSwapLifecycleV1(args[1], args[2])
		return asndStatusV1(err, args[2], slot.LifecycleWord.Load())
	case asndArmV1:
		if args[1] > math.MaxUint8 {
			t.Fatal("ARM kind exceeds the model kind width")
		}
		word, err := slot.ArmActorWaitV1(ActorWaitKindV1(args[1]), target)
		return asndStatusV1(err, word, slot.WaiterWord.Load())
	case asndParkV1:
		word, err := slot.ParkActorWaitV1(args[1], target)
		return asndStatusV1(err, word, slot.WaiterWord.Load())
	case asndNotifyV1:
		err := slot.NotifyActorWaitV1(args[1], target)
		return asndStatusV1(err, slot.WaiterWord.Load(), slot.WaiterWord.Load())
	case asndClearV1:
		err := slot.ClearActorWaitV1(args[1], target)
		return asndStatusV1(err, slot.WaiterWord.Load(), slot.WaiterWord.Load())
	}
	t.Fatalf("model slot step %d", step.entry)
	return [2]uint64{}
}

// asndModelSlotV1 runs a case on an ActorSlotV1 holding the start image.
func asndModelSlotV1(t *testing.T, item asndCaseV1) asndOutcomeV1 {
	t.Helper()
	words := make([]uint64, asndSlotV1/8)
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), asndSlotV1)
	copy(raw, item.image)
	slot := (*ActorSlotV1)(unsafe.Pointer(&words[0]))
	var outcome asndOutcomeV1
	for _, step := range item.steps {
		outcome.results = append(outcome.results, asndModelSlotStepV1(t, slot, step))
	}
	outcome.image = append([]byte(nil), raw...)
	return outcome
}

func asndModelSlotsV1(t *testing.T, cases []asndCaseV1) []asndOutcomeV1 {
	t.Helper()
	want := make([]asndOutcomeV1, len(cases))
	for index, item := range cases {
		want[index] = asndModelSlotV1(t, item)
	}
	return want
}

// asndPatternSlotV1 fills every byte with a position pattern so a stray
// native store shows in the image comparison.
func asndPatternSlotV1() []byte {
	image := make([]byte, asndSlotV1)
	for offset := range image {
		image[offset] = byte(offset*7 + 0x31)
	}
	return image
}

func asndOneV1(name string, image []byte, entry int, args ...uint64) asndCaseV1 {
	var step asndStepV1
	step.entry = entry
	copy(step.args[1:], args)
	return asndCaseV1{name: name, image: image, steps: []asndStepV1{step}}
}

func TestActorSlotNativeV1LayoutMatchesModel(t *testing.T) {
	if execkernel.ActorSlotNativeSlotBytesV1 != ActorSlotBytesV1 ||
		execkernel.ActorSlotNativeRecordBytesV1 != ActorTaskRecordBytesV1 ||
		ActorSlotGenerationOffsetV1 != 0 || ActorSlotLifecycleWordOffsetV1 != 8 ||
		ActorSlotWaiterWordOffsetV1 != 96 || ActorSlotCompletionWordOffsetV1 != 360 ||
		ActorSlotWaitTargetOffsetV1 != 480 || TaskJoinWaiterOffsetV1 != 512 ||
		ActorTaskOwnedRegionOffsetV1 != 640 ||
		unsafe.Offsetof(TaskJoinWaiterV1{}.JoinGeneration) != 0 ||
		unsafe.Offsetof(ActorTaskOwnedRegionV1{}.Control) != 0 ||
		unsafe.Offsetof(ActorSlotV1{}.WaitTarget) != 480 ||
		unsafe.Offsetof(ActorWaitTargetV1{}.TargetKind) != 4 {
		t.Fatal("ActorSlot native geometry differs from the generated Go layout")
	}
}

// asndLifecycleWordsV1 enumerates every flag combination of states
// [0, states) for each worker at one generation.
func asndLifecycleWordsV1(generation uint64, workers []uint64, states uint64) []uint64 {
	var words []uint64
	for state := uint64(0); state < states; state++ {
		for flags := uint64(0); flags < 32; flags++ {
			for _, worker := range workers {
				words = append(words, generation<<16|worker<<9|flags<<4|state)
			}
		}
	}
	return words
}

func asndValidWordsV1(generation uint64) []uint64 {
	var valid []uint64
	for _, word := range asndLifecycleWordsV1(generation, []uint64{0, 1, 64}, 13) {
		if validActorLifecycleWordV1(word) {
			valid = append(valid, word)
		}
	}
	return valid
}

func TestActorSlotNativeV1LifecycleMatchesGoModel(t *testing.T) {
	const maxGeneration = actorLifecycleGenerationMaxV1
	var cases []asndCaseV1
	lifecycleCase := func(name string, current, from, to uint64) {
		image := asndPatternSlotV1()
		asndPutV1(image, ActorSlotLifecycleWordOffsetV1, current)
		cases = append(cases, asndOneV1(name, image, asndLifecycleV1, from, to))
	}
	// Every valid word pair of every state pair, at a low and the maximum
	// generation, with the target generation g-1, g and g+1.
	for _, generation := range []uint64{5, maxGeneration} {
		for _, from := range asndValidWordsV1(generation) {
			for _, toGeneration := range []uint64{generation - 1, generation, generation + 1} {
				if toGeneration == 0 || toGeneration > maxGeneration {
					continue
				}
				for _, to := range asndValidWordsV1(toGeneration) {
					lifecycleCase(fmt.Sprintf("pair %#x->%#x", from, to), from, from, to)
				}
			}
		}
	}
	pairCases := len(cases)
	// Word validity: every state 0..15, flag set and worker, as an identity
	// transition and as the target of a valid same-state source.
	workers := []uint64{0, 1, 2, 63, 64, 65, 127}
	for _, generation := range []uint64{0, 1, maxGeneration} {
		for _, word := range asndLifecycleWordsV1(generation, workers, 16) {
			lifecycleCase(fmt.Sprintf("identity %#x", word), word, word, word)
			from := uint64(1)<<16 | 2
			if valid := asndValidWordsV1(1); word&15 < 13 {
				for _, candidate := range valid {
					if candidate&15 == word&15 {
						from = candidate
						break
					}
				}
			}
			lifecycleCase(fmt.Sprintf("target %#x", word), from, from, word)
			lifecycleCase(fmt.Sprintf("source %#x", word), word, word, from)
		}
	}
	want := asndModelSlotsV1(t, cases)
	// Every model-accepted pair also runs against a different current word.
	for index := 0; index < pairCases; index++ {
		if want[index].results[0][0] != execkernel.ActorSlotNativeAppliedV1 {
			continue
		}
		from, to := cases[index].steps[0].args[1], cases[index].steps[0].args[2]
		lifecycleCase(fmt.Sprintf("lost %#x->%#x", from, to), from^1<<16, from, to)
		want = append(want, asndModelSlotV1(t, cases[len(cases)-1]))
	}
	got := runActorSlotNativeCasesV1(t, asndSlotV1, cases)
	counts := asndCompareV1(t, cases, want, got)
	var refused, applied [13][13]bool
	for index := 0; index < pairCases; index++ {
		step := cases[index].steps[0]
		from, to := step.args[1]&15, step.args[2]&15
		switch got[index].results[0][0] {
		case execkernel.ActorSlotNativeRefusedV1:
			refused[from][to] = true
		case execkernel.ActorSlotNativeAppliedV1:
			applied[from][to] = true
		}
	}
	appliedPairs, crossPairs := 0, 0
	for from := range refused {
		for to := range refused[from] {
			if !refused[from][to] {
				t.Fatalf("state pair %d->%d never refused", from, to)
			}
			if applied[from][to] {
				appliedPairs++
				if from != to {
					crossPairs++
				}
			}
		}
	}
	if appliedPairs != 37 || crossPairs != 24 || counts[execkernel.ActorSlotNativeLostV1] == 0 {
		t.Fatalf("applied pairs %d (cross %d), lost %d", appliedPairs, crossPairs,
			counts[execkernel.ActorSlotNativeLostV1])
	}
	t.Logf("lifecycle: cases=%d refused=%d applied=%d lost=%d state_pairs=169 "+
		"applied_pairs=%d executables=%d", len(cases), counts[0], counts[1], counts[2],
		appliedPairs, asndExecutablesV1)
}

const asndWaiterMaxV1 = actorWaiterGenerationMaxV1

// asndWaiterWordsV1 is every state and kind at generations 0, 1, 5, max-1
// and max.
func asndWaiterWordsV1() []uint64 {
	var words []uint64
	for _, generation := range []uint64{0, 1, 5, asndWaiterMaxV1 - 1, asndWaiterMaxV1} {
		for low := uint64(0); low < 16; low++ {
			words = append(words, generation<<4|low)
		}
	}
	return words
}

// asndTargetsV1 is the valid target for kind and generation followed by
// one substitution of each field.
func asndTargetsV1(kind, generation uint64) [][4]uint64 {
	plus := uint64(7) | kind<<32
	targets := [][4]uint64{
		{0, 0, 0, 0}, {plus, 9, generation, 3},
		{kind << 32, 9, generation, 3},
		{plus, 0, generation, 3}, {plus, 9, generation + 1, 3}, {plus, 9, generation - 1, 3},
		{plus, 9, generation, 0},
		{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}, {1 << 32, 0, 0, 0},
	}
	for other := uint64(0); other <= 4; other++ {
		if other != kind {
			targets = append(targets, [4]uint64{7 | other<<32, 9, generation, 3})
		}
	}
	return targets
}

func asndWaitImageV1(word uint64, target [4]uint64) []byte {
	image := asndPatternSlotV1()
	asndPutV1(image, ActorSlotWaiterWordOffsetV1, word)
	for index, value := range target {
		asndPutV1(image, ActorSlotWaitTargetOffsetV1+index*8, value)
	}
	return image
}

func asndWaitCaseV1(
	name string, image []byte, entry int, expected uint64, target [4]uint64,
) asndCaseV1 {
	return asndOneV1(name, image, entry, expected, target[0], target[1], target[2], target[3])
}

func TestActorSlotNativeV1WaiterArmParkNotifyClear(t *testing.T) {
	var cases []asndCaseV1
	for _, word := range asndWaiterWordsV1() {
		for kind := uint64(0); kind <= 4; kind++ {
			for _, target := range asndTargetsV1(kind, word>>4+1) {
				cases = append(cases, asndWaitCaseV1(
					fmt.Sprintf("arm %#x kind %d %#x", word, kind, target),
					asndWaitImageV1(word, [4]uint64{0x1111, 0x2222, 0x3333, 0x4444}),
					asndArmV1, kind, target))
			}
		}
	}
	for _, entry := range []int{asndParkV1, asndNotifyV1, asndClearV1} {
		for _, word := range asndWaiterWordsV1() {
			for _, target := range asndTargetsV1(word>>2&3, word>>4) {
				image := asndWaitImageV1(word, target)
				name := fmt.Sprintf("step %d %#x %#x", entry, word, target)
				cases = append(cases,
					asndWaitCaseV1(name, image, entry, word, target),
					asndWaitCaseV1(name+" stale", image, entry, word^1<<4, target),
					asndWaitCaseV1(name+" target", image, entry, word,
						[4]uint64{target[0], target[1], target[2], target[3] ^ 1}))
			}
		}
	}
	// Full chains: ARM, PARK, NOTIFY, CLEAR, then a second ARM; plus ARM,
	// NOTIFY, CLEAR, and out-of-order steps that must refuse.
	for kind := uint64(1); kind <= 3; kind++ {
		for _, generation := range []uint64{5, asndWaiterMaxV1 - 2, asndWaiterMaxV1 - 1} {
			next := generation + 1
			target := asndTargetsV1(kind, next)[1]
			if kind == 1 {
				target = [4]uint64{}
			}
			armed := next<<4 | kind<<2 | 1
			parked, notified := armed+1, armed+2
			second := asndTargetsV1(kind, next+1)[1]
			if kind == 1 {
				second = [4]uint64{}
			}
			step := func(entry int, first uint64, target [4]uint64) asndStepV1 {
				return asndStepV1{entry: entry, args: [6]uint64{0, first,
					target[0], target[1], target[2], target[3]}}
			}
			cases = append(cases, asndCaseV1{
				name:  fmt.Sprintf("chain kind %d gen %#x", kind, generation),
				image: asndWaitImageV1(generation<<4, [4]uint64{}),
				steps: []asndStepV1{
					step(asndParkV1, generation<<4, [4]uint64{}),
					step(asndArmV1, kind, target),
					step(asndArmV1, kind, target),
					step(asndClearV1, armed, target),
					step(asndParkV1, armed, target),
					step(asndParkV1, parked, target),
					step(asndNotifyV1, parked, target),
					step(asndNotifyV1, notified, target),
					step(asndClearV1, notified, target),
					step(asndClearV1, notified, target),
					step(asndArmV1, kind, second),
					step(asndNotifyV1, (next+1)<<4|kind<<2|1, second),
					step(asndClearV1, (next+1)<<4|kind<<2|3, second),
				},
			})
		}
	}
	want := asndModelSlotsV1(t, cases)
	got := runActorSlotNativeCasesV1(t, asndSlotV1, cases)
	counts := asndCompareV1(t, cases, want, got)
	chains := 0
	for index, item := range cases {
		if len(item.steps) == 1 {
			continue
		}
		chains++
		results := got[index].results
		generation := asndGetV1(item.image, ActorSlotWaiterWordOffsetV1) >> 4
		wantApplied := []int{1, 4, 6, 8}
		if generation+2 <= asndWaiterMaxV1 {
			wantApplied = append(wantApplied, 10, 11, 12)
		}
		applied := 0
		for _, step := range wantApplied {
			if results[step][0] != execkernel.ActorSlotNativeAppliedV1 {
				t.Fatalf("%s: step %d = %#x", item.name, step, results[step])
			}
		}
		for _, result := range results {
			if result[0] == execkernel.ActorSlotNativeAppliedV1 {
				applied++
			}
		}
		if applied != len(wantApplied) {
			t.Fatalf("%s: %d applied steps, want %d", item.name, applied, len(wantApplied))
		}
		if final := got[index].image; len(wantApplied) == 7 &&
			(asndGetV1(final, ActorSlotWaiterWordOffsetV1) != (generation+2)<<4 ||
				!bytes.Equal(final[ActorSlotWaitTargetOffsetV1:][:32], make([]byte, 32))) {
			t.Fatalf("%s: CLEAR left %#x and a target", item.name,
				asndGetV1(final, ActorSlotWaiterWordOffsetV1))
		}
	}
	if counts[execkernel.ActorSlotNativeAppliedV1] == 0 || chains != 9 {
		t.Fatalf("waiter corpus applied %d, chains %d", counts[1], chains)
	}
	t.Logf("waiter: cases=%d chains=%d refused=%d applied=%d lost=%d",
		len(cases), chains, counts[0], counts[1], counts[2])
}

func TestActorSlotNativeV1WaiterKindSubstitutionRejectsBeforeMutation(t *testing.T) {
	var cases []asndCaseV1
	const generation = 5
	for kind := uint64(1); kind <= 3; kind++ {
		for other := uint64(0); other <= 3; other++ {
			if other == kind {
				continue
			}
			armTarget := asndTargetsV1(kind, generation+1)[1]
			if kind == 1 {
				armTarget = [4]uint64{}
			}
			swapped := armTarget
			swapped[0] = swapped[0]&math.MaxUint32 | other<<32
			if kind == 1 {
				swapped[0] = 7 | other<<32
			}
			idle := asndWaitImageV1(generation<<4, [4]uint64{0x1111, 0x2222, 0x3333, 0x4444})
			name := fmt.Sprintf("kind %d as %d", kind, other)
			cases = append(cases,
				asndWaitCaseV1(name+" arm target", idle, asndArmV1, kind, swapped),
				asndWaitCaseV1(name+" arm kind", idle, asndArmV1, other, armTarget))
			target := asndTargetsV1(kind, generation)[1]
			if kind == 1 {
				target = [4]uint64{}
			}
			slotSwapped := target
			slotSwapped[0] = 7 | other<<32
			for _, step := range []struct {
				entry int
				state uint64
			}{{asndParkV1, 1}, {asndNotifyV1, 1}, {asndNotifyV1, 2}, {asndClearV1, 3}} {
				word := uint64(generation)<<4 | kind<<2 | step.state
				substituted := uint64(generation)<<4 | other<<2 | step.state
				cases = append(cases,
					asndWaitCaseV1(name+" expected", asndWaitImageV1(word, target),
						step.entry, substituted, target),
					asndWaitCaseV1(name+" slot word", asndWaitImageV1(substituted, target),
						step.entry, word, target),
					asndWaitCaseV1(name+" target kind", asndWaitImageV1(word, slotSwapped),
						step.entry, word, slotSwapped))
			}
		}
	}
	want := asndModelSlotsV1(t, cases)
	got := runActorSlotNativeCasesV1(t, asndSlotV1, cases)
	counts := asndCompareV1(t, cases, want, got)
	if counts[execkernel.ActorSlotNativeRefusedV1] != len(cases) {
		t.Fatalf("kind substitution: %d of %d refused", counts[0], len(cases))
	}
	for index, item := range cases {
		if !bytes.Equal(got[index].image, item.image) {
			t.Fatalf("%s: refused substitution mutated the slot", item.name)
		}
	}
	t.Logf("kind substitution: cases=%d refused=%d unchanged=%d", len(cases), counts[0], len(cases))
}

// asndClosedRecordV1 is a canonical CLOSED ACTOR_TASK record at slot
// generation g and activation a. Bytes past the record hold a pattern.
func asndClosedRecordV1(generation, activation uint64) []byte {
	image := make([]byte, asndRecordV1)
	asndPutV1(image, ActorSlotGenerationOffsetV1, generation)
	asndPutV1(image, ActorSlotLifecycleWordOffsetV1, activation<<16|8)
	asndPutV1(image, ActorSlotWaiterWordOffsetV1, 3<<4)
	asndPutV1(image, ActorSlotCompletionWordOffsetV1, 4<<8)
	asndPutV1(image, TaskJoinWaiterOffsetV1, 1)
	for offset := ActorTaskRecordBytesV1; offset < asndRecordV1; offset++ {
		image[offset] = byte(offset)
	}
	return image
}

func asndModelRecordsV1(t *testing.T, cases []asndCaseV1) []asndOutcomeV1 {
	t.Helper()
	registry, err := NewActorTaskRegistryV1(1)
	if err != nil {
		t.Fatal(err)
	}
	raw := registry.records[:ActorTaskRecordBytesV1]
	record := registry.recordUncheckedV1(0)
	want := make([]asndOutcomeV1, len(cases))
	for index, item := range cases {
		copy(raw, item.image)
		for _, step := range item.steps {
			var result [2]uint64
			switch step.entry {
			case asndRetireV1:
				err := registry.recycleClosedSlotV1(0, step.args[1])
				word := record.Slot.LifecycleWord.Load()
				result = asndStatusV1(err, word, word)
			default:
				result = asndModelSlotStepV1(t, &record.Slot, step)
			}
			want[index].results = append(want[index].results, result)
		}
		want[index].image = append([]byte(nil), item.image...)
		copy(want[index].image, raw)
	}
	return want
}

func TestActorSlotNativeV1GenerationRetiresBeforeWrap(t *testing.T) {
	const activationMax = actorLifecycleGenerationMaxV1
	var cases []asndCaseV1
	retire := func(name string, image []byte, generation uint64) {
		cases = append(cases, asndOneV1(name, image, asndRetireV1, generation))
	}
	for _, generation := range []uint64{5, math.MaxUint64 - 1, math.MaxUint64} {
		for _, activation := range []uint64{7, activationMax - 1, activationMax} {
			name := fmt.Sprintf("closed g=%#x a=%#x", generation, activation)
			image := asndClosedRecordV1(generation, activation)
			retire(name, image, generation)
			retire(name+" g+1", image, generation+1)
			retire(name+" g-1", image, generation-1)
		}
	}
	base := func(offset int, value uint64) []byte {
		image := asndClosedRecordV1(5, 7)
		asndPutV1(image, offset, value)
		return image
	}
	retire("generation zero", base(ActorSlotGenerationOffsetV1, 0), 0)
	lifecycleWords := asndLifecycleWordsV1(7, []uint64{0, 1}, 16)
	for _, word := range append(asndValidWordsV1(7), lifecycleWords...) {
		retire(fmt.Sprintf("lifecycle %#x", word), base(ActorSlotLifecycleWordOffsetV1, word), 5)
	}
	retire("lifecycle closed g=0", base(ActorSlotLifecycleWordOffsetV1, 8), 5)
	for _, word := range asndWaiterWordsV1() {
		retire(fmt.Sprintf("waiter %#x", word), base(ActorSlotWaiterWordOffsetV1, word), 5)
	}
	for low := uint64(0); low < 256; low++ {
		for _, epoch := range []uint64{0, 4, 1<<56 - 1} {
			retire(fmt.Sprintf("completion %#x", epoch<<8|low),
				base(ActorSlotCompletionWordOffsetV1, epoch<<8|low), 5)
		}
	}
	for _, value := range []uint64{0, 2, math.MaxUint64} {
		retire(fmt.Sprintf("join %#x", value), base(TaskJoinWaiterOffsetV1, value), 5)
	}
	for _, low := range []uint64{0, 1, 2, 5, 6, 0x80, 0xff} {
		for _, epoch := range []uint64{0, 5, 1<<56 - 1} {
			retire(fmt.Sprintf("owned %#x", epoch<<8|low),
				base(ActorTaskOwnedRegionOffsetV1, epoch<<8|low), 5)
		}
	}
	for offset := 0; offset < ActorTaskRecordBytesV1; offset++ {
		for _, bit := range []byte{0x01, 0x80} {
			image := asndClosedRecordV1(5, 7)
			image[offset] ^= bit
			retire(fmt.Sprintf("byte %d^%#x", offset, bit), image, 5)
		}
	}
	singles := len(cases)
	// Recycle up to retirement: activation reaches 2^48-1, and the slot
	// generation reaches MaxUint64, then the row retires instead of wrapping.
	cycle := func(activation uint64) []asndStepV1 {
		var steps []asndStepV1
		for state := uint64(0); state < 3; state++ {
			to := state + 1
			if state == 2 {
				to = 8
			}
			steps = append(steps, asndStepV1{entry: asndLifecycleV1,
				args: [6]uint64{0, activation<<16 | state, activation<<16 | to}})
		}
		return steps
	}
	retireStep := func(generation uint64) asndStepV1 {
		return asndStepV1{entry: asndRetireV1, args: [6]uint64{0, generation}}
	}
	activationChain := []asndStepV1{retireStep(5)}
	activationChain = append(activationChain, cycle(activationMax-1)...)
	activationChain = append(activationChain, retireStep(6))
	activationChain = append(activationChain, cycle(activationMax)...)
	activationChain = append(activationChain, retireStep(7), retireStep(7),
		asndStepV1{entry: asndLifecycleV1,
			args: [6]uint64{0, activationMax<<16 | 9, activationMax<<16 | 0}})
	generationChain := []asndStepV1{retireStep(math.MaxUint64 - 1)}
	generationChain = append(generationChain, cycle(8)...)
	generationChain = append(generationChain, retireStep(math.MaxUint64),
		retireStep(math.MaxUint64), retireStep(0))
	cases = append(cases,
		asndCaseV1{"activation chain", asndClosedRecordV1(5, activationMax-2), activationChain},
		asndCaseV1{"generation chain", asndClosedRecordV1(math.MaxUint64-1, 7), generationChain})
	want := asndModelRecordsV1(t, cases)
	got := runActorSlotNativeCasesV1(t, asndRecordV1, cases)
	counts := asndCompareV1(t, cases, want, got)
	recycled, retired := 0, 0
	for index := 0; index < singles; index++ {
		if got[index].results[0][0] == execkernel.ActorSlotNativeAppliedV1 {
			if got[index].results[0][1]&15 == 9 {
				retired++
			} else {
				recycled++
			}
		}
	}
	activationFinal, generationFinal := got[singles].image, got[singles+1].image
	if asndGetV1(activationFinal, ActorSlotLifecycleWordOffsetV1) != activationMax<<16|9 ||
		asndGetV1(activationFinal, ActorSlotGenerationOffsetV1) != 7 ||
		asndGetV1(generationFinal, ActorSlotLifecycleWordOffsetV1) != 8<<16|9 ||
		asndGetV1(generationFinal, ActorSlotGenerationOffsetV1) != math.MaxUint64 {
		t.Fatalf("chains ended at %#x/%#x and %#x/%#x",
			asndGetV1(activationFinal, ActorSlotLifecycleWordOffsetV1),
			asndGetV1(activationFinal, ActorSlotGenerationOffsetV1),
			asndGetV1(generationFinal, ActorSlotLifecycleWordOffsetV1),
			asndGetV1(generationFinal, ActorSlotGenerationOffsetV1))
	}
	for _, result := range [][2]uint64{
		got[singles].results[9], got[singles].results[10],
		got[singles+1].results[5], got[singles+1].results[6],
	} {
		if result[0] != execkernel.ActorSlotNativeRefusedV1 {
			t.Fatalf("a retired row accepted a step: %#x", result)
		}
	}
	if recycled == 0 || retired == 0 {
		t.Fatalf("retire corpus recycled %d, retired %d", recycled, retired)
	}
	t.Logf("retire: cases=%d recycled=%d retired=%d refused=%d applied=%d lost=%d",
		len(cases), recycled, retired, counts[0], counts[1], counts[2])
}

type asndPublishFixtureV1 struct {
	runtime *StructuredConcurrencyRuntimeV1
	builder TaskTerminalBuilderV1
	slot    *ActorSlotV1
}

func newAsndPublishFixtureV1(t *testing.T) asndPublishFixtureV1 {
	t.Helper()
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	generation := admitStructuredTestTaskV1(t, runtime, root, 1, false)
	if err := runtime.PublishTaskTerminalWorkV1(1, generation); err != nil {
		t.Fatal(err)
	}
	builder, err := runtime.BeginTaskTerminalPublicationV1(TaskTerminalPublicationV1{
		TaskSlot: 1, TaskGeneration: generation, ResultBytes: []byte("native"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return asndPublishFixtureV1{runtime, builder, runtime.taskMeta[1].actorSlot}
}

func (fixture asndPublishFixtureV1) image() []byte {
	raw := unsafe.Slice((*byte)(unsafe.Pointer(fixture.slot)), asndSlotV1)
	return append([]byte(nil), raw...)
}

func (fixture asndPublishFixtureV1) publish(generation uint64) [2]uint64 {
	builder := fixture.builder
	builder.TaskGeneration = generation
	err := fixture.runtime.PublishTaskResultReadyV1(builder)
	word := fixture.slot.CompletionWord.Load()
	return asndStatusV1(err, word, word)
}

func TestActorSlotNativeV1CompletionPublishOnce(t *testing.T) {
	var cases []asndCaseV1
	var want []asndOutcomeV1
	publishStep := func(generation uint64) asndStepV1 {
		return asndStepV1{entry: asndPublishV1, args: [6]uint64{0, generation}}
	}
	// Stale and zero generations refuse before the one READY publication.
	stale := newAsndPublishFixtureV1(t)
	generation := stale.builder.TaskGeneration
	start := stale.image()
	results := [][2]uint64{
		stale.publish(generation + 1), stale.publish(0),
		stale.publish(generation), stale.publish(generation),
	}
	cases = append(cases, asndCaseV1{"stale generation", start, []asndStepV1{
		publishStep(generation + 1), publishStep(0),
		publishStep(generation), publishStep(generation),
	}})
	want = append(want, asndOutcomeV1{stale.image(), results})
	var fixture *asndPublishFixtureV1
	for result := uint64(0); result < 8; result++ {
		for wait := uint64(0); wait < 8; wait++ {
			for _, high := range []uint64{0, 0x40, 0x80} {
				for _, epoch := range []uint64{0, 1, 1<<56 - 1} {
					if fixture == nil {
						next := newAsndPublishFixtureV1(t)
						fixture = &next
					}
					word := epoch<<8 | high | wait<<3 | result
					fixture.slot.CompletionWord.Store(word)
					start := fixture.image()
					first := fixture.publish(generation)
					second := fixture.publish(generation)
					cases = append(cases, asndCaseV1{fmt.Sprintf("completion %#x", word), start,
						[]asndStepV1{publishStep(generation), publishStep(generation)}})
					want = append(want, asndOutcomeV1{fixture.image(), [][2]uint64{first, second}})
					if first[0] == execkernel.ActorSlotNativeAppliedV1 {
						fixture = nil
					}
				}
			}
		}
	}
	got := runActorSlotNativeCasesV1(t, asndSlotV1, cases)
	counts := asndCompareV1(t, cases, want, got)
	published, snapshotting := 0, 0
	for index, item := range cases {
		results := got[index].results
		if results[len(results)-1][0] != execkernel.ActorSlotNativeRefusedV1 {
			t.Fatalf("%s: a second publication was not refused", item.name)
		}
		for _, result := range results {
			if result[0] != execkernel.ActorSlotNativeAppliedV1 {
				continue
			}
			published++
			old := asndGetV1(item.image, ActorSlotCompletionWordOffsetV1)
			wantWord := old&^7 | 2
			if old>>3&7 == uint64(TaskWaitParkedV1) {
				wantWord = old&^0x3f | uint64(TaskWaitSnapshottingV1)<<3 | 2
				snapshotting++
			}
			if result[1] != wantWord {
				t.Fatalf("%s: READY word %#x, want %#x", item.name, result[1], wantWord)
			}
		}
	}
	// 8 wait states x 2 live epochs, plus the stale-generation case.
	if published != 17 || snapshotting != 2 || counts[execkernel.ActorSlotNativeLostV1] != 0 {
		t.Fatalf("published %d, PARKED->SNAPSHOTTING %d, lost %d",
			published, snapshotting, counts[2])
	}
	t.Logf("publish: cases=%d published=%d snapshotting=%d refused=%d",
		len(cases), published, snapshotting, counts[0])
}

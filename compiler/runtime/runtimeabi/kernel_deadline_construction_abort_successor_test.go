package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestKernelDeadlineConstructionAbortV3AuthoredContract(t *testing.T) {
	if KernelDeadlineConstructionAbortBytesV3 != 256 ||
		KernelDeadlineConstructionRollbackBytesV3 != 512 ||
		KernelDeadlineConstructionAbortAlignmentV3 != 64 ||
		KernelDeadlineConstructionRollbackAlignmentV3 != 64 ||
		KernelDeadlineConstructionReactorDataPrefixBytesV3 != 2112 ||
		KernelDeadlineConstructionReactorDataBytesV3 != 2624 ||
		KernelDeadlineConstructionReactorBSSBytesV3 != 8425472 ||
		KernelDeadlineConstructionAbortInstanceV3 != 1 ||
		KernelDeadlineConstructionAbortControlGenerationV3 != 1 ||
		KernelDeadlineConstructionAbortContractPreimageBytesV3 != 4644 ||
		KernelDeadlineConstructionAbortContractSHA256V3 !=
			"0fc9f44e4b1336b79f53fc84aa036ef7db9ae831a8df476ba63f8dbff6bc4f69" {
		t.Fatal("distinct abort geometry or contract differs")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test path unavailable")
	}
	path := filepath.Join(
		filepath.Dir(file),
		"..",
		"..",
		"..",
		"docs",
		"architecture",
		"kernel_deadline_construction_abort_successor_v3.md",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	const opening = "```text\n"
	const closing = "```\n<!-- TETRA-AUTHORITY-DIGEST-V1\n"
	if strings.Count(doc, opening) != 1 || strings.Count(doc, closing) != 1 {
		t.Fatal("abort authority block missing or ambiguous")
	}
	start := strings.Index(doc, opening) + len(opening)
	end := strings.Index(doc[start:], closing)
	if end < 0 {
		t.Fatal("authority block unclosed")
	}
	preimage := doc[start : start+end]
	digest := sha256.Sum256([]byte(preimage))
	if len(preimage) != KernelDeadlineConstructionAbortContractPreimageBytesV3 ||
		preimage != KernelDeadlineConstructionAbortContractPreimageV3() ||
		!strings.HasSuffix(preimage, "\n") || strings.Contains(preimage, "\r") ||
		hex.EncodeToString(digest[:]) != KernelDeadlineConstructionAbortContractSHA256V3 ||
		digest != KernelDeadlineConstructionAbortContractDigestV3() {
		t.Fatal("exact authored final-LF abort preimage differs")
	}
	wantMarker := closing +
		"entry_id=d3fddfd8ead58d4dcad816cf6c27d594f5cb0b664c0734048ba93eaf423009e0\n" +
		"payload_sha256=0fc9f44e4b1336b79f53fc84aa036ef7db9ae831a8df476ba63f8dbff6bc4f69\n-->\n"
	if !strings.HasPrefix(doc[start+end:], wantMarker) {
		t.Fatal("authored marker does not bind exact abort bytes")
	}
	if KernelDeadlineConstructionAbortContractDigestV3() ==
		KernelDeadlineInternalOwnerContractDigestV2() ||
		KernelDeadlineInternalOwnerContractSHA256V2 !=
			"683097993cecda31e25f757122f0be34b30f0df99a7a03552fbbe6737f61a27f" {
		t.Fatal("new abort restamped or modified complete V2 identity")
	}
}

func TestKernelDeadlineConstructionAbortV3ControlsAndV2Separation(t *testing.T) {
	for _, test := range []struct {
		phase KernelDeadlineConstructionAbortPhaseV3
		want  uint64
		valid bool
	}{
		{0, 0, true}, {
			6,
			0x100000006,
			true,
		}, {
			7,
			0x100000007,
			true,
		}, {1, 0, false}, {2, 0, false}, {3, 0, false}, {4, 0, false}, {5, 0, false}, {255, 0, false},
	} {
		got, ok := KernelDeadlineConstructionAbortControlV3(test.phase)
		if got != test.want || ok != test.valid {
			t.Fatalf("phase%d: %#x/%v", test.phase, got, ok)
		}
	}
	for _, phase := range []KernelDeadlineInternalOwnerPhaseV2{6, 7, 255} {
		if _, ok := KernelDeadlineInternalOwnerControlV2(phase); ok {
			t.Fatal("new phase widened V2")
		}
	}
	for _, kind := range []KernelDeadlineConstructionCleanupKindV3{1, 2, 3} {
		companion, ledger, owner := deadlineAbortSnapshotsForTestV3(t, kind)
		if err := ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(
			companion,
			ledger,
			owner,
			KernelDeadlineConstructionRollbackPartialTerminatedV3,
		); err != nil {
			t.Fatal(err)
		}
		if ValidateKernelDeadlineInternalOwnerSnapshotV2(
			companion,
			KernelDeadlineInternalOwnerRetiredV2,
		) == nil ||
			ValidateKernelDeadlineInternalOwnerSnapshotV2(
				owner,
				KernelDeadlineInternalOwnerRetiredV2,
			) == nil {
			t.Fatal("partial companion or retained OPEN owner accepted as complete V2")
		}
		for _, phase := range []KernelDeadlineConstructionRollbackPhaseV3{0, 1, 2, 3, 4, 7, 255} {
			if ValidateKernelDeadlineConstructionRollbackSnapshotV3(ledger, phase) == nil {
				t.Fatal("unproved partial phase accepted")
			}
		}
	}
}

func TestKernelDeadlineConstructionAbortV3TypedTerminationLinkage(t *testing.T) {
	for _, kind := range []KernelDeadlineConstructionCleanupKindV3{1, 2, 3} {
		t.Run(fmt.Sprintf("class%d", kind), func(t *testing.T) {
			c, l, o := deadlineAbortSnapshotsForTestV3(t, kind)
			for _, edit := range []func([]byte){
				func(raw []byte) { binary.LittleEndian.PutUint64(raw[176:184], 0) },
				func(raw []byte) { binary.LittleEndian.PutUint64(raw[216:224], uint64(kind)^1) },
				func(raw []byte) { binary.LittleEndian.PutUint64(raw[168:176], 0) },
				func(raw []byte) {
					binary.LittleEndian.PutUint64(
						raw[168:176],
						binary.LittleEndian.Uint64(raw[96:104]),
					)
				},
				func(raw []byte) {
					binary.LittleEndian.PutUint64(raw[184:192], binary.LittleEndian.Uint64(raw[184:192])^64)
				},
			} {
				changed := append([]byte(nil), c...)
				edit(changed)
				if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(changed, l, o, 5) == nil {
					t.Fatal("forged termination class/join/lease accepted")
				}
			}
			changed := append([]byte(nil), l...)
			binary.LittleEndian.PutUint32(changed[452:456], 0)
			if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(c, changed, o, 5) == nil {
				t.Fatal("missing genuine Memory classification accepted")
			}
			if kind == KernelDeadlineConstructionCleanupNegativeCloneV3 {
				for _, cause := range []uint64{0, 1} {
					cc, ll := append([]byte(nil), c...), append([]byte(nil), l...)
					binary.LittleEndian.PutUint64(cc[208:216], cause)
					binary.LittleEndian.PutUint64(ll[120:128], cause)
					if ValidateKernelDeadlineConstructionAbortSnapshotV3(cc, 7) == nil ||
						ValidateKernelDeadlineConstructionRollbackSnapshotV3(ll, 5) == nil ||
						ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(cc, ll, o, 5) == nil {
						t.Fatal("nonnegative classified clone cause accepted")
					}
				}
			}
		})
	}
}

func TestKernelDeadlineConstructionAbortV3ActualSubsetResultsAndRows(t *testing.T) {
	c, l, o := deadlineAbortSnapshotsForTestV3(t, 3)
	// The serialized control FD0 is valid. This check does not run a syscall.
	if err := ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(c, l, o, 5); err != nil {
		t.Fatal(err)
	}
	mutations := []struct {
		name  string
		off   int
		width int
		value uint64
	}{
		{
			"missing-close",
			212,
			4,
			3,
		},
		{"extra-close-bit", 204, 4, 15},
		{"missing-create-result", 144, 4, 3},
		{"negative-created", 240, 8, ^uint64(10)},
		{"unattempted-create", 140, 4, 3},
		{"FD-zero-substitution", 224, 4, 1},
		{"negative-raw-sentinel", 228, 4, ^uint64(0)},
		{"missing-ADD", 172, 4, 0},
		{"negative-registered", 264, 8, ^uint64(21)},
		{"missing-DEL", 192, 4, 0},
		{"failed-DEL", 280, 8, ^uint64(1)},
		{
			"failed-close",
			296,
			8,
			^uint64(3),
		},
		{"missing-disarm", 216, 4, 0},
		{"failed-disarm", 320, 8, ^uint64(3)},
		{"uncreated-cap-reservation", 156, 4, 3},
		{"phantom-reg-reservation", 160, 4, 3},
		{"admission-recycled", 384, 8, 0x200000000},
		{"cap-recycled", 400, 8, 0x200000000},
		{"registration-recycled", 416, 8, 0x200000000},
		{"untouched-cap-recycled", 408, 8, 0x200000000},
		{
			"untouched-reg-retired",
			424,
			8,
			0x100000004,
		},
		{"unissued-admission-retired", 392, 8, 0x100000006},
		{"untouched-admission-zero", 392, 8, 0},
		{"untouched-admission-recycled", 392, 8, 0x200000000},
		{"reserved-cap-refs", 400, 8, 0x100000015},
		{"retired-reg-direction", 416, 8, 0x100000014},
		{"wrong-issued-handle", 352, 8, 0x100000002},
		{"unissued-handle", 360, 8, 0x100000002},
		{
			"INSTALL-COMPLETE-not-partial",
			0,
			8,
			2,
		},
		{"prefix-synthetic", 344, 8, 1},
		{"extra-private-bit", 136, 4, 7},
	}
	for _, test := range mutations {
		t.Run(test.name, func(t *testing.T) {
			changed := append([]byte(nil), l...)
			if test.width == 4 {
				binary.LittleEndian.PutUint32(changed[test.off:test.off+4], uint32(test.value))
			} else {
				binary.LittleEndian.PutUint64(changed[test.off:test.off+8], test.value)
			}
			if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(c, changed, o, 5) == nil {
				t.Fatal("unknown/created/reserved/recycled subset accepted")
			}
		})
	}
	t.Run("duplicate-created-raw-FD", func(t *testing.T) {
		changed := append([]byte(nil), l...)
		binary.LittleEndian.PutUint32(changed[228:232], 0)
		binary.LittleEndian.PutUint64(changed[248:256], 0)
		if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(c, changed, o, 5) == nil {
			t.Fatal("duplicate created raw FD ownership accepted")
		}
	})
	t.Run("unknown-positive-ADD", func(t *testing.T) {
		changed := append([]byte(nil), l...)
		binary.LittleEndian.PutUint64(changed[264:272], 1)
		for _, off := range []int{180, 184, 188, 192, 196, 200} {
			binary.LittleEndian.PutUint32(changed[off:off+4], 0)
		}
		if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(c, changed, o, 5) == nil {
			t.Fatal("unknown positive ADD accepted")
		}
	})
	t.Run("failed-first-create-needs-cold-tables", func(t *testing.T) {
		cc, ll, oo := append([]byte(nil), c...), append([]byte(nil), l...), append([]byte(nil), o...)
		put := func(
			raw []byte,
			off int,
			value uint64,
		) {
			binary.LittleEndian.PutUint64(raw[off:off+8], value)
		}
		mask := func(
			raw []byte,
			off int,
			value uint32,
		) {
			binary.LittleEndian.PutUint32(raw[off:off+4], value)
		}
		put(cc, 40, 1)
		for _, off := range []int{192, 196, 200, 204} {
			mask(cc, off, 0)
		}
		put(oo, 120, 1)
		for off := 136; off <= 220; off += 4 {
			mask(ll, off, 0)
		}
		mask(ll, 136, 1)
		mask(ll, 140, 1)
		mask(ll, 144, 1)
		for slot := 0; slot < 3; slot++ {
			mask(ll, 224+slot*4, ^uint32(0))
			put(ll, 240+slot*8, 0)
		}
		put(ll, 240, ^uint64(10))
		put(ll, 328, 1)
		put(ll, 336, 0)
		put(ll, 344, 1)
		for _, off := range []int{352, 360, 368, 376} {
			put(ll, off, 0)
		}
		for _, off := range []int{384, 392, 400, 408, 416, 424} {
			put(ll, off, 0x100000000)
		}
		if err := ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(cc, ll, oo, 5); err != nil {
			t.Fatalf("actual negative first-create serialization: %v", err)
		}
		put(ll, 432, 0)
		for _, off := range []int{384, 392, 400, 408, 416, 424} {
			put(ll, off, 0)
		}
		if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(cc, ll, oo, 5) == nil {
			t.Fatal("admission/create preceded whole cold tables")
		}
	})
}

func TestKernelDeadlineConstructionAbortV3FullGenerationMutationRefusal(t *testing.T) {
	c, l, o := deadlineAbortSnapshotsForTestV3(t, 3)
	for _, target := range []struct {
		name    string
		raw     []byte
		offsets []int
	}{
		{"companion", c, []int{8, 24, 32, 56, 64, 72, 80, 88, 96, 168}},
		{"ledger", l, []int{8, 16, 24, 32, 104, 112, 456}},
		{"V2", o, []int{0, 24, 48, 56, 72, 80, 96, 104, 120}},
	} {
		for _, off := range target.offsets {
			t.Run(fmt.Sprintf("%s-fullword%d", target.name, off), func(t *testing.T) {
				changed := append([]byte(nil), target.raw...)
				old := binary.LittleEndian.Uint64(changed[off : off+8])
				binary.LittleEndian.PutUint64(changed[off:off+8], old^(uint64(1)<<63))
				cc, ll, oo := c, l, o
				switch target.name {
				case "companion":
					cc = changed
				case "ledger":
					ll = changed
				case "V2":
					oo = changed
				}
				if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(cc, ll, oo, 5) == nil {
					t.Fatal("full generation/control truncation or substitution accepted")
				}
			})
		}
	}
	for _, off := range []int{16, 48, 104, 112, 120, 128, 136, 144, 152, 160, 184} {
		changed := append([]byte(nil), c...)
		word := binary.LittleEndian.Uint64(changed[off : off+8])
		binary.LittleEndian.PutUint64(changed[off:off+8], word+64)
		if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(changed, l, o, 5) == nil {
			t.Fatalf("source substitution%d accepted", off)
		}
	}
}

func TestKernelDeadlineConstructionAbortV3SourceGeometryAndReservedBits(t *testing.T) {
	c, l, o := deadlineAbortSnapshotsForTestV3(t, 3)
	for _, extent := range []int{0, 255, 257} {
		changed := make([]byte, extent)
		copy(changed, c)
		if ValidateKernelDeadlineConstructionAbortSnapshotV3(changed, 7) == nil {
			t.Fatal("companion extent accepted")
		}
	}
	for _, extent := range []int{0, 511, 513} {
		changed := make([]byte, extent)
		copy(changed, l)
		if ValidateKernelDeadlineConstructionRollbackSnapshotV3(changed, 5) == nil {
			t.Fatal("ledger extent accepted")
		}
	}
	for _, off := range []int{
		128,
		129,
		130,
		131,
		132,
		133,
		134,
		135,
		236,
		237,
		238,
		239,
		496,
		497,
		498,
		499,
		500,
		501,
		502,
		503,
		504,
		505,
		506,
		507,
		508,
		509,
		510,
		511,
	} {
		changed := append([]byte(nil), l...)
		changed[off] = 1
		if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(c, changed, o, 5) == nil {
			t.Fatal("reserved byte accepted")
		}
	}
	for bit := uint(8); bit < 32; bit++ {
		changed := append([]byte(nil), c...)
		binary.LittleEndian.PutUint64(changed[0:8], 0x100000007|(uint64(1)<<bit))
		if ValidateKernelDeadlineConstructionAbortSnapshotV3(changed, 7) == nil {
			t.Fatal("reserved control bit accepted")
		}
	}
	for i := 224; i < 256; i++ {
		changed := append([]byte(nil), c...)
		changed[i] ^= 1
		if ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(changed, l, o, 5) == nil {
			t.Fatal("contract byte mutation accepted")
		}
	}
	changed := append([]byte(nil), l...)
	binary.LittleEndian.PutUint64(changed[80:88], ^uint64(4095))
	if ValidateKernelDeadlineConstructionRollbackSnapshotV3(changed, 5) == nil {
		t.Fatal("BSS end wrapped")
	}
	changed = append([]byte(nil), l...)
	binary.LittleEndian.PutUint64(changed[72:80], ^uint64(63))
	if ValidateKernelDeadlineConstructionRollbackSnapshotV3(changed, 5) == nil {
		t.Fatal("Data end wrapped")
	}
}

// These bytes are host serialization fixtures only. They do not create FD,
// protected Memory, clone, lifecycle, source origin or termination authority.
func deadlineAbortSnapshotsForTestV3(
	t *testing.T,
	kind KernelDeadlineConstructionCleanupKindV3,
) ([]byte, []byte, []byte) {
	t.Helper()
	c, l, o := make([]byte, 256), make([]byte, 512), make([]byte, 192)
	put := func(
		raw []byte,
		off int,
		value uint64,
	) {
		binary.LittleEndian.PutUint64(raw[off:off+8], value)
	}
	mask := func(
		raw []byte,
		off int,
		value uint32,
	) {
		binary.LittleEndian.PutUint32(raw[off:off+4], value)
	}
	const fdSource = uint64(0x10000000)
	const ownerSource = uint64(0x20000000)
	const capBase = uint64(0x30000000)
	const companionSource = uint64(0x40000000)
	const captureSource = uint64(0x50000000)
	const globalSource = uint64(0x60000000)
	const runtimeArena = uint64(0x70000000)
	const shadowRow = uint64(0x80000000)
	const runtimeGeneration = uint64(0x8000000100000003)
	const rootGeneration = uint64(0x100000005)
	const activation = uint64(0x0000010000000001)
	const context = uint64(0x0000020000000001)
	const pidtid = uint64(0x123400001234)
	const lifecycle = uint64(9<<16) | 3
	for _, field := range [][2]uint64{
		{0, 0x100000002},
		{8, uint64(KernelDeadlineInternalOwnerTokenValueV2)},
		{16, 1},
		{24, 1},
		{32, captureSource},
		{40, globalSource},
		{48, lifecycle},
		{56, rootGeneration},
		{64, runtimeArena},
		{72, runtimeGeneration},
		{80, pidtid},
		{88, fdSource + 128},
		{96, activation},
		{104, context},
		{112, shadowRow},
	} {
		put(o, int(field[0]), field[1])
	}
	oldDigest := KernelDeadlineInternalOwnerContractDigestV2()
	copy(o[160:192], oldDigest[:])
	for _, field := range [][2]uint64{
		{0, 0x100000007},
		{8, 1},
		{16, ownerSource},
		{24, 1},
		{32, 0x100000002},
		{48, runtimeArena},
		{56, runtimeGeneration},
		{64, lifecycle},
		{72, rootGeneration},
		{80, pidtid},
		{88, activation},
		{96, context},
		{104, shadowRow},
		{112, captureSource},
		{120, globalSource},
		{128, fdSource + 2112},
		{136, fdSource + 192},
		{144, fdSource + 1984},
		{152, capBase},
		{160, capBase + 4194304},
		{168, activation},
		{176, uint64(kind)},
		{208, ^uint64(10)},
		{216, uint64(kind)},
	} {
		put(c, int(field[0]), field[1])
	}
	digest := KernelDeadlineConstructionAbortContractDigestV3()
	copy(c[224:256], digest[:])
	for _, field := range [][2]uint64{
		{0, 5},
		{8, runtimeGeneration},
		{16, rootGeneration},
		{24, activation},
		{32, context},
		{40, captureSource},
		{48, fdSource + 128},
		{56, fdSource + 192},
		{64, fdSource + 1984},
		{72, fdSource},
		{80, capBase},
		{88, capBase + 4194304},
		{96, ownerSource},
		{104, 1},
		{112, pidtid},
		{120, ^uint64(10)},
		{456, activation},
		{480, companionSource},
	} {
		put(l, int(field[0]), field[1])
	}
	mask(l, 448, uint32(kind))
	mask(l, 452, 1)
	for slot := 0; slot < 3; slot++ {
		mask(l, 224+slot*4, ^uint32(0))
	}
	if kind == KernelDeadlineConstructionCleanupJoinedCloneV3 {
		put(o, 120, 2)
		put(c, 40, 2)
		put(c, 184, fdSource+192+256)
		mask(c, 192, 7)
		for _, off := range []int{196, 200, 204} {
			mask(c, off, 1)
		}
		for _, off := range []int{140, 144, 148, 204, 208, 212} {
			mask(l, off, 7)
		}
		mask(l, 136, 3)
		for _, off := range []int{152, 156, 160, 164, 168, 172, 176, 180, 184, 188, 192, 196, 200} {
			mask(l, off, 1)
		}
		mask(l, 216, 1)
		mask(l, 220, 1)
		mask(l, 224, 0)
		mask(l, 228, 4)
		mask(l, 232, 5)
		put(l, 240, 0)
		put(l, 248, 4)
		put(l, 256, 5)
		put(l, 328, 1)
		put(l, 336, 2)
		put(l, 344, 2)
		put(l, 352, 0x100000001)
		put(l, 368, 0x100000001)
		put(l, 384, 0x100000006)
		put(l, 392, 0x100000000)
		put(l, 400, 0x100000005)
		put(l, 408, 0x100000000)
		put(l, 416, 0x100000004)
		put(l, 424, 0x100000000)
		put(l, 432, 2)
	}
	if err := ValidateKernelDeadlineConstructionAbortLinkageSnapshotV3(c, l, o, 5); err != nil {
		t.Fatalf("serialization fixture: %v", err)
	}
	return c, l, o
}

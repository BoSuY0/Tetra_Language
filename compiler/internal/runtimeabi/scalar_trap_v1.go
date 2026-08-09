package runtimeabi

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

const (
	ScalarSourceSemanticsSchemaV1 = "tetra.scalar.source-semantics.v1"
	ScalarSourceSemanticsDigestV1 = "c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e"
	ScalarTrapABISchemaV1         = "tetra.scalar.trap-abi.v1"
	ScalarTrapABIDigestV1         = "4a150112d20a9d47111971435bf459eeabd15cd6b55a39ce29f805e28e0fd727"
	ScalarTrapRuntimeModuleV1     = "__scalarrt"
	ScalarTrapSymbolV1            = "__tetra_scalar_trap_v1"
	ScalarTrapExitEquivalentV1    = 70
)

const (
	ScalarTrapIntegerDivideByZeroV1 uint32 = 1
)

var (
	scalarIntegerDivideByZeroDiagnosticV1 = []byte(
		"tetra: fatal scalar INTEGER_DIVIDE_BY_ZERO\n",
	)
	scalarUnknownCodeDiagnosticV1 = []byte(
		"tetra: fatal scalar ABI_MISMATCH\n",
	)
	scalarTrapReturnedDiagnosticV1 = []byte(
		"tetra: fatal scalar trap returned\n",
	)
)

type ScalarTrapContract struct {
	Schema                        string
	Digest                        string
	DigestBytes                   [32]byte
	Symbol                        string
	ParamSlots                    int
	ReturnSlots                   int
	NoReturn                      bool
	ExitEquivalent                int
	IntegerDivideByZeroCode       uint32
	IntegerDivideByZeroDiagnostic []byte
	UnknownCodeDiagnostic         []byte
	ReturnedDiagnostic            []byte
	WasmImportModule              string
	WasmImportName                string
}

func ScalarTrapContractV1() ScalarTrapContract {
	return ScalarTrapContract{
		Schema:                        ScalarTrapABISchemaV1,
		Digest:                        ScalarTrapABIDigestV1,
		DigestBytes:                   scalarDigestBytesV1(ScalarTrapABIDigestV1),
		Symbol:                        ScalarTrapSymbolV1,
		ParamSlots:                    1,
		ReturnSlots:                   0,
		NoReturn:                      true,
		ExitEquivalent:                ScalarTrapExitEquivalentV1,
		IntegerDivideByZeroCode:       ScalarTrapIntegerDivideByZeroV1,
		IntegerDivideByZeroDiagnostic: append([]byte(nil), scalarIntegerDivideByZeroDiagnosticV1...),
		UnknownCodeDiagnostic:         append([]byte(nil), scalarUnknownCodeDiagnosticV1...),
		ReturnedDiagnostic:            append([]byte(nil), scalarTrapReturnedDiagnosticV1...),
		WasmImportModule:              "tetra.runtime",
		WasmImportName:                "scalar_trap_v1",
	}
}

type ScalarPhysicalABIProfileV1 struct {
	Schema                string
	Target                string
	Profile               string
	Digest                string
	DigestBytes           [32]byte
	SourceSemanticsDigest string
	TrapABIDigest         string
	Endian                string
	IntMemoryBytes        int
	IntMemoryAlign        int
	U32MemoryBytes        int
	U32MemoryAlign        int
	I64MemoryBytes        int
	I64MemoryAlign        int
	CallWordBytes         int
}

var scalarPhysicalProfilesV1 = map[string]ScalarPhysicalABIProfileV1{
	"linux-x64": scalarPhysicalProfileV1(
		"linux-x64", "linux-x64-sysv",
		"8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521",
		8, 8,
	),
	"windows-x64": scalarPhysicalProfileV1(
		"windows-x64", "windows-x64-win64",
		"4cd25f614a87e8cd39ff1af3058a6ed4c0a9a96f5c07b6f76b16609a051aa1cf",
		8, 8,
	),
	"macos-x64": scalarPhysicalProfileV1(
		"macos-x64", "macos-x64-sysv",
		"94649934257980b69c4ea970fe07c6dba509fb5651544e370b2a890fcf5983f0",
		8, 8,
	),
	"linux-x32": scalarPhysicalProfileV1(
		"linux-x32", "linux-x32-sysv-x32",
		"ca01d3c0d1e3efbd674a920d9cd5472f840e00d6b3267d62a794ed14c9696eec",
		8, 8,
	),
	"linux-x86": scalarPhysicalProfileV1(
		"linux-x86", "linux-x86-sysv-i386",
		"ef85fadedcd0af1d2c3be96f218acacb271e726dcbc843819f37ca2494485762",
		4, 4,
	),
	"wasm32-wasi": scalarPhysicalProfileV1(
		"wasm32-wasi", "wasm32-wasi",
		"0c29ad8338f251903c975f4310497e6aa4611470fe6586b6429a20e1fe581694",
		4, 8,
	),
	"wasm32-web": scalarPhysicalProfileV1(
		"wasm32-web", "wasm32-web",
		"59ba6ba955a3edf8d8f20247216b818c5c6eabd32299f3e478e54f6b4274a417",
		4, 8,
	),
}

func scalarPhysicalProfileV1(
	target string,
	profile string,
	digest string,
	callWordBytes int,
	i64Align int,
) ScalarPhysicalABIProfileV1 {
	return ScalarPhysicalABIProfileV1{
		Schema:                "tetra.scalar.physical-abi.v1",
		Target:                target,
		Profile:               profile,
		Digest:                digest,
		DigestBytes:           scalarDigestBytesV1(digest),
		SourceSemanticsDigest: ScalarSourceSemanticsDigestV1,
		TrapABIDigest:         ScalarTrapABIDigestV1,
		Endian:                "little",
		IntMemoryBytes:        4,
		IntMemoryAlign:        4,
		U32MemoryBytes:        4,
		U32MemoryAlign:        4,
		I64MemoryBytes:        8,
		I64MemoryAlign:        i64Align,
		CallWordBytes:         callWordBytes,
	}
}

func ScalarPhysicalABIForTargetV1(
	target string,
) (ScalarPhysicalABIProfileV1, error) {
	profile, ok := scalarPhysicalProfilesV1[target]
	if !ok {
		return ScalarPhysicalABIProfileV1{}, fmt.Errorf(
			"scalar ABI v1: unsupported target %q",
			target,
		)
	}
	return profile, nil
}

type ScalarKindV1 string

const (
	ScalarIntV1 ScalarKindV1 = "Int"
	ScalarI64V1 ScalarKindV1 = "i64"
	ScalarU32V1 ScalarKindV1 = "u32"
)

func EncodeLinuxX64ScalarSlotV1(
	kind ScalarKindV1,
	bits uint64,
) ([8]byte, error) {
	var slot [8]byte
	switch kind {
	case ScalarIntV1, ScalarU32V1:
		if bits > uint64(^uint32(0)) {
			return slot, fmt.Errorf(
				"scalar ABI v1: %s bits %#x exceed 32-bit encoding",
				kind,
				bits,
			)
		}
		binary.LittleEndian.PutUint32(slot[:4], uint32(bits))
	case ScalarI64V1:
		binary.LittleEndian.PutUint64(slot[:], bits)
	default:
		return slot, fmt.Errorf("scalar ABI v1: unknown scalar kind %q", kind)
	}
	return slot, nil
}

func DecodeLinuxX64ScalarSlotV1(
	kind ScalarKindV1,
	slot [8]byte,
) (uint64, error) {
	switch kind {
	case ScalarIntV1, ScalarU32V1:
		if binary.LittleEndian.Uint32(slot[4:]) != 0 {
			return 0, fmt.Errorf(
				"scalar ABI v1: ABI_MISMATCH: %s call slot has nonzero high 32 bits",
				kind,
			)
		}
		return uint64(binary.LittleEndian.Uint32(slot[:4])), nil
	case ScalarI64V1:
		return binary.LittleEndian.Uint64(slot[:]), nil
	default:
		return 0, fmt.Errorf("scalar ABI v1: unknown scalar kind %q", kind)
	}
}

func scalarDigestBytesV1(value string) [32]byte {
	var out [32]byte
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != len(out) {
		panic("invalid frozen scalar ABI digest " + value)
	}
	copy(out[:], raw)
	return out
}

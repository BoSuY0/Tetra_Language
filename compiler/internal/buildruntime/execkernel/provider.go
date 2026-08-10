package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ExecutionKernelCoreModuleV1          = "__tetra_exec_kernel_v1"
	ExecutionKernelNativeIOModuleV1      = "__tetra_exec_native_io_v1"
	ExecutionKernelNoteSymbolV1          = "__tetra_exec_note_v1"
	ExecutionKernelNativeIONoteSymbolV1  = "__tetra_exec_native_io_note_v1"
	ExecutionKernelCapabilitiesSymbolV1  = "__tetra_exec_capabilities_record_v1"
	ExecutionKernelCloneManifestSymbolV1 = "__tetra_exec_clone_site_manifest_v1"

	ExecutionKernelNoteBytesV1      = 208
	ExecutionKernelNoteAlignV1      = 16
	ExecutionKernelTargetLinuxX64V1 = 1
	ExecutionKernelEndianMarkerV1   = 0x01020304
)

var emptyProgramDispatchRegistryV1 = []byte(
	"tetra.exec.program-dispatch-registry.v1\n" +
		"entry_count|0\n",
)

type ProviderSymbolContractV1 struct {
	Name        string
	ParamSlots  int
	ReturnSlots int
	Digest      [32]byte
	CallABI     [32]byte
}

func EmptyProgramDispatchRegistryV1() []byte {
	return append([]byte(nil), emptyProgramDispatchRegistryV1...)
}

func NormalizeProgramDispatchRegistryV1(raw []byte) ([]byte, error) {
	if raw == nil {
		raw = emptyProgramDispatchRegistryV1
	}
	if err := ValidateProgramDispatchRegistryV1(raw); err != nil {
		return nil, err
	}
	return append([]byte(nil), raw...), nil
}

func ValidateProgramDispatchRegistryV1(raw []byte) error {
	if len(raw) == 0 || !bytes.HasSuffix(raw, []byte{'\n'}) || bytes.Contains(raw, []byte{'\r'}) {
		return fmt.Errorf("EXECPROV1001 registry requires UTF-8 LF with final LF")
	}
	lines := strings.Split(string(raw[:len(raw)-1]), "\n")
	if len(lines) < 2 || lines[0] != "tetra.exec.program-dispatch-registry.v1" ||
		!strings.HasPrefix(lines[1], "entry_count|") {
		return fmt.Errorf("EXECPROV1002 registry header mismatch")
	}
	countText := strings.TrimPrefix(lines[1], "entry_count|")
	if countText == "" || (len(countText) > 1 && countText[0] == '0') {
		return fmt.Errorf("EXECPROV1003 noncanonical registry count")
	}
	count, err := strconv.ParseUint(countText, 10, 32)
	if err != nil || int(count)+2 != len(lines) {
		return fmt.Errorf("EXECPROV1004 registry row count mismatch")
	}
	var previous uint64
	seen := make(map[uint64]struct{}, int(count))
	for index, line := range lines[2:] {
		fields := strings.Split(line, "|")
		if len(fields) != 5 || fields[0] != "entry" || len(fields[1]) != 8 ||
			(fields[2] != "1" && fields[2] != "2") ||
			(fields[4] != "lanes=1" && fields[4] != "lanes=2" &&
				fields[4] != "lanes=3" && fields[4] != "lanes=4") {
			return fmt.Errorf("EXECPROV1005 malformed registry row %d", index)
		}
		entryID, err := strconv.ParseUint(fields[1], 16, 32)
		if err != nil || strings.ToLower(fields[1]) != fields[1] || entryID == 0 ||
			(index != 0 && entryID <= previous) {
			return fmt.Errorf("EXECPROV1006 unsorted or reserved registry entry")
		}
		if _, duplicate := seen[entryID]; duplicate {
			return fmt.Errorf("EXECPROV1007 duplicate registry entry")
		}
		seen[entryID] = struct{}{}
		previous = entryID
		if len(fields[3]) != 64 || strings.ToLower(fields[3]) != fields[3] {
			return fmt.Errorf("EXECPROV1008 malformed descriptor digest")
		}
		if decoded, err := hex.DecodeString(fields[3]); err != nil || len(decoded) != 32 {
			return fmt.Errorf("EXECPROV1008 malformed descriptor digest")
		}
		if fields[2] == "2" && fields[4] != "lanes=1" {
			return fmt.Errorf("EXECPROV1009 Actor entry has non-single lane policy")
		}
	}
	return nil
}

func ProgramDispatchRegistryDigestV1(raw []byte) ([32]byte, error) {
	normalized, err := NormalizeProgramDispatchRegistryV1(raw)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(normalized), nil
}

func CoreProviderContractsV1() []ProviderSymbolContractV1 {
	return providerContractsV1(
		runtimeabi.ExecutionKernelProviderSymbolsV1(),
		runtimeabi.ExecutionKernelProviderSHA256V1,
	)
}

func NativeIOProviderContractsV1() []ProviderSymbolContractV1 {
	return providerContractsV1(
		runtimeabi.ExecutionKernelNativeIOSymbolsV1(),
		runtimeabi.ExecutionKernelNativeIOProviderSHA256V1,
	)
}

func providerContractsV1(names []string, digestHex string) []ProviderSymbolContractV1 {
	digest := mustDigestV1(digestHex)
	callABI := mustDigestV1(runtimeabi.ExecutionKernelPhysicalABISHA256V1)
	out := make([]ProviderSymbolContractV1, 0, len(names))
	for _, name := range names {
		signature, ok := runtimeabi.ExecutionKernelSignatureV1(name)
		if !ok {
			panic("missing execution-kernel signature for " + name)
		}
		out = append(out, ProviderSymbolContractV1{
			Name: name, ParamSlots: signature.ParamSlots,
			ReturnSlots: signature.ReturnSlots, Digest: digest, CallABI: callABI,
		})
	}
	return out
}

func mustDigestV1(value string) [32]byte {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		panic("invalid execution-kernel digest authority")
	}
	var digest [32]byte
	copy(digest[:], raw)
	return digest
}

package execkernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/runtimeabi"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
)

const (
	ExecutionKernelCoreModuleV1             = "__tetra_exec_kernel_v1"
	ExecutionKernelNativeIOModuleV1         = "__tetra_exec_native_io_v1"
	ExecutionKernelNoteSymbolV1             = "__tetra_exec_note_v1"
	ExecutionKernelNativeIONoteSymbolV1     = "__tetra_exec_native_io_note_v1"
	ExecutionKernelCapabilitiesSymbolV1     = "__tetra_exec_capabilities_record_v1"
	ExecutionKernelCloneManifestSymbolV1    = "__tetra_exec_clone_site_manifest_v1"
	ExecutionKernelSurfaceRegistrySymbolV1  = "__tetra_exec_surface_registry_v1"
	ExecutionKernelSurfaceModuleV1          = "__tetra_exec_surface_v1"
	ExecutionKernelSurfaceNoteSymbolV1      = "__tetra_exec_surface_note_v1"
	ExecutionKernelSurfaceFirstChildV1      = "__tetra_exec_surface_first_child_v1"
	ExecutionKernelSurfaceDispatchModuleV1  = "__tetra_exec_surface_dispatch_v1"
	ExecutionKernelDispatchConsumerSymbolV1 = "__tetra_exec_v1_dispatch"

	executionKernelSurfaceInitSymbolV1         = "__tetra_exec_surface_v1_init"
	executionKernelSurfaceDomainOpenSymbolV1   = "__tetra_exec_surface_v1_domain_open"
	executionKernelSurfacePrepareBatchSymbolV1 = "__tetra_exec_surface_v1_prepare_batch"
	executionKernelSurfaceSubmitSymbolV1       = "__tetra_exec_surface_v1_submit"
	executionKernelSurfaceJoinSymbolV1         = "__tetra_exec_surface_v1_join"
	executionKernelSurfaceCancelSymbolV1       = "__tetra_exec_surface_v1_cancel"
	executionKernelSurfaceDomainCloseSymbolV1  = "__tetra_exec_surface_v1_domain_close"
	executionKernelSurfaceShutdownSymbolV1     = "__tetra_exec_surface_v1_shutdown"
	executionKernelThreadEntrySymbolV1         = "__tetra_kernel_thread_entry_v1"

	ExecutionKernelNoteBytesV1      = 208
	ExecutionKernelNoteAlignV1      = 16
	ExecutionKernelTargetLinuxX64V1 = 1
	ExecutionKernelEndianMarkerV1   = 0x01020304
)

var emptyProgramDispatchRegistryV1 = []byte(
	"tetra.exec.program-dispatch-registry.v1\n" +
		"entry_count|0\n",
)

var surfaceProgramDispatchRegistryV1 = []byte(
	"tetra.exec.program-dispatch-registry.v1\n" +
		"entry_count|3\n" +
		"entry|00000001|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
		"entry|00000002|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n" +
		"entry|00000003|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=4\n",
)

func SurfaceProgramDispatchRegistryV1() []byte {
	return append([]byte(nil), surfaceProgramDispatchRegistryV1...)
}

func SurfaceTextProgramDispatchRegistryV1(
	templates []semanticsmodel.SurfacePrivacyTemplateV1,
) ([]byte, error) {
	canonical, err := semanticsmodel.FinalizeSurfacePrivacyTemplatesV1(templates)
	if err != nil {
		return nil, err
	}
	if len(canonical) == 0 {
		return nil, fmt.Errorf("EXECPROV1010 Surface Text registry has no privacy template")
	}
	var out bytes.Buffer
	out.Write(surfaceProgramDispatchRegistryV1)
	fmt.Fprintf(&out, "privacy_count|%d\n", len(canonical))
	for index, template := range canonical {
		if template.Ordinal != uint32(index) {
			return nil, fmt.Errorf("EXECPROV1011 noncanonical Surface Text privacy ordinal")
		}
		preimage, err := template.PreimageV1()
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(
			&out,
			"privacy|%02x|%s|%x\n",
			index,
			hex.EncodeToString(preimage),
			template.TemplateDigest,
		)
	}
	registry := out.Bytes()
	if err := ValidateProgramDispatchRegistryV1(registry); err != nil {
		return nil, err
	}
	return append([]byte(nil), registry...), nil
}

type ProgramDispatchEntryV1 struct {
	EntryID          uint32
	Kind             uint32
	DescriptorDigest [32]byte
	MaximumLanes     uint32
}

type ProgramDispatchRegistryProfileV1 struct {
	Entries                []ProgramDispatchEntryV1
	SurfaceEntryCount      uint32
	ActorEntryCount        uint32
	MaximumSurfaceLanes    uint32
	PrivacyTemplateBytes   [][]byte
	PrivacyTemplateDigests [][32]byte
}

func (profile ProgramDispatchRegistryProfileV1) HasSurfaceV1() bool {
	return profile.SurfaceEntryCount != 0
}

func (profile ProgramDispatchRegistryProfileV1) HasSurfaceTextV1() bool {
	return len(profile.PrivacyTemplateBytes) != 0
}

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
	_, err := ParseProgramDispatchRegistryV1(raw)
	return err
}

func ParseProgramDispatchRegistryV1(
	raw []byte,
) (ProgramDispatchRegistryProfileV1, error) {
	var profile ProgramDispatchRegistryProfileV1
	if len(raw) == 0 || !bytes.HasSuffix(raw, []byte{'\n'}) || bytes.Contains(raw, []byte{'\r'}) {
		return profile, fmt.Errorf("EXECPROV1001 registry requires UTF-8 LF with final LF")
	}
	lines := strings.Split(string(raw[:len(raw)-1]), "\n")
	if len(lines) < 2 || lines[0] != "tetra.exec.program-dispatch-registry.v1" ||
		!strings.HasPrefix(lines[1], "entry_count|") {
		return profile, fmt.Errorf("EXECPROV1002 registry header mismatch")
	}
	countText := strings.TrimPrefix(lines[1], "entry_count|")
	if countText == "" || (len(countText) > 1 && countText[0] == '0') {
		return profile, fmt.Errorf("EXECPROV1003 noncanonical registry count")
	}
	count, err := strconv.ParseUint(countText, 10, 32)
	if err != nil || int(count)+2 > len(lines) {
		return profile, fmt.Errorf("EXECPROV1004 registry row count mismatch")
	}
	profile.Entries = make([]ProgramDispatchEntryV1, 0, int(count))
	var previous uint64
	seen := make(map[uint64]struct{}, int(count))
	entryEnd := 2 + int(count)
	for index, line := range lines[2:entryEnd] {
		fields := strings.Split(line, "|")
		if len(fields) != 5 || fields[0] != "entry" || len(fields[1]) != 8 ||
			(fields[2] != "1" && fields[2] != "2") ||
			(fields[4] != "lanes=1" && fields[4] != "lanes=2" &&
				fields[4] != "lanes=3" && fields[4] != "lanes=4") {
			return profile, fmt.Errorf("EXECPROV1005 malformed registry row %d", index)
		}
		entryID, err := strconv.ParseUint(fields[1], 16, 32)
		if err != nil || strings.ToLower(fields[1]) != fields[1] || entryID == 0 ||
			(index != 0 && entryID <= previous) {
			return profile, fmt.Errorf("EXECPROV1006 unsorted or reserved registry entry")
		}
		if _, duplicate := seen[entryID]; duplicate {
			return profile, fmt.Errorf("EXECPROV1007 duplicate registry entry")
		}
		seen[entryID] = struct{}{}
		previous = entryID
		if len(fields[3]) != 64 || strings.ToLower(fields[3]) != fields[3] {
			return profile, fmt.Errorf("EXECPROV1008 malformed descriptor digest")
		}
		decoded, err := hex.DecodeString(fields[3])
		if err != nil || len(decoded) != 32 {
			return profile, fmt.Errorf("EXECPROV1008 malformed descriptor digest")
		}
		if fields[2] == "2" && fields[4] != "lanes=1" {
			return profile, fmt.Errorf("EXECPROV1009 Actor entry has non-single lane policy")
		}
		kind, _ := strconv.ParseUint(fields[2], 10, 32)
		lanes, _ := strconv.ParseUint(strings.TrimPrefix(fields[4], "lanes="), 10, 32)
		entry := ProgramDispatchEntryV1{
			EntryID: uint32(entryID), Kind: uint32(kind), MaximumLanes: uint32(lanes),
		}
		copy(entry.DescriptorDigest[:], decoded)
		profile.Entries = append(profile.Entries, entry)
		if entry.Kind == 1 {
			profile.SurfaceEntryCount++
			if entry.MaximumLanes > profile.MaximumSurfaceLanes {
				profile.MaximumSurfaceLanes = entry.MaximumLanes
			}
		} else {
			profile.ActorEntryCount++
		}
	}
	if entryEnd == len(lines) {
		return profile, nil
	}
	if !strings.HasPrefix(lines[entryEnd], "privacy_count|") {
		return profile, fmt.Errorf("EXECPROV1012 privacy registry header mismatch")
	}
	privacyCountText := strings.TrimPrefix(lines[entryEnd], "privacy_count|")
	if privacyCountText == "" || (len(privacyCountText) > 1 && privacyCountText[0] == '0') {
		return profile, fmt.Errorf("EXECPROV1013 noncanonical privacy template count")
	}
	privacyCount, err := strconv.ParseUint(privacyCountText, 10, 32)
	if err != nil || privacyCount == 0 || privacyCount > 14 ||
		entryEnd+1+int(privacyCount) != len(lines) {
		return profile, fmt.Errorf("EXECPROV1014 privacy template row count mismatch")
	}
	profile.PrivacyTemplateBytes = make([][]byte, int(privacyCount))
	profile.PrivacyTemplateDigests = make([][32]byte, int(privacyCount))
	for index, line := range lines[entryEnd+1:] {
		fields := strings.Split(line, "|")
		if len(fields) != 4 || fields[0] != "privacy" ||
			fields[1] != fmt.Sprintf("%02x", index) ||
			len(fields[2]) == 0 || len(fields[2])&1 != 0 || len(fields[3]) != 64 ||
			strings.ToLower(fields[2]) != fields[2] ||
			strings.ToLower(fields[3]) != fields[3] {
			return profile, fmt.Errorf("EXECPROV1015 malformed privacy template row %d", index)
		}
		preimage, err := hex.DecodeString(fields[2])
		if err != nil || len(preimage) > 1024 {
			return profile, fmt.Errorf("EXECPROV1015 malformed privacy template row %d", index)
		}
		digestBytes, err := hex.DecodeString(fields[3])
		digest := sha256.Sum256(preimage)
		if err != nil || len(digestBytes) != sha256.Size ||
			!bytes.Equal(digestBytes, digest[:]) {
			return profile, fmt.Errorf("EXECPROV1016 privacy template digest mismatch at %d", index)
		}
		profile.PrivacyTemplateBytes[index] = preimage
		copy(profile.PrivacyTemplateDigests[index][:], digestBytes)
	}
	return profile, nil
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

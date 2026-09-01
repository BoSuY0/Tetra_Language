package runtimeabi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64CETSubstrateWorkerShadowContextWireAndState(t *testing.T) {
	if unsafe.Sizeof(runtimeabi.WorkerShadowContextV1{}) != runtimeabi.WorkerShadowContextBytesV1 {
		t.Fatalf("WorkerShadowContextV1 size = %d", unsafe.Sizeof(runtimeabi.WorkerShadowContextV1{}))
	}
	active := runtimeabi.WorkerShadowContextV1{
		WorkerGeneration:  7,
		PhysicalID:        3,
		ShadowBase:        0x0000000200000000,
		ShadowExtent:      2 * 1024 * 1024,
		SavedSSP:          0x0000000200200000,
		ContextGeneration: 11,
		StateFlags:        uint64(runtimeabi.WorkerShadowActiveNoTokenV1),
	}
	if err := runtimeabi.ValidateWorkerShadowContextV1(2, active, active.SavedSSP, 0); err != nil {
		t.Fatalf("active WorkerShadow: %v", err)
	}
	wire := runtimeabi.EncodeWorkerShadowContextV1(active)
	decoded, err := runtimeabi.DecodeWorkerShadowContextV1(wire[:])
	if err != nil || decoded != active {
		t.Fatalf("WorkerShadow round trip = %#v, %v", decoded, err)
	}
	tokenReady := active
	tokenReady.StateFlags = uint64(runtimeabi.WorkerShadowTokenReadyV1)
	tokenReady.RestoreTokenAddr = tokenReady.SavedSSP - 8
	if err := runtimeabi.ValidateWorkerShadowContextV1(
		2, tokenReady, 0, tokenReady.SavedSSP|1,
	); err != nil {
		t.Fatalf("token-ready WorkerShadow: %v", err)
	}
	for name, mutate := range map[string]func(*runtimeabi.WorkerShadowContextV1, *uint64){
		"below-4g":          func(value *runtimeabi.WorkerShadowContextV1, token *uint64) { value.ShadowBase = 0x1000 },
		"wrong-extent":      func(value *runtimeabi.WorkerShadowContextV1, token *uint64) { value.ShadowExtent = 256 * 1024 },
		"token-bit1":        func(value *runtimeabi.WorkerShadowContextV1, token *uint64) { *token |= 2 },
		"high-state-bits":   func(value *runtimeabi.WorkerShadowContextV1, token *uint64) { value.StateFlags |= 1 << 8 },
		"wrong-physical-id": func(value *runtimeabi.WorkerShadowContextV1, token *uint64) { value.PhysicalID = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			broken := tokenReady
			token := tokenReady.SavedSSP | 1
			mutate(&broken, &token)
			if err := runtimeabi.ValidateWorkerShadowContextV1(2, broken, 0, token); err == nil {
				t.Fatalf("WorkerShadow mutation %s accepted", name)
			}
		})
	}
}

func TestLinuxX64CETSubstrateKernelThreadStartExactWire(t *testing.T) {
	mappingBase := uint64(0x0000000200000000)
	start, err := runtimeabi.NewKernelThreadStartV1(
		runtimeabi.KernelThreadClassBlockingV1,
		67,
		9,
		mappingBase,
		13,
		0,
		0x0000000300000000,
	)
	if err != nil {
		t.Fatalf("NewKernelThreadStartV1: %v", err)
	}
	if unsafe.Sizeof(start) != runtimeabi.KernelThreadStartBytesV1 {
		t.Fatalf("KernelThreadStartV1 size = %d", unsafe.Sizeof(start))
	}
	if err := runtimeabi.ValidateKernelThreadStartV1(start, mappingBase); err != nil {
		t.Fatalf("ValidateKernelThreadStartV1: %v", err)
	}
	wire := runtimeabi.EncodeKernelThreadStartV1(start)
	decoded, err := runtimeabi.DecodeKernelThreadStartV1(wire[:])
	if err != nil || decoded != start {
		t.Fatalf("KernelThreadStart round trip = %#v, %v", decoded, err)
	}
	for name, mutate := range map[string]func(*runtimeabi.KernelThreadStartV1){
		"wrong-row":        func(value *runtimeabi.KernelThreadStartV1) { value.FixedShadowRowIndex = 64 },
		"worker-local":     func(value *runtimeabi.KernelThreadStartV1) { value.WorkerLocalPtr = 1 },
		"wrong-stack":      func(value *runtimeabi.KernelThreadStartV1) { value.NormalStackSize = 2 * 1024 * 1024 },
		"stale-generation": func(value *runtimeabi.KernelThreadStartV1) { value.ShadowContextGeneration = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			broken := start
			mutate(&broken)
			if err := runtimeabi.ValidateKernelThreadStartV1(broken, mappingBase); err == nil {
				t.Fatalf("KernelThreadStart mutation %s accepted", name)
			}
		})
	}
	if _, err := runtimeabi.NewKernelThreadStartV1(
		runtimeabi.KernelThreadClassCPUV1,
		runtimeabi.WorkerShadowMainRowV1,
		9,
		mappingBase,
		13,
		0x0000000400000000,
		0x0000000300000000,
	); err == nil {
		t.Fatalf("CPU clone start accepted the process-main row")
	}
}

func TestLinuxX64CETSubstrateTerminalMappingIsWholeAndImmutable(t *testing.T) {
	mapping := make([]byte, runtimeabi.WorkerShadowMappingBytesV1)
	used := map[uint32]runtimeabi.WorkerShadowTerminalIdentityV1{
		0:  {WorkerGeneration: 1, PhysicalID: 1},
		64: {WorkerGeneration: 2, PhysicalID: 0},
	}
	for index, identity := range used {
		row := runtimeabi.WorkerShadowContextV1{
			WorkerGeneration: identity.WorkerGeneration,
			PhysicalID:       identity.PhysicalID,
			StateFlags:       uint64(runtimeabi.WorkerShadowClosedV1),
		}
		wire := runtimeabi.EncodeWorkerShadowContextV1(row)
		copy(mapping[int(index)*runtimeabi.WorkerShadowContextBytesV1:], wire[:])
	}
	digest, err := runtimeabi.ValidateTerminalWorkerShadowMappingV1(mapping, used)
	if err != nil || digest == ([32]byte{}) {
		t.Fatalf("ValidateTerminalWorkerShadowMappingV1 = %x, %v", digest, err)
	}
	broken := append([]byte(nil), mapping...)
	broken[len(broken)-1] = 1
	if _, err := runtimeabi.ValidateTerminalWorkerShadowMappingV1(broken, used); err == nil ||
		!strings.Contains(err.Error(), "zero tail") {
		t.Fatalf("nonzero terminal tail accepted: %v", err)
	}
	if _, err := runtimeabi.ValidateTerminalWorkerShadowMappingV1(mapping[:len(mapping)-1], used); err == nil {
		t.Fatalf("prefix-only mapping accepted")
	}
}

func TestLinuxX64CETSubstrateContractMatchesExecutableConstants(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	path := filepath.Join(root, "docs", "contracts", "runtime", "kernel-linux-x64-substrate.v1.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read substrate contract: %v", err)
	}
	if !bytes.HasSuffix(raw, []byte("\n")) {
		t.Fatalf("substrate contract lacks one final LF")
	}
	var contract struct {
		Schema     string `json:"schema"`
		Target     string `json:"target"`
		ABIVersion uint32 `json:"abi_version"`
		Profile    struct {
			SHSTK           uint32 `json:"shstk"`
			IBT             uint32 `json:"ibt"`
			PassiveFallback bool   `json:"passive_fallback"`
		} `json:"profile"`
		Clone3 struct {
			Syscall       uint64 `json:"syscall"`
			ArgsBytes     uint64 `json:"args_bytes"`
			Flags         string `json:"flags"`
			CPUStackBytes uint64 `json:"cpu_stack_bytes"`
			AuxStackBytes uint64 `json:"aux_stack_bytes"`
		} `json:"clone3"`
		WorkerShadow struct {
			MappingBytes  uint64 `json:"mapping_bytes"`
			Rows          uint64 `json:"rows"`
			RowBytes      uint64 `json:"row_bytes"`
			ZeroTailBytes uint64 `json:"zero_tail_bytes"`
		} `json:"worker_shadow"`
		Seccomp struct {
			CompilerProjectionSHA256 string   `json:"compiler_projection_sha256"`
			ObjectCount              uint64   `json:"object_count"`
			RoleVariants             []string `json:"role_variants"`
		} `json:"seccomp"`
		Trace struct {
			BundleSHA256 string `json:"bundle_sha256"`
		} `json:"trace_isolation"`
		ByteIdentities struct {
			Startup    map[string]codeIdentity `json:"startup"`
			FirstChild map[string]codeIdentity `json:"first_child"`
		} `json:"byte_identities"`
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("parse substrate contract: %v", err)
	}
	if contract.Schema != execkernel.KernelLinuxX64SubstrateSchemaV1 ||
		contract.Target != "linux-x64" || contract.ABIVersion != 1 ||
		contract.Profile.SHSTK != 1 || contract.Profile.IBT != 0 ||
		contract.Profile.PassiveFallback ||
		contract.Clone3.Syscall != execkernel.LinuxX64Clone3SyscallV1 ||
		contract.Clone3.ArgsBytes != execkernel.LinuxX64CloneArgsBytesV1 ||
		contract.Clone3.Flags != "0x01bd0f00" ||
		contract.Clone3.CPUStackBytes != runtimeabi.KernelCPUStackBytesV1 ||
		contract.Clone3.AuxStackBytes != runtimeabi.KernelAuxStackBytesV1 ||
		contract.WorkerShadow.MappingBytes != runtimeabi.WorkerShadowMappingBytesV1 ||
		contract.WorkerShadow.Rows != runtimeabi.WorkerShadowRowCountV1 ||
		contract.WorkerShadow.RowBytes != runtimeabi.WorkerShadowContextBytesV1 ||
		contract.WorkerShadow.ZeroTailBytes != runtimeabi.WorkerShadowZeroTailBytesV1 ||
		contract.Seccomp.CompilerProjectionSHA256 != execkernel.SeccompCompilerProjectionSHA256V1 ||
		contract.Seccomp.ObjectCount != 32 ||
		strings.Join(contract.Seccomp.RoleVariants, ",") != "C5,C6,C7" ||
		contract.Trace.BundleSHA256 != execkernel.TraceIsolationBundleSHA256V1 {
		t.Fatalf("substrate contract drift: %#v", contract)
	}
	for _, plan := range execkernel.StartupPlansV1() {
		identity, ok := contract.ByteIdentities.Startup[string(plan.Class)]
		if !ok {
			t.Fatalf("missing startup byte identity %s", plan.Class)
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(plan.EntryCode))
		if identity.Bytes != len(plan.EntryCode) || identity.FirstCallOffset != plan.FirstCallOffset ||
			identity.SHA256 != digest {
			t.Fatalf("startup byte identity %s drift: %#v / %s", plan.Class, identity, digest)
		}
	}
	for name, class := range map[string]runtimeabi.KernelThreadClassV1{
		"CPU": runtimeabi.KernelThreadClassCPUV1, "REACTOR": runtimeabi.KernelThreadClassReactorV1,
		"BLOCKING": runtimeabi.KernelThreadClassBlockingV1,
	} {
		plan, err := execkernel.BuildLinuxX64FirstChildV1(class)
		if err != nil {
			t.Fatalf("BuildLinuxX64FirstChildV1(%s): %v", name, err)
		}
		identity, ok := contract.ByteIdentities.FirstChild[name]
		if !ok {
			t.Fatalf("missing first-child byte identity %s", name)
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(plan.Code))
		if identity.Bytes != len(plan.Code) || identity.FirstCallOffset != plan.FirstCallOffset ||
			identity.SHA256 != digest {
			t.Fatalf("first-child byte identity %s drift: %#v / %s", name, identity, digest)
		}
	}
}

type codeIdentity struct {
	Bytes           int    `json:"bytes"`
	FirstCallOffset int    `json:"first_call_offset"`
	SHA256          string `json:"sha256"`
}

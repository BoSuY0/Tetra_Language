package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

const (
	MemoryRuntimeMaintenanceModuleV1 = "tetra.memrt.kernel-extension.v1"

	MemoryRuntimeWorkerMaintenanceV1Symbol = "__tetra_memrt_worker_maintenance_v1"
	MemoryRuntimeTypedOwnerBindV1Symbol    = "__tetra_memrt_typed_owner_bind_v1"
	// MemoryRuntimePrivateProcessRootRelocationV1 is a linker-private binding
	// directive. The external TOBJ reader rejects it. The native linker accepts
	// it only from the exact two-symbol maintenance provider and resolves it to
	// the exact full Memory provider's private Data base.
	MemoryRuntimePrivateProcessRootRelocationV1 = "__tetra_memrt_private_process_root_v2"

	MemoryRuntimeWorkerMaintenanceContractDigestV1Hex = "13ea3bb87b0e0c2009a2adccd1527b2b8f3745891efc096673548b5c5df931f4"
	MemoryRuntimeTypedOwnerBindContractDigestV1Hex    = "4c22118a369662423e855d40eb52dd3d493b7325a65f47e28f8de09d58f00415"
	MemoryRuntimeWorkerMaintenancePhysicalDigestV1Hex = "5bbe4d2fdf659bc69b6c6b8eb140331337684d82fd0676d88554cf388ec4e76d"
	MemoryRuntimeTypedOwnerBindPhysicalDigestV1Hex    = "ee98f479344bd81bc262eb922dd7354928886ce7d8455b467988d2dcc7e4b2d7"
	MemoryRuntimeMaintenanceProviderDigestV1Hex       = "b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39"
	MemoryRuntimeRemoteRouteLayoutDigestV1Hex         = "133018c09f953254c0db0fd2d4d5d0665526a3d2d6ee8a04a335fa55711a4cdb"

	MemrtTeardownConfigurationBytesV3 = 512

	// MemoryRuntimeProcessRootAlignmentV1 is the alignment the full Memory
	// provider gives its private process root inside its own Data section. The
	// root is a teardown extent of its own, so it starts on a page; that also
	// satisfies the process-root leaf's minimum alignment of 64.
	MemoryRuntimeProcessRootAlignmentV1 = 4096

	// MemoryRuntimePrivateProcessRootLoadBytesV1 is the length of the load
	// sequence MemoryRuntimePrivateProcessRootLoadV1 describes.
	MemoryRuntimePrivateProcessRootLoadBytesV1 = 21
)

// MemoryRuntimePrivateProcessRootLoadV1 returns the exact instructions the full
// Memory provider emits wherever it needs its private root: the object data
// section carries no alignment metadata, so the provider aligns its relocated
// own-data base at runtime. Every producer that rewrites such a load to the
// authenticated root slot must first recognise this shape, and each one derives
// it here so the provider's alignment can never drift away from its readers.
//
//	lea rdi, [rip+provider_data]
//	add rdi, alignment-1
//	and rdi, -alignment
func MemoryRuntimePrivateProcessRootLoadV1() []byte {
	const alignment = MemoryRuntimeProcessRootAlignmentV1
	load := make([]byte, 0, MemoryRuntimePrivateProcessRootLoadBytesV1)
	load = append(load, 0x48, 0x8d, 0x3d, 0, 0, 0, 0)
	load = append(load, 0x48, 0x81, 0xc7)
	load = binary.LittleEndian.AppendUint32(load, uint32(alignment-1))
	load = append(load, 0x48, 0x81, 0xe7)
	load = binary.LittleEndian.AppendUint32(load, ^uint32(alignment-1))
	return load
}

const memoryRuntimeWorkerMaintenanceContractPreimageV1 = "schema=tetra.memrt.kernel-extension.symbol-contract.v1\n" +
	"target=linux-x64\n" +
	"module=tetra.memrt.kernel-extension.v1\n" +
	"name=__tetra_memrt_worker_maintenance_v1\n" +
	"param_slots=3\n" +
	"return_slots=2\n" +
	"max_items=1..64\n" +
	"flags=1_drain_remote\n" +
	"thread=current_cpu_worker_only\n" +
	"allocation=none\n" +
	"route_layout_sha256=133018c09f953254c0db0fd2d4d5d0665526a3d2d6ee8a04a335fa55711a4cdb\n" +
	"progress=drained_low32|more_bit32|reserved_33_63_zero\n" +
	"status=MemoryRuntimeV2_Pack_code_low32_detail_zero\n" +
	"reclamation_os_error=retain_current_node_then_fixed_diagnostic_exit_group_70\n" +
	"return=status,progress\n"

const memoryRuntimeTypedOwnerBindContractPreimageV1 = "schema=tetra.memrt.typed-owner-bind.symbol-contract.v1\n" +
	"target=linux-x64\n" +
	"module=tetra.memrt.kernel-extension.v1\n" +
	"name=__tetra_memrt_typed_owner_bind_v1\n" +
	"param_slots=2\n" +
	"return_slots=1\n" +
	"descriptor_bytes=96\n" +
	"thread=current_cpu_worker_or_bootstrap_main\n" +
	"allocation=none\n" +
	"directory_layout_sha256=91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0\n" +
	"domain_owner_layout_sha256=2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8\n" +
	"object_contract_registry_schema_sha256=c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997\n" +
	"admission=acquire_directory_operation_only_ACTIVE_release_after_bound_bit_or_failure\n" +
	"publication=validate_copy_then_EMPTY_to_BINDING_to_ACTIVE_then_bound_bit\n" +
	"lifetime=one_bind_per_class_no_unbind_or_rebind\n" +
	"status=MemoryRuntimeV2_Pack_code_low32_detail_zero\n"

const memoryRuntimeWorkerMaintenancePhysicalPreimageV1 = "tetra.memrt.kernel-extension.physical-abi.v1\n" +
	"target=linux-x64-sysv\n" +
	"parameters=rdi:tls_base_u64,rsi:max_items_u64,rdx:flags_u64\n" +
	"results=rax:status_u64,rdx:progress_u64\n" +
	"status=MemoryRuntimeV2_Pack(rax.low32,detail_zero);rax.high32=zero\n" +
	"caller_rsp_mod16_before_call=0\n" +
	"callee_rsp_mod16_on_entry=8\n" +
	"direction_flag=clear-on-entry-and-return\n" +
	"red_zone=forbidden-in-runtime\n" +
	"fs_base=unchanged\n" +
	"caller_saved=rax,rcx,rdx,rsi,rdi,r8,r9,r10,r11\n" +
	"callee_saved=rbx,rbp,r12,r13,r14,r15\n" +
	"r15=WorkerLocalV1*\n"

const memoryRuntimeTypedOwnerBindPhysicalPreimageV1 = "tetra.memrt.typed-owner-bind.physical-abi.v1\n" +
	"target=linux-x64-sysv\n" +
	"parameters=rdi:descriptor96_const_ptr,rsi:descriptor_bytes_u64\n" +
	"results=rax:status_u64\n" +
	"status=MemoryRuntimeV2_Pack(rax.low32,detail_zero);rax.high32=zero\n" +
	"caller_rsp_mod16_before_call=0\n" +
	"callee_rsp_mod16_on_entry=8\n" +
	"direction_flag=clear-on-entry-and-return\n" +
	"red_zone=forbidden-in-runtime\n" +
	"fs_base=unchanged\n" +
	"caller_saved=rax,rcx,rdx,rsi,rdi,r8,r9,r10,r11\n" +
	"callee_saved=rbx,rbp,r12,r13,r14,r15\n" +
	"r15=current_WorkerLocalV1_or_zero_for_bootstrap_main\n" +
	"descriptor=read_exactly_once_into_fixed_stack_copy_before_validation\n"

const memoryRuntimeMaintenanceProviderPreimageV1 = "schema=tetra.memrt.kernel-extension.provider-contract.v1\n" +
	"target=linux-x64\n" +
	"module=tetra.memrt.kernel-extension.v1\n" +
	"symbol_count=2\n" +
	"symbol_1_name=__tetra_memrt_worker_maintenance_v1\n" +
	"symbol_1_contract_sha256=13ea3bb87b0e0c2009a2adccd1527b2b8f3745891efc096673548b5c5df931f4\n" +
	"symbol_2_name=__tetra_memrt_typed_owner_bind_v1\n" +
	"symbol_2_contract_sha256=4c22118a369662423e855d40eb52dd3d493b7325a65f47e28f8de09d58f00415\n"

type MemoryRuntimeMaintenanceSymbolContractV1 struct {
	Target         string
	Module         string
	Name           string
	ParamSlots     int
	ReturnSlots    int
	Digest         [32]byte
	PhysicalDigest [32]byte
}

func (contract MemoryRuntimeMaintenanceSymbolContractV1) HasExactABI() bool {
	for _, expected := range memoryRuntimeMaintenanceSymbolContractsV1() {
		if contract == expected {
			return true
		}
	}
	return false
}

func MemoryRuntimeMaintenanceSymbolContractsV1() []MemoryRuntimeMaintenanceSymbolContractV1 {
	return append(
		[]MemoryRuntimeMaintenanceSymbolContractV1(nil),
		memoryRuntimeMaintenanceSymbolContractsV1()...,
	)
}

// The table is hashed once. The IR verifier looks a runtime symbol up for every
// call instruction, so hashing the four preimages per lookup is not affordable.
// Nothing in this package writes to the table; exported callers get a copy.
var memoryRuntimeMaintenanceSymbolContractTableV1 = [...]MemoryRuntimeMaintenanceSymbolContractV1{
	{
		Target: "linux-x64", Module: MemoryRuntimeMaintenanceModuleV1,
		Name: MemoryRuntimeWorkerMaintenanceV1Symbol, ParamSlots: 3, ReturnSlots: 2,
		Digest:         sha256.Sum256([]byte(memoryRuntimeWorkerMaintenanceContractPreimageV1)),
		PhysicalDigest: sha256.Sum256([]byte(memoryRuntimeWorkerMaintenancePhysicalPreimageV1)),
	},
	{
		Target: "linux-x64", Module: MemoryRuntimeMaintenanceModuleV1,
		Name: MemoryRuntimeTypedOwnerBindV1Symbol, ParamSlots: 2, ReturnSlots: 1,
		Digest:         sha256.Sum256([]byte(memoryRuntimeTypedOwnerBindContractPreimageV1)),
		PhysicalDigest: sha256.Sum256([]byte(memoryRuntimeTypedOwnerBindPhysicalPreimageV1)),
	},
}

func memoryRuntimeMaintenanceSymbolContractsV1() []MemoryRuntimeMaintenanceSymbolContractV1 {
	return memoryRuntimeMaintenanceSymbolContractTableV1[:]
}

func MemoryRuntimeMaintenanceSymbolContractForNameV1(
	name string,
) (MemoryRuntimeMaintenanceSymbolContractV1, bool) {
	for _, contract := range memoryRuntimeMaintenanceSymbolContractsV1() {
		if contract.Name == name {
			return contract, true
		}
	}
	return MemoryRuntimeMaintenanceSymbolContractV1{}, false
}

func MemoryRuntimeMaintenanceProviderDigestV1() [32]byte {
	return sha256.Sum256([]byte(memoryRuntimeMaintenanceProviderPreimageV1))
}

// BuildStandaloneMemrtTeardownConfigurationV3 constructs the immutable
// Memory-only profile.  The Kernel-combined slot and all owner-class masks are
// deliberately zero, so selecting this record can never activate Kernel work.
func BuildStandaloneMemrtTeardownConfigurationV3() ([]byte, error) {
	configuration, err := buildStandaloneMemrtTeardownConfigurationUncheckedV3()
	if err != nil {
		return nil, err
	}
	if err := ValidateStandaloneMemrtTeardownConfigurationV3(configuration); err != nil {
		return nil, err
	}
	return configuration, nil
}

func ValidateStandaloneMemrtTeardownConfigurationV3(configuration []byte) error {
	if len(configuration) != MemrtTeardownConfigurationBytesV3 {
		return fmt.Errorf(
			"memrt standalone teardown configuration has %d bytes",
			len(configuration),
		)
	}
	want, err := buildStandaloneMemrtTeardownConfigurationUncheckedV3()
	if err != nil {
		return err
	}
	if !bytes.Equal(configuration, want) {
		return fmt.Errorf("memrt standalone teardown configuration is not canonical")
	}
	if MemrtTeardownConfigurationClaimsKernelV3(configuration) {
		return fmt.Errorf("memrt standalone teardown configuration claims Kernel execution")
	}
	return nil
}

func buildStandaloneMemrtTeardownConfigurationUncheckedV3() ([]byte, error) {
	// Avoid recursion through the public self-validating constructor.
	configuration := make([]byte, MemrtTeardownConfigurationBytesV3)
	binary.LittleEndian.PutUint32(configuration[0:4], 3)
	binary.LittleEndian.PutUint32(configuration[4:8], MemrtTeardownConfigurationBytesV3)
	binary.LittleEndian.PutUint32(configuration[8:12], 1)
	binary.LittleEndian.PutUint32(configuration[12:16], 4096)
	copyDigestHexV3(configuration[16:48], MemoryRuntimeV2LifecycleBindingDigestHex)
	copyDigestHexV3(configuration[80:112], MemoryRuntimeV2StatusABIDigestHex)
	copyDigestHexV3(configuration[240:272], MemoryRuntimeRemoteRouteLayoutDigestV1Hex)
	copyDigestHexV3(
		configuration[368:400],
		"c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997",
	)
	full := MemoryRuntimeV2FullProviderDigest()
	process := MemoryRuntimeProcessRootLayoutDigest()
	domain := MemoryRuntimeDomainOwnerLayoutDigest()
	allocator := MemoryRuntimeAllocatorAuthorityLayoutDigest()
	typed := MemoryRuntimeTypedOwnerDirectoryLayoutDigest()
	copy(configuration[48:80], full[:])
	copy(configuration[112:144], process[:])
	copy(configuration[144:176], domain[:])
	copy(configuration[176:208], allocator[:])
	copy(configuration[208:240], typed[:])
	union := sha256.Sum256(bytes.Join([][]byte{
		[]byte("tetra.memrt.standalone.contract-union.v1"),
		configuration[16:272], configuration[368:400],
	}, []byte{'\n'}))
	copy(configuration[400:432], union[:])
	binary.LittleEndian.PutUint32(configuration[432:436], 1)
	binary.LittleEndian.PutUint32(configuration[436:440], 8192)
	binary.LittleEndian.PutUint32(configuration[440:444], 4096)
	binary.LittleEndian.PutUint32(configuration[444:448], 4104)
	binary.LittleEndian.PutUint32(configuration[448:452], 4104)
	binary.LittleEndian.PutUint32(configuration[452:456], 5)
	binary.LittleEndian.PutUint32(configuration[456:460], 16384)
	binary.LittleEndian.PutUint32(configuration[460:464], 128)
	binary.LittleEndian.PutUint64(configuration[464:472], 1<<32)
	binary.LittleEndian.PutUint64(configuration[496:504], 525376)
	binary.LittleEndian.PutUint64(configuration[504:512], 528384)
	return configuration, nil
}

func MemrtTeardownConfigurationClaimsKernelV3(configuration []byte) bool {
	if len(configuration) != MemrtTeardownConfigurationBytesV3 {
		return true
	}
	return binary.LittleEndian.Uint32(configuration[432:436]) != 1 ||
		!allZeroV3(configuration[336:368]) ||
		binary.LittleEndian.Uint64(configuration[480:488]) != 0 ||
		binary.LittleEndian.Uint64(configuration[488:496]) != 0
}

func copyDigestHexV3(destination []byte, value string) {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 || len(destination) != 32 {
		panic("invalid compiled memrt teardown digest")
	}
	copy(destination, raw)
}

func allZeroV3(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

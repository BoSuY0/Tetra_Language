package runtimeabi

import "crypto/sha256"

// These constants describe an unselected process-image accounting input.
// They do not issue a native origin, a validated RAM row, or reclaim authority.
const (
	RuntimeProcessImageLifetimeReportSchemaV2 = "tetra.runtime-process-image." +
		"lifetime-report.successor.v2"
	RuntimeProcessImageResourcePolicySchemaV2 = "tetra.runtime-process-image." +
		"resource-policy.successor.v2"
	RuntimeProcessImageLifetimeReportContractSHA256V2 = "cac1a660dafcefd527740955fa4d4cb07555" +
		"09dca69dc66c546929c5118fbf26"
	RuntimeProcessImageLifetimeReportContractPreimageBytesV2 = 1315
	RuntimeProcessImageResourcePolicySHA256V2                = "41ce3a5fa8fc7b39922de1eb127020a961b6" +
		"e36a453aa4e480b93ef23813458f"
	RuntimeProcessImageResourcePolicyPreimageBytesV2        = 911
	RuntimeProcessImageResourceNativeOriginContractSHA256V2 = "6ae06ffe9e5656df432392d5a2933949d89bf" +
		"c3214b4f95a4eacdfbefeb5f2f5"

	RuntimeProcessImageResourceRecordMagicV2     uint64 = 0x000034494d525441
	RuntimeProcessImageResourceRecordVersionV2   uint64 = 4
	RuntimeProcessImageResourceRecordBytesV2            = 192
	RuntimeProcessImageResourceRecordAlignmentV2        = 64
	RuntimeProcessImageResourceLocationKindV2    uint64 = 2
	RuntimeProcessImageResourceReactorIndexV2    uint64 = 11
	RuntimeProcessImageResourceLogicalBytesV2    uint64 = 8423424
	RuntimeProcessImageResourcePhysicalBytesV2   uint64 = 8425472
	RuntimeProcessImageResourceZeroTailBytesV2   uint64 = 2048
	RuntimeProcessImageResourceAlignmentV2       uint64 = 4096
	RuntimeProcessImageResourceLifetimeImageV2   uint64 = 1

	RuntimeProcessImageResourceMagicOffsetV2              = 0
	RuntimeProcessImageResourceVersionOffsetV2            = 8
	RuntimeProcessImageResourceBytesOffsetV2              = 16
	RuntimeProcessImageResourceLocationKindOffsetV2       = 24
	RuntimeProcessImageResourceSourceIndexOffsetV2        = 32
	RuntimeProcessImageResourceLogicalBytesOffsetV2       = 40
	RuntimeProcessImageResourcePhysicalBytesOffsetV2      = 48
	RuntimeProcessImageResourceZeroTailBytesOffsetV2      = 56
	RuntimeProcessImageResourceAlignmentOffsetV2          = 64
	RuntimeProcessImageResourceLifetimeOffsetV2           = 72
	RuntimeProcessImageResourceSourceWireDigestOffsetV2   = 80
	RuntimeProcessImageResourceNativeOriginDigestOffsetV2 = 112
	RuntimeProcessImageResourcePolicyDigestOffsetV2       = 144
	RuntimeProcessImageResourceReservedOffsetV2           = 176
	RuntimeProcessImageResourceReservedBytesV2            = 16
)

const runtimeProcessImageLifetimeReportContractPreimageV2 = `schema=tetra.runtime-process-image.` +
	`lifetime-report.successor.v2
target=linux-x64
selection=unselected
v1=Report,ValidateReport,Static,M2,NoEscape-preserved
owner=domain:process
allocation=actual-constructor-owned-image-NOBITS
extent=logical,physical,zero-tail-distinct-no-double-count
source=whole-fixed-constructor-wire,sections,symbols,relocations,sites-and-closure
placement=actual-final-owned-span,checked-canonical-u64,alignment-and-nonalias
final=whole-Code,whole-ELF,decoded-targets-and-all-unchanged-bytes-audited
pointer_flows=real-address-returns,source-Data-retention,finite-owned-consumers,private-stack-spills
uses=all-producers,consumers,returns,stores,reads,indirect-edges-and-syscall-pointer-borrows
borrow=actual-ABI-range-and-retained-lifetime-closed-before-static-free
lifetime=process-image-load-until-process-image-teardown
free=process-image-teardown-only
dynamic_credit=none
function_NoEscape=unclaimed-real-escapes-preserved
grade=none
shape=descriptive-not-semantic-proof
semantic_issuer=private-concrete-finalization-from-replayed-sources-and-final-output
unknown_use=refuse
runtime_permission=none
writer_exclusion=separate-unproved-by-report
join,drain,sealing,no_readers=separate-unproved-by-report
roles,syscalls,public_domains=unchanged
native_hookup=absent
reclaim_permission=absent
`

const runtimeProcessImageResourcePolicyPreimageV2 = `schema=tetra.runtime-process-image.resource-` +
	`policy.successor.v2
report_contract=sha256:cac1a660dafcefd527740955fa4d4cb0755509dca69dc66c546929c5118fbf26
owner=domain:process
placement=owned-process-image-NOBITS
lifetime=process-image-load-to-process-image-teardown
function_escapes=declared-address-returns-and-source-Data-retention
function_NoEscape=unclaimed
grade=none
source=authentic-ordinary11-reactor-whole-wire
use_proof=private-final-source-closed-pointer-and-borrow-inventory
logical_bytes=8423424
physical_bytes=8425472
zero_tail_bytes=2048
alignment=4096
credit=none
record_magic=000034494d525441
record_version=4
record_bytes=192
record_digests=source-wire,native-origin-contract,resource-policy
native_origin_contract=sha256:6ae06ffe9e5656df432392d5a2933949d89bfc3214b4f95a4eacdfbefeb5f2f5
row=accounting-input-not-runtime-permit
missing_proof=refuse
native_hookup=absent
reclaim_permission=absent
`

// The returned text is the exact UTF-8 contract preimage, with LF line endings
// and one final LF. A digest comparison is descriptive, not a permit.
func RuntimeProcessImageLifetimeReportContractPreimageV2() string {
	return runtimeProcessImageLifetimeReportContractPreimageV2
}

func RuntimeProcessImageLifetimeReportContractDigestV2() [32]byte {
	return sha256.Sum256([]byte(runtimeProcessImageLifetimeReportContractPreimageV2))
}

func RuntimeProcessImageResourcePolicyPreimageV2() string {
	return runtimeProcessImageResourcePolicyPreimageV2
}

func RuntimeProcessImageResourcePolicyDigestV2() [32]byte {
	return sha256.Sum256([]byte(runtimeProcessImageResourcePolicyPreimageV2))
}

// The NativeOrigin V2 contract remains separately owned and unchanged. This
// fixed comparison value binds the approved record vocabulary without a
// runtimeabi import of buildruntime, a caller digest, or a new patch issuer.
func RuntimeProcessImageResourceNativeOriginDigestV2() [32]byte {
	return [32]byte{
		0x6a,
		0xe0,
		0x6f,
		0xfe,
		0x9e,
		0x56,
		0x56,
		0xdf,
		0x43,
		0x23,
		0x92,
		0xd5,
		0xa2,
		0x93,
		0x39,
		0x49,
		0xd8,
		0x9b,
		0xfc,
		0x32,
		0x14,
		0xb4,
		0xf9,
		0x5a,
		0x4e,
		0xac,
		0xdf,
		0xbe,
		0xfe,
		0xb5,
		0xf2,
		0xf5,
	}
}

// RuntimeProcessImageResourceFixedFieldsV2 returns the ten fixed little-endian
// u64 values at offsets0..72. There is no source address or digest input.
// Only a fixed authentic source constructor may fill the three digest fields.
// This detached array is not a native record or semantic validation.
func RuntimeProcessImageResourceFixedFieldsV2() [10]uint64 {
	return [10]uint64{
		RuntimeProcessImageResourceRecordMagicV2,
		RuntimeProcessImageResourceRecordVersionV2,
		RuntimeProcessImageResourceRecordBytesV2,
		RuntimeProcessImageResourceLocationKindV2,
		RuntimeProcessImageResourceReactorIndexV2,
		RuntimeProcessImageResourceLogicalBytesV2,
		RuntimeProcessImageResourcePhysicalBytesV2,
		RuntimeProcessImageResourceZeroTailBytesV2,
		RuntimeProcessImageResourceAlignmentV2,
		RuntimeProcessImageResourceLifetimeImageV2,
	}
}

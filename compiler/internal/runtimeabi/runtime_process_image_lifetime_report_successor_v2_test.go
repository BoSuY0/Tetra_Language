package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRuntimeProcessImageLifetimeReportV2ExactContractAndPolicy(t *testing.T) {
	// These fixed expected texts and hashes are independent comparison inputs.
	const wantContract = `schema=tetra.runtime-process-image.lifetime-report.successor.v2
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
	const wantPolicy = `schema=tetra.runtime-process-image.resource-policy.successor.v2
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
	for _, test := range []struct {
		name, got, want, digest string
		bytes                   int
		actual                  [32]byte
	}{
		{
			"report",
			RuntimeProcessImageLifetimeReportContractPreimageV2(),
			wantContract,
			"cac1a660dafcefd527740955fa4d4cb0755509dca69dc66c546929c5118fbf26",
			1315,
			RuntimeProcessImageLifetimeReportContractDigestV2(),
		},
		{
			"policy",
			RuntimeProcessImageResourcePolicyPreimageV2(),
			wantPolicy,
			"41ce3a5fa8fc7b39922de1eb127020a961b6e36a453aa4e480b93ef23813458f",
			911,
			RuntimeProcessImageResourcePolicyDigestV2(),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.got != test.want || len(test.got) != test.bytes || !utf8.ValidString(test.got) ||
				!strings.HasSuffix(test.got, "\n") || strings.Contains(test.got, "\r") {
				t.Fatal("exact final-LF UTF-8 preimage differs")
			}
			if sha256.Sum256([]byte(test.want)) != test.actual ||
				hex.EncodeToString(test.actual[:]) != test.digest {
				t.Fatal("independently pinned preimage digest differs")
			}
			for _, changed := range []string{
				strings.TrimSuffix(test.got, "\n"), strings.ReplaceAll(test.got, "\n", "\r\n"),
				test.got + "\n", strings.Replace(test.got, "credit=none", "credit=dynamic", 1),
			} {
				if sha256.Sum256([]byte(changed)) == test.actual {
					t.Fatal("changed policy or byte framing retained the approved digest")
				}
			}
		})
	}
	if RuntimeProcessImageLifetimeReportContractPreimageBytesV2 != 1315 ||
		RuntimeProcessImageResourcePolicyPreimageBytesV2 != 911 ||
		RuntimeProcessImageLifetimeReportContractSHA256V2 !=
			"cac1a660dafcefd527740955fa4d4cb0755509dca69dc66c546929c5118fbf26" ||
		RuntimeProcessImageResourcePolicySHA256V2 !=
			"41ce3a5fa8fc7b39922de1eb127020a961b6e36a453aa4e480b93ef23813458f" {
		t.Fatal("published preimage pins differ")
	}
	if !strings.Contains(
		wantPolicy,
		"report_contract=sha256:"+RuntimeProcessImageLifetimeReportContractSHA256V2+"\n",
	) {
		t.Fatal("resource policy does not bind the exact report contract")
	}
}

func TestRuntimeProcessImageResourceRecordV2DistinctFixedLayout(t *testing.T) {
	want := [10]uint64{0x000034494d525441, 4, 192, 2, 11, 8423424, 8425472, 2048, 4096, 1}
	if got := RuntimeProcessImageResourceFixedFieldsV2(); got != want {
		t.Fatal("new fixed record values differ")
	}
	offsets := [10]int{
		RuntimeProcessImageResourceMagicOffsetV2,
		RuntimeProcessImageResourceVersionOffsetV2,
		RuntimeProcessImageResourceBytesOffsetV2,
		RuntimeProcessImageResourceLocationKindOffsetV2,
		RuntimeProcessImageResourceSourceIndexOffsetV2,
		RuntimeProcessImageResourceLogicalBytesOffsetV2,
		RuntimeProcessImageResourcePhysicalBytesOffsetV2,
		RuntimeProcessImageResourceZeroTailBytesOffsetV2,
		RuntimeProcessImageResourceAlignmentOffsetV2,
		RuntimeProcessImageResourceLifetimeOffsetV2,
	}
	var raw [192]byte
	for index, offset := range offsets {
		if offset != index*8 {
			t.Fatal("fixed record fields overlap or leave a gap")
		}
		binary.LittleEndian.PutUint64(raw[offset:offset+8], want[index])
		if binary.LittleEndian.Uint64(raw[offset:offset+8]) != want[index] {
			t.Fatal("fixed record is not a full little-endian u64 field")
		}
	}
	if RuntimeProcessImageResourceRecordBytesV2 != len(raw) ||
		RuntimeProcessImageResourceRecordAlignmentV2 != 64 ||
		RuntimeProcessImageResourceSourceWireDigestOffsetV2 != 80 ||
		RuntimeProcessImageResourceNativeOriginDigestOffsetV2 != 112 ||
		RuntimeProcessImageResourcePolicyDigestOffsetV2 != 144 ||
		RuntimeProcessImageResourceReservedOffsetV2 != 176 ||
		RuntimeProcessImageResourceReservedBytesV2 != 16 {
		t.Fatal("three full digest fields or reserved tail differ")
	}
	if want[6] != want[5]+want[7] || want[6]%want[8] != 0 || want[7] >= want[8] {
		t.Fatal("physical, logical and zero-tail extents were collapsed")
	}
	if want[0] == 0x000033494d525441 || want[1] == 3 {
		t.Fatal("process-image record aliases the old static-M2 row")
	}
	expectedNative, err := hex.DecodeString(
		"6ae06ffe9e5656df432392d5a2933949d89bfc3214b4f95a4eacdfbefeb5f2f5",
	)
	if err != nil {
		t.Fatal(err)
	}
	actualNative := RuntimeProcessImageResourceNativeOriginDigestV2()
	if hex.EncodeToString(actualNative[:]) != hex.EncodeToString(expectedNative) ||
		RuntimeProcessImageResourceNativeOriginContractSHA256V2 != hex.EncodeToString(expectedNative) {
		t.Fatal("approved native-origin comparison identity differs")
	}
}

func TestRuntimeProcessImageLifetimeReportV2PreservesV1PolicyBoundary(t *testing.T) {
	const oldPolicy = "domain=domain:process\nplacement=static\ngrade=M2\nlifetime=image\ncredit=" +
		"none\n"
	old := sha256.Sum256([]byte(oldPolicy))
	if len(oldPolicy) != 75 ||
		hex.EncodeToString(old[:]) != "3515d5754c7dcdcc06eac81ee48b67de23857c98c1d8da6776133dc7277d1a55" {
		t.Fatal("predecessor static-M2 policy pin differs")
	}
	if RuntimeProcessImageResourcePolicyDigestV2() == old ||
		strings.Contains(RuntimeProcessImageResourcePolicyPreimageV2(), "grade=M2\n") ||
		strings.Contains(RuntimeProcessImageResourcePolicyPreimageV2(), "function_NoEscape=proved\n") {
		t.Fatal("new policy silently consumes or grants predecessor NoEscape/M2")
	}
	for _, predicate := range []string{
		"function_NoEscape=unclaimed\n", "grade=none\n", "credit=none\n",
		"row=accounting-input-not-runtime-permit\n",
		"native_hookup=absent\n",
		"reclaim_permission=absent\n",
	} {
		if !strings.Contains(RuntimeProcessImageResourcePolicyPreimageV2(), predicate) {
			t.Fatal("process-image accounting boundary differs")
		}
	}
}

func TestRuntimeProcessImageResourceRecordV2DetachedFacts(t *testing.T) {
	changed := RuntimeProcessImageResourceFixedFieldsV2()
	changed[0], changed[6] = 0, 1
	if got := RuntimeProcessImageResourceFixedFieldsV2(); got[0] != 0x000034494d525441 ||
		got[6] != 8425472 {
		t.Fatal("detached fixed facts alias the approved constructor inputs")
	}
	changedDigest := RuntimeProcessImageResourceNativeOriginDigestV2()
	changedDigest[0] ^= 1
	if got := RuntimeProcessImageResourceNativeOriginDigestV2(); got == changedDigest {
		t.Fatal("detached digest aliases its fixed comparison value")
	}
}

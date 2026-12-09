package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

const (
	TaskOwnedContextV2Symbol      = "__tetra_task_owned_context_v2"
	TaskOwnedSpawnV2Symbol        = "__tetra_task_spawn_owned_v2"
	TaskOwnedJoinV2Symbol         = "__tetra_task_join_owned_v2"
	TaskOwnedAcquireSliceV2Symbol = "__tetra_task_acquire_owned_slice_v2"
	TaskOwnedDropV2Symbol         = "__tetra_task_drop_owned_v2"
	TaskResultAbortV2Symbol       = "__tetra_task_result_abort_v2"
	TaskOwnedPublishSliceV2Symbol = "__tetra_task_owned_publish_slice_v2"
	TaskOwnedReleaseValueV2Symbol = "__tetra_task_owned_release_value_v2"
	TaskOwnedHandleV2Bytes        = 16
	TaskOwnedSliceV2Bytes         = 24
)

// TaskOwnedHandleV2 is an affine capability, not a legacy actor reference.
// Both words are required. Generation is never packed into sixteen bits.
// Native consumption clears both words only after the result claim commits.
// This layout does not by itself grant source admission or entry authority.
type TaskOwnedHandleV2 struct {
	Slot       uint64
	Generation uint64
}

func (handle TaskOwnedHandleV2) Validate() error {
	if handle.Slot == 0 || handle.Slot >= 4096 || handle.Generation == 0 {
		return fmt.Errorf("task owned result v2: invalid full-generation handle")
	}
	return nil
}

// TaskOwnedEntryABIV2 parameterizes the successor by its result descriptor.
// The predecessor TaskEntry<P,E> and the ordinary worker CallABI are separate
// identities. The entry accepts the authenticated Memory pair, then slot and
// complete generation; it publishes a token-bearing result and returns status.
type TaskOwnedEntryABIV2 struct {
	ResultType             string
	ResultDescriptorDigest string
	TransferPlanDigest     string
	EntryDigest            string
	ParamWords             int
	ResultWords            int
	EnvelopeBytes          uint32
}

func taskOwnedDigestV2(preimage string) string {
	digest := sha256.Sum256([]byte(preimage))
	return "sha256:" + hex.EncodeToString(digest[:])
}

func BuildTaskOwnedEntryABIV2(resultType string) (TaskOwnedEntryABIV2, error) {
	if resultType != "[]u8" {
		return TaskOwnedEntryABIV2{}, fmt.Errorf(
			"task owned result v2: result %q is not lowered; "+
				"the first carrier supports only owned []u8", resultType)
	}
	result := taskOwnedDigestV2("schema=tetra.task-owned-result-descriptor.v2\n" +
		"result=[]u8\nownership=owned\nphysical=pointer:u64,length:u64,allocation-token:u64\n" +
		"logical-bytes=length\nempty=refused-without-physical-allocation-proof\n")
	transfer := taskOwnedDigestV2("schema=tetra.task-owned-result-transfer.v2\n" +
		"result=" + result + "\nentries=1\nentry=token@16,pointer@0,logical@8\n" +
		"source=authenticated-task-pair\ndestination=authenticated-awaiting-pair\n" +
		"move-kind=TASK_RESULT\nflags=0\ncommit-before-caller-birth\n")
	entry := taskOwnedDigestV2("schema=tetra.task-owned-entry-abi.v2\n" +
		"target=linux-x64\nselection=explicit-memory-runtime-v2-only\n" +
		"params=domain:u64,authority:u64,slot:u64,generation:u64\nreturn=status:u32\n" +
		"worker-return-registers=rax:pointer,rdx:length,r8:token\n" +
		"acquire-return-registers=rax:pointer,rdx:length,r8:token,r9:status\n" +
		"result=" + result + "\ntransfer=" + transfer + "\n" +
		"handle=affine-slot:u64,generation:u64\nphysical-result=24\nenvelope=136\n")
	return TaskOwnedEntryABIV2{
		ResultType: resultType, ResultDescriptorDigest: result,
		TransferPlanDigest: transfer, EntryDigest: entry,
		ParamWords: 4, ResultWords: 3, EnvelopeBytes: 136,
	}, nil
}

func ValidateTaskOwnedEntryABIV2(abi TaskOwnedEntryABIV2) error {
	want, err := BuildTaskOwnedEntryABIV2(abi.ResultType)
	if err != nil {
		return err
	}
	if abi != want {
		return fmt.Errorf("task owned result v2: successor entry ABI changed")
	}
	return nil
}

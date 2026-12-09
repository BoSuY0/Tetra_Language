//go:build linux && amd64

package command

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallcapture"
	"tetra_language/tools/internal/verify/testallplan"
)

func retainOwnerCGOOriginals(report *os.Root, plan testallplan.NestedPlan, pin string,
	sink *testallcapture.Sink) error {
	state := captureState{Plan: plan.Plan, PlanSHA: pin, Nested: &plan.NestedInventory}
	family := nestedFamily(state, nestedCGOFamily)
	argv := cgoCaptureArgv(family)
	ids := make([]string, 0, len(family.Required))
	for _, child := range family.Required {
		ids = append(ids, child.ID)
	}
	matchesScope := func(inv cgoCaptureInvocation, exit *int) bool {
		return inv.captureIdentity == state.identity() && inv.Target == testallplan.FullPlatform &&
			len(inv.Environment) == 1 && inv.Environment["CGO_ENABLED"] == "1" &&
			slices.Equal(inv.Argv, argv) && exit != nil && *exit >= 0 && *exit <= 255
	}

	return sink.RecordCGOOriginals(report, func(binding, invocation, stdout []byte) (int, error) {
		var receipt struct {
			cgoOriginalReceipt
			Exit *int `json:"exit_code"`
		}
		var observed struct {
			cgoCaptureInvocation
			Exit *int `json:"exit_code"`
		}
		limits := strictjson.DefaultLimits()
		if strictjson.Decode(binding, &receipt, limits) != nil ||
			receipt.Schema != "tetra.test-all.cgo-original.v1" ||
			!matchesScope(receipt.cgoCaptureInvocation, receipt.Exit) ||
			receipt.FamilyID != family.ID || receipt.FamilyRevision != family.RevisionSHA256 ||
			!slices.Equal(receipt.CaseIDs, ids) {
			return 0, errors.New("cgo original binding differs from the pinned attempt and family")
		}
		if strictjson.Decode(invocation, &observed, limits) != nil ||
			!matchesScope(observed.cgoCaptureInvocation, observed.Exit) || *observed.Exit != *receipt.Exit {
			return 0, errors.New("cgo invocation does not agree with the original binding")
		}
		if receipt.Stdout.Path != path.Join(captureDir, "nested-artifacts", cgoOriginalStream) ||
			receipt.Stdout.Size != len(stdout) || receipt.Stdout.SHA256 != fmt.Sprintf("%x",
			sha256.Sum256(stdout)) ||
			!readCGOEvents(stdout, nil) {
			return 0, errors.New("cgo stdout is incomplete or differs from the bound original")
		}
		return *observed.Exit, nil
	})
}

//go:build linux && amd64

package testallcapture

import (
	"errors"
	"os"

	"tetra_language/tools/internal/verify/testallplan"
)

const (
	cgoFamilyID       = "merge.cgo-refusals"
	cgoBindingName    = "shadow-capture/nested-cgo-original.json"
	cgoInvocationName = "shadow-capture/nested-cgo-invocation.json"
	cgoStdoutName     = "shadow-capture/nested-artifacts/cgo-stdout.jsonl"
)

type cgoOriginals struct {
	FamilyID    string   `json:"family_id"`
	Revision    string   `json:"family_revision_sha256"`
	Target      string   `json:"target"`
	CaseIDs     []string `json:"case_ids"`
	Storage     string   `json:"storage_status"`
	GoGroupExit *int     `json:"go_group_exit_code,omitempty"`
	Binding     original `json:"binding"`
	Invocation  original `json:"invocation"`
	Stdout      original `json:"stdout"`
	StdoutSize  int      `json:"stdout_size,omitempty"`
	Gaps        []string `json:"gaps"`
}

func plannedCGOOriginals(families []testallplan.ChildFamily) *cgoOriginals {
	for _, family := range families {
		if family.ID != cgoFamilyID {
			continue
		}
		required := map[string]bool{
			"./compiler/TestAutoIslandStandaloneRunsNatively":                                   true,
			"./compiler/tests/memory/TestAutoIslandClosedSourceRouteV2Native":                   true,
			"./compiler/tests/memory/TestStandaloneStaticV2AutoClosedIslandCGO1PreWriteRefusal": true,
			"./compiler/tests/memory/TestExplicitIslandStaticRouteV2CGO1PreWriteRefusal":        true,
		}
		if family.ParentStep != "repo test script" || family.Protocol != "cgo-prewrite-refusal.v2" ||
			len(family.Environment) != 1 || family.Environment["CGO_ENABLED"] != "1" ||
			len(family.Required) != len(required) || len(family.Pending) != 0 {
			return nil
		}
		var ids []string
		for _, child := range family.Required {
			if !required[child.ID] || child.Target != testallplan.FullPlatform ||
				child.ResultMode != testallplan.ChildRejection || child.Artifact != "" {
				return nil
			}
			delete(required, child.ID)
			ids = append(ids, child.ID)
		}
		return &cgoOriginals{
			FamilyID: family.ID, Revision: family.RevisionSHA256, Target: testallplan.FullPlatform,
			CaseIDs:    ids,
			Binding:    original{Name: cgoBindingName, Missing: "cgo-bundle-unavailable"},
			Invocation: original{Name: cgoInvocationName, Missing: "cgo-bundle-unavailable"},
			Stdout:     original{Name: cgoStdoutName, Missing: "cgo-bundle-unavailable"},
			Gaps: []string{"named-cgo-terminals-not-retained", "child-numeric-exit-unavailable",
				"compiler-raw-error-unavailable", "compiler-native-process-exit-unavailable",
				"qualification-not-evaluated"},
		}
	}
	return nil
}

func (s *Sink) RecordCGOOriginals(report *os.Root, bind func(binding, invocation,
	stdout []byte) (int, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == nil {
		return os.ErrClosed
	}
	if s.final != nil {
		return ErrSealed
	}
	group := s.cgoOriginals
	if group == nil || report == nil || bind == nil {
		return errors.New("cgo original retention not selected or source unavailable")
	}
	if group.GoGroupExit != nil {
		return ErrConflict
	}
	for _, dir := range []string{"shadow-capture", "shadow-capture/nested-artifacts"} {
		if info, err := report.Lstat(dir); err != nil || !info.IsDir() {
			return errors.New("cgo capture directory unavailable")
		}
	}
	refs := [3]*original{&group.Binding, &group.Invocation, &group.Stdout}
	var inputs [3][]byte
	for i, ref := range refs {
		raw, err := readOriginal(report, ref.Name)
		if err != nil {
			return err
		}
		inputs[i] = raw
	}
	exit, err := bind(inputs[0], inputs[1], inputs[2])
	if err != nil {
		return err
	}
	if exit < 0 || exit > 255 || len(inputs[2]) == 0 {
		return errors.New("invalid cgo bundle group wait or stdout")
	}
	var stored [3]original
	for i, ref := range refs {
		stored[i] = retained(ref.Name, digest(inputs[i]))
		if err := s.install(stored[i].StoredAs, inputs[i]); err != nil {
			return err
		}
	}
	for i, ref := range refs {
		*ref = stored[i]
	}
	group.GoGroupExit, group.StdoutSize = &exit, len(inputs[2])
	return nil
}

func (s *Sink) cgoOriginalsIndex() *cgoOriginals {
	group := *s.cgoOriginals
	group.Binding = s.checkStored(group.Binding)
	group.Invocation = s.checkStored(group.Invocation)
	group.Stdout = s.checkStored(group.Stdout)
	if group.Binding.StoredAs != "" && group.Invocation.StoredAs != "" && group.Stdout.StoredAs != "" {
		group.Storage = "retained"
	} else {
		group.Storage, group.GoGroupExit = "incomplete", nil
		if group.Stdout.StoredAs == "" {
			group.StdoutSize = 0
		}
	}
	return &group
}

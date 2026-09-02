package seccompc

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestControlSealPolicyTemplateV3MatchesFrozenReference(t *testing.T) {
	wantTemplate, _ := referenceTemplate(t)
	gotTemplate, gotRaw, err := ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	wantTemplate.LinuxUAPISHA256 = gotTemplate.LinuxUAPISHA256
	wantRaw, err := MarshalCanonical(wantTemplate)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotRaw, wantRaw) {
		t.Fatal("production control-seal template differs from the frozen independent reference")
	}
	if err := ValidateTemplate(gotTemplate); err != nil {
		t.Fatal(err)
	}
	if len(gotTemplate.Callsites) != len(wantTemplate.Callsites) ||
		len(gotTemplate.Sources) != len(wantTemplate.Sources) ||
		len(gotTemplate.Rules) != len(wantTemplate.Rules) ||
		len(gotTemplate.Programs) != ProgramCount {
		t.Fatal("production control-seal template inventory drifted")
	}
}

func TestControlSealPolicyTemplateV3CompilesWithinActiveCaps(t *testing.T) {
	_, raw, err := ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compile(raw, CompileOptions{
		SchemaSHA256: sha256.Sum256([]byte("control-seal-policy-template-v3-test-schema")),
	}); err != nil {
		t.Fatalf("production control-seal template exceeds an active compiler bound: %v", err)
	}
}

func TestControlSealPolicyTemplateV3UsesExact272CallsiteCap(t *testing.T) {
	template, _, err := ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	if MaximumCallsites != 272 {
		t.Fatalf("active callsite cap = %d, want 272", MaximumCallsites)
	}
	if len(template.Callsites) != MaximumCallsites {
		t.Fatalf(
			"production callsite inventory = %d, want exact cap %d",
			len(template.Callsites),
			MaximumCallsites,
		)
	}
	overflow := *template
	overflow.Callsites = append(
		append([]Callsite(nil), template.Callsites...),
		template.Callsites[0],
	)
	if err := ValidateTemplate(&overflow); err == nil ||
		err.Error() != "callsite, source, or rule bound violated" {
		t.Fatalf("273rd callsite error = %v, want resource-bound rejection", err)
	}
}

func TestActiveC1R2InstructionCapsAreExactAndReject3073(t *testing.T) {
	for _, kindName := range []string{"C1", "R2"} {
		kind, cap, err := stageKind(kindName)
		if err != nil {
			t.Fatal(err)
		}
		if cap != 3072 {
			t.Fatalf("active %s instruction cap = %d, want 3072", kindName, cap)
		}

		const instructionCount = uint32(3073)
		totalBytes := ObjectHeaderBytes + instructionCount*8
		raw := make([]byte, totalBytes)
		copy(raw[:8], ObjectMagic[:])
		binary.LittleEndian.PutUint16(raw[8:10], ObjectABI)
		raw[10] = kind
		raw[11] = 7
		binary.LittleEndian.PutUint32(raw[12:16], ObjectHeaderBytes)
		binary.LittleEndian.PutUint32(raw[16:20], totalBytes)
		binary.LittleEndian.PutUint32(raw[20:24], instructionCount)
		binary.LittleEndian.PutUint32(raw[24:28], (instructionCount-2)/4)
		binary.LittleEndian.PutUint32(raw[32:36], ObjectHeaderBytes)
		binary.LittleEndian.PutUint32(raw[36:40], totalBytes)
		binary.LittleEndian.PutUint32(raw[40:44], 3072)
		binary.LittleEndian.PutUint32(raw[44:48], 2)
		if _, err := ParseProgramObject(raw); err == nil ||
			err.Error() != "object stage cap mismatch" {
			t.Fatalf("%s instruction 3073 error = %v, want cap rejection", kindName, err)
		}
	}
}

func TestControlSealPolicyTemplateV3C7ExceedsHistoricalC1R2LowerBound(t *testing.T) {
	template, _, err := ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	rules := make(map[string]Rule, len(template.Rules))
	for _, rule := range template.Rules {
		rules[rule.ID] = rule
	}
	var selected Program
	for _, program := range template.Programs {
		if ProgramName(program.Variant, program.Kind) == "C7_R2" {
			selected = program
			break
		}
	}
	dynamicWords := make(map[string]struct{})
	addScalar := func(scalar Scalar) {
		if scalar.Kind != "SOURCE" {
			return
		}
		source := template.Sources[sourceIndex(template.Sources, scalar.SourceID)]
		parts := 2
		if source.Fields[scalar.FieldOrdinal].Width == 32 {
			parts = 1
		}
		for part := 0; part < parts; part++ {
			dynamicWords[fmt.Sprintf(
				"SOURCE:%s:%d:%d:%d",
				scalar.SourceID,
				scalar.RowOrdinal,
				scalar.FieldOrdinal,
				part,
			)] = struct{}{}
		}
	}
	for _, member := range selected.Members {
		rule := rules[member.RuleID]
		dynamicWords["CALLSITE:"+rule.CallsiteID+":0"] = struct{}{}
		dynamicWords["CALLSITE:"+rule.CallsiteID+":1"] = struct{}{}
		for _, tuple := range rule.Tuples {
			if !containsVariant(tuple.Variants, 7) {
				continue
			}
			for _, domain := range tuple.Args {
				switch domain.Kind {
				case "EXACT":
					addScalar(domain.Value)
				case "UNSIGNED_RANGE":
					addScalar(domain.Lo)
					addScalar(domain.Hi)
				case "UNSIGNED_SET":
					for _, scalar := range domain.Values {
						addScalar(scalar)
					}
				}
			}
		}
	}
	historicalNodeCap := (2048 - 2) / 4
	if len(dynamicWords) <= historicalNodeCap {
		t.Fatalf(
			"C7 dynamic comparison lower bound = %d, want more than historical node cap %d",
			len(dynamicWords),
			historicalNodeCap,
		)
	}
	t.Logf(
		"C7 dynamic comparison lower bound = %d nodes; historical C1/R2 cap permits %d",
		len(dynamicWords),
		historicalNodeCap,
	)
}

func TestControlSealPolicyTemplateV3ExpandsEveryControllerNamedOperation(t *testing.T) {
	template, _, err := ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	postReady := []uint32{319, 319, 319, 53, 54, 55, 54, 55, 437, 437, 437, 437}
	for range 9 {
		postReady = append(postReady, 5, 72, 72)
	}
	resultClose := []uint32{17, 17}
	// Eight transferred controller sources, three retained read monitors, two
	// bootstrap endpoints, two pidfds, and one timerfd must each close and
	// receive an EBADF proof before exit_group.
	for range 16 {
		resultClose = append(resultClose, 3, 72)
	}
	resultClose = append(resultClose, 231)
	wants := map[string][]uint32{
		"C7_CHILD_LAUNCH_TUPLES": {
			53, 53,
			54, 55, 54, 55, 54, 55, 54, 55,
			435, 435, 292, 292, 322, 322, 3, 3,
		},
		"C7_TRACE_DEADLINE_TUPLES": {
			0, 0, 283, 286, 0,
		},
		"C7_POST_READY_OBJECT_TUPLES": postReady,
		"C7_STOP_CONT_REAP_TUPLES": {
			247, 247, 247, 424, 247, 247, 247, 424, 247, 424, 247,
		},
		"C7_RESULT_VERIFY_CLOSE_TUPLES": resultClose,
	}
	for sourceID, wantNumbers := range wants {
		var source Source
		foundSource := false
		for _, candidate := range template.Sources {
			if candidate.ID == sourceID {
				source = candidate
				foundSource = true
				break
			}
		}
		if !foundSource {
			t.Fatalf("controller source %s is absent", sourceID)
		}
		if got := int(source.CardinalityByVariant[7]); got != len(wantNumbers) {
			t.Fatalf("%s cardinality = %d, want %d", sourceID, got, len(wantNumbers))
		}
		seenCallsites := make(map[string]struct{}, len(wantNumbers))
		for row, wantNumber := range wantNumbers {
			matches := 0
			for _, rule := range template.Rules {
				if len(rule.Tuples) != 1 || !containsVariant(rule.Tuples[0].Variants, 7) {
					continue
				}
				gotRow, ok := exactSourceRowInArgs(rule.Tuples[0].Args, sourceID)
				if !ok || gotRow != uint16(row) {
					continue
				}
				matches++
				number, parseErr := parseHex32(rule.SyscallNR)
				if parseErr != nil || number != wantNumber {
					t.Fatalf("%s row %d syscall = %d, want %d", sourceID, row, number, wantNumber)
				}
				if _, duplicate := seenCallsites[rule.CallsiteID]; duplicate {
					t.Fatalf("%s row %d reuses callsite %s", sourceID, row, rule.CallsiteID)
				}
				seenCallsites[rule.CallsiteID] = struct{}{}
			}
			if matches != 1 {
				t.Fatalf("%s row %d maps to %d physical callsites, want one", sourceID, row, matches)
			}
		}
	}
}

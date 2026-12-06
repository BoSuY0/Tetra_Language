package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/internal/seccompc"
)

func seccompV2Literal(value uint64) seccompc.Scalar {
	return seccompc.Scalar{Kind: "LITERAL", Value: fmt.Sprintf("%016x", value)}
}

func seccompV2Exact(value uint64) seccompc.Domain {
	return seccompc.Domain{Kind: "EXACT", Value: seccompV2Literal(value)}
}

func seccompV2SourceExact(sourceID string, row, field uint16) seccompc.Domain {
	return seccompc.Domain{Kind: "EXACT", Value: seccompc.Scalar{
		Kind: "SOURCE", SourceID: sourceID, RowOrdinal: row, FieldOrdinal: field,
	}}
}

func seccompV2ArgumentFields(sourceID string) []seccompc.SourceField {
	fields := make([]seccompc.SourceField, 6)
	for argument := range fields {
		width := uint8(64)
		if argument == 0 &&
			(strings.HasPrefix(sourceID, "C5_") ||
				strings.HasPrefix(sourceID, "C6_")) {
			width = 32
		}
		fields[argument] = seccompc.SourceField{
			ID:    fmt.Sprintf("ARG%d", argument),
			Width: width,
		}
	}
	return fields
}

func seccompV2SourceArgs(
	sourceID string,
	row uint16,
	fieldCount int,
) []seccompc.Domain {
	args := make([]seccompc.Domain, 6)
	for argument := 0; argument < fieldCount; argument++ {
		args[argument] = seccompV2SourceExact(
			sourceID,
			row,
			uint16(argument),
		)
	}
	for argument := fieldCount; argument < len(args); argument++ {
		args[argument] = seccompV2Exact(0)
	}
	return args
}

func seccompV2OperationArgs(sourceID string, row uint16) []seccompc.Domain {
	sourceMask := uint8(0x3f)
	sourceFields := [6]uint16{0, 1, 2, 3, 4, 5}
	var literals [6]uint64
	switch sourceID {
	case "C5_ADOPTION_TUPLES":
		sourceMask = 0x01
		switch row {
		case 0, 3, 5, 8:
			literals[1] = 1
		case 1:
			literals[1], literals[2] = 199, 0x80000
		case 6:
			literals[1], literals[2] = 200, 0x80000
		}
	case "C5_RECEIPT_TUPLES":
		sourceMask = 0x01
		switch row {
		case 0, 3:
			sourceMask, sourceFields[1] = 0x02, 1
			literals[0], literals[2] = 199, 160
		case 1:
			literals[1], literals[2] = 1033, 15
		case 2:
			literals[1] = 1034
		case 4:
			sourceMask, sourceFields[1] = 0x02, 1
			literals[0] = 199
		case 5:
			literals[1] = 1
		case 6:
			literals[1] = 3
		}
	case "C5_PROC_OPEN_TUPLES":
		switch {
		case row < 6:
			sourceMask, literals[1] = 0x01, 1
		case row < 12:
			sourceMask, sourceFields[1], sourceFields[2] = 0x06, 1, 2
			literals[0], literals[3] = 200, 24
		default:
			sourceMask = 0x01
			switch (row - 12) % 3 {
			case 0:
				sourceMask, sourceFields[1] = 0x02, 1
				literals[0] = 200 + uint64((row-12)/3)
			case 1:
				literals[1] = 1
			case 2:
				literals[1] = 3
			}
		}
	case "C5_CLOSE_PROOF_TUPLES":
		sourceMask = 0x01
		if row%2 == 1 {
			literals[1] = 1
		}
	case "C5_SELF_STOP_TUPLES":
		sourceMask = 0x01
		if row == 2 {
			sourceMask, literals[2] = 0x03, 19
		}
	case "C5_POST_CONT_TUPLES":
		sourceMask = 0x01
		if row == 1 {
			sourceMask, sourceFields[1] = 0x02, 1
			literals[0] = 0x5005
		}
		if row == 3 {
			literals[1] = 1
		}
	case "C6_BOOTSTRAP_FD_AUDIT_TUPLES":
		sourceMask = 0x01
		if row < 6 || (row-6)%3 == 1 {
			literals[1] = 1
		} else if (row-6)%3 == 0 {
			sourceMask, sourceFields[1] = 0x02, 1
			literals[0] = []uint64{192, 193, 194, 197, 198, 199}[(row-6)/3]
		} else {
			literals[1] = 3
		}
	case "C6_PROC_ADOPTION_AUDIT_TUPLES":
		sourceMask = 0x01
		if row < 7 || (row-7)%3 == 1 {
			literals[1] = 1
		} else if (row-7)%3 == 0 {
			sourceMask, sourceFields[1] = 0x02, 1
			literals[0] = 200 + uint64((row-7)/3)
		} else {
			literals[1] = 3
		}
	case "C6_RECEIPT_READ_TUPLES":
		sourceMask, sourceFields[1], literals[0] = 0x02, 1, 192
		if row == 0 {
			literals[2] = 1
		} else {
			literals[2] = 160
		}
	case "C6_PROC_METADATA_READ_TUPLES":
		sourceMask, sourceFields[1], sourceFields[2] = 0x06, 1, 2
		literals[0] = 202 + uint64(row)
	case "C6_PROC_MEM_PREAD_TUPLES":
		lengths := []uint64{
			4096, 4096, 65536, 65536, 65536, 65536,
			65536, 65536, 65536, 65536, 4096,
		}
		offsets := []uint64{
			0x10000000, 0x10002000,
			0x20000000, 0x20010000, 0x20020000,
			0x20030000, 0x20040000, 0x20050000,
			0x20060000, 0x20070000, 0x20080000,
		}
		sourceMask, sourceFields[1] = 0x02, 1
		literals[0], literals[2], literals[3] = 201, lengths[row%11], offsets[row%11]
	case "C6_RESULT_WRITE_SEAL_TUPLES":
		fd := uint64(197 + row/5)
		switch row % 5 {
		case 0, 4:
			sourceMask, sourceFields[1], literals[0] = 0x02, 1, fd
			if row/5 == 0 {
				literals[2] = 3_178_496
			} else {
				sourceMask, sourceFields[2] = 0x06, 2
			}
		case 1:
			sourceMask, literals[1], literals[2] = 0x01, 1033, 15
		case 2:
			sourceMask, literals[1] = 0x01, 1034
		case 3:
			sourceMask, sourceFields[1], literals[0] = 0x02, 1, fd
		}
	case "C6_CLOSE_EXIT_TUPLES":
		sourceMask = 0x01
		if row < 28 && row%2 == 1 {
			literals[1] = 1
		}
	case "C7_CHILD_LAUNCH_TUPLES":
		switch {
		case row < 2:
			sourceMask = 0x08
			literals[0], literals[1] = 1, 0x80005
		case row < 10:
			if row%2 == 0 {
				sourceMask = 0x09
				literals[1], literals[2], literals[4] = 1, 16, 4
			} else {
				sourceMask = 0x19
				literals[1], literals[2] = 1, 16
			}
		case row < 12:
			sourceMask, literals[1] = 0x01, 88
		case row < 14:
			sourceMask, literals[1] = 0x01, 3
		case row < 16:
			sourceMask, literals[4] = 0x0f, 0x1000
		default:
			sourceMask = 0x01
		}
	case "C7_TRACE_DEADLINE_TUPLES":
		switch row {
		case 0, 1:
			sourceMask = 0x07
		case 2:
			sourceMask, literals[1] = 0x01, 0x80000
		case 3:
			sourceMask, literals[1] = 0x05, 1
		case 4:
			sourceMask, literals[2] = 0x03, 8
		}
	case "C7_POST_READY_OBJECT_TUPLES":
		switch {
		case row < 3:
			sourceMask, literals[1] = 0x01, 3
		case row == 3:
			sourceMask = 0x08
			literals[0], literals[1] = 1, 0x80005
		case row == 4 || row == 6:
			sourceMask = 0x09
			literals[1], literals[2], literals[4] = 1, 16, 4
		case row == 5 || row == 7:
			sourceMask = 0x19
			literals[1], literals[2] = 1, 16
		case row < 12:
			sourceMask, literals[3] = 0x07, 24
		default:
			switch (row - 12) % 3 {
			case 0:
				sourceMask = 0x03
			case 1:
				sourceMask, literals[1] = 0x01, 1
			case 2:
				sourceMask, literals[1] = 0x01, 3
			}
		}
	case "C7_STOP_CONT_REAP_TUPLES":
		switch row {
		case 0:
			sourceMask = 0x06
			literals[0], literals[3] = 3, 0x01000002
		case 1:
			sourceMask = 0x06
			literals[0], literals[3] = 3, 0x01000003
		case 2:
			sourceMask = 0x06
			literals[0], literals[3] = 3, 3
		case 3:
			sourceMask, literals[1] = 0x01, 18
		case 4:
			sourceMask = 0x06
			literals[0], literals[3] = 3, 8
		case 5, 6, 8, 10:
			sourceMask = 0x06
			literals[0], literals[3] = 3, 4
		case 7, 9:
			sourceMask, literals[1] = 0x01, 9
		}
	case "C7_RESULT_VERIFY_CLOSE_TUPLES":
		switch {
		case row == 0:
			sourceMask, literals[2] = 0x03, 3_178_496
		case row == 1:
			sourceMask = 0x07
		case row < 34:
			sourceMask = 0x01
			if row%2 == 1 {
				literals[1] = 1
			}
		case row == 34:
			sourceMask = 0x01
		}
	}
	args := make([]seccompc.Domain, 6)
	for argument := range args {
		if sourceMask&(1<<argument) != 0 {
			args[argument] = seccompV2SourceExact(
				sourceID,
				row,
				sourceFields[argument],
			)
		} else {
			args[argument] = seccompV2Exact(literals[argument])
		}
	}
	return args
}

func seccompV2RepeatSyscall(number uint32, count int) []uint32 {
	result := make([]uint32, count)
	for index := range result {
		result[index] = number
	}
	return result
}

func seccompV2RepeatPattern(pattern []uint32, count int) []uint32 {
	result := make([]uint32, 0, len(pattern)*count)
	for range count {
		result = append(result, pattern...)
	}
	return result
}

func seccompV2ControlSyscallSequence(sourceID string) []uint32 {
	postReady := []uint32{319, 319, 319, 53, 54, 55, 54, 55, 437, 437, 437, 437}
	postReady = append(postReady, seccompV2RepeatPattern([]uint32{5, 72, 72}, 9)...)
	resultClose := []uint32{17, 17}
	resultClose = append(resultClose, seccompV2RepeatPattern([]uint32{3, 72}, 16)...)
	resultClose = append(resultClose, 231)
	return map[string][]uint32{
		"C5_ADOPTION_TUPLES":            {72, 292, 3, 72, 3, 72, 292, 3, 72},
		"C5_RECEIPT_TUPLES":             {18, 72, 72, 17, 5, 72, 72},
		"C5_PROC_OPEN_TUPLES":           append(append(seccompV2RepeatSyscall(72, 6), seccompV2RepeatSyscall(437, 6)...), seccompV2RepeatPattern([]uint32{5, 72, 72}, 7)...),
		"C5_CLOSE_PROOF_TUPLES":         seccompV2RepeatPattern([]uint32{3, 72}, 8),
		"C5_SELF_STOP_TUPLES":           {39, 186, 234},
		"C5_POST_CONT_TUPLES":           {157, 158, 3, 72, 231},
		"C6_BOOTSTRAP_FD_AUDIT_TUPLES":  append(seccompV2RepeatSyscall(72, 6), seccompV2RepeatPattern([]uint32{5, 72, 72}, 6)...),
		"C6_PROC_ADOPTION_AUDIT_TUPLES": append(seccompV2RepeatSyscall(72, 7), seccompV2RepeatPattern([]uint32{5, 72, 72}, 7)...),
		"C6_RECEIPT_READ_TUPLES":        {18, 17},
		"C6_PROC_METADATA_READ_TUPLES":  seccompV2RepeatSyscall(0, 5),
		"C6_PROC_MEM_PREAD_TUPLES":      seccompV2RepeatSyscall(17, 22),
		"C6_RESULT_WRITE_SEAL_TUPLES":   seccompV2RepeatPattern([]uint32{18, 72, 72, 5, 17}, 2),
		"C6_CLOSE_EXIT_TUPLES":          append(seccompV2RepeatPattern([]uint32{3, 72}, 14), 231),
		"C7_CHILD_LAUNCH_TUPLES": {
			53, 53, 54, 55, 54, 55, 54, 55, 54, 55,
			435, 435, 292, 292, 322, 322, 3, 3,
		},
		"C7_TRACE_DEADLINE_TUPLES":      {0, 0, 283, 286, 0},
		"C7_POST_READY_OBJECT_TUPLES":   postReady,
		"C7_STOP_CONT_REAP_TUPLES":      {247, 247, 247, 424, 247, 247, 247, 424, 247, 424, 247},
		"C7_RESULT_VERIFY_CLOSE_TUPLES": resultClose,
	}[sourceID]
}

func seccompV2ConformanceTemplate(t *testing.T) (*seccompc.Template, []byte) {
	t.Helper()
	template := &seccompc.Template{
		Schema: seccompc.TemplateSchema, ABI: 3, Target: seccompc.Target,
		LinuxUAPISHA256: strings.Repeat("1", 64), Encoder: seccompc.Encoder,
		DefaultAction: seccompc.DefaultAction, Variants: []uint8{0, 1, 2, 3, 4, 5, 6, 7},
	}
	requiredSources := map[string]struct {
		role    string
		variant uint8
		count   uint16
	}{
		"C5_TERMINAL_MSG_TUPLES":             {"CANDIDATE", 5, 10},
		"C5_ADOPTION_TUPLES":                 {"CANDIDATE", 5, 9},
		"C5_RECEIPT_TUPLES":                  {"CANDIDATE", 5, 7},
		"C5_PROC_OPEN_TUPLES":                {"CANDIDATE", 5, 33},
		"C5_CLOSE_PROOF_TUPLES":              {"CANDIDATE", 5, 16},
		"C5_SELF_STOP_TUPLES":                {"CANDIDATE", 5, 3},
		"C5_POST_CONT_TUPLES":                {"CANDIDATE", 5, 5},
		"C6_TERMINAL_MSG_TUPLES":             {"WORKER", 6, 9},
		"C6_BOOTSTRAP_FD_AUDIT_TUPLES":       {"WORKER", 6, 24},
		"C6_PROC_ADOPTION_AUDIT_TUPLES":      {"WORKER", 6, 28},
		"C6_RECEIPT_READ_TUPLES":             {"WORKER", 6, 2},
		"C6_PROC_METADATA_READ_TUPLES":       {"WORKER", 6, 5},
		"C6_PROC_MEM_PREAD_TUPLES":           {"WORKER", 6, 22},
		"C6_RESULT_WRITE_SEAL_TUPLES":        {"WORKER", 6, 10},
		"C6_CLOSE_EXIT_TUPLES":               {"WORKER", 6, 29},
		"C7_CHILD_LAUNCH_TUPLES":             {"CONTROLLER", 7, 18},
		"C7_TRACE_DEADLINE_TUPLES":           {"CONTROLLER", 7, 5},
		"C7_POST_READY_OBJECT_TUPLES":        {"CONTROLLER", 7, 39},
		"C7_RECEIPT_READBACK_FSTAT_TUPLES":   {"CONTROLLER", 7, 2},
		"C7_RECEIPT_READBACK_PREAD64_TUPLES": {"CONTROLLER", 7, 1},
		"C7_RECEIPT_READBACK_FCNTL_TUPLES":   {"CONTROLLER", 7, 3},
		"C7_STOP_CONT_REAP_TUPLES":           {"CONTROLLER", 7, 11},
		"C7_RESULT_VERIFY_CLOSE_TUPLES":      {"CONTROLLER", 7, 35},
		"C7_TERMINAL_MSG_TUPLES":             {"CONTROLLER", 7, 12},
	}
	for id, spec := range requiredSources {
		cardinality := make([]uint16, 8)
		cardinality[spec.variant] = spec.count
		fields := seccompV2ArgumentFields(id)
		if strings.HasSuffix(id, "TERMINAL_MSG_TUPLES") {
			fields = []seccompc.SourceField{
				{ID: "FD", Width: 32},
				{ID: "MSGHDR", Width: 64},
				{ID: "FLAGS", Width: 32},
			}
		}
		if id == "C6_PROC_MEM_PREAD_TUPLES" {
			fields = []seccompc.SourceField{
				{ID: "FD", Width: 32},
				{ID: "BUFFER", Width: 64},
				{ID: "LENGTH", Width: 64},
				{ID: "OFFSET", Width: 64},
			}
		}
		switch id {
		case "C7_RECEIPT_READBACK_FSTAT_TUPLES":
			fields = []seccompc.SourceField{{ID: "FD", Width: 32}, {ID: "STATBUF", Width: 64}}
		case "C7_RECEIPT_READBACK_PREAD64_TUPLES":
			fields = []seccompc.SourceField{
				{ID: "FD", Width: 32},
				{ID: "BUFFER", Width: 64},
				{ID: "LENGTH", Width: 64},
				{ID: "OFFSET", Width: 64},
			}
		case "C7_RECEIPT_READBACK_FCNTL_TUPLES":
			fields = []seccompc.SourceField{
				{ID: "FD", Width: 32},
				{ID: "COMMAND", Width: 32},
				{ID: "ARG", Width: 64},
			}
		}
		template.Sources = append(template.Sources, seccompc.Source{
			ID: id, Producer: "CONTROL_SEAL", Role: spec.role,
			Fields:               fields,
			CardinalityByVariant: cardinality,
		})
	}
	sort.Slice(
		template.Sources,
		func(i, j int) bool { return template.Sources[i].ID < template.Sources[j].ID },
	)

	addRule := func(id, role string, variant uint8, number uint32, args []seccompc.Domain, symbol string) {
		if args == nil {
			args = []seccompc.Domain{
				seccompV2Exact(0), seccompV2Exact(0), seccompV2Exact(0),
				seccompV2Exact(0), seccompV2Exact(0), seccompV2Exact(0),
			}
		}
		template.Callsites = append(template.Callsites, seccompc.Callsite{
			ID: id, Role: role, Symbol: symbol, Section: ".text",
			SyscallNR: fmt.Sprintf("%08x", number), SyscallOffset: "00000010",
			ExpectedOpcode: "0f05", PostIPDelta: 2,
		})
		template.Rules = append(template.Rules, seccompc.Rule{
			ID: id, Role: role, SyscallNR: fmt.Sprintf("%08x", number), CallsiteID: id,
			Tuples: []seccompc.Tuple{{
				ID: id + "_T", Variants: []uint8{variant}, Args: args,
			}},
			Relations: []seccompc.Relation{},
		})
	}
	addSourceRule := func(
		id string,
		number uint32,
		sourceID string,
		rows []uint16,
		fieldCount uint16,
		symbol string,
	) {
		template.Callsites = append(template.Callsites, seccompc.Callsite{
			ID: id, Role: "CONTROLLER", Symbol: symbol, Section: ".text",
			SyscallNR: fmt.Sprintf("%08x", number), SyscallOffset: "00000010",
			ExpectedOpcode: "0f05", PostIPDelta: 2,
		})
		tuples := make([]seccompc.Tuple, len(rows))
		for index, row := range rows {
			args := seccompV2SourceArgs(sourceID, row, int(fieldCount))
			tuples[index] = seccompc.Tuple{
				ID:       fmt.Sprintf("%s_%02d", sourceID, row),
				Variants: []uint8{7},
				Args:     args,
			}
		}
		template.Rules = append(template.Rules, seccompc.Rule{
			ID: id, Role: "CONTROLLER", SyscallNR: fmt.Sprintf("%08x", number),
			CallsiteID: id, Tuples: tuples, Relations: []seccompc.Relation{},
		})
	}
	for variant := uint8(1); variant <= 4; variant++ {
		role := fmt.Sprintf("ROLE%d", variant)
		args := []seccompc.Domain{
			seccompV2Exact(uint64(variant)),
			seccompV2Exact(0),
			seccompV2Exact(0),
			seccompV2Exact(0),
			seccompV2Exact(0),
			seccompV2Exact(0),
		}
		if variant == 2 {
			args[0] = seccompc.Domain{Kind: "UNSIGNED_SET", Values: []seccompc.Scalar{
				seccompV2Literal(0x0000000100000002), seccompV2Literal(0x0000000300000004),
			}}
		}
		addRule(
			fmt.Sprintf("C%d_BASE_A", variant),
			role,
			variant,
			0,
			args,
			fmt.Sprintf("tetra_c%d_base_a", variant),
		)
		addRule(
			fmt.Sprintf("C%d_BASE_B", variant),
			role,
			variant,
			0,
			nil,
			fmt.Sprintf("tetra_c%d_base_b", variant),
		)
	}
	messageRoles := map[uint8]string{5: "CANDIDATE", 6: "WORKER", 7: "CONTROLLER"}
	messageNumbers := map[uint8][]uint32{
		5: {46, 47, 47, 46, 47, 46, 47, 46, 46, 47},
		6: {47, 46, 47, 47, 47, 46, 47, 46, 47},
		7: {47, 46, 46, 47, 46, 47, 46, 46, 47, 46, 47, 46},
	}
	for variant := uint8(5); variant <= 7; variant++ {
		for index, number := range messageNumbers[variant] {
			id := fmt.Sprintf("C%dM%02d", variant, index)
			sourceID := fmt.Sprintf("C%d_TERMINAL_MSG_TUPLES", variant)
			args := []seccompc.Domain{
				seccompV2SourceExact(
					sourceID,
					uint16(index),
					0,
				), seccompV2SourceExact(sourceID, uint16(index), 1),
				seccompV2SourceExact(
					sourceID,
					uint16(index),
					2,
				), seccompV2Exact(0), seccompV2Exact(0), seccompV2Exact(0),
			}
			addRule(
				id,
				messageRoles[variant],
				variant,
				number,
				args,
				strings.ToLower(fmt.Sprintf("tetra_c%d_%s_v1", variant, id)),
			)
		}
		addRule(
			fmt.Sprintf("C%d_BASE_EXTRA", variant),
			messageRoles[variant],
			variant,
			231,
			nil,
			fmt.Sprintf("tetra_c%d_base_extra", variant),
		)
	}
	for _, source := range template.Sources {
		variant := uint8(0)
		for index, count := range source.CardinalityByVariant {
			if count != 0 {
				variant = uint8(index)
			}
		}
		if variant < 5 || strings.HasSuffix(source.ID, "TERMINAL_MSG_TUPLES") {
			continue
		}
		if variant == 5 || source.ID == "C6_PROC_MEM_PREAD_TUPLES" {
			numbers := seccompV2ControlSyscallSequence(source.ID)
			if len(numbers) != int(source.CardinalityByVariant[variant]) {
				t.Fatalf("missing syscall sequence for %s", source.ID)
			}
			for row := uint16(0); row < source.CardinalityByVariant[variant]; row++ {
				id := fmt.Sprintf("%s_%02d", source.ID, row)
				args := seccompV2OperationArgs(source.ID, row)
				if source.ID == "C6_PROC_MEM_PREAD_TUPLES" {
					id = fmt.Sprintf("C6_PREAD_%02d", row)
				}
				addRule(id, source.Role, variant, numbers[row], args, strings.ToLower("tetra_"+id))
			}
			continue
		}
		if variant == 6 {
			numbers := seccompV2ControlSyscallSequence(source.ID)
			if len(numbers) != int(source.CardinalityByVariant[variant]) {
				t.Fatalf("missing syscall sequence for %s", source.ID)
			}
			rowsByNumber := make(map[uint32][]uint16)
			for row, number := range numbers {
				rowsByNumber[number] = append(rowsByNumber[number], uint16(row))
			}
			orderedNumbers := make([]uint32, 0, len(rowsByNumber))
			for number := range rowsByNumber {
				orderedNumbers = append(orderedNumbers, number)
			}
			sort.Slice(
				orderedNumbers,
				func(i, j int) bool { return orderedNumbers[i] < orderedNumbers[j] },
			)
			for _, number := range orderedNumbers {
				id := fmt.Sprintf("%s_N%03d", source.ID, number)
				template.Callsites = append(template.Callsites, seccompc.Callsite{
					ID: id, Role: source.Role, Symbol: strings.ToLower("tetra_" + id), Section: ".text",
					SyscallNR: fmt.Sprintf(
						"%08x",
						number,
					), SyscallOffset: "00000010", ExpectedOpcode: "0f05", PostIPDelta: 2,
				})
				tuples := make([]seccompc.Tuple, 0, len(rowsByNumber[number]))
				for _, row := range rowsByNumber[number] {
					tuples = append(tuples, seccompc.Tuple{
						ID: fmt.Sprintf("%s_%02d", source.ID, row), Variants: []uint8{variant},
						Args: seccompV2OperationArgs(source.ID, row),
					})
				}
				template.Rules = append(template.Rules, seccompc.Rule{
					ID: id, Role: source.Role, SyscallNR: fmt.Sprintf("%08x", number), CallsiteID: id,
					Tuples: tuples, Relations: []seccompc.Relation{},
				})
			}
			continue
		}
		if variant == 7 {
			switch source.ID {
			case "C7_RECEIPT_READBACK_FSTAT_TUPLES":
				addSourceRule(
					"C7_RECEIPT_READBACK_BEFORE_FSTAT",
					5,
					source.ID,
					[]uint16{0},
					2,
					"tetra_c7_receipt_readback_before_fstat",
				)
				addSourceRule(
					"C7_RECEIPT_READBACK_AFTER_FSTAT",
					5,
					source.ID,
					[]uint16{1},
					2,
					"tetra_c7_receipt_readback_after_fstat",
				)
				continue
			case "C7_RECEIPT_READBACK_PREAD64_TUPLES":
				addSourceRule(
					"C7_RECEIPT_READBACK_PREAD64",
					17,
					source.ID,
					[]uint16{0},
					4,
					"tetra_c7_receipt_readback_pread64",
				)
				continue
			case "C7_RECEIPT_READBACK_FCNTL_TUPLES":
				addSourceRule(
					"C7_RECEIPT_READBACK_GET_SEALS",
					72,
					source.ID,
					[]uint16{0, 1, 2},
					3,
					"tetra_c7_receipt_readback_get_seals",
				)
				continue
			}
		}
		numbers := seccompV2ControlSyscallSequence(source.ID)
		if len(numbers) != int(source.CardinalityByVariant[variant]) {
			t.Fatalf("missing syscall sequence for %s", source.ID)
		}
		for row := uint16(0); row < source.CardinalityByVariant[variant]; row++ {
			id := fmt.Sprintf("%s_%02d", source.ID, row)
			addRule(
				id,
				source.Role,
				variant,
				numbers[row],
				seccompV2OperationArgs(source.ID, row),
				strings.ToLower("tetra_"+id),
			)
		}
	}
	for index := 0; index < 8; index++ {
		id := fmt.Sprintf("HOST_CLONE_%02d", index)
		args := []seccompc.Domain{
			seccompV2Exact(uint64(index)),
			seccompV2Exact(0),
			seccompV2Exact(0),
			seccompV2Exact(0),
			seccompV2Exact(0),
			seccompV2Exact(0),
		}
		addRule(id, "HOST", 0, 435, args, strings.ToLower("tetra_"+id))
	}
	addRule("HOST_BASE", "HOST", 0, 60, nil, "tetra_host_base")
	sort.Slice(
		template.Callsites,
		func(i, j int) bool { return template.Callsites[i].ID < template.Callsites[j].ID },
	)
	sort.Slice(
		template.Rules,
		func(i, j int) bool { return template.Rules[i].ID < template.Rules[j].ID },
	)

	ruleIDs := func(prefix string) []string {
		var ids []string
		for _, rule := range template.Rules {
			if strings.HasPrefix(rule.ID, prefix) {
				ids = append(ids, rule.ID)
			}
		}
		return ids
	}
	members := func(ids []string, action string) []seccompc.ProgramMember {
		result := make([]seccompc.ProgramMember, len(ids))
		for index, id := range ids {
			result[index] = seccompc.ProgramMember{RuleID: id, Action: action}
		}
		sort.Slice(result, func(i, j int) bool { return result[i].RuleID < result[j].RuleID })
		return result
	}
	for variant := uint8(1); variant <= 4; variant++ {
		base := []string{fmt.Sprintf("C%d_BASE_A", variant), fmt.Sprintf("C%d_BASE_B", variant)}
		child := []string{fmt.Sprintf("C%d_BASE_A", variant)}
		template.Programs = append(
			template.Programs,
			seccompc.Program{
				Variant: variant,
				Kind:    "B0",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(base, "ALLOW"),
			},
			seccompc.Program{
				Variant: variant,
				Kind:    "C1",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(child, "ALLOW"),
			},
			seccompc.Program{
				Variant: variant,
				Kind:    "W2",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(child, "ALLOW"),
			},
			seccompc.Program{
				Variant: variant,
				Kind:    "R2",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(child, "ALLOW"),
			},
		)
	}
	for variant := uint8(5); variant <= 7; variant++ {
		role := messageRoles[variant]
		selectedRules := make([]string, 0)
		for _, rule := range template.Rules {
			if rule.Role == role && rule.ID != fmt.Sprintf("C%d_BASE_EXTRA", variant) {
				selectedRules = append(selectedRules, rule.ID)
			}
		}
		sort.Strings(selectedRules)
		b0 := append(
			append([]string(nil), selectedRules...),
			fmt.Sprintf("C%d_BASE_EXTRA", variant),
		)
		w2, r2 := selectedRules, selectedRules
		w2Profile, r2Profile := "NORMAL_TWO_TERMINAL", "NORMAL_TWO_TERMINAL"
		if variant == 5 || variant == 7 {
			w2, w2Profile = nil, "UNUSED_KILL_ONLY"
		} else {
			r2, r2Profile = nil, "UNUSED_KILL_ONLY"
		}
		template.Programs = append(
			template.Programs,
			seccompc.Program{
				Variant: variant,
				Kind:    "B0",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(b0, "ALLOW"),
			},
			seccompc.Program{
				Variant: variant,
				Kind:    "C1",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(selectedRules, "ALLOW"),
			},
			seccompc.Program{
				Variant: variant,
				Kind:    "W2",
				Profile: w2Profile,
				Members: members(w2, "ALLOW"),
			},
			seccompc.Program{
				Variant: variant,
				Kind:    "R2",
				Profile: r2Profile,
				Members: members(r2, "ALLOW"),
			},
		)
	}
	hostIDs := append(ruleIDs("HOST_CLONE_"), "HOST_BASE")
	hostAllow := members(hostIDs, "ALLOW")
	h3 := make([]seccompc.ProgramMember, 0, len(hostIDs))
	for _, id := range hostIDs {
		action := "ALLOW"
		if strings.HasPrefix(id, "HOST_CLONE_") {
			action = "DENY_EPERM"
		}
		h3 = append(h3, seccompc.ProgramMember{RuleID: id, Action: action})
	}
	sort.Slice(h3, func(i, j int) bool { return h3[i].RuleID < h3[j].RuleID })
	for _, kind := range []string{"H0", "H1", "H2"} {
		template.Programs = append(
			template.Programs,
			seccompc.Program{
				Variant: 0,
				Kind:    kind,
				Profile: "NORMAL_TWO_TERMINAL",
				Members: hostAllow,
			},
		)
	}
	template.Programs = append(
		template.Programs,
		seccompc.Program{Variant: 0, Kind: "H3", Profile: "HOST_H3_THREE_TERMINAL", Members: h3},
	)
	raw, err := seccompc.MarshalCanonical(template)
	if err != nil {
		t.Fatal(err)
	}
	return template, raw
}

func seccompV2Bundle(t *testing.T) (*seccompc.Template, []byte, *seccompc.Bundle) {
	t.Helper()
	root := repoRoot(t)
	schema, err := os.ReadFile(
		filepath.Join(root, "docs/contracts/release/seccomp-policy-template.v3.schema.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	template, raw := seccompV2ConformanceTemplate(t)
	bundle, err := seccompc.Compile(
		raw,
		seccompc.CompileOptions{SchemaSHA256: sha256.Sum256(schema)},
	)
	if err != nil {
		t.Fatal(err)
	}
	return template, raw, bundle
}

func TestSeccompPolicyCompilerV2(t *testing.T) {
	t.Parallel()
	const sampleRecords = 4096
	root := repoRoot(t)
	template, templateRaw, bundle := seccompV2Bundle(t)
	temporary := t.TempDir()
	templatePath := filepath.Join(temporary, "template.json")
	objectDirectory := filepath.Join(temporary, "objects")
	resolvedDirectory := filepath.Join(temporary, "resolved")
	if err := os.WriteFile(templatePath, templateRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(objectDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(resolvedDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, artifact := range bundle.Programs {
		if err := os.WriteFile(filepath.Join(objectDirectory, artifact.Name+".tscbpf2"), artifact.Object, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for variant := uint8(0); variant <= 7; variant++ {
		policy, _, err := seccompc.BuildSyntheticResolvedPolicy(template, bundle, variant)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := seccompc.MarshalCanonical(policy)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(resolvedDirectory, fmt.Sprintf("variant-%d.json", variant)), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command(
		"python3", "scripts/release/v1_0/verify-seccomp-program-v2.py",
		"--object-dir", objectDirectory,
		"--resolved", resolvedDirectory,
		"--template", templatePath,
		"--structural", "--semantic", "--differential-records", strconv.Itoa(sampleRecords),
	)
	command.Dir = root
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "PYTHONHASHSEED=0", "LC_ALL=C", "LANG=C"}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("independent oracle: %v\n%s", err, output)
	}
	var result struct {
		Status                     string `json:"status"`
		MaterializedProgramCount   int    `json:"materialized_program_count"`
		ProjectedRowsPerProgram    int    `json:"exhaustive_projected_rows_per_program"`
		DifferentialRowsPerProgram int    `json:"differential_records_per_program"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("decode oracle output: %v\n%s", err, output)
	}
	if result.Status != "PASS" || result.MaterializedProgramCount != 32 ||
		result.ProjectedRowsPerProgram != 65_536 || result.DifferentialRowsPerProgram != sampleRecords {
		t.Fatalf("oracle result mismatch: %+v", result)
	}

	compiler := filepath.Join(temporary, "compile-seccomp-policy")
	command = exec.Command(
		"go", "build", "-buildvcs=false", "-o", compiler, "./tools/cmd/compile-seccomp-policy",
	)
	command.Dir = root
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build compiler CLI: %v\n%s", err, output)
	}

	cliObjects := filepath.Join(temporary, "cli-objects")
	cliReceipt := filepath.Join(temporary, "cli-receipt.json")
	command = exec.Command(
		compiler, "compile",
		"--template", templatePath, "--object-dir", cliObjects, "--receipt", cliReceipt,
	)
	command.Dir = root
	command.Env = os.Environ()
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compiler CLI: %v\n%s", err, output)
	}
	entries, err := os.ReadDir(cliObjects)
	if err != nil || len(entries) != seccompc.ProgramCount {
		t.Fatalf("CLI object inventory = %d, %v", len(entries), err)
	}
	receipt, err := os.ReadFile(cliReceipt)
	if err != nil || !bytes.Contains(receipt, []byte(`"status":"COMPILED"`)) ||
		!bytes.Contains(receipt, []byte(`"evidence_mode":"SYMBOLIC_COMPILE_ONLY"`)) ||
		!bytes.Contains(
			receipt,
			[]byte(
				`"residual_nonclaims":["NO_FINAL_ELF_RESOLUTION","NO_WRAPPER_CFG_OR_RTM_PROOF","NO_TERMINAL_POINTED_CONTENT_PROOF","NO_KERNEL_INSTALLATION","NO_PRODUCT_IMAGE_CLAIM"]`,
			),
		) {
		t.Fatalf("CLI receipt lacks exact nonclaim: %v %s", err, receipt)
	}
	finalReceipt := filepath.Join(temporary, "forbidden-final.json")
	command = exec.Command(
		"python3", "scripts/release/v1_0/verify-seccomp-program-v2.py",
		"--compiler-receipt", cliReceipt,
		"--candidate", filepath.Join(resolvedDirectory, "variant-5.json"),
		"--worker", filepath.Join(resolvedDirectory, "variant-6.json"),
		"--controller", filepath.Join(resolvedDirectory, "variant-7.json"),
		"--output", finalReceipt,
	)
	command.Dir = root
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"PYTHONHASHSEED=0",
		"PYTHONDONTWRITEBYTECODE=1",
		"LC_ALL=C",
		"LANG=C",
	}
	if output, err := command.CombinedOutput(); err == nil {
		t.Fatalf("symbolic compiler receipt produced a final PASS: %s", output)
	}
	if _, err := os.Lstat(finalReceipt); !os.IsNotExist(err) {
		t.Fatalf("rejected symbolic final left output: %v", err)
	}
	oracle := "scripts/release/v1_0/verify-seccomp-program-v2.py"
	t.Run("sample-cannot-authorize-verified-receipt", func(t *testing.T) {
		// Replay the real sampled result to test the CLI's campaign-size check.
		// A successful sample must not produce an authoritative receipt.
		bounded := filepath.Join(temporary, "bounded-oracle.py")
		source := "print(" + strconv.Quote(string(bytes.TrimSpace(output))) + ")\n"
		if err := os.WriteFile(bounded, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
		outDir := filepath.Join(temporary, "rejected-verification")
		output, err := runSeccompVerifyCLI(compiler, root, templatePath, bounded, outDir)
		if err == nil || !bytes.Contains(output, []byte("lacks a complete bounded campaign")) {
			t.Fatalf("expected incomplete campaign refusal: %v\n%s", err, output)
		}
		if _, err := os.Lstat(outDir); !os.IsNotExist(err) {
			t.Fatalf("incomplete campaign left verification output: %v", err)
		}
	})
	if os.Getenv("TETRA_EXHAUSTIVE_SECCOMP_ORACLE") != "1" {
		return
	}
	t.Run("exhaustive", func(t *testing.T) {
		verifyOutput := filepath.Join(temporary, "verify-output")
		output, err := runSeccompVerifyCLI(compiler, root, templatePath, oracle, verifyOutput)
		if err != nil {
			t.Fatalf("compiler full verification: %v\n%s", err, output)
		}
		assertSeccompExhaustiveReceipt(t, root, temporary, verifyOutput)
	})
}

func runSeccompVerifyCLI(compiler, root, template, oracle, outDir string) ([]byte, error) {
	command := exec.Command(
		compiler, "verify", "--template", template, "--variants", "0,1,2,3,4,5,6,7",
		"--oracle", oracle, "--out", outDir,
	)
	command.Dir = root
	return command.CombinedOutput()
}

func assertSeccompExhaustiveReceipt(t *testing.T, root, temporary, verifyOutput string) {
	t.Helper()
	verificationReceipt, err := os.ReadFile(filepath.Join(verifyOutput, "verify-receipt.json"))
	if err != nil || !bytes.Contains(verificationReceipt, []byte(`"status":"SYMBOLIC_PASS"`)) ||
		!bytes.Contains(
			verificationReceipt,
			[]byte(`"differential_records_per_program":1048576`),
		) ||
		!bytes.Contains(
			verificationReceipt,
			[]byte(`"evidence_mode":"SYNTHETIC_RESOLUTION_NO_KERNEL"`),
		) {
		t.Fatalf("CLI verification receipt mismatch: %v %s", err, verificationReceipt)
	}
	assertSeccompProductionReceiptBounds(t, root, temporary, verificationReceipt)
}

func assertSeccompProductionReceiptBounds(t *testing.T, root, temporary string, symbolic []byte) {
	t.Helper()
	var receipt map[string]any
	if err := json.Unmarshal(symbolic, &receipt); err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("a", 64)
	receipt["status"] = "PASS"
	receipt["evidence_mode"] = "REAL_PINNED_KERNEL"
	receipt["git_tree_state"] = "CLEAN"
	receipt["residual_nonclaims"] = []string{"NO_PRODUCT_IMAGE_CLAIM"}
	resolved := receipt["resolved_policy_sha256"].([]any)
	receipt["resolved_policy_sha256"] = append([]any(nil), resolved[:3]...)
	programs := receipt["programs"].([]any)
	byName := make(map[string]map[string]any, len(programs))
	for _, value := range programs {
		row := value.(map[string]any)
		byName[row["name"].(string)] = row
	}
	receipt["installed_program_sha256"] = []string{
		byName["C5_R2"]["final_program_sha256"].(string),
		byName["C6_W2"]["final_program_sha256"].(string),
		byName["C7_R2"]["final_program_sha256"].(string),
	}
	for _, field := range []string{
		"callsite_manifest_sha256", "final_elf_set_sha256", "kernel_receipt_sha256",
		"negative_campaign_sha256",
	} {
		receipt[field] = digest
	}
	receipt["kernel_installation_count"] = 32
	validPath := filepath.Join(temporary, "production-receipt-shape.json")
	validRaw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(validPath, validRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	mutation := make(map[string]any, len(receipt))
	for key, value := range receipt {
		mutation[key] = value
	}
	mutatedPrograms := make([]any, len(programs))
	for index, value := range programs {
		original := value.(map[string]any)
		row := make(map[string]any, len(original))
		for key, field := range original {
			row[key] = field
		}
		mutatedPrograms[index] = row
	}
	first := mutatedPrograms[0].(map[string]any)
	first["relocation_count"] = (int(first["instruction_count"].(float64))-int(first["terminal_count"].(float64)))/4 + 1
	mutation["programs"] = mutatedPrograms
	mutatedPath := filepath.Join(temporary, "production-receipt-relocation-overflow.json")
	mutatedRaw, err := json.Marshal(mutation)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mutatedPath, mutatedRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(
		"python3", "-c",
		`import json,runpy,sys
m=runpy.run_path(sys.argv[1])
m["validate_production_receipt"](json.load(open(sys.argv[2],encoding="utf-8")))
try: m["validate_production_receipt"](json.load(open(sys.argv[3],encoding="utf-8")))
except m["ContractError"]: pass
else: raise SystemExit("relocation overflow passed")`,
		"scripts/release/v1_0/verify-seccomp-program-v2.py", validPath, mutatedPath,
	)
	command.Dir = root
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONHASHSEED=0",
		"LC_ALL=C",
		"LANG=C",
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("production receipt bound replay: %v\n%s", err, output)
	}
}

func TestSeccompProgramMutationV2(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	_, _, bundle := seccompV2Bundle(t)
	for _, artifact := range bundle.Programs {
		mutation := append([]byte(nil), artifact.Object...)
		mutation[240] = 1
		if _, err := seccompc.ParseProgramObject(mutation); err == nil {
			t.Fatalf("%s reserved-header mutation passed", artifact.Name)
		}
		mutation = append([]byte(nil), artifact.Object...)
		mutation[256] ^= 0xff
		if _, err := seccompc.ParseProgramObject(mutation); err == nil {
			t.Fatalf("%s opcode/table mutation passed", artifact.Name)
		}
	}
	if len(bundle.Programs) != 32 {
		t.Fatalf("mutation corpus bound %d objects, want 32", len(bundle.Programs))
	}
	for _, test := range []struct {
		name string
		cap  uint32
	}{{"C6_W2", 1024}, {"C5_R2", 1536}} {
		var original []byte
		for _, artifact := range bundle.Programs {
			if artifact.Name == test.name {
				original = artifact.Object
			}
		}
		mutation := append([]byte(nil), original...)
		binary.LittleEndian.PutUint32(mutation[40:44], test.cap)
		if _, err := seccompc.ParseProgramObject(mutation); err == nil {
			t.Fatalf("%s accepted superseded cap %d", test.name, test.cap)
		}
		path := filepath.Join(t.TempDir(), test.name+".tscbpf2")
		if err := os.WriteFile(path, mutation, 0o600); err != nil {
			t.Fatal(err)
		}
		command := exec.Command(
			"python3", "-c",
			`import pathlib,runpy,sys
m=runpy.run_path(sys.argv[1]); raw=pathlib.Path(sys.argv[3]).read_bytes()
try: m["parse_object"](sys.argv[2],raw)
except m["ContractError"]: pass
else: raise SystemExit("superseded cap passed")`,
			"scripts/release/v1_0/verify-seccomp-program-v2.py", test.name, path,
		)
		command.Dir = root
		command.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"PYTHONDONTWRITEBYTECODE=1",
			"PYTHONHASHSEED=0",
			"LC_ALL=C",
			"LANG=C",
		}
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf(
				"independent oracle accepted %s superseded cap: %v\n%s",
				test.name,
				err,
				output,
			)
		}
	}
	fixtureRoot := filepath.Join(repoRoot(t), "tools/scriptstest/release_v10/testdata/seccomp-v2")
	for _, name := range []string{"duplicate-key.json", "floating-number.json", "trailing-lf.json"} {
		raw, err := os.ReadFile(filepath.Join(fixtureRoot, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := seccompc.ParseTemplate(raw); err == nil {
			t.Fatalf("negative fixture %s passed", name)
		}
	}
}

func TestSeccompPolicyCompilerV2ContractSchemasClosedDraft202012(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	template, templateRaw, bundle := seccompV2Bundle(t)
	policy, _, err := seccompc.BuildSyntheticResolvedPolicy(template, bundle, 5)
	if err != nil {
		t.Fatal(err)
	}
	resolvedRaw, err := seccompc.MarshalCanonical(policy)
	if err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("a", 64)
	manifest := map[string]any{
		"schema": "tetra.control-seal.seccomp-callsite-manifest.v1", "abi": 1,
		"target": "linux-x64", "compiler_projection_sha256": digest,
		"roles": []any{
			seccompSchemaRole("candidate", 5, "C5_R2", 10, digest),
			seccompSchemaRole("worker", 6, "C6_W2", 9, digest),
			seccompSchemaRole("controller", 7, "C7_R2", 12, digest),
		},
	}
	final := map[string]any{
		"schema": "tetra.control-seal.seccomp-final.v1", "abi": 1,
		"compiler_projection_sha256": digest, "compiler_receipt_sha256": digest,
		"policy_template_sha256": digest, "callsite_manifest_sha256": digest,
		"final_elf_set_sha256": digest, "candidate_resolved_policy_sha256": digest,
		"worker_resolved_policy_sha256": digest, "controller_resolved_policy_sha256": digest,
		"selected_programs":         []string{"C5_R2", "C6_W2", "C7_R2"},
		"installed_program_sha256":  []string{digest, digest, digest},
		"independent_oracle_sha256": digest, "kernel_receipt_sha256": digest,
		"negative_campaign_sha256": digest, "status": "PASS",
	}
	temporary := t.TempDir()
	instances := []struct {
		schema string
		name   string
		value  any
	}{
		{
			"docs/contracts/release/seccomp-policy-template.v3.schema.json",
			"template.json",
			json.RawMessage(templateRaw),
		},
		{
			"docs/contracts/release/seccomp-resolved-policy.v3.schema.json",
			"resolved.json",
			json.RawMessage(resolvedRaw),
		},
		{
			"docs/contracts/release/control-seal-seccomp-callsite-manifest.v2.schema.json",
			"manifest.json",
			manifest,
		},
		{"docs/contracts/release/control-seal-seccomp-final.v1.schema.json", "final.json", final},
	}
	arguments := []string{
		"-c",
		`import json,runpy,sys
m=runpy.run_path(sys.argv[1])
pairs=list(zip(sys.argv[2::2],sys.argv[3::2],strict=True))
schemas={path:json.load(open(path,encoding="utf-8")) for path,_ in pairs}
store=m["ClosedSchemaStore"](schemas)
store.verify_documents()
for schema_path,instance_path in pairs:
 schema=schemas[schema_path]
 store.validate(schema["$id"],schema,json.load(open(instance_path,encoding="utf-8")),instance_path)
bad=json.load(open(pairs[0][1],encoding="utf-8")); bad["extra"]=1
try: store.validate(schemas[pairs[0][0]]["$id"],schemas[pairs[0][0]],bad,"negative")
except m["ValidationError"]: pass
else: raise SystemExit("closed schema accepted an extra root member")`,
		"scripts/release/v1_0/validate-v1-roadmap.py",
	}
	for _, instance := range instances {
		path := filepath.Join(temporary, instance.name)
		raw, err := json.Marshal(instance.value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		arguments = append(arguments, instance.schema, path)
	}
	command := exec.Command("python3", arguments...)
	command.Dir = root
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONHASHSEED=0",
		"LC_ALL=C",
		"LANG=C",
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("closed Draft 2020-12 schema validation: %v\n%s", err, output)
	}
}

func seccompSchemaRole(
	role string,
	variant int,
	selected string,
	messages int,
	digest string,
) map[string]any {
	prefix := fmt.Sprintf("C%d", variant)
	return map[string]any{
		"role": role, "variant": variant, "selected_program": selected,
		"elf_owner": map[string]any{
			"path": "/workspace/" + role, "sha256": digest,
			"load_bias": "0000000000000000", "elf_set_sha256": digest,
		},
		"callsites": []any{map[string]any{
			"id": prefix + "M00", "symbol": "tetra_" + strings.ToLower(prefix) + "_m00_v1",
			"section": ".text", "syscall_offset": "00000010",
		}},
		"sources": []any{map[string]any{
			"id": prefix + "_TERMINAL_MSG_TUPLES", "rows": []any{[]string{"0000000000000000"}},
		}},
		"message_tuple_count": messages, "non_message_plan": []string{prefix + "_PLAN"},
		"forbidden_alias_operations": []string{"DUP"},
	}
}

func TestSeccompPolicyCompilerV2IndependentOracleHasNoGoOrExternalRuntimeDependency(t *testing.T) {
	root := repoRoot(t)
	command := exec.Command(
		"python3", "-c",
		`import ast,pathlib,sys
p=pathlib.Path(sys.argv[1]); source=p.read_text(encoding="utf-8"); tree=ast.parse(source)
allowed={"__future__","argparse","hashlib","json","os","pathlib","stat","struct","sys","tempfile","typing"}
imports=set()
for node in ast.walk(tree):
 if isinstance(node,ast.Import): imports.update(alias.name.split(".")[0] for alias in node.names)
 elif isinstance(node,ast.ImportFrom): imports.add((node.module or "").split(".")[0])
 elif isinstance(node,ast.Call) and isinstance(node.func,ast.Name) and node.func.id in {"exec","eval","compile","__import__"}: raise SystemExit("dynamic execution")
 elif isinstance(node,ast.Call) and isinstance(node.func,ast.Attribute) and isinstance(node.func.value,ast.Name) and node.func.value.id=="os" and (node.func.attr in {"system","popen"} or node.func.attr.startswith(("spawn","exec"))): raise SystemExit("external process execution")
if imports-allowed: raise SystemExit("non-stdlib import: "+repr(sorted(imports-allowed)))
for marker in (".go","tools/internal/seccompc","go run"):
 if marker in source: raise SystemExit("Go-derived oracle marker: "+marker)`,
		"scripts/release/v1_0/verify-seccomp-program-v2.py",
	)
	command.Dir = root
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONHASHSEED=0",
		"LC_ALL=C",
		"LANG=C",
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("independent oracle source closure: %v\n%s", err, output)
	}
}

func TestSeccompPolicyCompilerV2IndependentOracleControlSourceClosure(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	template, _ := seccompV2ConformanceTemplate(t)
	relationOnly := *template
	relationOnly.Rules = append([]seccompc.Rule(nil), template.Rules...)
	for index := range relationOnly.Rules {
		if relationOnly.Rules[index].ID != "C7_CHILD_LAUNCH_TUPLES_00" {
			continue
		}
		rule := relationOnly.Rules[index]
		rule.Tuples = append([]seccompc.Tuple(nil), rule.Tuples...)
		tuple := rule.Tuples[0]
		tuple.Args = append([]seccompc.Domain(nil), tuple.Args...)
		source := tuple.Args[3].Value
		tuple.Args[3] = seccompV2Exact(0)
		rule.Tuples[0] = tuple
		rule.Relations = []seccompc.Relation{{
			Kind: "PTR_PLUS_LEN_WITHIN", PtrArg: 0, LenArg: 1,
			Base: source, Length: seccompV2Literal(4096),
		}}
		relationOnly.Rules[index] = rule
	}
	relationRaw, err := seccompc.MarshalCanonical(&relationOnly)
	if err != nil {
		t.Fatal(err)
	}
	relationPath := filepath.Join(t.TempDir(), "relation-only.json")
	if err := os.WriteFile(relationPath, relationRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := runSeccompOracleTemplateLoad(root, relationPath); err == nil {
		t.Fatalf("independent oracle accepted relation-only control source: %s", output)
	}

	forbidden := *template
	forbidden.Rules = append([]seccompc.Rule(nil), template.Rules...)
	forbidden.Callsites = append([]seccompc.Callsite(nil), template.Callsites...)
	for index := range forbidden.Rules {
		if forbidden.Rules[index].ID == "C6_BOOTSTRAP_FD_AUDIT_TUPLES_N072" {
			forbidden.Rules[index].SyscallNR = "000001b5"
		}
	}
	for index := range forbidden.Callsites {
		if forbidden.Callsites[index].ID == "C6_BOOTSTRAP_FD_AUDIT_TUPLES_N072" {
			forbidden.Callsites[index].SyscallNR = "000001b5"
		}
	}
	forbiddenRaw, err := seccompc.MarshalCanonical(&forbidden)
	if err != nil {
		t.Fatal(err)
	}
	forbiddenPath := filepath.Join(t.TempDir(), "worker-openat2.json")
	if err := os.WriteFile(forbiddenPath, forbiddenRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := runSeccompOracleTemplateLoad(root, forbiddenPath); err == nil {
		t.Fatalf("independent oracle accepted a worker path-open syscall: %s", output)
	}

	wrongSequence := *template
	wrongSequence.Rules = append([]seccompc.Rule(nil), template.Rules...)
	wrongSequence.Callsites = append([]seccompc.Callsite(nil), template.Callsites...)
	for index := range wrongSequence.Rules {
		if wrongSequence.Rules[index].ID == "C5_ADOPTION_TUPLES_00" {
			wrongSequence.Rules[index].SyscallNR = "00000003"
		}
	}
	for index := range wrongSequence.Callsites {
		if wrongSequence.Callsites[index].ID == "C5_ADOPTION_TUPLES_00" {
			wrongSequence.Callsites[index].SyscallNR = "00000003"
		}
	}
	wrongSequenceRaw, err := seccompc.MarshalCanonical(&wrongSequence)
	if err != nil {
		t.Fatal(err)
	}
	wrongSequencePath := filepath.Join(t.TempDir(), "candidate-wrong-sequence.json")
	if err := os.WriteFile(wrongSequencePath, wrongSequenceRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := runSeccompOracleTemplateLoad(root, wrongSequencePath); err == nil {
		t.Fatalf("independent oracle accepted an allowed-but-wrong candidate syscall: %s", output)
	}

	reusedCallsite := *template
	reusedCallsite.Rules = append([]seccompc.Rule(nil), template.Rules...)
	for index := range reusedCallsite.Rules {
		if reusedCallsite.Rules[index].ID == "C5_ADOPTION_TUPLES_03" {
			reusedCallsite.Rules[index].CallsiteID = "C5_ADOPTION_TUPLES_00"
		}
	}
	reusedCallsite.Callsites = make([]seccompc.Callsite, 0, len(template.Callsites)-1)
	for _, callsite := range template.Callsites {
		if callsite.ID != "C5_ADOPTION_TUPLES_03" {
			reusedCallsite.Callsites = append(reusedCallsite.Callsites, callsite)
		}
	}
	reusedCallsiteRaw, err := seccompc.MarshalCanonical(&reusedCallsite)
	if err != nil {
		t.Fatal(err)
	}
	reusedCallsitePath := filepath.Join(t.TempDir(), "candidate-reused-callsite.json")
	if err := os.WriteFile(reusedCallsitePath, reusedCallsiteRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := runSeccompOracleTemplateLoad(root, reusedCallsitePath); err == nil {
		t.Fatalf("independent oracle accepted candidate callsite reuse: %s", output)
	}

	wrongCardinality := *template
	wrongCardinality.Sources = append([]seccompc.Source(nil), template.Sources...)
	for index := range wrongCardinality.Sources {
		if wrongCardinality.Sources[index].ID != "C7_CHILD_LAUNCH_TUPLES" {
			continue
		}
		source := wrongCardinality.Sources[index]
		source.CardinalityByVariant = append([]uint16(nil), source.CardinalityByVariant...)
		source.CardinalityByVariant[7] = 2
		wrongCardinality.Sources[index] = source
	}
	keepChildLaunchRule := func(id string) bool {
		if !strings.HasPrefix(id, "C7_CHILD_LAUNCH_TUPLES_") {
			return true
		}
		return id == "C7_CHILD_LAUNCH_TUPLES_00" ||
			id == "C7_CHILD_LAUNCH_TUPLES_01"
	}
	wrongCardinality.Rules = make([]seccompc.Rule, 0, len(template.Rules)-16)
	for _, rule := range template.Rules {
		if keepChildLaunchRule(rule.ID) {
			wrongCardinality.Rules = append(wrongCardinality.Rules, rule)
		}
	}
	wrongCardinality.Callsites = make([]seccompc.Callsite, 0, len(template.Callsites)-16)
	for _, callsite := range template.Callsites {
		if keepChildLaunchRule(callsite.ID) {
			wrongCardinality.Callsites = append(wrongCardinality.Callsites, callsite)
		}
	}
	wrongCardinality.Programs = append([]seccompc.Program(nil), template.Programs...)
	for index := range wrongCardinality.Programs {
		program := wrongCardinality.Programs[index]
		program.Members = make([]seccompc.ProgramMember, 0, len(program.Members))
		for _, member := range wrongCardinality.Programs[index].Members {
			if keepChildLaunchRule(member.RuleID) {
				program.Members = append(program.Members, member)
			}
		}
		wrongCardinality.Programs[index] = program
	}
	wrongCardinalityRaw, err := seccompc.MarshalCanonical(&wrongCardinality)
	if err != nil {
		t.Fatal(err)
	}
	wrongCardinalityPath := filepath.Join(t.TempDir(), "c7-count-two.json")
	if err := os.WriteFile(wrongCardinalityPath, wrongCardinalityRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := runSeccompOracleTemplateLoad(root, wrongCardinalityPath); err == nil {
		t.Fatalf("independent oracle accepted C7 cardinality two: %s", output)
	}
}

func runSeccompOracleTemplateLoad(root, templatePath string) ([]byte, error) {
	command := exec.Command(
		"python3",
		"-c",
		"import runpy,sys; m=runpy.run_path(sys.argv[1]); m['load_template'](m['Path'](sys.argv[2]))",
		"scripts/release/v1_0/verify-seccomp-program-v2.py",
		templatePath,
	)
	command.Dir = root
	command.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONHASHSEED=0",
		"LC_ALL=C",
		"LANG=C",
	}
	return command.CombinedOutput()
}

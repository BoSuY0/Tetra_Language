package seccompc

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
	"testing"
)

func literal(value uint64) Scalar {
	return Scalar{Kind: "LITERAL", Value: fmt.Sprintf("%016x", value)}
}

func exact(value uint64) Domain {
	return Domain{Kind: "EXACT", Value: literal(value)}
}

func sourceExact(sourceID string, row, field uint16) Domain {
	return Domain{Kind: "EXACT", Value: Scalar{
		Kind: "SOURCE", SourceID: sourceID, RowOrdinal: row, FieldOrdinal: field,
	}}
}

func referenceArgumentFields(sourceID string) []SourceField {
	fields := make([]SourceField, 6)
	for argument := range fields {
		width := uint8(64)
		if argument == 0 &&
			(strings.HasPrefix(sourceID, "C5_") ||
				strings.HasPrefix(sourceID, "C6_")) {
			width = 32
		}
		fields[argument] = SourceField{
			ID:    fmt.Sprintf("ARG%d", argument),
			Width: width,
		}
	}
	return fields
}

func referenceSourceArgs(sourceID string, row uint16, fieldCount int) []Domain {
	args := make([]Domain, 6)
	for argument := 0; argument < fieldCount; argument++ {
		args[argument] = sourceExact(sourceID, row, uint16(argument))
	}
	for argument := fieldCount; argument < len(args); argument++ {
		args[argument] = exact(0)
	}
	return args
}

func referenceOperationArgs(sourceID string, row uint16) []Domain {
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
	args := make([]Domain, 6)
	for argument := range args {
		if sourceMask&(1<<argument) != 0 {
			args[argument] = sourceExact(sourceID, row, sourceFields[argument])
		} else {
			args[argument] = exact(literals[argument])
		}
	}
	return args
}

func repeatSyscall(number uint32, count int) []uint32 {
	result := make([]uint32, count)
	for index := range result {
		result[index] = number
	}
	return result
}

func repeatPattern(pattern []uint32, count int) []uint32 {
	result := make([]uint32, 0, len(pattern)*count)
	for range count {
		result = append(result, pattern...)
	}
	return result
}

func referenceControlSyscallSequence(sourceID string) []uint32 {
	postReady := []uint32{319, 319, 319, 53, 54, 55, 54, 55, 437, 437, 437, 437}
	postReady = append(postReady, repeatPattern([]uint32{5, 72, 72}, 9)...)
	resultClose := []uint32{17, 17}
	resultClose = append(resultClose, repeatPattern([]uint32{3, 72}, 16)...)
	resultClose = append(resultClose, 231)
	return map[string][]uint32{
		"C5_ADOPTION_TUPLES":            {72, 292, 3, 72, 3, 72, 292, 3, 72},
		"C5_RECEIPT_TUPLES":             {18, 72, 72, 17, 5, 72, 72},
		"C5_PROC_OPEN_TUPLES":           append(append(repeatSyscall(72, 6), repeatSyscall(437, 6)...), repeatPattern([]uint32{5, 72, 72}, 7)...),
		"C5_CLOSE_PROOF_TUPLES":         repeatPattern([]uint32{3, 72}, 8),
		"C5_SELF_STOP_TUPLES":           {39, 186, 234},
		"C5_POST_CONT_TUPLES":           {157, 158, 3, 72, 231},
		"C6_BOOTSTRAP_FD_AUDIT_TUPLES":  append(repeatSyscall(72, 6), repeatPattern([]uint32{5, 72, 72}, 6)...),
		"C6_PROC_ADOPTION_AUDIT_TUPLES": append(repeatSyscall(72, 7), repeatPattern([]uint32{5, 72, 72}, 7)...),
		"C6_RECEIPT_READ_TUPLES":        {18, 17},
		"C6_PROC_METADATA_READ_TUPLES":  repeatSyscall(0, 5),
		"C6_PROC_MEM_PREAD_TUPLES":      repeatSyscall(17, 22),
		"C6_RESULT_WRITE_SEAL_TUPLES":   repeatPattern([]uint32{18, 72, 72, 5, 17}, 2),
		"C6_CLOSE_EXIT_TUPLES":          append(repeatPattern([]uint32{3, 72}, 14), 231),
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

func referenceTemplate(t *testing.T) (*Template, []byte) {
	t.Helper()
	template := &Template{
		Schema: TemplateSchema, ABI: 3, Target: Target,
		LinuxUAPISHA256: strings.Repeat("1", 64), Encoder: Encoder,
		DefaultAction: DefaultAction, Variants: []uint8{0, 1, 2, 3, 4, 5, 6, 7},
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
		fields := referenceArgumentFields(id)
		if strings.HasSuffix(id, "TERMINAL_MSG_TUPLES") {
			fields = []SourceField{
				{ID: "FD", Width: 32},
				{ID: "MSGHDR", Width: 64},
				{ID: "FLAGS", Width: 32},
			}
		}
		if id == "C6_PROC_MEM_PREAD_TUPLES" {
			fields = []SourceField{
				{ID: "FD", Width: 32},
				{ID: "BUFFER", Width: 64},
				{ID: "LENGTH", Width: 64},
				{ID: "OFFSET", Width: 64},
			}
		}
		switch id {
		case "C7_RECEIPT_READBACK_FSTAT_TUPLES":
			fields = []SourceField{{ID: "FD", Width: 32}, {ID: "STATBUF", Width: 64}}
		case "C7_RECEIPT_READBACK_PREAD64_TUPLES":
			fields = []SourceField{
				{ID: "FD", Width: 32},
				{ID: "BUFFER", Width: 64},
				{ID: "LENGTH", Width: 64},
				{ID: "OFFSET", Width: 64},
			}
		case "C7_RECEIPT_READBACK_FCNTL_TUPLES":
			fields = []SourceField{
				{ID: "FD", Width: 32},
				{ID: "COMMAND", Width: 32},
				{ID: "ARG", Width: 64},
			}
		}
		template.Sources = append(template.Sources, Source{
			ID: id, Producer: "CONTROL_SEAL", Role: spec.role,
			Fields:               fields,
			CardinalityByVariant: cardinality,
		})
	}
	sort.Slice(
		template.Sources,
		func(i, j int) bool { return template.Sources[i].ID < template.Sources[j].ID },
	)

	addRule := func(id, role string, variant uint8, nr uint32, args []Domain, symbol string) {
		if args == nil {
			args = []Domain{exact(0), exact(0), exact(0), exact(0), exact(0), exact(0)}
		}
		template.Callsites = append(template.Callsites, Callsite{
			ID: id, Role: role, Symbol: symbol, Section: ".text",
			SyscallNR: fmt.Sprintf("%08x", nr), SyscallOffset: "00000010",
			ExpectedOpcode: "0f05", PostIPDelta: 2,
		})
		template.Rules = append(template.Rules, Rule{
			ID: id, Role: role, SyscallNR: fmt.Sprintf("%08x", nr), CallsiteID: id,
			Tuples:    []Tuple{{ID: id + "_T", Variants: []uint8{variant}, Args: args}},
			Relations: []Relation{},
		})
	}
	addSourceRule := func(
		id string,
		nr uint32,
		sourceID string,
		rows []uint16,
		fieldCount uint16,
		symbol string,
	) {
		template.Callsites = append(template.Callsites, Callsite{
			ID: id, Role: "CONTROLLER", Symbol: symbol, Section: ".text",
			SyscallNR: fmt.Sprintf("%08x", nr), SyscallOffset: "00000010",
			ExpectedOpcode: "0f05", PostIPDelta: 2,
		})
		tuples := make([]Tuple, len(rows))
		for index, row := range rows {
			args := referenceSourceArgs(sourceID, row, int(fieldCount))
			tuples[index] = Tuple{
				ID:       fmt.Sprintf("%s_%02d", sourceID, row),
				Variants: []uint8{7},
				Args:     args,
			}
		}
		template.Rules = append(template.Rules, Rule{
			ID: id, Role: "CONTROLLER", SyscallNR: fmt.Sprintf("%08x", nr),
			CallsiteID: id, Tuples: tuples, Relations: []Relation{},
		})
	}

	for variant := uint8(1); variant <= 4; variant++ {
		role := fmt.Sprintf("ROLE%d", variant)
		args := []Domain{exact(uint64(variant)), exact(0), exact(0), exact(0), exact(0), exact(0)}
		if variant == 2 {
			args[0] = Domain{
				Kind:   "UNSIGNED_SET",
				Values: []Scalar{literal(0x0000000100000002), literal(0x0000000300000004)},
			}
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

	messageCounts := map[uint8]int{5: 10, 6: 9, 7: 12}
	messageRoles := map[uint8]string{5: "CANDIDATE", 6: "WORKER", 7: "CONTROLLER"}
	messageNumbers := map[uint8][]uint32{
		5: {46, 47, 47, 46, 47, 46, 47, 46, 46, 47},
		6: {47, 46, 47, 47, 47, 46, 47, 46, 47},
		7: {47, 46, 46, 47, 46, 47, 46, 46, 47, 46, 47, 46},
	}
	for variant := uint8(5); variant <= 7; variant++ {
		prefix := fmt.Sprintf("C%dM", variant)
		for index := 0; index < messageCounts[variant]; index++ {
			id := fmt.Sprintf("%s%02d", prefix, index)
			nr := messageNumbers[variant][index]
			sourceID := fmt.Sprintf("C%d_TERMINAL_MSG_TUPLES", variant)
			args := []Domain{
				sourceExact(sourceID, uint16(index), 0), sourceExact(sourceID, uint16(index), 1),
				sourceExact(sourceID, uint16(index), 2), exact(0), exact(0), exact(0),
			}
			addRule(
				id,
				messageRoles[variant],
				variant,
				nr,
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
			numbers := referenceControlSyscallSequence(source.ID)
			if len(numbers) != int(source.CardinalityByVariant[variant]) {
				t.Fatalf("missing syscall sequence for %s", source.ID)
			}
			for row := uint16(0); row < source.CardinalityByVariant[variant]; row++ {
				id := fmt.Sprintf("%s_%02d", source.ID, row)
				args := referenceOperationArgs(source.ID, row)
				if source.ID == "C6_PROC_MEM_PREAD_TUPLES" {
					id = fmt.Sprintf("C6_PREAD_%02d", row)
				}
				addRule(id, source.Role, variant, numbers[row], args, strings.ToLower("tetra_"+id))
			}
			continue
		}
		if variant == 6 {
			numbers := referenceControlSyscallSequence(source.ID)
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
				template.Callsites = append(template.Callsites, Callsite{
					ID: id, Role: source.Role, Symbol: strings.ToLower("tetra_" + id), Section: ".text",
					SyscallNR: fmt.Sprintf(
						"%08x",
						number,
					), SyscallOffset: "00000010", ExpectedOpcode: "0f05", PostIPDelta: 2,
				})
				tuples := make([]Tuple, 0, len(rowsByNumber[number]))
				for _, row := range rowsByNumber[number] {
					tuples = append(tuples, Tuple{
						ID: fmt.Sprintf("%s_%02d", source.ID, row), Variants: []uint8{variant},
						Args: referenceOperationArgs(source.ID, row),
					})
				}
				template.Rules = append(template.Rules, Rule{
					ID: id, Role: source.Role, SyscallNR: fmt.Sprintf("%08x", number), CallsiteID: id,
					Tuples: tuples, Relations: []Relation{},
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
		numbers := referenceControlSyscallSequence(source.ID)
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
				referenceOperationArgs(source.ID, row),
				strings.ToLower("tetra_"+id),
			)
		}
	}

	for index := 0; index < 8; index++ {
		id := fmt.Sprintf("HOST_CLONE_%02d", index)
		args := []Domain{exact(uint64(index)), exact(0), exact(0), exact(0), exact(0), exact(0)}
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
		ids := make([]string, 0)
		for _, rule := range template.Rules {
			if strings.HasPrefix(rule.ID, prefix) {
				ids = append(ids, rule.ID)
			}
		}
		return ids
	}
	members := func(ids []string, action string) []ProgramMember {
		result := make([]ProgramMember, len(ids))
		for index, id := range ids {
			result[index] = ProgramMember{RuleID: id, Action: action}
		}
		sort.Slice(result, func(i, j int) bool { return result[i].RuleID < result[j].RuleID })
		return result
	}
	for variant := uint8(1); variant <= 4; variant++ {
		base := []string{fmt.Sprintf("C%d_BASE_A", variant), fmt.Sprintf("C%d_BASE_B", variant)}
		child := []string{fmt.Sprintf("C%d_BASE_A", variant)}
		template.Programs = append(
			template.Programs,
			Program{
				Variant: variant,
				Kind:    "B0",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(base, "ALLOW"),
			},
			Program{
				Variant: variant,
				Kind:    "C1",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(child, "ALLOW"),
			},
			Program{
				Variant: variant,
				Kind:    "W2",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(child, "ALLOW"),
			},
			Program{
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
			Program{
				Variant: variant,
				Kind:    "B0",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(b0, "ALLOW"),
			},
			Program{
				Variant: variant,
				Kind:    "C1",
				Profile: "NORMAL_TWO_TERMINAL",
				Members: members(selectedRules, "ALLOW"),
			},
			Program{
				Variant: variant,
				Kind:    "W2",
				Profile: w2Profile,
				Members: members(w2, "ALLOW"),
			},
			Program{
				Variant: variant,
				Kind:    "R2",
				Profile: r2Profile,
				Members: members(r2, "ALLOW"),
			},
		)
	}
	hostIDs := append(ruleIDs("HOST_CLONE_"), "HOST_BASE")
	hostAllow := members(hostIDs, "ALLOW")
	h3 := make([]ProgramMember, 0, len(hostIDs))
	for _, id := range hostIDs {
		action := "ALLOW"
		if strings.HasPrefix(id, "HOST_CLONE_") {
			action = "DENY_EPERM"
		}
		h3 = append(h3, ProgramMember{RuleID: id, Action: action})
	}
	sort.Slice(h3, func(i, j int) bool { return h3[i].RuleID < h3[j].RuleID })
	for _, kind := range []string{"H0", "H1", "H2"} {
		template.Programs = append(
			template.Programs,
			Program{Variant: 0, Kind: kind, Profile: "NORMAL_TWO_TERMINAL", Members: hostAllow},
		)
	}
	template.Programs = append(
		template.Programs,
		Program{Variant: 0, Kind: "H3", Profile: "HOST_H3_THREE_TERMINAL", Members: h3},
	)

	raw, err := MarshalCanonical(template)
	if err != nil {
		t.Fatal(err)
	}
	return template, raw
}

func referenceResolution(template *Template) ResolutionValues {
	values := ResolutionValues{
		Callsites: make([]uint64, len(template.Callsites)),
		Sources:   make([][][]uint64, len(template.Sources)),
	}
	for index := range values.Callsites {
		values.Callsites[index] = 0x0000000100000002 + uint64(index)*0x100
	}
	for sourceIndex, source := range template.Sources {
		maximum := uint16(0)
		for _, count := range source.CardinalityByVariant {
			if count > maximum {
				maximum = count
			}
		}
		values.Sources[sourceIndex] = make([][]uint64, maximum)
		for row := range values.Sources[sourceIndex] {
			values.Sources[sourceIndex][row] = make([]uint64, len(source.Fields))
			for field := range source.Fields {
				values.Sources[sourceIndex][row][field] = uint64(
					sourceIndex+1,
				)<<48 | uint64(
					row,
				)<<16 | uint64(
					field,
				)
			}
		}
	}
	return values
}

func testCompileOptions() CompileOptions {
	return CompileOptions{SchemaSHA256: sha256.Sum256([]byte("test-schema"))}
}

func TestCanonicalTemplateAndClosedShape(t *testing.T) {
	_, raw := referenceTemplate(t)
	parsed, canonical, err := ParseTemplate(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Schema != TemplateSchema || !bytes.Equal(raw, canonical) ||
		bytes.HasSuffix(raw, []byte{'\n'}) {
		t.Fatal("canonical template identity mismatch")
	}
	mutations := [][]byte{
		append(append([]byte(nil), raw...), '\n'),
		bytes.Replace(raw, []byte(`"abi":3`), []byte(`"abi":3.0`), 1),
		bytes.Replace(raw, []byte(`"abi":3`), []byte(`"abi":3,"abi":3`), 1),
		bytes.Replace(raw, []byte(`"abi":3`), []byte(`"abi":3,"extra":1`), 1),
	}
	for index, mutation := range mutations {
		if _, _, err := ParseTemplate(mutation); err == nil {
			t.Fatalf("noncanonical/extra mutation %d passed", index)
		}
	}
}

func TestCallsiteManifestCanonicalClosedShape(t *testing.T) {
	digest := strings.Repeat("a", 64)
	manifest := &CallsiteManifest{
		Schema: "tetra.control-seal.seccomp-callsite-manifest.v1", ABI: 1, Target: Target,
		CompilerProjectionSHA256: digest,
		Roles: []ManifestRole{
			{
				Role: "candidate", Variant: 5, SelectedProgram: "C5_R2",
				ELFOwner: ManifestELFOwner{
					Path:         "/workspace/candidate",
					SHA256:       digest,
					LoadBias:     "0000000000000000",
					ELFSetSHA256: digest,
				},
				Callsites: []ManifestCallsite{
					{
						ID:            "C5M00",
						Symbol:        "tetra_c5_c5m00_v1",
						Section:       ".text",
						SyscallOffset: "00000010",
					},
				},
				Sources: []ResolvedSource{
					{ID: "C5_TERMINAL_MSG_TUPLES", Rows: [][]string{{"0000000000000000"}}},
				},
				MessageTupleCount: 10,
				NonMessagePlan: []string{
					"C5_ADOPTION_TUPLES",
					"C5_RECEIPT_TUPLES",
					"C5_PROC_OPEN_TUPLES",
					"C5_CLOSE_PROOF_TUPLES",
					"C5_SELF_STOP_TUPLES",
					"C5_POST_CONT_TUPLES",
				},
				ForbiddenAliasOperations: []string{"DUP"},
			},
			{
				Role: "worker", Variant: 6, SelectedProgram: "C6_W2",
				ELFOwner: ManifestELFOwner{
					Path:         "/workspace/worker",
					SHA256:       digest,
					LoadBias:     "0000000000000000",
					ELFSetSHA256: digest,
				},
				Callsites: []ManifestCallsite{
					{
						ID:            "C6M00",
						Symbol:        "tetra_c6_c6m00_v1",
						Section:       ".text",
						SyscallOffset: "00000010",
					},
				},
				Sources: []ResolvedSource{
					{ID: "C6_TERMINAL_MSG_TUPLES", Rows: [][]string{{"0000000000000000"}}},
				},
				MessageTupleCount: 9,
				NonMessagePlan: []string{
					"C6_BOOTSTRAP_FD_AUDIT_TUPLES",
					"C6_PROC_ADOPTION_AUDIT_TUPLES",
					"C6_RECEIPT_READ_TUPLES",
					"C6_PROC_METADATA_READ_TUPLES",
					"C6_PROC_MEM_PREAD_TUPLES",
					"C6_RESULT_WRITE_SEAL_TUPLES",
					"C6_CLOSE_EXIT_TUPLES",
				},
				ForbiddenAliasOperations: []string{"PATH_OPEN"},
			},
			{
				Role: "controller", Variant: 7, SelectedProgram: "C7_R2",
				ELFOwner: ManifestELFOwner{
					Path:         "/workspace/controller",
					SHA256:       digest,
					LoadBias:     "0000000000000000",
					ELFSetSHA256: digest,
				},
				Callsites: []ManifestCallsite{
					{
						ID:            "C7M00",
						Symbol:        "tetra_c7_c7m00_v1",
						Section:       ".text",
						SyscallOffset: "00000010",
					},
				},
				Sources: []ResolvedSource{
					{ID: "C7_TERMINAL_MSG_TUPLES", Rows: [][]string{{"0000000000000000"}}},
				},
				MessageTupleCount: 12,
				NonMessagePlan: []string{
					"C7_CHILD_LAUNCH_TUPLES",
					"C7_TRACE_DEADLINE_TUPLES",
					"C7_POST_READY_OBJECT_TUPLES",
					"C7_RECEIPT_READBACK_FSTAT_TUPLES",
					"C7_RECEIPT_READBACK_PREAD64_TUPLES",
					"C7_RECEIPT_READBACK_FCNTL_TUPLES",
					"C7_STOP_CONT_REAP_TUPLES",
					"C7_RESULT_VERIFY_CLOSE_TUPLES",
				},
				ForbiddenAliasOperations: []string{"TARGET_MEMORY_WRITE"},
			},
		},
	}
	raw, err := MarshalCanonical(manifest)
	if err != nil {
		t.Fatal(err)
	}
	parsed, canonical, err := ParseCallsiteManifest(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Roles[2].SelectedProgram != "C7_R2" || !bytes.Equal(raw, canonical) {
		t.Fatal("callsite manifest identity mismatch")
	}
	duplicate := bytes.Replace(raw, []byte(`"abi":1`), []byte(`"abi":1,"abi":1`), 1)
	if _, _, err := ParseCallsiteManifest(duplicate); err == nil {
		t.Fatal("duplicate manifest key passed")
	}
}

func TestCompileDeterministicInventoryAndObjectABI(t *testing.T) {
	_, raw := referenceTemplate(t)
	if _, err := Compile(raw, CompileOptions{}); err == nil {
		t.Fatal("zero schema digest compatibility fallback passed")
	}
	first, err := Compile(raw, testCompileOptions())
	if err != nil {
		t.Fatal(err)
	}
	second, err := Compile(raw, testCompileOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Programs) != ProgramCount || len(second.Programs) != ProgramCount {
		t.Fatal("compiler did not emit exactly 32 programs")
	}
	for index := range first.Programs {
		left, right := first.Programs[index], second.Programs[index]
		if left.Name != right.Name || !bytes.Equal(left.Object, right.Object) {
			t.Fatalf("program %d is not byte deterministic", index)
		}
		object, err := ParseProgramObject(left.Object)
		if err != nil {
			t.Fatalf("%s: %v", left.Name, err)
		}
		wantTerminals := uint32(2)
		if left.Name == "H3" {
			wantTerminals = 3
		}
		if left.Name == "C5_W2" || left.Name == "C6_R2" || left.Name == "C7_W2" {
			wantTerminals = 1
		}
		if object.Header.TerminalCount != wantTerminals || len(left.Object) > int(ObjectByteLimit) {
			t.Fatalf("%s terminal/object bound mismatch", left.Name)
		}
		if (strings.HasSuffix(left.Name, "_C1") || strings.HasSuffix(left.Name, "_R2")) &&
			object.Header.StageInstructionCap != 3072 {
			t.Fatalf("%s did not bind the active C1/R2 cap", left.Name)
		}
		if left.Name == "C5_R2" && object.Header.InstructionCount <= 1536 {
			t.Fatalf(
				"C5_R2 no longer reproduces the superseded-cap RED: %d",
				object.Header.InstructionCount,
			)
		}
	}
	if first.ProjectionSHA256 != second.ProjectionSHA256 {
		t.Fatal("compiler projection is not deterministic")
	}
	for _, test := range []struct {
		name string
		cap  uint32
	}{{"C6_W2", 1024}, {"C5_R2", 1536}, {"C7_C1", 2048}, {"C7_R2", 2048}} {
		for _, artifact := range first.Programs {
			if artifact.Name != test.name {
				continue
			}
			oldCap := append([]byte(nil), artifact.Object...)
			binary.LittleEndian.PutUint32(oldCap[40:44], test.cap)
			if _, err := ParseProgramObject(oldCap); err == nil {
				t.Fatalf("%s accepted superseded cap %d", test.name, test.cap)
			}
		}
	}
}

func TestResolvedPolicyRequiresExactRoleLocalInputs(t *testing.T) {
	template, raw := referenceTemplate(t)
	bundle, err := Compile(raw, testCompileOptions())
	if err != nil {
		t.Fatal(err)
	}
	policy, _, err := BuildSyntheticResolvedPolicy(template, bundle, 5)
	if err != nil {
		t.Fatal(err)
	}
	missingCallsite := *policy
	missingCallsite.Callsites = append([]ResolvedCallsite(nil), policy.Callsites[1:]...)
	if err := ValidateResolvedPolicy(&missingCallsite, template, bundle); err == nil {
		t.Fatal("resolved policy with a missing callsite passed")
	}
	missingSource := *policy
	missingSource.Sources = append([]ResolvedSource(nil), policy.Sources[1:]...)
	if err := ValidateResolvedPolicy(&missingSource, template, bundle); err == nil {
		t.Fatal("resolved policy with a missing source passed")
	}
	duplicatePostIP := *policy
	duplicatePostIP.Callsites = append([]ResolvedCallsite(nil), policy.Callsites...)
	duplicatePostIP.Callsites[1].PostIP = duplicatePostIP.Callsites[0].PostIP
	if err := ValidateResolvedPolicy(&duplicatePostIP, template, bundle); err == nil {
		t.Fatal("resolved policy with a reused post-IP passed")
	}
	messageSubstitution := *policy
	messageSubstitution.Sources = cloneTestResolvedSources(policy.Sources)
	for index := range messageSubstitution.Sources {
		if messageSubstitution.Sources[index].ID == "C5_TERMINAL_MSG_TUPLES" {
			messageSubstitution.Sources[index].Rows[0][1] = "0000000080050911"
		}
	}
	if err := ValidateResolvedPolicy(&messageSubstitution, template, bundle); err == nil {
		t.Fatal("resolved policy with a substituted terminal msghdr passed")
	}
	worker, _, err := BuildSyntheticResolvedPolicy(template, bundle, 6)
	if err != nil {
		t.Fatal(err)
	}
	overlappingPread := *worker
	overlappingPread.Sources = cloneTestResolvedSources(worker.Sources)
	for index := range overlappingPread.Sources {
		if overlappingPread.Sources[index].ID == "C6_PROC_MEM_PREAD_TUPLES" {
			overlappingPread.Sources[index].Rows[1][1] = overlappingPread.Sources[index].Rows[0][1]
		}
	}
	if err := ValidateResolvedPolicy(&overlappingPread, template, bundle); err == nil {
		t.Fatal("resolved policy with overlapping worker pread buffers passed")
	}
}

func cloneTestResolvedSources(sources []ResolvedSource) []ResolvedSource {
	cloned := make([]ResolvedSource, len(sources))
	for index, source := range sources {
		cloned[index] = ResolvedSource{ID: source.ID, Rows: make([][]string, len(source.Rows))}
		for row := range source.Rows {
			cloned[index].Rows[row] = append([]string(nil), source.Rows[row]...)
		}
	}
	return cloned
}

func TestCrossRoleSourceReferenceRejects(t *testing.T) {
	template, _ := referenceTemplate(t)
	bad := *template
	bad.Sources = append([]Source(nil), template.Sources...)
	cardinality := make([]uint16, 8)
	cardinality[5] = 1
	bad.Sources = append(bad.Sources, Source{
		ID: "CROSS_ROLE_SOURCE", Producer: "CONTROL_SEAL", Role: "WORKER",
		Fields: []SourceField{{ID: "VALUE", Width: 64}}, CardinalityByVariant: cardinality,
	})
	bad.Rules = append([]Rule(nil), template.Rules...)
	for index := range bad.Rules {
		if bad.Rules[index].ID != "C5M00" {
			continue
		}
		bad.Rules[index].Tuples = append([]Tuple(nil), bad.Rules[index].Tuples...)
		bad.Rules[index].Tuples[0].Args = append([]Domain(nil), bad.Rules[index].Tuples[0].Args...)
		bad.Rules[index].Tuples[0].Args[0] = Domain{Kind: "EXACT", Value: Scalar{
			Kind: "SOURCE", SourceID: "CROSS_ROLE_SOURCE", RowOrdinal: 0, FieldOrdinal: 0,
		}}
	}
	if err := ValidateTemplate(&bad); err == nil {
		t.Fatal("cross-role source reference passed")
	}
}

func TestRelocationRowsRequireCanonicalInstructionOrder(t *testing.T) {
	_, raw := referenceTemplate(t)
	bundle, err := Compile(raw, testCompileOptions())
	if err != nil {
		t.Fatal(err)
	}
	object, err := ParseProgramObject(bundle.Programs[0].Object)
	if err != nil {
		t.Fatal(err)
	}
	if object.Header.RelocationCount < 2 {
		t.Fatal("reference object lacks two relocations")
	}
	mutation := append([]byte(nil), object.Bytes...)
	offset := int(object.Header.RelocationOffset)
	first := append([]byte(nil), mutation[offset:offset+32]...)
	copy(mutation[offset:offset+32], mutation[offset+32:offset+64])
	copy(mutation[offset+32:offset+64], first)
	relocationSHA := sha256.Sum256(mutation[offset:])
	copy(mutation[208:240], relocationSHA[:])
	if _, err := ParseProgramObject(mutation); err == nil {
		t.Fatal("noncanonical relocation order passed")
	}
}

func TestMaterializedSemanticsSameNumberFallthroughAndUnsignedSet(t *testing.T) {
	template, raw := referenceTemplate(t)
	bundle, err := Compile(raw, testCompileOptions())
	if err != nil {
		t.Fatal(err)
	}
	values := referenceResolution(template)
	artifact := bundle.Programs[0] // C1_B0 has two same-number rows.
	program, _, err := MaterializeProgram(artifact.Object, values)
	if err != nil {
		t.Fatal(err)
	}
	secondID := "C1_BASE_B"
	secondCallsite := callsiteIndex(template.Callsites, secondID)
	data := SeccompData{NR: 0, Arch: AuditArchX8664, IP: values.Callsites[secondCallsite]}
	result, err := EvaluateProgram(program, data)
	if err != nil || result != SeccompRetAllow {
		t.Fatalf("same-number later row did not ALLOW: result=%08x err=%v", result, err)
	}
	data.Arch = 0
	if result, _ := EvaluateProgram(program, data); result != SeccompRetKillProcess {
		t.Fatal("architecture mismatch did not KILL")
	}
	data.Arch = AuditArchX8664
	data.NR = X32SyscallBit
	if result, _ := EvaluateProgram(program, data); result != SeccompRetKillProcess {
		t.Fatal("x32 syscall did not KILL")
	}

	setArtifact := bundle.Programs[4] // C2_B0.
	setProgram, _, err := MaterializeProgram(setArtifact.Object, values)
	if err != nil {
		t.Fatal(err)
	}
	setCallsite := callsiteIndex(template.Callsites, "C2_BASE_A")
	setData := SeccompData{NR: 0, Arch: AuditArchX8664, IP: values.Callsites[setCallsite]}
	setData.Args[0] = 0x0000000100000002
	if result, _ := EvaluateProgram(setProgram, setData); result != SeccompRetAllow {
		t.Fatal("declared set member did not ALLOW")
	}
	setData.Args[0] = 0x0000000100000004
	if result, _ := EvaluateProgram(setProgram, setData); result != SeccompRetKillProcess {
		t.Fatal("cross-member high/low combination did not KILL")
	}
}

func TestUnsignedSetUsesBalancedLexicographicSearch(t *testing.T) {
	values := make([]Scalar, 64)
	for index := range values {
		values[index] = literal(0x0000000100000000 + uint64(index))
	}
	arguments := []Domain{
		{Kind: "UNSIGNED_SET", Values: values},
		exact(0), exact(0), exact(0), exact(0), exact(0),
	}
	template := &Template{Callsites: []Callsite{{ID: "SET_CALLSITE"}}}
	groups := []callsiteRowGroup{{
		callsiteIndex: 0,
		callsiteID:    "SET_CALLSITE",
		action:        SeccompRetAllow,
		rows: []tupleRow{{
			rule:  Rule{ID: "SET_RULE", CallsiteID: "SET_CALLSITE"},
			tuple: Tuple{ID: "SET_TUPLE", Args: arguments},
		}},
	}}
	root := buildSameNumberGroup(
		newDAGBuilder(),
		template,
		groups,
		terminalTarget(SeccompRetKillProcess),
	)
	if depth := semanticDecisionDepth(root, make(map[uint32]int)); depth > 40 {
		t.Fatalf("64-member set decision depth is %d, want balanced depth <= 40", depth)
	}
}

func semanticDecisionDepth(value target, memo map[uint32]int) int {
	if value.isTerm {
		return 0
	}
	if depth, ok := memo[value.node.id]; ok {
		return depth
	}
	left := semanticDecisionDepth(value.node.whenTrue, memo)
	right := semanticDecisionDepth(value.node.whenFalse, memo)
	if right > left {
		left = right
	}
	memo[value.node.id] = left + 1
	return left + 1
}

func TestH3ExactEPERMScope(t *testing.T) {
	template, raw := referenceTemplate(t)
	bundle, err := Compile(raw, testCompileOptions())
	if err != nil {
		t.Fatal(err)
	}
	values := referenceResolution(template)
	h3 := bundle.Programs[len(bundle.Programs)-1]
	program, _, err := MaterializeProgram(h3.Object, values)
	if err != nil {
		t.Fatal(err)
	}
	callsite := callsiteIndex(template.Callsites, "HOST_CLONE_00")
	data := SeccompData{NR: 435, Arch: AuditArchX8664, IP: values.Callsites[callsite]}
	if result, _ := EvaluateProgram(program, data); result != SeccompRetErrnoEPERM {
		t.Fatalf("manifested H3 clone returned %08x", result)
	}
	data.Args[0] = 9
	if result, _ := EvaluateProgram(program, data); result != SeccompRetKillProcess {
		t.Fatalf("unmanifested H3 clone returned %08x", result)
	}
}

func TestProgramObjectEveryByteMutationIsDetected(t *testing.T) {
	_, raw := referenceTemplate(t)
	bundle, err := Compile(raw, testCompileOptions())
	if err != nil {
		t.Fatal(err)
	}
	original := bundle.Programs[0].Object
	originalSHA := sha256.Sum256(original)
	for index := range original {
		mutation := append([]byte(nil), original...)
		mutation[index] ^= 0x01
		parsed, parseErr := ParseProgramObject(mutation)
		if parseErr == nil && sha256.Sum256(parsed.Bytes) == originalSHA {
			t.Fatalf("byte mutation %d escaped structural and receipt digest checks", index)
		}
	}
}

func TestProgramObjectRejectsClosedTopologyMutations(t *testing.T) {
	_, raw := referenceTemplate(t)
	bundle, err := Compile(raw, testCompileOptions())
	if err != nil {
		t.Fatal(err)
	}
	original := bundle.Programs[0].Object
	parsed, err := ParseProgramObject(original)
	if err != nil {
		t.Fatal(err)
	}
	mutations := map[string]func([]byte){
		"opcode": func(object []byte) {
			binary.LittleEndian.PutUint16(object[ObjectHeaderBytes:ObjectHeaderBytes+2], 0xffff)
		},
		"comparison-jt": func(object []byte) {
			object[ObjectHeaderBytes+8+2] = 1
		},
		"fallthrough-target": func(object []byte) {
			binary.LittleEndian.PutUint32(object[ObjectHeaderBytes+2*8+4:ObjectHeaderBytes+3*8], 0)
		},
		"middle-target": func(object []byte) {
			binary.LittleEndian.PutUint32(object[ObjectHeaderBytes+2*8+4:ObjectHeaderBytes+3*8], 2)
		},
		"off-end-target": func(object []byte) {
			binary.LittleEndian.PutUint32(
				object[ObjectHeaderBytes+2*8+4:ObjectHeaderBytes+3*8],
				uint32(len(parsed.Instructions)),
			)
		},
		"terminal-action": func(object []byte) {
			terminal := ObjectHeaderBytes + parsed.Header.TestNodeCount*4*8
			binary.LittleEndian.PutUint32(object[terminal+4:terminal+8], SeccompRetErrnoEPERM)
		},
		"unreachable-allow": func(object []byte) {
			allow := parsed.Header.TestNodeCount * 4
			kill := allow + 1
			for node := uint32(0); node < parsed.Header.TestNodeCount; node++ {
				pc := node * 4
				trueOffset := ObjectHeaderBytes + (pc+2)*8 + 4
				falseOffset := ObjectHeaderBytes + (pc+3)*8 + 4
				trueK := binary.LittleEndian.Uint32(object[trueOffset : trueOffset+4])
				falseK := binary.LittleEndian.Uint32(object[falseOffset : falseOffset+4])
				if pc+3+trueK == allow {
					binary.LittleEndian.PutUint32(object[trueOffset:trueOffset+4], kill-(pc+3))
				}
				if pc+4+falseK == allow {
					binary.LittleEndian.PutUint32(object[falseOffset:falseOffset+4], kill-(pc+4))
				}
			}
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			object := append([]byte(nil), original...)
			mutate(object)
			recomputeObjectTableDigests(object)
			if _, err := ParseProgramObject(object); err == nil {
				t.Fatalf("%s topology mutation passed", name)
			}
		})
	}
	if parsed.Header.RelocationCount == 0 {
		t.Fatal("reference object has no relocation")
	}
	relocatedJump := append([]byte(nil), original...)
	relocationOffset := parsed.Header.RelocationOffset
	target := binary.LittleEndian.Uint32(relocatedJump[relocationOffset:relocationOffset+4]) + 1
	binary.LittleEndian.PutUint32(relocatedJump[relocationOffset:relocationOffset+4], target)
	placeholder := uint32(0xd3adb33f) ^ target
	binary.LittleEndian.PutUint32(
		relocatedJump[relocationOffset+12:relocationOffset+16],
		placeholder,
	)
	instructionImmediate := ObjectHeaderBytes + target*8 + 4
	binary.LittleEndian.PutUint32(
		relocatedJump[instructionImmediate:instructionImmediate+4],
		placeholder,
	)
	recomputeObjectTableDigests(relocatedJump)
	if _, err := ParseProgramObject(relocatedJump); err == nil {
		t.Fatal("relocation targeting a jump instruction passed")
	}
}

func recomputeObjectTableDigests(object []byte) {
	relocationOffset := binary.LittleEndian.Uint32(object[36:40])
	instructionSHA := sha256.Sum256(object[ObjectHeaderBytes:relocationOffset])
	relocationSHA := sha256.Sum256(object[relocationOffset:])
	copy(object[176:208], instructionSHA[:])
	copy(object[208:240], relocationSHA[:])
}

func TestControlTopologyAndStageWideningReject(t *testing.T) {
	template, _ := referenceTemplate(t)
	bad := *template
	bad.Sources = append([]Source(nil), template.Sources...)
	bad.Sources[0].ID = "R_SENDMSG"
	if err := ValidateTemplate(&bad); err == nil {
		t.Fatal("generic Broker message source passed")
	}
	bad = *template
	bad.Programs = append([]Program(nil), template.Programs...)
	bad.Programs[2].Members = append([]ProgramMember(nil), bad.Programs[0].Members...)
	if err := ValidateTemplate(&bad); err == nil {
		t.Fatal("W2 widening passed")
	}
	bad = *template
	bad.Programs = append([]Program(nil), template.Programs...)
	for index := range bad.Programs {
		if ProgramName(bad.Programs[index].Variant, bad.Programs[index].Kind) == "C5_W2" {
			bad.Programs[index].Members = []ProgramMember{{RuleID: "C5M00", Action: "ALLOW"}}
		}
	}
	if err := ValidateTemplate(&bad); err == nil {
		t.Fatal("unused kill-only leaf with ALLOW passed")
	}
	bad = *template
	bad.Callsites = append([]Callsite(nil), template.Callsites...)
	bad.Callsites = append(bad.Callsites, Callsite{
		ID: "OPTIONAL_RULE", Role: "CONTROLLER", Symbol: "tetra_optional_rule", Section: ".text",
		SyscallNR: "0000003c", SyscallOffset: "00000010", ExpectedOpcode: "0f05", PostIPDelta: 2,
	})
	bad.Rules = append([]Rule(nil), template.Rules...)
	bad.Rules = append(bad.Rules, Rule{
		ID: "OPTIONAL_RULE", Role: "CONTROLLER", SyscallNR: "0000003c", CallsiteID: "OPTIONAL_RULE",
		Tuples: []Tuple{{
			ID: "OPTIONAL_RULE_T", Variants: []uint8{7},
			Args: []Domain{exact(0), exact(0), exact(0), exact(0), exact(0), exact(0)},
		}}, Relations: []Relation{},
	})
	if err := ValidateTemplate(&bad); err == nil {
		t.Fatal("rule outside every program passed")
	}
	bad = *template
	bad.Sources = append([]Source(nil), template.Sources...)
	bad.Sources = append(bad.Sources, Source{
		ID: "OPTIONAL_SOURCE", Producer: "CONTROL_SEAL", Role: "ROLE1",
		Fields: []SourceField{{ID: "VALUE", Width: 32}}, CardinalityByVariant: make([]uint16, 8),
	})
	if err := ValidateTemplate(&bad); err == nil {
		t.Fatal("source with no active variant passed")
	}
}

func TestControlSourceRowsMustBeUsedByTupleArguments(t *testing.T) {
	template, _ := referenceTemplate(t)
	bad := *template
	bad.Rules = append([]Rule(nil), template.Rules...)
	for index := range bad.Rules {
		if bad.Rules[index].ID != "C7_CHILD_LAUNCH_TUPLES_00" {
			continue
		}
		rule := bad.Rules[index]
		rule.Tuples = append([]Tuple(nil), rule.Tuples...)
		tuple := rule.Tuples[0]
		tuple.Args = append([]Domain(nil), tuple.Args...)
		source := tuple.Args[0].Value
		tuple.Args[0] = exact(0)
		rule.Tuples[0] = tuple
		rule.Relations = []Relation{{
			Kind: "PTR_PLUS_LEN_WITHIN", PtrArg: 0, LenArg: 1,
			Base: source, Length: literal(4096),
		}}
		bad.Rules[index] = rule
	}
	if err := ValidateTemplate(&bad); err == nil {
		t.Fatal("control source row used only by a relation passed")
	}
}

func TestControllerSourceFamiliesRejectWrongCardinality(t *testing.T) {
	template, _ := referenceTemplate(t)
	bad := *template
	bad.Sources = append([]Source(nil), template.Sources...)
	for index := range bad.Sources {
		if bad.Sources[index].ID != "C7_CHILD_LAUNCH_TUPLES" {
			continue
		}
		source := bad.Sources[index]
		source.CardinalityByVariant = append([]uint16(nil), source.CardinalityByVariant...)
		source.CardinalityByVariant[7]--
		bad.Sources[index] = source
	}
	if err := ValidateTemplate(&bad); err == nil {
		t.Fatal("wrong controller family cardinality passed")
	}
}

func TestControlForbiddenSyscallBoundary(t *testing.T) {
	template, _ := referenceTemplate(t)
	for _, test := range []struct {
		ruleID string
		number uint32
	}{
		{"C5_ADOPTION_TUPLES_00", 46},
		{"C6_BOOTSTRAP_FD_AUDIT_TUPLES_N072", 437},
		{"C7_CHILD_LAUNCH_TUPLES_00", 310},
	} {
		bad := *template
		bad.Rules = append([]Rule(nil), template.Rules...)
		bad.Callsites = append([]Callsite(nil), template.Callsites...)
		for index := range bad.Rules {
			if bad.Rules[index].ID == test.ruleID {
				bad.Rules[index].SyscallNR = fmt.Sprintf("%08x", test.number)
			}
		}
		for index := range bad.Callsites {
			if bad.Callsites[index].ID == test.ruleID {
				bad.Callsites[index].SyscallNR = fmt.Sprintf("%08x", test.number)
			}
		}
		if err := ValidateTemplate(&bad); err == nil {
			t.Fatalf("control rule %s accepted forbidden syscall %d", test.ruleID, test.number)
		}
	}
}

func TestControlExactSyscallSequences(t *testing.T) {
	template, _ := referenceTemplate(t)
	for _, test := range []struct {
		ruleID string
		number uint32
	}{
		{"C5_ADOPTION_TUPLES_00", 3},
		{"C6_BOOTSTRAP_FD_AUDIT_TUPLES_N072", 5},
	} {
		bad := *template
		bad.Rules = append([]Rule(nil), template.Rules...)
		bad.Callsites = append([]Callsite(nil), template.Callsites...)
		for index := range bad.Rules {
			if bad.Rules[index].ID == test.ruleID {
				bad.Rules[index].SyscallNR = fmt.Sprintf("%08x", test.number)
			}
		}
		for index := range bad.Callsites {
			if bad.Callsites[index].ID == test.ruleID {
				bad.Callsites[index].SyscallNR = fmt.Sprintf("%08x", test.number)
			}
		}
		if err := ValidateTemplate(&bad); err == nil {
			t.Fatalf(
				"control rule %s accepted allowed-but-wrong syscall %d",
				test.ruleID,
				test.number,
			)
		}
	}
}

func TestCandidateOperationsRequireUniqueCallsites(t *testing.T) {
	template, _ := referenceTemplate(t)
	bad := *template
	bad.Rules = append([]Rule(nil), template.Rules...)
	for index := range bad.Rules {
		if bad.Rules[index].ID == "C5_ADOPTION_TUPLES_03" {
			bad.Rules[index].CallsiteID = "C5_ADOPTION_TUPLES_00"
		}
	}
	bad.Callsites = make([]Callsite, 0, len(template.Callsites)-1)
	for _, callsite := range template.Callsites {
		if callsite.ID != "C5_ADOPTION_TUPLES_03" {
			bad.Callsites = append(bad.Callsites, callsite)
		}
	}
	if err := ValidateTemplate(&bad); err == nil {
		t.Fatal("candidate non-message operations reused one callsite")
	}
}

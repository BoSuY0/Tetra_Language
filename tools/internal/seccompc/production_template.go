package seccompc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

const controlSealLinuxX64UAPIProjectionV1 = "" +
	"target=linux-x64\n" +
	"audit_arch=c000003e\n" +
	"x32_bit=40000000\n" +
	"actions=ALLOW:7fff0000,KILL_PROCESS:80000000,ERRNO_EPERM:00050001\n" +
	"sock_filter=code:u16,jt:u8,jf:u8,k:u32,little-endian\n" +
	"syscalls=0,3,5,17,18,39,46,47,53,54,55,60,72,157,158,186,231,234,247,283,286,292,319,322,424,435,437\n"

// ControlSealLinuxX64UAPISHA256V1 binds the exact Linux x64 constants used by
// the frozen control-seal template. It does not depend on host header paths.
func ControlSealLinuxX64UAPISHA256V1() [32]byte {
	return sha256.Sum256([]byte(controlSealLinuxX64UAPIProjectionV1))
}

func controlSealLiteralV3(value uint64) Scalar {
	return Scalar{Kind: "LITERAL", Value: fmt.Sprintf("%016x", value)}
}

func controlSealExactV3(value uint64) Domain {
	return Domain{Kind: "EXACT", Value: controlSealLiteralV3(value)}
}

func controlSealSourceExactV3(sourceID string, row, field uint16) Domain {
	return Domain{Kind: "EXACT", Value: Scalar{
		Kind: "SOURCE", SourceID: sourceID, RowOrdinal: row, FieldOrdinal: field,
	}}
}

func controlSealArgumentFieldsV3(sourceID string) []SourceField {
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

func controlSealSourceArgsV3(sourceID string, row uint16, fieldCount int) []Domain {
	args := make([]Domain, 6)
	for argument := 0; argument < fieldCount; argument++ {
		args[argument] = controlSealSourceExactV3(
			sourceID,
			row,
			uint16(argument),
		)
	}
	for argument := fieldCount; argument < len(args); argument++ {
		args[argument] = controlSealExactV3(0)
	}
	return args
}

func controlSealOperationArgsV3(sourceID string, row uint16) []Domain {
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
			args[argument] = controlSealSourceExactV3(
				sourceID,
				row,
				sourceFields[argument],
			)
		} else {
			args[argument] = controlSealExactV3(literals[argument])
		}
	}
	return args
}

func controlSealRepeatSyscallV3(number uint32, count int) []uint32 {
	result := make([]uint32, count)
	for index := range result {
		result[index] = number
	}
	return result
}

func controlSealRepeatPatternV3(pattern []uint32, count int) []uint32 {
	result := make([]uint32, 0, len(pattern)*count)
	for range count {
		result = append(result, pattern...)
	}
	return result
}

func controlSealSyscallSequenceV3(sourceID string) []uint32 {
	postReady := []uint32{319, 319, 319, 53, 54, 55, 54, 55, 437, 437, 437, 437}
	postReady = append(postReady, controlSealRepeatPatternV3([]uint32{5, 72, 72}, 9)...)
	resultClose := []uint32{17, 17}
	resultClose = append(resultClose, controlSealRepeatPatternV3([]uint32{3, 72}, 16)...)
	resultClose = append(resultClose, 231)
	return map[string][]uint32{
		"C5_ADOPTION_TUPLES":            {72, 292, 3, 72, 3, 72, 292, 3, 72},
		"C5_RECEIPT_TUPLES":             {18, 72, 72, 17, 5, 72, 72},
		"C5_PROC_OPEN_TUPLES":           append(append(controlSealRepeatSyscallV3(72, 6), controlSealRepeatSyscallV3(437, 6)...), controlSealRepeatPatternV3([]uint32{5, 72, 72}, 7)...),
		"C5_CLOSE_PROOF_TUPLES":         controlSealRepeatPatternV3([]uint32{3, 72}, 8),
		"C5_SELF_STOP_TUPLES":           {39, 186, 234},
		"C5_POST_CONT_TUPLES":           {157, 158, 3, 72, 231},
		"C6_BOOTSTRAP_FD_AUDIT_TUPLES":  append(controlSealRepeatSyscallV3(72, 6), controlSealRepeatPatternV3([]uint32{5, 72, 72}, 6)...),
		"C6_PROC_ADOPTION_AUDIT_TUPLES": append(controlSealRepeatSyscallV3(72, 7), controlSealRepeatPatternV3([]uint32{5, 72, 72}, 7)...),
		"C6_RECEIPT_READ_TUPLES":        {18, 17},
		"C6_PROC_METADATA_READ_TUPLES":  controlSealRepeatSyscallV3(0, 5),
		"C6_PROC_MEM_PREAD_TUPLES":      controlSealRepeatSyscallV3(17, 22),
		"C6_RESULT_WRITE_SEAL_TUPLES":   controlSealRepeatPatternV3([]uint32{18, 72, 72, 5, 17}, 2),
		"C6_CLOSE_EXIT_TUPLES":          append(controlSealRepeatPatternV3([]uint32{3, 72}, 14), 231),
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

// ControlSealPolicyTemplateV3 builds the canonical production policy template.
func ControlSealPolicyTemplateV3() (*Template, []byte, error) {
	uapiSHA := ControlSealLinuxX64UAPISHA256V1()
	template := &Template{
		Schema: TemplateSchema, ABI: 3, Target: Target,
		LinuxUAPISHA256: hex.EncodeToString(uapiSHA[:]), Encoder: Encoder,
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
		fields := controlSealArgumentFieldsV3(id)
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
			args = []Domain{
				controlSealExactV3(0),
				controlSealExactV3(0),
				controlSealExactV3(0),
				controlSealExactV3(0),
				controlSealExactV3(0),
				controlSealExactV3(0),
			}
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
			args := controlSealSourceArgsV3(sourceID, row, int(fieldCount))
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
		args := []Domain{
			controlSealExactV3(uint64(variant)),
			controlSealExactV3(0),
			controlSealExactV3(0),
			controlSealExactV3(0),
			controlSealExactV3(0),
			controlSealExactV3(0),
		}
		if variant == 2 {
			args[0] = Domain{
				Kind: "UNSIGNED_SET",
				Values: []Scalar{
					controlSealLiteralV3(0x0000000100000002),
					controlSealLiteralV3(0x0000000300000004),
				},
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
				controlSealSourceExactV3(
					sourceID,
					uint16(index),
					0,
				), controlSealSourceExactV3(sourceID, uint16(index), 1),
				controlSealSourceExactV3(
					sourceID,
					uint16(index),
					2,
				), controlSealExactV3(0), controlSealExactV3(0), controlSealExactV3(0),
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
			numbers := controlSealSyscallSequenceV3(source.ID)
			if len(numbers) != int(source.CardinalityByVariant[variant]) {
				return nil, nil, fmt.Errorf("missing syscall sequence for %s", source.ID)
			}
			for row := uint16(0); row < source.CardinalityByVariant[variant]; row++ {
				id := fmt.Sprintf("%s_%02d", source.ID, row)
				args := controlSealOperationArgsV3(source.ID, row)
				if source.ID == "C6_PROC_MEM_PREAD_TUPLES" {
					id = fmt.Sprintf("C6_PREAD_%02d", row)
				}
				addRule(id, source.Role, variant, numbers[row], args, strings.ToLower("tetra_"+id))
			}
			continue
		}
		if variant == 6 {
			numbers := controlSealSyscallSequenceV3(source.ID)
			if len(numbers) != int(source.CardinalityByVariant[variant]) {
				return nil, nil, fmt.Errorf("missing syscall sequence for %s", source.ID)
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
						Args: controlSealOperationArgsV3(source.ID, row),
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
		numbers := controlSealSyscallSequenceV3(source.ID)
		if len(numbers) != int(source.CardinalityByVariant[variant]) {
			return nil, nil, fmt.Errorf("missing syscall sequence for %s", source.ID)
		}
		for row := uint16(0); row < source.CardinalityByVariant[variant]; row++ {
			id := fmt.Sprintf("%s_%02d", source.ID, row)
			addRule(
				id,
				source.Role,
				variant,
				numbers[row],
				controlSealOperationArgsV3(source.ID, row),
				strings.ToLower("tetra_"+id),
			)
		}
	}

	for index := 0; index < 8; index++ {
		id := fmt.Sprintf("HOST_CLONE_%02d", index)
		args := []Domain{
			controlSealExactV3(uint64(index)),
			controlSealExactV3(0),
			controlSealExactV3(0),
			controlSealExactV3(0),
			controlSealExactV3(0),
			controlSealExactV3(0),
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
		return nil, nil, err
	}
	if err := ValidateTemplate(template); err != nil {
		return nil, nil, err
	}
	return template, raw, nil
}

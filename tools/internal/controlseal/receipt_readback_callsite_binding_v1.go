package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"

	"tetra_language/tools/internal/seccompc"
)

const controlSealReceiptReadbackCallsiteDomainV1 = "tetra.control-seal.receipt-readback-callsite.v1\x00"

var controlSealReceiptReadbackCallsiteSpecsV1 = [...]struct {
	id        string
	symbol    string
	ordinal   uint32
	syscallNR uint32
}{
	{
		id:        "C7_RECEIPT_READBACK_BEFORE_FSTAT",
		symbol:    "tetra_c7_receipt_readback_before_fstat",
		ordinal:   0,
		syscallNR: 5,
	},
	{
		id:        "C7_RECEIPT_READBACK_PREAD64",
		symbol:    "tetra_c7_receipt_readback_pread64",
		ordinal:   1,
		syscallNR: 17,
	},
	{
		id:        "C7_RECEIPT_READBACK_AFTER_FSTAT",
		symbol:    "tetra_c7_receipt_readback_after_fstat",
		ordinal:   2,
		syscallNR: 5,
	},
	{
		id:        "C7_RECEIPT_READBACK_GET_SEALS",
		symbol:    "tetra_c7_receipt_readback_get_seals",
		ordinal:   3,
		syscallNR: 72,
	},
}

// ControlSealReceiptReadbackCallsiteDigestsV1 resolves the four fixed C13
// controller rows from the independently replayed static closure. It never
// accepts a pathname or producer-supplied resolved row.
func ControlSealReceiptReadbackCallsiteDigestsV1(
	closure SeccompStaticClosureV8,
	inputs RuntimeInputBytesV13,
) ([4][32]byte, error) {
	var result [4][32]byte
	if err := validateControlSealReceiptReadbackProgramV1(closure); err != nil {
		return result, err
	}
	programSHA, ok := closure.FinalProgramSHA256["C7_R2"]
	if !ok || digestIsZero(programSHA) {
		return result, failure("CSE3002", "C7_R2 program digest is absent")
	}
	manifestSHA := sha256.Sum256(inputs.CallsiteManifest)
	controllerELFSHA := sha256.Sum256(inputs.ControllerELF)
	if len(inputs.CallsiteManifest) == 0 || len(inputs.ControllerELF) == 0 {
		return result, failure("CSE3002", "C13 callsite static bytes are absent")
	}

	postIPs := make(map[uint64]struct{}, len(controlSealReceiptReadbackCallsiteSpecsV1))
	for index, spec := range controlSealReceiptReadbackCallsiteSpecsV1 {
		if !printableReceiptReadbackASCII(spec.id) {
			return result, failure("CSE3002", "receipt-readback callsite ID is not printable ASCII")
		}
		if countManifestCallsiteV1(closure.Manifest, spec.id) != 1 {
			return result, failure(
				"CSE3002",
				"receipt-readback callsite %s is absent, duplicated, or cross-role",
				spec.id,
			)
		}
		definition := findReceiptReadbackTemplateCallsiteV1(closure.Template, spec.id)
		resolved := findReceiptReadbackResolvedCallsiteV1(closure.Policies[2], spec.id)
		if definition == nil || resolved == nil ||
			definition.Role != "CONTROLLER" ||
			definition.Symbol != spec.symbol ||
			definition.Section != ".text" ||
			definition.SyscallNR != fmt.Sprintf("%08x", spec.syscallNR) ||
			definition.SyscallOffset != "00000010" ||
			definition.ExpectedOpcode != "0f05" ||
			definition.PostIPDelta != 2 ||
			resolved.Opcode != "0f05" {
			return result, failure(
				"CSE3002",
				"receipt-readback callsite %s definition drifted",
				spec.id,
			)
		}
		elfSHA, err := decodeReceiptReadbackDigestV1(resolved.ELFSHA256)
		if err != nil || elfSHA != controllerELFSHA {
			return result, failure(
				"CSE3002",
				"receipt-readback callsite %s ELF digest drifted",
				spec.id,
			)
		}
		loadBias, err := parseReceiptReadbackU64V1(resolved.LoadBias)
		if err != nil {
			return result, failure(
				"CSE3002",
				"receipt-readback callsite %s load bias drifted",
				spec.id,
			)
		}
		postIP, err := parseReceiptReadbackU64V1(resolved.PostIP)
		if err != nil {
			return result, failure(
				"CSE3002",
				"receipt-readback callsite %s post-IP drifted",
				spec.id,
			)
		}
		if _, duplicate := postIPs[postIP]; duplicate {
			return result, failure("CSE3002", "receipt-readback callsite post-IP is repeated")
		}
		postIPs[postIP] = struct{}{}
		result[index] = controlSealReceiptReadbackCallsiteDigestV1(
			programSHA,
			manifestSHA,
			spec.ordinal,
			spec.syscallNR,
			spec.id,
			elfSHA,
			loadBias,
			postIP,
		)
	}
	return result, nil
}

// ValidateControlSealReceiptReadbackCallsitesV1 compares every record field
// with the digest recomputed from the exact C13 runtime-input closure.
func ValidateControlSealReceiptReadbackCallsitesV1(
	closure SeccompStaticClosureV8,
	inputs RuntimeInputBytesV13,
	record ControlSealReceiptSealReadbackV2,
) error {
	digests, err := ControlSealReceiptReadbackCallsiteDigestsV1(closure, inputs)
	if err != nil {
		return err
	}
	programSHA := closure.FinalProgramSHA256["C7_R2"]
	manifestSHA := sha256.Sum256(inputs.CallsiteManifest)
	if record.C7R2ProgramSHA256 != programSHA ||
		record.TerminalCallsiteManifestSHA256 != manifestSHA ||
		record.BeforeFstatCallsiteSHA256 != digests[0] ||
		record.Pread64CallsiteSHA256 != digests[1] ||
		record.AfterFstatCallsiteSHA256 != digests[2] ||
		record.SealReadbackCallsiteSHA256 != digests[3] {
		return failure("CSE3002", "receipt-readback callsite binding differs from C13")
	}
	return nil
}

func controlSealReceiptReadbackCallsiteDigestV1(
	programSHA [32]byte,
	manifestSHA [32]byte,
	ordinal uint32,
	syscallNR uint32,
	callsiteID string,
	elfSHA [32]byte,
	loadBias uint64,
	postIP uint64,
) [32]byte {
	digest := sha256.New()
	_, _ = digest.Write([]byte(controlSealReceiptReadbackCallsiteDomainV1))
	_, _ = digest.Write(programSHA[:])
	_, _ = digest.Write(manifestSHA[:])
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], ordinal)
	_, _ = digest.Write(u32[:])
	binary.LittleEndian.PutUint32(u32[:], syscallNR)
	_, _ = digest.Write(u32[:])
	binary.LittleEndian.PutUint32(u32[:], uint32(len(callsiteID)))
	_, _ = digest.Write(u32[:])
	_, _ = digest.Write([]byte(callsiteID))
	_, _ = digest.Write(elfSHA[:])
	var u64 [8]byte
	binary.LittleEndian.PutUint64(u64[:], loadBias)
	_, _ = digest.Write(u64[:])
	binary.LittleEndian.PutUint64(u64[:], postIP)
	_, _ = digest.Write(u64[:])
	_, _ = digest.Write([]byte{0x0f, 0x05})
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result
}

func validateControlSealReceiptReadbackProgramV1(
	closure SeccompStaticClosureV8,
) error {
	if closure.Template == nil || closure.Manifest == nil ||
		closure.Policies[2] == nil || len(closure.Manifest.Roles) != 3 ||
		closure.Manifest.Roles[2].Role != "controller" ||
		closure.Manifest.Roles[2].Variant != 7 ||
		closure.Manifest.Roles[2].SelectedProgram != "C7_R2" ||
		closure.Policies[2].Role != "CONTROLLER" ||
		closure.Policies[2].Variant != 7 {
		return failure("CSE3002", "C13 controller C7_R2 authority drifted")
	}
	if err := validateReceiptReadbackSourceShapeV1(
		closure.Template,
		closure.Policies[2],
	); err != nil {
		return err
	}
	return validateReceiptReadbackRuleShapeV1(closure.Template)
}

func validateReceiptReadbackSourceShapeV1(
	template *seccompc.Template,
	policy *seccompc.ResolvedPolicy,
) error {
	type sourceSpec struct {
		id     string
		fields []seccompc.SourceField
		rows   int
	}
	specs := []sourceSpec{
		{
			id:     "C7_RECEIPT_READBACK_FSTAT_TUPLES",
			fields: []seccompc.SourceField{{ID: "FD", Width: 32}, {ID: "STATBUF", Width: 64}},
			rows:   2,
		},
		{
			id: "C7_RECEIPT_READBACK_PREAD64_TUPLES",
			fields: []seccompc.SourceField{
				{ID: "FD", Width: 32},
				{ID: "BUFFER", Width: 64},
				{ID: "LENGTH", Width: 64},
				{ID: "OFFSET", Width: 64},
			},
			rows: 1,
		},
		{
			id: "C7_RECEIPT_READBACK_FCNTL_TUPLES",
			fields: []seccompc.SourceField{
				{ID: "FD", Width: 32},
				{ID: "COMMAND", Width: 32},
				{ID: "ARG", Width: 64},
			},
			rows: 3,
		},
	}
	resolved := make(map[string]*seccompc.ResolvedSource, len(policy.Sources))
	for index := range policy.Sources {
		resolved[policy.Sources[index].ID] = &policy.Sources[index]
	}
	var monitorFD uint64
	for _, want := range specs {
		definition := findReceiptReadbackTemplateSourceV1(template, want.id)
		actual := resolved[want.id]
		if definition == nil || definition.Role != "CONTROLLER" ||
			len(definition.CardinalityByVariant) != 8 ||
			definition.CardinalityByVariant[7] != uint16(want.rows) ||
			!sameReceiptReadbackSourceFieldsV1(definition.Fields, want.fields) ||
			actual == nil || len(actual.Rows) != want.rows {
			return failure("CSE3002", "receipt-readback source %s shape drifted", want.id)
		}
		for variant, count := range definition.CardinalityByVariant {
			if variant != 7 && count != 0 {
				return failure("CSE3002", "receipt-readback source %s crosses roles", want.id)
			}
		}
		for rowIndex, row := range actual.Rows {
			if len(row) != len(want.fields) {
				return failure(
					"CSE3002",
					"receipt-readback source %s row %d width drifted",
					want.id,
					rowIndex,
				)
			}
			fd, err := parseReceiptReadbackU64V1(row[0])
			if err != nil || fd == 0 || fd > uint64(^uint32(0)>>1) {
				return failure("CSE3002", "receipt-readback monitor descriptor is invalid")
			}
			if monitorFD == 0 {
				monitorFD = fd
			} else if fd != monitorFD {
				return failure("CSE3002", "receipt-readback monitor descriptor changed")
			}
		}
	}
	fstat := resolved["C7_RECEIPT_READBACK_FSTAT_TUPLES"]
	pread := resolved["C7_RECEIPT_READBACK_PREAD64_TUPLES"]
	fcntl := resolved["C7_RECEIPT_READBACK_FCNTL_TUPLES"]
	beforePointer, beforeErr := parseReceiptReadbackU64V1(fstat.Rows[0][1])
	afterPointer, afterErr := parseReceiptReadbackU64V1(fstat.Rows[1][1])
	buffer, bufferErr := parseReceiptReadbackU64V1(pread.Rows[0][1])
	length, lengthErr := parseReceiptReadbackU64V1(pread.Rows[0][2])
	offset, offsetErr := parseReceiptReadbackU64V1(pread.Rows[0][3])
	if beforeErr != nil || afterErr != nil || bufferErr != nil ||
		lengthErr != nil || offsetErr != nil ||
		beforePointer == 0 || afterPointer == 0 || buffer == 0 ||
		beforePointer == afterPointer || beforePointer == buffer || afterPointer == buffer ||
		length != controlSealMemrtReceiptBytesV1 || offset != 0 {
		return failure("CSE3002", "receipt-readback stat/pread tuple drifted")
	}
	wantCommands := [...]uint64{3, 1, 1034}
	for index, want := range wantCommands {
		command, commandErr := parseReceiptReadbackU64V1(fcntl.Rows[index][1])
		argument, argumentErr := parseReceiptReadbackU64V1(fcntl.Rows[index][2])
		if commandErr != nil || argumentErr != nil || command != want || argument != 0 {
			return failure("CSE3002", "receipt-readback fcntl command sequence drifted")
		}
	}
	return nil
}

func validateReceiptReadbackRuleShapeV1(template *seccompc.Template) error {
	type ruleSpec struct {
		id       string
		nr       uint32
		sourceID string
		rows     []uint16
		fields   uint16
	}
	specs := []ruleSpec{
		{"C7_RECEIPT_READBACK_BEFORE_FSTAT", 5, "C7_RECEIPT_READBACK_FSTAT_TUPLES", []uint16{0}, 2},
		{"C7_RECEIPT_READBACK_PREAD64", 17, "C7_RECEIPT_READBACK_PREAD64_TUPLES", []uint16{0}, 4},
		{"C7_RECEIPT_READBACK_AFTER_FSTAT", 5, "C7_RECEIPT_READBACK_FSTAT_TUPLES", []uint16{1}, 2},
		{
			"C7_RECEIPT_READBACK_GET_SEALS",
			72,
			"C7_RECEIPT_READBACK_FCNTL_TUPLES",
			[]uint16{0, 1, 2},
			3,
		},
	}
	for _, want := range specs {
		rule := findReceiptReadbackTemplateRuleV1(template, want.id)
		if rule == nil || rule.Role != "CONTROLLER" ||
			rule.SyscallNR != fmt.Sprintf("%08x", want.nr) ||
			rule.CallsiteID != want.id ||
			len(rule.Tuples) != len(want.rows) || len(rule.Relations) != 0 {
			return failure("CSE3002", "receipt-readback rule %s shape drifted", want.id)
		}
		for index, row := range want.rows {
			tuple := rule.Tuples[index]
			if len(tuple.Variants) != 1 || tuple.Variants[0] != 7 ||
				len(tuple.Args) != 6 {
				return failure("CSE3002", "receipt-readback rule %s tuple drifted", want.id)
			}
			for field := uint16(0); field < want.fields; field++ {
				if !receiptReadbackSourceDomainV1(tuple.Args[field], want.sourceID, row, field) {
					return failure(
						"CSE3002",
						"receipt-readback rule %s source binding drifted",
						want.id,
					)
				}
			}
			for field := want.fields; field < 6; field++ {
				if !receiptReadbackZeroDomainV1(tuple.Args[field]) {
					return failure(
						"CSE3002",
						"receipt-readback rule %s unused argument drifted",
						want.id,
					)
				}
			}
		}
	}
	return nil
}

func countManifestCallsiteV1(manifest *seccompc.CallsiteManifest, id string) int {
	if manifest == nil {
		return 0
	}
	count := 0
	for roleIndex, role := range manifest.Roles {
		for _, callsite := range role.Callsites {
			if callsite.ID == id {
				if roleIndex != 2 || role.Role != "controller" {
					return -1
				}
				count++
			}
		}
	}
	return count
}

func findReceiptReadbackTemplateCallsiteV1(
	template *seccompc.Template,
	id string,
) *seccompc.Callsite {
	if template == nil {
		return nil
	}
	var result *seccompc.Callsite
	for index := range template.Callsites {
		if template.Callsites[index].ID == id {
			if result != nil {
				return nil
			}
			result = &template.Callsites[index]
		}
	}
	return result
}

func findReceiptReadbackResolvedCallsiteV1(
	policy *seccompc.ResolvedPolicy,
	id string,
) *seccompc.ResolvedCallsite {
	if policy == nil {
		return nil
	}
	var result *seccompc.ResolvedCallsite
	for index := range policy.Callsites {
		if policy.Callsites[index].ID == id {
			if result != nil {
				return nil
			}
			result = &policy.Callsites[index]
		}
	}
	return result
}

func findReceiptReadbackTemplateSourceV1(
	template *seccompc.Template,
	id string,
) *seccompc.Source {
	if template == nil {
		return nil
	}
	for index := range template.Sources {
		if template.Sources[index].ID == id {
			return &template.Sources[index]
		}
	}
	return nil
}

func findReceiptReadbackTemplateRuleV1(
	template *seccompc.Template,
	id string,
) *seccompc.Rule {
	if template == nil {
		return nil
	}
	for index := range template.Rules {
		if template.Rules[index].ID == id {
			return &template.Rules[index]
		}
	}
	return nil
}

func sameReceiptReadbackSourceFieldsV1(
	left []seccompc.SourceField,
	right []seccompc.SourceField,
) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func receiptReadbackSourceDomainV1(
	domain seccompc.Domain,
	sourceID string,
	row uint16,
	field uint16,
) bool {
	return domain.Kind == "EXACT" &&
		domain.Value.Kind == "SOURCE" &&
		domain.Value.SourceID == sourceID &&
		domain.Value.RowOrdinal == row &&
		domain.Value.FieldOrdinal == field &&
		domain.Value.Value == ""
}

func receiptReadbackZeroDomainV1(domain seccompc.Domain) bool {
	return domain.Kind == "EXACT" &&
		domain.Value.Kind == "LITERAL" &&
		domain.Value.Value == "0000000000000000" &&
		domain.Value.SourceID == ""
}

func decodeReceiptReadbackDigestV1(text string) ([32]byte, error) {
	var result [32]byte
	raw, err := hex.DecodeString(text)
	if err != nil || len(raw) != len(result) || hex.EncodeToString(raw) != text {
		return result, fmt.Errorf("invalid digest")
	}
	copy(result[:], raw)
	return result, nil
}

func parseReceiptReadbackU64V1(text string) (uint64, error) {
	value, err := strconv.ParseUint(text, 16, 64)
	if err != nil || fmt.Sprintf("%016x", value) != text {
		return 0, fmt.Errorf("invalid canonical u64")
	}
	return value, nil
}

func printableReceiptReadbackASCII(value string) bool {
	if value == "" {
		return false
	}
	for index := range len(value) {
		if value[index] < 0x21 || value[index] > 0x7e {
			return false
		}
	}
	return true
}

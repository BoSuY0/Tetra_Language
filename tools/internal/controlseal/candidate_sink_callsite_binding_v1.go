package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/tools/internal/seccompc"
)

const controlSealCandidateSinkCallsiteDomainV1 = "tetra.control-seal.candidate-sink-callsite.v1\x00"

var controlSealCandidateSinkCallsiteSpecsV1 = [...]struct {
	id        string
	symbol    string
	ordinal   uint32
	syscallNR uint32
}{
	{
		id:        "C5_ADOPTION_TUPLES_00",
		symbol:    "tetra_c5_adoption_tuples_00",
		ordinal:   0,
		syscallNR: 72,
	},
	{
		id:        "C5_ADOPTION_TUPLES_00",
		symbol:    "tetra_c5_adoption_tuples_00",
		ordinal:   1,
		syscallNR: 72,
	},
	{
		id:        "C5_ADOPTION_TUPLES_01",
		symbol:    "tetra_c5_adoption_tuples_01",
		ordinal:   2,
		syscallNR: 292,
	},
	{
		id:        "C5_ADOPTION_TUPLES_02",
		symbol:    "tetra_c5_adoption_tuples_02",
		ordinal:   3,
		syscallNR: 3,
	},
}

// ControlSealCandidateSinkCallsiteDigestsV1 resolves the three fixed C14
// candidate rows from the independently replayed static closure. Logical rows
// zero and one bind two ordered invocations of the same physical fcntl site.
func ControlSealCandidateSinkCallsiteDigestsV1(
	closure SeccompStaticClosureV8,
	inputs RuntimeInputBytesV14,
) ([4][32]byte, error) {
	var result [4][32]byte
	if err := validateControlSealCandidateSinkProgramV1(closure); err != nil {
		return result, err
	}
	programSHA, ok := closure.FinalProgramSHA256["C5_R2"]
	if !ok || digestIsZero(programSHA) {
		return result, failure("CSE3002", "C5_R2 program digest is absent")
	}
	if len(inputs.CallsiteManifest) == 0 || len(inputs.CandidateELF) == 0 {
		return result, failure("CSE3002", "C14 candidate callsite static bytes are absent")
	}
	manifestSHA := sha256.Sum256(inputs.CallsiteManifest)
	candidateELFSHA := sha256.Sum256(inputs.CandidateELF)

	physicalRows := make(map[string]struct{}, 3)
	postIPs := make(map[uint64]struct{}, 3)
	for index, spec := range controlSealCandidateSinkCallsiteSpecsV1 {
		if !printableReceiptReadbackASCII(spec.id) {
			return result, failure("CSE3002", "candidate sink callsite ID is not printable ASCII")
		}
		if countCandidateManifestCallsiteV1(closure.Manifest, spec.id) != 1 {
			return result, failure(
				"CSE3002",
				"candidate sink callsite %s is absent, duplicated, or cross-role",
				spec.id,
			)
		}
		definition := findReceiptReadbackTemplateCallsiteV1(closure.Template, spec.id)
		resolved := findReceiptReadbackResolvedCallsiteV1(closure.Policies[0], spec.id)
		if definition == nil || resolved == nil ||
			definition.Role != "CANDIDATE" ||
			definition.Symbol != spec.symbol ||
			definition.Section != ".text" ||
			definition.SyscallNR != fmt.Sprintf("%08x", spec.syscallNR) ||
			definition.SyscallOffset != "00000010" ||
			definition.ExpectedOpcode != "0f05" ||
			definition.PostIPDelta != 2 ||
			resolved.Opcode != "0f05" {
			return result, failure(
				"CSE3002",
				"candidate sink callsite %s definition drifted",
				spec.id,
			)
		}
		elfSHA, err := decodeReceiptReadbackDigestV1(resolved.ELFSHA256)
		if err != nil || elfSHA != candidateELFSHA {
			return result, failure(
				"CSE3002",
				"candidate sink callsite %s ELF digest drifted",
				spec.id,
			)
		}
		loadBias, err := parseReceiptReadbackU64V1(resolved.LoadBias)
		if err != nil {
			return result, failure(
				"CSE3002",
				"candidate sink callsite %s load bias drifted",
				spec.id,
			)
		}
		postIP, err := parseReceiptReadbackU64V1(resolved.PostIP)
		if err != nil {
			return result, failure("CSE3002", "candidate sink callsite %s post-IP drifted", spec.id)
		}
		if _, seen := physicalRows[spec.id]; !seen {
			if _, duplicate := postIPs[postIP]; duplicate {
				return result, failure("CSE3002", "candidate sink physical post-IP is repeated")
			}
			physicalRows[spec.id] = struct{}{}
			postIPs[postIP] = struct{}{}
		}
		result[index] = controlSealCandidateSinkCallsiteDigestV1(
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
	if len(physicalRows) != 3 || len(postIPs) != 3 {
		return [4][32]byte{}, failure("CSE3002", "candidate sink physical callsite count drifted")
	}
	return result, nil
}

// ValidateControlSealCandidateSinkCallsitesV1 binds both causal candidate
// records to the four C14 logical callsite digests and exact C5_R2 program.
func ValidateControlSealCandidateSinkCallsitesV1(
	closure SeccompStaticClosureV8,
	inputs RuntimeInputBytesV14,
	reservation CandidatePrivateSinkReservationV2,
	adoption CandidateReceiptSinkAdoptionV2,
) error {
	digests, err := ControlSealCandidateSinkCallsiteDigestsV1(closure, inputs)
	if err != nil {
		return err
	}
	reservationSHA256, err := reservation.DigestV2()
	if err != nil {
		return err
	}
	if reservation.AttemptBindingSHA256 != adoption.AttemptBindingSHA256 ||
		reservation.ExecutionGenerationID != adoption.ExecutionGenerationID ||
		reservation.PrePrepareFcntlCallsiteSHA256 != digests[0] ||
		adoption.PrivateSinkReservationSHA256 != reservationSHA256 ||
		adoption.CandidateProgramSHA256 != closure.FinalProgramSHA256["C5_R2"] ||
		adoption.PreDup3FcntlCallsiteSHA256 != digests[1] ||
		adoption.Dup3CallsiteSHA256 != digests[2] ||
		adoption.CloseSourceCallsiteSHA256 != digests[3] {
		return failure("CSE3002", "candidate sink callsite binding differs from C14")
	}
	if _, err := adoption.DigestV2(); err != nil {
		return err
	}
	return nil
}

func controlSealCandidateSinkCallsiteDigestV1(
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
	_, _ = digest.Write([]byte(controlSealCandidateSinkCallsiteDomainV1))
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

func validateControlSealCandidateSinkProgramV1(
	closure SeccompStaticClosureV8,
) error {
	if closure.Template == nil || closure.Manifest == nil ||
		closure.Policies[0] == nil || len(closure.Manifest.Roles) != 3 ||
		closure.Manifest.Roles[0].Role != "candidate" ||
		closure.Manifest.Roles[0].Variant != 5 ||
		closure.Manifest.Roles[0].SelectedProgram != "C5_R2" ||
		closure.Policies[0].Role != "CANDIDATE" ||
		closure.Policies[0].Variant != 5 {
		return failure("CSE3002", "C14 candidate C5_R2 authority drifted")
	}
	if err := validateCandidateSinkSourceShapeV1(closure.Template, closure.Policies[0]); err != nil {
		return err
	}
	return validateCandidateSinkRuleShapeV1(closure.Template)
}

func validateCandidateSinkSourceShapeV1(
	template *seccompc.Template,
	policy *seccompc.ResolvedPolicy,
) error {
	definition := findReceiptReadbackTemplateSourceV1(template, "C5_ADOPTION_TUPLES")
	actual := resolvedCandidateSinkSourceV1(policy, "C5_ADOPTION_TUPLES")
	if definition == nil || definition.Role != "CANDIDATE" ||
		definition.Producer != "CONTROL_SEAL" ||
		len(definition.CardinalityByVariant) != 8 ||
		definition.CardinalityByVariant[5] != 9 ||
		!sameReceiptReadbackSourceFieldsV1(
			definition.Fields,
			[]seccompc.SourceField{
				{ID: "ARG0", Width: 32},
				{ID: "ARG1", Width: 64},
				{ID: "ARG2", Width: 64},
				{ID: "ARG3", Width: 64},
				{ID: "ARG4", Width: 64},
				{ID: "ARG5", Width: 64},
			},
		) || actual == nil || len(actual.Rows) != 9 {
		return failure("CSE3002", "candidate adoption source shape drifted")
	}
	for variant, count := range definition.CardinalityByVariant {
		if variant != 5 && count != 0 {
			return failure("CSE3002", "candidate adoption source crosses roles")
		}
	}
	for index, row := range actual.Rows {
		value, err := parseReceiptReadbackU64V1(rowValueCandidateSinkV1(row))
		if err != nil || value != uint64(0x1000+index*6) {
			return failure("CSE3002", "candidate adoption source row %d drifted", index)
		}
	}
	return nil
}

func validateCandidateSinkRuleShapeV1(template *seccompc.Template) error {
	sequence := [...]uint32{72, 292, 3, 72, 3, 72, 292, 3, 72}
	for index, syscallNR := range sequence {
		id := fmt.Sprintf("C5_ADOPTION_TUPLES_%02d", index)
		rule := findReceiptReadbackTemplateRuleV1(template, id)
		if rule == nil || rule.Role != "CANDIDATE" ||
			rule.SyscallNR != fmt.Sprintf("%08x", syscallNR) ||
			rule.CallsiteID != id || len(rule.Tuples) != 1 ||
			len(rule.Relations) != 0 {
			return failure("CSE3002", "candidate adoption rule %s shape drifted", id)
		}
		tuple := rule.Tuples[0]
		if len(tuple.Variants) != 1 || tuple.Variants[0] != 5 || len(tuple.Args) != 6 ||
			!receiptReadbackSourceDomainV1(tuple.Args[0], "C5_ADOPTION_TUPLES", uint16(index), 0) {
			return failure("CSE3002", "candidate adoption rule %s source binding drifted", id)
		}
		var literals [6]uint64
		switch index {
		case 0, 3, 5, 8:
			literals[1] = 1
		case 1:
			literals[1], literals[2] = 199, 0x80000
		case 6:
			literals[1], literals[2] = 200, 0x80000
		}
		for field := 1; field < len(tuple.Args); field++ {
			if !candidateSinkLiteralDomainV1(tuple.Args[field], literals[field]) {
				return failure(
					"CSE3002",
					"candidate adoption rule %s argument %d drifted",
					id,
					field,
				)
			}
		}
	}
	return nil
}

func candidateSinkLiteralDomainV1(domain seccompc.Domain, value uint64) bool {
	return domain.Kind == "EXACT" &&
		domain.Value.Kind == "LITERAL" &&
		domain.Value.Value == fmt.Sprintf("%016x", value) &&
		domain.Value.SourceID == "" &&
		domain.Value.RowOrdinal == 0 &&
		domain.Value.FieldOrdinal == 0
}

func countCandidateManifestCallsiteV1(
	manifest *seccompc.CallsiteManifest,
	id string,
) int {
	if manifest == nil {
		return 0
	}
	count := 0
	for roleIndex, role := range manifest.Roles {
		for _, callsite := range role.Callsites {
			if callsite.ID == id {
				if roleIndex != 0 || role.Role != "candidate" {
					return -1
				}
				count++
			}
		}
	}
	return count
}

func resolvedCandidateSinkSourceV1(
	policy *seccompc.ResolvedPolicy,
	id string,
) *seccompc.ResolvedSource {
	if policy == nil {
		return nil
	}
	var result *seccompc.ResolvedSource
	for index := range policy.Sources {
		if policy.Sources[index].ID == id {
			if result != nil {
				return nil
			}
			result = &policy.Sources[index]
		}
	}
	return result
}

func rowValueCandidateSinkV1(row []string) string {
	if len(row) != 6 {
		return ""
	}
	return row[0]
}

package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
)

var candidateSinkCallsiteOracleSpecsV1 = [...]struct {
	id        string
	ordinal   uint32
	syscallNR uint32
}{
	{"C5_ADOPTION_TUPLES_00", 0, 72},
	{"C5_ADOPTION_TUPLES_00", 1, 72},
	{"C5_ADOPTION_TUPLES_01", 2, 292},
	{"C5_ADOPTION_TUPLES_02", 3, 3},
}

func TestCSE3002CandidateSinkCallsiteBindingV1ReplaysExactClosure(t *testing.T) {
	inputs, closure := candidateSinkCallsiteBindingFixtureV1(t)
	digests, err := ControlSealCandidateSinkCallsiteDigestsV1(closure, inputs)
	if err != nil {
		t.Fatal(err)
	}
	want := candidateSinkCallsiteOracleV1(t, closure, inputs)
	if digests != want || digests[0] == digests[1] {
		t.Fatal("candidate sink callsite digest preimage drifted")
	}

	reservation, adoption := candidateSinkCallsiteRecordsV1(t, closure, digests)
	if err := ValidateControlSealCandidateSinkCallsitesV1(
		closure,
		inputs,
		reservation,
		adoption,
	); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(*CandidatePrivateSinkReservationV2, *CandidateReceiptSinkAdoptionV2){
		"pre-prepare fcntl": func(value *CandidatePrivateSinkReservationV2, _ *CandidateReceiptSinkAdoptionV2) {
			value.PrePrepareFcntlCallsiteSHA256[0] ^= 1
		},
		"post-commit fcntl": func(_ *CandidatePrivateSinkReservationV2, value *CandidateReceiptSinkAdoptionV2) {
			value.PreDup3FcntlCallsiteSHA256[0] ^= 1
		},
		"dup3": func(_ *CandidatePrivateSinkReservationV2, value *CandidateReceiptSinkAdoptionV2) {
			value.Dup3CallsiteSHA256[0] ^= 1
		},
		"close": func(_ *CandidatePrivateSinkReservationV2, value *CandidateReceiptSinkAdoptionV2) {
			value.CloseSourceCallsiteSHA256[0] ^= 1
		},
		"program": func(_ *CandidatePrivateSinkReservationV2, value *CandidateReceiptSinkAdoptionV2) {
			value.CandidateProgramSHA256[0] ^= 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutatedReservation := reservation
			mutatedAdoption := adoption
			mutate(&mutatedReservation, &mutatedAdoption)
			if err := ValidateControlSealCandidateSinkCallsitesV1(
				closure,
				inputs,
				mutatedReservation,
				mutatedAdoption,
			); FailureCode(err) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}
}

func TestCSE3002CandidateSinkCallsiteBindingV1RejectsAmbiguousRows(t *testing.T) {
	var pristine candidateSinkCallsiteFixtureCopyV1
	var snapshot []byte
	for name, mutate := range map[string]func(*SeccompStaticClosureV8){
		"wrong selected program": func(value *SeccompStaticClosureV8) {
			value.Manifest.Roles[0].SelectedProgram = "C5_W2"
		},
		"cross role": func(value *SeccompStaticClosureV8) {
			callsite := resolvedManifestReceiptReadbackCallsiteV1(
				t,
				value.Manifest.Roles[0].Callsites,
				candidateSinkCallsiteOracleSpecsV1[0].id,
			)
			value.Manifest.Roles[1].Callsites = append(
				value.Manifest.Roles[1].Callsites,
				callsite,
			)
		},
		"repeated physical post ip": func(value *SeccompStaticClosureV8) {
			rows := value.Policies[0].Callsites
			first := resolvedReceiptReadbackCallsiteV1(t, rows, "C5_ADOPTION_TUPLES_00")
			second := resolvedReceiptReadbackCallsiteV1(t, rows, "C5_ADOPTION_TUPLES_01")
			second.PostIP = first.PostIP
		},
		"source cardinality": func(value *SeccompStaticClosureV8) {
			source := resolvedReceiptReadbackSourceV1(
				t,
				value.Policies[0].Sources,
				"C5_ADOPTION_TUPLES",
			)
			source.Rows = source.Rows[:8]
		},
		"source row": func(value *SeccompStaticClosureV8) {
			source := resolvedReceiptReadbackSourceV1(
				t,
				value.Policies[0].Sources,
				"C5_ADOPTION_TUPLES",
			)
			source.Rows[0][0] = "0000000000001001"
		},
		"fcntl command": func(value *SeccompStaticClosureV8) {
			rule := findReceiptReadbackTemplateRuleV1(value.Template, "C5_ADOPTION_TUPLES_00")
			rule.Tuples[0].Args[1].Value.Value = "0000000000000002"
		},
		"dup3 target": func(value *SeccompStaticClosureV8) {
			rule := findReceiptReadbackTemplateRuleV1(value.Template, "C5_ADOPTION_TUPLES_01")
			rule.Tuples[0].Args[1].Value.Value = "00000000000000c6"
		},
		"dup3 flags": func(value *SeccompStaticClosureV8) {
			rule := findReceiptReadbackTemplateRuleV1(value.Template, "C5_ADOPTION_TUPLES_01")
			rule.Tuples[0].Args[2].Value.Value = "0000000000000000"
		},
	} {
		t.Run(name, func(t *testing.T) {
			if snapshot == nil {
				pristine.Inputs, pristine.Closure = candidateSinkCallsiteBindingFixtureV1(t)
				raw, err := json.Marshal(pristine)
				if err != nil {
					t.Fatal(err)
				}
				snapshot = raw
			}
			fixture := pristine.clone(t, snapshot)
			mutate(&fixture.Closure)
			if _, err := ControlSealCandidateSinkCallsiteDigestsV1(
				fixture.Closure,
				fixture.Inputs,
			); FailureCode(err) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}
	if snapshot != nil {
		pristine.clone(t, snapshot) // Check isolation after the final row too.
	}
}

type candidateSinkCallsiteFixtureCopyV1 struct {
	Inputs  RuntimeInputBytesV14
	Closure SeccompStaticClosureV8
}

func (pristine candidateSinkCallsiteFixtureCopyV1) clone(
	t *testing.T, snapshot []byte,
) candidateSinkCallsiteFixtureCopyV1 {
	t.Helper()
	// Decode into a zero value so each row owns its slices, maps, and pointers.
	var copy candidateSinkCallsiteFixtureCopyV1
	if err := json.Unmarshal(snapshot, &copy); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pristine, copy) {
		t.Fatal("candidate sink fixture copy differs from the validated fixture")
	}
	return copy
}

func candidateSinkCallsiteBindingFixtureV1(
	t *testing.T,
) (RuntimeInputBytesV14, SeccompStaticClosureV8) {
	t.Helper()
	inputs := controlSealStaticSeccompFixtureV8(t)
	closure, err := ValidateSeccompStaticInputsV8(inputs)
	if err != nil {
		t.Fatal(err)
	}
	return inputs, closure
}

func candidateSinkCallsiteRecordsV1(
	t *testing.T,
	closure SeccompStaticClosureV8,
	digests [4][32]byte,
) (CandidatePrivateSinkReservationV2, CandidateReceiptSinkAdoptionV2) {
	t.Helper()
	reservation := CandidatePrivateSinkReservationV2{
		AttemptBindingSHA256:          staticDigestV8("attempt"),
		ExecutionGenerationID:         staticDigestV8("generation"),
		PrivateSinkFD:                 199,
		PrePrepareEBADF:               9,
		PrePrepareFcntlCallsiteSHA256: digests[0],
	}
	reservationSHA256, err := reservation.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	adoption := CandidateReceiptSinkAdoptionV2{
		AttemptBindingSHA256:         reservation.AttemptBindingSHA256,
		ExecutionGenerationID:        reservation.ExecutionGenerationID,
		PrivateSinkReservationSHA256: reservationSHA256,
		BootstrapCommitSHA256:        staticDigestV8("commit"),
		SinkObjectIdentitySHA256:     staticDigestV8("sink"),
		ReceiptSealReadbackSHA256:    staticDigestV8("readback"),
		CandidateProgramSHA256:       closure.FinalProgramSHA256["C5_R2"],
		PreDup3FcntlCallsiteSHA256:   digests[1],
		Dup3CallsiteSHA256:           digests[2],
		CloseSourceCallsiteSHA256:    digests[3],
		SourceFD:                     198,
		TargetFD:                     199,
		ExpectedEBADF:                9,
	}
	return reservation, adoption
}

func candidateSinkCallsiteOracleV1(
	t *testing.T,
	closure SeccompStaticClosureV8,
	inputs RuntimeInputBytesV14,
) [4][32]byte {
	t.Helper()
	programSHA := closure.FinalProgramSHA256["C5_R2"]
	manifestSHA := sha256.Sum256(inputs.CallsiteManifest)
	var result [4][32]byte
	for index, spec := range candidateSinkCallsiteOracleSpecsV1 {
		row := resolvedReceiptReadbackCallsiteV1(
			t,
			closure.Policies[0].Callsites,
			spec.id,
		)
		elfSHA, err := hex.DecodeString(row.ELFSHA256)
		if err != nil || len(elfSHA) != sha256.Size {
			t.Fatalf("decode %s ELF digest: %v", spec.id, err)
		}
		loadBias, err := strconv.ParseUint(row.LoadBias, 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		postIP, err := strconv.ParseUint(row.PostIP, 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.New()
		_, _ = digest.Write([]byte("tetra.control-seal.candidate-sink-callsite.v1\x00"))
		_, _ = digest.Write(programSHA[:])
		_, _ = digest.Write(manifestSHA[:])
		var u32 [4]byte
		binary.LittleEndian.PutUint32(u32[:], spec.ordinal)
		_, _ = digest.Write(u32[:])
		binary.LittleEndian.PutUint32(u32[:], spec.syscallNR)
		_, _ = digest.Write(u32[:])
		binary.LittleEndian.PutUint32(u32[:], uint32(len(spec.id)))
		_, _ = digest.Write(u32[:])
		_, _ = digest.Write([]byte(spec.id))
		_, _ = digest.Write(elfSHA)
		var u64 [8]byte
		binary.LittleEndian.PutUint64(u64[:], loadBias)
		_, _ = digest.Write(u64[:])
		binary.LittleEndian.PutUint64(u64[:], postIP)
		_, _ = digest.Write(u64[:])
		_, _ = digest.Write([]byte{0x0f, 0x05})
		copy(result[index][:], digest.Sum(nil))
	}
	return result
}

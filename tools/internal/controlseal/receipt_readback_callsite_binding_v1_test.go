package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"testing"

	"tetra_language/tools/internal/seccompc"
)

var receiptReadbackCallsiteOracleSpecsV1 = [...]struct {
	id        string
	ordinal   uint32
	syscallNR uint32
}{
	{"C7_RECEIPT_READBACK_BEFORE_FSTAT", 0, 5},
	{"C7_RECEIPT_READBACK_PREAD64", 1, 17},
	{"C7_RECEIPT_READBACK_AFTER_FSTAT", 2, 5},
	{"C7_RECEIPT_READBACK_GET_SEALS", 3, 72},
}

func TestCSE3002ReceiptReadbackCallsiteBindingV1ReplaysExactClosure(t *testing.T) {
	inputs, closure, record := receiptReadbackCallsiteBindingFixtureV1(t)
	if err := ValidateControlSealReceiptReadbackCallsitesV1(
		closure,
		inputs,
		record,
	); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(*ControlSealReceiptSealReadbackV2){
		"program digest": func(value *ControlSealReceiptSealReadbackV2) {
			value.C7R2ProgramSHA256[0] ^= 1
		},
		"manifest digest": func(value *ControlSealReceiptSealReadbackV2) {
			value.TerminalCallsiteManifestSHA256[0] ^= 1
		},
		"before fstat": func(value *ControlSealReceiptSealReadbackV2) {
			value.BeforeFstatCallsiteSHA256[0] ^= 1
		},
		"pread64": func(value *ControlSealReceiptSealReadbackV2) {
			value.Pread64CallsiteSHA256[0] ^= 1
		},
		"after fstat": func(value *ControlSealReceiptSealReadbackV2) {
			value.AfterFstatCallsiteSHA256[0] ^= 1
		},
		"seal readback": func(value *ControlSealReceiptSealReadbackV2) {
			value.SealReadbackCallsiteSHA256[0] ^= 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := record
			mutate(&mutated)
			if err := ValidateControlSealReceiptReadbackCallsitesV1(
				closure,
				inputs,
				mutated,
			); FailureCode(err) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}
}

func TestCSE3002ReceiptReadbackCallsiteBindingV1RejectsAmbiguousRows(t *testing.T) {
	for name, mutate := range map[string]func(*SeccompStaticClosureV8){
		"wrong selected program": func(value *SeccompStaticClosureV8) {
			value.Manifest.Roles[2].SelectedProgram = "C7_W2"
		},
		"cross role": func(value *SeccompStaticClosureV8) {
			callsite := resolvedManifestReceiptReadbackCallsiteV1(
				t,
				value.Manifest.Roles[2].Callsites,
				receiptReadbackCallsiteOracleSpecsV1[0].id,
			)
			value.Manifest.Roles[0].Callsites = append(
				value.Manifest.Roles[0].Callsites,
				callsite,
			)
		},
		"repeated post ip": func(value *SeccompStaticClosureV8) {
			rows := value.Policies[2].Callsites
			before := resolvedReceiptReadbackCallsiteV1(t, rows, receiptReadbackCallsiteOracleSpecsV1[0].id)
			pread := resolvedReceiptReadbackCallsiteV1(t, rows, receiptReadbackCallsiteOracleSpecsV1[1].id)
			pread.PostIP = before.PostIP
		},
		"missing F_GETFL": func(value *SeccompStaticClosureV8) {
			source := resolvedReceiptReadbackSourceV1(
				t,
				value.Policies[2].Sources,
				"C7_RECEIPT_READBACK_FCNTL_TUPLES",
			)
			source.Rows[0][1] = "0000000000000004"
		},
		"changed pread length": func(value *SeccompStaticClosureV8) {
			source := resolvedReceiptReadbackSourceV1(
				t,
				value.Policies[2].Sources,
				"C7_RECEIPT_READBACK_PREAD64_TUPLES",
			)
			source.Rows[0][2] = "000000000000009f"
		},
	} {
		t.Run(name, func(t *testing.T) {
			inputs, closure, record := receiptReadbackCallsiteBindingFixtureV1(t)
			mutate(&closure)
			if err := ValidateControlSealReceiptReadbackCallsitesV1(
				closure,
				inputs,
				record,
			); FailureCode(err) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}
}

func receiptReadbackCallsiteBindingFixtureV1(
	t *testing.T,
) (RuntimeInputBytesV8, SeccompStaticClosureV8, ControlSealReceiptSealReadbackV2) {
	t.Helper()
	inputs := controlSealStaticSeccompFixtureV8(t)
	closure, err := ValidateSeccompStaticInputsV8(inputs)
	if err != nil {
		t.Fatal(err)
	}
	digests := receiptReadbackCallsiteOracleV1(t, closure, inputs)
	record := receiptSealReadbackV2Fixture()
	record.C7R2ProgramSHA256 = closure.FinalProgramSHA256["C7_R2"]
	record.TerminalCallsiteManifestSHA256 = sha256.Sum256(inputs.CallsiteManifest)
	record.BeforeFstatCallsiteSHA256 = digests[0]
	record.Pread64CallsiteSHA256 = digests[1]
	record.AfterFstatCallsiteSHA256 = digests[2]
	record.SealReadbackCallsiteSHA256 = digests[3]
	return inputs, closure, record
}

func receiptReadbackCallsiteOracleV1(
	t *testing.T,
	closure SeccompStaticClosureV8,
	inputs RuntimeInputBytesV8,
) [4][32]byte {
	t.Helper()
	programSHA := closure.FinalProgramSHA256["C7_R2"]
	manifestSHA := sha256.Sum256(inputs.CallsiteManifest)
	var result [4][32]byte
	for index, spec := range receiptReadbackCallsiteOracleSpecsV1 {
		row := resolvedReceiptReadbackCallsiteV1(
			t,
			closure.Policies[2].Callsites,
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
		_, _ = digest.Write([]byte("tetra.control-seal.receipt-readback-callsite.v1\x00"))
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

func resolvedReceiptReadbackCallsiteV1(
	t *testing.T,
	rows []seccompc.ResolvedCallsite,
	id string,
) *seccompc.ResolvedCallsite {
	t.Helper()
	var result *seccompc.ResolvedCallsite
	for index := range rows {
		if rows[index].ID == id {
			if result != nil {
				t.Fatalf("duplicate resolved callsite %s", id)
			}
			result = &rows[index]
		}
	}
	if result == nil {
		t.Fatalf("resolved callsite %s is absent", id)
	}
	return result
}

func resolvedManifestReceiptReadbackCallsiteV1(
	t *testing.T,
	rows []seccompc.ManifestCallsite,
	id string,
) seccompc.ManifestCallsite {
	t.Helper()
	for _, row := range rows {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("manifest callsite %s is absent", id)
	return seccompc.ManifestCallsite{}
}

func resolvedReceiptReadbackSourceV1(
	t *testing.T,
	rows []seccompc.ResolvedSource,
	id string,
) *seccompc.ResolvedSource {
	t.Helper()
	for index := range rows {
		if rows[index].ID == id {
			return &rows[index]
		}
	}
	t.Fatalf("resolved source %s is absent", id)
	return nil
}

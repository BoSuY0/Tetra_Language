package remoteclosure

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func TestOutcomeV1RoundTripAndClosedFraming(t *testing.T) {
	fixture := sha256.Sum256([]byte("fixture"))
	environment := sha256.Sum256([]byte("environment"))
	result := sha256.Sum256([]byte("result"))
	outcome := OutcomeV1{
		Status: OutcomeAcceptV1, Kind: OutcomeRuleV1, ProgramID: 7,
		ResultTypeDigest: result, FixtureDigest: fixture, EnvironmentDigest: environment,
	}
	raw, err := outcome.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeOutcomeStreamV1(raw)
	if err != nil || len(decoded) != 1 || decoded[0].ProgramID != 7 {
		t.Fatalf("decode = %#v, %v", decoded, err)
	}
	mutations := []func([]byte){
		func(value []byte) { value[22] = 1 },
		func(value []byte) { value[144] ^= 1 },
		func(value []byte) { binary.BigEndian.PutUint64(value[136:144], 1) },
	}
	for index, mutate := range mutations {
		changed := append([]byte(nil), raw...)
		mutate(changed)
		if _, err := DecodeOutcomeStreamV1(changed); err == nil {
			t.Fatalf("mutation %d accepted", index)
		}
	}
}

func TestRejectOutcomeForbidsHarnessAndPayload(t *testing.T) {
	fixture := sha256.Sum256([]byte("fixture"))
	environment := sha256.Sum256([]byte("environment"))
	base := OutcomeV1{
		Status: OutcomeRejectV1, Kind: OutcomeReceiverV1,
		FailureClass:  FailureFramingV1,
		FixtureDigest: fixture, EnvironmentDigest: environment,
	}
	if _, err := base.MarshalBinary(); err != nil {
		t.Fatal(err)
	}
	base.FailureClass = FailureInternalHarnessV1
	if _, err := base.MarshalBinary(); err == nil {
		t.Fatal("internal harness class accepted as semantic rejection")
	}
	base.FailureClass = FailureFramingV1
	base.Body = []byte{1}
	if _, err := base.MarshalBinary(); err == nil {
		t.Fatal("reject body accepted")
	}
}

func TestStrictJSONRejectsDuplicateTrailingAndRemoteReference(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte(`{"a":1,"a":2}`),
		[]byte(`{"a":1} {"b":2}`),
	} {
		var value any
		if err := DecodeStrictJSONV1(raw, &value); err == nil {
			t.Fatalf("invalid JSON accepted: %s", raw)
		}
	}
	schema := map[string]any{"$ref": "https://example.invalid/schema"}
	if err := rejectExternalReferencesV1(schema, "#"); err == nil {
		t.Fatal("remote schema reference accepted")
	}
}

func TestCheckedArithmeticRejectsOverflow(t *testing.T) {
	if _, ok := checkedAddU64(math.MaxUint64, 1); ok {
		t.Fatal("addition overflow accepted")
	}
	if _, ok := checkedMulU64(math.MaxUint64, 2); ok {
		t.Fatal("multiplication overflow accepted")
	}
}

func TestGraphRootHandlesSCCAndMissingChild(t *testing.T) {
	a := sha256.Sum256([]byte("a"))
	b := sha256.Sum256([]byte("b"))
	nodes := []GraphNodeV1{
		{ID: "b", Digest: b, Children: []string{"a"}},
		{ID: "a", Digest: a, Children: []string{"b"}},
	}
	first, err := ComputeGraphRootV1(nodes)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ComputeGraphRootV1([]GraphNodeV1{nodes[1], nodes[0]})
	if err != nil || first != second || first == ([32]byte{}) {
		t.Fatalf("graph roots differ: %x %x %v", first, second, err)
	}
	invalidNodes := []GraphNodeV1{{ID: "a", Children: []string{"missing"}}}
	if _, err := ComputeGraphRootV1(invalidNodes); err == nil {
		t.Fatal("missing graph child accepted")
	}
}

func TestCaptureRejectsSymlinkAndHardlink(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 capture contract")
	}
	root := t.TempDir()
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("good.json")
	snapshot, err := CaptureAuthoritySetV1(root, []string{"good.json"})
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshot.VerifyGeneration(); err != nil {
		t.Fatal(err)
	}
	snapshot.Close()
	if err := os.Symlink("good.json", filepath.Join(root, "link.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := CaptureAuthoritySetV1(root, []string{"link.json"}); err == nil {
		t.Fatal("symlink accepted")
	}
	write("hard.json")
	hardPath := filepath.Join(root, "hard.json")
	secondHardPath := filepath.Join(root, "hard2.json")
	if err := os.Link(hardPath, secondHardPath); err != nil {
		t.Fatal(err)
	}
	if _, err := CaptureAuthoritySetV1(root, []string{"hard.json"}); err == nil {
		t.Fatal("hardlink accepted")
	}
}

func TestSealedDescriptorSetRoundTrip(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 capture contract")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "authority.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snapshot, err := CaptureAuthoritySetV1(root, []string{"authority.json"})
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	set, files, err := snapshot.DuplicateForChildV1()
	if err != nil {
		t.Fatal(err)
	}
	for index, file := range files {
		defer file.Close()
		fd, err := syscall.Dup(int(file.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		set.Entries[index].FD = fd
	}
	inherited, err := OpenInheritedSnapshotV1(set)
	if err != nil {
		t.Fatal(err)
	}
	defer inherited.Close()
	raw, err := inherited.Read("authority.json")
	if err != nil || string(raw) != "{}\n" {
		t.Fatalf("read=%q err=%v", raw, err)
	}
}

func TestFrozenCorpusExecutesCompletely(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 authority contract")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := CaptureAuthoritySetV1(root, AuthorityPathsV1)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	document, err := VerifyFixtureContractV1(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	interpreter, err := NewInterpreterV1(snapshot, document)
	if err != nil {
		t.Fatal(err)
	}
	stream, outcomes, err := interpreter.Run()
	if err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 357 || len(stream) != 357*OutcomeHeaderBytesV1 {
		t.Fatalf("outcomes=%d stream=%d", len(outcomes), len(stream))
	}
	positive, negative := 0, 0
	for _, outcome := range outcomes {
		if outcome.Status == OutcomeAcceptV1 {
			positive++
		} else {
			negative++
		}
	}
	if positive != 213 || negative != 144 {
		t.Fatalf("positive=%d negative=%d", positive, negative)
	}
	if err := ReceiverJoinV1(stream, append([]byte(nil), stream...)); err != nil {
		t.Fatal(err)
	}
	changed := append([]byte(nil), stream...)
	changed[len(changed)-1] ^= 1
	if err := ReceiverJoinV1(stream, changed); err == nil {
		t.Fatal("unequal receiver stream accepted")
	}
}

func TestFixtureSchemaRejectsMissingPositive(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	schemaRaw, err := os.ReadFile(filepath.Join(root, FixtureSchemaPathV1))
	if err != nil {
		t.Fatal(err)
	}
	documentRaw, err := os.ReadFile(filepath.Join(root, FixtureDocumentPathV1))
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(documentRaw, &document); err != nil {
		t.Fatal(err)
	}
	fixtures := document["fixtures"].([]any)
	document["fixtures"] = fixtures[1:]
	mutated, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CompileAndValidateFixtureDocumentV1(schemaRaw, mutated); err == nil {
		t.Fatal("missing positive fixture accepted")
	}
}

func TestClassifyFaultDoesNotTrustExpectedClass(t *testing.T) {
	fixture := FixtureV1{
		FixtureID: "V1F-99999", FaultAxis: "SURPLUS_FIELD",
		ExpectedFailureClass: FailureRuleVMV1,
	}
	failure, err := classifyFaultV1(fixture)
	if err != nil || failure != FailureJSONSchemaV1 {
		t.Fatalf("failure=%d err=%v", failure, err)
	}
	fixture.FaultAxis = "UNDECLARED_AXIS"
	if _, err := classifyFaultV1(fixture); err == nil {
		t.Fatal("unknown axis accepted")
	}
}

func TestFixtureCanonicalDigestIgnoresObjectKeyOrder(t *testing.T) {
	left, err := canonicalJSONV1(json.RawMessage(`{"b":2,"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	right, err := canonicalJSONV1(json.RawMessage(`{"a":1,"b":2}`))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(left, right) {
		t.Fatalf("canonical JSON differs: %s %s", left, right)
	}
}

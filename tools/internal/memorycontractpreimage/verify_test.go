package memorycontractpreimage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVerifyCurrentArchitectureDocuments(t *testing.T) {
	memory, execution := readArchitectureDocuments(t)
	report, err := VerifyDocuments(memory, execution)
	if err != nil {
		t.Fatalf("VerifyDocuments() error = %v", err)
	}
	if got, want := len(report.Leaves), 21; got != want {
		t.Fatalf("verified leaf count = %d, want %d", got, want)
	}
	if got, want := report.FullProviderSymbols, 18; got != want {
		t.Fatalf("full-provider symbol count = %d, want %d", got, want)
	}
}

func TestVerifyRejectsMutatedPreimages(t *testing.T) {
	memory, execution := readArchitectureDocuments(t)
	mutations := []struct {
		name string
		fn   func([]byte, []byte) ([]byte, []byte, error)
		want string
	}{
		{
			name: "stale payload digest",
			fn: func(memory, execution []byte) ([]byte, []byte, error) {
				return mutateAuthorityDigest(memory, "tetra.memory.language.source-api.v1"), execution, nil
			},
			want: "stale payload_sha256",
		},
		{
			name: "stale preimage bytes",
			fn: func(memory, execution []byte) ([]byte, []byte, error) {
				return mutatePreimageByte(memory, "tetra.memory.language.source-api.v1"), execution, nil
			},
			want: "stale payload_sha256",
		},
		{
			name: "duplicate leaf",
			fn: func(memory, execution []byte) ([]byte, []byte, error) {
				block, err := authoritySpan(memory, "tetra.memory.language.source-api.v1")
				if err != nil {
					return nil, nil, err
				}
				return append(append([]byte(nil), memory...), block...), execution, nil
			},
			want: "duplicate authority identity",
		},
		{
			name: "missing leaf",
			fn: func(memory, execution []byte) ([]byte, []byte, error) {
				return removeAuthoritySpan(memory, "tetra.call-abi.linux-x64.v3"), execution, nil
			},
			want: "missing authority identity",
		},
		{
			name: "wrong leaf order",
			fn: func(memory, execution []byte) ([]byte, []byte, error) {
				return swapAuthoritySpans(
					memory,
					"tetra.memory.language.source-api.v1",
					"tetra.memory.language.physical-abi.v1",
				), execution, nil
			},
			want: "authority identity order differs",
		},
		{
			name: "missing final LF",
			fn: func(memory, execution []byte) ([]byte, []byte, error) {
				return bytes.TrimSuffix(memory, []byte{'\n'}), execution, nil
			},
			want: "final LF is required",
		},
	}

	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			mutatedMemory, mutatedExecution, err := tc.fn(memory, execution)
			if err != nil {
				t.Fatalf("mutation setup: %v", err)
			}
			_, err = VerifyDocuments(mutatedMemory, mutatedExecution)
			if err == nil {
				t.Fatal("VerifyDocuments() accepted mutated documents")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("VerifyDocuments() error = %q, want substring %q", err, tc.want)
			}
		})
	}
}

func TestVerifyRejectsRehashedStaleSymbolDigest(t *testing.T) {
	memory, execution := readArchitectureDocuments(t)
	mutatedExecution := mutateRegistrySemanticsWithFreshAuthority(execution)
	_, err := VerifyDocuments(memory, mutatedExecution)
	if err == nil {
		t.Fatal(
			"VerifyDocuments() accepted a stale symbol digest with a refreshed " +
				"registry authority digest",
		)
	}
	if !strings.Contains(err.Error(), "stale contract digest") {
		t.Fatalf("VerifyDocuments() error = %q, want stale contract digest", err)
	}
}

func readArchitectureDocuments(t *testing.T) ([]byte, []byte) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller() failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	memory, err := os.ReadFile(filepath.Join(root, DefaultMemoryLanguagePath))
	if err != nil {
		t.Fatalf("read %s: %v", DefaultMemoryLanguagePath, err)
	}
	execution, err := os.ReadFile(filepath.Join(root, DefaultExecutionKernelPath))
	if err != nil {
		t.Fatalf("read %s: %v", DefaultExecutionKernelPath, err)
	}
	return memory, execution
}

func authoritySpan(raw []byte, identity string) ([]byte, error) {
	start, end, err := authoritySpanOffsets(raw, identity)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), raw[start:end]...), nil
}

func removeAuthoritySpan(raw []byte, identity string) []byte {
	start, end, err := authoritySpanOffsets(raw, identity)
	if err != nil {
		panic(err)
	}
	return append(append([]byte(nil), raw[:start]...), raw[end:]...)
}

func swapAuthoritySpans(raw []byte, first, second string) []byte {
	firstStart, firstEnd, err := authoritySpanOffsets(raw, first)
	if err != nil {
		panic(err)
	}
	secondStart, secondEnd, err := authoritySpanOffsets(raw, second)
	if err != nil {
		panic(err)
	}
	if firstStart > secondStart {
		firstStart, firstEnd, secondStart, secondEnd = secondStart, secondEnd, firstStart, firstEnd
	}
	result := make([]byte, 0, len(raw))
	result = append(result, raw[:firstStart]...)
	result = append(result, raw[secondStart:secondEnd]...)
	result = append(result, raw[firstEnd:secondStart]...)
	result = append(result, raw[firstStart:firstEnd]...)
	result = append(result, raw[secondEnd:]...)
	return result
}

func mutateAuthorityDigest(raw []byte, identity string) []byte {
	start, _, err := authoritySpanOffsets(raw, identity)
	if err != nil {
		panic(err)
	}
	marker := []byte("payload_sha256=")
	relative := bytes.Index(raw[start:], marker)
	if relative < 0 {
		panic("payload digest marker not found")
	}
	position := start + relative + len(marker)
	result := append([]byte(nil), raw...)
	if result[position] == '0' {
		result[position] = '1'
	} else {
		result[position] = '0'
	}
	return result
}

func mutatePreimageByte(raw []byte, identity string) []byte {
	start, _, err := authoritySpanOffsets(raw, identity)
	if err != nil {
		panic(err)
	}
	marker := []byte("scalar_source_sha256=")
	relative := bytes.Index(raw[start:], marker)
	if relative < 0 {
		panic("source digest marker not found")
	}
	position := start + relative + len(marker)
	result := append([]byte(nil), raw...)
	if result[position] == '0' {
		result[position] = '1'
	} else {
		result[position] = '0'
	}
	return result
}

func mutateRegistrySemanticsWithFreshAuthority(raw []byte) []byte {
	identity := "tetra.memrt.ordered-provider-symbol-registry.v1"
	start, end, err := authoritySpanOffsets(raw, identity)
	if err != nil {
		panic(err)
	}
	opening := []byte("```text\n")
	bodyStart := start + len(opening)
	closeRelative := bytes.Index(raw[bodyStart:end], []byte("```\n"))
	if closeRelative < 0 {
		panic("registry closing fence not found")
	}
	bodyEnd := bodyStart + closeRelative
	result := append([]byte(nil), raw...)
	semanticsMarker := []byte("mmap(NULL,size,PROT_NONE,MAP_PRIVATE|MAP_ANONYMOUS,-1,0)")
	semanticsRelative := bytes.Index(result[bodyStart:bodyEnd], semanticsMarker)
	if semanticsRelative < 0 {
		panic("registry semantics not found")
	}
	result[bodyStart+semanticsRelative] = 'n'
	body := result[bodyStart:bodyEnd]
	bodyDigest := sha256.Sum256(body)
	newDigest := hex.EncodeToString(bodyDigest[:])
	payloadMarker := []byte("payload_sha256=")
	payloadRelative := bytes.Index(result[start:end], payloadMarker)
	if payloadRelative < 0 {
		panic("registry payload digest not found")
	}
	payloadStart := start + payloadRelative + len(payloadMarker)
	copy(result[payloadStart:payloadStart+len(newDigest)], newDigest)
	return result
}

func authoritySpanOffsets(raw []byte, identity string) (int, int, error) {
	needle := []byte("```text\nschema=" + identity + "\n")
	start := bytes.Index(raw, needle)
	if start < 0 {
		return 0, 0, &testMutationError{message: "opening fence not found"}
	}
	markerRelative := bytes.Index(raw[start:], []byte("<!-- TETRA-AUTHORITY-DIGEST-V1\n"))
	if markerRelative < 0 {
		return 0, 0, &testMutationError{message: "authority marker not found"}
	}
	marker := start + markerRelative
	terminatorRelative := bytes.Index(raw[marker:], []byte("-->\n"))
	if terminatorRelative < 0 {
		return 0, 0, &testMutationError{message: "authority terminator not found"}
	}
	end := marker + terminatorRelative + len("-->\n")
	return start, end, nil
}

type testMutationError struct {
	message string
}

func (e *testMutationError) Error() string {
	return e.message
}

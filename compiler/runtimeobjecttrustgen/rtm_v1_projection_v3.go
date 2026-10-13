package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
)

// RTMV1ProjectionKindV3 is restricted to the two generated RTM v1 Go inputs.
// It does not change the frozen RTM v1 record grammar or binary manifest.
const RTMV1ProjectionKindV3 uint16 = 14

const (
	rtmLinuxSourceV3  = "repo/compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go"
	rtmDenialSourceV3 = "repo/compiler/internal/runtimeobjecttrust/generated_denials_v1.go"
)

// ProjectRTMV1GeneratedSourceV3 masks only the hexadecimal digits of digests
// that depend on the V2 generated output. Length and all other bytes are kept.
// It is a hash projection, not authority to accept the masked values. The full
// source binding must also pass ValidateRTMV1GeneratedBindingV3.
func ProjectRTMV1GeneratedSourceV3(identity string, raw []byte) ([]byte, error) {
	projected, _, err := projectRTMV1GeneratedSourceV3(identity, raw)
	return projected, err
}

func readProjectedSourceV3(root, identity string) ([]byte, error) {
	path := filepath.Join(root, identity[len("repo/"):])
	if err := standaloneStaticRejectSymlinksV2(path); err != nil {
		return nil, err
	}
	before, err := os.Stat(path)
	if err != nil || !before.Mode().IsRegular() {
		return nil, fmt.Errorf("RTM projection V3: nonregular source: %s", identity)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	after, err := os.Stat(path)
	if err != nil || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return nil, fmt.Errorf("RTM projection V3: source changed during read: %s", identity)
	}
	return ProjectRTMV1GeneratedSourceV3(identity, raw)
}

func projectRTMV1GeneratedSourceV3(identity string, raw []byte) ([]byte, []int, error) {
	if identity != rtmLinuxSourceV3 && identity != rtmDenialSourceV3 {
		return nil, nil, fmt.Errorf("RTM projection V3: unknown source identity %q", identity)
	}
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, identity, raw, parser.SkipObjectResolution)
	if err != nil || file.Name.Name != "runtimeobjecttrust" {
		return nil, nil, fmt.Errorf("RTM projection V3: generated Go shape: %v", err)
	}
	projected := bytes.Clone(raw)
	var positions []int
	seen := make(map[string]bool)
	mask := func(value ast.Expr, length, first, end int) error {
		literal, ok := value.(*ast.CompositeLit)
		if !ok || len(literal.Elts) < length || first < 0 || end > len(literal.Elts) {
			return fmt.Errorf("RTM projection V3: byte-array extent changed")
		}
		for index, element := range literal.Elts {
			integer, ok := element.(*ast.BasicLit)
			if !ok || integer.Kind != token.INT || len(integer.Value) != 4 ||
				integer.Value[:2] != "0x" {
				return fmt.Errorf("RTM projection V3: noncanonical byte literal")
			}
			for _, digit := range integer.Value[2:] {
				if !(digit >= '0' && digit <= '9' || digit >= 'a' && digit <= 'f') {
					return fmt.Errorf("RTM projection V3: noncanonical byte digit")
				}
			}
			if index >= first && index < end {
				at := set.Position(integer.Pos()).Offset + 2
				if at < 2 || at+2 > len(raw) || string(raw[at-2:at+2]) != integer.Value {
					return fmt.Errorf("RTM projection V3: literal source position changed")
				}
				projected[at], projected[at+1] = '0', '0'
				positions = append(positions, at, at+1)
			}
		}
		return nil
	}
	header := func(value ast.Expr) error {
		if err := mask(value, 192, 64, 96); err != nil {
			return err
		}
		return mask(value, 192, 160, 192)
	}
	denials := func(value ast.Expr, digest bool) error {
		literal, ok := value.(*ast.CompositeLit)
		if !ok || len(literal.Elts) != 4 {
			return fmt.Errorf("RTM projection V3: denial map extent changed")
		}
		for index, element := range literal.Elts {
			pair, ok := element.(*ast.KeyValueExpr)
			if !ok {
				return fmt.Errorf("RTM projection V3: denial map row changed")
			}
			key, ok := pair.Key.(*ast.Ident)
			if !ok || key.Name != targetGoNameV1(denialTargetOrderV1()[index]) {
				return fmt.Errorf("RTM projection V3: denial target order changed")
			}
			array, ok := pair.Value.(*ast.CompositeLit)
			want := 192
			if digest {
				want = 32
			}
			if !ok || len(array.Elts) != want {
				return fmt.Errorf("RTM projection V3: denial byte extent changed")
			}
			if digest {
				if err := mask(pair.Value, 32, 0, 32); err != nil {
					return err
				}
			} else if err := header(pair.Value); err != nil {
				return err
			}
		}
		return nil
	}
	for _, declaration := range file.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok || general.Tok != token.VAR {
			continue
		}
		for _, specification := range general.Specs {
			value, ok := specification.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
				return nil, nil, fmt.Errorf("RTM projection V3: generated variable shape changed")
			}
			name := value.Names[0].Name
			selected := false
			if identity == rtmLinuxSourceV3 {
				switch name {
				case "embeddedLinuxX64ManifestBytesV1":
					selected, err = true, header(value.Values[0])
				case "embeddedLinuxX64ManifestDigestV1",
					"embeddedLinuxX64GeneratorSourceDigestV1", "embeddedLinuxX64ProducerSetDigestV1":
					array, ok := value.Values[0].(*ast.CompositeLit)
					if !ok || len(array.Elts) != 32 {
						return nil, nil, fmt.Errorf("RTM projection V3: digest extent changed")
					}
					selected, err = true, mask(value.Values[0], 32, 0, 32)
				}
			} else {
				switch name {
				case "embeddedDenialManifestBytesV1":
					selected, err = true, denials(value.Values[0], false)
				case "embeddedDenialManifestDigestsV1":
					selected, err = true, denials(value.Values[0], true)
				}
			}
			if err != nil {
				return nil, nil, err
			}
			if selected {
				if seen[name] {
					return nil, nil, fmt.Errorf("RTM projection V3: duplicate masked variable")
				}
				seen[name] = true
			}
		}
	}
	wantVariables, wantPositions := 4, 320
	if identity == rtmDenialSourceV3 {
		wantVariables, wantPositions = 2, 768
	}
	if len(seen) != wantVariables || len(positions) != wantPositions {
		return nil, nil, fmt.Errorf("RTM projection V3: incomplete digest coverage")
	}
	return projected, positions, nil
}

// ValidateRTMV1GeneratedBindingV3 verifies every generated byte against the
// existing V1 construction. That construction hashes the complete current V2
// output in its source closures, without this projection or any skipped byte.
func ValidateRTMV1GeneratedBindingV3(root string) error {
	bundle, err := BuildBundleV1(root)
	if err != nil {
		return fmt.Errorf("RTM projection V3: rebuild full V1 binding: %w", err)
	}
	linux, err := RenderLinuxGoV1(bundle)
	if err != nil {
		return err
	}
	denials, err := RenderDenialsGoV1(bundle)
	if err != nil {
		return err
	}
	for _, input := range []struct {
		identity string
		want     []byte
	}{{rtmLinuxSourceV3, linux}, {rtmDenialSourceV3, denials}} {
		path := filepath.Join(root, input.identity[len("repo/"):])
		if err := standaloneStaticRejectSymlinksV2(path); err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := validateRTMV1GeneratedSourceV3(input.identity, raw, input.want); err != nil {
			return err
		}
	}
	return nil
}

func validateRTMV1GeneratedSourceV3(identity string, raw, expected []byte) error {
	if !bytes.Equal(raw, expected) {
		return fmt.Errorf("RTM projection V3: full V1 construction mismatch: %s", identity)
	}
	return nil
}

func projectStandaloneRTMV1ClosureV3(
	root string,
	closure StandaloneStaticClosureV2,
) (StandaloneStaticClosureV2, error) {
	if err := ValidateRTMV1GeneratedBindingV3(root); err != nil {
		return StandaloneStaticClosureV2{}, err
	}
	for _, records := range [][]SourceRecordV1{closure.ProducerRecords, closure.LinkerRecords} {
		seen := make(map[string]bool)
		for index, record := range records {
			if record.Path != rtmLinuxSourceV3 && record.Path != rtmDenialSourceV3 {
				continue
			}
			if record.Kind != 1 {
				return StandaloneStaticClosureV2{}, fmt.Errorf("RTM projection V3: source kind changed")
			}
			path := filepath.Join(root, record.Path[len("repo/"):])
			raw, err := os.ReadFile(path)
			if err != nil || uint64(len(raw)) != record.Bytes || sha256.Sum256(raw) != record.Digest {
				return StandaloneStaticClosureV2{}, fmt.Errorf("RTM projection V3: source changed after read")
			}
			projected, err := ProjectRTMV1GeneratedSourceV3(record.Path, raw)
			if err != nil {
				return StandaloneStaticClosureV2{}, err
			}
			records[index].Kind = RTMV1ProjectionKindV3
			records[index].Digest = sha256.Sum256(projected)
			seen[record.Path] = true
		}
		if len(seen) != 2 {
			return StandaloneStaticClosureV2{}, fmt.Errorf("RTM projection V3: both source rows required")
		}
	}
	return closure, nil
}

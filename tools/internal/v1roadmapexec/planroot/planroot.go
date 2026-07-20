// Package planroot implements the active P40 successor projection bound by
// PlanAuthorityProjectionV3 in the execution-kernel v2 schema.
package planroot

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	ProjectedOutputIndex = 5
	ExcludedOutputIndex  = 16
	projectedField       = "plan_authority_sha256"
	contentRootDomain    = "tetra-roadmap-plan-content-root-v3\x00"
	planAuthorityDomain  = "tetra-roadmap-plan-authority-v4\x00"
	maxPathBytes         = 4096
	maxProjectedBytes    = 16 * 1024 * 1024
)

var activeRowOrder = [...]string{
	"docs/contracts/release/v1-roadmap-authority-registry.v1.json",
	"docs/contracts/release/v1-roadmap-output-content-registry.v1.json",
	"docs/contracts/release/v1-roadmap-proof-modules.v1.json",
	"docs/contracts/release/v1-roadmap-proof-cases.v1.json",
	"docs/contracts/release/v1-roadmap-invalidation-dag.v1.json",
	"docs/contracts/release/v1-external-capabilities.v1.json",
	"docs/contracts/release/v1-roadmap-task-graph.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-io.json",
	"docs/contracts/release/v1-roadmap-task-io.v1.json",
	"docs/contracts/release/v1-roadmap-evidence-contracts.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-map.json",
	"docs/contracts/release/v1-roadmap-coverage.v2.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-matrix.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/dependency-dag.md",
	"docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
}

// ActivePaths returns a defensive copy of the active V3 row order. The
// authority projection cannot be changed through exported mutable state.
func ActivePaths() []string {
	return append([]string(nil), activeRowOrder[:]...)
}

type Row struct {
	Path  string
	Bytes []byte
}

type ProjectedRow struct {
	Path            string
	ProjectedLength uint64
	ProjectedSHA256 [32]byte
}

type Result struct {
	RowCount      int
	Rows          []ProjectedRow
	ContentRoot   [32]byte
	PlanAuthority [32]byte
}

func Finalize(rows []Row) ([]Row, Result, error) {
	if err := validateRows(rows); err != nil {
		return nil, Result{}, err
	}
	object, err := decodeProjectedObject(rows[ProjectedOutputIndex-1].Bytes, false)
	if err != nil {
		return nil, Result{}, err
	}
	if _, exists := object[projectedField]; exists {
		return nil, Result{}, errors.New("PLAN_PROJECTION_REINSERT_MISMATCH: projected field already exists")
	}
	if containsProjectedField(object, true) {
		return nil, Result{}, errors.New("PLAN_PROJECTION_FIELD_NESTED: projected field is nested")
	}
	projected, err := canonicalObject(object)
	if err != nil {
		return nil, Result{}, err
	}
	result, err := compute(rows, projected)
	if err != nil {
		return nil, Result{}, err
	}
	object[projectedField] = hex.EncodeToString(result.PlanAuthority[:])
	finalBytes, err := canonicalObject(object)
	if err != nil {
		return nil, Result{}, err
	}
	finalRows := cloneRows(rows)
	finalRows[ProjectedOutputIndex-1].Bytes = finalBytes
	verified, err := Verify(finalRows)
	if err != nil {
		return nil, Result{}, err
	}
	if verified.ContentRoot != result.ContentRoot || verified.PlanAuthority != result.PlanAuthority {
		return nil, Result{}, errors.New("PLAN_PROJECTION_REINSERT_MISMATCH: reprojection changed roots")
	}
	return finalRows, result, nil
}

func Verify(rows []Row) (Result, error) {
	if err := validateRows(rows); err != nil {
		return Result{}, err
	}
	object, err := decodeProjectedObject(rows[ProjectedOutputIndex-1].Bytes, true)
	if err != nil {
		return Result{}, err
	}
	rawField, exists := object[projectedField]
	if !exists {
		return Result{}, errors.New("PLAN_PROJECTION_FIELD_MISSING: top-level plan authority is absent")
	}
	field, ok := rawField.(string)
	if !ok || len(field) != 64 || strings.ToLower(field) != field {
		return Result{}, errors.New("PLAN_PROJECTION_FIELD_MISSING: plan authority is not lower-hex SHA-256")
	}
	if _, err := hex.DecodeString(field); err != nil {
		return Result{}, errors.New("PLAN_PROJECTION_FIELD_MISSING: plan authority is not lower-hex SHA-256")
	}
	delete(object, projectedField)
	if containsProjectedField(object, true) {
		return Result{}, errors.New("PLAN_PROJECTION_FIELD_NESTED: projected field is nested")
	}
	projected, err := canonicalObject(object)
	if err != nil {
		return Result{}, err
	}
	result, err := compute(rows, projected)
	if err != nil {
		return Result{}, err
	}
	if field != hex.EncodeToString(result.PlanAuthority[:]) {
		return Result{}, errors.New("PLAN_PROJECTION_ROOT_MISMATCH: embedded plan authority differs")
	}
	return result, nil
}

func validateRows(rows []Row) error {
	if len(rows) != len(activeRowOrder) {
		return fmt.Errorf("PLAN_PROJECTION_OUTPUT_SET_MISMATCH: got %d rows, want %d", len(rows), len(activeRowOrder))
	}
	for index, expected := range activeRowOrder {
		if rows[index].Path != expected {
			return fmt.Errorf("PLAN_PROJECTION_ORDER_MISMATCH: row %d is %q, want %q", index+1, rows[index].Path, expected)
		}
		if len(rows[index].Path) == 0 || len(rows[index].Path) > maxPathBytes || strings.HasPrefix(rows[index].Path, "/") || strings.Contains(rows[index].Path, "//") {
			return fmt.Errorf("PLAN_PROJECTION_ORDER_MISMATCH: invalid path %q", rows[index].Path)
		}
		for _, component := range strings.Split(rows[index].Path, "/") {
			if component == "." || component == ".." || component == "" {
				return fmt.Errorf("PLAN_PROJECTION_ORDER_MISMATCH: invalid component in %q", rows[index].Path)
			}
		}
	}
	return nil
}

func decodeProjectedObject(input []byte, requireCanonical bool) (map[string]any, error) {
	if len(input) > maxProjectedBytes {
		return nil, errors.New("PLAN_PROJECTION_OUTPUT_SET_MISMATCH: projected output exceeds 16 MiB")
	}
	jcs, err := canonical.Canonicalize(input)
	if err != nil {
		return nil, fmt.Errorf("PLAN_PROJECTION_DUPLICATE_KEY: %w", err)
	}
	if requireCanonical && !bytes.Equal(input, jcs) {
		return nil, errors.New("PLAN_PROJECTION_NON_CANONICAL: projected output is not exact RFC 8785")
	}
	var object map[string]any
	if err := json.Unmarshal(jcs, &object); err != nil || object == nil {
		return nil, errors.New("PLAN_PROJECTION_OUTPUT_SET_MISMATCH: projected output is not an object")
	}
	return object, nil
}

func canonicalObject(object map[string]any) ([]byte, error) {
	encoded, err := json.Marshal(object)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(encoded)
}

func containsProjectedField(value any, root bool) bool {
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			if key == projectedField && !root {
				return true
			}
			if containsProjectedField(child, false) {
				return true
			}
		}
	case []any:
		for _, child := range value {
			if containsProjectedField(child, false) {
				return true
			}
		}
	}
	return false
}

func compute(rows []Row, projected []byte) (Result, error) {
	result := Result{RowCount: len(rows), Rows: make([]ProjectedRow, 0, len(rows))}
	preimage := make([]byte, 0, 128)
	preimage = append(preimage, []byte(contentRootDomain)...)
	var count [2]byte
	binary.BigEndian.PutUint16(count[:], uint16(len(rows)))
	preimage = append(preimage, count[:]...)
	for index, row := range rows {
		content := row.Bytes
		if index == ProjectedOutputIndex-1 {
			content = projected
		}
		digest := sha256.Sum256(content)
		result.Rows = append(result.Rows, ProjectedRow{Path: row.Path, ProjectedLength: uint64(len(content)), ProjectedSHA256: digest})
		var pathLength [4]byte
		binary.BigEndian.PutUint32(pathLength[:], uint32(len(row.Path)))
		preimage = append(preimage, pathLength[:]...)
		preimage = append(preimage, row.Path...)
		var contentLength [8]byte
		binary.BigEndian.PutUint64(contentLength[:], uint64(len(content)))
		preimage = append(preimage, contentLength[:]...)
		preimage = append(preimage, digest[:]...)
	}
	result.ContentRoot = sha256.Sum256(preimage)
	authorityPreimage := append([]byte(planAuthorityDomain), result.ContentRoot[:]...)
	result.PlanAuthority = sha256.Sum256(authorityPreimage)
	return result, nil
}

// ValidateAuthoritySchema binds the executable projection constants to the
// active PlanAuthorityProjectionV3 definition instead of trusting a duplicate
// hard-coded inventory.
func ValidateAuthoritySchema(repoRoot string) error {
	const schemaPath = "docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json"
	input, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(schemaPath)))
	if err != nil {
		return fmt.Errorf("read active projection schema: %w", err)
	}
	strict, err := canonical.Canonicalize(input)
	if err != nil {
		return fmt.Errorf("canonicalize active projection schema: %w", err)
	}
	var schema struct {
		Definitions map[string]json.RawMessage `json:"$defs"`
	}
	if err := json.Unmarshal(strict, &schema); err != nil {
		return fmt.Errorf("decode active projection schema: %w", err)
	}
	raw, ok := schema.Definitions["PlanAuthorityProjectionV3"]
	if !ok {
		return errors.New("active projection schema lacks PlanAuthorityProjectionV3")
	}
	var definition struct {
		Properties struct {
			ContentRootDomain struct {
				Const string `json:"const"`
			} `json:"content_root_domain"`
			PlanAuthorityDomain struct {
				Const string `json:"const"`
			} `json:"plan_authority_domain"`
			RowCount struct {
				Const int `json:"const"`
			} `json:"row_count"`
			RowOrder struct {
				Const []string `json:"const"`
			} `json:"row_order"`
			ProjectedOutputIndex struct {
				Const int `json:"const"`
			} `json:"projected_output_index"`
			ProjectedField struct {
				Const string `json:"const"`
			} `json:"projected_field"`
			ExcludedOutputIndex struct {
				Const int `json:"const"`
			} `json:"excluded_output_index"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &definition); err != nil {
		return fmt.Errorf("decode PlanAuthorityProjectionV3: %w", err)
	}
	properties := definition.Properties
	if properties.ContentRootDomain.Const != contentRootDomain || properties.PlanAuthorityDomain.Const != planAuthorityDomain {
		return errors.New("active projection domain constants differ from PlanAuthorityProjectionV3")
	}
	if properties.RowCount.Const != len(activeRowOrder) || !reflect.DeepEqual(properties.RowOrder.Const, activeRowOrder[:]) {
		return errors.New("active projection row inventory differs from PlanAuthorityProjectionV3")
	}
	if properties.ProjectedOutputIndex.Const != ProjectedOutputIndex || properties.ProjectedField.Const != projectedField || properties.ExcludedOutputIndex.Const != ExcludedOutputIndex {
		return errors.New("active projection indices or field differ from PlanAuthorityProjectionV3")
	}
	return nil
}

func cloneRows(rows []Row) []Row {
	cloned := make([]Row, len(rows))
	for index, row := range rows {
		cloned[index] = Row{Path: row.Path, Bytes: append([]byte(nil), row.Bytes...)}
	}
	return cloned
}

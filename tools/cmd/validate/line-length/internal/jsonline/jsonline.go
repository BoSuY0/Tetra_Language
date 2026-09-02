// Package jsonline classifies JSON documents and indivisible scalar lines for
// the line-length validator.
package jsonline

import (
	"bytes"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

// ClassifyDocument reports whether raw is strict JSON and whether it is the
// exact RFC 8785 representation of that JSON value.
func ClassifyDocument(raw []byte, rel string) (valid bool, canonicalDocument bool) {
	if !strings.EqualFold(filepath.Ext(rel), ".json") {
		return false, false
	}
	encoded, err := canonical.Canonicalize(raw)
	if err != nil {
		return false, false
	}
	return true, bytes.Equal(raw, encoded)
}

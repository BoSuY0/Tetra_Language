// Package toonlegacy contains the migration-only reader for Tetra's historical TOON dialect.
package toonlegacy

import (
	"bytes"
	"fmt"
	"strings"

	"tetra_language/internal/toon"
)

// Convert rewrites known historical Tetra list-item syntax and emits canonical TOON v3.3.
func Convert(raw []byte) ([]byte, error) {
	normalized, err := normalizeKnownDialect(raw)
	if err != nil {
		return nil, err
	}
	decoderOptions := toon.DefaultDecoderOptions()
	decoderOptions.Mode = toon.DecodeLenient
	jsonData, err := toon.ConvertTOONToJSON(normalized, decoderOptions)
	if err != nil {
		return nil, fmt.Errorf("legacy TOON is damaged or ambiguous: %w", err)
	}
	canonical, err := toon.ConvertJSONToTOON(jsonData, toon.DefaultEncoderOptions())
	if err != nil {
		return nil, err
	}
	if _, err := toon.ConvertTOONToJSON(canonical, toon.DefaultDecoderOptions()); err != nil {
		return nil, fmt.Errorf("migrated TOON failed strict v3.3 validation: %w", err)
	}
	return canonical, nil
}

func normalizeKnownDialect(raw []byte) ([]byte, error) {
	if !bytes.Equal(bytes.ToValidUTF8(raw, nil), raw) {
		return nil, fmt.Errorf("legacy TOON contains invalid UTF-8")
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for index := 0; index < len(lines); index++ {
		line := strings.TrimRight(lines[index], " \t")
		trimmed := strings.TrimSpace(line)
		if trimmed != "-" {
			out = append(out, line)
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if index+1 >= len(lines) {
			out = append(out, line)
			continue
		}
		next := strings.TrimRight(lines[index+1], " \t")
		nextIndent := len(next) - len(strings.TrimLeft(next, " "))
		if nextIndent != indent+2 || !strings.Contains(strings.TrimSpace(next), ":") {
			out = append(out, line)
			continue
		}
		out = append(out, strings.Repeat(" ", indent)+"- "+strings.TrimSpace(next))
		index++
	}
	return []byte(strings.TrimRight(strings.Join(out, "\n"), "\n")), nil
}

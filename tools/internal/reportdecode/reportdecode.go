package reportdecode

import (
	"bytes"
	"fmt"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/internal/toon"
)

func DecodeStrict(raw []byte, out any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return fmt.Errorf("empty report")
	}
	if trimmed[0] == '{' || trimmed[0] == '[' {
		return decodeStrictJSON(trimmed, out)
	}
	jsonData, err := toon.ConvertTOONToJSON(trimmed, toon.DefaultDecoderOptions())
	if err != nil {
		return fmt.Errorf("invalid TOON: %w", err)
	}
	return decodeStrictJSON(jsonData, out)
}

func DecodeStrictFormat(raw []byte, format string, out any) error {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "auto":
		return DecodeStrict(raw, out)
	case "json":
		return decodeStrictJSON(bytes.TrimSpace(raw), out)
	case "toon":
		jsonData, err := toon.ConvertTOONToJSON(
			bytes.TrimSpace(raw),
			toon.DefaultDecoderOptions(),
		)
		if err != nil {
			return fmt.Errorf("invalid TOON: %w", err)
		}
		return decodeStrictJSON(jsonData, out)
	default:
		return fmt.Errorf("unsupported report format %q", format)
	}
}

func decodeStrictJSON(raw []byte, out any) error {
	return strictjson.Decode(raw, out, strictjson.DefaultLimits())
}

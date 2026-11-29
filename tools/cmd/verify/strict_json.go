package main

import (
	"errors"
	"io"

	"tetra_language/internal/strictjson"
)

// decodeJSON retains the extensible schemas and unbounded inputs of the old readers.
func decodeJSON(raw []byte, value any) error {
	return strictjson.DecodeExtensible(raw, value, strictjson.UnlimitedLimits())
}

func decodeBoundedJSON(reader io.Reader, limit int64, value any, closed bool) error {
	raw, err := io.ReadAll(io.LimitReader(reader, limit))
	if err != nil {
		return err
	}
	if closed {
		return strictjson.Decode(raw, value, strictjson.UnlimitedLimits())
	}
	return decodeJSON(raw, value)
}

// decodeJSONObjects reads the sequence of JSON objects emitted by go list -json.
func decodeJSONObjects[T any](raw []byte) ([]T, error) {
	var result []T
	for len(raw) != 0 {
		for len(raw) != 0 && (raw[0] == ' ' || raw[0] == '\t' ||
			raw[0] == '\n' || raw[0] == '\r') {
			raw = raw[1:]
		}
		if len(raw) == 0 {
			break
		}
		if len(raw) >= 4 && string(raw[:4]) == "null" {
			var value T
			result = append(result, value)
			raw = raw[4:]
			continue
		}
		if raw[0] != '{' {
			return nil, errors.New("expected JSON object in Go package list")
		}
		depth, end := 0, -1
		quoted, escaped := false, false
		for i, c := range raw {
			if quoted {
				if escaped {
					escaped = false
				} else if c == '\\' {
					escaped = true
				} else if c == '"' {
					quoted = false
				}
				continue
			}
			switch c {
			case '"':
				quoted = true
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
			if depth == 0 {
				end = i + 1
				break
			}
		}
		if end < 0 {
			return nil, io.ErrUnexpectedEOF
		}
		var value T
		if err := decodeJSON(raw[:end], &value); err != nil {
			return nil, err
		}
		result = append(result, value)
		raw = raw[end:]
	}
	return result, nil
}

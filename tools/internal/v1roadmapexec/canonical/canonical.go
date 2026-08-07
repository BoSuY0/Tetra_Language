// Package canonical implements the closed RFC 8785 JSON profile used by the
// Tetra v1 roadmap execution kernel.
package canonical

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	MaxInputBytes = 16 * 1024 * 1024
	maxDepth      = 256
)

// Canonicalize parses one strict JSON value, rejects duplicate keys at every
// depth, and returns its RFC 8785 representation without a trailing newline.
func Canonicalize(input []byte) ([]byte, error) {
	return CanonicalizeBounded(input, MaxInputBytes)
}

// CanonicalizeBounded applies the same closed RFC 8785 profile with a caller-
// selected finite byte ceiling. Large schema-authorized artifacts use this
// route instead of weakening the default execution-kernel limit.
func CanonicalizeBounded(input []byte, maxInputBytes int) ([]byte, error) {
	if maxInputBytes <= 0 {
		return nil, errors.New("canonical JSON byte limit must be positive")
	}
	if len(input) > maxInputBytes {
		return nil, fmt.Errorf("canonical JSON exceeds %d bytes", maxInputBytes)
	}
	if !utf8.Valid(input) {
		return nil, errors.New("canonical JSON is not valid UTF-8")
	}
	if err := validateStringTokens(input); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.UseNumber()
	value, err := decodeValue(decoder, 0)
	if err != nil {
		return nil, err
	}
	if token, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("canonical JSON has trailing token %v", token)
		}
		return nil, fmt.Errorf("canonical JSON trailing data: %w", err)
	}
	output := make([]byte, 0, len(input))
	return appendCanonical(output, value)
}

func decodeValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("canonical JSON exceeds depth %d", maxDepth)
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("canonical JSON parse: %w", err)
	}
	switch value := token.(type) {
	case json.Delim:
		switch value {
		case '{':
			object := make(map[string]any)
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, fmt.Errorf("canonical JSON object key: %w", err)
				}
				key, ok := keyToken.(string)
				if !ok {
					return nil, errors.New("canonical JSON object key is not a string")
				}
				if _, exists := object[key]; exists {
					return nil, fmt.Errorf("canonical JSON duplicate key %q", key)
				}
				child, err := decodeValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				object[key] = child
			}
			end, err := decoder.Token()
			if err != nil || end != json.Delim('}') {
				return nil, errors.New("canonical JSON object is not closed")
			}
			return object, nil
		case '[':
			array := make([]any, 0)
			for decoder.More() {
				child, err := decodeValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				array = append(array, child)
			}
			end, err := decoder.Token()
			if err != nil || end != json.Delim(']') {
				return nil, errors.New("canonical JSON array is not closed")
			}
			return array, nil
		default:
			return nil, fmt.Errorf("canonical JSON has unexpected delimiter %q", value)
		}
	case json.Number, string, bool, nil:
		return value, nil
	default:
		return nil, fmt.Errorf("canonical JSON has unsupported token %T", token)
	}
}

func appendCanonical(output []byte, value any) ([]byte, error) {
	switch value := value.(type) {
	case nil:
		return append(output, "null"...), nil
	case bool:
		if value {
			return append(output, "true"...), nil
		}
		return append(output, "false"...), nil
	case string:
		return appendJSONString(output, value), nil
	case json.Number:
		number, err := formatNumber(string(value))
		if err != nil {
			return nil, err
		}
		return append(output, number...), nil
	case []any:
		output = append(output, '[')
		for index, child := range value {
			if index != 0 {
				output = append(output, ',')
			}
			var err error
			output, err = appendCanonical(output, child)
			if err != nil {
				return nil, err
			}
		}
		return append(output, ']'), nil
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(left, right int) bool {
			return compareUTF16(keys[left], keys[right]) < 0
		})
		output = append(output, '{')
		for index, key := range keys {
			if index != 0 {
				output = append(output, ',')
			}
			output = appendJSONString(output, key)
			output = append(output, ':')
			var err error
			output, err = appendCanonical(output, value[key])
			if err != nil {
				return nil, err
			}
		}
		return append(output, '}'), nil
	default:
		return nil, fmt.Errorf("canonical JSON cannot encode %T", value)
	}
}

func compareUTF16(left, right string) int {
	a := utf16.Encode([]rune(left))
	b := utf16.Encode([]rune(right))
	for index := 0; index < len(a) && index < len(b); index++ {
		if a[index] < b[index] {
			return -1
		}
		if a[index] > b[index] {
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

func appendJSONString(output []byte, value string) []byte {
	const hexDigits = "0123456789abcdef"
	output = append(output, '"')
	for _, r := range value {
		switch r {
		case '"', '\\':
			output = append(output, '\\', byte(r))
		case '\b':
			output = append(output, `\b`...)
		case '\t':
			output = append(output, `\t`...)
		case '\n':
			output = append(output, `\n`...)
		case '\f':
			output = append(output, `\f`...)
		case '\r':
			output = append(output, `\r`...)
		default:
			if r < 0x20 {
				output = append(output, '\\', 'u', '0', '0', hexDigits[byte(r)>>4], hexDigits[byte(r)&0x0f])
			} else {
				output = utf8.AppendRune(output, r)
			}
		}
	}
	return append(output, '"')
}

func formatNumber(text string) (string, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
		return "", fmt.Errorf("canonical JSON number %q is outside binary64", text)
	}
	if value == 0 {
		return "0", nil
	}
	abs := math.Abs(value)
	if abs >= 1e-6 && abs < 1e21 {
		return strconv.FormatFloat(value, 'f', -1, 64), nil
	}
	formatted := strconv.FormatFloat(value, 'e', -1, 64)
	mantissa, exponent, ok := strings.Cut(formatted, "e")
	if !ok {
		return "", fmt.Errorf("canonical JSON number %q has no exponent", text)
	}
	sign := ""
	if strings.HasPrefix(exponent, "+") || strings.HasPrefix(exponent, "-") {
		sign, exponent = exponent[:1], exponent[1:]
	}
	exponent = strings.TrimLeft(exponent, "0")
	if exponent == "" {
		exponent = "0"
	}
	return mantissa + "e" + sign + exponent, nil
}

func validateStringTokens(input []byte) error {
	for index := 0; index < len(input); index++ {
		if input[index] != '"' {
			continue
		}
		index++
		for ; index < len(input); index++ {
			current := input[index]
			if current == '"' {
				break
			}
			if current < 0x20 {
				return errors.New("canonical JSON string contains an unescaped control byte")
			}
			if current >= utf8.RuneSelf {
				_, size := utf8.DecodeRune(input[index:])
				if size == 1 {
					return errors.New("canonical JSON string contains invalid UTF-8")
				}
				index += size - 1
				continue
			}
			if current != '\\' {
				continue
			}
			index++
			if index >= len(input) {
				return errors.New("canonical JSON string has a truncated escape")
			}
			if strings.ContainsRune(`"\/bfnrt`, rune(input[index])) {
				continue
			}
			if input[index] != 'u' || index+4 >= len(input) {
				return errors.New("canonical JSON string has an invalid escape")
			}
			first, ok := parseHex16(input[index+1 : index+5])
			if !ok {
				return errors.New("canonical JSON string has a malformed Unicode escape")
			}
			index += 4
			if first >= 0xd800 && first <= 0xdbff {
				if index+6 >= len(input) || input[index+1] != '\\' || input[index+2] != 'u' {
					return errors.New("canonical JSON string has an unpaired high surrogate")
				}
				second, ok := parseHex16(input[index+3 : index+7])
				if !ok || second < 0xdc00 || second > 0xdfff {
					return errors.New("canonical JSON string has an invalid surrogate pair")
				}
				index += 6
			} else if first >= 0xdc00 && first <= 0xdfff {
				return errors.New("canonical JSON string has an unpaired low surrogate")
			}
		}
		if index >= len(input) || input[index] != '"' {
			return errors.New("canonical JSON string is not closed")
		}
	}
	return nil
}

func parseHex16(input []byte) (uint16, bool) {
	if len(input) != 4 {
		return 0, false
	}
	var value uint16
	for _, current := range input {
		value <<= 4
		switch {
		case current >= '0' && current <= '9':
			value |= uint16(current - '0')
		case current >= 'a' && current <= 'f':
			value |= uint16(current-'a') + 10
		case current >= 'A' && current <= 'F':
			value |= uint16(current-'A') + 10
		default:
			return 0, false
		}
	}
	return value, true
}

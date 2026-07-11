// Package strictjson provides bounded RFC 8259 preflight validation and typed decoding.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

type Limits struct {
	MaxInputBytes  int
	MaxDepth       int
	MaxArrayItems  int
	MaxObjectKeys  int
	MaxValues      int
	MaxStringBytes int
	unlimited      bool
}

func UnlimitedLimits() Limits { return Limits{unlimited: true} }

func DefaultLimits() Limits {
	return Limits{
		MaxInputBytes:  64 << 20,
		MaxDepth:       256,
		MaxArrayItems:  1_000_000,
		MaxObjectKeys:  100_000,
		MaxValues:      2_000_000,
		MaxStringBytes: 16 << 20,
	}
}

type validator struct {
	limits Limits
	values int
}

func Validate(raw []byte, limits Limits) error {
	if limits.unlimited {
		limits = Limits{unlimited: true}
	} else if limits == (Limits{}) {
		limits = DefaultLimits()
	}
	if limits.MaxInputBytes > 0 && len(raw) > limits.MaxInputBytes {
		return fmt.Errorf("strict JSON input limit exceeded")
	}
	if err := ValidateEncoding(raw); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	v := validator{limits: limits}
	if err := v.value(decoder, 0); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("strict JSON contains multiple top-level values")
		}
		return err
	}
	return nil
}

// ValidateEncoding rejects invalid UTF-8 and non-scalar Unicode escape sequences.
func ValidateEncoding(raw []byte) error {
	if !utf8.Valid(raw) {
		return fmt.Errorf("strict JSON contains invalid UTF-8")
	}
	return validateUnicodeEscapes(raw)
}

func validateUnicodeEscapes(raw []byte) error {
	inString := false
	for index := 0; index < len(raw); index++ {
		switch raw[index] {
		case '"':
			inString = !inString
		case '\\':
			if !inString || index+1 >= len(raw) {
				continue
			}
			index++
			if raw[index] != 'u' {
				continue
			}
			if index+4 >= len(raw) {
				return fmt.Errorf("strict JSON has truncated Unicode escape")
			}
			first, ok := hex4(raw[index+1 : index+5])
			if !ok {
				return fmt.Errorf("strict JSON has invalid Unicode escape")
			}
			index += 4
			if first >= 0xD800 && first <= 0xDBFF {
				if index+6 >= len(raw) || raw[index+1] != '\\' || raw[index+2] != 'u' {
					return fmt.Errorf("strict JSON has lone high surrogate")
				}
				second, ok := hex4(raw[index+3 : index+7])
				if !ok || second < 0xDC00 || second > 0xDFFF {
					return fmt.Errorf("strict JSON has invalid surrogate pair")
				}
				index += 6
			} else if first >= 0xDC00 && first <= 0xDFFF {
				return fmt.Errorf("strict JSON has lone low surrogate")
			}
		}
	}
	return nil
}

func hex4(raw []byte) (uint16, bool) {
	if len(raw) != 4 {
		return 0, false
	}
	var value uint16
	for _, current := range raw {
		value <<= 4
		switch {
		case current >= '0' && current <= '9':
			value += uint16(current - '0')
		case current >= 'a' && current <= 'f':
			value += uint16(current-'a') + 10
		case current >= 'A' && current <= 'F':
			value += uint16(current-'A') + 10
		default:
			return 0, false
		}
	}
	return value, true
}

func Decode(raw []byte, output any, limits Limits) error {
	if err := Validate(raw, limits); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(output)
}

func (v *validator) value(decoder *json.Decoder, depth int) error {
	if v.limits.MaxDepth > 0 && depth > v.limits.MaxDepth {
		return fmt.Errorf("strict JSON depth limit exceeded")
	}
	v.values++
	if v.limits.MaxValues > 0 && v.values > v.limits.MaxValues {
		return fmt.Errorf("strict JSON value limit exceeded")
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch token := token.(type) {
	case string:
		if v.limits.MaxStringBytes > 0 && len(token) > v.limits.MaxStringBytes {
			return fmt.Errorf("strict JSON string limit exceeded")
		}
	case json.Delim:
		switch token {
		case '[':
			count := 0
			for decoder.More() {
				count++
				if v.limits.MaxArrayItems > 0 && count > v.limits.MaxArrayItems {
					return fmt.Errorf("strict JSON array item limit exceeded")
				}
				if err := v.value(decoder, depth+1); err != nil {
					return err
				}
			}
			closing, err := decoder.Token()
			if err != nil || closing != json.Delim(']') {
				return fmt.Errorf("invalid strict JSON array: %w", err)
			}
		case '{':
			seen := make(map[string]struct{})
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return fmt.Errorf("strict JSON object key is not a string")
				}
				if v.limits.MaxStringBytes > 0 && len(key) > v.limits.MaxStringBytes {
					return fmt.Errorf("strict JSON string limit exceeded")
				}
				if _, duplicate := seen[key]; duplicate {
					return fmt.Errorf("strict JSON duplicate key %q", key)
				}
				seen[key] = struct{}{}
				if v.limits.MaxObjectKeys > 0 && len(seen) > v.limits.MaxObjectKeys {
					return fmt.Errorf("strict JSON object key limit exceeded")
				}
				if err := v.value(decoder, depth+1); err != nil {
					return err
				}
			}
			closing, err := decoder.Token()
			if err != nil || closing != json.Delim('}') {
				return fmt.Errorf("invalid strict JSON object: %w", err)
			}
		default:
			return fmt.Errorf("unexpected strict JSON delimiter %q", token)
		}
	}
	return nil
}

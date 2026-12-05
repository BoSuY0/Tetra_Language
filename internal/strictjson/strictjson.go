// Package strictjson provides bounded RFC 8259 preflight validation and typed decoding.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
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

func effectiveLimits(limits Limits) Limits {
	if limits.unlimited {
		return Limits{unlimited: true}
	}
	if limits == (Limits{}) {
		return DefaultLimits()
	}
	return limits
}

type validator struct {
	limits Limits
	values int
}

var ErrMultipleTopLevelValues = errors.New("strict JSON contains multiple top-level values")

// Decoder preserves the familiar Decoder.Decode shape for migrated call sites
// while applying strict preflight once to the complete byte slice.
type Decoder struct {
	decoder       *json.Decoder
	validationErr error
}

func NewDecoder(raw []byte, limits Limits) *Decoder {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return &Decoder{
		decoder:       decoder,
		validationErr: Validate(raw, limits),
	}
}

func (d *Decoder) Decode(output any) error {
	if d.validationErr != nil {
		return d.validationErr
	}
	return d.decoder.Decode(output)
}

func (d *Decoder) More() bool {
	return d.validationErr == nil && d.decoder.More()
}

// Stream decodes consecutive JSON documents. The caller bounds the input
// reader before construction. Limits apply to each document.
type Stream struct {
	decoder *json.Decoder
	limits  Limits
}

func NewStream(input io.Reader, limits Limits) *Stream {
	return &Stream{decoder: json.NewDecoder(input), limits: limits}
}

func (s *Stream) Next() (json.RawMessage, error) {
	var frame json.RawMessage
	if err := s.decoder.Decode(&frame); err != nil {
		return nil, err
	}
	if err := Validate(frame, s.limits); err != nil {
		return nil, err
	}
	return frame, nil
}

func (s *Stream) Decode(output any) error {
	frame, err := s.Next()
	if err != nil {
		return err
	}
	return decodeClosed(frame, output)
}

func Validate(raw []byte, limits Limits) error {
	limits = effectiveLimits(limits)
	if limits.MaxInputBytes > 0 && len(raw) > limits.MaxInputBytes {
		return fmt.Errorf("strict JSON input limit exceeded")
	}
	if err := ValidateEncoding(raw); err != nil {
		return err
	}
	if scanAccepts(raw, limits) {
		return nil
	}
	return validateTokens(raw, limits)
}

// validateTokens walks raw token by token. It defines which inputs are strict
// JSON and words every error; limits must be effective limits.
func validateTokens(raw []byte, limits Limits) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	v := validator{limits: limits}
	if err := v.value(decoder, 0); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return ErrMultipleTopLevelValues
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
	return decodeClosed(raw, output)
}

func decodeClosed(raw []byte, output any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(output)
}

// DecodeUseNumber applies closed-schema strict decoding while preserving every
// generic JSON number as json.Number for exact canonical re-encoding.
func DecodeUseNumber(raw []byte, output any, limits Limits) error {
	if err := Validate(raw, limits); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	return decoder.Decode(output)
}

// DecodeExtensibleUseNumber applies bounded RFC 8259 preflight validation,
// preserves generic numbers as json.Number, and permits unknown fields.
func DecodeExtensibleUseNumber(raw []byte, output any, limits Limits) error {
	if err := Validate(raw, limits); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return decoder.Decode(output)
}

// DecodeExtensible applies the same bounded RFC 8259 preflight as Decode while
// allowing unknown fields in typed destinations intended as extensible schemas.
func DecodeExtensible(raw []byte, output any, limits Limits) error {
	if err := Validate(raw, limits); err != nil {
		return err
	}
	return json.Unmarshal(raw, output)
}

// DecodeFile bounds the file read before applying closed-schema typed decoding.
func DecodeFile(path string, output any, limits Limits) error {
	raw, err := readFile(path, limits)
	if err != nil {
		return err
	}
	return Decode(raw, output, limits)
}

// DecodeExtensibleFile bounds the file read before applying extensible-schema
// typed decoding.
func DecodeExtensibleFile(path string, output any, limits Limits) error {
	raw, err := readFile(path, limits)
	if err != nil {
		return err
	}
	return DecodeExtensible(raw, output, limits)
}

func readFile(path string, limits Limits) ([]byte, error) {
	limits = effectiveLimits(limits)
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var reader io.Reader = file
	if limits.MaxInputBytes > 0 {
		readLimit := int64(limits.MaxInputBytes)
		if readLimit < math.MaxInt64 {
			readLimit++
		}
		reader = io.LimitReader(file, readLimit)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if limits.MaxInputBytes > 0 && len(raw) > limits.MaxInputBytes {
		return nil, fmt.Errorf("strict JSON input limit exceeded")
	}
	return raw, nil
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
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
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
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			if err != nil || closing != json.Delim(']') {
				return fmt.Errorf("invalid strict JSON array: %w", err)
			}
		case '{':
			seen := make(map[string]struct{})
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					if errors.Is(err, io.EOF) {
						return io.ErrUnexpectedEOF
					}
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
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			if err != nil || closing != json.Delim('}') {
				return fmt.Errorf("invalid strict JSON object: %w", err)
			}
		default:
			return fmt.Errorf("unexpected strict JSON delimiter %q", token)
		}
	}
	return nil
}

package toon

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"tetra_language/internal/strictjson"
)

// Marshal encodes a host value using the canonical TOON v3.3 defaults.
func Marshal(input any) ([]byte, error) {
	return MarshalWithOptions(input, DefaultEncoderOptions())
}

// MarshalWithOptions encodes a host value using the supplied TOON v3.3 options.
func MarshalWithOptions(input any, opts EncoderOptions) ([]byte, error) {
	opts = normalizeEncoderOptions(opts)
	ordered, err := normalizeHostValue(input, opts.Limits)
	if err != nil {
		return nil, err
	}
	return encodeDocumentV33(ordered, opts)
}

// Unmarshal decodes strict TOON v3.3 into a Go value.
func Unmarshal(data []byte, output any) error {
	return UnmarshalWithOptions(data, output, DefaultDecoderOptions())
}

// UnmarshalWithOptions decodes TOON v3.3 into a Go value.
func UnmarshalWithOptions(data []byte, output any, opts DecoderOptions) error {
	raw, err := ConvertTOONToJSON(data, opts)
	if err != nil {
		return err
	}
	return strictjson.DecodeExtensible(raw, output, strictjson.DefaultLimits())
}

// ConvertJSONToTOON converts one strict JSON value to canonical TOON v3.3.
func ConvertJSONToTOON(data []byte, opts EncoderOptions) ([]byte, error) {
	opts = normalizeEncoderOptions(opts)
	ordered, err := parseOrderedJSON(data, opts.Limits)
	if err != nil {
		return nil, err
	}
	return encodeDocumentV33(ordered, opts)
}

// ConvertTOONToJSON converts TOON v3.3 to compact JSON.
func ConvertTOONToJSON(data []byte, opts DecoderOptions) ([]byte, error) {
	opts = normalizeDecoderOptions(opts)
	ordered, err := parseDocumentV33(data, opts)
	if err != nil {
		return nil, err
	}
	raw, err := appendJSON(nil, ordered)
	if err != nil {
		return nil, err
	}
	if opts.Limits.MaxOutputBytes > 0 && len(raw) > opts.Limits.MaxOutputBytes {
		return nil, toonError(CodeLimitOutput, 0, 0, "maximum JSON output size exceeded")
	}
	return raw, nil
}

func validJSONNumber(number string) bool {
	if number == "" {
		return false
	}
	decoder := json.NewDecoder(strings.NewReader(number))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return false
	}
	if _, ok := decoded.(json.Number); !ok {
		return false
	}
	return errors.Is(decoder.Decode(&struct{}{}), io.EOF)
}

func toonError(code string, line, column int, message string) error {
	return &Error{Code: code, Line: line, Column: column, Message: message}
}

func unsupportedValueError(input any, err error) error {
	return toonError(CodeUnsupportedValue, 0, 0, fmt.Sprintf("unsupported host value %T: %v", input, err))
}

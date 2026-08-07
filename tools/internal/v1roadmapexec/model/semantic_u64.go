package model

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

type codedError struct {
	code    string
	message string
}

func (err *codedError) Error() string { return err.code + ": " + err.message }
func (err *codedError) Code() string  { return err.code }

// ErrorCode returns the closed diagnostic code carried by err.
func ErrorCode(err error) string {
	if err == nil {
		return ""
	}
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		return coded.Code()
	}
	return ""
}

// SemanticU64 is the P41 full-range unsigned-64 value. Its JSON ABI is a
// canonical decimal string; binary preimages use exactly eight big-endian bytes.
type SemanticU64 uint64

func ParseSemanticU64(text string) (SemanticU64, error) {
	if text == "" {
		return 0, &codedError{"JCS_U64_LEXICAL_INVALID", "empty decimal string"}
	}
	if len(text) > 20 {
		return 0, &codedError{"JCS_U64_OVERFLOW", "decimal string exceeds 20 bytes"}
	}
	if len(text) > 1 && text[0] == '0' {
		return 0, &codedError{"JCS_U64_LEADING_ZERO", "positive values cannot have a leading zero"}
	}
	var value uint64
	for index := 0; index < len(text); index++ {
		current := text[index]
		if current < '0' || current > '9' {
			return 0, &codedError{"JCS_U64_LEXICAL_INVALID", fmt.Sprintf("invalid byte at offset %d", index)}
		}
		digit := uint64(current - '0')
		if value > (^uint64(0)-digit)/10 {
			return 0, &codedError{"JCS_U64_OVERFLOW", "decimal value exceeds uint64"}
		}
		value = value*10 + digit
	}
	return SemanticU64(value), nil
}

func (value SemanticU64) String() string { return strconv.FormatUint(uint64(value), 10) }

func (value SemanticU64) MarshalJSON() ([]byte, error) {
	return json.Marshal(value.String())
}

func (value *SemanticU64) UnmarshalJSON(input []byte) error {
	if value == nil {
		return &codedError{"JCS_U64_TYPE_INVALID", "nil SemanticU64 receiver"}
	}
	if len(input) < 2 || input[0] != '"' || input[len(input)-1] != '"' {
		return &codedError{"JCS_U64_TYPE_INVALID", "semantic unsigned-64 JSON value must be a string"}
	}
	var text string
	if err := json.Unmarshal(input, &text); err != nil {
		return &codedError{"JCS_U64_LEXICAL_INVALID", err.Error()}
	}
	parsed, err := ParseSemanticU64(text)
	if err != nil {
		return err
	}
	*value = parsed
	return nil
}

func (value SemanticU64) Binary() [8]byte {
	var output [8]byte
	binary.BigEndian.PutUint64(output[:], uint64(value))
	return output
}

func ParseSemanticU64Binary(input []byte) (SemanticU64, error) {
	if len(input) != 8 {
		return 0, &codedError{"JCS_U64_BINARY_WIDTH_MISMATCH", fmt.Sprintf("got %d bytes, want 8", len(input))}
	}
	return SemanticU64(binary.BigEndian.Uint64(input)), nil
}

package toon

import "fmt"

const (
	CodeInvalidScalar       = "TOON_PARSE_INVALID_SCALAR"
	CodeInvalidUTF8         = "TOON_PARSE_INVALID_UTF8"
	CodeMultipleTopLevel    = "TOON_PARSE_MULTIPLE_TOP_LEVEL"
	CodeDuplicateKey        = "TOON_PARSE_DUPLICATE_KEY"
	CodeBadArrayLength      = "TOON_PARSE_BAD_ARRAY_LENGTH"
	CodeRowCountMismatch    = "TOON_PARSE_ROW_COUNT_MISMATCH"
	CodeColumnCountMismatch = "TOON_PARSE_COLUMN_COUNT_MISMATCH"
	CodeMalformedDocument   = "TOON_PARSE_INDENT"
	CodeInvalidOption       = "TOON_INVALID_OPTION"
	CodeUnsupportedValue    = "TOON_ENCODE_UNSUPPORTED_VALUE"
	CodeCycle               = "TOON_ENCODE_CYCLE"
	CodeLimitInput          = "TOON_LIMIT_INPUT"
	CodeLimitOutput         = "TOON_LIMIT_OUTPUT"
	CodeLimitDepth          = "TOON_LIMIT_DEPTH"
	CodeLimitArrayItems     = "TOON_LIMIT_ARRAY_ITEMS"
	CodeLimitObjectKeys     = "TOON_LIMIT_OBJECT_KEYS"
	CodeLimitValues         = "TOON_LIMIT_VALUES"
	CodeLimitLine           = "TOON_LIMIT_LINE"
	CodeLimitString         = "TOON_LIMIT_STRING"
)

type Error struct {
	Code    string
	Line    int
	Column  int
	Message string
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s at %d:%d: %s", e.Code, e.Line, e.Column, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

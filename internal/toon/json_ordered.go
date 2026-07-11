package toon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"tetra_language/internal/strictjson"
)

func parseOrderedJSON(raw []byte, limits Limits) (value, error) {
	if limits.MaxInputBytes > 0 && len(raw) > limits.MaxInputBytes {
		return value{}, toonError(CodeLimitInput, 0, 0, "maximum input size exceeded")
	}
	if err := strictjson.ValidateEncoding(raw); err != nil {
		return value{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	counter := 0
	result, err := decodeOrderedJSONValue(decoder, 0, limits, &counter)
	if err != nil {
		return value{}, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return value{}, toonError(CodeUnsupportedValue, 0, 0, "multiple JSON values")
		}
		return value{}, err
	}
	return result, nil
}

func decodeOrderedJSONValue(decoder *json.Decoder, depth int, limits Limits, counter *int) (value, error) {
	if limits.MaxDepth > 0 && depth > limits.MaxDepth {
		return value{}, toonError(CodeLimitDepth, 0, 0, "maximum JSON depth exceeded")
	}
	(*counter)++
	if limits.MaxValues > 0 && *counter > limits.MaxValues {
		return value{}, toonError(CodeLimitValues, 0, 0, "maximum value count exceeded")
	}
	token, err := decoder.Token()
	if err != nil {
		return value{}, err
	}
	switch token := token.(type) {
	case nil:
		return value{kind: nullKind}, nil
	case bool:
		return value{kind: boolKind, bool: token}, nil
	case string:
		if limits.MaxStringBytes > 0 && len(token) > limits.MaxStringBytes {
			return value{}, toonError(CodeLimitString, 0, 0, "maximum string size exceeded")
		}
		return value{kind: stringKind, string: token}, nil
	case json.Number:
		if !validJSONNumber(token.String()) {
			return value{}, toonError(CodeInvalidScalar, 0, 0, "invalid JSON number")
		}
		return value{kind: numberKind, number: token.String()}, nil
	case json.Delim:
		switch token {
		case '[':
			items := make([]value, 0)
			for decoder.More() {
				if limits.MaxArrayLen > 0 && len(items) >= limits.MaxArrayLen {
					return value{}, toonError(CodeLimitArrayItems, 0, 0, "maximum array length exceeded")
				}
				item, err := decodeOrderedJSONValue(decoder, depth+1, limits, counter)
				if err != nil {
					return value{}, err
				}
				items = append(items, item)
			}
			if end, err := decoder.Token(); err != nil || end != json.Delim(']') {
				return value{}, fmt.Errorf("invalid JSON array")
			}
			return value{kind: arrayKind, array: items}, nil
		case '{':
			members := make([]member, 0)
			seen := make(map[string]struct{})
			for decoder.More() {
				nameToken, err := decoder.Token()
				if err != nil {
					return value{}, err
				}
				name, ok := nameToken.(string)
				if !ok {
					return value{}, fmt.Errorf("invalid JSON object key")
				}
				if limits.MaxStringBytes > 0 && len(name) > limits.MaxStringBytes {
					return value{}, toonError(CodeLimitString, 0, 0, "maximum key string size exceeded")
				}
				if _, exists := seen[name]; exists {
					return value{}, toonError(CodeDuplicateKey, 0, 0, "duplicate JSON key "+name)
				}
				seen[name] = struct{}{}
				if limits.MaxObjectKeys > 0 && len(members) >= limits.MaxObjectKeys {
					return value{}, toonError(CodeLimitObjectKeys, 0, 0, "maximum object keys exceeded")
				}
				item, err := decodeOrderedJSONValue(decoder, depth+1, limits, counter)
				if err != nil {
					return value{}, err
				}
				members = append(members, member{name: name, value: item})
			}
			if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
				return value{}, fmt.Errorf("invalid JSON object")
			}
			return value{kind: objectKind, object: members}, nil
		}
	}
	return value{}, toonError(CodeUnsupportedValue, 0, 0, fmt.Sprintf("unsupported JSON token %T", token))
}

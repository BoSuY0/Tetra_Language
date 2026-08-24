package seccompc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

var rootKeys = []string{
	"schema", "abi", "target", "linux_uapi_sha256", "encoder",
	"default_action", "variants", "callsites", "sources", "rules", "programs",
}

func (value Scalar) MarshalJSON() ([]byte, error) {
	switch value.Kind {
	case "LITERAL":
		return json.Marshal(struct {
			Kind  string `json:"kind"`
			Value string `json:"value"`
		}{value.Kind, value.Value})
	case "SOURCE":
		return json.Marshal(struct {
			Kind         string `json:"kind"`
			SourceID     string `json:"source_id"`
			RowOrdinal   uint16 `json:"row_ordinal"`
			FieldOrdinal uint16 `json:"field_ordinal"`
		}{value.Kind, value.SourceID, value.RowOrdinal, value.FieldOrdinal})
	default:
		return nil, fmt.Errorf("unknown scalar kind %q", value.Kind)
	}
}

func (value *Scalar) UnmarshalJSON(raw []byte) error {
	var kind struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(raw, &kind); err != nil {
		return err
	}
	switch kind.Kind {
	case "LITERAL":
		var literal struct {
			Kind  string `json:"kind"`
			Value string `json:"value"`
		}
		if err := json.Unmarshal(raw, &literal); err != nil {
			return err
		}
		*value = Scalar{Kind: literal.Kind, Value: literal.Value}
	case "SOURCE":
		var source struct {
			Kind         string `json:"kind"`
			SourceID     string `json:"source_id"`
			RowOrdinal   uint16 `json:"row_ordinal"`
			FieldOrdinal uint16 `json:"field_ordinal"`
		}
		if err := json.Unmarshal(raw, &source); err != nil {
			return err
		}
		*value = Scalar{
			Kind: source.Kind, SourceID: source.SourceID,
			RowOrdinal: source.RowOrdinal, FieldOrdinal: source.FieldOrdinal,
		}
	default:
		return fmt.Errorf("unknown scalar kind %q", kind.Kind)
	}
	return nil
}

func (value Domain) MarshalJSON() ([]byte, error) {
	switch value.Kind {
	case "EXACT":
		return json.Marshal(struct {
			Kind  string `json:"kind"`
			Value Scalar `json:"value"`
		}{value.Kind, value.Value})
	case "UNSIGNED_RANGE":
		return json.Marshal(struct {
			Kind string `json:"kind"`
			Lo   Scalar `json:"lo"`
			Hi   Scalar `json:"hi"`
		}{value.Kind, value.Lo, value.Hi})
	case "UNSIGNED_SET":
		return json.Marshal(struct {
			Kind   string   `json:"kind"`
			Values []Scalar `json:"values"`
		}{value.Kind, value.Values})
	default:
		return nil, fmt.Errorf("unknown domain kind %q", value.Kind)
	}
}

func (value *Domain) UnmarshalJSON(raw []byte) error {
	var kind struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(raw, &kind); err != nil {
		return err
	}
	switch kind.Kind {
	case "EXACT":
		var exact struct {
			Kind  string `json:"kind"`
			Value Scalar `json:"value"`
		}
		if err := json.Unmarshal(raw, &exact); err != nil {
			return err
		}
		*value = Domain{Kind: exact.Kind, Value: exact.Value}
	case "UNSIGNED_RANGE":
		var ranged struct {
			Kind string `json:"kind"`
			Lo   Scalar `json:"lo"`
			Hi   Scalar `json:"hi"`
		}
		if err := json.Unmarshal(raw, &ranged); err != nil {
			return err
		}
		*value = Domain{Kind: ranged.Kind, Lo: ranged.Lo, Hi: ranged.Hi}
	case "UNSIGNED_SET":
		var set struct {
			Kind   string   `json:"kind"`
			Values []Scalar `json:"values"`
		}
		if err := json.Unmarshal(raw, &set); err != nil {
			return err
		}
		*value = Domain{Kind: set.Kind, Values: set.Values}
	default:
		return fmt.Errorf("unknown domain kind %q", kind.Kind)
	}
	return nil
}

// ParseTemplate accepts only exact canonical JCS bytes and returns a detached
// copy of those bytes with the validated closed model.
func ParseTemplate(raw []byte) (*Template, []byte, error) {
	canonical, generic, err := canonicalizeStrict(raw, TemplateByteLimit)
	if err != nil {
		return nil, nil, err
	}
	if !bytes.Equal(raw, canonical) {
		return nil, nil, errors.New("policy template is not exact RFC 8785 JCS")
	}
	if err := validateTemplateShape(generic); err != nil {
		return nil, nil, err
	}
	var template Template
	if err := json.Unmarshal(raw, &template); err != nil {
		return nil, nil, fmt.Errorf("decode policy template: %w", err)
	}
	if err := ValidateTemplate(&template); err != nil {
		return nil, nil, err
	}
	return &template, append([]byte(nil), canonical...), nil
}

// MarshalCanonical emits the closed integer-only RFC 8785 profile used by
// compiler-generated fixtures and resolved policies. It never appends LF.
func MarshalCanonical(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	canonical, _, err := canonicalizeStrict(raw, ResolvedByteLimit)
	return canonical, err
}

func canonicalizeStrict(raw []byte, maximum int) ([]byte, any, error) {
	if len(raw) == 0 || len(raw) > maximum {
		return nil, nil, errors.New("JSON byte bound violated")
	}
	if bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.Contains(raw, []byte{'\r'}) || raw[len(raw)-1] == '\n' {
		return nil, nil, errors.New("JSON BOM, CR, or trailing LF is forbidden")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := decodeStrictJSONValue(decoder, 0)
	if err != nil {
		return nil, nil, err
	}
	if token, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return nil, nil, fmt.Errorf("extra JSON token %v", token)
		}
		return nil, nil, fmt.Errorf("JSON tail: %w", err)
	}
	var output bytes.Buffer
	if err := writeCanonicalJSON(&output, value); err != nil {
		return nil, nil, err
	}
	if output.Len() > maximum {
		return nil, nil, errors.New("canonical JSON exceeds byte bound")
	}
	return output.Bytes(), value, nil
}

func decodeStrictJSONValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, errors.New("JSON nesting exceeds 64")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch current := token.(type) {
	case json.Delim:
		switch current {
		case '{':
			result := make(map[string]any)
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyToken.(string)
				if !ok {
					return nil, errors.New("JSON object key is not a string")
				}
				if _, duplicate := result[key]; duplicate {
					return nil, fmt.Errorf("duplicate JSON key %q", key)
				}
				child, err := decodeStrictJSONValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				result[key] = child
			}
			end, err := decoder.Token()
			if err != nil || end != json.Delim('}') {
				return nil, errors.New("unterminated JSON object")
			}
			return result, nil
		case '[':
			result := make([]any, 0)
			for decoder.More() {
				child, err := decodeStrictJSONValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				result = append(result, child)
			}
			end, err := decoder.Token()
			if err != nil || end != json.Delim(']') {
				return nil, errors.New("unterminated JSON array")
			}
			return result, nil
		default:
			return nil, errors.New("unexpected JSON delimiter")
		}
	case nil:
		return nil, errors.New("JSON null is forbidden")
	case json.Number:
		text := current.String()
		if strings.ContainsAny(text, ".eE+-") || (len(text) > 1 && text[0] == '0') {
			return nil, fmt.Errorf("noncanonical or floating JSON number %q", text)
		}
		parsed, err := strconv.ParseUint(text, 10, 53)
		if err != nil || strconv.FormatUint(parsed, 10) != text {
			return nil, fmt.Errorf("JSON number %q is not a canonical u53", text)
		}
		return current, nil
	case string, bool:
		return current, nil
	default:
		return nil, fmt.Errorf("unsupported JSON token %T", token)
	}
}

func writeCanonicalJSON(output *bytes.Buffer, value any) error {
	switch current := value.(type) {
	case bool:
		if current {
			output.WriteString("true")
		} else {
			output.WriteString("false")
		}
	case string:
		var encoded bytes.Buffer
		encoder := json.NewEncoder(&encoded)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(current); err != nil {
			return err
		}
		output.Write(bytes.TrimSuffix(encoded.Bytes(), []byte{'\n'}))
	case json.Number:
		output.WriteString(current.String())
	case []any:
		output.WriteByte('[')
		for index, item := range current {
			if index > 0 {
				output.WriteByte(',')
			}
			if err := writeCanonicalJSON(output, item); err != nil {
				return err
			}
		}
		output.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(current))
		for key := range current {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool { return utf16Less(keys[i], keys[j]) })
		output.WriteByte('{')
		for index, key := range keys {
			if index > 0 {
				output.WriteByte(',')
			}
			if err := writeCanonicalJSON(output, key); err != nil {
				return err
			}
			output.WriteByte(':')
			if err := writeCanonicalJSON(output, current[key]); err != nil {
				return err
			}
		}
		output.WriteByte('}')
	default:
		return fmt.Errorf("unsupported canonical JSON value %T", value)
	}
	return nil
}

func utf16Less(left, right string) bool {
	a := utf16.Encode([]rune(left))
	b := utf16.Encode([]rune(right))
	for index := 0; index < len(a) && index < len(b); index++ {
		if a[index] != b[index] {
			return a[index] < b[index]
		}
	}
	return len(a) < len(b)
}

func validateTemplateShape(value any) error {
	root, err := objectValue(value, "root")
	if err != nil {
		return err
	}
	if err := exactKeys(root, rootKeys, "root"); err != nil {
		return err
	}
	if _, ok := root["variants"].([]any); !ok {
		return errors.New("root variants is not an array")
	}
	for index, item := range arrayValue(root["callsites"]) {
		row, err := objectValue(item, fmt.Sprintf("callsites[%d]", index))
		if err != nil {
			return err
		}
		if err := exactKeys(row, []string{"id", "role", "symbol", "section", "syscall_nr", "syscall_offset", "expected_opcode", "post_ip_delta"}, fmt.Sprintf("callsites[%d]", index)); err != nil {
			return err
		}
	}
	for index, item := range arrayValue(root["sources"]) {
		row, err := objectValue(item, fmt.Sprintf("sources[%d]", index))
		if err != nil {
			return err
		}
		if err := exactKeys(row, []string{"id", "producer", "fields", "role", "cardinality_by_variant"}, fmt.Sprintf("sources[%d]", index)); err != nil {
			return err
		}
		for fieldIndex, fieldItem := range arrayValue(row["fields"]) {
			field, err := objectValue(fieldItem, "source field")
			if err != nil {
				return err
			}
			if err := exactKeys(field, []string{"id", "width"}, fmt.Sprintf("sources[%d].fields[%d]", index, fieldIndex)); err != nil {
				return err
			}
		}
	}
	for index, item := range arrayValue(root["rules"]) {
		rule, err := objectValue(item, fmt.Sprintf("rules[%d]", index))
		if err != nil {
			return err
		}
		if err := exactKeys(rule, []string{"id", "role", "syscall_nr", "callsite_id", "tuples", "relations"}, fmt.Sprintf("rules[%d]", index)); err != nil {
			return err
		}
		for tupleIndex, tupleItem := range arrayValue(rule["tuples"]) {
			tuple, err := objectValue(tupleItem, "tuple")
			if err != nil {
				return err
			}
			if err := exactKeys(tuple, []string{"id", "variants", "args"}, fmt.Sprintf("rules[%d].tuples[%d]", index, tupleIndex)); err != nil {
				return err
			}
			if _, ok := tuple["variants"].([]any); !ok {
				return fmt.Errorf(
					"rules[%d].tuples[%d].variants is not an array",
					index,
					tupleIndex,
				)
			}
			for argumentIndex, domainItem := range arrayValue(tuple["args"]) {
				if err := validateDomainShape(domainItem, fmt.Sprintf("rules[%d].tuples[%d].args[%d]", index, tupleIndex, argumentIndex)); err != nil {
					return err
				}
			}
		}
		for relationIndex, relationItem := range arrayValue(rule["relations"]) {
			relation, err := objectValue(relationItem, "relation")
			if err != nil {
				return err
			}
			if err := exactKeys(relation, []string{"kind", "ptr_arg", "len_arg", "base", "length"}, fmt.Sprintf("rules[%d].relations[%d]", index, relationIndex)); err != nil {
				return err
			}
			if err := validateScalarShape(relation["base"], "relation base"); err != nil {
				return err
			}
			if err := validateScalarShape(relation["length"], "relation length"); err != nil {
				return err
			}
		}
	}
	for index, item := range arrayValue(root["programs"]) {
		program, err := objectValue(item, "program")
		if err != nil {
			return err
		}
		if err := exactKeys(program, []string{"variant", "kind", "profile", "members"}, fmt.Sprintf("programs[%d]", index)); err != nil {
			return err
		}
		for memberIndex, memberItem := range arrayValue(program["members"]) {
			member, err := objectValue(memberItem, "member")
			if err != nil {
				return err
			}
			if err := exactKeys(member, []string{"rule_id", "action"}, fmt.Sprintf("programs[%d].members[%d]", index, memberIndex)); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateDomainShape(value any, location string) error {
	domain, err := objectValue(value, location)
	if err != nil {
		return err
	}
	kind, _ := domain["kind"].(string)
	switch kind {
	case "EXACT":
		if err := exactKeys(domain, []string{"kind", "value"}, location); err != nil {
			return err
		}
		return validateScalarShape(domain["value"], location+".value")
	case "UNSIGNED_RANGE":
		if err := exactKeys(domain, []string{"kind", "lo", "hi"}, location); err != nil {
			return err
		}
		if err := validateScalarShape(domain["lo"], location+".lo"); err != nil {
			return err
		}
		return validateScalarShape(domain["hi"], location+".hi")
	case "UNSIGNED_SET":
		if err := exactKeys(domain, []string{"kind", "values"}, location); err != nil {
			return err
		}
		for index, item := range arrayValue(domain["values"]) {
			if err := validateScalarShape(item, fmt.Sprintf("%s.values[%d]", location, index)); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("%s has unknown domain kind %q", location, kind)
	}
}

func validateScalarShape(value any, location string) error {
	scalar, err := objectValue(value, location)
	if err != nil {
		return err
	}
	kind, _ := scalar["kind"].(string)
	switch kind {
	case "LITERAL":
		return exactKeys(scalar, []string{"kind", "value"}, location)
	case "SOURCE":
		return exactKeys(
			scalar,
			[]string{"kind", "source_id", "row_ordinal", "field_ordinal"},
			location,
		)
	default:
		return fmt.Errorf("%s has unknown scalar kind %q", location, kind)
	}
}

func exactKeys(object map[string]any, expected []string, location string) error {
	if len(object) != len(expected) {
		return fmt.Errorf("%s has %d keys, want %d", location, len(object), len(expected))
	}
	for _, key := range expected {
		if _, ok := object[key]; !ok {
			return fmt.Errorf("%s is missing key %q", location, key)
		}
	}
	return nil
}

func objectValue(value any, location string) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not an object", location)
	}
	return object, nil
}

func arrayValue(value any) []any {
	array, _ := value.([]any)
	return array
}

func ValidateTemplate(template *Template) error {
	if template == nil {
		return errors.New("nil policy template")
	}
	if template.Schema != TemplateSchema || template.ABI != 3 ||
		template.Target != Target || template.Encoder != Encoder ||
		template.DefaultAction != DefaultAction {
		return errors.New("policy template frozen root mismatch")
	}
	if len(template.Variants) != 8 {
		return errors.New("policy template must declare exactly eight variants")
	}
	for index, variant := range template.Variants {
		if variant != uint8(index) {
			return errors.New("policy variants must be exactly 0 through 7")
		}
	}
	if _, err := decodeFixedHex(template.LinuxUAPISHA256, 32); err != nil {
		return fmt.Errorf("linux_uapi_sha256: %w", err)
	}
	if len(template.Callsites) == 0 || len(template.Callsites) > MaximumCallsites ||
		len(template.Sources) == 0 || len(template.Sources) > MaximumSources ||
		len(template.Rules) == 0 || len(template.Rules) > MaximumRules {
		return errors.New("callsite, source, or rule bound violated")
	}

	callsiteByID := make(map[string]Callsite, len(template.Callsites))
	callsiteOrdinal := make(map[string]int, len(template.Callsites))
	for index, callsite := range template.Callsites {
		if err := validateID(callsite.ID); err != nil {
			return fmt.Errorf("callsite %d ID: %w", index, err)
		}
		if err := validateID(callsite.Role); err != nil {
			return fmt.Errorf("callsite %s role: %w", callsite.ID, err)
		}
		if _, exists := callsiteByID[callsite.ID]; exists {
			return fmt.Errorf("duplicate callsite %s", callsite.ID)
		}
		if !printableASCII(callsite.Symbol, 1, 255) || !printableASCII(callsite.Section, 1, 127) {
			return fmt.Errorf("callsite %s symbol or section is not bounded ASCII", callsite.ID)
		}
		if _, err := parseHex32(callsite.SyscallNR); err != nil {
			return fmt.Errorf("callsite %s syscall_nr: %w", callsite.ID, err)
		}
		if _, err := parseHex32(callsite.SyscallOffset); err != nil {
			return fmt.Errorf("callsite %s syscall_offset: %w", callsite.ID, err)
		}
		if callsite.ExpectedOpcode != "0f05" || callsite.PostIPDelta != 2 {
			return fmt.Errorf("callsite %s opcode/post-IP contract mismatch", callsite.ID)
		}
		callsiteByID[callsite.ID] = callsite
		callsiteOrdinal[callsite.ID] = index
	}

	sourceByID := make(map[string]Source, len(template.Sources))
	for index, source := range template.Sources {
		if err := validateID(source.ID); err != nil {
			return fmt.Errorf("source %d ID: %w", index, err)
		}
		if err := validateID(source.Producer); err != nil {
			return fmt.Errorf("source %s producer: %w", source.ID, err)
		}
		if err := validateID(source.Role); err != nil {
			return fmt.Errorf("source %s role: %w", source.ID, err)
		}
		if _, exists := sourceByID[source.ID]; exists {
			return fmt.Errorf("duplicate source %s", source.ID)
		}
		if len(source.Fields) == 0 || len(source.Fields) > 64 ||
			len(source.CardinalityByVariant) != 8 {
			return fmt.Errorf("source %s field/cardinality shape mismatch", source.ID)
		}
		for variant, cardinality := range source.CardinalityByVariant {
			if cardinality > MaximumTupleRows {
				return fmt.Errorf(
					"source %s cardinality %d for variant %d exceeds %d",
					source.ID,
					cardinality,
					variant,
					MaximumTupleRows,
				)
			}
		}
		fieldIDs := make(map[string]struct{}, len(source.Fields))
		for _, field := range source.Fields {
			if err := validateID(field.ID); err != nil {
				return fmt.Errorf("source %s field: %w", source.ID, err)
			}
			if field.Width != 32 && field.Width != 64 {
				return fmt.Errorf(
					"source %s field %s has width %d",
					source.ID,
					field.ID,
					field.Width,
				)
			}
			if _, duplicate := fieldIDs[field.ID]; duplicate {
				return fmt.Errorf("source %s has duplicate field %s", source.ID, field.ID)
			}
			fieldIDs[field.ID] = struct{}{}
		}
		sourceByID[source.ID] = source
	}
	if err := validateFrozenControlSources(sourceByID); err != nil {
		return err
	}

	ruleByID := make(map[string]Rule, len(template.Rules))
	globalTupleIDs := make(map[string]string)
	tupleRows := 0
	setValues := 0
	for _, rule := range template.Rules {
		if err := validateID(rule.ID); err != nil {
			return fmt.Errorf("rule ID: %w", err)
		}
		if err := validateID(rule.Role); err != nil {
			return fmt.Errorf("rule %s role: %w", rule.ID, err)
		}
		if _, duplicate := ruleByID[rule.ID]; duplicate {
			return fmt.Errorf("duplicate rule %s", rule.ID)
		}
		callsite, ok := callsiteByID[rule.CallsiteID]
		if !ok || callsite.Role != rule.Role || callsite.SyscallNR != rule.SyscallNR {
			return fmt.Errorf("rule %s callsite role/syscall mismatch", rule.ID)
		}
		if _, err := parseHex32(rule.SyscallNR); err != nil {
			return fmt.Errorf("rule %s syscall_nr: %w", rule.ID, err)
		}
		if len(rule.Tuples) == 0 {
			return fmt.Errorf("rule %s has no tuples", rule.ID)
		}
		if len(rule.Relations) > 64 {
			return fmt.Errorf("rule %s has too many relations", rule.ID)
		}
		tupleIDs := make(map[string]struct{}, len(rule.Tuples))
		ruleVariants := make([]uint8, 0, 8)
		seenRuleVariants := make(map[uint8]struct{}, 8)
		for _, tuple := range rule.Tuples {
			tupleRows++
			if err := validateID(tuple.ID); err != nil {
				return fmt.Errorf("rule %s tuple: %w", rule.ID, err)
			}
			if _, duplicate := tupleIDs[tuple.ID]; duplicate {
				return fmt.Errorf("rule %s duplicate tuple %s", rule.ID, tuple.ID)
			}
			if owner, duplicate := globalTupleIDs[tuple.ID]; duplicate {
				return fmt.Errorf(
					"tuple ID %s is reused by rules %s and %s",
					tuple.ID,
					owner,
					rule.ID,
				)
			}
			tupleIDs[tuple.ID] = struct{}{}
			globalTupleIDs[tuple.ID] = rule.ID
			if len(tuple.Variants) == 0 || !strictlyIncreasingVariants(tuple.Variants) ||
				len(tuple.Args) != 6 {
				return fmt.Errorf("rule %s tuple %s variant/arity mismatch", rule.ID, tuple.ID)
			}
			for _, variant := range tuple.Variants {
				if err := validateRoleVariant(rule.Role, variant); err != nil {
					return fmt.Errorf("rule %s tuple %s: %w", rule.ID, tuple.ID, err)
				}
				if _, seen := seenRuleVariants[variant]; !seen {
					ruleVariants = append(ruleVariants, variant)
					seenRuleVariants[variant] = struct{}{}
				}
			}
			for _, domain := range tuple.Args {
				added, err := validateDomain(domain, tuple.Variants, rule.Role, sourceByID)
				if err != nil {
					return fmt.Errorf("rule %s tuple %s: %w", rule.ID, tuple.ID, err)
				}
				setValues += added
			}
		}
		sort.Slice(ruleVariants, func(i, j int) bool { return ruleVariants[i] < ruleVariants[j] })
		for _, relation := range rule.Relations {
			if relation.Kind != "PTR_PLUS_LEN_WITHIN" || relation.PtrArg >= 6 ||
				relation.LenArg >= 6 || relation.PtrArg == relation.LenArg {
				return fmt.Errorf("rule %s has invalid relation", rule.ID)
			}
			if err := validateScalar(relation.Base, ruleVariants, rule.Role, sourceByID); err != nil {
				return fmt.Errorf("rule %s relation base: %w", rule.ID, err)
			}
			if err := validateScalar(relation.Length, ruleVariants, rule.Role, sourceByID); err != nil {
				return fmt.Errorf("rule %s relation length: %w", rule.ID, err)
			}
		}
		ruleByID[rule.ID] = rule
	}
	if tupleRows > MaximumTupleRows || setValues > MaximumTotalSetValues {
		return errors.New("tuple or set aggregate bound violated")
	}
	if err := validatePrograms(template.Programs, ruleByID); err != nil {
		return err
	}
	if err := validateTemplateReachabilityClosure(template, ruleByID, sourceByID); err != nil {
		return err
	}
	if err := validateControlMessageTopology(template, ruleByID); err != nil {
		return err
	}
	if err := validateControlSyscallBoundary(ruleByID); err != nil {
		return err
	}
	if err := validateControlPolicyClosure(template, ruleByID, sourceByID); err != nil {
		return err
	}
	_ = callsiteOrdinal
	return nil
}

func validateTemplateReachabilityClosure(
	template *Template,
	rules map[string]Rule,
	sources map[string]Source,
) error {
	memberRules := make(map[string]struct{}, len(rules))
	for _, program := range template.Programs {
		for _, member := range program.Members {
			memberRules[member.RuleID] = struct{}{}
		}
	}
	for ruleID := range rules {
		if _, ok := memberRules[ruleID]; !ok {
			return fmt.Errorf("rule %s is not reachable from any program", ruleID)
		}
	}
	usedCallsites := make(map[string]struct{}, len(template.Callsites))
	usedSources := make(map[string]struct{}, len(template.Sources))
	addScalar := func(value Scalar) {
		if value.Kind == "SOURCE" {
			usedSources[value.SourceID] = struct{}{}
		}
	}
	for _, rule := range rules {
		usedCallsites[rule.CallsiteID] = struct{}{}
		for _, tuple := range rule.Tuples {
			for _, domain := range tuple.Args {
				switch domain.Kind {
				case "EXACT":
					addScalar(domain.Value)
				case "UNSIGNED_RANGE":
					addScalar(domain.Lo)
					addScalar(domain.Hi)
				case "UNSIGNED_SET":
					for _, value := range domain.Values {
						addScalar(value)
					}
				}
			}
		}
	}
	for _, callsite := range template.Callsites {
		if _, ok := usedCallsites[callsite.ID]; !ok {
			return fmt.Errorf("callsite %s is not reachable from any rule", callsite.ID)
		}
	}
	for _, source := range template.Sources {
		active := false
		for _, cardinality := range source.CardinalityByVariant {
			active = active || cardinality != 0
		}
		if !active {
			return fmt.Errorf("source %s has no active variant", source.ID)
		}
		if _, ok := usedSources[source.ID]; !ok {
			return fmt.Errorf("source %s is not used by any tuple argument", source.ID)
		}
	}
	return nil
}

// ParseResolvedPolicy applies the same duplicate-free canonical JSON boundary
// and validates the exact four-object, one-process resolved-policy projection.
func ParseResolvedPolicy(
	raw []byte,
	template *Template,
	bundle *Bundle,
) (*ResolvedPolicy, []byte, error) {
	canonical, generic, err := canonicalizeStrict(raw, ResolvedByteLimit)
	if err != nil {
		return nil, nil, err
	}
	if !bytes.Equal(raw, canonical) {
		return nil, nil, errors.New("resolved policy is not exact RFC 8785 JCS")
	}
	root, err := objectValue(generic, "resolved root")
	if err != nil {
		return nil, nil, err
	}
	if err := exactKeys(root, []string{"schema", "abi", "target", "template_sha256", "variant", "role", "elf_set_sha256", "callsites", "sources", "programs"}, "resolved root"); err != nil {
		return nil, nil, err
	}
	for index, item := range arrayValue(root["callsites"]) {
		row, err := objectValue(item, "resolved callsite")
		if err != nil {
			return nil, nil, err
		}
		if err := exactKeys(row, []string{"id", "elf_sha256", "load_bias", "post_ip", "opcode"}, fmt.Sprintf("resolved callsites[%d]", index)); err != nil {
			return nil, nil, err
		}
	}
	for index, item := range arrayValue(root["sources"]) {
		row, err := objectValue(item, "resolved source")
		if err != nil {
			return nil, nil, err
		}
		if err := exactKeys(row, []string{"id", "rows"}, fmt.Sprintf("resolved sources[%d]", index)); err != nil {
			return nil, nil, err
		}
	}
	for index, item := range arrayValue(root["programs"]) {
		row, err := objectValue(item, "resolved program")
		if err != nil {
			return nil, nil, err
		}
		if err := exactKeys(row, []string{"kind", "profile", "semantic_ir_sha256", "object_sha256"}, fmt.Sprintf("resolved programs[%d]", index)); err != nil {
			return nil, nil, err
		}
	}
	var policy ResolvedPolicy
	if err := json.Unmarshal(raw, &policy); err != nil {
		return nil, nil, err
	}
	if err := ValidateResolvedPolicy(&policy, template, bundle); err != nil {
		return nil, nil, err
	}
	return &policy, append([]byte(nil), canonical...), nil
}

// ParseCallsiteManifest accepts only canonical, duplicate-free bytes for the
// three exact control-seal roles. Final ELF and template cross-checks remain
// the resolver's responsibility.
func ParseCallsiteManifest(raw []byte) (*CallsiteManifest, []byte, error) {
	canonical, generic, err := canonicalizeStrict(raw, ResolvedByteLimit)
	if err != nil {
		return nil, nil, err
	}
	if !bytes.Equal(raw, canonical) {
		return nil, nil, errors.New("callsite manifest is not exact RFC 8785 JCS")
	}
	root, err := objectValue(generic, "callsite manifest root")
	if err != nil {
		return nil, nil, err
	}
	if err := exactKeys(root, []string{"schema", "abi", "target", "compiler_projection_sha256", "roles"}, "callsite manifest root"); err != nil {
		return nil, nil, err
	}
	for roleIndex, item := range arrayValue(root["roles"]) {
		role, err := objectValue(item, "callsite manifest role")
		if err != nil {
			return nil, nil, err
		}
		if err := exactKeys(role, []string{"role", "variant", "selected_program", "elf_owner", "callsites", "sources", "message_tuple_count", "non_message_plan", "forbidden_alias_operations"}, fmt.Sprintf("callsite manifest roles[%d]", roleIndex)); err != nil {
			return nil, nil, err
		}
		owner, err := objectValue(role["elf_owner"], "callsite manifest ELF owner")
		if err != nil {
			return nil, nil, err
		}
		if err := exactKeys(owner, []string{"path", "sha256", "load_bias", "elf_set_sha256"}, "callsite manifest ELF owner"); err != nil {
			return nil, nil, err
		}
		for callsiteIndex, callsiteItem := range arrayValue(role["callsites"]) {
			callsite, err := objectValue(callsiteItem, "callsite manifest callsite")
			if err != nil {
				return nil, nil, err
			}
			if err := exactKeys(callsite, []string{"id", "symbol", "section", "syscall_offset"}, fmt.Sprintf("callsite manifest roles[%d].callsites[%d]", roleIndex, callsiteIndex)); err != nil {
				return nil, nil, err
			}
		}
		for sourceIndex, sourceItem := range arrayValue(role["sources"]) {
			source, err := objectValue(sourceItem, "callsite manifest source")
			if err != nil {
				return nil, nil, err
			}
			if err := exactKeys(source, []string{"id", "rows"}, fmt.Sprintf("callsite manifest roles[%d].sources[%d]", roleIndex, sourceIndex)); err != nil {
				return nil, nil, err
			}
		}
	}
	var manifest CallsiteManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, nil, err
	}
	if err := ValidateCallsiteManifest(&manifest); err != nil {
		return nil, nil, err
	}
	return &manifest, append([]byte(nil), canonical...), nil
}

func ValidateCallsiteManifest(manifest *CallsiteManifest) error {
	if manifest == nil || manifest.Schema != "tetra.control-seal.seccomp-callsite-manifest.v1" ||
		manifest.ABI != 1 || manifest.Target != Target || len(manifest.Roles) != 3 {
		return errors.New("callsite manifest frozen root mismatch")
	}
	if _, err := decodeFixedHex(manifest.CompilerProjectionSHA256, 32); err != nil {
		return fmt.Errorf("callsite manifest compiler projection: %w", err)
	}
	wantRoles := []string{"candidate", "worker", "controller"}
	wantVariants := []uint8{5, 6, 7}
	wantPrograms := []string{"C5_R2", "C6_W2", "C7_R2"}
	wantMessageCounts := []uint16{10, 9, 12}
	wantPlans := [][]string{
		{
			"C5_ADOPTION_TUPLES",
			"C5_RECEIPT_TUPLES",
			"C5_PROC_OPEN_TUPLES",
			"C5_CLOSE_PROOF_TUPLES",
			"C5_SELF_STOP_TUPLES",
			"C5_POST_CONT_TUPLES",
		},
		{
			"C6_BOOTSTRAP_FD_AUDIT_TUPLES",
			"C6_PROC_ADOPTION_AUDIT_TUPLES",
			"C6_RECEIPT_READ_TUPLES",
			"C6_PROC_METADATA_READ_TUPLES",
			"C6_PROC_MEM_PREAD_TUPLES",
			"C6_RESULT_WRITE_SEAL_TUPLES",
			"C6_CLOSE_EXIT_TUPLES",
		},
		{
			"C7_CHILD_LAUNCH_TUPLES",
			"C7_TRACE_DEADLINE_TUPLES",
			"C7_POST_READY_OBJECT_TUPLES",
			"C7_RECEIPT_READBACK_FSTAT_TUPLES",
			"C7_RECEIPT_READBACK_PREAD64_TUPLES",
			"C7_RECEIPT_READBACK_FCNTL_TUPLES",
			"C7_STOP_CONT_REAP_TUPLES",
			"C7_RESULT_VERIFY_CLOSE_TUPLES",
		},
	}
	for index, role := range manifest.Roles {
		if role.Role != wantRoles[index] || role.Variant != wantVariants[index] ||
			role.SelectedProgram != wantPrograms[index] || role.MessageTupleCount != wantMessageCounts[index] ||
			!sameUniqueStrings(role.NonMessagePlan, wantPlans[index]) {
			return fmt.Errorf("callsite manifest role %d identity/plan mismatch", index)
		}
		if len(role.Callsites) == 0 || len(role.Callsites) > MaximumCallsites ||
			len(role.Sources) > MaximumSources {
			return fmt.Errorf("callsite manifest role %d callsite/source bound mismatch", index)
		}
		if !printableASCII(role.ELFOwner.Path, 1, 4096) {
			return fmt.Errorf("callsite manifest role %d ELF path is not bounded ASCII", index)
		}
		for label, value := range map[string]string{
			"sha256": role.ELFOwner.SHA256, "elf_set_sha256": role.ELFOwner.ELFSetSHA256,
		} {
			if _, err := decodeFixedHex(value, 32); err != nil {
				return fmt.Errorf("callsite manifest role %d %s: %w", index, label, err)
			}
		}
		if _, err := parseHex64(role.ELFOwner.LoadBias); err != nil {
			return fmt.Errorf("callsite manifest role %d load bias: %w", index, err)
		}
		seenCallsites := make(map[string]struct{}, len(role.Callsites))
		for _, callsite := range role.Callsites {
			if err := validateID(callsite.ID); err != nil {
				return err
			}
			if _, duplicate := seenCallsites[callsite.ID]; duplicate {
				return fmt.Errorf("duplicate manifest callsite %s", callsite.ID)
			}
			seenCallsites[callsite.ID] = struct{}{}
			if !printableASCII(callsite.Symbol, 1, 255) ||
				!printableASCII(callsite.Section, 1, 127) {
				return fmt.Errorf("manifest callsite %s symbol/section mismatch", callsite.ID)
			}
			if _, err := parseHex32(callsite.SyscallOffset); err != nil {
				return fmt.Errorf("manifest callsite %s offset: %w", callsite.ID, err)
			}
		}
		seenSources := make(map[string]struct{}, len(role.Sources))
		for _, source := range role.Sources {
			if err := validateID(source.ID); err != nil {
				return err
			}
			if _, duplicate := seenSources[source.ID]; duplicate {
				return fmt.Errorf("duplicate manifest source %s", source.ID)
			}
			seenSources[source.ID] = struct{}{}
			for rowIndex, row := range source.Rows {
				if len(row) == 0 || len(row) > 64 {
					return fmt.Errorf(
						"manifest source %s row %d field bound mismatch",
						source.ID,
						rowIndex,
					)
				}
				for fieldIndex, value := range row {
					if _, err := parseHex64(value); err != nil {
						return fmt.Errorf(
							"manifest source %s row %d field %d: %w",
							source.ID,
							rowIndex,
							fieldIndex,
							err,
						)
					}
				}
			}
		}
		if len(role.ForbiddenAliasOperations) == 0 || len(role.ForbiddenAliasOperations) > 64 {
			return fmt.Errorf(
				"callsite manifest role %d forbidden-operation inventory is empty",
				index,
			)
		}
		seenForbidden := make(map[string]struct{}, len(role.ForbiddenAliasOperations))
		for _, operation := range role.ForbiddenAliasOperations {
			if err := validateID(operation); err != nil {
				return err
			}
			if _, duplicate := seenForbidden[operation]; duplicate {
				return fmt.Errorf("duplicate forbidden alias operation %s", operation)
			}
			seenForbidden[operation] = struct{}{}
		}
	}
	return nil
}

func sameUniqueStrings(actual, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}
	want := make(map[string]struct{}, len(expected))
	for _, value := range expected {
		want[value] = struct{}{}
	}
	seen := make(map[string]struct{}, len(actual))
	for _, value := range actual {
		if _, ok := want[value]; !ok {
			return false
		}
		if _, duplicate := seen[value]; duplicate {
			return false
		}
		seen[value] = struct{}{}
	}
	return true
}

func ValidateResolvedPolicy(policy *ResolvedPolicy, template *Template, bundle *Bundle) error {
	if policy == nil || template == nil || bundle == nil {
		return errors.New("nil resolved-policy input")
	}
	if policy.Schema != ResolvedPolicySchema || policy.ABI != 3 || policy.Target != Target ||
		policy.TemplateSHA256 != hex.EncodeToString(
			bundle.TemplateSHA256[:],
		) || policy.Variant > 7 {
		return errors.New("resolved policy frozen root mismatch")
	}
	if err := validateID(policy.Role); err != nil {
		return fmt.Errorf("resolved role: %w", err)
	}
	requiredRole, requiredCallsites, requiredSources, err := requiredResolutionIDs(
		template,
		policy.Variant,
	)
	if err != nil {
		return err
	}
	if policy.Role != requiredRole {
		return fmt.Errorf(
			"resolved variant %d requires role %s, got %s",
			policy.Variant,
			requiredRole,
			policy.Role,
		)
	}
	if _, err := decodeFixedHex(policy.ELFSetSHA256, 32); err != nil {
		return fmt.Errorf("elf_set_sha256: %w", err)
	}
	callsiteTemplate := make(map[string]Callsite, len(template.Callsites))
	for _, callsite := range template.Callsites {
		callsiteTemplate[callsite.ID] = callsite
	}
	seenCallsites := make(map[string]struct{}, len(policy.Callsites))
	seenPostIPs := make(map[string]string, len(policy.Callsites))
	prior := ""
	for _, callsite := range policy.Callsites {
		definition, ok := callsiteTemplate[callsite.ID]
		if !ok || definition.Role != policy.Role || callsite.ID <= prior {
			return fmt.Errorf(
				"resolved callsite %s is absent, cross-role, or unsorted",
				callsite.ID,
			)
		}
		prior = callsite.ID
		if _, duplicate := seenCallsites[callsite.ID]; duplicate {
			return fmt.Errorf("duplicate resolved callsite %s", callsite.ID)
		}
		seenCallsites[callsite.ID] = struct{}{}
		if _, err := decodeFixedHex(callsite.ELFSHA256, 32); err != nil {
			return fmt.Errorf("resolved callsite %s ELF digest: %w", callsite.ID, err)
		}
		if _, err := parseHex64(callsite.LoadBias); err != nil {
			return fmt.Errorf("resolved callsite %s load bias: %w", callsite.ID, err)
		}
		if _, err := parseHex64(callsite.PostIP); err != nil || callsite.Opcode != "0f05" {
			return fmt.Errorf("resolved callsite %s post-IP/opcode mismatch", callsite.ID)
		}
		if first, duplicate := seenPostIPs[callsite.PostIP]; duplicate {
			return fmt.Errorf(
				"resolved callsites %s and %s reuse post-IP %s",
				first,
				callsite.ID,
				callsite.PostIP,
			)
		}
		seenPostIPs[callsite.PostIP] = callsite.ID
	}
	if len(seenCallsites) != len(requiredCallsites) {
		return fmt.Errorf(
			"resolved callsite inventory has %d rows, want %d",
			len(seenCallsites),
			len(requiredCallsites),
		)
	}
	for id := range requiredCallsites {
		if _, ok := seenCallsites[id]; !ok {
			return fmt.Errorf("resolved policy is missing required callsite %s", id)
		}
	}
	sourceTemplate := make(map[string]Source, len(template.Sources))
	for _, source := range template.Sources {
		sourceTemplate[source.ID] = source
	}
	seenSources := make(map[string]struct{}, len(policy.Sources))
	prior = ""
	for _, source := range policy.Sources {
		definition, ok := sourceTemplate[source.ID]
		if !ok || definition.Role != policy.Role || source.ID <= prior {
			return fmt.Errorf("resolved source %s is absent, cross-role, or unsorted", source.ID)
		}
		prior = source.ID
		if _, duplicate := seenSources[source.ID]; duplicate {
			return fmt.Errorf("duplicate resolved source %s", source.ID)
		}
		seenSources[source.ID] = struct{}{}
		if len(source.Rows) != int(definition.CardinalityByVariant[policy.Variant]) {
			return fmt.Errorf("resolved source %s cardinality mismatch", source.ID)
		}
		for rowIndex, row := range source.Rows {
			if len(row) != len(definition.Fields) {
				return fmt.Errorf(
					"resolved source %s row %d field count mismatch",
					source.ID,
					rowIndex,
				)
			}
			for fieldIndex, value := range row {
				if _, err := parseHex64(value); err != nil {
					return fmt.Errorf(
						"resolved source %s row %d field %d: %w",
						source.ID,
						rowIndex,
						fieldIndex,
						err,
					)
				}
				if definition.Fields[fieldIndex].Width == 32 && value[:8] != "00000000" {
					return fmt.Errorf(
						"resolved source %s u32 field has nonzero high word",
						source.ID,
					)
				}
			}
		}
	}
	if len(seenSources) != len(requiredSources) {
		return fmt.Errorf(
			"resolved source inventory has %d rows, want %d",
			len(seenSources),
			len(requiredSources),
		)
	}
	for id := range requiredSources {
		if _, ok := seenSources[id]; !ok {
			return fmt.Errorf("resolved policy is missing required source %s", id)
		}
	}
	if err := validateResolvedControlSources(policy, sourceTemplate); err != nil {
		return err
	}
	expectedKinds := []string{"B0", "C1", "W2", "R2"}
	if policy.Variant == 0 {
		expectedKinds = []string{"H0", "H1", "H2", "H3"}
	}
	if len(policy.Programs) != 4 {
		return errors.New("resolved policy must contain exactly four programs")
	}
	artifactByName := make(map[string]ProgramArtifact, len(bundle.Programs))
	for _, artifact := range bundle.Programs {
		artifactByName[artifact.Name] = artifact
	}
	for index, program := range policy.Programs {
		name := ProgramName(policy.Variant, expectedKinds[index])
		artifact, ok := artifactByName[name]
		if !ok || program.Kind != expectedKinds[index] || program.Profile != artifact.Profile ||
			program.SemanticIRSHA256 != hex.EncodeToString(artifact.SemanticIRSHA256[:]) ||
			program.ObjectSHA256 != hex.EncodeToString(artifact.ObjectSHA256[:]) {
			return fmt.Errorf("resolved program %d does not bind %s", index, name)
		}
	}
	return nil
}

func validateResolvedControlSources(policy *ResolvedPolicy, definitions map[string]Source) error {
	if policy.Variant < 5 || policy.Variant > 7 {
		return nil
	}
	resolved := make(map[string][][]uint64, len(policy.Sources))
	for _, source := range policy.Sources {
		definition := definitions[source.ID]
		rows := make([][]uint64, len(source.Rows))
		for rowIndex, row := range source.Rows {
			rows[rowIndex] = make([]uint64, len(row))
			for fieldIndex, encoded := range row {
				value, err := parseHex64(encoded)
				if err != nil {
					return err
				}
				if definition.Fields[fieldIndex].Width == 32 && value > 0xffffffff {
					return fmt.Errorf(
						"resolved source %s row %d field %d exceeds u32",
						source.ID,
						rowIndex,
						fieldIndex,
					)
				}
				rows[rowIndex][fieldIndex] = value
			}
		}
		resolved[source.ID] = rows
	}
	messageID := fmt.Sprintf("C%d_TERMINAL_MSG_TUPLES", policy.Variant)
	messageRows := resolved[messageID]
	if err := validateResolvedMessageRows(policy.Variant, messageRows); err != nil {
		return err
	}
	if policy.Variant == 6 {
		if err := validateResolvedWorkerPreads(resolved["C6_PROC_MEM_PREAD_TUPLES"]); err != nil {
			return err
		}
	}
	return nil
}

func validateResolvedMessageRows(variant uint8, rows [][]uint64) error {
	wantCount := map[uint8]int{5: 10, 6: 9, 7: 12}[variant]
	if len(rows) != wantCount {
		return fmt.Errorf(
			"resolved C%d message inventory has %d rows, want %d",
			variant,
			len(rows),
			wantCount,
		)
	}
	wantFDs := map[uint8][]uint64{
		5: {3, 3, 3, 3, 3, 3, 3, 196, 196, 196},
		6: {3, 3, 3, 199, 199, 199, 199, 3, 3},
	}
	wantFlags := map[uint8][]uint64{
		5: {0, 0, 0x40000000, 0, 0, 0, 0, 0, 0, 0},
		6: {0x40000000, 0, 0, 0x40000000, 0, 0, 0, 0, 0},
		7: {0x40000000, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	}
	var messagePointer uint64
	for index, row := range rows {
		if len(row) != 3 {
			return fmt.Errorf("resolved C%d message row %d field count mismatch", variant, index)
		}
		if variant != 7 && row[0] != wantFDs[variant][index] {
			return fmt.Errorf("resolved C%d message row %d fd mismatch", variant, index)
		}
		if row[2] != wantFlags[variant][index] {
			return fmt.Errorf("resolved C%d message row %d flag mismatch", variant, index)
		}
		if index == 0 {
			messagePointer = row[1]
		} else if row[1] != messagePointer {
			return fmt.Errorf("resolved C%d message row %d uses a different terminal msghdr", variant, index)
		}
	}
	if messagePointer < 2320 || (messagePointer-2320)%4096 != 0 || messagePointer > ^uint64(0)-56 {
		return fmt.Errorf(
			"resolved C%d terminal msghdr is not base+2320 in one 4096-byte page",
			variant,
		)
	}
	if variant == 7 {
		candidateFD := rows[0][0]
		workerFD := rows[4][0]
		for _, index := range []int{1, 2, 3, 7, 8, 9} {
			if rows[index][0] != candidateFD {
				return fmt.Errorf("resolved C7 candidate message row %d fd mismatch", index)
			}
		}
		for _, index := range []int{5, 6, 10, 11} {
			if rows[index][0] != workerFD {
				return fmt.Errorf("resolved C7 worker message row %d fd mismatch", index)
			}
		}
		if candidateFD == workerFD {
			return errors.New("resolved C7 candidate and worker peer descriptors alias")
		}
	}
	return nil
}

func validateResolvedWorkerPreads(rows [][]uint64) error {
	if len(rows) != 22 {
		return fmt.Errorf("resolved worker proc-mem inventory has %d rows, want 22", len(rows))
	}
	wantLengths := []uint64{
		4096,
		4096,
		65536,
		65536,
		65536,
		65536,
		65536,
		65536,
		65536,
		65536,
		4096,
	}
	total := uint64(0)
	type interval struct{ start, end uint64 }
	intervals := make([]interval, 0, len(rows))
	for index, row := range rows {
		if len(row) != 4 || row[0] != 201 || row[2] != wantLengths[index%11] {
			return fmt.Errorf("resolved worker proc-mem row %d fd/length mismatch", index)
		}
		if row[1] > ^uint64(0)-row[2] {
			return fmt.Errorf("resolved worker proc-mem row %d buffer overflows", index)
		}
		intervals = append(intervals, interval{start: row[1], end: row[1] + row[2]})
		total += row[2]
	}
	if total != 1_073_152 {
		return fmt.Errorf("resolved worker proc-mem total is %d, want 1073152", total)
	}
	for pass := 0; pass < 2; pass++ {
		base := pass * 11
		planBase := rows[base+2][3]
		for chunk := 0; chunk < 8; chunk++ {
			if rows[base+2+chunk][3] != planBase+uint64(chunk)*65536 {
				return fmt.Errorf(
					"resolved worker proc-mem pass %d PlanV5 chunk %d offset mismatch",
					pass,
					chunk,
				)
			}
		}
		if rows[base+10][3] != planBase+524288 {
			return fmt.Errorf("resolved worker proc-mem pass %d tail offset mismatch", pass)
		}
	}
	for index := 0; index < 11; index++ {
		if rows[index][3] != rows[index+11][3] {
			return fmt.Errorf("resolved worker proc-mem pass offsets diverge at row %d", index)
		}
	}
	sort.Slice(intervals, func(i, j int) bool { return intervals[i].start < intervals[j].start })
	for index := 1; index < len(intervals); index++ {
		if intervals[index].start < intervals[index-1].end {
			return errors.New("resolved worker proc-mem destination buffers overlap")
		}
	}
	return nil
}

func requiredResolutionIDs(
	template *Template,
	variant uint8,
) (string, map[string]struct{}, map[string]struct{}, error) {
	if variant > 7 {
		return "", nil, nil, errors.New("resolved variant is outside 0..7")
	}
	rules := make(map[string]Rule, len(template.Rules))
	for _, rule := range template.Rules {
		rules[rule.ID] = rule
	}
	roles := make(map[string]struct{})
	callsiteIDs := make(map[string]struct{})
	memberRuleIDs := make(map[string]struct{})
	for _, program := range template.Programs {
		if program.Variant != variant {
			continue
		}
		for _, member := range program.Members {
			memberRuleIDs[member.RuleID] = struct{}{}
		}
	}
	for id := range memberRuleIDs {
		rule, ok := rules[id]
		if !ok || !ruleHasVariant(rule, variant) {
			return "", nil, nil, fmt.Errorf(
				"resolved variant %d references absent rule %s",
				variant,
				id,
			)
		}
		roles[rule.Role] = struct{}{}
		callsiteIDs[rule.CallsiteID] = struct{}{}
	}
	if len(roles) != 1 {
		return "", nil, nil, fmt.Errorf("resolved variant %d spans %d roles", variant, len(roles))
	}
	role := ""
	for current := range roles {
		role = current
	}
	if err := validateRoleVariant(role, variant); err != nil {
		return "", nil, nil, err
	}
	sourceIDs := make(map[string]struct{})
	for _, source := range template.Sources {
		if source.Role == role && source.CardinalityByVariant[variant] > 0 {
			sourceIDs[source.ID] = struct{}{}
		}
	}
	return role, callsiteIDs, sourceIDs, nil
}

// ResolutionFromPolicy converts a validated role-local policy to the global
// ordinal arrays encoded by symbolic objects. Unused cross-role ordinals stay
// zero and cannot be reached by a validated one-role program.
func ResolutionFromPolicy(template *Template, policy *ResolvedPolicy) (ResolutionValues, error) {
	values := ResolutionValues{
		Callsites: make([]uint64, len(template.Callsites)),
		Sources:   make([][][]uint64, len(template.Sources)),
	}
	callsiteValues := make(map[string]uint64, len(policy.Callsites))
	for _, callsite := range policy.Callsites {
		value, err := parseHex64(callsite.PostIP)
		if err != nil {
			return ResolutionValues{}, err
		}
		callsiteValues[callsite.ID] = value
	}
	for index, callsite := range template.Callsites {
		values.Callsites[index] = callsiteValues[callsite.ID]
	}
	sourceValues := make(map[string][][]uint64, len(policy.Sources))
	for _, source := range policy.Sources {
		rows := make([][]uint64, len(source.Rows))
		for rowIndex, row := range source.Rows {
			rows[rowIndex] = make([]uint64, len(row))
			for fieldIndex, text := range row {
				value, err := parseHex64(text)
				if err != nil {
					return ResolutionValues{}, err
				}
				rows[rowIndex][fieldIndex] = value
			}
		}
		sourceValues[source.ID] = rows
	}
	for index, source := range template.Sources {
		values.Sources[index] = sourceValues[source.ID]
	}
	return values, nil
}

// BuildSyntheticResolvedPolicy creates a deterministic, non-production
// resolution used only by the compiler's closed self-verification command. It
// is explicitly domain-separated and never claims a final ELF or kernel load.
func BuildSyntheticResolvedPolicy(
	template *Template,
	bundle *Bundle,
	variant uint8,
) (*ResolvedPolicy, ResolutionValues, error) {
	if variant > 7 {
		return nil, ResolutionValues{}, errors.New("synthetic variant is outside 0..7")
	}
	role, requiredCallsites, _, err := requiredResolutionIDs(template, variant)
	if err != nil {
		return nil, ResolutionValues{}, err
	}
	elfDigest := sha256.Sum256([]byte(fmt.Sprintf("tetra.seccomp.synthetic-elf.v2\x00%s", role)))
	elfSetPreimage := append([]byte("tetra.seccomp.synthetic-elf-set.v2\x00"), elfDigest[:]...)
	if variant >= 5 {
		elfSetPreimage = []byte("tetra.seccomp.synthetic-control-elf-set.v2\x00")
	}
	elfSetDigest := sha256.Sum256(elfSetPreimage)
	policy := &ResolvedPolicy{
		Schema: ResolvedPolicySchema, ABI: 3, Target: Target,
		TemplateSHA256: hex.EncodeToString(bundle.TemplateSHA256[:]),
		Variant:        variant, Role: role, ELFSetSHA256: hex.EncodeToString(elfSetDigest[:]),
		Callsites: []ResolvedCallsite{}, Sources: []ResolvedSource{}, Programs: []ResolvedProgram{},
	}
	values := ResolutionValues{
		Callsites: make([]uint64, len(template.Callsites)),
		Sources:   make([][][]uint64, len(template.Sources)),
	}
	for index, callsite := range template.Callsites {
		postIP := uint64(0x0000000100000002) + uint64(index)*0x100
		values.Callsites[index] = postIP
		if _, required := requiredCallsites[callsite.ID]; required && callsite.Role == role {
			policy.Callsites = append(policy.Callsites, ResolvedCallsite{
				ID: callsite.ID, ELFSHA256: hex.EncodeToString(elfDigest[:]),
				LoadBias: "0000000000000000", PostIP: fmt.Sprintf("%016x", postIP), Opcode: "0f05",
			})
		}
	}
	sort.Slice(
		policy.Callsites,
		func(i, j int) bool { return policy.Callsites[i].ID < policy.Callsites[j].ID },
	)
	for sourceIndex, source := range template.Sources {
		count := source.CardinalityByVariant[variant]
		values.Sources[sourceIndex] = make([][]uint64, count)
		if count == 0 {
			continue
		}
		resolved := ResolvedSource{ID: source.ID, Rows: make([][]string, count)}
		for row := uint16(0); row < count; row++ {
			values.Sources[sourceIndex][row] = make([]uint64, len(source.Fields))
			resolved.Rows[row] = make([]string, len(source.Fields))
			for fieldIndex, field := range source.Fields {
				value := uint64(sourceIndex+1)<<48 | uint64(row)<<16 | uint64(fieldIndex)
				if field.Width == 32 {
					value &= 0xffffffff
				}
				values.Sources[sourceIndex][row][fieldIndex] = value
				resolved.Rows[row][fieldIndex] = fmt.Sprintf("%016x", value)
			}
		}
		policy.Sources = append(policy.Sources, resolved)
	}
	if err := applySyntheticControlValues(template, policy, &values); err != nil {
		return nil, ResolutionValues{}, err
	}
	sort.Slice(
		policy.Sources,
		func(i, j int) bool { return policy.Sources[i].ID < policy.Sources[j].ID },
	)
	for _, artifact := range bundle.Programs {
		if artifact.Variant == variant {
			policy.Programs = append(policy.Programs, ResolvedProgram{
				Kind: artifact.Kind, Profile: artifact.Profile,
				SemanticIRSHA256: hex.EncodeToString(artifact.SemanticIRSHA256[:]),
				ObjectSHA256:     hex.EncodeToString(artifact.ObjectSHA256[:]),
			})
		}
	}
	if err := ValidateResolvedPolicy(policy, template, bundle); err != nil {
		return nil, ResolutionValues{}, err
	}
	return policy, values, nil
}

func applySyntheticControlValues(
	template *Template,
	policy *ResolvedPolicy,
	values *ResolutionValues,
) error {
	if policy.Variant < 5 || policy.Variant > 7 {
		return nil
	}
	policySources := make(map[string]*ResolvedSource, len(policy.Sources))
	for index := range policy.Sources {
		policySources[policy.Sources[index].ID] = &policy.Sources[index]
	}
	templateIndex := make(map[string]int, len(template.Sources))
	for index, source := range template.Sources {
		templateIndex[source.ID] = index
	}
	setRow := func(sourceID string, row int, fields []uint64) error {
		resolved := policySources[sourceID]
		index, ok := templateIndex[sourceID]
		if resolved == nil || !ok || row < 0 || row >= len(resolved.Rows) ||
			len(fields) != len(resolved.Rows[row]) {
			return fmt.Errorf("synthetic control source %s row %d shape mismatch", sourceID, row)
		}
		for field, value := range fields {
			resolved.Rows[row][field] = fmt.Sprintf("%016x", value)
			values.Sources[index][row][field] = value
		}
		return nil
	}
	messageID := fmt.Sprintf("C%d_TERMINAL_MSG_TUPLES", policy.Variant)
	fds := map[uint8][]uint64{
		5: {3, 3, 3, 3, 3, 3, 3, 196, 196, 196},
		6: {3, 3, 3, 199, 199, 199, 199, 3, 3},
		7: {301, 301, 301, 301, 302, 302, 302, 301, 301, 301, 302, 302},
	}[policy.Variant]
	flags := map[uint8][]uint64{
		5: {0, 0, 0x40000000, 0, 0, 0, 0, 0, 0, 0},
		6: {0x40000000, 0, 0, 0x40000000, 0, 0, 0, 0, 0},
		7: {0x40000000, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	}[policy.Variant]
	messagePointer := uint64(0x0000000080000000) + uint64(policy.Variant)*0x10000 + 2320
	for row := range fds {
		if err := setRow(messageID, row, []uint64{fds[row], messagePointer, flags[row]}); err != nil {
			return err
		}
	}
	if policy.Variant == 6 {
		lengths := []uint64{
			4096,
			4096,
			65536,
			65536,
			65536,
			65536,
			65536,
			65536,
			65536,
			65536,
			4096,
		}
		offsets := make([]uint64, 11)
		offsets[0] = 0x10000000
		offsets[1] = 0x10001000
		for chunk := 0; chunk < 8; chunk++ {
			offsets[2+chunk] = 0x20000000 + uint64(chunk)*65536
		}
		offsets[10] = 0x20000000 + 524288
		buffer := uint64(0x0000000040000000)
		for row := 0; row < 22; row++ {
			length := lengths[row%11]
			if err := setRow("C6_PROC_MEM_PREAD_TUPLES", row, []uint64{201, buffer, length, offsets[row%11]}); err != nil {
				return err
			}
			buffer += length + 4096
		}
	}
	return nil
}

func validateDomain(
	domain Domain,
	variants []uint8,
	role string,
	sources map[string]Source,
) (int, error) {
	switch domain.Kind {
	case "EXACT":
		return 0, validateScalar(domain.Value, variants, role, sources)
	case "UNSIGNED_RANGE":
		if err := validateScalar(domain.Lo, variants, role, sources); err != nil {
			return 0, err
		}
		if err := validateScalar(domain.Hi, variants, role, sources); err != nil {
			return 0, err
		}
		if domain.Lo.Kind == "LITERAL" && domain.Hi.Kind == "LITERAL" {
			lo, _ := parseHex64(domain.Lo.Value)
			hi, _ := parseHex64(domain.Hi.Value)
			if lo > hi {
				return 0, errors.New("unsigned range is reversed")
			}
		}
		return 0, nil
	case "UNSIGNED_SET":
		if len(domain.Values) == 0 || len(domain.Values) > MaximumSetValues {
			return 0, errors.New("unsigned set cardinality is outside 1..64")
		}
		var prior uint64
		for index, scalar := range domain.Values {
			if err := validateScalar(scalar, variants, role, sources); err != nil {
				return 0, err
			}
			if scalar.Kind != "LITERAL" {
				return 0, errors.New("UNSIGNED_SET values must be compile-time literals")
			}
			current, _ := parseHex64(scalar.Value)
			if index > 0 && current <= prior {
				return 0, errors.New("UNSIGNED_SET is not strictly increasing")
			}
			prior = current
		}
		return len(domain.Values), nil
	default:
		return 0, fmt.Errorf("unknown domain kind %q", domain.Kind)
	}
}

func validateScalar(scalar Scalar, variants []uint8, role string, sources map[string]Source) error {
	switch scalar.Kind {
	case "LITERAL":
		_, err := parseHex64(scalar.Value)
		return err
	case "SOURCE":
		source, ok := sources[scalar.SourceID]
		if !ok {
			return fmt.Errorf("unknown source %s", scalar.SourceID)
		}
		if source.Role != role {
			return fmt.Errorf("source %s belongs to role %s, not %s", source.ID, source.Role, role)
		}
		if int(scalar.FieldOrdinal) >= len(source.Fields) {
			return fmt.Errorf("source %s field ordinal is out of range", source.ID)
		}
		for _, variant := range variants {
			if variant > 7 || scalar.RowOrdinal >= source.CardinalityByVariant[variant] {
				return fmt.Errorf(
					"source %s row ordinal is absent for variant %d",
					source.ID,
					variant,
				)
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown scalar kind %q", scalar.Kind)
	}
}

func validateRoleVariant(role string, variant uint8) error {
	want := ""
	switch variant {
	case 0:
		want = "HOST"
	case 5:
		want = "CANDIDATE"
	case 6:
		want = "WORKER"
	case 7:
		want = "CONTROLLER"
	}
	if want != "" && role != want {
		return fmt.Errorf("variant %d requires role %s, got %s", variant, want, role)
	}
	return nil
}

func validatePrograms(programs []Program, rules map[string]Rule) error {
	expected := expectedPrograms()
	if len(programs) != len(expected) {
		return fmt.Errorf("program inventory has %d rows, want %d", len(programs), len(expected))
	}
	byName := make(map[string]Program, len(programs))
	for index, program := range programs {
		want := expected[index]
		if program.Variant != want.Variant || program.Kind != want.Kind ||
			program.Profile != want.Profile {
			return fmt.Errorf(
				"program row %d is %s, want %s",
				index,
				ProgramName(program.Variant, program.Kind),
				ProgramName(want.Variant, want.Kind),
			)
		}
		if program.Profile == "UNUSED_KILL_ONLY" {
			if len(program.Members) != 0 {
				return fmt.Errorf(
					"unused leaf %s has members",
					ProgramName(program.Variant, program.Kind),
				)
			}
		} else if len(program.Members) == 0 {
			return fmt.Errorf("program %s has no reachable action", ProgramName(program.Variant, program.Kind))
		}
		prior := ""
		for _, member := range program.Members {
			if prior != "" && member.RuleID <= prior {
				return fmt.Errorf(
					"program %s members are not strictly sorted",
					ProgramName(program.Variant, program.Kind),
				)
			}
			prior = member.RuleID
			rule, ok := rules[member.RuleID]
			if !ok || !ruleHasVariant(rule, program.Variant) {
				return fmt.Errorf(
					"program %s references absent rule %s",
					ProgramName(program.Variant, program.Kind),
					member.RuleID,
				)
			}
			if member.Action != "ALLOW" && member.Action != "DENY_EPERM" {
				return fmt.Errorf(
					"program %s has unknown action %s",
					ProgramName(program.Variant, program.Kind),
					member.Action,
				)
			}
			if member.Action == "DENY_EPERM" && program.Kind != "H3" {
				return fmt.Errorf("DENY_EPERM appears outside H3")
			}
			if program.Variant >= 5 {
				wantRole := map[uint8]string{5: "CANDIDATE", 6: "WORKER", 7: "CONTROLLER"}[program.Variant]
				if rule.Role != wantRole {
					return fmt.Errorf(
						"program %s reuses cross-role rule %s",
						ProgramName(program.Variant, program.Kind),
						rule.ID,
					)
				}
			}
		}
		byName[ProgramName(program.Variant, program.Kind)] = program
	}
	for variant := uint8(1); variant <= 7; variant++ {
		b0 := memberMap(byName[ProgramName(variant, "B0")])
		c1 := memberMap(byName[ProgramName(variant, "C1")])
		if len(c1) >= len(b0) || !memberSubset(c1, b0, false) {
			return fmt.Errorf("C%d C1 is not a strict predicate-identical subset of B0", variant)
		}
		for _, kind := range []string{"W2", "R2"} {
			child := memberMap(byName[ProgramName(variant, kind)])
			if !memberSubset(child, c1, false) {
				return fmt.Errorf("C%d %s widens C1", variant, kind)
			}
		}
	}
	for _, kind := range []string{"H0", "H1", "H2"} {
		for _, member := range byName[kind].Members {
			if member.Action != "ALLOW" {
				return fmt.Errorf("%s contains non-ALLOW action", kind)
			}
		}
	}
	if !memberSubset(memberMap(byName["H1"]), memberMap(byName["H0"]), false) ||
		!memberSubset(memberMap(byName["H2"]), memberMap(byName["H1"]), false) {
		return errors.New("Host H0/H1/H2 authority widens")
	}
	h2 := memberMap(byName["H2"])
	h3 := byName["H3"]
	denied := make(map[string]struct{})
	for _, member := range h3.Members {
		prior, ok := h2[member.RuleID]
		if !ok {
			return fmt.Errorf("H3 adds absent H2 rule %s", member.RuleID)
		}
		if member.Action == "DENY_EPERM" {
			if prior != "ALLOW" {
				return fmt.Errorf("H3 deny rule %s was not ALLOW in H2", member.RuleID)
			}
			denied[member.RuleID] = struct{}{}
		} else if member.Action != prior {
			return fmt.Errorf("H3 mutates non-clone action for %s", member.RuleID)
		}
	}
	if len(denied) != 8 {
		return fmt.Errorf("H3 has %d active clone denies, want 8", len(denied))
	}
	for index := 0; index < 8; index++ {
		id := fmt.Sprintf("HOST_CLONE_%02d", index)
		if _, ok := denied[id]; !ok {
			return fmt.Errorf("H3 is missing active clone deny %s", id)
		}
	}
	for index := 8; index < 63; index++ {
		id := fmt.Sprintf("HOST_CLONE_%02d", index)
		for _, kind := range []string{"H0", "H1", "H2", "H3"} {
			if _, exists := memberMap(byName[kind])[id]; exists {
				return fmt.Errorf("reserved Host clone row %02d is active in %s", index, kind)
			}
		}
	}
	return nil
}

type controlSourceSpec struct {
	id         string
	role       string
	variant    uint8
	exactCount uint16
	minimum    uint16
	fields     []SourceField
}

func controlSourceSpecs() []controlSourceSpec {
	messageFields := []SourceField{
		{ID: "FD", Width: 32},
		{ID: "MSGHDR", Width: 64},
		{ID: "FLAGS", Width: 32},
	}
	specs := []controlSourceSpec{
		{
			id:         "C5_TERMINAL_MSG_TUPLES",
			role:       "CANDIDATE",
			variant:    5,
			exactCount: 10,
			fields:     messageFields,
		},
		{id: "C5_ADOPTION_TUPLES", role: "CANDIDATE", variant: 5, exactCount: 9},
		{id: "C5_RECEIPT_TUPLES", role: "CANDIDATE", variant: 5, exactCount: 7},
		{id: "C5_PROC_OPEN_TUPLES", role: "CANDIDATE", variant: 5, exactCount: 33},
		{id: "C5_CLOSE_PROOF_TUPLES", role: "CANDIDATE", variant: 5, exactCount: 16},
		{id: "C5_SELF_STOP_TUPLES", role: "CANDIDATE", variant: 5, exactCount: 3},
		{id: "C5_POST_CONT_TUPLES", role: "CANDIDATE", variant: 5, exactCount: 5},
		{
			id:         "C6_TERMINAL_MSG_TUPLES",
			role:       "WORKER",
			variant:    6,
			exactCount: 9,
			fields:     messageFields,
		},
		{id: "C6_BOOTSTRAP_FD_AUDIT_TUPLES", role: "WORKER", variant: 6, exactCount: 24},
		{id: "C6_PROC_ADOPTION_AUDIT_TUPLES", role: "WORKER", variant: 6, exactCount: 28},
		{id: "C6_RECEIPT_READ_TUPLES", role: "WORKER", variant: 6, exactCount: 2},
		{id: "C6_PROC_METADATA_READ_TUPLES", role: "WORKER", variant: 6, exactCount: 5},
		{
			id:         "C6_PROC_MEM_PREAD_TUPLES",
			role:       "WORKER",
			variant:    6,
			exactCount: 22,
			fields: []SourceField{
				{ID: "FD", Width: 32},
				{ID: "BUFFER", Width: 64},
				{ID: "LENGTH", Width: 64},
				{ID: "OFFSET", Width: 64},
			},
		},
		{id: "C6_RESULT_WRITE_SEAL_TUPLES", role: "WORKER", variant: 6, exactCount: 10},
		{id: "C6_CLOSE_EXIT_TUPLES", role: "WORKER", variant: 6, exactCount: 29},
		{
			id:         "C7_TERMINAL_MSG_TUPLES",
			role:       "CONTROLLER",
			variant:    7,
			exactCount: 12,
			fields:     messageFields,
		},
		{id: "C7_CHILD_LAUNCH_TUPLES", role: "CONTROLLER", variant: 7, exactCount: 18},
		{id: "C7_TRACE_DEADLINE_TUPLES", role: "CONTROLLER", variant: 7, exactCount: 5},
		{id: "C7_POST_READY_OBJECT_TUPLES", role: "CONTROLLER", variant: 7, exactCount: 39},
		{
			id: "C7_RECEIPT_READBACK_FSTAT_TUPLES", role: "CONTROLLER",
			variant: 7, exactCount: 2,
			fields: []SourceField{{ID: "FD", Width: 32}, {ID: "STATBUF", Width: 64}},
		},
		{
			id: "C7_RECEIPT_READBACK_PREAD64_TUPLES", role: "CONTROLLER",
			variant: 7, exactCount: 1,
			fields: []SourceField{
				{ID: "FD", Width: 32}, {ID: "BUFFER", Width: 64},
				{ID: "LENGTH", Width: 64}, {ID: "OFFSET", Width: 64},
			},
		},
		{
			id: "C7_RECEIPT_READBACK_FCNTL_TUPLES", role: "CONTROLLER",
			variant: 7, exactCount: 3,
			fields: []SourceField{
				{ID: "FD", Width: 32}, {ID: "COMMAND", Width: 32},
				{ID: "ARG", Width: 64},
			},
		},
		{id: "C7_STOP_CONT_REAP_TUPLES", role: "CONTROLLER", variant: 7, exactCount: 11},
		{id: "C7_RESULT_VERIFY_CLOSE_TUPLES", role: "CONTROLLER", variant: 7, exactCount: 35},
	}
	for index := range specs {
		if len(specs[index].fields) == 0 {
			specs[index].fields = controlSealArgumentFieldsV3(specs[index].id)
		}
	}
	return specs
}

func validateFrozenControlSources(sources map[string]Source) error {
	allowed := make(map[uint8]map[string]struct{})
	for _, want := range controlSourceSpecs() {
		if allowed[want.variant] == nil {
			allowed[want.variant] = make(map[string]struct{})
		}
		allowed[want.variant][want.id] = struct{}{}
		source, ok := sources[want.id]
		count := uint16(0)
		if ok {
			count = source.CardinalityByVariant[want.variant]
		}
		if !ok || source.Role != want.role ||
			(want.exactCount != 0 && count != want.exactCount) ||
			(want.minimum != 0 && count < want.minimum) {
			return fmt.Errorf(
				"frozen control source %s is absent or has wrong role/cardinality",
				want.id,
			)
		}
		if len(want.fields) != 0 && !sameSourceFields(source.Fields, want.fields) {
			return fmt.Errorf("frozen control source %s field ABI mismatch", want.id)
		}
		for variant, current := range source.CardinalityByVariant {
			if uint8(variant) != want.variant && current != 0 {
				return fmt.Errorf("control source %s leaks into variant %d", want.id, variant)
			}
		}
	}
	for _, source := range sources {
		for variant := uint8(5); variant <= 7; variant++ {
			if source.CardinalityByVariant[variant] == 0 {
				continue
			}
			if _, ok := allowed[variant][source.ID]; !ok {
				return fmt.Errorf(
					"variant %d activates undeclared control source %s",
					variant,
					source.ID,
				)
			}
		}
	}
	for _, forbidden := range []string{"R_SENDMSG", "R_RECVMSG", "CONTROL_TERMINAL_UNION"} {
		if _, exists := sources[forbidden]; exists {
			return fmt.Errorf("forbidden generic control source %s", forbidden)
		}
	}
	return nil
}

func sameSourceFields(actual, expected []SourceField) bool {
	if len(actual) != len(expected) {
		return false
	}
	for index := range actual {
		if actual[index] != expected[index] {
			return false
		}
	}
	return true
}

func validateControlMessageTopology(template *Template, rules map[string]Rule) error {
	type messageSpec struct {
		prefix  string
		role    string
		variant uint8
		numbers []uint32
	}
	for _, spec := range []messageSpec{
		{"C5M", "CANDIDATE", 5,
			[]uint32{46, 47, 47, 46, 47, 46, 47, 46, 46, 47}},
		{"C6M", "WORKER", 6,
			[]uint32{47, 46, 47, 47, 47, 46, 47, 46, 47}},
		{"C7M", "CONTROLLER", 7,
			[]uint32{47, 46, 46, 47, 46, 47, 46, 46, 47, 46, 47, 46}},
	} {
		sourceID := fmt.Sprintf("C%d_TERMINAL_MSG_TUPLES", spec.variant)
		for index, wantNumber := range spec.numbers {
			id := fmt.Sprintf("%s%02d", spec.prefix, index)
			rule, ok := rules[id]
			if !ok || rule.Role != spec.role || rule.CallsiteID != id || len(rule.Tuples) != 1 ||
				len(rule.Tuples[0].Variants) != 1 || rule.Tuples[0].Variants[0] != spec.variant {
				return fmt.Errorf("frozen control message row %s is absent or substituted", id)
			}
			nr, _ := parseHex32(rule.SyscallNR)
			if nr != wantNumber {
				return fmt.Errorf(
					"control message row %s syscall is %d, want %d",
					id,
					nr,
					wantNumber,
				)
			}
			callsite := findCallsite(template.Callsites, id)
			wantSymbol := strings.ToLower(fmt.Sprintf("tetra_%s_%s_v1", spec.prefix[:2], id))
			if callsite == nil || callsite.Symbol != wantSymbol {
				return fmt.Errorf("control message row %s wrapper symbol mismatch", id)
			}
			tuple := rule.Tuples[0]
			for argument := 0; argument < 3; argument++ {
				if !isExactSourceDomain(
					tuple.Args[argument],
					sourceID,
					uint16(index),
					uint16(argument),
				) {
					return fmt.Errorf(
						"control message row %s argument %d is not its exact source field",
						id,
						argument,
					)
				}
			}
			for argument := 3; argument < 6; argument++ {
				if !isExactLiteralDomain(tuple.Args[argument], 0) {
					return fmt.Errorf(
						"control message row %s argument %d is not exact zero",
						id,
						argument,
					)
				}
			}
		}
	}
	return nil
}

func validateControlSyscallBoundary(rules map[string]Rule) error {
	allowed := map[uint8]map[uint32]struct{}{
		5: syscallSet(3, 5, 17, 18, 39, 46, 47, 72, 157, 158, 186, 231, 234, 292, 437),
		6: syscallSet(0, 3, 5, 17, 18, 46, 47, 72, 231),
		7: syscallSet(
			0,
			3,
			5,
			17,
			46,
			47,
			53,
			54,
			55,
			72,
			231,
			247,
			283,
			286,
			292,
			319,
			322,
			424,
			435,
			437,
		),
	}
	messageRules := make(map[string]struct{}, 31)
	for variant, count := range map[uint8]int{5: 10, 6: 9, 7: 12} {
		for index := 0; index < count; index++ {
			messageRules[fmt.Sprintf("C%dM%02d", variant, index)] = struct{}{}
		}
	}
	for _, rule := range rules {
		number, err := parseHex32(rule.SyscallNR)
		if err != nil {
			return err
		}
		for variant := uint8(5); variant <= 7; variant++ {
			if !ruleHasVariant(rule, variant) {
				continue
			}
			if _, ok := allowed[variant][number]; !ok {
				return fmt.Errorf(
					"control rule %s admits forbidden C%d syscall %d",
					rule.ID,
					variant,
					number,
				)
			}
			if number == 46 || number == 47 {
				if _, ok := messageRules[rule.ID]; !ok {
					return fmt.Errorf("control rule %s adds a generic sendmsg/recvmsg row", rule.ID)
				}
			}
		}
	}
	return nil
}

func syscallSet(numbers ...uint32) map[uint32]struct{} {
	result := make(map[uint32]struct{}, len(numbers))
	for _, number := range numbers {
		result[number] = struct{}{}
	}
	return result
}

func isExactSourceDomain(domain Domain, sourceID string, row, field uint16) bool {
	return domain.Kind == "EXACT" && domain.Value.Kind == "SOURCE" &&
		domain.Value.SourceID == sourceID && domain.Value.RowOrdinal == row &&
		domain.Value.FieldOrdinal == field
}

func isExactLiteralDomain(domain Domain, value uint64) bool {
	if domain.Kind != "EXACT" || domain.Value.Kind != "LITERAL" {
		return false
	}
	parsed, err := parseHex64(domain.Value.Value)
	return err == nil && parsed == value
}

type controlSourceRow struct {
	source string
	row    uint16
}

func validateControlPolicyClosure(
	template *Template,
	rules map[string]Rule,
	sources map[string]Source,
) error {
	programs := make(map[string]Program, len(template.Programs))
	for _, program := range template.Programs {
		programs[ProgramName(program.Variant, program.Kind)] = program
	}
	selected := map[uint8]string{5: "C5_R2", 6: "C6_W2", 7: "C7_R2"}
	for variant := uint8(5); variant <= 7; variant++ {
		program := programs[selected[variant]]
		allowed := make(map[string]Source)
		for _, spec := range controlSourceSpecs() {
			if spec.variant == variant {
				allowed[spec.id] = sources[spec.id]
			}
		}
		used := make(map[controlSourceRow]int)
		memberIDs := make(map[string]struct{}, len(program.Members))
		for _, member := range program.Members {
			memberIDs[member.RuleID] = struct{}{}
			if member.Action != "ALLOW" {
				return fmt.Errorf(
					"selected control program %s contains non-ALLOW member %s",
					selected[variant],
					member.RuleID,
				)
			}
			rule := rules[member.RuleID]
			activeTuples := 0
			for _, tuple := range rule.Tuples {
				if !containsVariant(tuple.Variants, variant) {
					continue
				}
				activeTuples++
				rows := tupleControlSourceRows(tuple, allowed)
				if len(rows) != 1 {
					return fmt.Errorf(
						"selected control tuple %s maps to %d source rows, want exactly one",
						tuple.ID,
						len(rows),
					)
				}
				for row := range rows {
					source := allowed[row.source]
					if err := validateControlTupleArguments(
						tuple,
						source,
						row.row,
					); err != nil {
						return fmt.Errorf(
							"selected control tuple %s: %w",
							tuple.ID,
							err,
						)
					}
					used[row]++
				}
			}
			if activeTuples == 0 {
				return fmt.Errorf(
					"selected control member %s has no tuple for variant %d",
					member.RuleID,
					variant,
				)
			}
		}
		messageCount := map[uint8]int{5: 10, 6: 9, 7: 12}[variant]
		for index := 0; index < messageCount; index++ {
			id := fmt.Sprintf("C%dM%02d", variant, index)
			if _, ok := memberIDs[id]; !ok {
				return fmt.Errorf(
					"selected control program %s is missing message rule %s",
					selected[variant],
					id,
				)
			}
		}
		for sourceID, source := range allowed {
			for row := uint16(0); row < source.CardinalityByVariant[variant]; row++ {
				count := used[controlSourceRow{source: sourceID, row: row}]
				if count != 1 {
					return fmt.Errorf(
						"selected control program %s uses %s row %d %d times, want exactly once",
						selected[variant],
						sourceID,
						row,
						count,
					)
				}
			}
		}
		if err := validateFrozenControlSyscallSequences(program, rules, allowed, variant); err != nil {
			return err
		}
		if variant == 5 {
			if err := validateCandidateUniqueCallsites(program, rules); err != nil {
				return err
			}
		}
		if variant == 6 {
			if err := validateWorkerPreadTemplate(program, rules); err != nil {
				return err
			}
		}
		if variant == 7 {
			if err := validateControllerUniqueCallsites(program, rules); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateControlTupleArguments(
	tuple Tuple,
	source Source,
	row uint16,
) error {
	if len(source.Fields) > 6 || len(tuple.Args) != 6 {
		return errors.New("source field count cannot bind six syscall arguments")
	}
	expected := controlSealSourceArgsV3(source.ID, row, len(source.Fields))
	if len(source.Fields) == 6 ||
		source.ID == "C6_PROC_MEM_PREAD_TUPLES" {
		expected = controlSealOperationArgsV3(source.ID, row)
	}
	for argument := range expected {
		if !sameControlExactDomain(tuple.Args[argument], expected[argument]) {
			return fmt.Errorf("argument %d does not match the frozen operation", argument)
		}
	}
	return nil
}

func sameControlExactDomain(actual, expected Domain) bool {
	if actual.Kind != "EXACT" || expected.Kind != "EXACT" ||
		actual.Value.Kind != expected.Value.Kind {
		return false
	}
	if actual.Value.Kind == "LITERAL" {
		return actual.Value.Value == expected.Value.Value
	}
	return actual.Value.SourceID == expected.Value.SourceID &&
		actual.Value.RowOrdinal == expected.Value.RowOrdinal &&
		actual.Value.FieldOrdinal == expected.Value.FieldOrdinal
}

func validateCandidateUniqueCallsites(program Program, rules map[string]Rule) error {
	seen := make(map[string]string)
	for _, member := range program.Members {
		rule := rules[member.RuleID]
		for _, tuple := range rule.Tuples {
			if !containsVariant(tuple.Variants, 5) {
				continue
			}
			rows := tupleControlSourceRows(tuple, map[string]Source{
				"C5_ADOPTION_TUPLES":    {},
				"C5_RECEIPT_TUPLES":     {},
				"C5_PROC_OPEN_TUPLES":   {},
				"C5_CLOSE_PROOF_TUPLES": {},
				"C5_SELF_STOP_TUPLES":   {},
				"C5_POST_CONT_TUPLES":   {},
			})
			if len(rows) == 0 {
				continue
			}
			if len(rule.Tuples) != 1 {
				return fmt.Errorf("candidate operation rule %s does not own one tuple", rule.ID)
			}
			if prior, duplicate := seen[rule.CallsiteID]; duplicate {
				return fmt.Errorf(
					"candidate operation rules %s and %s reuse callsite %s",
					prior,
					rule.ID,
					rule.CallsiteID,
				)
			}
			seen[rule.CallsiteID] = rule.ID
		}
	}
	if len(seen) != 73 {
		return fmt.Errorf(
			"candidate non-message topology has %d unique callsites, want 73",
			len(seen),
		)
	}
	return nil
}

func validateFrozenControlSyscallSequences(
	program Program,
	rules map[string]Rule,
	allowed map[string]Source,
	variant uint8,
) error {
	expected := frozenControlSyscallSequences(variant)
	if len(expected) == 0 {
		return nil
	}
	observed := make(map[string][]uint32, len(expected))
	seen := make(map[controlSourceRow]struct{})
	for sourceID, numbers := range expected {
		source, ok := allowed[sourceID]
		if !ok || int(source.CardinalityByVariant[variant]) != len(numbers) {
			return fmt.Errorf("control source %s syscall cardinality mismatch", sourceID)
		}
		observed[sourceID] = make([]uint32, len(numbers))
	}
	for _, member := range program.Members {
		rule := rules[member.RuleID]
		number, err := parseHex32(rule.SyscallNR)
		if err != nil {
			return err
		}
		for _, tuple := range rule.Tuples {
			if !containsVariant(tuple.Variants, variant) {
				continue
			}
			rows := tupleControlSourceRows(tuple, allowed)
			if len(rows) != 1 {
				continue
			}
			for row := range rows {
				numbers, exact := observed[row.source]
				if !exact {
					continue
				}
				if _, duplicate := seen[row]; duplicate || int(row.row) >= len(numbers) {
					return fmt.Errorf(
						"control source %s row %d syscall is duplicated or out of range",
						row.source,
						row.row,
					)
				}
				seen[row] = struct{}{}
				numbers[row.row] = number
			}
		}
	}
	for sourceID, want := range expected {
		got := observed[sourceID]
		for row := range want {
			key := controlSourceRow{source: sourceID, row: uint16(row)}
			if _, ok := seen[key]; !ok || got[row] != want[row] {
				return fmt.Errorf(
					"control source %s row %d syscall is %d, want %d",
					sourceID, row, got[row], want[row],
				)
			}
		}
	}
	return nil
}

func frozenControlSyscallSequences(variant uint8) map[string][]uint32 {
	switch variant {
	case 5:
		return map[string][]uint32{
			"C5_ADOPTION_TUPLES": {72, 292, 3, 72, 3, 72, 292, 3, 72},
			"C5_RECEIPT_TUPLES":  {18, 72, 72, 17, 5, 72, 72},
			"C5_PROC_OPEN_TUPLES": append(
				append(repeatControlSyscall(72, 6), repeatControlSyscall(437, 6)...),
				repeatControlPattern([]uint32{5, 72, 72}, 7)...),
			"C5_CLOSE_PROOF_TUPLES": repeatControlPattern([]uint32{3, 72}, 8),
			"C5_SELF_STOP_TUPLES":   {39, 186, 234},
			"C5_POST_CONT_TUPLES":   {157, 158, 3, 72, 231},
		}
	case 6:
		return map[string][]uint32{
			"C6_BOOTSTRAP_FD_AUDIT_TUPLES": append(
				repeatControlSyscall(72, 6),
				repeatControlPattern([]uint32{5, 72, 72}, 6)...),
			"C6_PROC_ADOPTION_AUDIT_TUPLES": append(
				repeatControlSyscall(72, 7),
				repeatControlPattern([]uint32{5, 72, 72}, 7)...),
			"C6_RECEIPT_READ_TUPLES":       {18, 17},
			"C6_PROC_METADATA_READ_TUPLES": repeatControlSyscall(0, 5),
			"C6_PROC_MEM_PREAD_TUPLES":     repeatControlSyscall(17, 22),
			"C6_RESULT_WRITE_SEAL_TUPLES":  repeatControlPattern([]uint32{18, 72, 72, 5, 17}, 2),
			"C6_CLOSE_EXIT_TUPLES":         append(repeatControlPattern([]uint32{3, 72}, 14), 231),
		}
	case 7:
		postReady := []uint32{319, 319, 319, 53, 54, 55, 54, 55, 437, 437, 437, 437}
		postReady = append(postReady, repeatControlPattern([]uint32{5, 72, 72}, 9)...)
		resultClose := []uint32{17, 17}
		resultClose = append(resultClose, repeatControlPattern([]uint32{3, 72}, 16)...)
		resultClose = append(resultClose, 231)
		return map[string][]uint32{
			"C7_CHILD_LAUNCH_TUPLES": {
				53, 53, 54, 55, 54, 55, 54, 55, 54, 55,
				435, 435, 292, 292, 322, 322, 3, 3,
			},
			"C7_TRACE_DEADLINE_TUPLES":    {0, 0, 283, 286, 0},
			"C7_POST_READY_OBJECT_TUPLES": postReady,
			"C7_STOP_CONT_REAP_TUPLES": {
				247,
				247,
				247,
				424,
				247,
				247,
				247,
				424,
				247,
				424,
				247,
			},
			"C7_RESULT_VERIFY_CLOSE_TUPLES": resultClose,
		}
	default:
		return nil
	}
}

func validateControllerUniqueCallsites(program Program, rules map[string]Rule) error {
	sources := map[string]struct{}{
		"C7_CHILD_LAUNCH_TUPLES":        {},
		"C7_TRACE_DEADLINE_TUPLES":      {},
		"C7_POST_READY_OBJECT_TUPLES":   {},
		"C7_STOP_CONT_REAP_TUPLES":      {},
		"C7_RESULT_VERIFY_CLOSE_TUPLES": {},
	}
	seenRows := make(map[controlSourceRow]struct{}, 108)
	seenCallsites := make(map[string]struct{}, 108)
	for _, member := range program.Members {
		rule := rules[member.RuleID]
		for _, tuple := range rule.Tuples {
			if !containsVariant(tuple.Variants, 7) {
				continue
			}
			var matched controlSourceRow
			found := false
			for sourceID := range sources {
				row, ok := exactSourceRowInArgs(tuple.Args, sourceID)
				if ok {
					matched = controlSourceRow{source: sourceID, row: row}
					found = true
					break
				}
			}
			if !found {
				continue
			}
			if len(rule.Tuples) != 1 {
				return fmt.Errorf("controller operation rule %s does not own one tuple", rule.ID)
			}
			if _, duplicate := seenRows[matched]; duplicate {
				return fmt.Errorf(
					"controller source %s row %d is duplicated",
					matched.source,
					matched.row,
				)
			}
			if _, duplicate := seenCallsites[rule.CallsiteID]; duplicate {
				return fmt.Errorf("controller operation callsite %s is reused", rule.CallsiteID)
			}
			seenRows[matched] = struct{}{}
			seenCallsites[rule.CallsiteID] = struct{}{}
		}
	}
	if len(seenRows) != 108 || len(seenCallsites) != 108 {
		return fmt.Errorf(
			"controller non-message topology has %d rows and %d callsites, want 108 each",
			len(seenRows),
			len(seenCallsites),
		)
	}
	return nil
}

func repeatControlSyscall(number uint32, count int) []uint32 {
	result := make([]uint32, count)
	for index := range result {
		result[index] = number
	}
	return result
}

func repeatControlPattern(pattern []uint32, count int) []uint32 {
	result := make([]uint32, 0, len(pattern)*count)
	for range count {
		result = append(result, pattern...)
	}
	return result
}

func tupleControlSourceRows(tuple Tuple, allowed map[string]Source) map[controlSourceRow]struct{} {
	result := make(map[controlSourceRow]struct{})
	add := func(scalar Scalar) {
		if scalar.Kind != "SOURCE" {
			return
		}
		if _, ok := allowed[scalar.SourceID]; ok {
			result[controlSourceRow{source: scalar.SourceID, row: scalar.RowOrdinal}] = struct{}{}
		}
	}
	for _, domain := range tuple.Args {
		switch domain.Kind {
		case "EXACT":
			add(domain.Value)
		case "UNSIGNED_RANGE":
			add(domain.Lo)
			add(domain.Hi)
		case "UNSIGNED_SET":
			for _, value := range domain.Values {
				add(value)
			}
		}
	}
	return result
}

func validateWorkerPreadTemplate(program Program, rules map[string]Rule) error {
	const sourceID = "C6_PROC_MEM_PREAD_TUPLES"
	seenRows := make(map[uint16]struct{}, 22)
	seenCallsites := make(map[string]struct{}, 22)
	for _, member := range program.Members {
		rule := rules[member.RuleID]
		for _, tuple := range rule.Tuples {
			if !containsVariant(tuple.Variants, 6) {
				continue
			}
			row, ok := exactSourceRowInArgs(tuple.Args, sourceID)
			if !ok {
				continue
			}
			number, _ := parseHex32(rule.SyscallNR)
			if number != 17 || len(rule.Tuples) != 1 {
				return fmt.Errorf("worker proc-mem row %d is not one exact pread64 rule", row)
			}
			if _, duplicate := seenRows[row]; duplicate {
				return fmt.Errorf("worker proc-mem row %d is duplicated", row)
			}
			if _, duplicate := seenCallsites[rule.CallsiteID]; duplicate {
				return fmt.Errorf("worker proc-mem callsite %s is reused", rule.CallsiteID)
			}
			seenRows[row] = struct{}{}
			seenCallsites[rule.CallsiteID] = struct{}{}
			expected := controlSealOperationArgsV3(sourceID, row)
			for argument := range expected {
				if !sameControlExactDomain(tuple.Args[argument], expected[argument]) {
					return fmt.Errorf(
						"worker proc-mem row %d argument %d differs from the frozen pread64 operation",
						row,
						argument,
					)
				}
			}
		}
	}
	if len(seenRows) != 22 {
		return fmt.Errorf("worker proc-mem template has %d unique rows, want 22", len(seenRows))
	}
	for row := uint16(0); row < 22; row++ {
		if _, ok := seenRows[row]; !ok {
			return fmt.Errorf("worker proc-mem template is missing row %d", row)
		}
	}
	return nil
}

func exactSourceRowInArgs(arguments []Domain, sourceID string) (uint16, bool) {
	var row uint16
	found := false
	for _, domain := range arguments {
		if domain.Kind != "EXACT" || domain.Value.Kind != "SOURCE" ||
			domain.Value.SourceID != sourceID {
			continue
		}
		if found && row != domain.Value.RowOrdinal {
			return 0, false
		}
		row = domain.Value.RowOrdinal
		found = true
	}
	return row, found
}

func findCallsite(callsites []Callsite, id string) *Callsite {
	for index := range callsites {
		if callsites[index].ID == id {
			return &callsites[index]
		}
	}
	return nil
}

func memberMap(program Program) map[string]string {
	result := make(map[string]string, len(program.Members))
	for _, member := range program.Members {
		result[member.RuleID] = member.Action
	}
	return result
}

func memberSubset(child, parent map[string]string, allowH3Transition bool) bool {
	for id, action := range child {
		parentAction, ok := parent[id]
		if !ok ||
			(action != parentAction && !(allowH3Transition && action == "DENY_EPERM" && parentAction == "ALLOW")) {
			return false
		}
	}
	return true
}

func ruleHasVariant(rule Rule, variant uint8) bool {
	for _, tuple := range rule.Tuples {
		for _, current := range tuple.Variants {
			if current == variant {
				return true
			}
		}
	}
	return false
}

func strictlyIncreasingVariants(variants []uint8) bool {
	for index, variant := range variants {
		if variant > 7 || (index > 0 && variant <= variants[index-1]) {
			return false
		}
	}
	return true
}

func validateID(value string) error {
	if len(value) == 0 || len(value) > 64 || value[0] < 'A' || value[0] > 'Z' {
		return fmt.Errorf("identifier %q does not match [A-Z][A-Z0-9_]{0,63}", value)
	}
	for _, character := range []byte(value[1:]) {
		if (character < 'A' || character > 'Z') && (character < '0' || character > '9') &&
			character != '_' {
			return fmt.Errorf("identifier %q does not match [A-Z][A-Z0-9_]{0,63}", value)
		}
	}
	return nil
}

func printableASCII(value string, minimum, maximum int) bool {
	if len(value) < minimum || len(value) > maximum {
		return false
	}
	for _, character := range []byte(value) {
		if character < 0x21 || character > 0x7e {
			return false
		}
	}
	return true
}

func decodeFixedHex(value string, bytesCount int) ([]byte, error) {
	if len(value) != bytesCount*2 || strings.ToLower(value) != value {
		return nil, fmt.Errorf("want %d lowercase hexadecimal digits", bytesCount*2)
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || hex.EncodeToString(decoded) != value {
		return nil, errors.New("noncanonical hexadecimal value")
	}
	return decoded, nil
}

func parseHex32(value string) (uint32, error) {
	if _, err := decodeFixedHex(value, 4); err != nil {
		return 0, err
	}
	parsed, err := strconv.ParseUint(value, 16, 32)
	return uint32(parsed), err
}

func parseHex64(value string) (uint64, error) {
	if _, err := decodeFixedHex(value, 8); err != nil {
		return 0, err
	}
	return strconv.ParseUint(value, 16, 64)
}

package toon

import (
	"encoding"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

type hostVisit struct {
	typeOf reflect.Type
	ptr    uintptr
}

type hostNormalizer struct {
	limits Limits
	active map[hostVisit]struct{}
	values int
}

func normalizeHostValue(input any, limits Limits) (value, error) {
	limits = normalizedLimits(limits)
	normalizer := hostNormalizer{limits: limits, active: make(map[hostVisit]struct{})}
	return normalizer.convert(reflect.ValueOf(input), 0)
}

func normalizedLimits(limits Limits) Limits {
	if limits == (Limits{}) {
		return DefaultLimits()
	}
	return limits
}

func (n *hostNormalizer) convert(current reflect.Value, depth int) (value, error) {
	if n.limits.MaxDepth > 0 && depth > n.limits.MaxDepth {
		return value{}, toonError(CodeLimitDepth, 0, 0, "maximum host nesting depth exceeded")
	}
	n.values++
	if n.limits.MaxValues > 0 && n.values > n.limits.MaxValues {
		return value{}, toonError(CodeLimitValues, 0, 0, "maximum total values exceeded")
	}
	if !current.IsValid() {
		return value{kind: nullKind}, nil
	}
	if current.Kind() == reflect.Interface {
		if current.IsNil() {
			return value{kind: nullKind}, nil
		}
		return n.convert(current.Elem(), depth)
	}
	if current.CanInterface() {
		if marshaler, ok := current.Interface().(json.Marshaler); ok {
			raw, err := marshaler.MarshalJSON()
			if err != nil {
				return value{}, unsupportedValueError(current.Interface(), err)
			}
			return parseOrderedJSON(raw, n.limits)
		}
	}
	if current.Kind() == reflect.Pointer {
		if current.IsNil() {
			return value{kind: nullKind}, nil
		}
		visit := hostVisit{typeOf: current.Type(), ptr: current.Pointer()}
		if _, exists := n.active[visit]; exists {
			return value{}, toonError(CodeCycle, 0, 0, "pointer cycle detected")
		}
		n.active[visit] = struct{}{}
		defer delete(n.active, visit)
		return n.convert(current.Elem(), depth)
	}
	if (current.Kind() == reflect.Map || current.Kind() == reflect.Slice) && !current.IsNil() {
		visit := hostVisit{typeOf: current.Type(), ptr: current.Pointer()}
		if visit.ptr != 0 {
			if _, exists := n.active[visit]; exists {
				return value{}, toonError(CodeCycle, 0, 0, "container cycle detected")
			}
			n.active[visit] = struct{}{}
			defer delete(n.active, visit)
		}
	}
	if current.CanInterface() {
		if raw, err := json.Marshal(current.Interface()); err == nil {
			return parseOrderedJSON(raw, n.limits)
		}
	}
	switch current.Kind() {
	case reflect.Float32, reflect.Float64:
		floating := current.Float()
		if math.IsNaN(floating) || math.IsInf(floating, 0) {
			return value{kind: nullKind}, nil
		}
		return value{kind: numberKind, number: strconv.FormatFloat(floating, 'g', -1, current.Type().Bits())}, nil
	case reflect.Slice:
		if current.IsNil() {
			return value{kind: nullKind}, nil
		}
		fallthrough
	case reflect.Array:
		if n.limits.MaxArrayLen > 0 && current.Len() > n.limits.MaxArrayLen {
			return value{}, toonError(CodeLimitArrayItems, 0, 0, "maximum array items exceeded")
		}
		items := make([]value, 0, current.Len())
		for index := 0; index < current.Len(); index++ {
			item, err := n.convert(current.Index(index), depth+1)
			if err != nil {
				return value{}, err
			}
			items = append(items, item)
		}
		return value{kind: arrayKind, array: items}, nil
	case reflect.Map:
		if current.IsNil() {
			return value{kind: nullKind}, nil
		}
		if n.limits.MaxObjectKeys > 0 && current.Len() > n.limits.MaxObjectKeys {
			return value{}, toonError(CodeLimitObjectKeys, 0, 0, "maximum object keys exceeded")
		}
		type mapEntry struct {
			name string
			key  reflect.Value
		}
		entries := make([]mapEntry, 0, current.Len())
		for _, key := range current.MapKeys() {
			name, err := hostMapKey(key)
			if err != nil {
				return value{}, err
			}
			entries = append(entries, mapEntry{name: name, key: key})
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
		for index := 1; index < len(entries); index++ {
			if entries[index-1].name == entries[index].name {
				return value{}, toonError(CodeDuplicateKey, 0, 0, "map keys encode to duplicate JSON names")
			}
		}
		members := make([]member, 0, len(entries))
		for _, entry := range entries {
			item, err := n.convert(current.MapIndex(entry.key), depth+1)
			if err != nil {
				return value{}, err
			}
			members = append(members, member{name: entry.name, value: item})
		}
		return value{kind: objectKind, object: members}, nil
	case reflect.Struct:
		members := make([]member, 0, current.NumField())
		typeOf := current.Type()
		for index := 0; index < current.NumField(); index++ {
			field := typeOf.Field(index)
			if field.PkgPath != "" {
				continue
			}
			name, omitEmpty, skip := jsonFieldName(field)
			if skip || omitEmpty && current.Field(index).IsZero() {
				continue
			}
			item, err := n.convert(current.Field(index), depth+1)
			if err != nil {
				return value{}, err
			}
			members = append(members, member{name: name, value: item})
		}
		return value{kind: objectKind, object: members}, nil
	case reflect.Invalid:
		return value{kind: nullKind}, nil
	default:
		if current.CanInterface() {
			return value{}, unsupportedValueError(current.Interface(), fmt.Errorf("unsupported kind %s", current.Kind()))
		}
		return value{}, toonError(CodeUnsupportedValue, 0, 0, "unsupported inaccessible host value")
	}
}

func hostMapKey(key reflect.Value) (string, error) {
	if key.Kind() == reflect.String {
		return key.String(), nil
	}
	if key.CanInterface() {
		if marshaler, ok := key.Interface().(encoding.TextMarshaler); ok {
			raw, err := marshaler.MarshalText()
			return string(raw), err
		}
	}
	switch key.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(key.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(key.Uint(), 10), nil
	default:
		return "", toonError(CodeUnsupportedValue, 0, 0, "unsupported map key type "+key.Type().String())
	}
}

func jsonFieldName(field reflect.StructField) (name string, omitEmpty bool, skip bool) {
	tag := field.Tag.Get("json")
	if tag == "-" {
		return "", false, true
	}
	parts := strings.Split(tag, ",")
	name = parts[0]
	if name == "" {
		name = field.Name
	}
	for _, option := range parts[1:] {
		if option == "omitempty" {
			omitEmpty = true
		}
	}
	return name, omitEmpty, false
}

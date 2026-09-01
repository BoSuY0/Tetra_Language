package outputformat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/internal/toon"
)

var rootTOONHeader = regexp.MustCompile(`^\[(?:0|[1-9][0-9]*)(?:\t|\|)?\](?:\{[^\r\n]*\})?:`)

const (
	Auto = "auto"
	Text = "text"
	JSON = "json"
	TOON = "toon"
	Both = "both"

	ExtensionJSON = ".json"
	ExtensionTOON = ".toon"

	MediaTypeJSON = "application/json"
	MediaTypeTOON = "text/toon; charset=utf-8"
)

func Structured(format string) bool {
	format = Normalize(format)
	return format == JSON || format == TOON
}

func StructuredOrBoth(format string) bool {
	format = Normalize(format)
	return Structured(format) || format == Both
}

func Normalize(format string) string {
	return strings.ToLower(strings.TrimSpace(format))
}

type OutputFile struct {
	Path   string
	Format string
}

// WriteStructured writes a terminal/stream record. Unlike payload and file
// serialization, TOON stream records end with one LF.
func WriteStructured(w io.Writer, format string, value any) error {
	raw, err := MarshalStructured(format, value)
	if err != nil {
		return err
	}
	if Normalize(format) == TOON {
		raw = append(raw, '\n')
	}
	_, err = w.Write(raw)
	return err
}

func DecodeStructured(raw []byte, format string, out any) error {
	jsonRaw, err := decodeInputJSON(raw, format)
	if err != nil {
		return err
	}
	return strictjson.DecodeExtensible(jsonRaw, out, strictjson.DefaultLimits())
}

func DecodeStructuredStrict(raw []byte, format string, out any) error {
	jsonRaw, err := decodeInputJSON(raw, format)
	if err != nil {
		return err
	}
	return strictjson.Decode(jsonRaw, out, strictjson.DefaultLimits())
}

func decodeInputJSON(raw []byte, format string) ([]byte, error) {
	format = Normalize(format)
	if format == "" {
		format = Auto
	}
	switch format {
	case Auto:
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 {
			return nil, fmt.Errorf("empty structured input")
		}
		if trimmed[0] == '{' {
			return trimmed, nil
		}
		if trimmed[0] == '[' {
			if rootTOONHeader.Match(trimmed) {
				return toon.ConvertTOONToJSON(trimmed, toon.DefaultDecoderOptions())
			}
			return trimmed, nil
		}
		if strictjson.Validate(trimmed, strictjson.DefaultLimits()) == nil {
			return trimmed, nil
		}
		return toon.ConvertTOONToJSON(trimmed, toon.DefaultDecoderOptions())
	case JSON:
		return bytes.TrimSpace(raw), nil
	case TOON:
		return toon.ConvertTOONToJSON(bytes.TrimSpace(raw), toon.DefaultDecoderOptions())
	default:
		return nil, unsupportedFormat(format)
	}
}

func MarshalStructured(format string, value any) ([]byte, error) {
	format = Normalize(format)
	switch format {
	case JSON:
		var b strings.Builder
		enc := json.NewEncoder(&b)
		enc.SetIndent("", "  ")
		if err := enc.Encode(value); err != nil {
			return nil, err
		}
		return []byte(b.String()), nil
	case TOON:
		return toon.MarshalWithOptions(value, toon.DefaultEncoderOptions())
	default:
		return nil, unsupportedFormat(format)
	}
}

func InferFormatFromPath(path string, fallback string) (string, error) {
	fallback = Normalize(fallback)
	if !StructuredOrBoth(fallback) {
		return "", unsupportedFormat(fallback)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ExtensionJSON:
		return JSON, nil
	case ExtensionTOON:
		return TOON, nil
	default:
		return fallback, nil
	}
}

func OutputPathsForFormat(path string, format string) ([]OutputFile, error) {
	format = Normalize(format)
	switch format {
	case JSON, TOON:
		return []OutputFile{{Path: path, Format: format}}, nil
	case Both:
		jsonPath := replaceStructuredExtension(path, ExtensionJSON)
		toonPath := replaceStructuredExtension(path, ExtensionTOON)
		return []OutputFile{
			{Path: jsonPath, Format: JSON},
			{Path: toonPath, Format: TOON},
		}, nil
	default:
		return nil, unsupportedFormat(format)
	}
}

func WriteStructuredFile(path string, format string, value any) error {
	_, err := WriteStructuredFiles(path, format, value)
	return err
}

func WriteStructuredFiles(path string, format string, value any) ([]string, error) {
	return writeStructuredFiles(path, format, value, false)
}

// WriteStructuredFilesCanonicalJSON keeps the normal TOON encoding and emits
// each JSON target with the shared RFC 8785 profile.
func WriteStructuredFilesCanonicalJSON(path string, format string, value any) ([]string, error) {
	return writeStructuredFiles(path, format, value, true)
}

func writeStructuredFiles(
	path string,
	format string,
	value any,
	canonicalJSON bool,
) ([]string, error) {
	files, err := OutputPathsForFormat(path, format)
	if err != nil {
		return nil, err
	}
	payloads := make([][]byte, len(files))
	for index, file := range files {
		payloads[index], err = MarshalStructured(file.Format, value)
		if err != nil {
			return nil, err
		}
		if canonicalJSON && file.Format == JSON {
			payloads[index], err = strictjson.Canonicalize(payloads[index])
			if err != nil {
				return nil, err
			}
		}
	}
	if err := validateEquivalentPayloads(files, payloads); err != nil {
		return nil, err
	}
	temps := make([]string, len(files))
	cleanupTemps := func() {
		for _, temp := range temps {
			if temp != "" {
				_ = os.Remove(temp)
			}
		}
	}
	for index, file := range files {
		dir := filepath.Dir(file.Path)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			cleanupTemps()
			return nil, err
		}
		temp, err := os.CreateTemp(dir, "."+filepath.Base(file.Path)+".tmp-*")
		if err != nil {
			cleanupTemps()
			return nil, err
		}
		temps[index] = temp.Name()
		if err := temp.Chmod(0o644); err == nil {
			_, err = temp.Write(payloads[index])
		}
		if err == nil {
			err = temp.Sync()
		}
		closeErr := temp.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			cleanupTemps()
			return nil, err
		}
	}
	backups := make([]string, len(files))
	replaced := make([]bool, len(files))
	rollback := func() {
		for index := len(files) - 1; index >= 0; index-- {
			if replaced[index] {
				_ = os.Remove(files[index].Path)
			}
			if backups[index] != "" {
				_ = os.Rename(backups[index], files[index].Path)
			}
		}
		cleanupTemps()
	}
	for index, file := range files {
		if _, statErr := os.Stat(file.Path); statErr == nil {
			backup, createErr := os.CreateTemp(filepath.Dir(file.Path), "."+filepath.Base(file.Path)+".backup-*")
			if createErr != nil {
				rollback()
				return nil, createErr
			}
			backups[index] = backup.Name()
			_ = backup.Close()
			_ = os.Remove(backups[index])
			if err := os.Rename(file.Path, backups[index]); err != nil {
				rollback()
				return nil, err
			}
		} else if !os.IsNotExist(statErr) {
			rollback()
			return nil, statErr
		}
		if err := renameStructuredFile(temps[index], file.Path); err != nil {
			rollback()
			return nil, err
		}
		temps[index] = ""
		replaced[index] = true
	}
	for _, file := range files {
		dir, openErr := os.Open(filepath.Dir(file.Path))
		if openErr != nil {
			rollback()
			return nil, openErr
		}
		syncErr := dir.Sync()
		closeErr := dir.Close()
		if syncErr != nil {
			rollback()
			return nil, syncErr
		}
		if closeErr != nil {
			rollback()
			return nil, closeErr
		}
	}
	for index := range files {
		if backups[index] != "" {
			_ = os.Remove(backups[index])
		}
	}
	written := make([]string, len(files))
	for index := range files {
		written[index] = files[index].Path
	}
	return written, nil
}

var renameStructuredFile = os.Rename

func validateEquivalentPayloads(files []OutputFile, payloads [][]byte) error {
	var baseline any
	for index, file := range files {
		jsonRaw, err := decodeInputJSON(payloads[index], file.Format)
		if err != nil {
			return fmt.Errorf("validate %s payload: %w", file.Format, err)
		}
		if err := strictjson.Validate(jsonRaw, strictjson.DefaultLimits()); err != nil {
			return fmt.Errorf("validate %s payload: %w", file.Format, err)
		}
		var decoded any
		decoder := json.NewDecoder(bytes.NewReader(jsonRaw))
		decoder.UseNumber()
		if err := decoder.Decode(&decoded); err != nil {
			return err
		}
		if index == 0 {
			baseline = decoded
		} else if !semanticJSONEqual(baseline, decoded) {
			return fmt.Errorf("structured payloads are not semantically equivalent")
		}
	}
	return nil
}

func semanticJSONEqual(left, right any) bool {
	switch left := left.(type) {
	case nil:
		return right == nil
	case bool:
		right, ok := right.(bool)
		return ok && left == right
	case string:
		right, ok := right.(string)
		return ok && left == right
	case json.Number:
		right, ok := right.(json.Number)
		return ok && decimalIdentity(left.String()) == decimalIdentity(right.String())
	case []any:
		right, ok := right.([]any)
		if !ok || len(left) != len(right) {
			return false
		}
		for index := range left {
			if !semanticJSONEqual(left[index], right[index]) {
				return false
			}
		}
		return true
	case map[string]any:
		right, ok := right.(map[string]any)
		if !ok || len(left) != len(right) {
			return false
		}
		for key, value := range left {
			other, exists := right[key]
			if !exists || !semanticJSONEqual(value, other) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func decimalIdentity(raw string) string {
	sign := ""
	if strings.HasPrefix(raw, "-") {
		sign, raw = "-", raw[1:]
	}
	exponent := int64(0)
	if index := strings.IndexAny(raw, "eE"); index >= 0 {
		parsed, err := strconv.ParseInt(strings.TrimPrefix(raw[index+1:], "+"), 10, 64)
		if err != nil {
			return "invalid:" + sign + raw
		}
		exponent, raw = parsed, raw[:index]
	}
	integerDigits := len(raw)
	if dot := strings.IndexByte(raw, '.'); dot >= 0 {
		integerDigits = dot
		raw = raw[:dot] + raw[dot+1:]
	}
	leading := len(raw) - len(strings.TrimLeft(raw, "0"))
	raw = strings.TrimLeft(raw, "0")
	if raw == "" {
		return "0"
	}
	position := int64(integerDigits-leading) + exponent
	raw = strings.TrimRight(raw, "0")
	scale := position - int64(len(raw))
	return sign + raw + "e" + strconv.FormatInt(scale, 10)
}

func replaceStructuredExtension(path string, ext string) string {
	current := strings.ToLower(filepath.Ext(path))
	if current == ExtensionJSON || current == ExtensionTOON {
		return strings.TrimSuffix(path, filepath.Ext(path)) + ext
	}
	return path + ext
}

func unsupportedFormat(format string) error {
	return fmt.Errorf("unsupported structured output format %q", format)
}

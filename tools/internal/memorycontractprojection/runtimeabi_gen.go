package memorycontractprojection

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"tetra_language/tools/internal/memorycontractpreimage"
)

// RuntimeABIGoPath is the declared V1-023A output that carries the successor
// Memory runtime contract table into the compiler.
const RuntimeABIGoPath = "compiler/internal/runtimeabi/memory_runtime_v2_contract_gen.go"

const (
	statusABISchema      = "tetra.memrt.status-abi.v2"
	registrySchema       = "tetra.memrt.ordered-provider-symbol-registry.v1"
	fullProviderSchema   = "tetra.memrt.full-provider-contract.v3"
	lifecycleSchema      = "tetra.memrt.lifecycle-binding.v1"
	renderedStringChunk  = 64
	maxRuntimeABIGoBytes = 1 << 20
)

// layoutLeafSchemas are the frozen layout leaves whose offsets, records and
// enumerations are reproduced as typed Go tables, in output order.
var layoutLeafSchemas = [...]string{
	"tetra.memrt.allocator-authority-layout.v1",
	"tetra.memory.domain-binding.v1",
	"tetra.memory.domain-owner-layout.v1",
	"tetra.memrt.typed-owner-directory-layout.v2",
	"tetra.memrt.process-root-layout.v2",
	lifecycleSchema,
}

var (
	contractIdentifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.]*$`)
	contractDigits     = regexp.MustCompile(`^(?:0|[1-9][0-9]*)$`)
	contractEnumItem   = regexp.MustCompile(`^[A-Z][A-Z0-9_]*=(?:0|[1-9][0-9]*)$`)
	contractCodeItem   = regexp.MustCompile(`^(?:0|[1-9][0-9]*)=[A-Z][A-Z0-9_]*$`)
	contractAtItem     = regexp.MustCompile(`^[A-Za-z0-9_]+@(?:0|[1-9][0-9]*)$`)
)

type contractLeaf struct {
	Schema           string
	LeafSHA256       string
	ProjectionFile   string
	ProjectionSHA256 string
	ProjectionBytes  int
	Lines            int
}

type contractSymbol struct {
	Ordinal     int
	Schema      string
	Name        string
	ParamSlots  int
	ReturnSlots int
	Semantics   string
	SHA256      string
}

type contractStatusCode struct {
	Code int
	Name string
}

type contractRecord struct {
	Leaf  string
	Name  string
	Size  int
	Align int
}

type contractField struct {
	Leaf   string
	Record string
	Offset int
	Name   string
	Type   string
	Rest   string
}

type contractEnum struct {
	Leaf  string
	Group string
	Name  string
	Value int
}

// RuntimeABIContractTable is the parsed successor contract that both
// generators must reproduce byte for byte.
type RuntimeABIContractTable struct {
	FullProviderSHA256 string
	StatusABISHA256    string
	LifecycleSHA256    string
	Leaves             []contractLeaf
	Symbols            []contractSymbol
	StatusCodes        []contractStatusCode
	Records            []contractRecord
	Fields             []contractField
	Enums              []contractEnum
}

// GenerateRuntimeABIGo derives the generated Go contract table from the two
// verified architecture documents.
func GenerateRuntimeABIGo(memoryLanguage, executionKernel []byte) ([]byte, error) {
	table, err := BuildRuntimeABIContractTable(memoryLanguage, executionKernel)
	if err != nil {
		return nil, err
	}
	return renderRuntimeABIGo(table)
}

// BuildRuntimeABIContractTable verifies both documents, derives the seven
// projections and parses the successor contract tables.
func BuildRuntimeABIContractTable(
	memoryLanguage, executionKernel []byte,
) (RuntimeABIContractTable, error) {
	artifacts, err := Generate(memoryLanguage, executionKernel)
	if err != nil {
		return RuntimeABIContractTable{}, err
	}
	_, leaves, err := memorycontractpreimage.VerifyAndExtract(memoryLanguage, executionKernel)
	if err != nil {
		return RuntimeABIContractTable{}, err
	}
	bySchema := make(map[string]memorycontractpreimage.VerifiedPreimage, len(leaves))
	for _, leaf := range leaves {
		bySchema[leaf.Identity] = leaf
	}
	need := func(schema string) (memorycontractpreimage.VerifiedPreimage, error) {
		leaf, ok := bySchema[schema]
		if !ok || leaf.Document != memorycontractpreimage.DefaultExecutionKernelPath {
			return leaf, fmt.Errorf("verified execution leaf %q is missing", schema)
		}
		return leaf, nil
	}
	table := RuntimeABIContractTable{}
	for _, artifact := range artifacts {
		leaf, err := need(artifact.Spec.ContractSchema)
		if err != nil {
			return RuntimeABIContractTable{}, err
		}
		if leaf.PayloadSHA256 != artifact.Spec.ExpectedPayloadSHA256 {
			return RuntimeABIContractTable{}, fmt.Errorf(
				"leaf %q digest differs from the frozen projection tuple",
				artifact.Spec.ContractSchema,
			)
		}
		table.Leaves = append(table.Leaves, contractLeaf{
			Schema:           leaf.Identity,
			LeafSHA256:       leaf.PayloadSHA256,
			ProjectionFile:   artifact.Spec.Filename,
			ProjectionSHA256: sha256Hex(artifact.Bytes),
			ProjectionBytes:  len(artifact.Bytes),
			Lines:            len(leaf.SourceLines),
		})
	}
	for _, schema := range []string{statusABISchema, registrySchema} {
		leaf, err := need(schema)
		if err != nil {
			return RuntimeABIContractTable{}, err
		}
		table.Leaves = append(table.Leaves, contractLeaf{
			Schema:     leaf.Identity,
			LeafSHA256: leaf.PayloadSHA256,
			Lines:      len(leaf.SourceLines),
		})
	}
	full, err := need(fullProviderSchema)
	if err != nil {
		return RuntimeABIContractTable{}, err
	}
	status, err := need(statusABISchema)
	if err != nil {
		return RuntimeABIContractTable{}, err
	}
	lifecycle, err := need(lifecycleSchema)
	if err != nil {
		return RuntimeABIContractTable{}, err
	}
	registry, err := need(registrySchema)
	if err != nil {
		return RuntimeABIContractTable{}, err
	}
	table.FullProviderSHA256 = full.PayloadSHA256
	table.StatusABISHA256 = status.PayloadSHA256
	table.LifecycleSHA256 = lifecycle.PayloadSHA256
	symbols, err := parseRegistrySymbols(registry.SourceLines, full.SourceLines)
	if err != nil {
		return RuntimeABIContractTable{}, err
	}
	table.Symbols = symbols
	codes, err := parseStatusCodes(status.SourceLines)
	if err != nil {
		return RuntimeABIContractTable{}, err
	}
	table.StatusCodes = codes
	for _, schema := range layoutLeafSchemas {
		leaf, err := need(schema)
		if err != nil {
			return RuntimeABIContractTable{}, err
		}
		records, fields, enums, err := parseLayoutLeaf(leaf.Identity, leaf.SourceLines)
		if err != nil {
			return RuntimeABIContractTable{}, err
		}
		table.Records = append(table.Records, records...)
		table.Fields = append(table.Fields, fields...)
		table.Enums = append(table.Enums, enums...)
	}
	return table, nil
}

func parseRegistrySymbols(registryLines, fullLines []string) ([]contractSymbol, error) {
	symbols := make([]contractSymbol, 0, 18)
	for _, line := range registryLines {
		if !strings.HasPrefix(line, "symbol|") {
			continue
		}
		fields := strings.SplitN(line, "|", 6)
		if len(fields) != 6 {
			return nil, fmt.Errorf("malformed registry symbol line %q", line)
		}
		marker := strings.LastIndex(fields[5], "|sha256:")
		if marker <= 0 {
			return nil, fmt.Errorf("registry symbol %q has no digest", fields[4])
		}
		contract := strings.SplitN(fields[5][:marker], "|", 3)
		if len(contract) != 3 {
			return nil, fmt.Errorf("registry symbol %q has malformed contract fields", fields[4])
		}
		paramSlots, err := strconv.Atoi(contract[0])
		if err != nil || !contractDigits.MatchString(contract[0]) {
			return nil, fmt.Errorf("registry symbol %q has invalid param slots", fields[4])
		}
		returnSlots, err := strconv.Atoi(contract[1])
		if err != nil || !contractDigits.MatchString(contract[1]) {
			return nil, fmt.Errorf("registry symbol %q has invalid return slots", fields[4])
		}
		symbols = append(symbols, contractSymbol{
			Ordinal:     len(symbols) + 1,
			Schema:      fields[1],
			Name:        fields[4],
			ParamSlots:  paramSlots,
			ReturnSlots: returnSlots,
			Semantics:   contract[2],
			SHA256:      fields[5][marker+len("|sha256:"):],
		})
	}
	if len(symbols) != 18 {
		return nil, fmt.Errorf("registry has %d symbols, want 18", len(symbols))
	}
	fullIndex := 0
	for _, line := range fullLines {
		if !strings.HasPrefix(line, "symbol=") {
			continue
		}
		if fullIndex >= len(symbols) {
			return nil, errors.New("full-provider leaf lists more than 18 symbols")
		}
		want := "symbol=" + symbols[fullIndex].Name + "|sha256:" + symbols[fullIndex].SHA256
		if line != want {
			return nil, fmt.Errorf("full-provider symbol %d differs from registry", fullIndex+1)
		}
		fullIndex++
	}
	if fullIndex != len(symbols) {
		return nil, fmt.Errorf("full-provider leaf lists %d symbols, want 18", fullIndex)
	}
	return symbols, nil
}

func parseStatusCodes(lines []string) ([]contractStatusCode, error) {
	codes := make([]contractStatusCode, 0, 17)
	seen := make(map[int]struct{})
	for _, line := range lines {
		parts := strings.Split(line, "|")
		if parts[0] != "code" || len(parts) < 2 {
			continue
		}
		for _, item := range parts[1:] {
			if !contractCodeItem.MatchString(item) {
				return nil, fmt.Errorf("malformed status code item %q", item)
			}
			pair := strings.SplitN(item, "=", 2)
			code, _ := strconv.Atoi(pair[0])
			if _, duplicate := seen[code]; duplicate {
				return nil, fmt.Errorf("duplicate status code %d", code)
			}
			seen[code] = struct{}{}
			if code != len(codes) {
				return nil, fmt.Errorf("status code %d is out of order", code)
			}
			codes = append(codes, contractStatusCode{Code: code, Name: pair[1]})
		}
	}
	if len(codes) != 17 {
		return nil, fmt.Errorf("status ABI lists %d codes, want 17", len(codes))
	}
	return codes, nil
}

func parseLayoutLeaf(
	schema string,
	lines []string,
) ([]contractRecord, []contractField, []contractEnum, error) {
	var records []contractRecord
	var fields []contractField
	var enums []contractEnum
	pendingSize := -1
	for index, line := range lines {
		if index == 0 {
			continue
		}
		if strings.HasPrefix(line, "size=") && !strings.Contains(line, "|") {
			size, err := parseContractInt(line[len("size="):])
			if err != nil {
				return nil, nil, nil, fmt.Errorf("%s: %v", schema, err)
			}
			pendingSize = size
			continue
		}
		if strings.HasPrefix(line, "alignment=") && !strings.Contains(line, "|") {
			align, err := parseContractInt(line[len("alignment="):])
			if err != nil || pendingSize < 0 {
				return nil, nil, nil, fmt.Errorf("%s: alignment without size", schema)
			}
			records = append(records, contractRecord{
				Leaf: schema, Name: schema, Size: pendingSize, Align: align,
			})
			pendingSize = -1
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) >= 3 && contractIdentifier.MatchString(parts[0]) &&
			strings.HasPrefix(parts[1], "size=") && strings.HasPrefix(parts[2], "align=") {
			size, err := parseContractInt(parts[1][len("size="):])
			if err != nil {
				return nil, nil, nil, fmt.Errorf("%s: record %q: %v", schema, parts[0], err)
			}
			align, err := parseContractInt(parts[2][len("align="):])
			if err != nil {
				return nil, nil, nil, fmt.Errorf("%s: record %q: %v", schema, parts[0], err)
			}
			records = append(records, contractRecord{
				Leaf: schema, Name: parts[0], Size: size, Align: align,
			})
			continue
		}
		if len(parts) >= 3 && contractDigits.MatchString(parts[0]) {
			offset, _ := strconv.Atoi(parts[0])
			fields = append(fields, contractField{
				Leaf: schema, Offset: offset, Name: parts[1], Type: parts[2],
				Rest: strings.Join(parts[3:], "|"),
			})
			continue
		}
		if len(parts) >= 4 && contractIdentifier.MatchString(parts[0]) &&
			contractDigits.MatchString(parts[1]) {
			offset, _ := strconv.Atoi(parts[1])
			fields = append(fields, contractField{
				Leaf: schema, Record: parts[0], Offset: offset, Name: parts[2],
				Type: parts[3], Rest: strings.Join(parts[4:], "|"),
			})
			continue
		}
		if len(parts) >= 2 && contractIdentifier.MatchString(parts[0]) &&
			allMatch(parts[1:], contractEnumItem) {
			for _, item := range parts[1:] {
				pair := strings.SplitN(item, "=", 2)
				value, _ := strconv.Atoi(pair[1])
				enums = append(enums, contractEnum{
					Leaf: schema, Group: parts[0], Name: pair[0], Value: value,
				})
			}
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok && strings.HasSuffix(key, "_layout") &&
			contractIdentifier.MatchString(key) {
			items := strings.Split(value, "|")
			if allMatch(items, contractAtItem) {
				for _, item := range items {
					name, offsetText, _ := strings.Cut(item, "@")
					offset, _ := strconv.Atoi(offsetText)
					fields = append(fields, contractField{
						Leaf: schema, Record: key, Offset: offset, Name: name,
					})
				}
			}
		}
	}
	if pendingSize >= 0 {
		return nil, nil, nil, fmt.Errorf("%s: size without alignment", schema)
	}
	return records, fields, enums, nil
}

func allMatch(items []string, pattern *regexp.Regexp) bool {
	if len(items) == 0 {
		return false
	}
	for _, item := range items {
		if !pattern.MatchString(item) {
			return false
		}
	}
	return true
}

func parseContractInt(text string) (int, error) {
	if !contractDigits.MatchString(text) {
		return 0, fmt.Errorf("non-canonical integer %q", text)
	}
	return strconv.Atoi(text)
}

// renderRuntimeABIGo emits gofmt-stable Go source. Every declaration is a
// standalone statement or a positional composite literal with one element
// per line, so gofmt applies no column alignment that a second generator
// would have to reproduce.
func renderRuntimeABIGo(table RuntimeABIContractTable) ([]byte, error) {
	var out bytes.Buffer
	w := func(format string, args ...any) {
		fmt.Fprintf(&out, format, args...)
	}
	w("// Code generated by Tetra V1-023A from the Memory execution-kernel authority; " +
		"DO NOT EDIT.\n")
	w("//\n// Source document: %s\n", memorycontractpreimage.DefaultExecutionKernelPath)
	w("// Full-provider leaf SHA-256: %s\n\n", table.FullProviderSHA256)
	w("package runtimeabi\n\n")
	w("const MemrtSuccessorSourceDocumentV3 = %s\n\n",
		strconv.Quote(memorycontractpreimage.DefaultExecutionKernelPath))
	w("const MemrtSuccessorFullProviderSchemaV3 = %s\n\n", strconv.Quote(fullProviderSchema))
	w("const MemrtSuccessorFullProviderSHA256V3 = %s\n\n", renderDigestConstant(
		table.FullProviderSHA256))
	w("const MemrtSuccessorStatusABISHA256V2 = %s\n\n", renderDigestConstant(
		table.StatusABISHA256))
	w("const MemrtSuccessorLifecycleBindingSHA256V1 = %s\n\n", renderDigestConstant(
		table.LifecycleSHA256))
	w("const MemrtSuccessorProviderV1PrefixSymbolCountV3 = 6\n\n")
	w("const MemrtSuccessorProviderV2ExtensionSymbolCountV3 = 12\n\n")
	w("const MemrtSuccessorFullProviderSymbolCountV3 = 18\n\n")

	w("var memrtSuccessorContractLeavesV3 = []MemrtContractLeafV1{\n")
	for _, leaf := range table.Leaves {
		w("\t{\n")
		w("\t\t%s,\n", renderChunkedString(leaf.Schema, 3))
		w("\t\t%s,\n", renderChunkedString(leaf.LeafSHA256, 3))
		w("\t\t%s,\n", renderChunkedString(leaf.ProjectionFile, 3))
		w("\t\t%s,\n", renderChunkedString(leaf.ProjectionSHA256, 3))
		w("\t\t%d,\n", leaf.ProjectionBytes)
		w("\t\t%d,\n", leaf.Lines)
		w("\t},\n")
	}
	w("}\n\n")

	w("var memrtSuccessorSymbolContractsV3 = []MemrtSuccessorSymbolContractV3{\n")
	for _, symbol := range table.Symbols {
		w("\t{\n")
		w("\t\t%d,\n", symbol.Ordinal)
		w("\t\t%s,\n", renderChunkedString(symbol.Schema, 3))
		w("\t\t%s,\n", renderChunkedString(symbol.Name, 3))
		w("\t\t%d,\n", symbol.ParamSlots)
		w("\t\t%d,\n", symbol.ReturnSlots)
		w("\t\t%s,\n", renderChunkedString(symbol.Semantics, 3))
		w("\t\t%s,\n", renderChunkedString(symbol.SHA256, 3))
		w("\t},\n")
	}
	w("}\n\n")

	w("var memrtSuccessorStatusCodesV2 = []MemrtStatusCodeV2{\n")
	for _, code := range table.StatusCodes {
		w("\t{%d, %s},\n", code.Code, strconv.Quote(code.Name))
	}
	w("}\n\n")

	w("var memrtSuccessorRecordsV3 = []MemrtContractRecordV1{\n")
	for _, record := range table.Records {
		w("\t{\n")
		w("\t\t%s,\n", renderChunkedString(record.Leaf, 3))
		w("\t\t%s,\n", renderChunkedString(record.Name, 3))
		w("\t\t%d,\n", record.Size)
		w("\t\t%d,\n", record.Align)
		w("\t},\n")
	}
	w("}\n\n")

	w("var memrtSuccessorFieldsV3 = []MemrtContractFieldV1{\n")
	for _, field := range table.Fields {
		w("\t{\n")
		w("\t\t%s,\n", renderChunkedString(field.Leaf, 3))
		w("\t\t%s,\n", renderChunkedString(field.Record, 3))
		w("\t\t%d,\n", field.Offset)
		w("\t\t%s,\n", renderChunkedString(field.Name, 3))
		w("\t\t%s,\n", renderChunkedString(field.Type, 3))
		w("\t\t%s,\n", renderChunkedString(field.Rest, 3))
		w("\t},\n")
	}
	w("}\n\n")

	w("var memrtSuccessorEnumsV3 = []MemrtContractEnumV1{\n")
	for _, enum := range table.Enums {
		w("\t{\n")
		w("\t\t%s,\n", renderChunkedString(enum.Leaf, 3))
		w("\t\t%s,\n", renderChunkedString(enum.Group, 3))
		w("\t\t%s,\n", renderChunkedString(enum.Name, 3))
		w("\t\t%d,\n", enum.Value)
		w("\t},\n")
	}
	w("}\n")
	raw := out.Bytes()
	if len(raw) > maxRuntimeABIGoBytes {
		return nil, fmt.Errorf("generated Go exceeds %d bytes", maxRuntimeABIGoBytes)
	}
	if err := checkRenderedStrings(table); err != nil {
		return nil, err
	}
	return raw, nil
}

// renderChunkedString quotes an ASCII string, splitting it into 64-byte
// pieces joined by "+" so that every generated line stays within the
// repository line-length rule. Continuation lines carry one extra tab, which
// is the indentation gofmt applies to a wrapped binary expression.
func renderChunkedString(value string, indent int) string {
	if len(value) <= renderedStringChunk {
		return strconv.Quote(value)
	}
	var parts []string
	for start := 0; start < len(value); start += renderedStringChunk {
		end := start + renderedStringChunk
		if end > len(value) {
			end = len(value)
		}
		parts = append(parts, strconv.Quote(value[start:end]))
	}
	return strings.Join(parts, " +\n"+strings.Repeat("\t", indent))
}

// renderDigestConstant splits a 64-hex digest into two 32-byte halves so a
// top-level constant declaration stays within the line-length rule.
func renderDigestConstant(digest string) string {
	if len(digest) != 64 {
		return strconv.Quote(digest)
	}
	return strconv.Quote(digest[:32]) + " +\n\t" + strconv.Quote(digest[32:])
}

func checkRenderedStrings(table RuntimeABIContractTable) error {
	check := func(value string) error {
		for _, r := range value {
			if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
				return fmt.Errorf("contract text %q is not plain printable ASCII", value)
			}
		}
		return nil
	}
	for _, symbol := range table.Symbols {
		if err := check(symbol.Semantics); err != nil {
			return err
		}
	}
	for _, field := range table.Fields {
		for _, value := range []string{field.Record, field.Name, field.Type, field.Rest} {
			if err := check(value); err != nil {
				return err
			}
		}
	}
	for _, enum := range table.Enums {
		if err := check(enum.Group); err != nil {
			return err
		}
	}
	return nil
}

// StageRuntimeABIGo writes the generated Go file exclusively to a new path.
func StageRuntimeABIGo(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(raw); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

// ValidateRuntimeABIGoFile compares an existing generated Go file against
// the source-derived bytes.
func ValidateRuntimeABIGoFile(path string, raw []byte) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	if info.Size() > maxRuntimeABIGoBytes {
		return fmt.Errorf("%s exceeds %d bytes", path, maxRuntimeABIGoBytes)
	}
	existing, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(existing, raw) {
		return fmt.Errorf("%s does not match source-derived generated Go bytes", path)
	}
	return nil
}

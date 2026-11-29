// Package surfacetextabi derives the closed Surface Text v1 physical contracts
// from the two frozen architecture preimages. It never consults host Unicode,
// fonts, locales, or platform ABI state.
package surfacetextabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"sort"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
)

const (
	TextSelector = "tetra.surface.text-editing.v1"
	WebSelector  = "schema=tetra.surface.web-semantic-mirror.v1"

	TextDocumentBytes  = 266907
	TextDocumentSHA256 = "ddbbd42ed4fa31f0cfb80d48778a2d4bd89f011aeba9f36a75ba8b2254cd4322"
	TextPreimageBytes  = 76356

	TextSourcePreimageSHA256 = "32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c"
	TextPreimageSHA256       = "e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0"

	SharedDigestSuccessorBytes  = 6940
	SharedDigestSuccessorSHA256 = "11fa7e1efbeaad446d8646474f32cc3a09c7a6c7675c56ff59cb72bafd1c1ebf"

	PrivacySuccessorBytes  = 12611
	PrivacySuccessorSHA256 = "c5d8b6767022469cfce007b951e14f600d7246ca43977e30a32035b23602f1b1"

	WebDocumentBytes  = 31280
	WebDocumentSHA256 = "d025ae1cf0c010511deaeda5d3db19bc36a383e791780e154bf84b76d189a713"
	WebPreimageBytes  = 5280
	WebPreimageSHA256 = "59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c"

	TextSourceAPIRows   = 29
	TextSourceAPIBytes  = 5594
	TextSourceAPISHA256 = "3902d4a27ebfbe403431cc385c5dca1104358e47b5e903b88334b9213d3bdcda"
	TextSourceABIRows   = 13
	TextSourceABIBytes  = 3863
	TextSourceABISHA256 = "b412ff1066c0281d72b1ecee3c593d3139cfc1d784f8ce107c9327f180429a34"

	FontProfileRows   = 14
	FontProfileBytes  = 2890
	FontProfileSHA256 = "62750cbd03b88d85f9551387f1bd5795ec554c0b12750f9385210fc8fde0d592"
)

type textDigestReplacement struct {
	name        string
	predecessor string
	active      string
}

var textDigestReplacements = []textDigestReplacement{
	{
		name:        "surface execution",
		predecessor: "58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2",
		active:      "5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad",
	},
	{
		name:        "memory domain binding",
		predecessor: "b0a530765d19bc75f220b658c5952c81be54554d9bbda58f7e93595af0bc52f9",
		active:      "6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df",
	},
	{
		name:        "memory typed-owner directory",
		predecessor: "b284953b62534e7bb3c0562e84420b63ec8d6892bbba949eb3d80756a6cdfcb4",
		active:      "91baf082ea2cf652bf8bb26c8254469ea360f6afdddbe0498a1bfec2f1ff6ab0",
	},
	{
		name:        "memory domain owner",
		predecessor: "61b543a8915c53d8942166c17ed38aa0bd01aad76005ea0b1ccf6694261e3b49",
		active:      "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
	},
}

var requiredRecordSizes = map[string]uint64{
	"TextProcessGovernorV1":     64,
	"TextDomainGovernorV1":      128,
	"TextDocumentHeaderV1":      256,
	"TextRopeNodeV1":            128,
	"TextRopeEdgeV1":            64,
	"TextChunkV1":               4224,
	"TextBlobHeaderV1":          128,
	"TextPositionV1":            24,
	"TextSelectionV1":           64,
	"TextHistoryEntryV1":        256,
	"TextLayoutJobV1":           256,
	"TextLayoutResultHeaderV1":  256,
	"TextSnapshotSectionV1":     64,
	"TextBidiRunV1":             32,
	"TextVisualLineV1":          48,
	"TextGlyphRunV1":            48,
	"TextGlyphInstanceV1":       24,
	"TextCaretStopV1":           32,
	"TextHitTestCellV1":         24,
	"TextLayoutDocumentEntryV1": 64,
	"TextSnapshotLeaseV1":       128,
	"TextReaderSlotV1":          64,
	"TextPublishedGenerationV1": 384,
	"TextSemanticReservationV1": 128,
	"TextGlyphSourceIdentityV1": 192,
	"TextImeTransactionV1":      256,
	"TextWebFormatSpanV1":       32,
	"TextImeHostCommandV1":      256,
	"TextA11ySnapshotHeaderV1":  192,
	"TextA11yNodeV1":            256,
	"TextA11yEventV1":           128,
	"TextA11yActionV1":          192,
	"TextA11yReplyV1":           160,
	"TextClipboardLeaseV1":      128,
}

// Row is one byte-preserved canonical-preimage row.
type Row struct {
	Kind   string
	Fields []string
	Raw    string
}

// Record describes one fixed-width physical record frozen by TD-007-T.
type Record struct {
	Name      string
	Bytes     uint64
	Alignment uint64
	Fields    []string
	RowSHA256 string
}

// Contracts are the deterministic generated authority products that do not
// depend on acquired Unicode, font, or oracle bytes.
type Contracts struct {
	TextPreimage []byte
	WebPreimage  []byte
	PhysicalABI  []byte
	WebABI       []byte
	A11Profile   []byte
	RuntimeGo    []byte
}

// GenerateContracts verifies both complete authority documents before it
// derives any output. A partial excerpt cannot authorize a generated ABI.
func GenerateContracts(
	textDocument,
	webDocument,
	successorDocument,
	privacySuccessorDocument []byte,
) (Contracts, error) {
	textPreimage, err := VerifyTextAuthority(textDocument, successorDocument)
	if err != nil {
		return Contracts{}, err
	}
	if err := VerifyPrivacySuccessorAuthority(privacySuccessorDocument); err != nil {
		return Contracts{}, err
	}
	webPreimage, err := VerifyWebAuthority(webDocument)
	if err != nil {
		return Contracts{}, err
	}
	physical, records, err := buildPhysicalABI(textPreimage)
	if err != nil {
		return Contracts{}, err
	}
	webABI, err := buildWebABI(webPreimage)
	if err != nil {
		return Contracts{}, err
	}
	a11, err := buildA11Profile(textPreimage)
	if err != nil {
		return Contracts{}, err
	}
	runtimeGo, err := buildRuntimeGo(records)
	if err != nil {
		return Contracts{}, err
	}
	return Contracts{
		TextPreimage: textPreimage,
		WebPreimage:  webPreimage,
		PhysicalABI:  physical,
		WebABI:       webABI,
		A11Profile:   a11,
		RuntimeGo:    runtimeGo,
	}, nil
}

func VerifyPrivacySuccessorAuthority(document []byte) error {
	if err := verifyIdentity(
		"Surface Text privacy successor",
		document,
		PrivacySuccessorBytes,
		PrivacySuccessorSHA256,
	); err != nil {
		return err
	}
	if bytes.Count(document, []byte("Status: `APPROVED`; decided 2026-10-15.\n")) != 1 {
		return errors.New("Surface Text privacy successor is not the approved decision")
	}
	return nil
}

// VerifyTextAuthority authenticates the complete architecture file and the
// exact fenced canonical preimage independently.
func VerifyTextAuthority(document, successorDocument []byte) ([]byte, error) {
	if err := verifyIdentity("text architecture", document, TextDocumentBytes, TextDocumentSHA256); err != nil {
		return nil, err
	}
	if err := verifyIdentity("shared digest successor", successorDocument, SharedDigestSuccessorBytes, SharedDigestSuccessorSHA256); err != nil {
		return nil, err
	}
	preimage, err := ExtractCanonicalPreimage(document, TextSelector)
	if err != nil {
		return nil, err
	}
	if err := verifyIdentity("text source canonical preimage", preimage, TextPreimageBytes, TextSourcePreimageSHA256); err != nil {
		return nil, err
	}
	preimage, err = ProjectTextPreimage(preimage)
	if err != nil {
		return nil, err
	}
	if err := verifyTextRows(preimage); err != nil {
		return nil, err
	}
	return preimage, nil
}

// ProjectTextPreimage applies the exact V63 fixed-point replacements to the
// unchanged TD-007-T source block. It rejects already projected, mixed, or
// otherwise mutated input instead of treating a predecessor digest as active.
func ProjectTextPreimage(source []byte) ([]byte, error) {
	if err := verifyIdentity("text source canonical preimage", source, TextPreimageBytes, TextSourcePreimageSHA256); err != nil {
		return nil, err
	}
	projected := append([]byte(nil), source...)
	for _, replacement := range textDigestReplacements {
		predecessor := []byte(replacement.predecessor)
		active := []byte(replacement.active)
		if bytes.Count(projected, predecessor) != 1 || bytes.Count(projected, active) != 0 {
			return nil, fmt.Errorf("%s digest projection is stale or mixed", replacement.name)
		}
		projected = bytes.Replace(projected, predecessor, active, 1)
	}
	if err := verifyIdentity("active text canonical preimage", projected, TextPreimageBytes, TextPreimageSHA256); err != nil {
		return nil, err
	}
	return projected, nil
}

// VerifyWebAuthority authenticates the complete Web mirror architecture and
// its separate TD-007-WM canonical preimage.
func VerifyWebAuthority(document []byte) ([]byte, error) {
	if err := verifyIdentity("web architecture", document, WebDocumentBytes, WebDocumentSHA256); err != nil {
		return nil, err
	}
	preimage, err := ExtractCanonicalPreimage(document, WebSelector)
	if err != nil {
		return nil, err
	}
	if err := verifyIdentity("web canonical preimage", preimage, WebPreimageBytes, WebPreimageSHA256); err != nil {
		return nil, err
	}
	rows, err := ParseRows(preimage)
	if err != nil {
		return nil, err
	}
	if countKind(rows, "mirror_header") != 1 || countKind(rows, "mirror_limits") != 1 {
		return nil, errors.New("web mirror canonical rows are incomplete")
	}
	return preimage, nil
}

func verifyIdentity(label string, data []byte, wantBytes int, wantSHA string) error {
	if len(data) != wantBytes {
		return fmt.Errorf("%s byte count mismatch: got %d want %d", label, len(data), wantBytes)
	}
	digest := sha256.Sum256(data)
	if hex.EncodeToString(digest[:]) != wantSHA {
		return fmt.Errorf("%s SHA-256 mismatch", label)
	}
	return nil
}

// ExtractCanonicalPreimage returns the payload of the unique exact text fence
// whose first payload row equals selector. It rejects newline normalization,
// BOMs, missing final LF, duplicate selectors, and malformed closing tags.
func ExtractCanonicalPreimage(document []byte, selector string) ([]byte, error) {
	if len(document) == 0 || bytes.HasPrefix(document, []byte{0xef, 0xbb, 0xbf}) {
		return nil, errors.New("authority document is empty or has a BOM")
	}
	if bytes.IndexByte(document, '\r') >= 0 {
		return nil, errors.New("authority document contains CR")
	}
	opening := []byte("```text\n" + selector + "\n")
	first := bytes.Index(document, opening)
	if first < 0 || bytes.Index(document[first+len(opening):], opening) >= 0 {
		return nil, errors.New("canonical preimage fence is absent or duplicated")
	}
	start := first + len("```text\n")
	closing := []byte("```\n<!-- TETRA-AUTHORITY-DIGEST-V1\n")
	relativeEnd := bytes.Index(document[start:], closing)
	if relativeEnd < 1 {
		return nil, errors.New("canonical preimage closing tag is absent")
	}
	end := start + relativeEnd
	if document[end-1] != '\n' {
		return nil, errors.New("canonical preimage lacks final LF")
	}
	result := append([]byte(nil), document[start:end]...)
	if !bytes.HasPrefix(result, []byte(selector+"\n")) {
		return nil, errors.New("canonical preimage selector drift")
	}
	return result, nil
}

// ParseRows parses the closed pipe-row grammar. Empty fields and duplicate raw
// rows reject because both would make later field selection ambiguous.
func ParseRows(preimage []byte) ([]Row, error) {
	if len(preimage) == 0 || preimage[len(preimage)-1] != '\n' ||
		bytes.IndexByte(preimage, '\r') >= 0 {
		return nil, errors.New("preimage must be LF terminated")
	}
	lines := strings.Split(string(preimage[:len(preimage)-1]), "\n")
	rows := make([]Row, 0, len(lines))
	seen := make(map[string]struct{}, len(lines))
	for index, line := range lines {
		if line == "" {
			return nil, fmt.Errorf("empty canonical row %d", index+1)
		}
		if _, duplicate := seen[line]; duplicate {
			return nil, fmt.Errorf("duplicate canonical row %d", index+1)
		}
		seen[line] = struct{}{}
		parts := strings.Split(line, "|")
		for _, part := range parts {
			if part == "" {
				return nil, fmt.Errorf("empty canonical field in row %d", index+1)
			}
		}
		rows = append(
			rows,
			Row{Kind: parts[0], Fields: append([]string(nil), parts[1:]...), Raw: line},
		)
	}
	return rows, nil
}

func verifyTextRows(preimage []byte) error {
	rows, err := ParseRows(preimage)
	if err != nil {
		return err
	}
	if countKind(rows, "unicode_file") != 18 || countKind(rows, "opentype_page") != 14 {
		return errors.New("Unicode or OpenType source row count mismatch")
	}
	if err := verifySubprofile(rows, "font_profile", FontProfileRows, FontProfileBytes, FontProfileSHA256); err != nil {
		return err
	}
	if err := verifySubprofile(rows, "source_api", TextSourceAPIRows, TextSourceAPIBytes, TextSourceAPISHA256); err != nil {
		return err
	}
	if err := verifySubprofile(rows, "source_abi", TextSourceABIRows, TextSourceABIBytes, TextSourceABISHA256); err != nil {
		return err
	}
	records, err := parseRecords(rows)
	if err != nil {
		return err
	}
	for name, size := range requiredRecordSizes {
		record, ok := records[name]
		if !ok || record.Bytes != size {
			return fmt.Errorf("record %s size mismatch", name)
		}
	}
	return nil
}

func verifySubprofile(rows []Row, kind string, wantRows, wantBytes int, wantSHA string) error {
	var data []byte
	count := 0
	for _, row := range rows {
		if row.Kind != kind {
			continue
		}
		count++
		data = append(data, row.Raw...)
		data = append(data, '\n')
	}
	if count != wantRows || len(data) != wantBytes {
		return fmt.Errorf("%s descriptor shape mismatch", kind)
	}
	digest := sha256.Sum256(data)
	if hex.EncodeToString(digest[:]) != wantSHA {
		return fmt.Errorf("%s descriptor digest mismatch", kind)
	}
	return nil
}

func countKind(rows []Row, kind string) int {
	count := 0
	for _, row := range rows {
		if row.Kind == kind {
			count++
		}
	}
	return count
}

func parseRecords(rows []Row) (map[string]Record, error) {
	records := make(map[string]Record)
	for _, row := range rows {
		if !strings.HasPrefix(row.Kind, "Text") {
			continue
		}
		var size, alignment uint64
		var hasSize bool
		for _, field := range row.Fields {
			if strings.HasPrefix(field, "bytes=") {
				value, err := strconv.ParseUint(strings.TrimPrefix(field, "bytes="), 10, 64)
				if err != nil || value == 0 {
					return nil, fmt.Errorf("record %s has invalid size", row.Kind)
				}
				size, hasSize = value, true
			}
			if strings.HasPrefix(field, "align=") {
				value, err := strconv.ParseUint(strings.TrimPrefix(field, "align="), 10, 64)
				if err != nil || value == 0 || value&(value-1) != 0 {
					return nil, fmt.Errorf("record %s has invalid alignment", row.Kind)
				}
				alignment = value
			}
		}
		if !hasSize {
			continue
		}
		if alignment == 0 {
			alignment = 1
		}
		if _, duplicate := records[row.Kind]; duplicate {
			return nil, fmt.Errorf("duplicate record declaration %s", row.Kind)
		}
		digest := sha256.Sum256([]byte(row.Raw + "\n"))
		records[row.Kind] = Record{
			Name: row.Kind, Bytes: size, Alignment: alignment,
			Fields:    append([]string(nil), row.Fields...),
			RowSHA256: hex.EncodeToString(digest[:]),
		}
	}
	return records, nil
}

func buildPhysicalABI(preimage []byte) ([]byte, map[string]Record, error) {
	rows, err := ParseRows(preimage)
	if err != nil {
		return nil, nil, err
	}
	recordMap, err := parseRecords(rows)
	if err != nil {
		return nil, nil, err
	}
	names := make([]string, 0, len(recordMap))
	for name := range recordMap {
		names = append(names, name)
	}
	sort.Strings(names)
	records := make([]any, 0, len(names))
	for _, name := range names {
		record := recordMap[name]
		records = append(records, map[string]any{
			"alignment":  record.Alignment,
			"bytes":      record.Bytes,
			"fields":     record.Fields,
			"name":       record.Name,
			"row_sha256": record.RowSHA256,
		})
	}
	value := map[string]any{
		"abi_version":                  1,
		"canonical_preimage_bytes":     TextPreimageBytes,
		"canonical_preimage_sha256":    TextPreimageSHA256,
		"font_profile_sha256":          FontProfileSHA256,
		"record_count":                 len(records),
		"records":                      records,
		"schema":                       "tetra.surface.text-editing.physical-abi.v1",
		"source_abi_descriptor_sha256": TextSourceABISHA256,
		"source_api_descriptor_sha256": TextSourceAPISHA256,
		"text_profile_sha256":          TextPreimageSHA256,
	}
	raw, err := CanonicalJSON(value)
	return raw, recordMap, err
}

func buildWebABI(preimage []byte) ([]byte, error) {
	rows, err := ParseRows(preimage)
	if err != nil {
		return nil, err
	}
	var header Row
	for _, row := range rows {
		if row.Kind == "mirror_header" {
			header = row
			break
		}
	}
	if header.Raw == "" || len(header.Fields) < 10 || header.Fields[0] != "size=320" ||
		header.Fields[1] != "align=64" {
		return nil, errors.New("WebSemanticMirrorV1 header row mismatch")
	}
	digest := sha256.Sum256([]byte(header.Raw + "\n"))
	return CanonicalJSON(map[string]any{
		"abi_version":               1,
		"alignment":                 64,
		"canonical_preimage_bytes":  WebPreimageBytes,
		"canonical_preimage_sha256": WebPreimageSHA256,
		"fields":                    header.Fields[2:],
		"header_bytes":              320,
		"header_row_sha256":         hex.EncodeToString(digest[:]),
		"max_ime_bytes":             3840,
		"max_nodes":                 64,
		"max_snapshot_bytes":        1048576,
		"max_utf16_units":           1048576,
		"schema":                    "tetra.surface.web-semantic-mirror.physical-abi.v1",
		"text_profile_sha256":       TextPreimageSHA256,
	})
}

func buildA11Profile(preimage []byte) ([]byte, error) {
	rows, err := ParseRows(preimage)
	if err != nil {
		return nil, err
	}
	wanted := map[string]bool{
		"a11_text_profile": true, "a11_text_receipt_rule": true,
		"sway": true, "wlroots": true, "sway_server_c": true,
		"wlroots_text_input_v3_c": true, "wayland_protocols": true,
		"wayland_text_input_v3_xml": true,
	}
	selected := make([]any, 0, len(wanted))
	seen := make(map[string]bool)
	for _, row := range rows {
		if wanted[row.Kind] {
			selected = append(selected, map[string]any{"kind": row.Kind, "row": row.Raw})
			seen[row.Kind] = true
		}
	}
	if len(seen) != len(wanted) {
		return nil, errors.New("A11-TEXT-SWAY19-v1 authority rows are incomplete")
	}
	return CanonicalJSON(map[string]any{
		"capability_id":       "CAP-A11-TEXT-SWAY19-V1",
		"immutable":           true,
		"profile_id":          "A11-TEXT-SWAY19-v1",
		"schema":              "tetra.surface.a11-text-ime-environment-profile.v1",
		"source_rows":         selected,
		"text_profile_sha256": TextPreimageSHA256,
	})
}

func buildRuntimeGo(records map[string]Record) ([]byte, error) {
	names := make([]string, 0, len(requiredRecordSizes))
	for name := range requiredRecordSizes {
		names = append(names, name)
	}
	sort.Strings(names)
	var source strings.Builder
	source.WriteString("// Code generated by generate-surface-text-v1; DO NOT EDIT.\n")
	source.WriteString("package runtimeabi\n\n")
	source.WriteString("const SurfaceTextABIVersionV1 uint32 = 1\n")
	// Each digest constant puts its whole value on its own line, after an
	// empty-string operand that gofmt keeps, so the digest stays searchable and
	// the generated file stays within the repository line-length limit.
	writeDigestConst := func(name, digest string) {
		source.WriteString("const " + name + " = \"\" +\n\t\"" + digest + "\"\n")
	}
	writeDigestConst("SurfaceTextProfileSHA256V1", TextPreimageSHA256)
	writeDigestConst("SurfaceTextSourceAPISHA256V1", TextSourceAPISHA256)
	writeDigestConst("SurfaceTextSourceABISHA256V1", TextSourceABISHA256)
	writeDigestConst("SurfaceTextPrivacySuccessorSHA256V1", PrivacySuccessorSHA256)
	writeDigestConst("SurfacePrivacyDescriptorLayoutSHA256V1", runtimeContractDigestV1(
		"tetra.surface-text.privacy-descriptor-layout.v1\x00"+
			"bytes=128;align=16;little-endian;reserved-zero=120:8",
	))
	writeDigestConst("SurfacePrivacyCallContextContractSHA256V1", runtimeContractDigestV1(
		"tetra.surface-text.privacy-call-context.v1\x00"+
			"slots=8;descriptor,registry,generation,ordinal,digest-qwords=4",
	))
	writeDigestConst("SurfacePrivacyResolverABISHA256V1", runtimeContractDigestV1(
		"tetra.surface-text.privacy-resolver-abi.v1\x00"+
			"sysv:rdi,esi,rdx,ecx,r8,r9d->eax;output=128;align=64",
	))
	writeDigestConst("SurfacePrivacyCallABIExtensionSHA256V1", runtimeContractDigestV1(
		"tetra.call-abi.privacy-context-extension.v1\x00"+
			"after-raw-bounds;before-source-values;slots=8",
	))
	source.WriteString("\nconst (\n")
	source.WriteString("\tSurfaceTextPrivacySuccessorBytesV1 = 12611\n")
	source.WriteString("\tSurfacePrivacyDescriptorBytesV1 = 128\n")
	source.WriteString("\tSurfacePrivacyDescriptorAlignV1 = 16\n")
	source.WriteString("\tSurfacePrivacyCallContextSlotsV1 = 8\n")
	source.WriteString("\tSurfacePrivacyCallContextBytesV1 = 64\n")
	source.WriteString("\tSurfacePrivacyRegistryHandleV1 uint64 = 1\n")
	source.WriteString("\tSurfacePrivacyRegistryEntriesMaxV1 = 14\n")
	source.WriteString("\tSurfacePrivacyResolverOutputBytesV1 = 128\n")
	source.WriteString("\tSurfacePrivacyResolverOutputAlignV1 = 64\n")
	for _, name := range names {
		record, ok := records[name]
		if !ok {
			return nil, fmt.Errorf("runtime constant record %s is absent", name)
		}
		fmt.Fprintf(
			&source,
			"\tSurface%sBytesV1 = %d\n",
			strings.TrimSuffix(name, "V1"),
			record.Bytes,
		)
		fmt.Fprintf(
			&source,
			"\tSurface%sAlignV1 = %d\n",
			strings.TrimSuffix(name, "V1"),
			record.Alignment,
		)
	}
	source.WriteString(")\n\n")
	source.WriteString("const SurfacePrivacyResolverSymbolV1 = ")
	source.WriteString("\"__tetra_surface_text_privacy_resolve_v1\"\n")
	source.WriteString("const SurfacePrivacyContextSymbolV1 = ")
	source.WriteString("\"__tetra_surface_text_privacy_context_v1\"\n")
	source.WriteString("const SurfaceTextProviderAdapterSymbolV1 = ")
	source.WriteString("\"__tetra_surface_text_adapter_v1\"\n\n")
	source.WriteString("type SurfacePrivacyResolveKindV1 uint32\n\n")
	source.WriteString("const (\n")
	source.WriteString("\tSurfacePrivacyResolveOpenV1 SurfacePrivacyResolveKindV1 = iota + 1\n")
	source.WriteString("\tSurfacePrivacyResolveUseV1\n")
	source.WriteString("\tSurfacePrivacyResolveCleanupV1\n")
	source.WriteString(")\n\n")
	source.WriteString("type SurfacePrivacyResolveStatusV1 uint32\n\n")
	source.WriteString("const (\n")
	source.WriteString("\tSurfacePrivacyResolveOKV1 SurfacePrivacyResolveStatusV1 = iota\n")
	source.WriteString("\tSurfacePrivacyResolveInvalidArgumentV1\n")
	source.WriteString("\tSurfacePrivacyResolveNotActiveV1\n")
	source.WriteString("\tSurfacePrivacyResolveStaleIdentityV1\n")
	source.WriteString("\tSurfacePrivacyResolveDeniedV1\n")
	source.WriteString("\tSurfacePrivacyResolveABIMismatchV1\n")
	source.WriteString("\tSurfacePrivacyResolveCorruptV1\n")
	source.WriteString(")\n\n")
	source.WriteString("type SurfacePrivacyCallContextV1 struct {\n")
	source.WriteString("\tDescriptorHandle uint64\n")
	source.WriteString("\tRegistryHandle uint64\n")
	source.WriteString("\tRegistryGeneration uint64\n")
	source.WriteString("\tOrdinal uint64\n")
	source.WriteString("\tDescriptorDigestQwords [4]uint64\n")
	source.WriteString("}\n\n")
	source.WriteString("type SurfacePrivacyResolverOutputV1 struct {\n")
	source.WriteString("\tVersion uint32\n")
	source.WriteString("\tBytes uint32\n")
	source.WriteString("\tDescriptorHandle uint64\n")
	source.WriteString("\tRegistryHandle uint64\n")
	source.WriteString("\tRegistryGeneration uint64\n")
	source.WriteString("\tOrdinal uint32\n")
	source.WriteString("\tReserved0 uint32\n")
	source.WriteString("\tOwnerHandle uint64\n")
	source.WriteString("\tOwnerGeneration uint64\n")
	source.WriteString("\tRootGeneration uint64\n")
	source.WriteString("\tTextDomain uint64\n")
	source.WriteString("\tTextAuthority uint64\n")
	source.WriteString("\tDescriptorDigest [32]byte\n")
	source.WriteString("\tReserved1 [16]byte\n")
	source.WriteString("}\n")
	formatted, err := format.Source([]byte(source.String()))
	if err != nil {
		return nil, fmt.Errorf("format runtime ABI: %w", err)
	}
	return formatted, nil
}

func runtimeContractDigestV1(preimage string) string {
	digest := sha256.Sum256([]byte(preimage))
	return hex.EncodeToString(digest[:])
}

// CanonicalJSON emits compact, sorted-key JSON with no terminal newline. The
// generated contract values use only integers, strings, booleans, arrays, and
// objects, so this is the RFC 8785 representation for their closed domain.
func CanonicalJSON(value any) ([]byte, error) {
	intermediate, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := strictjson.DecodeExtensibleUseNumber(
		intermediate, &generic, strictjson.DefaultLimits(),
	); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(generic); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(output.Bytes(), []byte{'\n'}), nil
}

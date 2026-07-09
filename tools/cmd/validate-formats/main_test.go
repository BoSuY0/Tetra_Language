package main

import (
	"strings"
	"testing"

	"tetra_language/internal/toon"
)

const validFormatsReport = ("{\n  \"formats\": [\n    {\"name\":\"T4 Source Format\",\"exte" +
	"nsion\":\".t4\",\"role\":\"source\",\"description\":\"Tetra so" +
	"urce file for capsules, apps, kernels, drivers, UI, games, and" +
	" tests.\",\"primary\":true},\n    {\"name\":\"Legacy Tetra Sou" +
	"rce Format\",\"extension\":\".tetra\",\"role\":\"source\",\"de" +
	"scription\":\"Legacy Tetra source file kept for backward compa" +
	"tibility.\",\"legacy\":true},\n    {\"name\":\"Todex Fragment" +
	"\",\"extension\":\".tdx\",\"role\":\"todex-fragment\",\"descri" +
	"ption\":\"Todex encrypted semantic fragment.\"},\n    {\"name" +
	"\":\"T4 Seed\",\"extension\":\".t4s\",\"role\":\"offline-seed" +
	"\",\"description\":\"Tetra Seed offline bundle.\"},\n    {\"na" +
	"me\":\"T4 Interface\",\"extension\":\".t4i\",\"role\":\"interf" +
	"ace\",\"description\":\"T4 interface file for fast type-checki" +
	"ng without full source.\"},\n    {\"name\":\"T4 Proof\",\"exte" +
	"nsion\":\".t4p\",\"role\":\"proof\",\"description\":\"T4 proof" +
	" and verification file.\"},\n    {\"name\":\"T4 Replay\",\"ext" +
	"ension\":\".t4r\",\"role\":\"replay\",\"description\":\"T4 rep" +
	"lay file for reproducible bugs and desync reports.\"},\n    {" +
	"\"name\":\"T4 Quest\",\"extension\":\".t4q\",\"role\":\"quest" +
	"\",\"description\":\"T4 executable quest file.\"},\n    {\"nam" +
	"e\":\"Tetra NeedMap\",\"extension\":\".tneed\",\"role\":\"need" +
	"map\",\"description\":\"NeedMap file describing missing Todex " +
	"fragments for offline builds.\"},\n    {\"name\":\"Tetra Seman" +
	"tic Lock\",\"file_name\":\"Tetra.lock\",\"role\":\"semantic-lo" +
	"ck\",\"description\":\"Tetra semantic lockfile for versions, p" +
	"olicies, and reproducibility guarantees.\"}\n  ]\n}")

func TestValidateFormatsReportAcceptsExpectedShape(t *testing.T) {
	if err := validateFormatsReport([]byte(validFormatsReport)); err != nil {
		t.Fatalf("validate formats: %v", err)
	}
}

func TestValidateFormatsReportAcceptsTOON(t *testing.T) {
	raw, err := toon.ConvertJSONToTOON(
		[]byte(validFormatsReport),
		toon.Options{Deterministic: true, Strict: true},
	)
	if err != nil {
		t.Fatalf("json->toon: %v", err)
	}
	if err := validateFormatsReport(raw); err != nil {
		t.Fatalf("validate formats TOON: %v\n%s", err, raw)
	}
}

func TestValidateFormatsReportRejectsUnknownFields(t *testing.T) {
	raw := []byte(`{"formats":[],"extra":true}`)
	if err := validateFormatsReport(raw); err == nil ||
		!strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown top-level field failure, got %v", err)
	}

	raw = []byte(
		("{\"formats\":[{\"name\":\"T4 Source Format\",\"extension\":\"." +
			"t4\",\"role\":\"source\",\"description\":\"Tetra source file." +
			"\",\"primary\":true,\"extra\":true}]}"),
	)
	if err := validateFormatsReport(raw); err == nil ||
		!strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown nested field failure, got %v", err)
	}
}

func TestValidateFormatsReportRejectsDuplicateKeys(t *testing.T) {
	raw := []byte(("{\"formats\":[\n    {\"name\":\"T4 Source Format\",\"extension" +
		"\":\".t4\",\"role\":\"source\",\"description\":\"Tetra source " +
		"file.\",\"primary\":true},\n    {\"name\":\"Duplicate T4\",\"e" +
		"xtension\":\".t4\",\"role\":\"source\",\"description\":\"Dupli" +
		"cate source file.\"}\n  ]}"))
	if err := validateFormatsReport(raw); err == nil ||
		!strings.Contains(err.Error(), "duplicate format .t4") {
		t.Fatalf("expected duplicate failure, got %v", err)
	}
}

func TestValidateFormatsReportRejectsMissingT4Primary(t *testing.T) {
	raw := []byte(
		strings.Replace(validFormatsReport, `"primary":true`, `"primary":false`, 1),
	)
	if err := validateFormatsReport(raw); err == nil ||
		!strings.Contains(err.Error(), ".t4 must be primary source format") {
		t.Fatalf("expected missing .t4 primary failure, got %v", err)
	}
}

func TestValidateFormatsReportRejectsMissingTetraLegacy(t *testing.T) {
	raw := []byte(
		strings.Replace(validFormatsReport, `"legacy":true`, `"legacy":false`, 1),
	)
	if err := validateFormatsReport(raw); err == nil ||
		!strings.Contains(err.Error(), ".tetra must be legacy source format") {
		t.Fatalf("expected missing .tetra legacy failure, got %v", err)
	}
}

func TestValidateFormatsReportRejectsExtensionAndFileNameTogether(t *testing.T) {
	raw := []byte(
		("{\"formats\":[{\"name\":\"Broken\",\"extension\":\".bad\",\"fi" +
			"le_name\":\"Broken.tetra\",\"role\":\"source\",\"description\"" +
			":\"bad\"}]}"),
	)
	if err := validateFormatsReport(raw); err == nil ||
		!strings.Contains(err.Error(), "must not set both extension and file_name") {
		t.Fatalf("expected extension/file_name exclusivity failure, got %v", err)
	}
}

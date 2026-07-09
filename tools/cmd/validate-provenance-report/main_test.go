package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateProvenanceReportMatchesCorpus(t *testing.T) {
	corpusDir := writeSampleCorpus(t)
	raw := sampleReportJSON(t, corpusDir, "3")

	if err := validateProvenanceReport(raw, corpusDir); err != nil {
		t.Fatalf("validateProvenanceReport() error = %v", err)
	}
}

func TestValidateProvenanceReportRejectsCountDrift(t *testing.T) {
	corpusDir := writeSampleCorpus(t)
	raw := sampleReportJSON(t, corpusDir, "4")

	err := validateProvenanceReport(raw, corpusDir)
	if err == nil || !strings.Contains(err.Error(), "totals.values") {
		t.Fatalf("validateProvenanceReport() error = %v, want totals.values drift", err)
	}
}

func TestValidateProvenanceReportRequiresUnknownReasonBuckets(t *testing.T) {
	corpusDir := writeSampleCorpus(t)
	raw := strings.Replace(string(sampleReportJSON(t, corpusDir, "3")),
		("\"unknown_reason_buckets\": [\n    {\n      \"reason\": \"alia" +
			"s source has external or unknown provenance\",\n      \"value_" +
			"count\": 1,\n      \"fact_count\": 1,\n      \"artifacts\": [" +
			"\"sample.proof.json\"],\n      \"note\": \"sample unknown alia" +
			"s path\"\n    },\n    {\n      \"reason\": \"raw slice gateway" +
			" has external provenance unless an unsafe proof supplies more " +
			"facts\",\n      \"value_count\": 1,\n      \"fact_count\": 1," +
			"\n      \"artifacts\": [\"sample.proof.json\"],\n      \"note" +
			"\": \"sample external raw slice path\"\n    }\n  ],"),
		`"unknown_reason_buckets": [],`, 1)

	err := validateProvenanceReport([]byte(raw), corpusDir)
	if err == nil || !strings.Contains(err.Error(), "unknown_reason_buckets") {
		t.Fatalf(
			"validateProvenanceReport() error = %v, want missing reason bucket",
			err,
		)
	}
}

func writeSampleCorpus(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	proof := ("{\n  \"schema_version\": 1,\n  \"kind\": \"proof\",\n  \"targe" +
		"t\": \"linux-x64\",\n  \"bounds\": {\"totals\": {\"removed\": " +
		"0, \"left\": 1}},\n  \"proofs\": [{\"proof_id\": \"proof:sampl" +
		"e\"}],\n  \"plir\": {\n    \"funcs\": [\n      {\n        \"na" +
		"me\": \"sample.main\",\n        \"values\": [\n          {\"id" +
		"\": \"param:src\", \"provenance\": {\"kind\": \"param\", \"roo" +
		"t\": \"param:src\"}},\n          {\"id\": \"view:raw\", \"prov" +
		"enance\": {\"kind\": \"external\", \"root\": \"raw_parts\"}}," +
		"\n          {\"id\": \"local:lost\", \"provenance\": {\"kind\"" +
		": \"unknown\"}}\n        ],\n        \"facts\": [\n          {" +
		"\n            \"id\": \"f0\",\n            \"kind\": \"provena" +
		"nce_unknown\",\n            \"value_id\": \"view:raw\",\n     " +
		"       \"reason\": \"raw slice gateway has external provenance" +
		" unless an unsafe proof supplies more facts\"\n          },\n " +
		"         {\n            \"id\": \"f1\",\n            \"kind\":" +
		" \"provenance_unknown\",\n            \"value_id\": \"local:lo" +
		"st\",\n            \"reason\": \"alias source has external or " +
		"unknown provenance\"\n          },\n          {\n            " +
		"\"id\": \"f2\",\n            \"kind\": \"provenance_known\",\n" +
		"            \"value_id\": \"param:src\",\n            \"reason" +
		"\": \"checked parameter/local memory value\"\n          }\n   " +
		"     ],\n        \"proof_uses\": [{\"id\": \"u0\"}]\n      }\n" +
		"    ]\n  }\n}")
	if err := os.WriteFile(filepath.Join(dir, "sample.proof.json"), []byte(proof), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "sample.bounds.json"),
		[]byte(`{"totals":{"removed":0,"left":1}}`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	return dir
}

func sampleReportJSON(t *testing.T, corpusDir string, values string) []byte {
	t.Helper()
	report := `{
  "schema": "tetra.proof-coverage.provenance.v1",
  "generated_at": "2026-06-02",
  "corpus": {
    "path_glob": "` + filepath.ToSlash(filepath.Join(corpusDir, "*.proof.json")) + `",
    "proof_files": 1,
    "bounds_files": 1,
    "evidence_commands": ["go test fixture"]
  },
  "totals": {
    "artifacts": 1,
    "functions": 1,
    "values": ` + values + (",\n    \"facts\": 3,\n    \"proof_uses\": 1,\n    \"provenance" +
		"_counts\": {\n      \"allocation\": 0,\n      \"actor_transfer" +
		"\": 0,\n      \"external\": 1,\n      \"island\": 0,\n      \"" +
		"literal\": 0,\n      \"missing\": 0,\n      \"param\": 1,\n   " +
		"   \"stack\": 0,\n      \"unknown\": 1\n    },\n    \"provenan" +
		"ce_unknown_facts\": 2\n  },\n  \"artifacts\": [\n    {\n      " +
		"\"name\": \"sample\",\n      \"source\": \"examples/sample.tet" +
		"ra\",\n      \"proof\": \"sample.proof.json\",\n      \"bounds" +
		"\": \"sample.bounds.json\",\n      \"functions\": 1,\n      \"" +
		"values\": 3,\n      \"facts\": 3,\n      \"proof_uses\": 1,\n " +
		"     \"provenance_counts\": {\n        \"allocation\": 0,\n   " +
		"     \"actor_transfer\": 0,\n        \"external\": 1,\n       " +
		" \"island\": 0,\n        \"literal\": 0,\n        \"missing\":" +
		" 0,\n        \"param\": 1,\n        \"stack\": 0,\n        \"u" +
		"nknown\": 1\n      },\n      \"provenance_unknown_facts\": 2\n" +
		"    }\n  ],\n  \"unknown_reason_buckets\": [\n    {\n      \"r" +
		"eason\": \"alias source has external or unknown provenance\"," +
		"\n      \"value_count\": 1,\n      \"fact_count\": 1,\n      " +
		"\"artifacts\": [\"sample.proof.json\"],\n      \"note\": \"sam" +
		"ple unknown alias path\"\n    },\n    {\n      \"reason\": \"r" +
		"aw slice gateway has external provenance unless an unsafe proo" +
		"f supplies more facts\",\n      \"value_count\": 1,\n      \"f" +
		"act_count\": 1,\n      \"artifacts\": [\"sample.proof.json\"]," +
		"\n      \"note\": \"sample external raw slice path\"\n    }\n " +
		" ],\n  \"external_reason_buckets\": [\n    {\n      \"reason\"" +
		": \"raw slice gateway has external provenance unless an unsafe" +
		" proof supplies more facts\",\n      \"value_count\": 1,\n    " +
		"  \"fact_count\": 1,\n      \"artifacts\": [\"sample.proof.jso" +
		"n\"],\n      \"note\": \"sample external raw slice path\"\n   " +
		" }\n  ],\n  \"false_known_risk_points\": [\n    {\n      \"id" +
		"\": \"sample-risk\",\n      \"status\": \"covered_by_sample\"," +
		"\n      \"summary\": \"sample risk\",\n      \"corpus_evidence" +
		"\": \"sample corpus\",\n      \"code_evidence\": [\n        {" +
		"\n          \"path\": \"tools/cmd/validate-provenance-report/m" +
		"ain_test.go\",\n          \"line\": 1,\n          \"symbol\": " +
		"\"TestValidateProvenanceReportMatchesCorpus\",\n          \"ev" +
		"idence\": \"unit test fixture\"\n        }\n      ],\n      \"" +
		"artifact_evidence\": [\"sample.proof.json\"],\n      \"mitigat" +
		"ion\": \"keep validator active\"\n    }\n  ],\n  \"non_claims" +
		"\": [\"sample report is not production corpus\"]\n}")
	return []byte(report)
}

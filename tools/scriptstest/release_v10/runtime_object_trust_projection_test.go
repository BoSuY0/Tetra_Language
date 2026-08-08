package release_v10

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	rtmProjectionPath = "docs/architecture/runtime_object_trust_manifest_v1.md"
	rtmProjectionID   = "projection=rtm-access-field-tuples-readable.v1"
)

func TestRuntimeObjectTrustReadableFieldProjectionEqualsCanonicalAuthority(
	t *testing.T,
) {
	raw, err := os.ReadFile(filepath.Join(
		repoRoot(t),
		filepath.FromSlash(rtmProjectionPath),
	))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyRTMFieldProjection(string(raw)); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeObjectTrustReadableFieldProjectionRejectsDrift(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		repoRoot(t),
		filepath.FromSlash(rtmProjectionPath),
	))
	if err != nil {
		t.Fatal(err)
	}
	mutated := strings.Replace(string(raw), "configuration|0/4", "configuration|0/8", 1)
	if mutated == string(raw) {
		t.Fatal("readable projection fixture row is absent")
	}
	if err := verifyRTMFieldProjection(mutated); err == nil {
		t.Fatal("readable projection drift was accepted")
	}
}

func verifyRTMFieldProjection(document string) error {
	canonical, err := singleRTMTextFence(
		document,
		"schema=tetra.runtime-object-trust-manifest.v1",
	)
	if err != nil {
		return err
	}
	projection, err := singleRTMTextFence(document, rtmProjectionID)
	if err != nil {
		return err
	}

	keys := []string{
		"profile_field_tuples",
		"configuration_field_tuples",
		"authority_atomic_tuples",
		"authority_single_writer_tuples",
	}
	labels := []string{
		"profile",
		"configuration",
		"authority_atomic",
		"authority_single_writer",
	}
	want := make(map[string][]string, len(keys))
	for index, key := range keys {
		prefix := key + "="
		matches := make([]string, 0, 1)
		for _, line := range strings.Split(canonical, "\n") {
			if strings.HasPrefix(line, prefix) {
				matches = append(matches, strings.TrimPrefix(line, prefix))
			}
		}
		if len(matches) != 1 {
			return fmt.Errorf("canonical RTM tuple row %s has cardinality %d", key, len(matches))
		}
		for _, tuple := range strings.Split(matches[0], ",") {
			want[labels[index]] = append(
				want[labels[index]],
				strings.ReplaceAll(tuple, "_", "/"),
			)
		}
	}

	got := make(map[string][]string, len(labels))
	labelIndex := 0
	lines := strings.Split(projection, "\n")
	if len(lines) < 2 || lines[0] != rtmProjectionID {
		return fmt.Errorf("readable RTM tuple projection header differs")
	}
	for _, line := range lines[1:] {
		parts := strings.Split(line, "|")
		if len(parts) != 2 || labelIndex >= len(labels) {
			return fmt.Errorf("readable RTM tuple projection row is invalid: %q", line)
		}
		for labelIndex < len(labels) && parts[0] != labels[labelIndex] {
			labelIndex++
		}
		if labelIndex >= len(labels) || parts[0] != labels[labelIndex] {
			return fmt.Errorf("readable RTM tuple projection order differs: %q", line)
		}
		got[parts[0]] = append(got[parts[0]], parts[1])
	}
	if !reflect.DeepEqual(got, want) {
		return fmt.Errorf("readable RTM tuple projection differs from canonical authority")
	}
	return nil
}

func singleRTMTextFence(document, firstLine string) (string, error) {
	needle := "```text\n" + firstLine + "\n"
	start := strings.Index(document, needle)
	if start < 0 || strings.Index(document[start+len(needle):], needle) >= 0 {
		return "", fmt.Errorf("RTM text fence %q is absent or duplicated", firstLine)
	}
	payloadStart := start + len("```text\n")
	end := strings.Index(document[payloadStart:], "\n```\n")
	if end < 0 {
		return "", fmt.Errorf("RTM text fence %q is unterminated", firstLine)
	}
	return document[payloadStart : payloadStart+end], nil
}

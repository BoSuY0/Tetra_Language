//go:build linux && amd64

package testallcapture

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const (
	CanonicalGoObservationName = "shadow-capture/canonical-go-observation.json"
	CanonicalGoStreamName      = "shadow-capture/canonical-go-stdout.jsonl"
)

type CanonicalGoSpan struct {
	ID     string
	Action string
	Offset int64
	Length int
}

type canonicalGoOriginals struct {
	Observation original `json:"observation"`
	Stream      original `json:"stream"`
}

type canonicalGoLeaf struct {
	action   string
	terminal original
}

func CanonicalGoTerminalName(id string) string {
	return "shadow-capture/canonical-go-terminals/" + digest([]byte(testallplan.GoRosterFamily+
		"\x00"+id)) + ".jsonl"
}

func (s *Sink) RecordCanonicalGo(observationBytes, stream []byte, spans []CanonicalGoSpan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.directory == nil {
		return os.ErrClosed
	}
	if s.final != nil {
		return ErrSealed
	}
	if s.goBundle == nil {
		return errors.New("canonical Go original retention was not selected")
	}
	if s.goBundle.Observation.StoredAs != "" {
		return ErrConflict
	}
	var family testallplan.ChildFamily
	for _, planned := range s.plan.NestedInventory.Families {
		if planned.ID == testallplan.GoRosterFamily {
			family = planned
			break
		}
	}
	limits := strictjson.DefaultLimits()
	var observed struct {
		testallplan.Identity
		Schema         string `json:"schema"`
		PlanSHA256     string `json:"plan_sha256"`
		FamilyRevision string `json:"family_revision_sha256"`
		RawSHA256      string `json:"raw_sha256"`
	}
	if family.ID == "" || family.Protocol != testallplan.GoRosterProtocol ||
		len(stream) == 0 || len(stream) > limits.MaxInputBytes ||
		strictjson.DecodeExtensible(observationBytes, &observed, limits) != nil ||
		observed.Schema != "tetra.test-all.canonical-go-observation.v1" ||
		observed.Identity != s.binding.Identity || observed.PlanSHA256 != s.binding.PlanSHA256 ||
		observed.FamilyRevision != family.RevisionSHA256 || observed.RawSHA256 != digest(stream) {
		return errors.New("canonical Go originals do not match the pinned family, attempt and stream")
	}
	expected := make(map[string]bool)
	for _, child := range family.Required {
		if child.ResultMode == testallplan.ResultRun && child.Target == s.binding.Target &&
			child.Artifact == "" {
			expected[child.ID] = true
		}
	}
	records := make(map[string]canonicalGoLeaf, len(spans))
	for _, span := range spans {
		if !expected[span.ID] || records[span.ID].action != "" ||
			(span.Action != "pass" && span.Action != "fail") ||
			span.Offset < 0 || span.Offset >= int64(len(stream)) ||
			span.Length < 1 || int64(span.Length) > int64(len(stream))-span.Offset {
			return errors.New("canonical Go terminal is not a unique planned named record")
		}
		line := stream[span.Offset : span.Offset+int64(span.Length)]
		var event struct {
			Action  string
			Package string
			Test    string
		}
		if line[len(line)-1] != '\n' || bytes.Count(line, []byte{'\n'}) != 1 ||
			(span.Offset > 0 && stream[span.Offset-1] != '\n') ||
			strictjson.DecodeExtensible(line, &event, limits) != nil || event.Action != span.Action ||
			event.Test == "" {
			return errors.New("canonical Go terminal bytes do not match the named action")
		}
		stableID := "./" + event.Test
		if event.Package != "tetra_language" {
			path, ok := strings.CutPrefix(event.Package, "tetra_language/")
			if !ok || path == "" {
				return errors.New("canonical Go terminal package is outside the planned module")
			}
			stableID = "./" + path + "/" + event.Test
		}
		if stableID != span.ID {
			return errors.New("canonical Go terminal bytes do not match the stable child ID")
		}
		records[span.ID] = canonicalGoLeaf{action: span.Action,
			terminal: retained(CanonicalGoTerminalName(span.ID), digest(line))}
	}
	bundle := canonicalGoOriginals{
		Observation: retained(CanonicalGoObservationName, digest(observationBytes)),
		Stream:      retained(CanonicalGoStreamName, observed.RawSHA256),
	}
	if err := s.install(bundle.Observation.StoredAs, observationBytes); err != nil {
		return err
	}
	if err := s.install(bundle.Stream.StoredAs, stream); err != nil {
		return err
	}
	s.goBundle = &bundle
	var result error
	for _, span := range spans {
		record := records[span.ID]
		raw := stream[span.Offset : span.Offset+int64(span.Length)]
		if err := s.install(record.terminal.StoredAs, raw); err != nil {
			result = errors.Join(result, fmt.Errorf("retain canonical Go named terminal: %w", err))
			continue
		}
		s.goLeaves[span.ID] = record
	}
	return result
}

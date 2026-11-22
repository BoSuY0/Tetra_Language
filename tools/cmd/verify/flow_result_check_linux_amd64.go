package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"

	"tetra_language/internal/strictjson"
	verifyfull "tetra_language/tools/internal/verify/full"
)

type flowResultStatus string

const (
	flowResultClean      flowResultStatus = "complete-no-findings"
	flowResultFindings   flowResultStatus = "complete-findings"
	flowResultIncomplete flowResultStatus = "incomplete"
	flowResultSchema                      = "tetra.flow-only-result.v1"
	flowResultMaxFrame                    = 64 << 10
	flowResultMaxSamples                  = 32
	flowResultMaxPath                     = 256
)

type flowResultLocation struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type flowResultFrame struct {
	Schema       string               `json:"schema"`
	FindingCount int                  `json:"finding_count"`
	Locations    []flowResultLocation `json:"locations"`
	Status       flowResultStatus     `json:"status"`
}

type flowResultObservation struct {
	Stdout         []byte
	StdoutComplete bool
	Exited         bool
	ExitCode       int
}

type checkedFlowResult struct {
	Projection   flowDataProjection
	Status       flowResultStatus
	FindingCount int
	Locations    []flowResultLocation
}

func checkFlowResult(projection flowDataProjection, manifestBytes []byte, observation flowResultObservation) (checkedFlowResult, error) {
	var unavailable checkedFlowResult
	raw := observation.Stdout
	if !observation.Exited || !observation.StdoutComplete || len(raw) == 0 ||
		len(raw) > flowResultMaxFrame || raw[len(raw)-1] != '\n' {
		return unavailable, errors.New("Flow result capture or terminal exit is unavailable")
	}
	manifest, err := decodeFlowDataManifest(projection.Candidate, projection.Tree, projection.ManifestSHA256, manifestBytes)
	if err != nil || projection.Files != len(manifest.Entries) || projection.Bytes < 0 || projection.Bytes > flowDataMaxBytes {
		return unavailable, errors.New("Flow result scope does not match the supplied projection")
	}
	var frame flowResultFrame
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes, limits.MaxArrayItems = flowResultMaxFrame, flowResultMaxSamples
	if err := strictjson.Decode(raw, &frame, limits); err != nil {
		return unavailable, errors.New("Flow result is not a supported v1 frame")
	}
	canonical, err := json.Marshal(frame)
	if err != nil || !bytes.Equal(raw, append(canonical, '\n')) || frame.Schema != flowResultSchema ||
		frame.FindingCount < 0 || frame.Locations == nil || len(frame.Locations) > frame.FindingCount ||
		(frame.FindingCount > 0 && (projection.Files == 0 || projection.Bytes == 0)) {
		return unavailable, errors.New("Flow result frame or finding summary is inconsistent")
	}
	exit := observation.ExitCode
	switch frame.Status {
	case flowResultClean:
		if exit != 0 || frame.FindingCount != 0 {
			return unavailable, errors.New("Flow clean result disagrees with its terminal exit or findings")
		}
	case flowResultFindings:
		if exit != 1 || frame.FindingCount == 0 {
			return unavailable, errors.New("Flow findings result disagrees with its terminal exit or findings")
		}
	case flowResultIncomplete:
		if exit != 1 && (exit != 2 || frame.FindingCount != 0) {
			return unavailable, errors.New("Flow incomplete result disagrees with its terminal exit or findings")
		}
	default:
		return unavailable, errors.New("Flow result status is unsupported")
	}
	for _, location := range frame.Locations {
		_, inScope := slices.BinarySearchFunc(manifest.Entries, []byte(location.Path),
			func(entry verifyfull.TreeEntry, name []byte) int { return bytes.Compare(entry.Path, name) })
		if !inScope || !flowResultSamplePath(location.Path) || location.Line < 1 || location.Column < 1 {
			return unavailable, errors.New("Flow result location is unavailable in the projected scope")
		}
	}
	if len(frame.Locations) < min(frame.FindingCount, flowResultMaxSamples) &&
		!slices.ContainsFunc(manifest.Entries, func(entry verifyfull.TreeEntry) bool {
			return !flowResultSamplePath(string(entry.Path))
		}) {
		return unavailable, errors.New("Flow result is missing required location samples")
	}
	return checkedFlowResult{
		Projection: projection, Status: frame.Status, FindingCount: frame.FindingCount,
		Locations: frame.Locations,
	}, nil
}

func flowResultSamplePath(name string) bool {
	return len(name) <= flowResultMaxPath && rosterPath(name) &&
		!strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) })
}

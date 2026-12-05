package flowresult

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/gitwire"
)

const ManifestSchema = "tetra.verify.flow-data-manifest.v1"
const MaxDataBytes = 16 << 20

var objectID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

type Manifest struct {
	Schema    string              `json:"schema"`
	Candidate string              `json:"candidate"`
	Tree      string              `json:"tree"`
	Entries   []gitwire.TreeEntry `json:"entries"`
}

type Projection struct {
	Candidate, Tree, ManifestSHA256 string
	Files                           int
	Bytes                           int64
}

func DecodeManifest(candidate, tree, pin string, raw []byte) (Manifest, error) {
	var manifest Manifest
	limits := strictjson.DefaultLimits()
	if !objectID.MatchString(candidate) || !objectID.MatchString(tree) ||
		len(candidate) != len(tree) || len(raw) > limits.MaxInputBytes ||
		fmt.Sprintf("%x", sha256.Sum256(raw)) != pin {
		return manifest, errors.New(
			"Flow manifest requires exact candidate, tree and independently matched digest")
	}
	if err := strictjson.Decode(raw, &manifest, limits); err != nil {
		return manifest, err
	}
	canonical, err := json.Marshal(manifest)
	if err != nil || !bytes.Equal(raw, append(canonical, '\n')) ||
		manifest.Schema != ManifestSchema || manifest.Candidate != candidate ||
		manifest.Tree != tree || manifest.Entries == nil {
		return manifest, errors.New("Flow manifest is not canonical for the expected candidate tree")
	}
	return manifest, nil
}

type Status string

const (
	completeClean Status = "complete-no-findings"
	Findings      Status = "complete-findings"
	incomplete    Status = "incomplete"
	resultSchema         = "tetra.flow-only-result.v1"
	MaxFrame             = 64 << 10
	maxSamples           = 32
	maxPath              = 256
)

type Location struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type resultFrame struct {
	Schema       string     `json:"schema"`
	FindingCount int        `json:"finding_count"`
	Locations    []Location `json:"locations"`
	Status       Status     `json:"status"`
}

type Observation struct {
	Stdout         []byte
	StdoutComplete bool
	Exited         bool
	ExitCode       int
}

type Checked struct {
	Projection   Projection
	Status       Status
	FindingCount int
	Locations    []Location
}

func Check(projection Projection, manifestBytes []byte, observation Observation) (Checked, error) {
	var unavailable Checked
	raw := observation.Stdout
	if !observation.Exited || !observation.StdoutComplete || len(raw) == 0 ||
		len(raw) > MaxFrame || raw[len(raw)-1] != '\n' {
		return unavailable, errors.New("Flow result capture or terminal exit is unavailable")
	}
	manifest, err := DecodeManifest(projection.Candidate, projection.Tree,
		projection.ManifestSHA256, manifestBytes)
	if err != nil || projection.Files != len(manifest.Entries) || projection.Bytes < 0 ||
		projection.Bytes > MaxDataBytes {
		return unavailable, errors.New("Flow result scope does not match the supplied projection")
	}
	var frame resultFrame
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes, limits.MaxArrayItems = MaxFrame, maxSamples
	if err := strictjson.Decode(raw, &frame, limits); err != nil {
		return unavailable, errors.New("Flow result is not a supported v1 frame")
	}
	canonical, err := json.Marshal(frame)
	if err != nil || !bytes.Equal(raw, append(canonical, '\n')) || frame.Schema != resultSchema ||
		frame.FindingCount < 0 || frame.Locations == nil || len(frame.Locations) > frame.FindingCount ||
		(frame.FindingCount > 0 && (projection.Files == 0 || projection.Bytes == 0)) {
		return unavailable, errors.New("Flow result frame or finding summary is inconsistent")
	}
	exit := observation.ExitCode
	switch frame.Status {
	case completeClean:
		if exit != 0 || frame.FindingCount != 0 {
			return unavailable, errors.New("Flow clean result disagrees with its terminal exit or findings")
		}
	case Findings:
		if exit != 1 || frame.FindingCount == 0 {
			return unavailable, errors.New(
				"Flow findings result disagrees with its terminal exit or findings")
		}
	case incomplete:
		if exit != 1 && (exit != 2 || frame.FindingCount != 0) {
			return unavailable, errors.New(
				"Flow incomplete result disagrees with its terminal exit or findings")
		}
	default:
		return unavailable, errors.New("Flow result status is unsupported")
	}
	for _, location := range frame.Locations {
		_, inScope := slices.BinarySearchFunc(manifest.Entries, []byte(location.Path),
			func(entry gitwire.TreeEntry, name []byte) int { return bytes.Compare(entry.Path, name) })
		if !inScope || !samplePath(location.Path) || location.Line < 1 || location.Column < 1 {
			return unavailable, errors.New("Flow result location is unavailable in the projected scope")
		}
	}
	if len(frame.Locations) < min(frame.FindingCount, maxSamples) &&
		!slices.ContainsFunc(manifest.Entries, func(entry gitwire.TreeEntry) bool {
			return !samplePath(string(entry.Path))
		}) {
		return unavailable, errors.New("Flow result is missing required location samples")
	}
	return Checked{
		Projection: projection, Status: frame.Status, FindingCount: frame.FindingCount,
		Locations: frame.Locations,
	}, nil
}

func samplePath(name string) bool {
	return len(name) <= maxPath && rosterPath(name) &&
		!strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) })
}

func rosterPath(name string) bool {
	return fs.ValidPath(name) && !strings.ContainsAny(name, "\\:\x00")
}

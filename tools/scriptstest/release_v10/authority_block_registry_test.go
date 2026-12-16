package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"tetra_language/tools/internal/releasefixture"
)

const (
	abrRegistryPath = "docs/contracts/release/" +
		"v1-authority-block-registry.v1.json"
	abrSchemaPath = "docs/contracts/release/" +
		"v1-authority-block-registry.v1.schema.json"
	abrGraphPath = "docs/contracts/release/" +
		"v1-security-authority-graph.v1.json"
	abrGenerationThreeArchivePath = "docs/contracts/release/archive/" +
		"v1-authority-block-registry.v1.generation-3.jcs"
	abrRejectionPath        = "docs/architecture/security_authority_graph_v1.md"
	abrOpenat2ResolvePolicy = uint64(
		0x01 | // RESOLVE_NO_XDEV
			0x02 | // RESOLVE_NO_MAGICLINKS
			0x04 | // RESOLVE_NO_SYMLINKS
			0x08, // RESOLVE_BENEATH
	)
	abrExpectedDocumentCount        = 27
	abrExpectedLiveEntryCount       = 101
	abrExpectedTombstoneCount       = 4
	abrExpectedEntryCount           = 105
	abrExpectedRendererBindingCount = 33
	abrExpectedManifestBytes        = abrExpectedLiveEntryCount * 130
	abrAuthorityPublicationLockPath = ".workflow/" +
		"tetra-v1-roadmap-ultra-rearchitecture/" +
		".authority-publication.v1.lock"
	abrAuthorityPublicationLockBytes = "tetra.authority-publication-lock.v1\n"
)

var (
	abrHex64              = regexp.MustCompile(`^[0-9a-f]{64}$`)
	abrAuthorityFirstLine = regexp.MustCompile(
		`^(?:schema=)?tetra\.[A-Za-z0-9_.|=-]+$`,
	)
	abrFenceOpener = regexp.MustCompile("^```([A-Za-z0-9._+-]*)\\n$")
	abrToken       = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
)

const (
	abrDigestTagOpener        = "<!-- TETRA-AUTHORITY-DIGEST-V1\n"
	abrDigestTagEntryPrefix   = "entry_id="
	abrDigestTagPayloadPrefix = "payload_sha256="
	abrDigestTagCloser        = "-->\n"
)

type abrRegistry struct {
	Schema                         string               `json:"schema"`
	RegistryVersion                int64                `json:"registry_version"`
	RegistryGeneration             string               `json:"registry_generation"`
	Predecessor                    abrPredecessor       `json:"predecessor"`
	SchemaBinding                  abrSchemaBinding     `json:"schema_binding"`
	Normalization                  map[string]string    `json:"normalization"`
	Limits                         map[string]int64     `json:"limits"`
	DocumentCount                  int64                `json:"document_count"`
	LiveEntryCount                 int64                `json:"live_entry_count"`
	HistoricalProhibitedEntryCount int64                `json:"historical_prohibited_entry_count"`
	RendererDigestBindingCount     int64                `json:"renderer_digest_binding_count"`
	Documents                      []abrDocument        `json:"documents"`
	Entries                        []abrEntry           `json:"entries"`
	RendererDigestBindings         []abrRendererBinding `json:"renderer_digest_bindings"`
}

type abrPredecessor struct {
	ArchivePath string `json:"archive_path,omitempty"`
	State       string `json:"state"`
	RawSHA256   string `json:"raw_sha256,omitempty"`
}

type abrSchemaBinding struct {
	Path      string `json:"path"`
	RawSHA256 string `json:"raw_sha256"`
}

type abrDocument struct {
	Path                           string `json:"path"`
	ScanPolicy                     string `json:"scan_policy"`
	LiveEntryCount                 int64  `json:"live_entry_count"`
	HistoricalProhibitedEntryCount int64  `json:"historical_prohibited_entry_count"`
}

type abrEntry struct {
	EntryIDSHA256  string          `json:"entry_id_sha256"`
	Path           string          `json:"path"`
	SelectorLines  []string        `json:"selector_lines"`
	FenceInfo      string          `json:"fence_info"`
	Lifecycle      string          `json:"lifecycle"`
	AuthorityClass string          `json:"authority_class"`
	Verification   abrVerification `json:"verification"`
}

type abrVerification struct {
	Mode                     string `json:"mode"`
	GraphPath                string `json:"graph_path,omitempty"`
	GraphNodeID              string `json:"graph_node_id,omitempty"`
	EnvelopeMarker           string `json:"envelope_marker,omitempty"`
	BindingPolicy            string `json:"binding_policy,omitempty"`
	ReplacementEntryIDSHA256 string `json:"replacement_entry_id_sha256,omitempty"`
	RejectionEvidencePath    string `json:"rejection_evidence_path,omitempty"`
}

type abrRendererBinding struct {
	Token         string `json:"token"`
	EntryIDSHA256 string `json:"entry_id_sha256"`
}

type abrFenceBlock struct {
	info      string
	payload   []byte
	opener    int
	closerEnd int
}

type abrManifestRow struct {
	EntryID string
	Digest  string
}

type abrGraphNode struct {
	ID               string `json:"id"`
	Path             string `json:"path"`
	Marker           string `json:"marker"`
	ProjectionBytes  int64  `json:"projection_bytes"`
	ProjectionSHA256 string `json:"projection_sha256"`
}

type abrGraph struct {
	Nodes []abrGraphNode `json:"nodes"`
}

type abrOpenHow struct {
	Flags   uint64
	Mode    uint64
	Resolve uint64
}

type abrRoot struct {
	file                  *os.File
	identity              syscall.Stat_t
	authorityLock         *os.File
	authorityLockIdentity syscall.Stat_t
}

func TestAuthorityBlockRegistryPreTagSemanticIntersection(t *testing.T) {
	root := abrMustOpenRoot(t, releasefixture.Authority(t, repoRoot(t)))
	defer root.Close()
	registryRaw := abrMustReadRegular(t, root, abrRegistryPath, 262144)
	schemaRaw := abrMustReadRegular(t, root, abrSchemaPath, 262144)
	registry, err := abrLoadRegistry(registryRaw, schemaRaw)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := abrScanRepository(root, registry, false)
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := abrSerializeManifest(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest) != abrExpectedManifestBytes {
		t.Fatalf("pre-tag semantic manifest bytes = %d", len(manifest))
	}
	abrMustVerifyRoot(t, root)
}

// Frozen predecessor selector; the current generation-4 manifest follows.
// generation3CompilerPayloadManifestSHA256=01ae0ed09e5ea3434073db53a6e160021a1a52429bc87c0489bdd8dac0a525fd
// generation4CompilerPayloadManifestSHA256=
// 3cac41502ec8b0030cf2777d9d484877369a501c3215a9c52c70e2f32b596152
func TestAuthorityBlockRegistryCurrentInstanceAndOracle(t *testing.T) {
	root := abrMustOpenRoot(t, releasefixture.Authority(t, repoRoot(t)))
	defer root.Close()
	registryRawA := abrMustReadRegular(t, root, abrRegistryPath, 262144)
	schemaRawA := abrMustReadRegular(t, root, abrSchemaPath, 262144)
	registryA, err := abrLoadRegistry(registryRawA, schemaRawA)
	if err != nil {
		t.Fatal(err)
	}
	if got := sha256.Sum256(registryRawA); hex.EncodeToString(got[:]) !=
		"7e0fefef500cc06c29c227e484f36faa048f681be15a6f83209418b4b2ed1a81" {
		t.Fatalf("generation-4 registry bytes changed without a successor: %x", got)
	}
	if len(registryRawA) != 49779 || len(schemaRawA) != 6725 {
		t.Fatalf("generation-4 registry/schema byte counts = %d/%d",
			len(registryRawA), len(schemaRawA))
	}

	first, err := abrScanRepository(root, registryA, true)
	if err != nil {
		t.Fatal(err)
	}
	registryRawB := abrMustReadRegular(t, root, abrRegistryPath, 262144)
	schemaRawB := abrMustReadRegular(t, root, abrSchemaPath, 262144)
	if !bytes.Equal(registryRawA, registryRawB) ||
		!bytes.Equal(schemaRawA, schemaRawB) {
		t.Fatal("registry or schema drifted between capture A and B")
	}
	registryB, err := abrLoadRegistry(registryRawB, schemaRawB)
	if err != nil {
		t.Fatal(err)
	}
	second, err := abrScanRepository(root, registryB, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != abrExpectedLiveEntryCount ||
		!abrManifestEqual(first, second) {
		t.Fatalf("authority manifest is not a stable generation-4 result")
	}
	firstBytes, firstDigest, err := abrSerializeManifest(first)
	if err != nil {
		t.Fatal(err)
	}
	secondBytes, secondDigest, err := abrSerializeManifest(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstBytes, secondBytes) || firstDigest != secondDigest {
		t.Fatal("serialized authority manifests differ")
	}
	if os.Getenv("TETRA_EMIT_AUTHORITY_BLOCK_MANIFEST_V1") == "1" {
		fmt.Printf(
			"TETRA_AUTHORITY_BLOCK_MANIFEST_V1|rows=101|bytes=13130|"+
				"sha256=%s|hex=%s\n",
			firstDigest, hex.EncodeToString(firstBytes),
		)
	}
	expectedIndex := 0
	for _, entry := range registryA.Entries {
		if entry.Lifecycle != "LIVE_REQUIRED" {
			continue
		}
		if first[expectedIndex].EntryID != entry.EntryIDSHA256 {
			t.Fatalf("manifest order diverged at row %d", expectedIndex)
		}
		expectedIndex++
	}
	abrMustVerifyRoot(t, root)
}

func TestAuthorityBlockRegistryJSONAndSchemaMutationCorpus(t *testing.T) {
	root := abrMustOpenRoot(t, releasefixture.Authority(t, repoRoot(t)))
	defer root.Close()
	raw := abrMustReadRegular(t, root, abrRegistryPath, 262144)
	schemaRaw := abrMustReadRegular(t, root, abrSchemaPath, 262144)
	registry, err := abrLoadRegistry(raw, schemaRaw)
	if err != nil {
		t.Fatal(err)
	}

	invalidRaw := map[string][]byte{
		"duplicate key": []byte(`{"schema":"a","schema":"b"}`),
		"null": bytes.Replace(raw, []byte(`"registry_version":1`),
			[]byte(`"registry_version":null`), 1),
		"float": bytes.Replace(raw, []byte(`"registry_version":1`),
			[]byte(`"registry_version":1.0`), 1),
		"non JCS":     append([]byte(" "), raw...),
		"terminal LF": append(append([]byte(nil), raw...), '\n'),
	}
	for name, candidate := range invalidRaw {
		t.Run(name, func(t *testing.T) {
			if _, _, err := abrDecodeJCS(candidate, 262144); err == nil {
				t.Fatal("invalid registry JSON was accepted")
			}
		})
	}

	mutations := map[string]func(*abrRegistry){
		"missing document": func(value *abrRegistry) {
			value.Documents = value.Documents[:len(value.Documents)-1]
		},
		"extra document": func(value *abrRegistry) {
			value.Documents = append(value.Documents, value.Documents[0])
		},
		"unordered documents": func(value *abrRegistry) {
			value.Documents[0], value.Documents[1] = value.Documents[1], value.Documents[0]
		},
		"document count": func(value *abrRegistry) { value.DocumentCount++ },
		"missing entry": func(value *abrRegistry) {
			value.Entries = value.Entries[:len(value.Entries)-1]
		},
		"extra entry": func(value *abrRegistry) {
			value.Entries = append(value.Entries, value.Entries[0])
		},
		"unordered entries": func(value *abrRegistry) {
			value.Entries[0], value.Entries[1] = value.Entries[1], value.Entries[0]
		},
		"entry id": func(value *abrRegistry) {
			value.Entries[0].EntryIDSHA256 = strings.Repeat("0", 64)
		},
		"duplicate id": func(value *abrRegistry) {
			value.Entries[1].EntryIDSHA256 = value.Entries[0].EntryIDSHA256
		},
		"duplicate selector": func(value *abrRegistry) {
			value.Entries[1].Path = value.Entries[0].Path
			value.Entries[1].SelectorLines = append(
				[]string(nil), value.Entries[0].SelectorLines...,
			)
			value.Entries[1].EntryIDSHA256 = value.Entries[0].EntryIDSHA256
		},
		"live count": func(value *abrRegistry) { value.LiveEntryCount-- },
		"tombstone count": func(value *abrRegistry) {
			value.HistoricalProhibitedEntryCount++
		},
		"renderer count": func(value *abrRegistry) {
			value.RendererDigestBindingCount--
		},
		"missing token": func(value *abrRegistry) {
			value.RendererDigestBindings = value.RendererDigestBindings[1:]
		},
		"duplicate token": func(value *abrRegistry) {
			value.RendererDigestBindings[1].Token =
				value.RendererDigestBindings[0].Token
		},
		"unregistered token": func(value *abrRegistry) {
			value.RendererDigestBindings[0].Token = "UNREGISTERED_DIGEST"
		},
		"tombstone token target": func(value *abrRegistry) {
			for _, entry := range value.Entries {
				if entry.Lifecycle == "HISTORICAL_PROHIBITED" {
					value.RendererDigestBindings[0].EntryIDSHA256 =
						entry.EntryIDSHA256
					return
				}
			}
		},
		"graph path": func(value *abrRegistry) {
			entry := abrFirstClass(value, "SECURITY_GRAPH_PROJECTION")
			entry.Verification.GraphPath = "docs/contracts/release/other.json"
		},
		"graph node": func(value *abrRegistry) {
			entry := abrFirstClass(value, "SECURITY_GRAPH_PROJECTION")
			entry.Verification.GraphNodeID = "substituted"
		},
		"graph envelope": func(value *abrRegistry) {
			entry := abrFirstClass(value, "SECURITY_GRAPH_PROJECTION")
			entry.Verification.EnvelopeMarker = "substituted"
		},
		"binding policy": func(value *abrRegistry) {
			entry := abrFirstClass(value, "SECURITY_DEPENDENCY_BINDING")
			entry.Verification.BindingPolicy = "SUBSTITUTED"
		},
		"replacement target": func(value *abrRegistry) {
			entry := abrFirstClass(value, "HISTORICAL_REJECTION")
			entry.Verification.ReplacementEntryIDSHA256 = strings.Repeat("f", 64)
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			candidate := abrCloneRegistry(t, registry)
			mutate(&candidate)
			if err := abrValidateRegistrySemantics(candidate); err == nil {
				t.Fatal("semantic registry mutation was accepted")
			}
		})
	}

	_, generic, err := abrDecodeStrict(raw, 262144)
	if err != nil {
		t.Fatal(err)
	}
	generic["unregistered"] = true
	unregistered, err := abrCanonicalize(generic)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := abrDecodeRegistry(unregistered); err == nil {
		t.Fatal("unregistered top-level field was accepted")
	}

	for name, mutate := range map[string]func(map[string]any){
		"predecessor extra": func(value map[string]any) {
			value["predecessor"].(map[string]any)["extra"] = true
		},
		"schema binding extra": func(value map[string]any) {
			value["schema_binding"].(map[string]any)["extra"] = true
		},
		"document extra": func(value map[string]any) {
			value["documents"].([]any)[0].(map[string]any)["extra"] = true
		},
		"entry extra": func(value map[string]any) {
			value["entries"].([]any)[0].(map[string]any)["extra"] = true
		},
		"verification extra": func(value map[string]any) {
			entry := value["entries"].([]any)[0].(map[string]any)
			entry["verification"].(map[string]any)["extra"] = true
		},
		"renderer binding extra": func(value map[string]any) {
			value["renderer_digest_bindings"].([]any)[0].(map[string]any)["extra"] = true
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, candidate, err := abrDecodeStrict(raw, 262144)
			if err != nil {
				t.Fatal(err)
			}
			mutate(candidate)
			candidateRaw, err := abrCanonicalize(candidate)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := abrDecodeRegistry(candidateRaw); err == nil {
				t.Fatal("nested unregistered field was accepted")
			}
		})
	}
	abrMustVerifyRoot(t, root)
}

func TestAuthorityBlockRegistryFenceTagAndPathMutationCorpus(t *testing.T) {
	entryA := abrSyntheticEntry(
		"docs/a.md", []string{"schema=tetra.scalar.physical-abi.v1"},
	)
	entryB := abrSyntheticEntry(
		"docs/a.md", []string{
			"schema=tetra.scalar.physical-abi.v1", "target=linux-x64-sysv",
		},
	)
	payload := []byte(
		"schema=tetra.scalar.physical-abi.v1\n" +
			"target=linux-x64-sysv\nvalue=1\n",
	)
	doc := append([]byte("```text\n"), payload...)
	doc = append(doc, []byte("```\n")...)
	if _, err := abrScanDocument("docs/a.md", doc, []abrEntry{entryA, entryB}, false); err == nil {
		t.Fatal("one-line selector prefix ambiguity was accepted")
	}

	one := abrSyntheticEntry("docs/a.md", []string{"schema=tetra.example.v1"})
	goodPayload := []byte("schema=tetra.example.v1\nvalue=1\n")
	good := append([]byte("```text\n"), goodPayload...)
	good = append(good, []byte("```\n")...)
	tag := abrRenderDigestTag(
		one.EntryIDSHA256,
		fmt.Sprintf("%x", sha256.Sum256(goodPayload)),
	)
	good = append(good, []byte(tag)...)
	if _, err := abrScanDocument("docs/a.md", good, []abrEntry{one}, true); err != nil {
		t.Fatalf("valid typed tag rejected: %v", err)
	}

	badDocuments := map[string][]byte{
		"wrong info":       bytes.Replace(good, []byte("```text\n"), []byte("```json\n"), 1),
		"tilde fence":      bytes.Replace(good, []byte("```text\n"), []byte("~~~text\n"), 1),
		"unclosed":         bytes.Replace(good, []byte("```\n"), nil, 1),
		"BOM":              append([]byte{0xef, 0xbb, 0xbf}, good...),
		"CRLF":             bytes.ReplaceAll(good, []byte("\n"), []byte("\r\n")),
		"missing LF":       bytes.TrimSuffix(good, []byte("\n")),
		"missing block":    []byte("prose\n"),
		"duplicate block":  append(append([]byte(nil), good...), good...),
		"undeclared block": []byte("```text\nschema=tetra.other.v1\n```\n"),
		"absent tag":       bytes.Replace(good, []byte(tag), nil, 1),
		"nonadjacent tag":  bytes.Replace(good, []byte(tag), []byte("\n"+tag), 1),
		"wrong entry tag": bytes.Replace(good,
			[]byte(one.EntryIDSHA256), []byte(strings.Repeat("0", 64)), 1),
		"wrong digest tag": bytes.Replace(good,
			[]byte(fmt.Sprintf("%x", sha256.Sum256(goodPayload))),
			[]byte(strings.Repeat("0", 64)), 1),
		"extra duplicate tag": append(append([]byte(nil), good...), []byte(tag)...),
		"another entry tag": append(
			append([]byte(nil), good...),
			[]byte(abrRenderDigestTag(
				strings.Repeat("1", 64), strings.Repeat("2", 64),
			))...,
		),
		"legacy one-line tag": bytes.Replace(
			good,
			[]byte(tag),
			[]byte(fmt.Sprintf(
				"<!-- TETRA-AUTHORITY-DIGEST-V1 entry=%s sha256=%x -->\n",
				one.EntryIDSHA256, sha256.Sum256(goodPayload),
			)),
			1,
		),
		"mixed legacy and four-line tags": append(
			append([]byte(nil), good...),
			[]byte(fmt.Sprintf(
				"<!-- TETRA-AUTHORITY-DIGEST-V1 entry=%s sha256=%s -->\n",
				strings.Repeat("1", 64), strings.Repeat("2", 64),
			))...,
		),
		"missing entry line": bytes.Replace(
			good,
			[]byte(abrDigestTagEntryPrefix+one.EntryIDSHA256+"\n"),
			nil,
			1,
		),
		"reordered fields": bytes.Replace(
			good,
			[]byte(tag),
			[]byte(
				abrDigestTagOpener+
					abrDigestTagPayloadPrefix+
					fmt.Sprintf("%x", sha256.Sum256(goodPayload))+"\n"+
					abrDigestTagEntryPrefix+one.EntryIDSHA256+"\n"+
					abrDigestTagCloser,
			),
			1,
		),
		"indented opener": bytes.Replace(
			good,
			[]byte(abrDigestTagOpener),
			[]byte(" "+abrDigestTagOpener),
			1,
		),
		"trailing entry whitespace": bytes.Replace(
			good,
			[]byte(abrDigestTagEntryPrefix+one.EntryIDSHA256+"\n"),
			[]byte(abrDigestTagEntryPrefix+one.EntryIDSHA256+" \n"),
			1,
		),
	}
	for name, candidate := range badDocuments {
		t.Run(name, func(t *testing.T) {
			if _, err := abrScanDocument(
				"docs/a.md", candidate, []abrEntry{one}, true,
			); err == nil {
				t.Fatal("invalid fenced authority was accepted")
			}
		})
	}

	paths := []string{
		"/docs/a.md", "docs/../a.md", `docs\a.md`, "docs/e\u0301.md",
		"docs/a\x00.md", strings.Repeat("a", 257),
	}
	for _, candidate := range paths {
		if err := abrValidatePath(candidate); err == nil {
			t.Fatalf("invalid path accepted: %q", candidate)
		}
	}
}

func TestAuthorityBlockRegistryTombstoneAndFilesystemMutationCorpus(t *testing.T) {
	root := abrMustOpenRoot(t, releasefixture.Authority(t, repoRoot(t)))
	defer root.Close()
	raw := abrMustReadRegular(t, root, abrRegistryPath, 262144)
	schemaRaw := abrMustReadRegular(t, root, abrSchemaPath, 262144)
	registry, err := abrLoadRegistry(raw, schemaRaw)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range registry.Entries {
		if entry.Lifecycle != "HISTORICAL_PROHIBITED" {
			continue
		}
		t.Run(path.Base(entry.Path), func(t *testing.T) {
			docEntries := abrEntriesForPath(registry, entry.Path)
			docRaw := abrMustReadRegular(t, root, entry.Path, 8388608)
			injected := append([]byte("```text\n"), []byte(
				strings.Join(entry.SelectorLines, "\n")+"\n```\n",
			)...)
			injected = append(injected, docRaw...)
			if _, err := abrScanDocument(
				entry.Path, injected, docEntries, false,
			); err == nil {
				t.Fatal("path-scoped prohibited marker was accepted")
			}
		})
	}

	cacheRoot := filepath.Join(repoRoot(t), ".cache")
	if err := os.MkdirAll(cacheRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	temp, err := os.MkdirTemp(cacheRoot, "a-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(temp) })
	if err := os.MkdirAll(filepath.Join(temp, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(temp, "target.md")
	if err := os.WriteFile(target, []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(temp, "docs", "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/proc/self/fd/0", filepath.Join(temp, "docs", "magic.md")); err != nil {
		t.Fatal(err)
	}
	fifoPath := filepath.Join(temp, "docs", "fifo")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatal(err)
	}
	socketPath := filepath.Join(temp, "docs", "socket")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	// A historical fixture is outside the registry document closure and is not
	// scanned or restamped merely because it contains the rejected marker.
	historical := filepath.Join(temp, "historical-report.md")
	if err := os.WriteFile(historical, []byte(
		"```text\nschema=tetra.broker.p75-binding.v2\n```\n",
	), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(historical); err != nil {
		t.Fatal(err)
	}

	abrMustInstallFixturePublicationLock(t, temp)
	tempRoot := abrMustOpenRoot(t, temp)
	defer tempRoot.Close()
	if _, err := tempRoot.readRegular("docs/link.md", 1024); err == nil {
		t.Fatal("symlink traversal was accepted")
	}
	if _, err := tempRoot.readRegular("docs/magic.md", 1024); err == nil {
		t.Fatal("magic-link traversal was accepted")
	}
	abrAssertReadRejectsWithin(t, tempRoot, "docs/fifo", 1024)
	abrAssertReadRejectsWithin(t, tempRoot, "docs/socket", 1024)
	for name, mode := range map[string]uint32{
		"block device":     syscall.S_IFBLK | 0o600,
		"character device": syscall.S_IFCHR | 0o600,
		"directory":        syscall.S_IFDIR | 0o700,
		"fifo":             syscall.S_IFIFO | 0o600,
		"socket":           syscall.S_IFSOCK | 0o600,
	} {
		t.Run(name, func(t *testing.T) {
			if err := abrRequireBoundedRegular(
				&syscall.Stat_t{Mode: mode, Size: 1}, 1024,
			); err == nil {
				t.Fatal("synthetic special-file mode was accepted")
			}
		})
	}
	abrMustVerifyRoot(t, root)
	abrMustVerifyRoot(t, tempRoot)

	t.Run("cross-device proc mount", func(t *testing.T) {
		fd, err := syscall.Open(
			"/", syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_DIRECTORY|
				syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0,
		)
		if err != nil {
			t.Fatal(err)
		}
		defer syscall.Close(fd)
		var rootIdentity syscall.Stat_t
		if err := syscall.Fstat(fd, &rootIdentity); err != nil {
			t.Fatal(err)
		}
		var proc syscall.Stat_t
		if err := syscall.Stat("/proc/self/status", &proc); err != nil {
			t.Fatal(err)
		}
		if proc.Dev == rootIdentity.Dev {
			t.Fatal("cross-device fixture is not on a distinct device")
		}
		pathBytes := append([]byte("proc/self/status"), 0)
		how := abrOpenHow{
			Flags:   uint64(syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NONBLOCK),
			Resolve: abrOpenat2ResolvePolicy,
		}
		const sysOpenat2 = 437
		opened, _, errno := syscall.Syscall6(
			sysOpenat2, uintptr(fd), uintptr(unsafe.Pointer(&pathBytes[0])),
			uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0,
		)
		if errno == 0 {
			_ = syscall.Close(int(opened))
			t.Fatal("cross-device proc source was accepted")
		}
	})

	t.Run("captured root substitution", func(t *testing.T) {
		parent := t.TempDir()
		current := filepath.Join(parent, "current")
		if err := os.MkdirAll(filepath.Join(current, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(
			filepath.Join(current, "docs", "a.md"), []byte("original\n"), 0o644,
		); err != nil {
			t.Fatal(err)
		}
		abrMustInstallFixturePublicationLock(t, current)
		captured := abrMustOpenRoot(t, current)
		defer captured.Close()
		if err := os.Rename(current, filepath.Join(parent, "captured")); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(current, "docs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(
			filepath.Join(current, "docs", "a.md"), []byte("substituted\n"), 0o644,
		); err != nil {
			t.Fatal(err)
		}
		abrAssertReadRejectsWithin(t, captured, "docs/a.md", 1024)
	})
}

func TestAuthorityBlockRegistrySecurityJoinMutationCorpus(t *testing.T) {
	entry := abrEntry{
		EntryIDSHA256: abrEntryID(
			"docs/architecture/execution_kernel_v1.md",
			[]string{"schema=tetra.security.execution-kernel-binding.v3"},
		),
		Path: "docs/architecture/execution_kernel_v1.md",
		SelectorLines: []string{
			"schema=tetra.security.execution-kernel-binding.v3",
		},
		FenceInfo: "text", Lifecycle: "LIVE_REQUIRED",
		AuthorityClass: "SECURITY_DEPENDENCY_BINDING",
		Verification: abrVerification{
			Mode:          "ADJACENT_LABELED_SHA256_PLUS_SECURITY_BINDING_V3",
			BindingPolicy: "SECURITY_DEPENDENCY_BINDING_V3",
		},
	}
	rows := []string{
		entry.SelectorLines[0],
		"consumer=execution_kernel_v1",
		"broker_worker_stack_geometry_decision=P92-BROKER-WORKER-STACK-GEOMETRY-V1",
		"broker_worker_stack_geometry_digest=" + strings.Repeat("1", 64),
		"broker_arena_allocator_digest=" + strings.Repeat("2", 64),
		"seccomp_compiler_projection_sha256=" + strings.Repeat("3", 64),
		"trace_isolation_bundle_sha256=" + strings.Repeat("4", 64),
		"security_authority_graph_json_sha256=" + strings.Repeat("5", 64),
		"claim_scope=ARCHITECTURE_ONLY",
	}
	payload := []byte(strings.Join(rows, "\n") + "\n")
	expected := map[string]string{
		"security_authority_graph_json_sha256": strings.Repeat("5", 64),
	}
	if err := abrValidateBindingPayload(entry, payload, expected); err != nil {
		t.Fatalf("valid binding join rejected: %v", err)
	}
	for name, candidate := range map[string][]byte{
		"stale digest": bytes.Replace(payload,
			[]byte(strings.Repeat("5", 64)), []byte(strings.Repeat("6", 64)), 1),
		"missing row": bytes.Replace(payload,
			[]byte("trace_isolation_bundle_sha256="+strings.Repeat("4", 64)+"\n"),
			nil, 1),
		"extra row": append(append([]byte(nil), payload...), []byte("extra=value\n")...),
		"duplicate row": append(append([]byte(nil), payload...), []byte(
			"claim_scope=ARCHITECTURE_ONLY\n",
		)...),
	} {
		t.Run(name, func(t *testing.T) {
			if err := abrValidateBindingPayload(entry, candidate, expected); err == nil {
				t.Fatal("invalid binding join was accepted")
			}
		})
	}

	projectionEntry := abrEntry{
		Path: "docs/a.md",
		Verification: abrVerification{
			GraphNodeID: "NODE", EnvelopeMarker: "NODE_V1",
		},
	}
	projection := []byte("schema=tetra.security.a.v1\nvalue=1\n")
	projectionDigest := abrSHA256(projection)
	node := abrGraphNode{
		ID: "NODE", Path: "docs/a.md", Marker: "NODE_V1",
		ProjectionBytes: int64(len(projection)), ProjectionSHA256: projectionDigest,
	}
	if err := abrValidateGraphProjection(
		node, projectionEntry, projection, projectionDigest,
	); err != nil {
		t.Fatalf("valid graph projection join rejected: %v", err)
	}
	for name, mutate := range map[string]func(*abrGraphNode){
		"path":     func(value *abrGraphNode) { value.Path = "docs/b.md" },
		"node":     func(value *abrGraphNode) { value.ID = "OTHER" },
		"envelope": func(value *abrGraphNode) { value.Marker = "OTHER_V1" },
		"bytes":    func(value *abrGraphNode) { value.ProjectionBytes++ },
		"digest": func(value *abrGraphNode) {
			value.ProjectionSHA256 = strings.Repeat("0", 64)
		},
	} {
		t.Run("graph "+name, func(t *testing.T) {
			candidate := node
			mutate(&candidate)
			if err := abrValidateGraphProjection(
				candidate, projectionEntry, projection, projectionDigest,
			); err == nil {
				t.Fatal("invalid graph projection join was accepted")
			}
		})
	}

	manifest := make([]abrManifestRow, abrExpectedLiveEntryCount)
	for index := range manifest {
		manifest[index] = abrManifestRow{
			EntryID: abrSHA256([]byte(fmt.Sprintf("entry:%d", index))),
			Digest:  abrSHA256([]byte(fmt.Sprintf("payload:%d", index))),
		}
	}
	manifestRaw, manifestDigest, err := abrSerializeManifest(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifestRaw) != abrExpectedManifestBytes || manifestDigest !=
		"c3297726fb7630fdfaa083f3445d260576e5d923011ddbefb3707f2c08131228" {
		t.Fatalf("manifest protocol vector changed: %d %s", len(manifestRaw), manifestDigest)
	}
	if _, _, err := abrSerializeManifest(
		manifest[:abrExpectedLiveEntryCount-1],
	); err == nil {
		t.Fatal("short manifest was accepted")
	}
	duplicate := append([]abrManifestRow(nil), manifest...)
	duplicate[1].EntryID = duplicate[0].EntryID
	if _, _, err := abrSerializeManifest(duplicate); err == nil {
		t.Fatal("duplicate manifest entry was accepted")
	}
	invalid := append([]abrManifestRow(nil), manifest...)
	invalid[0].Digest = strings.Repeat("g", 64)
	if _, _, err := abrSerializeManifest(invalid); err == nil {
		t.Fatal("non-hex manifest digest was accepted")
	}
}

func TestAuthorityBlockRegistryLimitsGenerationAndParityCorpus(t *testing.T) {
	limits := []int64{64, 256, 64, 64, 256, 4, 160, 128,
		1048576, 8388608, 67108864, 262144, 262144}
	for _, limit := range limits {
		for _, value := range []int64{limit - 1, limit, limit + 1} {
			err := abrCheckBound("fixture", value, limit)
			if (value <= limit) != (err == nil) {
				t.Fatalf("bound %d value %d verdict mismatch", limit, value)
			}
		}
	}

	root := abrMustOpenRoot(t, releasefixture.Authority(t, repoRoot(t)))
	defer root.Close()
	raw := abrMustReadRegular(t, root, abrRegistryPath, 262144)
	schemaRaw := abrMustReadRegular(t, root, abrSchemaPath, 262144)
	current, err := abrLoadRegistry(raw, schemaRaw)
	if err != nil {
		t.Fatal(err)
	}
	next := abrCloneRegistry(t, current)
	currentGeneration, err := strconv.ParseUint(
		current.RegistryGeneration, 10, 64,
	)
	if err != nil {
		t.Fatal(err)
	}
	next.RegistryGeneration = strconv.FormatUint(currentGeneration+1, 10)
	next.Predecessor = abrPredecessor{
		ArchivePath: fmt.Sprintf(
			"docs/contracts/release/archive/"+
				"v1-authority-block-registry.v1.generation-%d.jcs",
			currentGeneration,
		),
		State: "CHAINED", RawSHA256: abrSHA256(raw),
	}
	next.RendererDigestBindings[0].EntryIDSHA256 =
		next.RendererDigestBindings[1].EntryIDSHA256
	nextRaw := abrMustCanonicalRegistry(t, next)
	if err := abrValidateTransition(raw, current, nextRaw, next); err != nil {
		t.Fatalf("valid generation transition rejected: %v", err)
	}

	rollback := abrCloneRegistry(t, next)
	rollback.RegistryGeneration = current.RegistryGeneration
	if err := abrValidateTransition(nextRaw, next,
		abrMustCanonicalRegistry(t, rollback), rollback); err == nil {
		t.Fatal("generation rollback was accepted")
	}
	badPredecessor := abrCloneRegistry(t, next)
	badPredecessor.Predecessor.RawSHA256 = strings.Repeat("0", 64)
	if err := abrValidateTransition(raw, current,
		abrMustCanonicalRegistry(t, badPredecessor), badPredecessor); err == nil {
		t.Fatal("predecessor substitution was accepted")
	}
	sameGeneration := abrCloneRegistry(t, current)
	sameGeneration.Entries[0].Verification.Mode = "MUST_BE_ABSENT_V1"
	if err := abrValidateTransition(raw, current,
		abrMustCanonicalRegistry(t, sameGeneration), sameGeneration); err == nil {
		t.Fatal("policy change without generation increment was accepted")
	}

	manifest := []abrManifestRow{{EntryID: strings.Repeat("1", 64), Digest: strings.Repeat("2", 64)}}
	divergent := []abrManifestRow{{EntryID: strings.Repeat("1", 64), Digest: strings.Repeat("3", 64)}}
	if abrManifestEqual(manifest, divergent) {
		t.Fatal("divergent consumer manifests were accepted")
	}
	abrMustVerifyRoot(t, root)
}

func abrLoadRegistry(raw, schemaRaw []byte) (abrRegistry, error) {
	if err := abrValidateSchema(schemaRaw); err != nil {
		return abrRegistry{}, err
	}
	digest := sha256.Sum256(schemaRaw)
	registry, err := abrDecodeRegistry(raw)
	if err != nil {
		return abrRegistry{}, err
	}
	if registry.SchemaBinding.Path != abrSchemaPath ||
		registry.SchemaBinding.RawSHA256 != hex.EncodeToString(digest[:]) {
		return abrRegistry{}, errors.New("ABR_SCHEMA: schema binding mismatch")
	}
	if err := abrValidateRegistrySemantics(registry); err != nil {
		return abrRegistry{}, err
	}
	return registry, nil
}

func abrDecodeRegistry(raw []byte) (abrRegistry, error) {
	value, object, err := abrDecodeJCS(raw, 262144)
	if err != nil {
		return abrRegistry{}, err
	}
	if err := abrExactKeys(object, []string{
		"document_count", "documents", "entries",
		"historical_prohibited_entry_count", "limits", "live_entry_count",
		"normalization", "predecessor", "registry_generation",
		"registry_version", "renderer_digest_binding_count",
		"renderer_digest_bindings", "schema", "schema_binding",
	}); err != nil {
		return abrRegistry{}, fmt.Errorf("ABR_SCHEMA: top-level fields: %w", err)
	}
	if err := abrValidateGenericRegistryShape(object); err != nil {
		return abrRegistry{}, err
	}
	canonical, err := abrCanonicalize(value)
	if err != nil || !bytes.Equal(canonical, raw) {
		return abrRegistry{}, errors.New("ABR_NON_JCS: registry bytes")
	}
	var registry abrRegistry
	if err := json.Unmarshal(raw, &registry); err != nil {
		return abrRegistry{}, fmt.Errorf("ABR_SCHEMA: decode registry: %w", err)
	}
	return registry, nil
}

func abrValidateSchema(raw []byte) error {
	value, object, err := abrDecodeJCS(raw, 262144)
	if err != nil {
		return fmt.Errorf("ABR_SCHEMA: %w", err)
	}
	canonical, err := abrCanonicalize(value)
	if err != nil || !bytes.Equal(canonical, raw) {
		return errors.New("ABR_SCHEMA: schema is not exact JCS")
	}
	if object["$schema"] != "https://json-schema.org/draft/2020-12/schema" ||
		object["$id"] != "https://tetra-language.dev/contracts/release/"+
			"v1-authority-block-registry.v1.schema.json" ||
		object["type"] != "object" || object["additionalProperties"] != false {
		return errors.New("ABR_SCHEMA: schema identity or closure")
	}
	properties, ok := object["properties"].(map[string]any)
	if !ok {
		return errors.New("ABR_SCHEMA: properties absent")
	}
	for _, key := range []string{
		"documents", "entries", "renderer_digest_bindings", "normalization",
		"limits", "predecessor", "schema_binding",
	} {
		if _, ok := properties[key]; !ok {
			return fmt.Errorf("ABR_SCHEMA: property %s absent", key)
		}
	}
	if err := abrCheckSchemaClosure(object, "$"); err != nil {
		return err
	}
	return nil
}

func abrValidateGenericRegistryShape(root map[string]any) error {
	predecessor, err := abrRequireObject(root["predecessor"], "predecessor")
	if err != nil {
		return err
	}
	state, ok := predecessor["state"].(string)
	if !ok {
		return errors.New("ABR_SCHEMA: predecessor state type")
	}
	predecessorKeys := []string{"state"}
	if state == "CHAINED" {
		predecessorKeys = append(
			predecessorKeys, "archive_path", "raw_sha256",
		)
	}
	if err := abrExactKeys(predecessor, predecessorKeys); err != nil {
		return fmt.Errorf("ABR_SCHEMA: predecessor fields: %w", err)
	}

	schemaBinding, err := abrRequireObject(root["schema_binding"], "schema_binding")
	if err != nil {
		return err
	}
	if err := abrExactKeys(schemaBinding, []string{"path", "raw_sha256"}); err != nil {
		return fmt.Errorf("ABR_SCHEMA: schema binding fields: %w", err)
	}
	normalization, err := abrRequireObject(root["normalization"], "normalization")
	if err != nil {
		return err
	}
	normalizationKeys := make([]string, 0, len(abrExpectedNormalization()))
	for key := range abrExpectedNormalization() {
		normalizationKeys = append(normalizationKeys, key)
	}
	if err := abrExactKeys(normalization, normalizationKeys); err != nil {
		return fmt.Errorf("ABR_SCHEMA: normalization fields: %w", err)
	}
	limits, err := abrRequireObject(root["limits"], "limits")
	if err != nil {
		return err
	}
	limitKeys := make([]string, 0, len(abrExpectedLimits()))
	for key := range abrExpectedLimits() {
		limitKeys = append(limitKeys, key)
	}
	if err := abrExactKeys(limits, limitKeys); err != nil {
		return fmt.Errorf("ABR_SCHEMA: limit fields: %w", err)
	}

	documents, err := abrRequireArray(root["documents"], "documents")
	if err != nil {
		return err
	}
	for index, rawDocument := range documents {
		document, err := abrRequireObject(
			rawDocument, fmt.Sprintf("documents[%d]", index),
		)
		if err != nil {
			return err
		}
		if err := abrExactKeys(document, []string{
			"historical_prohibited_entry_count", "live_entry_count", "path",
			"scan_policy",
		}); err != nil {
			return fmt.Errorf("ABR_SCHEMA: document %d fields: %w", index, err)
		}
	}

	entries, err := abrRequireArray(root["entries"], "entries")
	if err != nil {
		return err
	}
	for index, rawEntry := range entries {
		entry, err := abrRequireObject(rawEntry, fmt.Sprintf("entries[%d]", index))
		if err != nil {
			return err
		}
		if err := abrExactKeys(entry, []string{
			"authority_class", "entry_id_sha256", "fence_info", "lifecycle",
			"path", "selector_lines", "verification",
		}); err != nil {
			return fmt.Errorf("ABR_SCHEMA: entry %d fields: %w", index, err)
		}
		selectorLines, err := abrRequireArray(
			entry["selector_lines"], fmt.Sprintf("entries[%d].selector_lines", index),
		)
		if err != nil {
			return err
		}
		for lineIndex, line := range selectorLines {
			if _, ok := line.(string); !ok {
				return fmt.Errorf(
					"ABR_SCHEMA: entry %d selector line %d type", index, lineIndex,
				)
			}
		}
		verification, err := abrRequireObject(
			entry["verification"], fmt.Sprintf("entries[%d].verification", index),
		)
		if err != nil {
			return err
		}
		mode, ok := verification["mode"].(string)
		if !ok {
			return fmt.Errorf("ABR_SCHEMA: entry %d verification mode type", index)
		}
		var keys []string
		switch mode {
		case "ADJACENT_LABELED_SHA256_V1":
			keys = []string{"mode"}
		case "ADJACENT_LABELED_SHA256_PLUS_SECURITY_GRAPH_V1":
			keys = []string{
				"envelope_marker", "graph_node_id", "graph_path", "mode",
			}
		case "ADJACENT_LABELED_SHA256_PLUS_SECURITY_BINDING_V3":
			keys = []string{"binding_policy", "mode"}
		case "MUST_BE_ABSENT_V1":
			keys = []string{
				"mode", "rejection_evidence_path", "replacement_entry_id_sha256",
			}
		default:
			return fmt.Errorf("ABR_SCHEMA: entry %d verification mode", index)
		}
		if err := abrExactKeys(verification, keys); err != nil {
			return fmt.Errorf(
				"ABR_SCHEMA: entry %d verification fields: %w", index, err,
			)
		}
	}

	rendererBindings, err := abrRequireArray(
		root["renderer_digest_bindings"], "renderer_digest_bindings",
	)
	if err != nil {
		return err
	}
	for index, rawBinding := range rendererBindings {
		binding, err := abrRequireObject(
			rawBinding, fmt.Sprintf("renderer_digest_bindings[%d]", index),
		)
		if err != nil {
			return err
		}
		if err := abrExactKeys(binding, []string{"entry_id_sha256", "token"}); err != nil {
			return fmt.Errorf("ABR_SCHEMA: renderer binding %d fields: %w", index, err)
		}
	}
	return nil
}

func abrRequireObject(value any, label string) (map[string]any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("ABR_SCHEMA: %s must be object", label)
	}
	return object, nil
}

func abrRequireArray(value any, label string) ([]any, error) {
	array, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("ABR_SCHEMA: %s must be array", label)
	}
	return array, nil
}

func abrCheckSchemaClosure(value any, location string) error {
	switch typed := value.(type) {
	case map[string]any:
		if typed["type"] == "object" && typed["additionalProperties"] != false {
			return fmt.Errorf("ABR_SCHEMA: open object at %s", location)
		}
		if typed["type"] == "array" {
			if _, ok := typed["minItems"]; !ok {
				return fmt.Errorf("ABR_SCHEMA: unbounded array minimum at %s", location)
			}
			if _, ok := typed["maxItems"]; !ok {
				return fmt.Errorf("ABR_SCHEMA: unbounded array maximum at %s", location)
			}
		}
		for key, child := range typed {
			if err := abrCheckSchemaClosure(child, location+"/"+key); err != nil {
				return err
			}
		}
	case []any:
		for index, child := range typed {
			if err := abrCheckSchemaClosure(
				child, fmt.Sprintf("%s/%d", location, index),
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func abrValidateRegistrySemantics(registry abrRegistry) error {
	if registry.Schema != "tetra.v1.authority-block-registry.v1" ||
		registry.RegistryVersion != 1 {
		return errors.New("ABR_SCHEMA: registry identity")
	}
	generation, err := strconv.ParseUint(registry.RegistryGeneration, 10, 64)
	if err != nil || generation == 0 ||
		strconv.FormatUint(generation, 10) != registry.RegistryGeneration {
		return errors.New("ABR_GENERATION: noncanonical generation")
	}
	if generation == 1 {
		if registry.Predecessor.State != "GENESIS" ||
			registry.Predecessor.RawSHA256 != "" ||
			registry.Predecessor.ArchivePath != "" {
			return errors.New("ABR_GENERATION: invalid genesis")
		}
	} else if registry.Predecessor.State != "CHAINED" ||
		!abrHex64.MatchString(registry.Predecessor.RawSHA256) ||
		registry.Predecessor.ArchivePath != fmt.Sprintf(
			"docs/contracts/release/archive/"+
				"v1-authority-block-registry.v1.generation-%d.jcs",
			generation-1,
		) {
		return errors.New("ABR_GENERATION: invalid predecessor")
	}
	if registry.SchemaBinding.Path != abrSchemaPath ||
		!abrHex64.MatchString(registry.SchemaBinding.RawSHA256) {
		return errors.New("ABR_SCHEMA: invalid schema binding")
	}
	if !abrStringMapEqual(registry.Normalization, abrExpectedNormalization()) {
		return errors.New("ABR_SCHEMA: normalization profile mismatch")
	}
	if !abrIntMapEqual(registry.Limits, abrExpectedLimits()) {
		return errors.New("ABR_LIMIT: limit profile mismatch")
	}
	if len(registry.Documents) != abrExpectedDocumentCount ||
		registry.DocumentCount != abrExpectedDocumentCount ||
		len(registry.Entries) != abrExpectedEntryCount ||
		registry.LiveEntryCount != abrExpectedLiveEntryCount ||
		registry.HistoricalProhibitedEntryCount != abrExpectedTombstoneCount ||
		len(registry.RendererDigestBindings) !=
			abrExpectedRendererBindingCount ||
		registry.RendererDigestBindingCount !=
			abrExpectedRendererBindingCount {
		return errors.New("ABR_COUNT: generation-4 27/101/4/33 contract")
	}

	documentByPath := make(map[string]abrDocument, len(registry.Documents))
	lastPath := ""
	for index, document := range registry.Documents {
		if err := abrValidatePath(document.Path); err != nil {
			return fmt.Errorf("ABR_PATH: document %d: %w", index, err)
		}
		if document.ScanPolicy != "CLOSED_WORLD_AUTHORITY_FENCES_V1" {
			return errors.New("ABR_SCHEMA: document scan policy")
		}
		if index > 0 && !(lastPath < document.Path) {
			return errors.New("ABR_ORDER: document path order")
		}
		if _, exists := documentByPath[document.Path]; exists {
			return errors.New("ABR_ORDER: duplicate document path")
		}
		documentByPath[document.Path] = document
		lastPath = document.Path
	}

	entryByID := make(map[string]abrEntry, len(registry.Entries))
	entryKeySet := make(map[string]struct{}, len(registry.Entries))
	classCount := make(map[string]int)
	liveByPath := make(map[string]int64)
	historicalByPath := make(map[string]int64)
	previousOrder := ""
	for index, entry := range registry.Entries {
		if _, exists := documentByPath[entry.Path]; !exists {
			return fmt.Errorf("ABR_PATH: entry %d has an unlisted path", index)
		}
		if err := abrValidateSelector(entry.SelectorLines); err != nil {
			return fmt.Errorf("ABR_SCHEMA: entry %d selector: %w", index, err)
		}
		if entry.FenceInfo != "text" {
			return errors.New("ABR_FENCE: fence info must be text")
		}
		wantID := abrEntryID(entry.Path, entry.SelectorLines)
		if entry.EntryIDSHA256 != wantID {
			return errors.New("ABR_ENTRY_ID: derived ID mismatch")
		}
		if _, exists := entryByID[entry.EntryIDSHA256]; exists {
			return errors.New("ABR_ENTRY_ID: duplicate ID")
		}
		key := entry.Path + "\x00" + strings.Join(entry.SelectorLines, "\n")
		if _, exists := entryKeySet[key]; exists {
			return errors.New("ABR_AMBIGUOUS: duplicate path/selector")
		}
		order := entry.Path + "\x00" + strings.Join(entry.SelectorLines, "\n") +
			"\n\x00" + entry.Lifecycle
		if index > 0 && !(previousOrder < order) {
			return errors.New("ABR_ORDER: entry order")
		}
		if err := abrValidateEntryPolicy(entry); err != nil {
			return err
		}
		entryByID[entry.EntryIDSHA256] = entry
		entryKeySet[key] = struct{}{}
		classCount[entry.AuthorityClass]++
		if entry.Lifecycle == "LIVE_REQUIRED" {
			liveByPath[entry.Path]++
		} else {
			historicalByPath[entry.Path]++
		}
		previousOrder = order
	}
	if classCount["CANONICAL_PREIMAGE"] != 88 ||
		classCount["SECURITY_GRAPH_PROJECTION"] != 10 ||
		classCount["SECURITY_DEPENDENCY_BINDING"] != 3 ||
		classCount["HISTORICAL_REJECTION"] != 4 {
		return errors.New("ABR_COUNT: class cardinalities")
	}
	for path, document := range documentByPath {
		if document.LiveEntryCount != liveByPath[path] ||
			document.HistoricalProhibitedEntryCount != historicalByPath[path] {
			return errors.New("ABR_COUNT: per-document counts")
		}
	}
	for _, entry := range registry.Entries {
		if entry.Lifecycle != "HISTORICAL_PROHIBITED" {
			continue
		}
		replacement, ok := entryByID[entry.Verification.ReplacementEntryIDSHA256]
		if !ok || replacement.Path != entry.Path ||
			replacement.Lifecycle != "LIVE_REQUIRED" ||
			(replacement.AuthorityClass != "SECURITY_DEPENDENCY_BINDING" &&
				replacement.AuthorityClass != "SECURITY_GRAPH_PROJECTION") {
			return errors.New("ABR_GENERATION: tombstone replacement")
		}
	}
	if err := abrValidateRendererBindings(registry, entryByID); err != nil {
		return err
	}
	return nil
}

func abrValidateEntryPolicy(entry abrEntry) error {
	switch entry.AuthorityClass {
	case "CANONICAL_PREIMAGE":
		if entry.Lifecycle != "LIVE_REQUIRED" ||
			entry.Verification.Mode != "ADJACENT_LABELED_SHA256_V1" ||
			!abrVerificationHasOnly(entry.Verification, "mode") {
			return errors.New("ABR_SCHEMA: canonical verification union")
		}
	case "SECURITY_GRAPH_PROJECTION":
		if entry.Lifecycle != "LIVE_REQUIRED" ||
			entry.Verification.Mode !=
				"ADJACENT_LABELED_SHA256_PLUS_SECURITY_GRAPH_V1" ||
			entry.Verification.GraphPath != abrGraphPath ||
			!regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,127}$`).MatchString(
				entry.Verification.GraphNodeID,
			) || !regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,127}$`).MatchString(
			entry.Verification.EnvelopeMarker,
		) || !abrVerificationHasOnly(
			entry.Verification, "mode", "graph_path", "graph_node_id",
			"envelope_marker",
		) {
			return errors.New("ABR_SECURITY_GRAPH: graph verification union")
		}
	case "SECURITY_DEPENDENCY_BINDING":
		if entry.Lifecycle != "LIVE_REQUIRED" ||
			entry.Verification.Mode !=
				"ADJACENT_LABELED_SHA256_PLUS_SECURITY_BINDING_V3" ||
			entry.Verification.BindingPolicy !=
				"SECURITY_DEPENDENCY_BINDING_V3" ||
			!abrVerificationHasOnly(entry.Verification, "mode", "binding_policy") {
			return errors.New("ABR_SECURITY_BINDING: binding verification union")
		}
	case "HISTORICAL_REJECTION":
		if entry.Lifecycle != "HISTORICAL_PROHIBITED" ||
			entry.Verification.Mode != "MUST_BE_ABSENT_V1" ||
			!abrHex64.MatchString(
				entry.Verification.ReplacementEntryIDSHA256,
			) || entry.Verification.RejectionEvidencePath != abrRejectionPath ||
			!abrVerificationHasOnly(
				entry.Verification, "mode", "replacement_entry_id_sha256",
				"rejection_evidence_path",
			) {
			return errors.New("ABR_PROHIBITED: tombstone verification union")
		}
	default:
		return errors.New("ABR_SCHEMA: unregistered authority class")
	}
	return nil
}

func abrVerificationHasOnly(value abrVerification, names ...string) bool {
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	fields := map[string]string{
		"mode":                        value.Mode,
		"graph_path":                  value.GraphPath,
		"graph_node_id":               value.GraphNodeID,
		"envelope_marker":             value.EnvelopeMarker,
		"binding_policy":              value.BindingPolicy,
		"replacement_entry_id_sha256": value.ReplacementEntryIDSHA256,
		"rejection_evidence_path":     value.RejectionEvidencePath,
	}
	for name, field := range fields {
		if allowed[name] != (field != "") {
			return false
		}
	}
	return true
}

func abrValidateRendererBindings(
	registry abrRegistry, entryByID map[string]abrEntry,
) error {
	expected := abrExpectedRendererTokens()
	seen := make(map[string]struct{}, len(expected))
	previous := ""
	for index, binding := range registry.RendererDigestBindings {
		if !abrToken.MatchString(binding.Token) ||
			(index > 0 && !(previous < binding.Token)) {
			return errors.New("ABR_RENDER_TOKEN: token grammar or order")
		}
		if _, ok := expected[binding.Token]; !ok {
			return errors.New("ABR_RENDER_TOKEN: unregistered token")
		}
		if _, duplicate := seen[binding.Token]; duplicate {
			return errors.New("ABR_RENDER_TOKEN: duplicate token")
		}
		target, ok := entryByID[binding.EntryIDSHA256]
		if !ok || target.Lifecycle != "LIVE_REQUIRED" ||
			target.AuthorityClass != "CANONICAL_PREIMAGE" {
			return errors.New("ABR_RENDER_TOKEN: invalid target")
		}
		seen[binding.Token] = struct{}{}
		previous = binding.Token
	}
	if len(seen) != len(expected) {
		return errors.New("ABR_RENDER_TOKEN: token set mismatch")
	}
	return nil
}

func abrScanRepository(
	root *abrRoot, registry abrRegistry, requireTags bool,
) ([]abrManifestRow, error) {
	if err := root.verify(); err != nil {
		return nil, err
	}
	if registry.RegistryGeneration != "1" {
		archiveRaw, err := root.readRegular(
			registry.Predecessor.ArchivePath,
			262144,
		)
		if err != nil {
			return nil, err
		}
		if registry.Predecessor.ArchivePath != abrGenerationThreeArchivePath ||
			len(archiveRaw) != 49211 ||
			abrSHA256(archiveRaw) != registry.Predecessor.RawSHA256 {
			return nil, errors.New("ABR_GENERATION: predecessor archive")
		}
	}
	graphRaw, err := root.readRegular(abrGraphPath, 262144)
	if err != nil {
		return nil, err
	}
	graphValue, _, err := abrDecodeStrict(graphRaw, 262144)
	if err != nil {
		return nil, fmt.Errorf("ABR_SECURITY_GRAPH: %w", err)
	}
	graphCanonical, err := json.Marshal(graphValue)
	if err != nil {
		return nil, err
	}
	var graph abrGraph
	if err := json.Unmarshal(graphCanonical, &graph); err != nil {
		return nil, fmt.Errorf("ABR_SECURITY_GRAPH: %w", err)
	}
	graphNodes := make(map[string]abrGraphNode, len(graph.Nodes))
	for _, node := range graph.Nodes {
		if _, duplicate := graphNodes[node.ID]; duplicate {
			return nil, errors.New("ABR_SECURITY_GRAPH: duplicate node ID")
		}
		graphNodes[node.ID] = node
	}

	total := int64(0)
	manifestByID := make(map[string]string, abrExpectedLiveEntryCount)
	rawByPath := make(map[string][]byte, len(registry.Documents))
	for _, document := range registry.Documents {
		raw, err := root.readRegular(document.Path, 8388608)
		if err != nil {
			return nil, err
		}
		total += int64(len(raw))
		if total > 67108864 {
			return nil, errors.New("ABR_LIMIT: total document bytes")
		}
		rawByPath[document.Path] = raw
		entries := abrEntriesForPath(registry, document.Path)
		rows, err := abrScanDocument(document.Path, raw, entries, requireTags)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if _, duplicate := manifestByID[row.EntryID]; duplicate {
				return nil, errors.New("ABR_DUPLICATE: manifest entry")
			}
			manifestByID[row.EntryID] = row.Digest
		}
		for _, entry := range entries {
			if entry.AuthorityClass != "SECURITY_GRAPH_PROJECTION" {
				continue
			}
			node, ok := graphNodes[entry.Verification.GraphNodeID]
			if !ok {
				return nil, errors.New("ABR_SECURITY_GRAPH: node identity")
			}
			digest, ok := manifestByID[entry.EntryIDSHA256]
			if !ok {
				return nil, errors.New("ABR_SECURITY_GRAPH: payload digest")
			}
			payload, err := abrFindPayload(raw, entry.SelectorLines)
			if err != nil {
				return nil, err
			}
			if err := abrValidateGraphProjection(
				node, entry, payload, digest,
			); err != nil {
				return nil, err
			}
			if err := abrCheckEnvelope(raw, entry, payload, requireTags); err != nil {
				return nil, err
			}
		}
	}
	workerGeometryRaw, err := root.readRegular(
		"docs/architecture/broker_worker_stack_geometry_v1.md", 8388608,
	)
	if err != nil {
		return nil, err
	}
	workerGeometryPayload, err := abrFindPayload(
		workerGeometryRaw, []string{"schema=tetra.broker.worker-stack-geometry.v1"},
	)
	if err != nil {
		return nil, err
	}
	credentialEntry, ok := abrFindRegistryEntry(
		registry,
		"docs/architecture/trust_bootstrap_v1.md",
		[]string{"schema=tetra.actor.node-tls-credential-profile.v1"},
	)
	if !ok {
		return nil, errors.New("ABR_SECURITY_BINDING: credential authority absent")
	}
	credentialDigest, ok := manifestByID[credentialEntry.EntryIDSHA256]
	if !ok {
		return nil, errors.New("ABR_SECURITY_BINDING: credential digest absent")
	}
	joinInputs := abrBindingJoinInputs{
		GraphRawSHA256:          abrSHA256(graphRaw),
		WorkerGeometrySHA256:    abrSHA256(workerGeometryPayload),
		CredentialProfileSHA256: credentialDigest,
		GraphNodes:              graphNodes,
	}
	for _, entry := range registry.Entries {
		if entry.AuthorityClass != "SECURITY_DEPENDENCY_BINDING" {
			continue
		}
		payload, err := abrFindPayload(rawByPath[entry.Path], entry.SelectorLines)
		if err != nil {
			return nil, err
		}
		expected, err := abrExpectedBindingJoin(entry, joinInputs)
		if err != nil {
			return nil, err
		}
		if err := abrValidateBindingPayload(entry, payload, expected); err != nil {
			return nil, err
		}
	}

	ordered := make([]abrManifestRow, 0, abrExpectedLiveEntryCount)
	for _, entry := range registry.Entries {
		if entry.Lifecycle != "LIVE_REQUIRED" {
			continue
		}
		digest, ok := manifestByID[entry.EntryIDSHA256]
		if !ok {
			return nil, errors.New("ABR_MISSING: manifest row")
		}
		ordered = append(ordered, abrManifestRow{
			EntryID: entry.EntryIDSHA256, Digest: digest,
		})
	}
	if err := root.verify(); err != nil {
		return nil, err
	}
	return ordered, nil
}

type abrBindingJoinInputs struct {
	GraphRawSHA256          string
	WorkerGeometrySHA256    string
	CredentialProfileSHA256 string
	GraphNodes              map[string]abrGraphNode
}

func abrExpectedBindingJoin(
	entry abrEntry, inputs abrBindingJoinInputs,
) (map[string]string, error) {
	graphDigest := func(id string) (string, error) {
		node, ok := inputs.GraphNodes[id]
		if !ok || !abrHex64.MatchString(node.ProjectionSHA256) {
			return "", fmt.Errorf("ABR_SECURITY_BINDING: graph node %s absent", id)
		}
		return node.ProjectionSHA256, nil
	}
	arena, err := graphDigest("BROKER_ALLOCATOR")
	if err != nil {
		return nil, err
	}
	seccomp, err := graphDigest("SECCOMP_COMPILER")
	if err != nil {
		return nil, err
	}
	base := map[string]string{
		"broker_worker_stack_geometry_decision": "P92-BROKER-WORKER-STACK-GEOMETRY-V1",
		"broker_worker_stack_geometry_digest":   inputs.WorkerGeometrySHA256,
		"broker_arena_allocator_digest":         arena,
		"seccomp_compiler_projection_sha256":    seccomp,
		"claim_scope":                           "ARCHITECTURE_ONLY",
	}
	switch entry.SelectorLines[0] {
	case "schema=tetra.security.actor-distribution-binding.v3":
		kernel, err := graphDigest("KERNEL_MEMRT_COMBINED")
		if err != nil {
			return nil, err
		}
		security, err := graphDigest("SECURITY_PRIVACY")
		if err != nil {
			return nil, err
		}
		trust, err := graphDigest("ACTOR_CREDENTIAL_RUNTIME")
		if err != nil {
			return nil, err
		}
		base["consumer"] = "actor_distribution_v1"
		base["kernel_memrt_combined_projection_sha256"] = kernel
		base["security_privacy_projection_sha256"] = security
		base["actor_credential_runtime_projection_sha256"] = trust
		base["credential_profile_sha256"] = inputs.CredentialProfileSHA256
		base["architecture_graph"] = abrGraphPath
	case "schema=tetra.security.execution-kernel-binding.v3":
		trace, err := graphDigest("TRACE_ISOLATION_BUNDLE")
		if err != nil {
			return nil, err
		}
		base["consumer"] = "execution_kernel_v1"
		base["trace_isolation_bundle_sha256"] = trace
		base["security_authority_graph_json_sha256"] = inputs.GraphRawSHA256
	case "schema=tetra.security.trust-bootstrap-binding.v3":
		security, err := graphDigest("SECURITY_PRIVACY")
		if err != nil {
			return nil, err
		}
		trace, err := graphDigest("TRACE_ISOLATION_BUNDLE")
		if err != nil {
			return nil, err
		}
		base["consumer"] = "trust_bootstrap_v1"
		base["security_privacy_projection_sha256"] = security
		base["trace_isolation_bundle_sha256"] = trace
		base["credential_profile_sha256"] = inputs.CredentialProfileSHA256
		base["architecture_graph"] = abrGraphPath
	default:
		return nil, errors.New("ABR_SECURITY_BINDING: unregistered selector")
	}
	return base, nil
}

func abrValidateGraphProjection(
	node abrGraphNode, entry abrEntry, payload []byte, digest string,
) error {
	if node.ID != entry.Verification.GraphNodeID || node.Path != entry.Path ||
		node.Marker != entry.Verification.EnvelopeMarker {
		return fmt.Errorf(
			"ABR_SECURITY_GRAPH: node identity node=%s path=%s entry=%s",
			node.ID, node.Path, entry.EntryIDSHA256,
		)
	}
	if node.ProjectionBytes != int64(len(payload)) {
		return fmt.Errorf(
			"ABR_SECURITY_GRAPH: payload byte count node=%s path=%s got=%d want=%d",
			node.ID, node.Path, len(payload), node.ProjectionBytes,
		)
	}
	if node.ProjectionSHA256 != digest || abrSHA256(payload) != digest {
		return fmt.Errorf(
			"ABR_SECURITY_GRAPH: payload digest node=%s path=%s got=%s want=%s",
			node.ID, node.Path, digest, node.ProjectionSHA256,
		)
	}
	return nil
}

func abrScanDocument(
	pathLabel string, raw []byte, entries []abrEntry, requireTags bool,
) ([]abrManifestRow, error) {
	if len(raw) > 8388608 {
		return nil, errors.New("ABR_LIMIT: document bytes")
	}
	if !utf8.Valid(raw) || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.Contains(raw, []byte{'\r'}) || !bytes.HasSuffix(raw, []byte{'\n'}) {
		return nil, errors.New("ABR_FENCE: document encoding")
	}
	blocks, err := abrParseFences(raw)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(entries))
	rows := make([]abrManifestRow, 0, len(entries))
	for _, block := range blocks {
		firstLine := string(bytes.SplitN(block.payload, []byte{'\n'}, 2)[0])
		if !abrAuthorityFirstLine.MatchString(firstLine) {
			continue
		}
		matches := make([]abrEntry, 0, 1)
		for _, entry := range entries {
			selector := []byte(strings.Join(entry.SelectorLines, "\n") + "\n")
			if bytes.HasPrefix(block.payload, selector) {
				matches = append(matches, entry)
			}
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("ABR_UNDECLARED: %s:%s", pathLabel, firstLine)
		}
		if len(matches) != 1 {
			return nil, fmt.Errorf("ABR_AMBIGUOUS: %s:%s", pathLabel, firstLine)
		}
		entry := matches[0]
		if block.info != "text" {
			return nil, errors.New("ABR_FENCE: authority info string")
		}
		counts[entry.EntryIDSHA256]++
		if entry.Lifecycle == "HISTORICAL_PROHIBITED" {
			return nil, fmt.Errorf("ABR_PROHIBITED: %s", pathLabel)
		}
		digest := sha256.Sum256(block.payload)
		digestText := hex.EncodeToString(digest[:])
		if requireTags && entry.AuthorityClass != "SECURITY_GRAPH_PROJECTION" {
			if err := abrCheckTagAt(
				raw, block.closerEnd, entry.EntryIDSHA256, digestText,
			); err != nil {
				return nil, err
			}
		}
		rows = append(rows, abrManifestRow{
			EntryID: entry.EntryIDSHA256, Digest: digestText,
		})
	}
	for _, entry := range entries {
		want := 1
		if entry.Lifecycle == "HISTORICAL_PROHIBITED" {
			want = 0
		}
		if counts[entry.EntryIDSHA256] != want {
			if want == 0 {
				return nil, errors.New("ABR_PROHIBITED: tombstone present")
			}
			if counts[entry.EntryIDSHA256] == 0 {
				return nil, errors.New("ABR_MISSING: live selector")
			}
			return nil, errors.New("ABR_DUPLICATE: live selector")
		}
	}
	if requireTags {
		if err := abrValidateTagInventory(raw, entries); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func abrValidateTagInventory(raw []byte, entries []abrEntry) error {
	expected := make(map[string]struct{})
	for _, entry := range entries {
		if entry.Lifecycle == "LIVE_REQUIRED" {
			expected[entry.EntryIDSHA256] = struct{}{}
		}
	}
	seen := make(map[string]struct{}, len(expected))
	lines := bytes.SplitAfter(raw, []byte{'\n'})
	for index := 0; index < len(lines); index++ {
		line := lines[index]
		if !bytes.Contains(line, []byte("TETRA-AUTHORITY-DIGEST-V1")) {
			continue
		}
		if !bytes.Equal(line, []byte(abrDigestTagOpener)) || index+3 >= len(lines) {
			return errors.New("ABR_DIGEST_TAG: malformed tag opener")
		}
		entryID, digest, err := abrParseDigestTagLines(lines[index : index+4])
		if err != nil {
			return err
		}
		if !abrHex64.MatchString(digest) {
			return errors.New("ABR_DIGEST_TAG: malformed payload digest")
		}
		if _, ok := expected[entryID]; !ok {
			return errors.New("ABR_DIGEST_TAG: unregistered tag entry")
		}
		if _, duplicate := seen[entryID]; duplicate {
			return errors.New("ABR_DIGEST_TAG: duplicate tag entry")
		}
		seen[entryID] = struct{}{}
		index += 3
	}
	if len(seen) != len(expected) {
		return errors.New("ABR_DIGEST_TAG: tag inventory mismatch")
	}
	return nil
}

func abrParseFences(raw []byte) ([]abrFenceBlock, error) {
	lines := bytes.SplitAfter(raw, []byte{'\n'})
	blocks := make([]abrFenceBlock, 0)
	active := false
	info := ""
	opener := 0
	payloadStart := 0
	offset := 0
	for _, line := range lines {
		if len(line) == 0 {
			continue
		}
		fenceLike := bytes.HasPrefix(line, []byte("```")) ||
			bytes.HasPrefix(line, []byte("~~~"))
		if !fenceLike {
			offset += len(line)
			continue
		}
		if bytes.HasPrefix(line, []byte("~~~")) {
			return nil, errors.New("ABR_FENCE: tilde fence")
		}
		if !active {
			match := abrFenceOpener.FindSubmatch(line)
			if match == nil {
				return nil, errors.New("ABR_FENCE: non-exact opener")
			}
			active = true
			info = string(match[1])
			opener = offset
			payloadStart = offset + len(line)
		} else {
			if !bytes.Equal(line, []byte("```\n")) {
				return nil, errors.New("ABR_FENCE: non-exact closer")
			}
			blocks = append(blocks, abrFenceBlock{
				info:      info,
				payload:   append([]byte(nil), raw[payloadStart:offset]...),
				opener:    opener,
				closerEnd: offset + len(line),
			})
			active = false
		}
		offset += len(line)
	}
	if active {
		return nil, errors.New("ABR_FENCE: unclosed fence")
	}
	return blocks, nil
}

func abrCheckEnvelope(
	raw []byte, entry abrEntry, payload []byte, requireTag bool,
) error {
	marker := entry.Verification.EnvelopeMarker
	begin := []byte("<!-- BEGIN " + marker + " -->\n```text\n")
	end := []byte("```\n<!-- END " + marker + " -->\n")
	if bytes.Count(raw, begin) != 1 || bytes.Count(raw, end) != 1 {
		return errors.New("ABR_SECURITY_GRAPH: envelope framing")
	}
	start := bytes.Index(raw, begin) + len(begin)
	finishRelative := bytes.Index(raw[start:], end)
	if finishRelative < 0 || !bytes.Equal(raw[start:start+finishRelative], payload) {
		return errors.New("ABR_SECURITY_GRAPH: envelope payload")
	}
	if requireTag {
		tagOffset := start + finishRelative + len(end)
		digest := sha256.Sum256(payload)
		return abrCheckTagAt(
			raw, tagOffset, entry.EntryIDSHA256, hex.EncodeToString(digest[:]),
		)
	}
	return nil
}

func abrCheckTagAt(raw []byte, offset int, entryID, digest string) error {
	want := []byte(abrRenderDigestTag(entryID, digest))
	if offset < 0 || offset+len(want) > len(raw) ||
		!bytes.Equal(raw[offset:offset+len(want)], want) {
		return errors.New("ABR_DIGEST_TAG: missing or nonadjacent typed tag")
	}
	return nil
}

func abrRenderDigestTag(entryID, digest string) string {
	return abrDigestTagOpener +
		abrDigestTagEntryPrefix + entryID + "\n" +
		abrDigestTagPayloadPrefix + digest + "\n" +
		abrDigestTagCloser
}

func abrParseDigestTagLines(lines [][]byte) (string, string, error) {
	if len(lines) != 4 ||
		!bytes.Equal(lines[0], []byte(abrDigestTagOpener)) ||
		!bytes.Equal(lines[3], []byte(abrDigestTagCloser)) {
		return "", "", errors.New("ABR_DIGEST_TAG: malformed tag framing")
	}
	entryLine := string(lines[1])
	payloadLine := string(lines[2])
	if !strings.HasPrefix(entryLine, abrDigestTagEntryPrefix) ||
		!strings.HasSuffix(entryLine, "\n") ||
		!strings.HasPrefix(payloadLine, abrDigestTagPayloadPrefix) ||
		!strings.HasSuffix(payloadLine, "\n") {
		return "", "", errors.New("ABR_DIGEST_TAG: malformed tag fields")
	}
	entryID := strings.TrimSuffix(
		strings.TrimPrefix(entryLine, abrDigestTagEntryPrefix), "\n",
	)
	digest := strings.TrimSuffix(
		strings.TrimPrefix(payloadLine, abrDigestTagPayloadPrefix), "\n",
	)
	if !abrHex64.MatchString(entryID) || !abrHex64.MatchString(digest) {
		return "", "", errors.New("ABR_DIGEST_TAG: malformed tag digest")
	}
	return entryID, digest, nil
}

func abrFindPayload(raw []byte, selector []string) ([]byte, error) {
	blocks, err := abrParseFences(raw)
	if err != nil {
		return nil, err
	}
	prefix := []byte(strings.Join(selector, "\n") + "\n")
	var result []byte
	for _, block := range blocks {
		if block.info == "text" && bytes.HasPrefix(block.payload, prefix) {
			if result != nil {
				return nil, errors.New("ABR_DUPLICATE: payload")
			}
			result = block.payload
		}
	}
	if result == nil {
		return nil, errors.New("ABR_MISSING: payload")
	}
	return result, nil
}

func abrValidateBindingPayload(
	entry abrEntry, payload []byte, expected map[string]string,
) error {
	lines := strings.Split(strings.TrimSuffix(string(payload), "\n"), "\n")
	if len(lines) < 2 || lines[0] != strings.Join(entry.SelectorLines, "\n") {
		return errors.New("ABR_SECURITY_BINDING: selector framing")
	}
	rows := make(map[string]string, len(lines)-1)
	for _, line := range lines[1:] {
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return errors.New("ABR_SECURITY_BINDING: malformed row")
		}
		if _, duplicate := rows[parts[0]]; duplicate {
			return errors.New("ABR_SECURITY_BINDING: duplicate row")
		}
		rows[parts[0]] = parts[1]
	}
	wantKeys := abrBindingKeys(entry.SelectorLines[0])
	if len(rows) != len(wantKeys) {
		return errors.New("ABR_SECURITY_BINDING: row count")
	}
	for _, key := range wantKeys {
		value, ok := rows[key]
		if !ok {
			return errors.New("ABR_SECURITY_BINDING: missing or extra row")
		}
		if strings.HasSuffix(key, "_digest") || strings.HasSuffix(key, "_sha256") {
			if !abrHex64.MatchString(value) {
				return errors.New("ABR_SECURITY_BINDING: digest grammar")
			}
		}
		if expected != nil {
			if want, bound := expected[key]; bound && value != want {
				return fmt.Errorf(
					"ABR_SECURITY_BINDING: stale source row %s:%s got=%s want=%s",
					entry.SelectorLines[0], key, value, want,
				)
			}
		}
	}
	if rows["architecture_graph"] != "" &&
		rows["architecture_graph"] != abrGraphPath {
		return errors.New("ABR_SECURITY_BINDING: graph path")
	}
	if rows["claim_scope"] != "ARCHITECTURE_ONLY" {
		return errors.New("ABR_SECURITY_BINDING: claim scope")
	}
	return nil
}

func abrBindingKeys(selector string) []string {
	switch selector {
	case "schema=tetra.security.actor-distribution-binding.v3":
		return []string{
			"consumer", "broker_worker_stack_geometry_decision",
			"broker_worker_stack_geometry_digest", "broker_arena_allocator_digest",
			"seccomp_compiler_projection_sha256",
			"kernel_memrt_combined_projection_sha256",
			"security_privacy_projection_sha256",
			"actor_credential_runtime_projection_sha256",
			"credential_profile_sha256",
			"architecture_graph", "claim_scope",
		}
	case "schema=tetra.security.execution-kernel-binding.v3":
		return []string{
			"consumer", "broker_worker_stack_geometry_decision",
			"broker_worker_stack_geometry_digest", "broker_arena_allocator_digest",
			"seccomp_compiler_projection_sha256", "trace_isolation_bundle_sha256",
			"security_authority_graph_json_sha256", "claim_scope",
		}
	case "schema=tetra.security.trust-bootstrap-binding.v3":
		return []string{
			"consumer", "broker_worker_stack_geometry_decision",
			"broker_worker_stack_geometry_digest", "broker_arena_allocator_digest",
			"seccomp_compiler_projection_sha256",
			"security_privacy_projection_sha256", "trace_isolation_bundle_sha256",
			"credential_profile_sha256", "architecture_graph", "claim_scope",
		}
	default:
		return nil
	}
}

func abrDecodeJCS(raw []byte, limit int64) (any, map[string]any, error) {
	value, object, err := abrDecodeStrict(raw, limit)
	if err != nil {
		return nil, nil, err
	}
	canonical, err := abrCanonicalize(value)
	if err != nil || !bytes.Equal(canonical, raw) {
		return nil, nil, errors.New("ABR_NON_JCS: bytes differ")
	}
	return value, object, nil
}

func abrDecodeStrict(raw []byte, limit int64) (any, map[string]any, error) {
	if int64(len(raw)) > limit {
		return nil, nil, errors.New("ABR_LIMIT: JSON bytes")
	}
	if len(raw) == 0 || !utf8.Valid(raw) ||
		bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.Contains(raw, []byte{'\r'}) {
		return nil, nil, errors.New("ABR_SCHEMA: JSON encoding")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := abrDecodeValue(decoder, 0)
	if err != nil {
		return nil, nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, nil, errors.New("ABR_SCHEMA: trailing JSON value")
		}
		return nil, nil, fmt.Errorf("ABR_SCHEMA: trailing bytes: %w", err)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, nil, errors.New("ABR_SCHEMA: top-level object required")
	}
	return value, object, nil
}

func abrDecodeValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, errors.New("ABR_LIMIT: JSON depth")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("ABR_SCHEMA: decode token: %w", err)
	}
	switch typed := token.(type) {
	case json.Delim:
		switch typed {
		case '{':
			object := make(map[string]any)
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, fmt.Errorf("ABR_SCHEMA: object key: %w", err)
				}
				key, ok := keyToken.(string)
				if !ok {
					return nil, errors.New("ABR_SCHEMA: non-string object key")
				}
				if _, duplicate := object[key]; duplicate {
					return nil, fmt.Errorf("ABR_DUPLICATE_KEY: %s", key)
				}
				child, err := abrDecodeValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				object[key] = child
			}
			closer, err := decoder.Token()
			if err != nil || closer != json.Delim('}') {
				return nil, errors.New("ABR_SCHEMA: object closer")
			}
			return object, nil
		case '[':
			array := make([]any, 0)
			for decoder.More() {
				child, err := abrDecodeValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				array = append(array, child)
			}
			closer, err := decoder.Token()
			if err != nil || closer != json.Delim(']') {
				return nil, errors.New("ABR_SCHEMA: array closer")
			}
			return array, nil
		default:
			return nil, errors.New("ABR_SCHEMA: unexpected delimiter")
		}
	case nil:
		return nil, errors.New("ABR_SCHEMA: null is forbidden")
	case json.Number:
		encoded := typed.String()
		if strings.ContainsAny(encoded, ".eE+") || encoded == "-0" {
			return nil, errors.New("ABR_SCHEMA: float or noncanonical number")
		}
		integer, err := strconv.ParseInt(encoded, 10, 64)
		if err != nil || integer < -9007199254740991 ||
			integer > 9007199254740991 || strconv.FormatInt(integer, 10) != encoded {
			return nil, errors.New("ABR_SCHEMA: number outside exact I-JSON profile")
		}
		return typed, nil
	case string, bool:
		return typed, nil
	default:
		return nil, fmt.Errorf("ABR_SCHEMA: unsupported token %T", token)
	}
}

func abrCanonicalize(value any) ([]byte, error) {
	var output bytes.Buffer
	if err := abrAppendCanonical(&output, value, 0); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func abrAppendCanonical(output *bytes.Buffer, value any, depth int) error {
	if depth > 64 {
		return errors.New("ABR_LIMIT: JCS depth")
	}
	switch typed := value.(type) {
	case bool:
		if typed {
			output.WriteString("true")
		} else {
			output.WriteString("false")
		}
	case string:
		abrAppendJSONString(output, typed)
	case json.Number:
		encoded := typed.String()
		if strings.ContainsAny(encoded, ".eE+") || encoded == "-0" {
			return errors.New("ABR_NON_JCS: number")
		}
		integer, err := strconv.ParseInt(encoded, 10, 64)
		if err != nil || integer < -9007199254740991 ||
			integer > 9007199254740991 || strconv.FormatInt(integer, 10) != encoded {
			return errors.New("ABR_NON_JCS: integer")
		}
		output.WriteString(encoded)
	case []any:
		output.WriteByte('[')
		for index, child := range typed {
			if index > 0 {
				output.WriteByte(',')
			}
			if err := abrAppendCanonical(output, child, depth+1); err != nil {
				return err
			}
		}
		output.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(left, right int) bool {
			return abrCompareUTF16(keys[left], keys[right]) < 0
		})
		output.WriteByte('{')
		for index, key := range keys {
			if index > 0 {
				output.WriteByte(',')
			}
			abrAppendJSONString(output, key)
			output.WriteByte(':')
			if err := abrAppendCanonical(output, typed[key], depth+1); err != nil {
				return err
			}
		}
		output.WriteByte('}')
	default:
		return fmt.Errorf("ABR_NON_JCS: unsupported %T", value)
	}
	return nil
}

func abrAppendJSONString(output *bytes.Buffer, value string) {
	const hexDigits = "0123456789abcdef"
	output.WriteByte('"')
	for _, r := range value {
		switch r {
		case '"', '\\':
			output.WriteByte('\\')
			output.WriteRune(r)
		case '\b':
			output.WriteString(`\b`)
		case '\t':
			output.WriteString(`\t`)
		case '\n':
			output.WriteString(`\n`)
		case '\f':
			output.WriteString(`\f`)
		case '\r':
			output.WriteString(`\r`)
		default:
			if r < 0x20 {
				output.WriteString(`\u00`)
				output.WriteByte(hexDigits[byte(r)>>4])
				output.WriteByte(hexDigits[byte(r)&0x0f])
			} else {
				output.WriteRune(r)
			}
		}
	}
	output.WriteByte('"')
}

func abrCompareUTF16(left, right string) int {
	l := utf16.Encode([]rune(left))
	r := utf16.Encode([]rune(right))
	limit := len(l)
	if len(r) < limit {
		limit = len(r)
	}
	for index := 0; index < limit; index++ {
		if l[index] < r[index] {
			return -1
		}
		if l[index] > r[index] {
			return 1
		}
	}
	switch {
	case len(l) < len(r):
		return -1
	case len(l) > len(r):
		return 1
	default:
		return 0
	}
}

func abrExactKeys(object map[string]any, want []string) error {
	got := make([]string, 0, len(object))
	for key := range object {
		got = append(got, key)
	}
	sort.Strings(got)
	wantCopy := append([]string(nil), want...)
	sort.Strings(wantCopy)
	if strings.Join(got, "\x00") != strings.Join(wantCopy, "\x00") {
		return fmt.Errorf("got %v, want %v", got, wantCopy)
	}
	return nil
}

func abrValidateSelector(lines []string) error {
	if len(lines) < 1 || len(lines) > 4 ||
		!abrAuthorityFirstLine.MatchString(lines[0]) {
		return errors.New("selector line count or first-line grammar")
	}
	seen := make(map[string]struct{}, len(lines))
	for _, line := range lines {
		if len(line) < 1 || len(line) > 160 {
			return errors.New("selector line byte bound")
		}
		for _, b := range []byte(line) {
			if b < 0x20 || b > 0x7e {
				return errors.New("selector is not printable ASCII")
			}
		}
		if _, duplicate := seen[line]; duplicate {
			return errors.New("duplicate selector line")
		}
		seen[line] = struct{}{}
	}
	return nil
}

func abrValidatePath(value string) error {
	if value == "" || len([]byte(value)) > 256 || !utf8.ValidString(value) ||
		strings.HasPrefix(value, "/") || strings.Contains(value, "\\") ||
		path.Clean(value) != value {
		return errors.New("path framing")
	}
	for _, component := range strings.Split(value, "/") {
		if component == "" || component == "." || component == ".." {
			return errors.New("path component")
		}
	}
	for _, b := range []byte(value) {
		if b < 0x20 || b > 0x7e {
			return errors.New("path is outside the v1 ASCII/NFC profile")
		}
	}
	return nil
}

func abrEntryID(pathValue string, selectorLines []string) string {
	var preimage bytes.Buffer
	preimage.WriteString("TETRA_AUTHORITY_BLOCK_ENTRY_V1")
	preimage.WriteByte(0)
	_ = binary.Write(&preimage, binary.BigEndian, uint32(len([]byte(pathValue))))
	preimage.WriteString(pathValue)
	_ = binary.Write(&preimage, binary.BigEndian, uint32(len(selectorLines)))
	for _, line := range selectorLines {
		_ = binary.Write(&preimage, binary.BigEndian, uint32(len([]byte(line))))
		preimage.WriteString(line)
	}
	digest := sha256.Sum256(preimage.Bytes())
	return hex.EncodeToString(digest[:])
}

func abrOpenAuthorityPublicationLock(
	rootFD int,
) (*os.File, syscall.Stat_t, error) {
	pathBytes := append([]byte(abrAuthorityPublicationLockPath), 0)
	how := abrOpenHow{
		Flags:   uint64(syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NONBLOCK),
		Resolve: abrOpenat2ResolvePolicy,
	}
	const sysOpenat2 = 437
	fd, _, callErr := syscall.Syscall6(
		sysOpenat2, uintptr(rootFD), uintptr(unsafe.Pointer(&pathBytes[0])),
		uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0,
	)
	if callErr != 0 {
		return nil, syscall.Stat_t{}, fmt.Errorf("ABR_AUTHORITY_LOCK: open: %w", callErr)
	}
	file := os.NewFile(fd, abrAuthorityPublicationLockPath)
	if file == nil {
		_ = syscall.Close(int(fd))
		return nil, syscall.Stat_t{}, errors.New("ABR_AUTHORITY_LOCK: file descriptor")
	}
	closeOnFailure := true
	defer func() {
		if closeOnFailure {
			_ = file.Close()
		}
	}()
	var rootStatus, status syscall.Stat_t
	if err := syscall.Fstat(rootFD, &rootStatus); err != nil {
		return nil, syscall.Stat_t{}, err
	}
	if err := syscall.Fstat(int(fd), &status); err != nil {
		return nil, syscall.Stat_t{}, err
	}
	if status.Mode&syscall.S_IFMT != syscall.S_IFREG ||
		status.Dev != rootStatus.Dev || status.Nlink != 1 ||
		status.Size != int64(len(abrAuthorityPublicationLockBytes)) {
		return nil, syscall.Stat_t{}, errors.New("ABR_AUTHORITY_LOCK: unsafe identity")
	}
	if err := syscall.Flock(int(fd), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return nil, syscall.Stat_t{}, errors.New("AUTHORITY_BUSY")
	}
	raw, err := io.ReadAll(io.LimitReader(
		file, int64(len(abrAuthorityPublicationLockBytes)+1),
	))
	if err != nil || string(raw) != abrAuthorityPublicationLockBytes {
		return nil, syscall.Stat_t{}, errors.New("ABR_AUTHORITY_LOCK: bytes differ")
	}
	closeOnFailure = false
	return file, status, nil
}

func abrOpenRoot(rootPath string) (*abrRoot, error) {
	rootAbsolute, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, fmt.Errorf("ABR_PATH: root: %w", err)
	}
	rootResolved, err := filepath.EvalSymlinks(rootAbsolute)
	if err != nil {
		return nil, fmt.Errorf("ABR_PATH: resolve root: %w", err)
	}
	fd, err := syscall.Open(
		rootResolved,
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_DIRECTORY|
			syscall.O_NOFOLLOW|syscall.O_NONBLOCK,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("ABR_PATH: open root: %w", err)
	}
	file := os.NewFile(uintptr(fd), rootResolved)
	if file == nil {
		_ = syscall.Close(fd)
		return nil, errors.New("ABR_PATH: invalid root descriptor")
	}
	captured := &abrRoot{file: file}
	if err := syscall.Fstat(fd, &captured.identity); err != nil {
		captured.Close()
		return nil, fmt.Errorf("ABR_SOURCE_DRIFT: root pre-stat: %w", err)
	}
	if captured.identity.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		captured.Close()
		return nil, errors.New("ABR_PATH: root descriptor is not a directory")
	}
	captured.authorityLock, captured.authorityLockIdentity, err =
		abrOpenAuthorityPublicationLock(fd)
	if err != nil {
		captured.Close()
		return nil, err
	}
	return captured, nil
}

func (root *abrRoot) Close() {
	if root != nil && root.authorityLock != nil {
		_ = syscall.Flock(int(root.authorityLock.Fd()), syscall.LOCK_UN)
		_ = root.authorityLock.Close()
		root.authorityLock = nil
	}
	if root != nil && root.file != nil {
		_ = root.file.Close()
		root.file = nil
	}
}

func (root *abrRoot) verify() error {
	if root == nil || root.file == nil || root.authorityLock == nil {
		return errors.New("ABR_SOURCE_DRIFT: root or authority descriptor is closed")
	}
	var lockCurrent syscall.Stat_t
	if err := syscall.Fstat(int(root.authorityLock.Fd()), &lockCurrent); err != nil ||
		lockCurrent.Dev != root.authorityLockIdentity.Dev ||
		lockCurrent.Ino != root.authorityLockIdentity.Ino ||
		lockCurrent.Mode != root.authorityLockIdentity.Mode ||
		lockCurrent.Nlink != root.authorityLockIdentity.Nlink ||
		lockCurrent.Size != root.authorityLockIdentity.Size ||
		lockCurrent.Mtim != root.authorityLockIdentity.Mtim ||
		lockCurrent.Ctim != root.authorityLockIdentity.Ctim {
		return errors.New("ABR_AUTHORITY_LOCK: identity changed")
	}
	if _, err := root.authorityLock.Seek(0, io.SeekStart); err != nil {
		return err
	}
	lockRaw, err := io.ReadAll(io.LimitReader(
		root.authorityLock, int64(len(abrAuthorityPublicationLockBytes)+1),
	))
	if err != nil || string(lockRaw) != abrAuthorityPublicationLockBytes {
		return errors.New("ABR_AUTHORITY_LOCK: bytes changed")
	}
	var current syscall.Stat_t
	if err := syscall.Fstat(int(root.file.Fd()), &current); err != nil {
		return fmt.Errorf("ABR_SOURCE_DRIFT: root post-stat: %w", err)
	}
	if current.Mode&syscall.S_IFMT != syscall.S_IFDIR ||
		root.identity.Dev != current.Dev || root.identity.Ino != current.Ino ||
		root.identity.Mode != current.Mode || root.identity.Nlink != current.Nlink ||
		root.identity.Size != current.Size || root.identity.Mtim != current.Mtim ||
		root.identity.Ctim != current.Ctim {
		return errors.New("ABR_SOURCE_DRIFT: captured root identity changed")
	}
	return nil
}

func (root *abrRoot) readRegular(relative string, limit int64) ([]byte, error) {
	if err := abrValidatePath(relative); err != nil {
		return nil, fmt.Errorf("ABR_PATH: %w", err)
	}
	if err := root.verify(); err != nil {
		return nil, err
	}
	pathBytes := append([]byte(relative), 0)
	how := abrOpenHow{
		Flags: uint64(
			syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NONBLOCK,
		),
		Resolve: abrOpenat2ResolvePolicy,
	}
	const sysOpenat2 = 437
	fd, _, errno := syscall.Syscall6(
		sysOpenat2,
		root.file.Fd(),
		uintptr(unsafe.Pointer(&pathBytes[0])),
		uintptr(unsafe.Pointer(&how)),
		unsafe.Sizeof(how),
		0,
		0,
	)
	if errno != 0 {
		return nil, fmt.Errorf("ABR_PATH: openat2 %s: %w", relative, errno)
	}
	file := os.NewFile(fd, relative)
	if file == nil {
		_ = syscall.Close(int(fd))
		return nil, fmt.Errorf("ABR_PATH: invalid descriptor %s", relative)
	}
	defer file.Close()
	var before syscall.Stat_t
	if err := syscall.Fstat(int(fd), &before); err != nil {
		return nil, fmt.Errorf("ABR_SOURCE_DRIFT: pre-stat %s: %w", relative, err)
	}
	if err := abrRequireBoundedRegular(&before, limit); err != nil {
		return nil, fmt.Errorf("ABR_LIMIT: %s: %w", relative, err)
	}
	if before.Dev != root.identity.Dev {
		return nil, fmt.Errorf("ABR_PATH: cross-device source %s", relative)
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, fmt.Errorf("ABR_PATH: bounded read %s: %w", relative, err)
	}
	var after syscall.Stat_t
	if err := syscall.Fstat(int(fd), &after); err != nil {
		return nil, fmt.Errorf("ABR_SOURCE_DRIFT: post-stat %s: %w", relative, err)
	}
	if err := abrRequireBoundedRegular(&after, limit); err != nil {
		return nil, fmt.Errorf("ABR_SOURCE_DRIFT: %s: %w", relative, err)
	}
	if after.Dev != root.identity.Dev || before.Dev != after.Dev ||
		before.Ino != after.Ino ||
		before.Mode != after.Mode || before.Nlink != after.Nlink ||
		before.Size != after.Size || before.Mtim != after.Mtim ||
		before.Ctim != after.Ctim || int64(len(raw)) != after.Size {
		return nil, fmt.Errorf("ABR_SOURCE_DRIFT: %s", relative)
	}
	if err := root.verify(); err != nil {
		return nil, err
	}
	return raw, nil
}

func abrRequireBoundedRegular(info *syscall.Stat_t, limit int64) error {
	if info.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return errors.New("non-regular descriptor")
	}
	if info.Size < 0 || info.Size > limit {
		return errors.New("regular descriptor size outside bound")
	}
	return nil
}

func abrAssertReadRejectsWithin(
	t *testing.T, root *abrRoot, relative string, limit int64,
) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := root.readRegular(relative, limit)
		done <- err
	}()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("special file was accepted")
		}
	case <-timer.C:
		t.Fatal("special-file rejection exceeded the two-second bound")
	}
}

func abrValidateTransition(
	previousRaw []byte, previous abrRegistry, nextRaw []byte, next abrRegistry,
) error {
	previousGeneration, err := strconv.ParseUint(previous.RegistryGeneration, 10, 64)
	if err != nil {
		return errors.New("ABR_GENERATION: previous generation")
	}
	nextGeneration, err := strconv.ParseUint(next.RegistryGeneration, 10, 64)
	if err != nil || nextGeneration != previousGeneration+1 {
		return errors.New("ABR_GENERATION: successor is not monotonic")
	}
	if next.Predecessor.State != "CHAINED" ||
		next.Predecessor.RawSHA256 != abrSHA256(previousRaw) {
		return errors.New("ABR_GENERATION: predecessor digest")
	}
	canonical, err := abrCanonicalizeRegistry(next)
	if err != nil || !bytes.Equal(canonical, nextRaw) {
		return errors.New("ABR_NON_JCS: successor bytes")
	}
	if bytes.Equal(previousRaw, nextRaw) {
		return errors.New("ABR_GENERATION: empty successor")
	}
	if err := abrValidateRegistrySemantics(next); err != nil {
		return fmt.Errorf("ABR_GENERATION: invalid successor: %w", err)
	}
	return nil
}

func abrCanonicalizeRegistry(registry abrRegistry) ([]byte, error) {
	raw, err := json.Marshal(registry)
	if err != nil {
		return nil, err
	}
	value, _, err := abrDecodeStrict(raw, 262144)
	if err != nil {
		return nil, err
	}
	return abrCanonicalize(value)
}

func abrExpectedNormalization() map[string]string {
	return map[string]string{
		"document_encoding":     "STRICT_UTF8_NO_BOM_NO_CR_ONE_TERMINAL_LF",
		"entry_id_framing":      "TETRA_AUTHORITY_BLOCK_ENTRY_V1_U32BE",
		"fence_grammar":         "EXACT_TRIPLE_BACKTICK_TEXT_V1",
		"json_canonicalization": "RFC8785_JCS_NO_TERMINAL_LF",
		"path_normalization":    "ASCII_NFC_POSIX_REPOSITORY_RELATIVE",
		"payload_digest":        "SHA256_EXACT_INNER_PAYLOAD_WITH_TERMINAL_LF",
		"selector_encoding":     "ASCII_LINES_JOINED_LF_WITH_TERMINAL_LF",
		"tag_grammar":           "TETRA_AUTHORITY_DIGEST_FOUR_LINE_V1",
		"tag_line_ending":       "LF_ALL_FOUR_LINES",
		"tag_placement":         "IMMEDIATE_AFTER_REGISTERED_CLOSER_NO_BLANK_LINE",
	}
}

func abrExpectedLimits() map[string]int64 {
	return map[string]int64{
		"document_count_max":               64,
		"entry_count_max":                  256,
		"envelope_node_token_bytes_max":    128,
		"path_utf8_bytes_max":              256,
		"payload_bytes_max":                1048576,
		"registry_bytes_max":               262144,
		"renderer_binding_count_max":       64,
		"scanned_document_bytes_max":       8388608,
		"schema_bytes_max":                 262144,
		"selector_line_ascii_bytes_max":    160,
		"selector_lines_per_entry_max":     4,
		"total_scanned_document_bytes_max": 67108864,
		"tombstone_count_max":              64,
	}
}

func abrExpectedRendererTokens() map[string]struct{} {
	values := []string{
		"ACTOR_ABI_DIGEST", "ACTOR_DISTRIBUTION_ABI_DIGEST",
		"ACTOR_ENTRY_ABI_DIGEST", "ACTOR_LANGUAGE_ABI_DIGEST",
		"ACTOR_LANGUAGE_SOURCE_DIGEST", "ACTOR_RELATIONS_ABI_DIGEST",
		"ACTOR_RUNTIME_INTEGRATED_DIGEST", "ACTOR_STRUCTURED_SCOPE_DIGEST",
		"ACTOR_TASK_COMPOSITE_LAYOUT_DIGEST", "ACTOR_WIRE_DIGEST",
		"KERNEL_BLOCKING_DESCRIPTOR_DIGEST", "KERNEL_COMBINED_CONTRACT_DIGEST",
		"KERNEL_LAYOUT_DIGEST", "KERNEL_NATIVE_IO_PROVIDER_DIGEST",
		"KERNEL_REACTOR_DESCRIPTOR_DIGEST", "MEMORY_PHYSICAL_ABI_DIGEST",
		"MEMORY_SOURCE_API_DIGEST", "MEMRT_AUTHORITY_LAYOUT_DIGEST",
		"MEMRT_DOMAIN_BINDING_DIGEST", "MEMRT_DOMAIN_OWNER_LAYOUT_DIGEST",
		"MEMRT_FULL_PROVIDER_DIGEST", "MEMRT_KERNEL_EXTENSION_PROVIDER_DIGEST",
		"MEMRT_PROCESS_ROOT_LAYOUT_DIGEST", "MEMRT_TLS_CONTROL_DIGEST",
		"MEMRT_TYPED_OWNER_BIND_PHYSICAL_DIGEST",
		"MEMRT_TYPED_OWNER_BIND_SYMBOL_DIGEST",
		"MEMRT_TYPED_OWNER_DIRECTORY_LAYOUT_DIGEST",
		"OBJECT_CONTRACT_REGISTRY_SCHEMA_DIGEST",
		"SUPERVISOR_FACTORY_REGISTRY_DIGEST", "SURFACE_DESCRIPTOR_DIGEST",
		"SURFACE_PROGRAM_REGISTRY_DIGEST", "SURFACE_TEXT_ABI_DIGEST",
		"TASK_RESULT_HEADER_DIGEST",
	}
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

func abrStringMapEqual(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func abrIntMapEqual(left, right map[string]int64) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func abrEntriesForPath(registry abrRegistry, pathValue string) []abrEntry {
	result := make([]abrEntry, 0)
	for _, entry := range registry.Entries {
		if entry.Path == pathValue {
			result = append(result, entry)
		}
	}
	return result
}

func abrFindRegistryEntry(
	registry abrRegistry, pathValue string, selector []string,
) (abrEntry, bool) {
	for _, entry := range registry.Entries {
		if entry.Path == pathValue &&
			strings.Join(entry.SelectorLines, "\n") == strings.Join(selector, "\n") {
			return entry, true
		}
	}
	return abrEntry{}, false
}

func abrFirstClass(registry *abrRegistry, class string) *abrEntry {
	for index := range registry.Entries {
		if registry.Entries[index].AuthorityClass == class {
			return &registry.Entries[index]
		}
	}
	panic("authority class absent: " + class)
}

func abrSyntheticEntry(pathValue string, selector []string) abrEntry {
	return abrEntry{
		EntryIDSHA256:  abrEntryID(pathValue, selector),
		Path:           pathValue,
		SelectorLines:  append([]string(nil), selector...),
		FenceInfo:      "text",
		Lifecycle:      "LIVE_REQUIRED",
		AuthorityClass: "CANONICAL_PREIMAGE",
		Verification:   abrVerification{Mode: "ADJACENT_LABELED_SHA256_V1"},
	}
}

func abrManifestEqual(left, right []abrManifestRow) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func abrSerializeManifest(rows []abrManifestRow) ([]byte, string, error) {
	if len(rows) != abrExpectedLiveEntryCount {
		return nil, "", errors.New("ABR_COUNT: manifest cardinality")
	}
	seen := make(map[string]struct{}, len(rows))
	raw := make([]byte, 0, abrExpectedManifestBytes)
	for _, row := range rows {
		if !abrHex64.MatchString(row.EntryID) || !abrHex64.MatchString(row.Digest) {
			return nil, "", errors.New("ABR_DIGEST_MISMATCH: manifest row grammar")
		}
		if _, duplicate := seen[row.EntryID]; duplicate {
			return nil, "", errors.New("ABR_DUPLICATE: manifest entry ID")
		}
		seen[row.EntryID] = struct{}{}
		raw = append(raw, row.EntryID...)
		raw = append(raw, '|')
		raw = append(raw, row.Digest...)
		raw = append(raw, '\n')
	}
	if len(raw) != abrExpectedManifestBytes {
		return nil, "", errors.New("ABR_COUNT: serialized manifest byte count")
	}
	return raw, abrSHA256(raw), nil
}

func abrCheckBound(label string, value, limit int64) error {
	if value < 0 || value > limit {
		return fmt.Errorf("ABR_LIMIT: %s", label)
	}
	return nil
}

func abrSHA256(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func abrCloneRegistry(t *testing.T, value abrRegistry) abrRegistry {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var cloned abrRegistry
	if err := json.Unmarshal(raw, &cloned); err != nil {
		t.Fatal(err)
	}
	return cloned
}

func abrMustCanonicalRegistry(t *testing.T, value abrRegistry) []byte {
	t.Helper()
	raw, err := abrCanonicalizeRegistry(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func abrMustReadRegular(
	t *testing.T, root *abrRoot, relative string, limit int64,
) []byte {
	t.Helper()
	raw, err := root.readRegular(relative, limit)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func abrMustOpenRoot(t *testing.T, rootPath string) *abrRoot {
	t.Helper()
	ensureTestAuthorityPublicationLock(t, rootPath)
	root, err := abrOpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func abrMustInstallFixturePublicationLock(t *testing.T, rootPath string) {
	t.Helper()
	lockPath := filepath.Join(
		rootPath, filepath.FromSlash(abrAuthorityPublicationLockPath),
	)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		lockPath, []byte(abrAuthorityPublicationLockBytes), 0o644,
	); err != nil {
		t.Fatal(err)
	}
}

func abrMustVerifyRoot(t *testing.T, root *abrRoot) {
	t.Helper()
	if err := root.verify(); err != nil {
		t.Fatal(err)
	}
}

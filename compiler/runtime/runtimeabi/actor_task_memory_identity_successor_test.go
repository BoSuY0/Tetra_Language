package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

type actorIdentityAuthorityBlockForTestV2 struct {
	path, entry, digest, preimage string
}

type actorIdentityDocumentForTestV2 struct{ path, text string }

type actorIdentityFixtureV2 struct {
	v103Source                            string
	root                                  string
	blocks                                []actorIdentityAuthorityBlockForTestV2
	sources                               []ActorTaskMemoryIdentitySourceV2
	v63, parent, seeds, cascades, aliases map[string]string
}

var actorIdentityHexForTestV2 = regexp.MustCompile(`\b[0-9a-f]{64}\b`)

func actorIdentityDigestForTestV2(text string) string {
	digest := sha256.Sum256([]byte(text))
	return hex.EncodeToString(digest[:])
}

func actorIdentityReadForTestV2(t *testing.T, root, relative string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Parse data only. Never import or execute a release script: its module import
// graph has publication code, which is outside this test's authority.
func actorIdentityPythonMapForTestV2(t *testing.T, source, name string) string {
	t.Helper()
	start := "\n" + name + " = {\n"
	if strings.Count(source, start) != 1 {
		t.Fatalf("%s is not one static map", name)
	}
	_, body, _ := strings.Cut(source, start)
	body, _, found := strings.Cut(body, "\n}\n")
	if !found {
		t.Fatalf("%s has no closed static map", name)
	}
	return body
}

func actorIdentityDigestMapForTestV2(t *testing.T, source, name string) map[string]string {
	t.Helper()
	result := map[string]string{}
	row := regexp.MustCompile(`^    "([0-9a-f]{64})": "([0-9a-f]{64})",$`)
	for _, line := range strings.Split(actorIdentityPythonMapForTestV2(t, source, name), "\n") {
		match := row.FindStringSubmatch(line)
		if len(match) != 3 || result[match[1]] != "" {
			t.Fatalf("invalid %s row %q", name, line)
		}
		result[match[1]] = match[2]
	}
	if len(result) == 0 {
		t.Fatalf("%s is empty", name)
	}
	return result
}

func actorIdentityAliasesForTestV2(t *testing.T, source string) map[string]string {
	t.Helper()
	result := map[string]string{}
	open := regexp.MustCompile(`^    "([0-9a-f]{64})": \($`)
	alias := regexp.MustCompile(`^        "([0-9a-f]{64})",$`)
	canonical, count := "", 0
	for _, line := range strings.Split(
		actorIdentityPythonMapForTestV2(t, source, "LEGACY_ALIASES"),
		"\n",
	) {
		if match := open.FindStringSubmatch(line); len(match) == 2 {
			if canonical != "" {
				t.Fatal("nested alias tuple")
			}
			canonical, count = match[1], 0
		} else if line == "    )," {
			if canonical == "" || count == 0 {
				t.Fatal("empty alias tuple")
			}
			canonical = ""
		} else if match := alias.FindStringSubmatch(line); len(match) == 2 {
			if canonical == "" || result[match[1]] != "" {
				t.Fatal("unbound or duplicate alias")
			}
			result[match[1]], count = canonical, count+1
		} else {
			t.Fatalf("nonliteral alias row %q", line)
		}
	}
	if canonical != "" || len(result) == 0 {
		t.Fatal("unclosed or absent aliases")
	}
	return result
}

func actorIdentityBlocksForTestV2(
	t *testing.T,
	root string,
) []actorIdentityAuthorityBlockForTestV2 {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, "docs", "architecture", "*.md"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("architecture inventory: %v", err)
	}
	var documents []actorIdentityDocumentForTestV2
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if filepath.Base(path) == "surface_text_editing_v1.md" {
			// V103 signs the pre-migration source paths in the owner rows.
			text = strings.NewReplacer(
				"runtime/runtimeabi/surface_text.go", "internal/runtimeabi/surface_text_v1.go",
				"frontend/surfaceassets/", "internal/surfaceassets/",
				"runtime/surfacetextabi/", "internal/surfacetextabi/",
				"runtime/surfacetext/document.go", "internal/surfacetext/document_v1.go",
				"runtime/actorsrt/", "internal/actorsrt/",
				"codegen/backend/", "internal/backend/",
				"driver/buildnative/", "internal/buildnative/",
			).Replace(text)
		}
		documents = append(documents, actorIdentityDocumentForTestV2{
			filepath.ToSlash(relative), text,
		})
	}
	required := map[string]bool{}
	for _, spec := range append(
		ActorTaskMemoryIdentitySourcesV2(),
		MemoryActorChildBindingParentSourcesV2()...,
	) {
		required[spec.SourceEntryID] = true
	}
	result, err := actorIdentityParseBlocksForTestV2(documents, required)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func actorIdentityParseBlocksForTestV2(
	documents []actorIdentityDocumentForTestV2,
	required map[string]bool,
) ([]actorIdentityAuthorityBlockForTestV2, error) {
	const marker = "<!-- TETRA-AUTHORITY-DIGEST-V1\n"
	// Discover claims before checking canonical bytes or selecting blocks.
	// Whitespace is used only to recognize a claimed required ID, never to
	// turn malformed metadata into authoritative evidence. A malformed claim
	// must refuse even when an unrelated detached tag would be ignored.
	counts := map[string]int{}
	for _, document := range documents {
		for offset := 0; offset < len(document.text); {
			at := strings.Index(document.text[offset:], "<!--")
			if at < 0 {
				break
			}
			at += offset
			tag, _, closed := strings.Cut(document.text[at+len("<!--"):], "-->")
			words := strings.Fields(tag)
			if len(words) != 0 && words[0] == "TETRA-AUTHORITY-DIGEST-V1" {
				for _, line := range strings.SplitAfter(tag, "\n") {
					key, value, found := strings.Cut(strings.TrimSpace(line), "=")
					entry := strings.TrimSpace(value)
					if !found || strings.TrimSpace(key) != "entry_id" || !required[entry] {
						continue
					}
					counts[entry]++
					if !closed || !strings.HasPrefix(document.text[at:], marker) ||
						line != "entry_id="+entry+"\n" {
						return nil, fmt.Errorf("noncanonical required authority claim %s in %s", entry, document.path)
					}
				}
			}
			offset = at + len("<!--")
		}
	}
	for entry := range required {
		if counts[entry] != 1 {
			return nil, fmt.Errorf("required authority entry %s has %d headers", entry, counts[entry])
		}
	}
	var result []actorIdentityAuthorityBlockForTestV2
	seen := map[string]bool{}
	for _, document := range documents {
		lines := strings.SplitAfter(document.text, "\n")
		for start, line := range lines {
			if line != "```text\n" {
				continue
			}
			end := start + 1
			for end < len(lines) && lines[end] != "```\n" {
				end++
			}
			if end+1 >= len(lines) || lines[end+1] != marker {
				continue
			}
			preimage := strings.Join(lines[start+1:end], "")
			tag, _, closed := strings.Cut(strings.Join(lines[end+2:], ""), "-->\n")
			fields := strings.Split(strings.TrimSuffix(tag, "\n"), "\n")
			if !closed || len(fields) != 2 || !strings.HasPrefix(fields[0], "entry_id=") ||
				!strings.HasPrefix(fields[1], "payload_sha256=") {
				return nil, fmt.Errorf("malformed authority tag in %s", document.path)
			}
			entry := strings.TrimPrefix(fields[0], "entry_id=")
			digest := strings.TrimPrefix(fields[1], "payload_sha256=")
			if len(entry) != 64 || len(digest) != 64 || seen[entry] ||
				actorIdentityDigestForTestV2(preimage) != digest {
				return nil, fmt.Errorf("authority identity mismatch in %s", document.path)
			}
			seen[entry] = true
			result = append(
				result,
				actorIdentityAuthorityBlockForTestV2{document.path, entry, digest, preimage},
			)
		}
	}
	for entry := range required {
		if !seen[entry] {
			return nil, fmt.Errorf("required authority entry %s has no immediately tagged text block", entry)
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no authored authority blocks")
	}
	return result, nil
}

func TestActorTaskMemoryIdentityCatalogV2TaggedBlocks(t *testing.T) {
	entry, unrelated := strings.Repeat("1", 64), strings.Repeat("2", 64)
	preimage := "schema=test.authority-scanner.v1\nvalue=0\n"
	digest := actorIdentityDigestForTestV2(preimage)
	tag := func(id, hash string) string {
		return "<!-- TETRA-AUTHORITY-DIGEST-V1\nentry_id=" + id + "\npayload_sha256=" + hash + "\n-->\n"
	}
	block := "```text\n" + preimage + "```\n"
	attached := block + tag(entry, digest)
	detached := func(id string) string {
		return block + "<!-- END UNRELATED_SECTION -->\n" + tag(
			id,
			digest,
		)
	}
	for _, test := range []struct {
		name      string
		documents []actorIdentityDocumentForTestV2
		valid     bool
	}{
		{
			"unrelated-detached",
			[]actorIdentityDocumentForTestV2{
				{
					"a.md",
					attached + detached(unrelated) + tag("<documentation-entry-id>", "<documentation-digest>"),
				},
			},
			true,
		},
		{
			"required-detached-duplicate",
			[]actorIdentityDocumentForTestV2{{"a.md", attached + detached(entry)}},
			false,
		},
		{
			"required-duplicate-other-file",
			[]actorIdentityDocumentForTestV2{{"a.md", attached}, {"b.md", detached(entry)}},
			false,
		},
		{"required-detached-only", []actorIdentityDocumentForTestV2{{"a.md", detached(entry)}}, false},
		{
			"required-duplicate-header",
			[]actorIdentityDocumentForTestV2{
				{
					"a.md",
					strings.Replace(attached, "payload_sha256=", "entry_id="+entry+"\npayload_sha256=", 1),
				},
			},
			false,
		},
		{
			"malformed-detached-crlf-entry",
			[]actorIdentityDocumentForTestV2{
				{
					"a.md",
					attached + strings.Replace(
						detached(entry),
						"entry_id="+entry+"\n",
						"entry_id="+entry+"\r\n",
						1,
					),
				},
			},
			false,
		},
		{
			"malformed-detached-crlf-marker",
			[]actorIdentityDocumentForTestV2{
				{
					"a.md",
					attached + strings.Replace(
						detached(entry),
						"<!-- TETRA-AUTHORITY-DIGEST-V1\n",
						"<!-- TETRA-AUTHORITY-DIGEST-V1\r\n",
						1,
					),
				},
			},
			false,
		},
		{
			"malformed-detached-field-whitespace",
			[]actorIdentityDocumentForTestV2{
				{
					"a.md",
					attached + strings.Replace(
						detached(entry),
						"entry_id="+entry+"\n",
						"\tentry_id \t= "+entry+" \t\n",
						1,
					),
				},
			},
			false,
		},
		{
			"malformed-detached-marker-whitespace",
			[]actorIdentityDocumentForTestV2{
				{
					"a.md",
					attached + strings.Replace(
						detached(entry),
						"<!-- TETRA-AUTHORITY-DIGEST-V1\n",
						"<!--\tTETRA-AUTHORITY-DIGEST-V1 \t\n",
						1,
					),
				},
			},
			false,
		},
		{
			"attached-field-order",
			[]actorIdentityDocumentForTestV2{
				{
					"a.md",
					block + "<!-- " +
						"TETRA-AUTHORITY-DIGEST-V1\npayload_sha256=" + digest + "\nentry_id=" + entry + "\n-->\n",
				},
			},
			false,
		},
		{
			"attached-hash",
			[]actorIdentityDocumentForTestV2{{"a.md", block + tag(entry, strings.Repeat("0", 64))}},
			false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			blocks, err := actorIdentityParseBlocksForTestV2(test.documents, map[string]bool{entry: true})
			if !test.valid {
				if err == nil || blocks != nil {
					t.Fatal("ambiguous, detached required, or malformed source accepted")
				}
				if strings.HasPrefix(test.name, "malformed-") &&
					!strings.Contains(err.Error(), "noncanonical required authority claim") {
					t.Fatal("malformed required claim was silently normalized or skipped")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(blocks) != 1 ||
				blocks[0] != (actorIdentityAuthorityBlockForTestV2{"a.md", entry, digest, preimage}) {
				t.Fatal("unrelated detached tag changed the selected authored block")
			}
		})
	}
}

func actorIdentityReplaceForTestV2(text string, replacements map[string]string) string {
	return actorIdentityHexForTestV2.ReplaceAllStringFunc(text, func(value string) string {
		if replacement := replacements[value]; replacement != "" {
			return replacement
		}
		return value
	})
}

func actorIdentityFixedPointForTestV2(t *testing.T, blocks []actorIdentityAuthorityBlockForTestV2,
	seed, aliases map[string]string) (map[string]string, map[string]string) {
	t.Helper()
	replacements := map[string]string{}
	for old, next := range seed {
		replacements[old] = next
	}
	for round := 0; round < 32; round++ {
		changed, additions := map[string]string{}, map[string]string{}
		for _, block := range blocks {
			digest := actorIdentityDigestForTestV2(
				actorIdentityReplaceForTestV2(block.preimage, replacements),
			)
			if digest != block.digest {
				changed[block.digest], additions[block.digest] = digest, digest
			}
		}
		for alias, canonical := range aliases {
			digest := additions[canonical]
			if digest == "" {
				digest = replacements[canonical]
			}
			if digest != "" {
				additions[alias] = digest
			}
		}
		delta := false
		for old, next := range additions {
			if replacements[old] != next {
				replacements[old], delta = next, true
			}
		}
		if !delta {
			return replacements, changed
		}
	}
	t.Fatal("independent authority projection did not converge")
	return nil, nil
}

// Keep the predecessor bytes as data after retirement of the roadmap scripts.
const actorIdentityPredecessor = "compiler/runtime/runtimeabi/testdata/" +
	"actor_identity_predecessor.txt"

func actorIdentityFixtureForTestV2(t *testing.T) actorIdentityFixtureV2 {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source location unavailable")
	}
	f := actorIdentityFixtureV2{
		root: filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..")),
	}
	v63 := actorIdentityReadForTestV2(t, f.root, actorIdentityPredecessor)
	v103 := actorIdentityReadForTestV2(
		t,
		f.root,
		"docs/architecture/memory_callabi_raw_bounds_successor_v1.md",
	)
	// Reconstruct the historical paths before verifying the frozen V103 digest.
	v103 = strings.NewReplacer(
		"compiler/ir/callabi/linux_x64.go", "compiler/internal/callabi/linux_x64_v3.go",
		"compiler/ir/callabi/callabi_test.go", "compiler/internal/callabi/callabi_v3_test.go",
		"compiler/ir/lower/callabi_test.go", "compiler/internal/lower/callabi_v3_test.go",
		"compiler/ir/physicalabi/", "compiler/internal/physicalabi/",
		"compiler/ir/lower/", "compiler/internal/lower/",
		"compiler/runtime/buildruntime/", "compiler/internal/buildruntime/",
	).Replace(v103)
	f.v103Source = v103
	if actorIdentityDigestForTestV2(
		v63,
	) != "5f5262dc5d10a20429c7625838821178afbfc7969e63119284aa53b9ce1480f6" ||
		actorIdentityDigestForTestV2(
			v103,
		) != "e9a5bd4f5757641e5d0d61cc2930f62a3438fa885586c57afde215207463421e" {
		t.Fatal("predecessor projection source changed; do not restamp expected digests")
	}
	f.seeds = actorIdentityDigestMapForTestV2(t, v63, "SEED_REPLACEMENTS")
	f.cascades = actorIdentityDigestMapForTestV2(t, v63, "CASCADE_DIGESTS")
	f.aliases = actorIdentityAliasesForTestV2(t, v63)
	f.blocks = actorIdentityBlocksForTestV2(t, f.root)
	var changed map[string]string
	f.v63, changed = actorIdentityFixedPointForTestV2(t, f.blocks, f.seeds, f.aliases)
	if !reflect.DeepEqual(changed, f.cascades) {
		t.Fatal("authored sources do not reproduce the exact V63 cascade")
	}
	callABI := regexp.MustCompile(
		"- Memory CallABI:\\n  - predecessor: `([0-9a-f]{64})`\\n  - successor: `([0-9a-f]{64})`",
	).
		FindStringSubmatch(v103)
	if len(callABI) != 3 {
		t.Fatal("V103 exact Memory CallABI rule absent")
	}
	parentSeed := map[string]string{}
	for old, next := range f.v63 {
		parentSeed[old] = next
	}
	parentSeed[callABI[1]] = callABI[2]
	f.parent, _ = actorIdentityFixedPointForTestV2(t, f.blocks, parentSeed, f.aliases)
	for _, spec := range ActorTaskMemoryIdentitySourcesV2() {
		found := false
		for _, block := range f.blocks {
			if block.entry != spec.SourceEntryID {
				continue
			}
			if found || block.path != spec.SourcePath || block.digest != spec.AuthoredSHA256 ||
				len(
					block.preimage,
				) != spec.PreimageBytes || !strings.HasPrefix(block.preimage, "schema="+spec.Schema+"\n") {
				t.Fatalf("source specification differs from authored block %s", spec.Schema)
			}
			found = true
			f.sources = append(f.sources, ActorTaskMemoryIdentitySourceV2{spec.ID, block.preimage})
		}
		if !found {
			t.Fatalf("source entry missing: %s", spec.SourceEntryID)
		}
	}
	return f
}

func actorIdentityCatalogForTestV2(
	t *testing.T,
	sources []ActorTaskMemoryIdentitySourceV2,
) *ActorTaskMemoryIdentityCatalogV2 {
	t.Helper()
	catalog, err := BuildActorTaskMemoryIdentityCatalogV2(sources)
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.VerifyV2(); err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestActorTaskMemoryIdentityCatalogV2CurrentSource(t *testing.T) {
	f := actorIdentityFixtureForTestV2(t)
	catalog := actorIdentityCatalogForTestV2(t, f.sources)
	wantSchemas := []string{
		"tetra.actor.runtime.base-physical-abi.v1",
		"tetra.actor.wire.physical-abi.v1",
		"tetra.actor.structured-scope.physical-abi.v1",
		"tetra.supervisor.factory-registry.v1",
		"tetra.actor.relations-supervision.physical-abi.v1",
		"tetra.actor.distribution.physical-abi.v1",
		"tetra.actor-task.program-registry.linux-x64.v1",
		"tetra.actor.terminal-group.core-local.v1",
		"tetra.actor.terminal-group.structured-scope.v1",
		"tetra.actor.terminal-group.relations-registry.v1",
		"tetra.actor.terminal-group.kernel-scope-deadline.v1",
		"tetra.actor.terminal-group.supervision-factory.v1",
		"tetra.actor.runtime.integrated.v1",
	}
	specs := ActorTaskMemoryIdentitySourcesV2()
	if len(specs) != 13 || len(f.sources) != 13 || catalog.DigestV2() == ([32]byte{}) {
		t.Fatal("incomplete identity catalog")
	}
	entryOld := "e54f5bbbe295b85a038be1785324a869b55d45b3141c6ceae9d675e85034c95e"
	entryCurrent := "6fd4c6b2483d0f02353291bdf6b1b8a7795224cafac97590a417fbebcc6416b4"
	successors := map[string]string{entryOld: entryCurrent}
	for i, spec := range specs {
		t.Run(fmt.Sprintf("leaf-%02d", i+1), func(t *testing.T) {
			leaf, ok := catalog.LeafV2(ActorTaskMemoryIdentityIDV2(i + 1))
			if !ok || spec.ID != ActorTaskMemoryIdentityIDV2(i+1) || spec.Schema != wantSchemas[i] ||
				leaf.Source != spec {
				t.Fatal("identity set/order changed")
			}
			authored := f.sources[i].AuthoredPreimage
			v63 := actorIdentityReplaceForTestV2(authored, f.v63)
			parent := actorIdentityReplaceForTestV2(authored, f.parent)
			if leaf.AuthoredPreimage != authored || leaf.V63Preimage != v63 ||
				leaf.ParentPreimage != parent ||
				actorIdentityDigestForTestV2(v63) != spec.V63SHA256 ||
				actorIdentityDigestForTestV2(parent) != spec.ParentSHA256 {
				t.Fatal("parent derivation differs from independent release-source projection")
			}
			schema := strings.TrimSuffix(wantSchemas[i], ".v1") + ".v2"
			want := actorIdentityReplaceForTestV2(parent, successors)
			want = "schema=" + schema + "\n" + want[len("schema="+wantSchemas[i]+"\n"):]
			if leaf.SuccessorPreimage != want || leaf.SuccessorSchema != schema ||
				leaf.SuccessorDigest != sha256.Sum256([]byte(want)) ||
				leaf.ProofScope != "identity-only-unselected-native-origin-unproved" ||
				leaf.V63SourceSHA256 != actorIdentityDigestForTestV2(
					actorIdentityReadForTestV2(t, f.root, actorIdentityPredecessor),
				) ||
				leaf.V103SourceSHA256 != actorIdentityDigestForTestV2(f.v103Source) {
				t.Fatal("successor changed bytes outside the approved schema and parent edges")
			}
			var offsets []int
			for _, span := range actorIdentityHexForTestV2.FindAllStringIndex(authored, -1) {
				token := authored[span[0]:span[1]]
				if v63[span[0]:span[1]] != token || parent[span[0]:span[1]] != token {
					offsets = append(offsets, span[0])
				}
			}
			if len(leaf.Transforms) != len(offsets) ||
				len(actorIdentityHexForTestV2.FindAllString(authored, -1)) != spec.DigestTokenCount {
				t.Fatal("transform inventory is incomplete")
			}
			for j, step := range leaf.Transforms {
				offset := offsets[j]
				rule := "cascade"
				if f.aliases[step.Authored] != "" {
					rule = "legacy-alias"
				} else if f.seeds[step.Authored] != "" {
					rule = "seed"
				} else if f.cascades[step.Authored] == "" {
					rule = "v103-callabi"
				}
				successorRule := "unchanged-parent"
				if step.Parent == entryOld {
					successorRule = "current-kind31"
				}
				for k := 0; k < i; k++ {
					if step.Parent == specs[k].ParentSHA256 {
						successorRule = fmt.Sprintf("successor-leaf-%d", specs[k].ID)
					}
				}
				if step.Offset != offset ||
					step.Authored != authored[offset:offset+64] ||
					step.V63 != v63[offset:offset+64] ||
					step.Parent != parent[offset:offset+64] ||
					step.Successor != want[offset:offset+64] ||
					step.CanonicalAuthored != f.aliases[step.Authored] ||
					step.V63Rule != rule ||
					step.SuccessorRule != successorRule {
					t.Fatal("transform trace differs from source/alias evidence")
				}
			}
			successors[spec.ParentSHA256] = hex.EncodeToString(leaf.SuccessorDigest[:])
		})
	}
	integrated, _ := catalog.LeafV2(ActorTaskMemoryIntegratedV2)
	distribution, _ := catalog.LeafV2(ActorTaskMemoryDistributionV2)
	if strings.Contains(
		integrated.SuccessorPreimage,
		hex.EncodeToString(distribution.SuccessorDigest[:]),
	) ||
		strings.Contains(
			distribution.SuccessorPreimage,
			hex.EncodeToString(integrated.SuccessorDigest[:]),
		) {
		t.Fatal("distribution/integrated sibling boundary gained a backedge")
	}
	if ActorStaticABIEntryArchitectureSHA256V1 != entryCurrent ||
		MemoryRuntimeActorOwnerContractDigestV1Hex != integrated.Source.ParentSHA256 {
		t.Fatal("candidate replaced predecessor constants")
	}
	copySources := ActorTaskMemoryIdentitySourcesV2()
	copySources[0].ParentSHA256 = "changed"
	copyLeaf, _ := catalog.LeafV2(ActorTaskMemoryBaseV2)
	copyLeaf.Transforms[0].Parent = "changed"
	copyLeaf.AuthoredPreimage = "changed"
	f.sources[0].AuthoredPreimage = "changed"
	if err := catalog.VerifyV2(); err != nil {
		t.Fatalf("caller copy mutated catalog: %v", err)
	}
	if _, ok := catalog.LeafV2(0); ok {
		t.Fatal("unknown leaf 0 accepted")
	}
	if _, ok := catalog.LeafV2(14); ok {
		t.Fatal("unknown leaf 14 accepted")
	}
}

func TestActorTaskMemoryIdentityCatalogV2SourceRefusals(t *testing.T) {
	f := actorIdentityFixtureForTestV2(t)
	for _, test := range []struct {
		name string
		edit func([]ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2
	}{
		{
			"nil",
			func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 { return nil },
		},
		{
			"missing",
			func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 { return s[:12] },
		},
		{
			"extra",
			func(
				s []ActorTaskMemoryIdentitySourceV2,
			) []ActorTaskMemoryIdentitySourceV2 {
				return append(s, s[0])
			},
		},
		{
			"duplicate",
			func(
				s []ActorTaskMemoryIdentitySourceV2,
			) []ActorTaskMemoryIdentitySourceV2 {
				s[1] = s[0]
				return s
			},
		},
		{"reordered", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			s[0], s[1] = s[1], s[0]
			return s
		}},
		{
			"unknown-id",
			func(
				s []ActorTaskMemoryIdentitySourceV2,
			) []ActorTaskMemoryIdentitySourceV2 {
				s[0].ID = 99
				return s
			},
		},
		{"missing-lf", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			s[0].AuthoredPreimage = strings.TrimSuffix(s[0].AuthoredPreimage, "\n")
			return s
		}},
		{"extra-lf", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			s[0].AuthoredPreimage += "\n"
			return s
		}},
		{"crlf", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			s[0].AuthoredPreimage = strings.ReplaceAll(s[0].AuthoredPreimage, "\n", "\r\n")
			return s
		}},
		{"nul", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			s[0].AuthoredPreimage = "\x00" + s[0].AuthoredPreimage[1:]
			return s
		}},
		{"schema", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			s[0].AuthoredPreimage = strings.Replace(s[0].AuthoredPreimage, ".v1\n", ".v2\n", 1)
			return s
		}},
		{"nondigest-byte", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			s[0].AuthoredPreimage = "Schema" + s[0].AuthoredPreimage[6:]
			return s
		}},
		{"digest-token", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			at := actorIdentityHexForTestV2.FindStringIndex(s[0].AuthoredPreimage)
			s[0].AuthoredPreimage = s[0].AuthoredPreimage[:at[0]] + strings.Repeat(
				"0",
				64,
			) + s[0].AuthoredPreimage[at[1]:]
			return s
		}},
		{"extra-token", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			s[0].AuthoredPreimage += strings.Repeat("0", 64) + "\n"
			return s
		}},
		{"token-relocated", func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
			text := []byte(s[0].AuthoredPreimage)
			spans := actorIdentityHexForTestV2.FindAllIndex(text, 2)
			a, b := spans[0], spans[1]
			first := string(text[a[0]:a[1]])
			copy(text[a[0]:a[1]], text[b[0]:b[1]])
			copy(text[b[0]:b[1]], first)
			s[0].AuthoredPreimage = string(text)
			return s
		}},
		{
			"parent-as-authored",
			func(s []ActorTaskMemoryIdentitySourceV2) []ActorTaskMemoryIdentitySourceV2 {
				s[0].AuthoredPreimage = actorIdentityReplaceForTestV2(s[0].AuthoredPreimage, f.parent)
				return s
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			sources := append([]ActorTaskMemoryIdentitySourceV2(nil), f.sources...)
			if catalog, err := BuildActorTaskMemoryIdentityCatalogV2(
				test.edit(sources),
			); catalog != nil ||
				err == nil {
				t.Fatal("invalid source received a catalog")
			}
		})
	}
}

func TestActorTaskMemoryIdentityCatalogV2RetainedRefusals(t *testing.T) {
	f := actorIdentityFixtureForTestV2(t)
	for _, test := range []struct {
		name string
		edit func(*ActorTaskMemoryIdentityCatalogV2)
	}{
		{"source", func(c *ActorTaskMemoryIdentityCatalogV2) { c.sources[0].AuthoredPreimage += "\n" }},
		{"source-id", func(c *ActorTaskMemoryIdentityCatalogV2) { c.sources[0].ID = 13 }},
		{"digest", func(c *ActorTaskMemoryIdentityCatalogV2) { c.digest[0] ^= 1 }},
		{
			"parent",
			func(
				c *ActorTaskMemoryIdentityCatalogV2,
			) {
				c.leaves[0].ParentPreimage = c.leaves[0].V63Preimage
			},
		},
		{
			"successor",
			func(
				c *ActorTaskMemoryIdentityCatalogV2,
			) {
				c.leaves[0].SuccessorPreimage = c.leaves[0].ParentPreimage
			},
		},
		{
			"successor-digest",
			func(c *ActorTaskMemoryIdentityCatalogV2) { c.leaves[0].SuccessorDigest[0] ^= 1 },
		},
		{
			"source-tag",
			func(
				c *ActorTaskMemoryIdentityCatalogV2,
			) {
				c.leaves[0].Source.SourceEntryID = strings.Repeat("0", 64)
			},
		},
		{"source-path", func(c *ActorTaskMemoryIdentityCatalogV2) {
			c.leaves[0].Source.SourcePath = c.leaves[1].Source.SourcePath
		}},
		{
			"source-bytes",
			func(c *ActorTaskMemoryIdentityCatalogV2) { c.leaves[0].Source.PreimageBytes++ },
		},
		{
			"authored",
			func(
				c *ActorTaskMemoryIdentityCatalogV2,
			) {
				c.leaves[0].AuthoredPreimage = c.leaves[0].ParentPreimage
			},
		},
		{
			"v63",
			func(
				c *ActorTaskMemoryIdentityCatalogV2,
			) {
				c.leaves[0].V63Preimage = c.leaves[0].ParentPreimage
			},
		},
		{
			"successor-schema",
			func(
				c *ActorTaskMemoryIdentityCatalogV2,
			) {
				c.leaves[0].SuccessorSchema = c.leaves[0].Source.Schema
			},
		},
		{
			"missing-transform",
			func(
				c *ActorTaskMemoryIdentityCatalogV2,
			) {
				c.leaves[0].Transforms = c.leaves[0].Transforms[1:]
			},
		},
		{
			"transform-offset",
			func(c *ActorTaskMemoryIdentityCatalogV2) { c.leaves[0].Transforms[0].Offset++ },
		},
		{
			"transform-rule",
			func(c *ActorTaskMemoryIdentityCatalogV2) { c.leaves[0].Transforms[0].V63Rule = "unapproved" },
		},
		{"successor-rule", func(c *ActorTaskMemoryIdentityCatalogV2) {
			c.leaves[0].Transforms[0].SuccessorRule = "native-origin-proved"
		}},
		{"canonical-alias", func(c *ActorTaskMemoryIdentityCatalogV2) {
			c.leaves[0].Transforms[0].CanonicalAuthored = c.leaves[0].Transforms[0].Authored
		}},
		{
			"false-origin",
			func(c *ActorTaskMemoryIdentityCatalogV2) { c.leaves[0].ProofScope = "native-origin-proved" },
		},
		{
			"source-pin",
			func(
				c *ActorTaskMemoryIdentityCatalogV2,
			) {
				c.leaves[0].V103SourceSHA256 = c.leaves[0].V63SourceSHA256
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			catalog := actorIdentityCatalogForTestV2(t, f.sources)
			test.edit(catalog)
			if err := catalog.VerifyV2(); err == nil {
				t.Fatal("mutated retained catalog verified")
			}
		})
	}
	var absent *ActorTaskMemoryIdentityCatalogV2
	if absent.VerifyV2() == nil || (&ActorTaskMemoryIdentityCatalogV2{}).VerifyV2() == nil {
		t.Fatal("nil/zero catalog verified")
	}
	if absent.DigestV2() != ([32]byte{}) {
		t.Fatal("nil catalog exposed a digest")
	}
	if _, ok := absent.LeafV2(1); ok {
		t.Fatal("nil catalog exposed a leaf")
	}
}

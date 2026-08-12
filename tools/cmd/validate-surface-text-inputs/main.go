package main

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	lockPath             = "docs/contracts/surface/text-semantic-input-lock.v1.json"
	lockBytes            = 12087
	lockSHA256           = "f8090870b906638e461e36c76d457b27cf146d44ab21cfeddac5930cfcb23444"
	lockID               = "e79120bb115ce9a89ac1a22913fe5e6fa57df2c0e406793d0b41313bc3addcdf"
	textSourceProfileSHA = "32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c"
	textProfileSHA       = "e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0"
	fontSHA256           = "ae7b7855e115a5966d8b1b3f80f254ccc117ec86f9965e202ee2940453837280"
	fontBytes            = 759720
	bundleHeader         = 128
	sectionBytes         = 64
	unicodeMagic         = "TETRAU17"
	oracleMagic          = "TETRAOR1"
)

type identity struct {
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type sourceIdentity struct {
	Bytes          uint64 `json:"bytes"`
	Path           string `json:"path"`
	Representation string `json:"representation"`
	SHA256         string `json:"sha256"`
}

type tableIdentity struct {
	Tag      string `json:"tag"`
	Checksum uint32 `json:"checksum"`
	Offset   uint32 `json:"offset"`
	Bytes    uint32 `json:"bytes"`
	SHA256   string `json:"sha256"`
}

type textProfile struct {
	AcquisitionManifestSHA256 string `json:"acquisition_manifest_sha256"`
	Authority                 struct {
		TextDocumentBytes  uint64 `json:"text_document_bytes"`
		TextDocumentSHA256 string `json:"text_document_sha256"`
		TextPreimageBytes  uint64 `json:"text_preimage_bytes"`
		TextPreimageSHA256 string `json:"text_preimage_sha256"`
		WebDocumentBytes   uint64 `json:"web_document_bytes"`
		WebDocumentSHA256  string `json:"web_document_sha256"`
		WebPreimageBytes   uint64 `json:"web_preimage_bytes"`
		WebPreimageSHA256  string `json:"web_preimage_sha256"`
	} `json:"authority"`
	Font struct {
		Bytes                  uint64          `json:"bytes"`
		Directory              []tableIdentity `json:"directory"`
		LayoutDescriptorBytes  uint64          `json:"layout_descriptor_bytes"`
		LayoutDescriptorSHA256 string          `json:"layout_descriptor_sha256"`
		LookupManifest         json.RawMessage `json:"lookup_manifest"`
		SHA256                 string          `json:"sha256"`
	} `json:"font"`
	ForbiddenRuntimeDependencies []string          `json:"forbidden_runtime_dependencies"`
	LockID                       string            `json:"lock_id"`
	OpenTypeManifest             versionedIdentity `json:"opentype_manifest"`
	OracleBundle                 identity          `json:"oracle_bundle"`
	Schema                       string            `json:"schema"`
	Sources                      []sourceIdentity  `json:"sources"`
	TextProfileSHA256            string            `json:"text_profile_sha256"`
	UnicodeBundle                identity          `json:"unicode_bundle"`
	UnicodeManifest              versionedIdentity `json:"unicode_manifest"`
	Version                      uint64            `json:"version"`
}

type versionedIdentity struct {
	Bytes   uint64 `json:"bytes"`
	SHA256  string `json:"sha256"`
	Version string `json:"version"`
}

type oracleManifest struct {
	BundleBytes       uint64            `json:"bundle_bytes"`
	BundleSHA256      string            `json:"bundle_sha256"`
	Conformance       []conformanceItem `json:"conformance"`
	FontSHA256        string            `json:"font_sha256"`
	FreeType          oraclePin         `json:"freetype"`
	FreeTypeGolden    identity          `json:"freetype_golden"`
	HarfBuzz          oraclePin         `json:"harfbuzz"`
	HarfBuzzGolden    identity          `json:"harfbuzz_golden"`
	LockID            string            `json:"lock_id"`
	Nonclaim          string            `json:"nonclaim"`
	Schema            string            `json:"schema"`
	TextProfileSHA256 string            `json:"text_profile_sha256"`
}

type conformanceItem struct {
	Encoding     string `json:"encoding"`
	Path         string `json:"path"`
	RawBytes     uint64 `json:"raw_bytes"`
	RawSHA256    string `json:"raw_sha256"`
	Section      string `json:"section"`
	StoredBytes  uint64 `json:"stored_bytes"`
	StoredSHA256 string `json:"stored_sha256"`
}

type oraclePin struct {
	Name                string `json:"name"`
	Request             string `json:"request"`
	RedirectCount       uint64 `json:"redirect_count"`
	RedirectDestination string `json:"redirect_destination"`
	Bytes               uint64 `json:"bytes"`
	SHA256              string `json:"sha256"`
	Entries             uint64 `json:"entries"`
	Prefix              string `json:"prefix"`
	Tag                 string `json:"tag"`
	TagObject           string `json:"tag_object"`
	Commit              string `json:"commit"`
	Role                string `json:"role"`
}

type validationInputs struct {
	ProfileRaw    []byte
	Profile       textProfile
	Unicode       []byte
	Font          []byte
	Oracle        []byte
	OracleRaw     []byte
	OracleMeta    oracleManifest
	PhysicalABI   []byte
	WebABI        []byte
	A11Profile    []byte
	RuntimeSource []byte
}

func main() {
	var profilePath string
	var negativeFixtures bool
	flag.StringVar(&profilePath, "profile", "", "generated Surface Text v1 profile")
	flag.BoolVar(&negativeFixtures, "negative-fixtures", false, "execute the closed in-memory mutation corpus")
	flag.Parse()
	if profilePath == "" || flag.NArg() != 0 {
		fail(errors.New("--profile is required"))
	}
	root, err := repositoryRoot()
	if err != nil {
		fail(err)
	}
	wantProfile := filepath.Join(root, "compiler/internal/surfaceassets/text/text-profile.v1.json")
	absProfile, err := filepath.Abs(profilePath)
	if err != nil || filepath.Clean(absProfile) != wantProfile {
		fail(errors.New("profile path does not match the V1-076A ownership contract"))
	}
	inputs, err := validateRepositoryOutputs(root, wantProfile)
	if err != nil {
		fail(err)
	}
	negativeCount := 0
	if negativeFixtures {
		negativeCount, err = runNegativeFixtures(inputs)
		if err != nil {
			fail(err)
		}
	}
	report, err := canonicalJSON(map[string]any{
		"font_sha256": digestHex(inputs.Font), "negative_fixtures": negativeCount,
		"oracle_bundle_sha256": digestHex(inputs.Oracle), "schema": "tetra.surface.text-input-validation.v1",
		"status": "PASS", "text_profile_sha256": textProfileSHA,
		"unicode_bundle_sha256": digestHex(inputs.Unicode),
	})
	if err != nil {
		fail(err)
	}
	fmt.Println(string(report))
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "validate-surface-text-inputs: %v\n", err)
	os.Exit(1)
}

func repositoryRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(cwd)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(filepath.Join(root, "go.work"))
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("cwd is not the Tetra repository root")
	}
	return root, nil
}

func validateRepositoryOutputs(root, profilePath string) (validationInputs, error) {
	lockRaw, err := readRegularBounded(filepath.Join(root, lockPath), 64<<10)
	if err != nil || len(lockRaw) != lockBytes || digestHex(lockRaw) != lockSHA256 {
		return validationInputs{}, errors.New("semantic lock byte identity mismatch")
	}
	profileRaw, err := readRegularBounded(profilePath, 4<<20)
	if err != nil {
		return validationInputs{}, err
	}
	var profile textProfile
	if err := decodeCanonicalStrict(profileRaw, &profile); err != nil {
		return validationInputs{}, fmt.Errorf("profile: %w", err)
	}
	if err := validateTextProfile(profile, lockRaw); err != nil {
		return validationInputs{}, err
	}
	read := func(relative string, limit int64) ([]byte, error) {
		return readRegularBounded(filepath.Join(root, filepath.FromSlash(relative)), limit)
	}
	unicode, err := read("compiler/internal/surfaceassets/text/unicode17_v1.bin", 32<<20)
	if err != nil || uint64(len(unicode)) != profile.UnicodeBundle.Bytes || digestHex(unicode) != profile.UnicodeBundle.SHA256 {
		return validationInputs{}, errors.New("Unicode bundle identity mismatch")
	}
	if err := validateUnicodeBundle(unicode); err != nil {
		return validationInputs{}, err
	}
	font, err := read("compiler/internal/surfaceassets/text/dejavu_sans_v1.ttf", 1<<20)
	if err != nil || len(font) != fontBytes || digestHex(font) != fontSHA256 {
		return validationInputs{}, errors.New("font byte identity mismatch")
	}
	directory, err := validateFont(font)
	if err != nil || !equalTables(directory, profile.Font.Directory) {
		return validationInputs{}, errors.New("font profile mismatch")
	}
	oracle, err := read("compiler/tests/surface/testdata/text_v1/oracle.v1.bin", 32<<20)
	if err != nil || uint64(len(oracle)) != profile.OracleBundle.Bytes || digestHex(oracle) != profile.OracleBundle.SHA256 {
		return validationInputs{}, errors.New("oracle bundle identity mismatch")
	}
	oracleRaw, err := read("compiler/tests/surface/testdata/text_v1/manifest.v1.json", 1<<20)
	if err != nil {
		return validationInputs{}, err
	}
	var oracleMeta oracleManifest
	if err := decodeCanonicalStrict(oracleRaw, &oracleMeta); err != nil {
		return validationInputs{}, fmt.Errorf("oracle manifest: %w", err)
	}
	if err := validateOracleBundle(oracle, oracleMeta); err != nil {
		return validationInputs{}, err
	}
	physical, err := read("docs/contracts/surface/text-editing-physical-abi.v1.json", 2<<20)
	if err != nil || validatePhysicalABI(physical) != nil {
		return validationInputs{}, errors.New("physical ABI validation failed")
	}
	web, err := read("docs/contracts/surface/web-semantic-mirror-physical-abi.v1.json", 1<<20)
	if err != nil || validateWebABI(web) != nil {
		return validationInputs{}, errors.New("Web mirror ABI validation failed")
	}
	a11, err := read("docs/contracts/surface/a11-text-ime-environment-profile.v1.json", 1<<20)
	if err != nil || validateA11Profile(a11) != nil {
		return validationInputs{}, errors.New("A11 profile validation failed")
	}
	runtimeSource, err := read("compiler/internal/runtimeabi/surface_text_v1.go", 1<<20)
	if err != nil || validateRuntimeSource(runtimeSource) != nil {
		return validationInputs{}, errors.New("runtime ABI source validation failed")
	}
	return validationInputs{
		ProfileRaw: profileRaw, Profile: profile, Unicode: unicode, Font: font,
		Oracle: oracle, OracleRaw: oracleRaw, OracleMeta: oracleMeta,
		PhysicalABI: physical, WebABI: web, A11Profile: a11, RuntimeSource: runtimeSource,
	}, nil
}

type lockFile struct {
	Path   string `json:"path"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type lockProjection struct {
	Authority struct {
		CanonicalPreimageSHA256 string `json:"canonical_preimage_sha256"`
	} `json:"authority"`
	Unicode struct {
		Files []lockFile `json:"files"`
	} `json:"unicode"`
	Font struct {
		Package lockFile `json:"package"`
	} `json:"font"`
	OpenType struct {
		Pages []lockFile `json:"pages"`
	} `json:"opentype"`
	OfflineOracles []oraclePin `json:"offline_oracles"`
	Platform       struct {
		Wayland  lockFile `json:"wayland"`
		LinuxIME struct {
			Sway struct {
				Commit        string `json:"commit"`
				ArchiveBytes  uint64 `json:"archive_bytes"`
				ArchiveSHA256 string `json:"archive_sha256"`
			} `json:"sway"`
			Wlroots struct {
				Commit        string `json:"commit"`
				ArchiveBytes  uint64 `json:"archive_bytes"`
				ArchiveSHA256 string `json:"archive_sha256"`
			} `json:"wlroots"`
		} `json:"linux_ime"`
		Web struct {
			Spec     lockFile `json:"spec"`
			Rejected lockFile `json:"rejected_stale_source"`
			Chromium struct {
				Sources []lockFile `json:"sources"`
			} `json:"chromium"`
		} `json:"web"`
	} `json:"platform_protocols"`
}

func validateTextProfile(profile textProfile, lockRaw []byte) error {
	if profile.Schema != "tetra.surface.text-profile.v1" || profile.Version != 1 ||
		profile.LockID != lockID || profile.TextProfileSHA256 != textProfileSHA ||
		!validSHA256(profile.AcquisitionManifestSHA256) ||
		profile.Authority.TextDocumentBytes != 266907 || profile.Authority.TextDocumentSHA256 != "ddbbd42ed4fa31f0cfb80d48778a2d4bd89f011aeba9f36a75ba8b2254cd4322" ||
		profile.Authority.TextPreimageBytes != 76356 || profile.Authority.TextPreimageSHA256 != textProfileSHA ||
		profile.Authority.WebDocumentBytes != 31280 || profile.Authority.WebDocumentSHA256 != "d025ae1cf0c010511deaeda5d3db19bc36a383e791780e154bf84b76d189a713" ||
		profile.Authority.WebPreimageBytes != 5280 || profile.Authority.WebPreimageSHA256 != "59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c" {
		return errors.New("text profile authority mismatch")
	}
	if profile.Font.Bytes != fontBytes || profile.Font.SHA256 != fontSHA256 ||
		profile.Font.LayoutDescriptorBytes != 2890 || profile.Font.LayoutDescriptorSHA256 != "62750cbd03b88d85f9551387f1bd5795ec554c0b12750f9385210fc8fde0d592" ||
		profile.OpenTypeManifest.Bytes != 1682 || profile.OpenTypeManifest.SHA256 != "0fea69f80664e053570b163901edccc46123cedd76b64338e0bfed0b63dada58" || profile.OpenTypeManifest.Version != "1.9.1" ||
		profile.UnicodeManifest.Bytes != 1704 || profile.UnicodeManifest.SHA256 != "32fbfc76a7d2b564e4da2612d5d4e4b3c7051a662d2389bb13130c36e71247e4" || profile.UnicodeManifest.Version != "17.0.0" ||
		!validIdentity(profile.UnicodeBundle) || !validIdentity(profile.OracleBundle) {
		return errors.New("text profile generated identity mismatch")
	}
	if err := validateLookupManifest(profile.Font.LookupManifest); err != nil {
		return err
	}
	wantForbidden := []string{"fontconfig", "freetype", "harfbuzz", "icu", "pango", "system_font_discovery"}
	if !equalStrings(profile.ForbiddenRuntimeDependencies, wantForbidden) {
		return errors.New("text profile forbidden dependency closure mismatch")
	}
	var lock lockProjection
	if err := json.Unmarshal(lockRaw, &lock); err != nil {
		return err
	}
	if lock.Authority.CanonicalPreimageSHA256 != textSourceProfileSHA {
		return errors.New("semantic lock source authority mismatch")
	}
	expected := make([]sourceIdentity, 0, 44)
	appendSource := func(path, representation string, bytes uint64, sha string) {
		expected = append(expected, sourceIdentity{Bytes: bytes, Path: path, Representation: representation, SHA256: sha})
	}
	for _, file := range lock.Unicode.Files {
		appendSource("unicode/17.0.0/"+file.Path, "RAW_HTTP_BODY", file.Bytes, file.SHA256)
	}
	appendSource("font/fonts-dejavu-core_2.37-8_all.deb", "RAW_HTTP_BODY", lock.Font.Package.Bytes, lock.Font.Package.SHA256)
	for _, page := range lock.OpenType.Pages {
		appendSource("opentype/1.9.1/"+page.Path, "RAW_HTTP_BODY", page.Bytes, page.SHA256)
	}
	for _, oracle := range lock.OfflineOracles {
		path := "oracles/harfbuzz-14.2.1.tar.gz"
		if oracle.Name == "FreeType" {
			path = "oracles/freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7.tar.gz"
		}
		appendSource(path, "RAW_HTTP_BODY", oracle.Bytes, oracle.SHA256)
	}
	appendSource("platform/wayland/text-input-unstable-v3.xml", "RAW_HTTP_BODY", lock.Platform.Wayland.Bytes, lock.Platform.Wayland.SHA256)
	appendSource("platform/linux/sway-"+lock.Platform.LinuxIME.Sway.Commit+".tar.gz", "RAW_HTTP_BODY", lock.Platform.LinuxIME.Sway.ArchiveBytes, lock.Platform.LinuxIME.Sway.ArchiveSHA256)
	appendSource("platform/linux/wlroots-"+lock.Platform.LinuxIME.Wlroots.Commit+".tar.gz", "RAW_HTTP_BODY", lock.Platform.LinuxIME.Wlroots.ArchiveBytes, lock.Platform.LinuxIME.Wlroots.ArchiveSHA256)
	appendSource("platform/web/editcontext/index.html", "RAW_HTTP_BODY", lock.Platform.Web.Spec.Bytes, lock.Platform.Web.Spec.SHA256)
	appendSource("platform/web/editcontext/editcontext.webidl", "RAW_HTTP_BODY", lock.Platform.Web.Rejected.Bytes, lock.Platform.Web.Rejected.SHA256)
	for _, source := range lock.Platform.Web.Chromium.Sources {
		appendSource("platform/web/chromium/"+source.Path, "GITILES_BASE64_DECODED", source.Bytes, source.SHA256)
	}
	sort.Slice(expected, func(i, j int) bool { return expected[i].Path < expected[j].Path })
	if len(profile.Sources) != len(expected) {
		return errors.New("text profile source count mismatch")
	}
	for index := range expected {
		if profile.Sources[index] != expected[index] || !validRelativePath(profile.Sources[index].Path) ||
			!validSHA256(profile.Sources[index].SHA256) {
			return errors.New("text profile source identity mismatch")
		}
	}
	return nil
}

func validIdentity(value identity) bool {
	return value.Bytes > 0 && validSHA256(value.SHA256)
}

type lookupManifest struct {
	FontSHA256 string         `json:"font_sha256"`
	GDEF       gdefManifest   `json:"gdef"`
	GPOS       layoutManifest `json:"gpos"`
	GSUB       layoutManifest `json:"gsub"`
	Schema     string         `json:"schema"`
}

type gdefManifest struct {
	AttachList            string            `json:"attach_list"`
	GlyphClassCounts      map[string]uint64 `json:"glyph_class_counts"`
	LigCaretCoverageCount uint64            `json:"lig_caret_coverage_count"`
	LigGlyphCount         uint64            `json:"lig_glyph_count"`
	MarkAttachClassCounts map[string]uint64 `json:"mark_attach_class_counts"`
	MarkGlyphSets         string            `json:"mark_glyph_sets"`
	Version               string            `json:"version"`
}

type layoutManifest struct {
	Features     []layoutFeature   `json:"features"`
	FormatCounts map[string]uint64 `json:"format_counts"`
	Kind         string            `json:"kind"`
	LangSysCount uint64            `json:"langsys_count"`
	Lookups      []layoutLookup    `json:"lookups"`
	Scripts      []layoutScript    `json:"scripts"`
	Version      string            `json:"version"`
}

type layoutFeature struct {
	Index         uint64   `json:"index"`
	LookupIndices []uint64 `json:"lookup_indices"`
	Tag           string   `json:"tag"`
}

type layoutLookup struct {
	Flags   string   `json:"flags"`
	Formats []uint64 `json:"formats"`
	Index   uint64   `json:"index"`
	Type    uint64   `json:"type"`
}

type layoutScript struct {
	DefaultLangSys *layoutLangSys   `json:"default_langsys"`
	Languages      []layoutLanguage `json:"languages"`
	Tag            string           `json:"tag"`
}

type layoutLanguage struct {
	LangSys layoutLangSys `json:"langsys"`
	Tag     string        `json:"tag"`
}

type layoutLangSys struct {
	FeatureIndices  []uint64 `json:"feature_indices"`
	RequiredFeature any      `json:"required_feature"`
}

func validateLookupManifest(raw []byte) error {
	if len(raw) != 11758 || digestHex(raw) != "cb9ca6cb35525d45278bed2960464faae1f9cabfb54386d8d57fe543a5aa4744" {
		return errors.New("font lookup manifest byte identity mismatch")
	}
	var value lookupManifest
	if err := decodeCanonicalStrict(raw, &value); err != nil || value.Schema != "tetra.surface.dejavu-lookup-manifest.v1" ||
		value.FontSHA256 != fontSHA256 || value.GDEF.Version != "1.0" || value.GDEF.AttachList != "ABSENT" ||
		value.GDEF.MarkGlyphSets != "ABSENT" || value.GDEF.LigCaretCoverageCount != 0 || value.GDEF.LigGlyphCount != 0 ||
		value.GDEF.GlyphClassCounts["1"] != 6026 || value.GDEF.GlyphClassCounts["2"] != 54 || value.GDEF.GlyphClassCounts["3"] != 170 ||
		value.GDEF.MarkAttachClassCounts["1"] != 37 || value.GDEF.MarkAttachClassCounts["2"] != 37 ||
		value.GDEF.MarkAttachClassCounts["3"] != 1 || value.GDEF.MarkAttachClassCounts["4"] != 1 {
		return errors.New("font GDEF manifest mismatch")
	}
	if err := validateLayoutManifest(value.GSUB, "GSUB", 29, 40, 36,
		map[string]uint64{"1/1": 10, "1/2": 13, "3/1": 1, "4/1": 12, "6/2": 13}); err != nil {
		return err
	}
	return validateLayoutManifest(value.GPOS, "GPOS", 9, 16, 33,
		map[string]uint64{"2/2": 2, "4/1": 11, "5/1": 3, "6/1": 6})
}

func validateLayoutManifest(value layoutManifest, kind string, featureCount, lookupCount, langSysCount int, formats map[string]uint64) error {
	if value.Kind != kind || value.Version != "1.0" || len(value.Features) != featureCount || len(value.Lookups) != lookupCount ||
		len(value.Scripts) != 20 || value.LangSysCount != uint64(langSysCount) || !equalCountMap(value.FormatCounts, formats) {
		return fmt.Errorf("font %s manifest counts mismatch", kind)
	}
	previousFeature := ""
	for index, feature := range value.Features {
		if feature.Index != uint64(index) || len(feature.Tag) != 4 || feature.Tag < previousFeature {
			return fmt.Errorf("font %s feature manifest mismatch", kind)
		}
		for _, lookup := range feature.LookupIndices {
			if lookup >= uint64(lookupCount) {
				return fmt.Errorf("font %s feature lookup index mismatch", kind)
			}
		}
		previousFeature = feature.Tag
	}
	allowedFlags := map[string]bool{"0000": true, "0001": true, "0009": true}
	if kind == "GPOS" {
		allowedFlags = map[string]bool{"0000": true, "0001": true, "0004": true}
	}
	for index, lookup := range value.Lookups {
		if lookup.Index != uint64(index) || !allowedFlags[lookup.Flags] || len(lookup.Formats) == 0 {
			return fmt.Errorf("font %s lookup manifest mismatch", kind)
		}
		for _, format := range lookup.Formats {
			if formats[fmt.Sprintf("%d/%d", lookup.Type, format)] == 0 {
				return fmt.Errorf("font %s lookup format mismatch", kind)
			}
		}
	}
	previousScript := ""
	defaults := make(map[string]bool)
	observedLangSys := 0
	for _, script := range value.Scripts {
		if len(script.Tag) != 4 || script.Tag <= previousScript {
			return fmt.Errorf("font %s script manifest mismatch", kind)
		}
		if script.DefaultLangSys != nil {
			defaults[script.Tag] = true
			observedLangSys++
		}
		previousLanguage := ""
		for _, language := range script.Languages {
			if len(language.Tag) != 4 || language.Tag <= previousLanguage {
				return fmt.Errorf("font %s language manifest mismatch", kind)
			}
			previousLanguage = language.Tag
			observedLangSys++
		}
		previousScript = script.Tag
	}
	if observedLangSys != langSysCount {
		return fmt.Errorf("font %s LangSys manifest mismatch", kind)
	}
	for _, tag := range []string{"DFLT", "arab", "armn", "cyrl", "geor", "grek", "hebr", "latn"} {
		if !defaults[tag] {
			return fmt.Errorf("font %s required default script missing", kind)
		}
	}
	return nil
}

func equalCountMap(left, right map[string]uint64) bool {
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

func validateUnicodeBundle(raw []byte) error {
	sections, err := validateBundle(raw, unicodeMagic)
	if err != nil {
		return fmt.Errorf("Unicode bundle: %w", err)
	}
	want := []string{
		"aliases", "arabic", "bidiclass", "brackets", "coreprops", "emoji", "grapheme",
		"linebreak", "manifest", "mirroring", "profile", "scriptext", "scripts", "unicodedata", "wordbreak",
	}
	if !sameSectionNames(sections, want) {
		return errors.New("Unicode bundle section closure mismatch")
	}
	if len(sections["manifest"]) != 1704 || digestHex(sections["manifest"]) != "32fbfc76a7d2b564e4da2612d5d4e4b3c7051a662d2389bb13130c36e71247e4" {
		return errors.New("Unicode source manifest mismatch")
	}
	var profile struct {
		CanonicalPreimageSHA256 string `json:"canonical_preimage_sha256"`
		Format                  string `json:"format"`
		LockID                  string `json:"lock_id"`
		Schema                  string `json:"schema"`
		SourceManifestBytes     uint64 `json:"source_manifest_bytes"`
		SourceManifestSHA256    string `json:"source_manifest_sha256"`
		UnicodeVersion          string `json:"unicode_version"`
	}
	if err := decodeCanonicalStrict(sections["profile"], &profile); err != nil ||
		profile.Schema != "tetra.surface.unicode17-runtime-manifest.v1" || profile.LockID != lockID ||
		profile.CanonicalPreimageSHA256 != textProfileSHA || profile.UnicodeVersion != "17.0.0" ||
		profile.Format != "COMMENT_STRIPPED_SEMICOLON_ROWS_LF_V1" || profile.SourceManifestBytes != 1704 ||
		profile.SourceManifestSHA256 != "32fbfc76a7d2b564e4da2612d5d4e4b3c7051a662d2389bb13130c36e71247e4" {
		return errors.New("Unicode bundle profile mismatch")
	}
	for _, name := range want {
		if name == "manifest" || name == "profile" {
			continue
		}
		data := sections[name]
		if len(data) == 0 || data[len(data)-1] != '\n' || bytes.IndexByte(data, '\r') >= 0 || bytes.IndexByte(data, 0) >= 0 {
			return fmt.Errorf("Unicode semantic section %s encoding mismatch", name)
		}
	}
	return nil
}

func validateOracleBundle(raw []byte, manifest oracleManifest) error {
	if manifest.Schema != "tetra.surface.text-oracle-manifest.v1" || manifest.LockID != lockID ||
		manifest.TextProfileSHA256 != textProfileSHA || manifest.FontSHA256 != fontSHA256 ||
		manifest.Nonclaim != "OFFLINE_ORACLE_DOES_NOT_DEFINE_PRODUCTION_SEMANTICS" ||
		manifest.BundleBytes != uint64(len(raw)) || manifest.BundleSHA256 != digestHex(raw) ||
		manifest.HarfBuzz.Name != "HarfBuzz" || manifest.HarfBuzz.SHA256 != "3c2a9006a7e1bf58737e557014d7882c554c628fb379a9f00008f5ea53dbbdfb" || manifest.HarfBuzz.Entries != 3888 ||
		manifest.FreeType.Name != "FreeType" || manifest.FreeType.SHA256 != "11cd478953fc1d382f20a233b8e2aed6c31b47cbf0568c4bdb3334bcc1550698" || manifest.FreeType.Entries != 818 ||
		!validIdentity(manifest.HarfBuzzGolden) || !validIdentity(manifest.FreeTypeGolden) {
		return errors.New("oracle manifest identity mismatch")
	}
	sections, err := validateBundle(raw, oracleMagic)
	if err != nil {
		return fmt.Errorf("oracle bundle: %w", err)
	}
	want := []string{"bidi.z", "bidichar.z", "fontprofile", "ftgolden", "ftinventory", "grapheme.z", "hbgolden", "hbinventory", "line.z", "profile", "word.z"}
	if !sameSectionNames(sections, want) || len(manifest.Conformance) != 5 {
		return errors.New("oracle bundle section closure mismatch")
	}
	wantConformance := []struct{ path, section string }{
		{"auxiliary/GraphemeBreakTest.txt", "grapheme.z"},
		{"auxiliary/WordBreakTest.txt", "word.z"},
		{"auxiliary/LineBreakTest.txt", "line.z"},
		{"BidiTest.txt", "bidi.z"},
		{"BidiCharacterTest.txt", "bidichar.z"},
	}
	for index, expected := range wantConformance {
		item := manifest.Conformance[index]
		stored := sections[item.Section]
		if item.Path != expected.path || item.Section != expected.section || item.Encoding != "ZLIB_BEST_COMPRESSION_V1" ||
			item.StoredBytes != uint64(len(stored)) || item.StoredSHA256 != digestHex(stored) || !validSHA256(item.RawSHA256) {
			return errors.New("oracle conformance metadata mismatch")
		}
		uncompressed, err := decompressBounded(stored, 16<<20)
		if err != nil || uint64(len(uncompressed)) != item.RawBytes || digestHex(uncompressed) != item.RawSHA256 ||
			validateConformanceSource(uncompressed) != nil {
			return fmt.Errorf("oracle conformance section %s mismatch", item.Section)
		}
	}
	if err := validateInventory(sections["hbinventory"], 3888, "harfbuzz-14.2.1/"); err != nil {
		return err
	}
	if err := validateInventory(sections["ftinventory"], 818, "freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7/"); err != nil {
		return err
	}
	if uint64(len(sections["hbgolden"])) != manifest.HarfBuzzGolden.Bytes || digestHex(sections["hbgolden"]) != manifest.HarfBuzzGolden.SHA256 {
		return errors.New("HarfBuzz golden identity mismatch")
	}
	if uint64(len(sections["ftgolden"])) != manifest.FreeTypeGolden.Bytes || digestHex(sections["ftgolden"]) != manifest.FreeTypeGolden.SHA256 {
		return errors.New("FreeType golden identity mismatch")
	}
	if err := validateHarfBuzzGolden(sections["hbgolden"]); err != nil {
		return err
	}
	if err := validateFreeTypeGolden(sections["ftgolden"]); err != nil {
		return err
	}
	var fontProfile struct {
		Directory              []tableIdentity `json:"directory"`
		FontBytes              uint64          `json:"font_bytes"`
		FontSHA256             string          `json:"font_sha256"`
		LayoutDescriptorBytes  uint64          `json:"layout_descriptor_bytes"`
		LayoutDescriptorSHA256 string          `json:"layout_descriptor_sha256"`
		LookupManifest         json.RawMessage `json:"lookup_manifest"`
		Schema                 string          `json:"schema"`
	}
	if err := decodeCanonicalStrict(sections["fontprofile"], &fontProfile); err != nil ||
		fontProfile.Schema != "tetra.surface.dejavu-font-oracle-input.v1" || fontProfile.FontBytes != fontBytes ||
		fontProfile.FontSHA256 != fontSHA256 || len(fontProfile.Directory) != 20 ||
		fontProfile.LayoutDescriptorBytes != 2890 || fontProfile.LayoutDescriptorSHA256 != "62750cbd03b88d85f9551387f1bd5795ec554c0b12750f9385210fc8fde0d592" {
		return errors.New("oracle font profile mismatch")
	}
	if err := validateLookupManifest(fontProfile.LookupManifest); err != nil {
		return err
	}
	var internal struct {
		Conformance           []conformanceItem `json:"conformance"`
		FontSHA256            string            `json:"font_sha256"`
		FreeTypeArchiveSHA256 string            `json:"freetype_archive_sha256"`
		FreeTypeGoldenSHA256  string            `json:"freetype_golden_sha256"`
		HarfBuzzArchiveSHA256 string            `json:"harfbuzz_archive_sha256"`
		HarfBuzzGoldenSHA256  string            `json:"harfbuzz_golden_sha256"`
		LockID                string            `json:"lock_id"`
		Role                  string            `json:"role"`
		Schema                string            `json:"schema"`
		TextProfileSHA256     string            `json:"text_profile_sha256"`
	}
	if err := decodeCanonicalStrict(sections["profile"], &internal); err != nil ||
		internal.Schema != "tetra.surface.text-oracle-bundle-profile.v1" || internal.LockID != lockID ||
		internal.Role != "OFFLINE_GOLDEN_ONLY" || internal.TextProfileSHA256 != textProfileSHA ||
		internal.FontSHA256 != fontSHA256 || internal.HarfBuzzGoldenSHA256 != manifest.HarfBuzzGolden.SHA256 ||
		internal.FreeTypeGoldenSHA256 != manifest.FreeTypeGolden.SHA256 || !equalConformance(internal.Conformance, manifest.Conformance) {
		return errors.New("oracle internal profile mismatch")
	}
	return nil
}

func validateHarfBuzzGolden(raw []byte) error {
	var value struct {
		ArchiveSHA256 string `json:"archive_sha256"`
		Fixtures      []struct {
			Direction    string `json:"direction"`
			ID           string `json:"id"`
			Language     string `json:"language"`
			Output       string `json:"output"`
			OutputSHA256 string `json:"output_sha256"`
			Script       string `json:"script"`
			TextSHA256   string `json:"text_sha256"`
			TextUTF8Hex  string `json:"text_utf8_hex"`
		} `json:"fixtures"`
		FontSHA256 string `json:"font_sha256"`
		Role       string `json:"role"`
		Schema     string `json:"schema"`
		ToolCommit string `json:"tool_commit"`
	}
	if err := decodeCanonicalStrict(raw, &value); err != nil || value.Schema != "tetra.surface.harfbuzz-golden.v1" ||
		value.ArchiveSHA256 != "3c2a9006a7e1bf58737e557014d7882c554c628fb379a9f00008f5ea53dbbdfb" ||
		value.ToolCommit != "56feae4035bdd48f62ba2b8d8c16232d4d89b3a4" || value.FontSHA256 != fontSHA256 ||
		value.Role != "INDEPENDENT_OFFLINE_SHAPING_ORACLE" || len(value.Fixtures) != 8 {
		return errors.New("HarfBuzz golden profile mismatch")
	}
	want := []struct{ id, direction, script, language, text string }{
		{"latin-ligature", "ltr", "latn", "en", "office"},
		{"latin-mark", "ltr", "latn", "und", "A\u0301ffin"},
		{"greek", "ltr", "grek", "el", "Καλημέρα"},
		{"cyrillic", "ltr", "cyrl", "uk", "Привіт"},
		{"armenian", "ltr", "armn", "hy", "Բարև"},
		{"hebrew", "rtl", "hebr", "he", "שָׁלוֹם"},
		{"arabic", "rtl", "arab", "ar", "السَّلَامُ"},
		{"georgian", "ltr", "geor", "ka", "ქართული"},
	}
	for index, expected := range want {
		fixture := value.Fixtures[index]
		if fixture.ID != expected.id || fixture.Direction != expected.direction || fixture.Script != expected.script ||
			fixture.Language != expected.language || fixture.TextSHA256 != digestHex([]byte(expected.text)) ||
			fixture.TextUTF8Hex != hex.EncodeToString([]byte(expected.text)) || fixture.OutputSHA256 != digestHex([]byte(fixture.Output)) ||
			validateHarfBuzzOutput([]byte(fixture.Output), expected.direction, []byte(expected.text)) != nil {
			return errors.New("HarfBuzz golden fixture mismatch")
		}
	}
	return nil
}

func validateFreeTypeGolden(raw []byte) error {
	var value struct {
		ArchiveSHA256 string   `json:"archive_sha256"`
		CodepointsHex []string `json:"codepoints_hex"`
		FontSHA256    string   `json:"font_sha256"`
		LoadFlags     string   `json:"load_flags"`
		Output        string   `json:"output"`
		OutputSHA256  string   `json:"output_sha256"`
		Role          string   `json:"role"`
		Schema        string   `json:"schema"`
		ToolCommit    string   `json:"tool_commit"`
	}
	wantCodepoints := []string{"20", "41", "66", "69", "3A9", "41F", "532", "5E9", "627", "644", "10E5", "2022"}
	if err := decodeCanonicalStrict(raw, &value); err != nil || value.Schema != "tetra.surface.freetype-golden.v1" ||
		value.ArchiveSHA256 != "11cd478953fc1d382f20a233b8e2aed6c31b47cbf0568c4bdb3334bcc1550698" ||
		value.ToolCommit != "0a0221a1347e2f1e07c395263540026e9a0aa7c7" || value.FontSHA256 != fontSHA256 ||
		value.Role != "INDEPENDENT_OFFLINE_OUTLINE_METRIC_ORACLE" ||
		value.LoadFlags != "NO_SCALE|NO_HINTING|NO_BITMAP|NO_AUTOHINT|IGNORE_TRANSFORM" ||
		!equalStrings(value.CodepointsHex, wantCodepoints) || value.OutputSHA256 != digestHex([]byte(value.Output)) ||
		validateFreeTypeOutput([]byte(value.Output), wantCodepoints) != nil {
		return errors.New("FreeType golden profile mismatch")
	}
	return nil
}

func validateHarfBuzzOutput(raw []byte, direction string, text []byte) error {
	if err := validateGoldenRows(raw, "hb-v1|"); err != nil {
		return err
	}
	lines := strings.Split(string(raw[:len(raw)-1]), "\n")
	header := strings.Split(lines[0], "|")
	if len(header) != 2 || header[0] != "hb-v1" {
		return errors.New("HarfBuzz golden header mismatch")
	}
	count, err := strconv.ParseUint(header[1], 10, 32)
	if err != nil || count == 0 || count > 4096 || uint64(len(lines)) != count+1 {
		return errors.New("HarfBuzz golden glyph count mismatch")
	}
	previousCluster := -1
	for index, line := range lines[1:] {
		fields := strings.Split(line, "|")
		if len(fields) != 6 {
			return errors.New("HarfBuzz golden glyph row shape mismatch")
		}
		glyph, err := strconv.ParseUint(fields[0], 10, 16)
		if err != nil || glyph == 0 || glyph >= 6253 {
			return errors.New("HarfBuzz golden glyph id mismatch")
		}
		cluster, err := strconv.ParseUint(fields[1], 10, 32)
		if err != nil || cluster >= uint64(len(text)) || (cluster > 0 && text[cluster]&0xc0 == 0x80) {
			return errors.New("HarfBuzz golden cluster mismatch")
		}
		if index > 0 && ((direction == "ltr" && int(cluster) < previousCluster) || (direction == "rtl" && int(cluster) > previousCluster)) {
			return errors.New("HarfBuzz golden cluster order mismatch")
		}
		previousCluster = int(cluster)
		for fieldIndex := 2; fieldIndex < len(fields); fieldIndex++ {
			value, err := strconv.ParseInt(fields[fieldIndex], 10, 32)
			if err != nil || (fieldIndex == 3 && value != 0) {
				return errors.New("HarfBuzz golden position mismatch")
			}
		}
	}
	if direction != "ltr" && direction != "rtl" {
		return errors.New("HarfBuzz golden direction mismatch")
	}
	return nil
}

func validateFreeTypeOutput(raw []byte, codepoints []string) error {
	if err := validateGoldenRows(raw, "ft-v1|"); err != nil {
		return err
	}
	lines := strings.Split(string(raw[:len(raw)-1]), "\n")
	cursor := 0
	for _, codepoint := range codepoints {
		if cursor >= len(lines) {
			return errors.New("FreeType golden glyph is absent")
		}
		header := strings.Split(lines[cursor], "|")
		cursor++
		if len(header) != 11 || header[0] != "ft-v1" || header[1] != codepoint {
			return errors.New("FreeType golden header mismatch")
		}
		glyph, err := strconv.ParseUint(header[2], 10, 16)
		if err != nil || glyph == 0 || glyph >= 6253 {
			return errors.New("FreeType golden glyph id mismatch")
		}
		for index := 3; index <= 8; index++ {
			value, err := strconv.ParseInt(header[index], 10, 32)
			if err != nil || value < -(1<<24) || value > 1<<24 {
				return errors.New("FreeType golden metric mismatch")
			}
		}
		contours, err := strconv.ParseUint(header[9], 10, 16)
		if err != nil || contours > 43 {
			return errors.New("FreeType golden contour count mismatch")
		}
		points, err := strconv.ParseUint(header[10], 10, 16)
		if err != nil || points > 852 || (contours == 0) != (points == 0) {
			return errors.New("FreeType golden point count mismatch")
		}
		previousEnd := -1
		for contour := uint64(0); contour < contours; contour++ {
			if cursor >= len(lines) {
				return errors.New("FreeType golden contour row is absent")
			}
			fields := strings.Split(lines[cursor], "|")
			cursor++
			end, parseErr := uint64(0), error(nil)
			if len(fields) == 3 {
				end, parseErr = strconv.ParseUint(fields[2], 10, 16)
			}
			if len(fields) != 3 || fields[0] != "c" || fields[1] != strconv.FormatUint(contour, 10) ||
				parseErr != nil || end >= points || int(end) <= previousEnd {
				return errors.New("FreeType golden contour row mismatch")
			}
			previousEnd = int(end)
		}
		if points > 0 && previousEnd != int(points)-1 {
			return errors.New("FreeType golden contour terminal mismatch")
		}
		for pointIndex := uint64(0); pointIndex < points; pointIndex++ {
			if cursor >= len(lines) {
				return errors.New("FreeType golden point row is absent")
			}
			fields := strings.Split(lines[cursor], "|")
			cursor++
			if len(fields) != 5 || fields[0] != "p" || fields[1] != strconv.FormatUint(pointIndex, 10) {
				return errors.New("FreeType golden point row mismatch")
			}
			for index := 2; index <= 3; index++ {
				value, err := strconv.ParseInt(fields[index], 10, 32)
				if err != nil || value < -(1<<24) || value > 1<<24 {
					return errors.New("FreeType golden point coordinate mismatch")
				}
			}
			tag, err := strconv.ParseUint(fields[4], 10, 8)
			if err != nil || tag > 2 {
				return errors.New("FreeType golden point tag mismatch")
			}
		}
	}
	if cursor != len(lines) {
		return errors.New("FreeType golden has extra rows")
	}
	return nil
}

func validateGoldenRows(raw []byte, prefix string) error {
	if len(raw) == 0 || len(raw) > 8<<20 || !bytes.HasPrefix(raw, []byte(prefix)) || raw[len(raw)-1] != '\n' ||
		bytes.IndexByte(raw, '\r') >= 0 || bytes.IndexByte(raw, 0) >= 0 {
		return errors.New("golden output encoding mismatch")
	}
	for _, row := range strings.Split(string(raw[:len(raw)-1]), "\n") {
		if row == "" {
			return errors.New("golden output empty row")
		}
		for _, field := range strings.Split(row, "|") {
			if field == "" {
				return errors.New("golden output empty field")
			}
		}
	}
	return nil
}

func validateInventory(raw []byte, count uint64, prefix string) error {
	var value struct {
		Entries []struct {
			Name   string `json:"name"`
			Type   string `json:"type"`
			Bytes  int64  `json:"bytes"`
			SHA256 string `json:"sha256,omitempty"`
			Link   string `json:"link,omitempty"`
		} `json:"entries"`
		EntryCount uint64 `json:"entry_count"`
		Prefix     string `json:"prefix"`
		Schema     string `json:"schema"`
	}
	if err := decodeCanonicalStrict(raw, &value); err != nil || value.Schema != "tetra.surface.text-tar-inventory.v1" ||
		value.EntryCount != count || uint64(len(value.Entries)) != count || value.Prefix != prefix {
		return errors.New("oracle archive inventory mismatch")
	}
	previous := ""
	for _, entry := range value.Entries {
		if entry.Name == "" || !strings.HasPrefix(entry.Name, prefix) || entry.Name <= previous || entry.Bytes < 0 {
			return errors.New("oracle inventory path order mismatch")
		}
		previous = entry.Name
		if entry.Type == "file" {
			if !validSHA256(entry.SHA256) {
				return errors.New("oracle inventory file digest mismatch")
			}
		} else if entry.Type != "directory" && entry.Type != "symlink" && entry.Type != "hardlink" {
			return errors.New("oracle inventory member type mismatch")
		}
	}
	return nil
}

func equalConformance(left, right []conformanceItem) bool {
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

func validateConformanceSource(raw []byte) error {
	if len(raw) == 0 || bytes.IndexByte(raw, '\r') >= 0 || bytes.IndexByte(raw, 0) >= 0 {
		return errors.New("conformance encoding mismatch")
	}
	rows := 0
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "@") {
			if comment := strings.IndexByte(line, '#'); comment >= 0 {
				line = strings.TrimSpace(line[:comment])
			}
			if line != "" {
				rows++
			}
		}
	}
	if rows == 0 {
		return errors.New("conformance source has no cases")
	}
	return nil
}

func decompressBounded(raw []byte, limit int64) ([]byte, error) {
	reader, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	output, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil || int64(len(output)) > limit {
		return nil, errors.New("compressed section exceeds bound")
	}
	return output, nil
}

func validateBundle(raw []byte, magic string) (map[string][]byte, error) {
	if len(magic) != 8 || len(raw) < bundleHeader || string(raw[:8]) != magic ||
		binary.LittleEndian.Uint32(raw[8:12]) != 1 || binary.LittleEndian.Uint64(raw[16:24]) != uint64(len(raw)) ||
		binary.LittleEndian.Uint64(raw[24:32]) != bundleHeader {
		return nil, errors.New("bundle header mismatch")
	}
	count := int(binary.LittleEndian.Uint32(raw[12:16]))
	dataOffset := int(binary.LittleEndian.Uint64(raw[32:40]))
	if count < 1 || count > 128 || dataOffset != align8(bundleHeader+sectionBytes*count) || dataOffset > len(raw) ||
		!allZero(raw[bundleHeader+sectionBytes*count:dataOffset]) {
		return nil, errors.New("bundle directory shape mismatch")
	}
	profileDigest, _ := hex.DecodeString(textProfileSHA)
	if !bytes.Equal(raw[40:72], profileDigest) || !allZero(raw[104:bundleHeader]) {
		return nil, errors.New("bundle profile binding mismatch")
	}
	copyForHash := append([]byte(nil), raw...)
	wantDigest := append([]byte(nil), copyForHash[72:104]...)
	clear(copyForHash[72:104])
	observedDigest := sha256.Sum256(copyForHash)
	if !bytes.Equal(wantDigest, observedDigest[:]) {
		return nil, errors.New("bundle self digest mismatch")
	}
	sections := make(map[string][]byte, count)
	previousName := ""
	previousEnd := dataOffset
	for index := 0; index < count; index++ {
		record := raw[bundleHeader+sectionBytes*index : bundleHeader+sectionBytes*(index+1)]
		nameEnd := bytes.IndexByte(record[:16], 0)
		if nameEnd < 1 || !allZero(record[nameEnd:16]) {
			return nil, errors.New("bundle section name mismatch")
		}
		name := string(record[:nameEnd])
		offset := binary.LittleEndian.Uint64(record[16:24])
		length := binary.LittleEndian.Uint64(record[24:32])
		if name <= previousName || offset&7 != 0 || offset < uint64(previousEnd) || offset > uint64(len(raw)) || length > uint64(len(raw))-offset ||
			!allZero(raw[previousEnd:int(offset)]) {
			return nil, errors.New("bundle section range mismatch")
		}
		content := raw[offset : offset+length]
		digest := sha256.Sum256(content)
		if !bytes.Equal(record[32:64], digest[:]) {
			return nil, errors.New("bundle section digest mismatch")
		}
		sections[name] = content
		previousName, previousEnd = name, int(offset+length)
	}
	if previousEnd != len(raw) {
		return nil, errors.New("bundle has trailing bytes")
	}
	return sections, nil
}

func sameSectionNames(sections map[string][]byte, want []string) bool {
	if len(sections) != len(want) {
		return false
	}
	for _, name := range want {
		if _, ok := sections[name]; !ok {
			return false
		}
	}
	return true
}

var pinnedTables = []tableIdentity{
	{Tag: "FFTM", Checksum: 0xa1f9a1d6, Bytes: 28, Offset: 332},
	{Tag: "GDEF", Checksum: 0x8eec94c3, Bytes: 658, Offset: 360, SHA256: "0a7017ecf3ae8bff4441bd6aea721fb435602240707b48592756424817f13e9b"},
	{Tag: "GPOS", Checksum: 0x5680c435, Bytes: 40586, Offset: 1020, SHA256: "0c7e4d2914e5fa09454e6fbfadb8c9f249309495563be80c94223a306a892c1b"},
	{Tag: "GSUB", Checksum: 0xc1d04059, Bytes: 5598, Offset: 41608, SHA256: "f795122722ca922dbbd0fd2589ba5b29f3dea94d1b9c7548ea296aca156fe05c"},
	{Tag: "MATH", Checksum: 0xa732387d, Bytes: 1598, Offset: 47208},
	{Tag: "OS/2", Checksum: 0x592d762d, Bytes: 86, Offset: 48808},
	{Tag: "cmap", Checksum: 0xf209532d, Bytes: 7056, Offset: 48896},
	{Tag: "cvt ", Checksum: 0x00691d39, Bytes: 510, Offset: 55952},
	{Tag: "fpgm", Checksum: 0x7134766a, Bytes: 171, Offset: 56464},
	{Tag: "gasp", Checksum: 0x00070007, Bytes: 12, Offset: 56636},
	{Tag: "glyf", Checksum: 0x07202840, Bytes: 557508, Offset: 56648},
	{Tag: "head", Checksum: 0x27594c50, Bytes: 54, Offset: 614156},
	{Tag: "hhea", Checksum: 0x0d9f1fcb, Bytes: 36, Offset: 614212},
	{Tag: "hmtx", Checksum: 0x25a2dbe7, Bytes: 24982, Offset: 614248},
	{Tag: "kern", Checksum: 0x0c99083b, Bytes: 16380, Offset: 639232, SHA256: "93682eebd3413472a4275629d6dc80afdc4d1f752756fde7fe6c079d365124e2"},
	{Tag: "loca", Checksum: 0x612061cc, Bytes: 25016, Offset: 655612},
	{Tag: "maxp", Checksum: 0x1cda0671, Bytes: 32, Offset: 680628},
	{Tag: "name", Checksum: 0x1f6f4da3, Bytes: 15624, Offset: 680660},
	{Tag: "post", Checksum: 0x49229654, Bytes: 62052, Offset: 696284},
	{Tag: "prep", Checksum: 0x3b07f100, Bytes: 1384, Offset: 758336},
}

func validateFont(font []byte) ([]tableIdentity, error) {
	if len(font) != fontBytes || digestHex(font) != fontSHA256 || binary.BigEndian.Uint32(font[:4]) != 0x00010000 ||
		binary.BigEndian.Uint16(font[4:6]) != 20 || binary.BigEndian.Uint16(font[6:8]) != 256 ||
		binary.BigEndian.Uint16(font[8:10]) != 4 || binary.BigEndian.Uint16(font[10:12]) != 64 {
		return nil, errors.New("font exact header mismatch")
	}
	result := make([]tableIdentity, 0, 20)
	previousEnd := uint32(332)
	for index, expected := range pinnedTables {
		record := font[12+16*index : 28+16*index]
		observed := tableIdentity{
			Tag: string(record[:4]), Checksum: binary.BigEndian.Uint32(record[4:8]),
			Offset: binary.BigEndian.Uint32(record[8:12]), Bytes: binary.BigEndian.Uint32(record[12:16]),
		}
		if observed.Tag != expected.Tag || observed.Checksum != expected.Checksum || observed.Offset != expected.Offset ||
			observed.Bytes != expected.Bytes || observed.Offset&3 != 0 || observed.Offset < previousEnd ||
			uint64(observed.Offset)+uint64(observed.Bytes) > uint64(len(font)) {
			return nil, errors.New("font table directory mismatch")
		}
		table := font[observed.Offset : observed.Offset+observed.Bytes]
		observed.SHA256 = digestHex(table)
		if tableChecksum(table, observed.Tag == "head") != observed.Checksum || (expected.SHA256 != "" && observed.SHA256 != expected.SHA256) {
			return nil, errors.New("font table checksum or digest mismatch")
		}
		result = append(result, observed)
		previousEnd = (observed.Offset + observed.Bytes + 3) &^ 3
	}
	var whole uint32
	for offset := 0; offset < len(font); offset += 4 {
		var word [4]byte
		copy(word[:], font[offset:minInt(offset+4, len(font))])
		whole += binary.BigEndian.Uint32(word[:])
	}
	if whole != 0xb1b0afba {
		return nil, errors.New("font whole checksum mismatch")
	}
	head := tableData(font, result, "head")
	maxp := tableData(font, result, "maxp")
	hhea := tableData(font, result, "hhea")
	loca := tableData(font, result, "loca")
	if len(head) != 54 || binary.BigEndian.Uint16(head[16:18]) != 0x001f || binary.BigEndian.Uint16(head[18:20]) != 2048 ||
		int16(binary.BigEndian.Uint16(head[50:52])) != 1 || int16(binary.BigEndian.Uint16(head[52:54])) != 0 ||
		len(maxp) != 32 || binary.BigEndian.Uint16(maxp[4:6]) != 6253 ||
		len(hhea) != 36 || binary.BigEndian.Uint16(hhea[34:36]) != 6238 || len(loca) != 6254*4 {
		return nil, errors.New("font closed table profile mismatch")
	}
	previous := uint32(0)
	for offset := 0; offset < len(loca); offset += 4 {
		current := binary.BigEndian.Uint32(loca[offset : offset+4])
		if current < previous || current > 557508 || current&1 != 0 {
			return nil, errors.New("font loca mismatch")
		}
		previous = current
	}
	if previous != 557508 {
		return nil, errors.New("font loca terminal mismatch")
	}
	return result, nil
}

func tableChecksum(data []byte, zeroAdjustment bool) uint32 {
	var sum uint32
	for offset := 0; offset < len(data); offset += 4 {
		var word [4]byte
		copy(word[:], data[offset:minInt(offset+4, len(data))])
		if zeroAdjustment && offset == 8 {
			word = [4]byte{}
		}
		sum += binary.BigEndian.Uint32(word[:])
	}
	return sum
}

func tableData(font []byte, tables []tableIdentity, tag string) []byte {
	for _, table := range tables {
		if table.Tag == tag {
			return font[table.Offset : table.Offset+table.Bytes]
		}
	}
	return nil
}

func equalTables(left, right []tableIdentity) bool {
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

var requiredRecordSizes = map[string]uint64{
	"TextProcessGovernorV1": 64, "TextDomainGovernorV1": 128, "TextDocumentHeaderV1": 256,
	"TextRopeNodeV1": 128, "TextRopeEdgeV1": 64, "TextChunkV1": 4224, "TextBlobHeaderV1": 128,
	"TextPositionV1": 24, "TextSelectionV1": 64, "TextHistoryEntryV1": 256, "TextLayoutJobV1": 256,
	"TextLayoutResultHeaderV1": 256, "TextSnapshotSectionV1": 64, "TextBidiRunV1": 32,
	"TextVisualLineV1": 48, "TextGlyphRunV1": 48, "TextGlyphInstanceV1": 24, "TextCaretStopV1": 32,
	"TextHitTestCellV1": 24, "TextLayoutDocumentEntryV1": 64, "TextSnapshotLeaseV1": 128,
	"TextReaderSlotV1": 64, "TextPublishedGenerationV1": 384, "TextSemanticReservationV1": 128,
	"TextGlyphSourceIdentityV1": 192, "TextImeTransactionV1": 256, "TextWebFormatSpanV1": 32,
	"TextImeHostCommandV1": 256, "TextA11ySnapshotHeaderV1": 192, "TextA11yNodeV1": 256,
	"TextA11yEventV1": 128, "TextA11yActionV1": 192, "TextA11yReplyV1": 160, "TextClipboardLeaseV1": 128,
}

func validatePhysicalABI(raw []byte) error {
	var value struct {
		ABIVersion              uint64 `json:"abi_version"`
		CanonicalPreimageBytes  uint64 `json:"canonical_preimage_bytes"`
		CanonicalPreimageSHA256 string `json:"canonical_preimage_sha256"`
		FontProfileSHA256       string `json:"font_profile_sha256"`
		RecordCount             uint64 `json:"record_count"`
		Records                 []struct {
			Alignment uint64   `json:"alignment"`
			Bytes     uint64   `json:"bytes"`
			Fields    []string `json:"fields"`
			Name      string   `json:"name"`
			RowSHA256 string   `json:"row_sha256"`
		} `json:"records"`
		Schema                    string `json:"schema"`
		SourceABIDescriptorSHA256 string `json:"source_abi_descriptor_sha256"`
		SourceAPIDescriptorSHA256 string `json:"source_api_descriptor_sha256"`
		TextProfileSHA256         string `json:"text_profile_sha256"`
	}
	if err := decodeCanonicalStrict(raw, &value); err != nil || value.Schema != "tetra.surface.text-editing.physical-abi.v1" ||
		value.ABIVersion != 1 || value.CanonicalPreimageBytes != 76356 || value.CanonicalPreimageSHA256 != textProfileSHA ||
		value.TextProfileSHA256 != textProfileSHA || value.FontProfileSHA256 != "62750cbd03b88d85f9551387f1bd5795ec554c0b12750f9385210fc8fde0d592" ||
		value.RecordCount != uint64(len(value.Records)) || value.SourceABIDescriptorSHA256 != "b412ff1066c0281d72b1ecee3c593d3139cfc1d784f8ce107c9327f180429a34" ||
		value.SourceAPIDescriptorSHA256 != "3902d4a27ebfbe403431cc385c5dca1104358e47b5e903b88334b9213d3bdcda" {
		return errors.New("physical ABI identity mismatch")
	}
	seen := make(map[string]bool)
	previous := ""
	for _, record := range value.Records {
		if record.Name <= previous || record.Bytes == 0 || record.Alignment == 0 || record.Alignment&(record.Alignment-1) != 0 ||
			!validSHA256(record.RowSHA256) || seen[record.Name] {
			return errors.New("physical ABI record mismatch")
		}
		previous, seen[record.Name] = record.Name, true
	}
	for name, bytes := range requiredRecordSizes {
		found := false
		for _, record := range value.Records {
			if record.Name == name && record.Bytes == bytes {
				found = true
			}
		}
		if !found {
			return errors.New("required physical ABI record is absent")
		}
	}
	return nil
}

func validateWebABI(raw []byte) error {
	var value struct {
		ABIVersion              uint64   `json:"abi_version"`
		Alignment               uint64   `json:"alignment"`
		CanonicalPreimageBytes  uint64   `json:"canonical_preimage_bytes"`
		CanonicalPreimageSHA256 string   `json:"canonical_preimage_sha256"`
		Fields                  []string `json:"fields"`
		HeaderBytes             uint64   `json:"header_bytes"`
		HeaderRowSHA256         string   `json:"header_row_sha256"`
		MaxIMEBytes             uint64   `json:"max_ime_bytes"`
		MaxNodes                uint64   `json:"max_nodes"`
		MaxSnapshotBytes        uint64   `json:"max_snapshot_bytes"`
		MaxUTF16Units           uint64   `json:"max_utf16_units"`
		Schema                  string   `json:"schema"`
		TextProfileSHA256       string   `json:"text_profile_sha256"`
	}
	if err := decodeCanonicalStrict(raw, &value); err != nil || value.Schema != "tetra.surface.web-semantic-mirror.physical-abi.v1" ||
		value.ABIVersion != 1 || value.Alignment != 64 || value.HeaderBytes != 320 || value.MaxIMEBytes != 3840 ||
		value.MaxNodes != 64 || value.MaxSnapshotBytes != 1048576 || value.MaxUTF16Units != 1048576 ||
		value.CanonicalPreimageBytes != 5280 || value.CanonicalPreimageSHA256 != "59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c" ||
		value.TextProfileSHA256 != textProfileSHA || !validSHA256(value.HeaderRowSHA256) || len(value.Fields) < 8 {
		return errors.New("Web mirror ABI mismatch")
	}
	return nil
}

func validateA11Profile(raw []byte) error {
	var value struct {
		CapabilityID string `json:"capability_id"`
		Immutable    bool   `json:"immutable"`
		ProfileID    string `json:"profile_id"`
		Schema       string `json:"schema"`
		SourceRows   []struct {
			Kind string `json:"kind"`
			Row  string `json:"row"`
		} `json:"source_rows"`
		TextProfileSHA256 string `json:"text_profile_sha256"`
	}
	if err := decodeCanonicalStrict(raw, &value); err != nil || value.Schema != "tetra.surface.a11-text-ime-environment-profile.v1" ||
		value.CapabilityID != "CAP-A11-TEXT-SWAY19-V1" || value.ProfileID != "A11-TEXT-SWAY19-v1" || !value.Immutable ||
		value.TextProfileSHA256 != textProfileSHA || len(value.SourceRows) != 8 {
		return errors.New("A11 profile mismatch")
	}
	want := map[string]bool{"a11_text_profile": true, "a11_text_receipt_rule": true, "sway": true, "wlroots": true,
		"wayland_protocols": true, "wayland_text_input_v3_xml": true, "sway_server_c": true, "wlroots_text_input_v3_c": true}
	for _, row := range value.SourceRows {
		if !want[row.Kind] || !strings.HasPrefix(row.Row, row.Kind+"|") {
			return errors.New("A11 source row mismatch")
		}
		delete(want, row.Kind)
	}
	if len(want) != 0 {
		return errors.New("A11 source row closure mismatch")
	}
	return nil
}

func validateRuntimeSource(raw []byte) error {
	parsed, err := parser.ParseFile(token.NewFileSet(), "surface_text_v1.go", raw, parser.AllErrors)
	if err != nil || parsed.Name.Name != "runtimeabi" || len(parsed.Imports) != 0 {
		return errors.New("runtime ABI Go source mismatch")
	}
	lower := strings.ToLower(string(raw))
	for _, forbidden := range []string{"harfbuzz", "freetype", "fontconfig", "pango", "icu", "dlopen", "cgo", "/usr/share/fonts"} {
		if strings.Contains(lower, forbidden) {
			return fmt.Errorf("runtime source contains forbidden dependency %q", forbidden)
		}
	}
	constants := make(map[string]string)
	ast.Inspect(parsed, func(node ast.Node) bool {
		declaration, ok := node.(*ast.ValueSpec)
		if !ok || len(declaration.Names) != len(declaration.Values) {
			return true
		}
		for index, name := range declaration.Names {
			if literal, ok := declaration.Values[index].(*ast.BasicLit); ok {
				constants[name.Name] = strings.Trim(literal.Value, "\"")
			}
		}
		return true
	})
	if constants["SurfaceTextProfileSHA256V1"] != textProfileSHA || constants["SurfaceTextABIVersionV1"] != "1" ||
		constants["SurfaceTextSourceAPISHA256V1"] != "3902d4a27ebfbe403431cc385c5dca1104358e47b5e903b88334b9213d3bdcda" ||
		constants["SurfaceTextSourceABISHA256V1"] != "b412ff1066c0281d72b1ecee3c593d3139cfc1d784f8ce107c9327f180429a34" {
		return errors.New("runtime ABI constants mismatch")
	}
	return nil
}

func runNegativeFixtures(inputs validationInputs) (int, error) {
	root, err := repositoryRoot()
	if err != nil {
		return 0, err
	}
	lockRaw, err := readRegularBounded(filepath.Join(root, lockPath), 64<<10)
	if err != nil {
		return 0, err
	}
	type fixture struct {
		name string
		run  func() error
	}
	mutateByte := func(raw []byte, offset int) []byte {
		candidate := append([]byte(nil), raw...)
		candidate[offset] ^= 1
		return candidate
	}
	fixtures := []fixture{
		{"unicode-header", func() error { return validateUnicodeBundle(mutateByte(inputs.Unicode, 0)) }},
		{"unicode-section", func() error { return validateUnicodeBundle(mutateByte(inputs.Unicode, len(inputs.Unicode)-1)) }},
		{"oracle-section", func() error {
			return validateOracleBundle(mutateByte(inputs.Oracle, len(inputs.Oracle)-1), inputs.OracleMeta)
		}},
		{"oracle-harfbuzz-golden", func() error {
			candidate, section, err := mutateBundleSection(inputs.Oracle, "hbgolden")
			if err != nil {
				return err
			}
			metadata := inputs.OracleMeta
			metadata.BundleSHA256 = digestHex(candidate)
			metadata.HarfBuzzGolden = identity{Bytes: uint64(len(section)), SHA256: digestHex(section)}
			return validateOracleBundle(candidate, metadata)
		}},
		{"oracle-freetype-golden", func() error {
			candidate, section, err := mutateBundleSection(inputs.Oracle, "ftgolden")
			if err != nil {
				return err
			}
			metadata := inputs.OracleMeta
			metadata.BundleSHA256 = digestHex(candidate)
			metadata.FreeTypeGolden = identity{Bytes: uint64(len(section)), SHA256: digestHex(section)}
			return validateOracleBundle(candidate, metadata)
		}},
		{"font-directory", func() error { _, err := validateFont(mutateByte(inputs.Font, 12)); return err }},
		{"font-cmap", func() error { _, err := validateFont(mutateByte(inputs.Font, 48896)); return err }},
		{"font-gdef", func() error { _, err := validateFont(mutateByte(inputs.Font, 360)); return err }},
		{"font-gsub-lookup", func() error { _, err := validateFont(mutateByte(inputs.Font, 41608)); return err }},
		{"font-gpos-feature", func() error { _, err := validateFont(mutateByte(inputs.Font, 1020)); return err }},
		{"physical-abi", func() error {
			return validatePhysicalABI(bytes.Replace(inputs.PhysicalABI, []byte("physical-abi.v1"), []byte("physical-abi.v2"), 1))
		}},
		{"web-abi", func() error {
			return validateWebABI(bytes.Replace(inputs.WebABI, []byte("physical-abi.v1"), []byte("physical-abi.v2"), 1))
		}},
		{"a11-profile", func() error {
			return validateA11Profile(bytes.Replace(inputs.A11Profile, []byte("environment-profile.v1"), []byte("environment-profile.v2"), 1))
		}},
		{"runtime-link", func() error {
			return validateRuntimeSource(append(append([]byte(nil), inputs.RuntimeSource...), []byte("\n// harfbuzz runtime load\n")...))
		}},
		{"profile-noncanonical", func() error {
			candidate := append(append([]byte(nil), inputs.ProfileRaw...), '\n')
			var value textProfile
			return decodeCanonicalStrict(candidate, &value)
		}},
		{"profile-lookup-manifest", func() error {
			candidate := inputs.Profile
			candidate.Font.LookupManifest = mutateByte(inputs.Profile.Font.LookupManifest, len(inputs.Profile.Font.LookupManifest)-1)
			return validateTextProfile(candidate, lockRaw)
		}},
		{"profile-page-order", func() error {
			candidate := inputs.Profile
			candidate.Sources = append([]sourceIdentity(nil), inputs.Profile.Sources...)
			first := -1
			for index, source := range candidate.Sources {
				if strings.HasPrefix(source.Path, "opentype/") {
					if first < 0 {
						first = index
					} else {
						candidate.Sources[first], candidate.Sources[index] = candidate.Sources[index], candidate.Sources[first]
						break
					}
				}
			}
			return validateTextProfile(candidate, lockRaw)
		}},
	}
	for _, fixture := range fixtures {
		if err := fixture.run(); err == nil {
			return 0, fmt.Errorf("negative fixture %s was accepted", fixture.name)
		}
	}
	return len(fixtures), nil
}

func mutateBundleSection(raw []byte, sectionName string) ([]byte, []byte, error) {
	if len(raw) < bundleHeader {
		return nil, nil, errors.New("mutation fixture bundle is truncated")
	}
	count := int(binary.LittleEndian.Uint32(raw[12:16]))
	if count < 1 || count > 128 || len(raw) < bundleHeader+sectionBytes*count {
		return nil, nil, errors.New("mutation fixture directory is invalid")
	}
	candidate := append([]byte(nil), raw...)
	for index := 0; index < count; index++ {
		record := candidate[bundleHeader+sectionBytes*index : bundleHeader+sectionBytes*(index+1)]
		nameEnd := bytes.IndexByte(record[:16], 0)
		if nameEnd < 1 || string(record[:nameEnd]) != sectionName {
			continue
		}
		offset := binary.LittleEndian.Uint64(record[16:24])
		length := binary.LittleEndian.Uint64(record[24:32])
		if length == 0 || offset > uint64(len(candidate)) || length > uint64(len(candidate))-offset {
			return nil, nil, errors.New("mutation fixture section range is invalid")
		}
		candidate[offset+length-1] ^= 1
		section := candidate[offset : offset+length]
		digest := sha256.Sum256(section)
		copy(record[32:64], digest[:])
		clear(candidate[72:104])
		self := sha256.Sum256(candidate)
		copy(candidate[72:104], self[:])
		return candidate, append([]byte(nil), section...), nil
	}
	return nil, nil, fmt.Errorf("mutation fixture section %s is absent", sectionName)
}

func decodeCanonicalStrict(raw []byte, destination any) error {
	if len(raw) == 0 || bytes.IndexByte(raw, '\r') >= 0 || bytes.HasSuffix(raw, []byte{'\n'}) {
		return errors.New("JSON encoding is not canonical")
	}
	if err := rejectDuplicateKeys(raw); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("trailing JSON value")
	}
	canonical, err := canonicalJSON(destination)
	if err != nil || !bytes.Equal(raw, canonical) {
		return errors.New("JSON is not the canonical representation")
	}
	return nil
}

func rejectDuplicateKeys(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	first, err := decoder.Token()
	if err != nil {
		return err
	}
	if err := consumeJSONValue(decoder, first); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("trailing JSON token")
		}
		return err
	}
	return nil
}

func consumeJSONValue(decoder *json.Decoder, tokenValue json.Token) error {
	delimiter, isDelimiter := tokenValue.(json.Delim)
	if !isDelimiter {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]bool)
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok || seen[key] {
				return errors.New("duplicate or invalid JSON object key")
			}
			seen[key] = true
			value, err := decoder.Token()
			if err != nil {
				return err
			}
			if err := consumeJSONValue(decoder, value); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim('}') {
			return errors.New("invalid JSON object close")
		}
	case '[':
		for decoder.More() {
			value, err := decoder.Token()
			if err != nil {
				return err
			}
			if err := consumeJSONValue(decoder, value); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim(']') {
			return errors.New("invalid JSON array close")
		}
	default:
		return errors.New("unexpected JSON delimiter")
	}
	return nil
}

func readRegularBounded(filename string, limit int64) ([]byte, error) {
	info, err := os.Lstat(filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 0 || info.Size() > limit {
		return nil, errors.New("path is not a bounded regular file")
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("file identity changed during open")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return nil, errors.New("file changed during read")
	}
	return raw, nil
}

func canonicalJSON(value any) ([]byte, error) {
	intermediate, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(intermediate))
	decoder.UseNumber()
	var generic any
	if err := decoder.Decode(&generic); err != nil {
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

func validRelativePath(value string) bool {
	if value == "" || filepath.IsAbs(value) || strings.Contains(value, "\\") || strings.ContainsRune(value, 0) ||
		filepath.ToSlash(filepath.Clean(value)) != value || value == "." {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func validSHA256(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func digestHex(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func equalStrings(left, right []string) bool {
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

func allZero(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func align8(value int) int { return (value + 7) &^ 7 }

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

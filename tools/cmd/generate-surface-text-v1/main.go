package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
)

const (
	lockBytes  = 12087
	lockSHA256 = "f8090870b906638e461e36c76d457b27cf146d44ab21cfeddac5930cfcb23444"
	lockID     = "e79120bb115ce9a89ac1a22913fe5e6fa57df2c0e406793d0b41313bc3addcdf"

	textArchitecturePath  = "docs/architecture/surface_text_editing_v1.md"
	textArchitectureBytes = 266907
	textArchitectureSHA   = "ddbbd42ed4fa31f0cfb80d48778a2d4bd89f011aeba9f36a75ba8b2254cd4322"
	textPreimageSelector  = "tetra.surface.text-editing.v1"
	textPreimageBytes     = 76356
	textSourceProfileSHA  = "32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c"
	textProfileSHA        = "e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0"

	digestSuccessorPath  = "docs/architecture/shared_runtime_digest_cascade_authority_successor_v1.md"
	digestSuccessorBytes = 6940
	digestSuccessorSHA   = "11fa7e1efbeaad446d8646474f32cc3a09c7a6c7675c56ff59cb72bafd1c1ebf"

	webArchitecturePath  = "docs/architecture/surface_web_semantic_mirror_v1.md"
	webArchitectureBytes = 31280
	webArchitectureSHA   = "d025ae1cf0c010511deaeda5d3db19bc36a383e791780e154bf84b76d189a713"
	webPreimageSelector  = "schema=tetra.surface.web-semantic-mirror.v1"
	webPreimageBytes     = 5280
	webPreimageSHA       = "59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c"

	unicodeManifestBytes = 1704
	unicodeManifestSHA   = "32fbfc76a7d2b564e4da2612d5d4e4b3c7051a662d2389bb13130c36e71247e4"
	fontBytes            = 759720
	fontSHA256           = "ae7b7855e115a5966d8b1b3f80f254ccc117ec86f9965e202ee2940453837280"
	fontProfileBytes     = 2890
	fontProfileSHA       = "62750cbd03b88d85f9551387f1bd5795ec554c0b12750f9385210fc8fde0d592"

	unicodeMagic = "TETRAU17"
	oracleMagic  = "TETRAOR1"
	bundleHeader = 128
	sectionBytes = 64
	maxRawFile   = 64 << 20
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

type byteIdentity struct {
	Path   string `json:"path"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type semanticLock struct {
	Schema     string `json:"schema"`
	Version    uint64 `json:"version"`
	DecisionID string `json:"decision_id"`
	LockID     string `json:"lock_id"`
	Authority  struct {
		DecisionID              string `json:"decision_id"`
		Path                    string `json:"path"`
		Bytes                   uint64 `json:"bytes"`
		SHA256                  string `json:"sha256"`
		CanonicalPreimageBytes  uint64 `json:"canonical_preimage_bytes"`
		CanonicalPreimageSHA256 string `json:"canonical_preimage_sha256"`
	} `json:"authority"`
	Unicode struct {
		Version                string         `json:"version"`
		AcquisitionRoot        string         `json:"acquisition_root"`
		ManifestBytes          uint64         `json:"manifest_bytes"`
		ManifestFormat         string         `json:"manifest_format"`
		ManifestSHA256         string         `json:"manifest_sha256"`
		NormalizationPolicy    string         `json:"normalization_policy"`
		RedirectOriginPolicy   string         `json:"redirect_origin_policy"`
		RuntimeAuthorityPolicy string         `json:"runtime_authority_policy"`
		Files                  []byteIdentity `json:"files"`
	} `json:"unicode"`
	Font struct {
		Package struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			URL     string `json:"url"`
			Bytes   uint64 `json:"bytes"`
			SHA256  string `json:"sha256"`
		} `json:"package"`
		RuntimeFont struct {
			Name        string `json:"name"`
			ArchivePath string `json:"archive_path"`
			Bytes       uint64 `json:"bytes"`
			SHA256      string `json:"sha256"`
		} `json:"runtime_font"`
		Tables        []byteIdentity `json:"tables"`
		LayoutProfile struct {
			Descriptor string `json:"descriptor"`
			Rows       uint64 `json:"rows"`
			Bytes      uint64 `json:"bytes"`
			SHA256     string `json:"sha256"`
		} `json:"layout_profile"`
		Policy string `json:"policy"`
	} `json:"font"`
	OpenType struct {
		Version          string `json:"version"`
		SourcePathPrefix string `json:"source_path_prefix"`
		SourceURLPrefix  string `json:"source_url_prefix"`
		Transport        string `json:"transport"`
		Manifest         struct {
			Name           string `json:"name"`
			Bytes          uint64 `json:"bytes"`
			SHA256         string `json:"sha256"`
			PageCount      uint64 `json:"page_count"`
			PageBytesTotal uint64 `json:"page_bytes_total"`
		} `json:"manifest"`
		Pages []struct {
			Path       string `json:"path"`
			SourcePath string `json:"source_path"`
			URL        string `json:"url"`
			Commit     string `json:"commit"`
			Bytes      uint64 `json:"bytes"`
			SHA256     string `json:"sha256"`
		} `json:"pages"`
	} `json:"opentype"`
	OfflineOracles []struct {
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
	} `json:"offline_oracles"`
	PlatformProtocols struct {
		Wayland struct {
			Version string `json:"version"`
			Commit  string `json:"commit"`
			Path    string `json:"path"`
			Bytes   uint64 `json:"bytes"`
			SHA256  string `json:"sha256"`
		} `json:"wayland"`
		LinuxIME struct {
			Profile    string   `json:"profile"`
			Capability string   `json:"capability"`
			Sway       linuxPin `json:"sway"`
			Wlroots    linuxPin `json:"wlroots"`
		} `json:"linux_ime"`
		Web struct {
			Revision string `json:"revision"`
			Spec     struct {
				Path   string `json:"path"`
				URL    string `json:"url"`
				Bytes  uint64 `json:"bytes"`
				SHA256 string `json:"sha256"`
			} `json:"spec"`
			Rejected struct {
				Path   string `json:"path"`
				Bytes  uint64 `json:"bytes"`
				SHA256 string `json:"sha256"`
			} `json:"rejected_stale_source"`
			Chromium struct {
				Tag     string         `json:"tag"`
				Commit  string         `json:"commit"`
				Sources []byteIdentity `json:"sources"`
			} `json:"chromium"`
			Browser struct {
				Product            string `json:"product"`
				Version            string `json:"version"`
				Revision           uint64 `json:"revision"`
				LinuxArchiveSHA256 string `json:"linux_x64_archive_sha256"`
			} `json:"browser"`
		} `json:"web"`
	} `json:"platform_protocols"`
}

type linuxPin struct {
	Version       string       `json:"version"`
	Commit        string       `json:"commit"`
	ArchiveBytes  uint64       `json:"archive_bytes"`
	ArchiveSHA256 string       `json:"archive_sha256"`
	Source        byteIdentity `json:"source"`
}

type acquisitionManifest struct {
	Schema  string             `json:"schema"`
	LockID  string             `json:"lock_id"`
	Entries []acquisitionEntry `json:"entries"`
}

type acquisitionEntry struct {
	Path            string   `json:"path"`
	RequestURL      string   `json:"request_url"`
	Redirects       []string `json:"redirects"`
	FinalURL        string   `json:"final_url"`
	HTTPStatus      uint64   `json:"http_status"`
	ContentType     string   `json:"content_type"`
	Representation  string   `json:"representation"`
	ImmutableClaims []string `json:"immutable_claims"`
	Bytes           uint64   `json:"bytes"`
	SHA256          string   `json:"sha256"`
}

type sourceSpec struct {
	Path            string
	RequestURL      string
	FinalURL        string
	Bytes           uint64
	SHA256          string
	ContentType     string
	Representation  string
	ImmutableClaims []string
	Redirects       []string
	URLPolicy       string
}

type verifiedInputs struct {
	Sources                   map[string][]byte
	UnicodeManifest           []byte
	OpenTypeManifest          []byte
	Font                      []byte
	FontDirectory             []fontTable
	FontLayoutManifest        []byte
	ArchiveInventories        map[string][]byte
	AcquisitionManifestSHA256 string
	TextPreimage              []byte
	WebPreimage               []byte
}

type fontTable struct {
	Tag      string `json:"tag"`
	Checksum uint32 `json:"checksum"`
	Offset   uint32 `json:"offset"`
	Bytes    uint32 `json:"bytes"`
	SHA256   string `json:"sha256"`
}

type generatedOutput struct {
	Path string
	Data []byte
	Mode fs.FileMode
}

func main() {
	var lockPath, rawRoot, out, oracleOut string
	flag.StringVar(&lockPath, "lock", "", "canonical text semantic input lock")
	flag.StringVar(&rawRoot, "raw-root", "", "verified raw acquisition root")
	flag.StringVar(&out, "out", "", "generated runtime text asset directory")
	flag.StringVar(&oracleOut, "oracle-out", "", "generated offline oracle directory")
	flag.Parse()
	if lockPath == "" || rawRoot == "" || out == "" || oracleOut == "" || flag.NArg() != 0 {
		fail(errors.New("--lock, --raw-root, --out, and --oracle-out are required"))
	}
	if err := generate(lockPath, rawRoot, out, oracleOut); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "generate-surface-text-v1: %v\n", err)
	os.Exit(1)
}

func generate(lockPath, rawRoot, out, oracleOut string) error {
	repoRoot, err := repositoryRoot()
	if err != nil {
		return err
	}
	lock, err := readSemanticLock(lockPath)
	if err != nil {
		return err
	}
	wantOut := filepath.Join(repoRoot, "compiler/internal/surfaceassets/text")
	wantOracleOut := filepath.Join(repoRoot, "compiler/tests/surface/testdata/text_v1")
	absOut, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	absOracleOut, err := filepath.Abs(oracleOut)
	if err != nil {
		return err
	}
	if filepath.Clean(absOut) != wantOut || filepath.Clean(absOracleOut) != wantOracleOut {
		return errors.New("output directories do not match the V1-076A ownership contract")
	}
	out, oracleOut = wantOut, wantOracleOut
	inputs, err := verifyInputs(repoRoot, rawRoot, lock)
	if err != nil {
		return err
	}
	unicodeBundle, err := buildUnicodeBundle(lock, inputs)
	if err != nil {
		return err
	}
	oracleBundle, oracleManifest, err := buildOracleBundle(lock, inputs)
	if err != nil {
		return err
	}
	profile, err := buildTextProfile(lock, inputs, unicodeBundle, oracleBundle)
	if err != nil {
		return err
	}
	physicalABI, webABI, a11Profile, runtimeSource, err := buildContractOutputs(lock, inputs)
	if err != nil {
		return err
	}
	outputs := []generatedOutput{
		{filepath.Join(out, "unicode17_v1.bin"), unicodeBundle, 0o644},
		{filepath.Join(out, "dejavu_sans_v1.ttf"), inputs.Font, 0o644},
		{filepath.Join(out, "text-profile.v1.json"), profile, 0o644},
		{filepath.Join(oracleOut, "oracle.v1.bin"), oracleBundle, 0o644},
		{filepath.Join(oracleOut, "manifest.v1.json"), oracleManifest, 0o644},
		{
			filepath.Join(repoRoot, "compiler/internal/runtimeabi/surface_text_v1.go"),
			runtimeSource,
			0o644,
		},
		{
			filepath.Join(repoRoot, "docs/contracts/surface/text-editing-physical-abi.v1.json"),
			physicalABI,
			0o644,
		},
		{
			filepath.Join(
				repoRoot,
				"docs/contracts/surface/web-semantic-mirror-physical-abi.v1.json",
			),
			webABI,
			0o644,
		},
		{
			filepath.Join(
				repoRoot,
				"docs/contracts/surface/a11-text-ime-environment-profile.v1.json",
			),
			a11Profile,
			0o644,
		},
	}
	if err := publishTransaction(repoRoot, outputs); err != nil {
		return err
	}
	fmt.Printf("text_profile_sha256=%s unicode_bundle_sha256=%s oracle_bundle_sha256=%s\n",
		textProfileSHA, digestHex(unicodeBundle), digestHex(oracleBundle))
	return nil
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

func readSemanticLock(filename string) (semanticLock, error) {
	raw, err := readRegularBounded(filename, 64<<10)
	if err != nil {
		return semanticLock{}, fmt.Errorf("read lock: %w", err)
	}
	if len(raw) != lockBytes || digestHex(raw) != lockSHA256 {
		return semanticLock{}, errors.New("lock exact byte identity mismatch")
	}
	var lock semanticLock
	if err := strictjson.Decode(raw, &lock, strictjson.DefaultLimits()); err != nil {
		return semanticLock{}, fmt.Errorf("decode lock: %w", err)
	}
	if lock.Schema != "tetra.surface.text-semantic-input-lock.v1" || lock.Version != 1 ||
		lock.DecisionID != "TD-010" || lock.LockID != lockID ||
		lock.Authority.DecisionID != "TD-007-T" || lock.Authority.Path != textArchitecturePath || lock.Authority.Bytes != textArchitectureBytes ||
		lock.Authority.SHA256 != textArchitectureSHA || lock.Authority.CanonicalPreimageBytes != textPreimageBytes ||
		lock.Authority.CanonicalPreimageSHA256 != textSourceProfileSHA || lock.Unicode.Version != "17.0.0" ||
		lock.Unicode.ManifestBytes != unicodeManifestBytes || lock.Unicode.ManifestSHA256 != unicodeManifestSHA ||
		lock.Unicode.ManifestFormat != "relative_path_pipe_decimal_bytes_pipe_lowercase_sha256_lf_sorted_bytewise" ||
		lock.Unicode.NormalizationPolicy != "raw_exact_bytes_no_newline_encoding_comment_or_archive_transformation" ||
		lock.Unicode.RedirectOriginPolicy != "https_only_unicode.org" ||
		lock.Unicode.RuntimeAuthorityPolicy != "generated_tables_plus_complete_manifest_no_OS_or_ICU_tables" ||
		len(lock.Unicode.Files) != 18 || lock.Font.RuntimeFont.Bytes != fontBytes ||
		lock.Font.RuntimeFont.SHA256 != fontSHA256 || lock.Font.LayoutProfile.Rows != 14 ||
		lock.Font.LayoutProfile.Bytes != fontProfileBytes || lock.Font.LayoutProfile.SHA256 != fontProfileSHA ||
		lock.OpenType.Version != "1.9.1" || lock.OpenType.SourcePathPrefix != "typographydocs/opentype/spec/" ||
		lock.OpenType.SourceURLPrefix != "https://learn.microsoft.com/en-us/typography/opentype/spec/" ||
		lock.OpenType.Transport != "Microsoft Learn text/markdown; charset=utf-8 raw HTTP 200 bytes" ||
		len(
			lock.OpenType.Pages,
		) != 14 || lock.OpenType.Manifest.PageCount != 14 || len(lock.OfflineOracles) != 2 {
		return semanticLock{}, errors.New("lock semantic identity mismatch")
	}
	return lock, nil
}

func verifyInputs(repoRoot, rawRoot string, lock semanticLock) (verifiedInputs, error) {
	rawRoot, err := cleanDirectory(rawRoot)
	if err != nil {
		return verifiedInputs{}, fmt.Errorf("raw root: %w", err)
	}
	textDocument, err := readRegularBounded(filepath.Join(repoRoot, textArchitecturePath), 1<<20)
	if err != nil || len(textDocument) != textArchitectureBytes ||
		digestHex(textDocument) != textArchitectureSHA {
		return verifiedInputs{}, errors.New("text architecture authority mismatch")
	}
	textSourcePreimage, err := extractPreimage(textDocument, textPreimageSelector)
	if err != nil || len(textSourcePreimage) != textPreimageBytes ||
		digestHex(textSourcePreimage) != textSourceProfileSHA {
		return verifiedInputs{}, errors.New("text source canonical preimage mismatch")
	}
	successorDocument, err := readRegularBounded(
		filepath.Join(repoRoot, digestSuccessorPath),
		64<<10,
	)
	if err != nil {
		return verifiedInputs{}, errors.New("shared digest successor authority mismatch")
	}
	textPreimage, err := projectTextPreimage(textSourcePreimage, successorDocument)
	if err != nil {
		return verifiedInputs{}, err
	}
	webDocument, err := readRegularBounded(filepath.Join(repoRoot, webArchitecturePath), 1<<20)
	if err != nil || len(webDocument) != webArchitectureBytes ||
		digestHex(webDocument) != webArchitectureSHA {
		return verifiedInputs{}, errors.New("web architecture authority mismatch")
	}
	webPreimage, err := extractPreimage(webDocument, webPreimageSelector)
	if err != nil || len(webPreimage) != webPreimageBytes ||
		digestHex(webPreimage) != webPreimageSHA {
		return verifiedInputs{}, errors.New("web canonical preimage mismatch")
	}

	specs, err := sourceSpecifications(lock)
	if err != nil {
		return verifiedInputs{}, err
	}
	if err := verifyRawTreeClosure(rawRoot, specs); err != nil {
		return verifiedInputs{}, err
	}
	manifestRaw, err := readRegularBounded(filepath.Join(rawRoot, "acquisition.v1.json"), 1<<20)
	if err != nil {
		return verifiedInputs{}, fmt.Errorf("read acquisition manifest: %w", err)
	}
	var manifest acquisitionManifest
	if err := strictjson.Decode(
		manifestRaw, &manifest, strictjson.DefaultLimits(),
	); err != nil {
		return verifiedInputs{}, fmt.Errorf("decode acquisition manifest: %w", err)
	}
	canonical, err := canonicalJSON(manifest)
	if err != nil || !bytes.Equal(manifestRaw, canonical) {
		return verifiedInputs{}, errors.New("acquisition manifest is not canonical JSON")
	}
	if manifest.Schema != "tetra.surface.text-raw-acquisition.v1" || manifest.LockID != lockID ||
		len(manifest.Entries) != len(specs) {
		return verifiedInputs{}, errors.New("acquisition manifest identity or entry count mismatch")
	}
	entries := make(map[string]acquisitionEntry, len(manifest.Entries))
	last := ""
	for _, entry := range manifest.Entries {
		if !validRelativePath(entry.Path) || entry.Path <= last {
			return verifiedInputs{}, errors.New(
				"acquisition entries are not unique bytewise path order",
			)
		}
		last = entry.Path
		entries[entry.Path] = entry
	}
	sources := make(map[string][]byte, len(specs))
	for _, spec := range specs {
		entry, ok := entries[spec.Path]
		if !ok {
			return verifiedInputs{}, fmt.Errorf("acquisition entry %s is absent", spec.Path)
		}
		if err := verifyAcquisitionEntry(entry, spec); err != nil {
			return verifiedInputs{}, err
		}
		filename, err := safeJoin(rawRoot, spec.Path)
		if err != nil {
			return verifiedInputs{}, err
		}
		data, err := readRegularBounded(filename, maxRawFile)
		if err != nil {
			return verifiedInputs{}, fmt.Errorf("read %s: %w", spec.Path, err)
		}
		if uint64(len(data)) != spec.Bytes || digestHex(data) != spec.SHA256 ||
			entry.Bytes != spec.Bytes ||
			entry.SHA256 != spec.SHA256 {
			return verifiedInputs{}, fmt.Errorf("source %s byte identity mismatch", spec.Path)
		}
		sources[spec.Path] = data
	}
	unicodeManifest := unicodeManifest(lock.Unicode.Files)
	if len(unicodeManifest) != unicodeManifestBytes ||
		digestHex(unicodeManifest) != unicodeManifestSHA {
		return verifiedInputs{}, errors.New("Unicode source manifest mismatch")
	}
	openTypeManifest := openTypeManifestBytes(lock)
	manifestPath, err := safeJoin(rawRoot, "opentype/1.9.1/manifest.v1")
	if err != nil {
		return verifiedInputs{}, err
	}
	observedOpenTypeManifest, err := readRegularBounded(manifestPath, 16<<10)
	if err != nil || !bytes.Equal(observedOpenTypeManifest, openTypeManifest) ||
		len(
			openTypeManifest,
		) != int(
			lock.OpenType.Manifest.Bytes,
		) || digestHex(openTypeManifest) != lock.OpenType.Manifest.SHA256 {
		return verifiedInputs{}, errors.New("OpenType source manifest mismatch")
	}
	font, err := extractFontFromDeb(sources["font/fonts-dejavu-core_2.37-8_all.deb"])
	if err != nil {
		return verifiedInputs{}, err
	}
	fontDirectory, fontLayoutManifest, err := validatePinnedFont(font, lock)
	if err != nil {
		return verifiedInputs{}, err
	}
	archiveInventories, err := verifyArchiveInputs(lock, sources)
	if err != nil {
		return verifiedInputs{}, err
	}
	return verifiedInputs{
		Sources: sources, UnicodeManifest: unicodeManifest,
		OpenTypeManifest: openTypeManifest, Font: font,
		FontDirectory: fontDirectory, FontLayoutManifest: fontLayoutManifest,
		ArchiveInventories:        archiveInventories,
		AcquisitionManifestSHA256: digestHex(manifestRaw), TextPreimage: textPreimage,
		WebPreimage: webPreimage,
	}, nil
}

func verifyRawTreeClosure(rawRoot string, specs []sourceSpec) error {
	allowedFiles := map[string]bool{
		"acquisition.v1.json":        true,
		"opentype/1.9.1/manifest.v1": true,
	}
	allowedDirectories := map[string]bool{".": true}
	for _, spec := range specs {
		allowedFiles[spec.Path] = true
		current := path.Dir(spec.Path)
		for current != "." {
			allowedDirectories[current] = true
			current = path.Dir(current)
		}
	}
	allowedDirectories["opentype"] = true
	allowedDirectories["opentype/1.9.1"] = true
	seenFiles := make(map[string]bool, len(allowedFiles))
	err := filepath.WalkDir(rawRoot, func(filename string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(rawRoot, filename)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("raw input path %s is a symlink", relative)
		}
		if entry.IsDir() {
			if !allowedDirectories[relative] {
				return fmt.Errorf("unexpected raw input directory %s", relative)
			}
			return nil
		}
		if !info.Mode().IsRegular() || !allowedFiles[relative] || seenFiles[relative] {
			return fmt.Errorf("unexpected raw input file %s", relative)
		}
		seenFiles[relative] = true
		return nil
	})
	if err != nil {
		return err
	}
	if len(seenFiles) != len(allowedFiles) {
		return errors.New("raw input tree is incomplete")
	}
	return nil
}

func sourceSpecifications(lock semanticLock) ([]sourceSpec, error) {
	var specs []sourceSpec
	for _, file := range lock.Unicode.Files {
		if !validRelativePath(file.Path) {
			return nil, errors.New("invalid Unicode lock path")
		}
		request := lock.Unicode.AcquisitionRoot + file.Path
		specs = append(specs, sourceSpec{
			Path: "unicode/17.0.0/" + file.Path, RequestURL: request,
			FinalURL: request, Bytes: file.Bytes, SHA256: file.SHA256,
			Representation: "RAW_HTTP_BODY", URLPolicy: "unicode",
		})
	}
	specs = append(specs, sourceSpec{
		Path:       "font/fonts-dejavu-core_2.37-8_all.deb",
		RequestURL: lock.Font.Package.URL, FinalURL: lock.Font.Package.URL,
		Bytes: lock.Font.Package.Bytes, SHA256: lock.Font.Package.SHA256,
		Representation: "RAW_HTTP_BODY", URLPolicy: "exact",
	})
	for _, page := range lock.OpenType.Pages {
		specs = append(specs, sourceSpec{
			Path:       "opentype/1.9.1/" + page.Path,
			RequestURL: page.URL, FinalURL: page.URL, Bytes: page.Bytes,
			SHA256: page.SHA256, ContentType: "text/markdown; charset=utf-8",
			Representation: "RAW_HTTP_BODY",
			ImmutableClaims: []string{
				"git_commit_id=" + page.Commit,
				"source_path=" + page.SourcePath,
			},
			URLPolicy: "exact",
		})
	}
	for _, oracle := range lock.OfflineOracles {
		filename := "oracles/harfbuzz-14.2.1.tar.gz"
		if oracle.Name == "FreeType" {
			filename = "oracles/freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7.tar.gz"
		}
		redirects := []string{}
		if oracle.RedirectCount == 1 {
			redirects = []string{oracle.RedirectDestination}
		}
		finalURL := oracle.Request
		if len(redirects) != 0 {
			finalURL = redirects[len(redirects)-1]
		}
		claims := []string{"peeled_commit=" + oracle.Commit, "tag_object=" + oracle.TagObject}
		specs = append(specs, sourceSpec{
			Path: filename, RequestURL: oracle.Request, FinalURL: finalURL,
			Bytes: oracle.Bytes, SHA256: oracle.SHA256, Redirects: redirects,
			Representation: "RAW_HTTP_BODY", ImmutableClaims: claims, URLPolicy: "exact",
		})
	}
	waylandURL := "https://gitlab.freedesktop.org/wayland/wayland-protocols/-/raw/" +
		lock.PlatformProtocols.Wayland.Commit + "/" + lock.PlatformProtocols.Wayland.Path
	specs = append(specs, sourceSpec{
		Path:       "platform/wayland/text-input-unstable-v3.xml",
		RequestURL: waylandURL, FinalURL: waylandURL,
		Bytes:           lock.PlatformProtocols.Wayland.Bytes,
		SHA256:          lock.PlatformProtocols.Wayland.SHA256,
		Representation:  "RAW_HTTP_BODY",
		ImmutableClaims: []string{"commit=" + lock.PlatformProtocols.Wayland.Commit},
		URLPolicy:       "exact",
	})
	for _, item := range []struct {
		name, project string
		pin           linuxPin
	}{
		{"sway", "swaywm/sway", lock.PlatformProtocols.LinuxIME.Sway},
		{"wlroots", "swaywm/wlroots", lock.PlatformProtocols.LinuxIME.Wlroots},
	} {
		request := "https://codeload.github.com/" + item.project + "/tar.gz/" + item.pin.Commit
		specs = append(specs, sourceSpec{
			Path:       "platform/linux/" + item.name + "-" + item.pin.Commit + ".tar.gz",
			RequestURL: request, FinalURL: request, Bytes: item.pin.ArchiveBytes,
			SHA256:         item.pin.ArchiveSHA256,
			Representation: "RAW_HTTP_BODY", ImmutableClaims: []string{"commit=" + item.pin.Commit},
			URLPolicy: "exact",
		})
	}
	web := lock.PlatformProtocols.Web
	specs = append(specs, sourceSpec{
		Path: "platform/web/editcontext/index.html", RequestURL: web.Spec.URL,
		FinalURL: web.Spec.URL, Bytes: web.Spec.Bytes, SHA256: web.Spec.SHA256,
		Representation: "RAW_HTTP_BODY", URLPolicy: "exact",
		ImmutableClaims: []string{"revision=" + web.Revision},
	})
	staleURL := "https://raw.githubusercontent.com/w3c/edit-context/" + web.Revision + "/" + web.Rejected.Path
	specs = append(specs, sourceSpec{
		Path: "platform/web/editcontext/editcontext.webidl", RequestURL: staleURL,
		FinalURL: staleURL, Bytes: web.Rejected.Bytes, SHA256: web.Rejected.SHA256,
		Representation: "RAW_HTTP_BODY", URLPolicy: "exact",
		ImmutableClaims: []string{"rejected_stale_revision=" + web.Revision},
	})
	for _, source := range web.Chromium.Sources {
		sourcePath := chromiumSourcePath(source.Path)
		request := "https://chromium.googlesource.com/chromium/src/+show/" + web.Chromium.Commit + "/" + sourcePath + "?format=TEXT"
		specs = append(specs, sourceSpec{
			Path:       "platform/web/chromium/" + source.Path,
			RequestURL: request, FinalURL: request, Bytes: source.Bytes,
			SHA256: source.SHA256, Representation: "GITILES_BASE64_DECODED",
			ImmutableClaims: []string{"commit=" + web.Chromium.Commit},
			URLPolicy:       "exact",
		})
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Path < specs[j].Path })
	for index := range specs {
		if specs[index].Redirects == nil {
			specs[index].Redirects = []string{}
		}
		if specs[index].ImmutableClaims == nil {
			specs[index].ImmutableClaims = []string{}
		}
		if index > 0 && specs[index-1].Path == specs[index].Path {
			return nil, errors.New("duplicate raw source path")
		}
		if !validSHA256(specs[index].SHA256) || specs[index].Bytes == 0 {
			return nil, errors.New("invalid raw source identity")
		}
	}
	return specs, nil
}

func chromiumSourcePath(name string) string {
	if name == "html_element.idl" {
		return "third_party/blink/renderer/core/html/html_element.idl"
	}
	return "third_party/blink/renderer/core/editing/ime/" + name
}

func verifyAcquisitionEntry(entry acquisitionEntry, spec sourceSpec) error {
	if entry.Path != spec.Path || entry.HTTPStatus != 200 ||
		entry.Bytes != spec.Bytes || entry.SHA256 != spec.SHA256 ||
		entry.RequestURL != spec.RequestURL || entry.Representation != spec.Representation ||
		entry.Redirects == nil || entry.ImmutableClaims == nil ||
		!equalStrings(entry.ImmutableClaims, spec.ImmutableClaims) {
		return fmt.Errorf("acquisition metadata mismatch for %s", spec.Path)
	}
	if spec.ContentType != "" && entry.ContentType != spec.ContentType {
		return fmt.Errorf("acquisition content type mismatch for %s", spec.Path)
	}
	if spec.URLPolicy == "exact" {
		if entry.FinalURL != spec.FinalURL || !equalStrings(entry.Redirects, spec.Redirects) {
			return fmt.Errorf("acquisition redirect mismatch for %s", spec.Path)
		}
		return nil
	}
	if spec.URLPolicy != "unicode" || entry.FinalURL == "" || len(entry.Redirects) > 4 {
		return fmt.Errorf("acquisition URL policy mismatch for %s", spec.Path)
	}
	urls := append(append([]string(nil), entry.Redirects...), entry.FinalURL)
	for _, rawURL := range urls {
		parsed, err := url.Parse(rawURL)
		if err != nil || parsed.Scheme != "https" ||
			(parsed.Hostname() != "unicode.org" && parsed.Hostname() != "www.unicode.org") {
			return fmt.Errorf("Unicode redirect escaped unicode.org for %s", spec.Path)
		}
	}
	final, _ := url.Parse(entry.FinalURL)
	request, _ := url.Parse(spec.RequestURL)
	if final.Path != request.Path || final.RawQuery != "" || final.Fragment != "" {
		return fmt.Errorf("Unicode final URL path mismatch for %s", spec.Path)
	}
	return nil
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

func unicodeManifest(files []byteIdentity) []byte {
	rows := make([]string, 0, len(files))
	for _, file := range files {
		rows = append(rows, fmt.Sprintf("%s|%d|%s\n", file.Path, file.Bytes, file.SHA256))
	}
	sort.Strings(rows)
	return []byte(strings.Join(rows, ""))
}

func openTypeManifestBytes(lock semanticLock) []byte {
	rows := make([]string, 0, len(lock.OpenType.Pages))
	for _, page := range lock.OpenType.Pages {
		rows = append(
			rows,
			fmt.Sprintf("%s|%d|%s|%s\n", page.Path, page.Bytes, page.SHA256, page.Commit),
		)
	}
	return []byte(strings.Join(rows, ""))
}

func readRegularBounded(filename string, limit int64) ([]byte, error) {
	if limit < 0 {
		return nil, errors.New("negative read limit")
	}
	before, err := os.Lstat(filename)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Mode()&os.ModeSymlink != 0 || before.Size() > limit {
		return nil, errors.New("path is not a bounded regular file")
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) {
		return nil, errors.New("file identity changed during open")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit || int64(len(raw)) != before.Size() {
		return nil, errors.New("file size changed during read")
	}
	return raw, nil
}

func cleanDirectory(dirname string) (string, error) {
	abs, err := filepath.Abs(dirname)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	info, err := os.Lstat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("path is not a physical directory")
	}
	return abs, nil
}

func safeJoin(root, relative string) (string, error) {
	if !validRelativePath(relative) {
		return "", fmt.Errorf("unsafe relative path %q", relative)
	}
	joined := filepath.Join(root, filepath.FromSlash(relative))
	rel, err := filepath.Rel(root, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("joined path escaped root")
	}
	return joined, nil
}

func validRelativePath(value string) bool {
	if value == "" || strings.Contains(value, "\\") || strings.ContainsRune(value, '\x00') ||
		strings.HasPrefix(value, "/") || path.Clean(value) != value || value == "." {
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

func digestHex(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func canonicalJSON(value any) ([]byte, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := strictjson.DecodeExtensibleUseNumber(
		encoded, &generic, strictjson.DefaultLimits(),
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

func extractPreimage(document []byte, selector string) ([]byte, error) {
	if len(document) == 0 || bytes.HasPrefix(document, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.IndexByte(document, '\r') >= 0 {
		return nil, errors.New("authority document encoding is not canonical")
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

func projectTextPreimage(source, successorDocument []byte) ([]byte, error) {
	if len(successorDocument) != digestSuccessorBytes ||
		digestHex(successorDocument) != digestSuccessorSHA {
		return nil, errors.New("shared digest successor authority mismatch")
	}
	if len(source) != textPreimageBytes || digestHex(source) != textSourceProfileSHA {
		return nil, errors.New("text source canonical preimage mismatch")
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
	if len(projected) != textPreimageBytes || digestHex(projected) != textProfileSHA {
		return nil, errors.New("active text canonical preimage mismatch")
	}
	return projected, nil
}

func extractFontFromDeb(deb []byte) ([]byte, error) {
	const arMagic = "!<arch>\n"
	if !bytes.HasPrefix(deb, []byte(arMagic)) {
		return nil, errors.New("font package is not an ar archive")
	}
	var dataArchive []byte
	seen := make(map[string]bool)
	for offset := len(arMagic); offset < len(deb); {
		if len(deb)-offset < 60 {
			return nil, errors.New("truncated ar member header")
		}
		header := deb[offset : offset+60]
		if string(header[58:60]) != "`\n" {
			return nil, errors.New("invalid ar member trailer")
		}
		name := strings.TrimSpace(string(header[:16]))
		if strings.HasPrefix(name, "#1/") || name == "/" || name == "//" {
			return nil, errors.New("extended ar names are forbidden")
		}
		name = strings.TrimSuffix(name, "/")
		if !validRelativePath(name) || seen[name] {
			return nil, errors.New("invalid or duplicate ar member")
		}
		seen[name] = true
		sizeText := strings.TrimSpace(string(header[48:58]))
		size, err := strconv.ParseUint(sizeText, 10, 63)
		if err != nil || size > uint64(len(deb)) {
			return nil, errors.New("invalid ar member size")
		}
		start := offset + 60
		end := start + int(size)
		if end < start || end > len(deb) {
			return nil, errors.New("ar member exceeds archive")
		}
		if name == "data.tar.zst" {
			dataArchive = append([]byte(nil), deb[start:end]...)
		}
		offset = end
		if offset&1 != 0 {
			if offset >= len(deb) || deb[offset] != '\n' {
				return nil, errors.New("invalid ar member padding")
			}
			offset++
		}
	}
	if len(dataArchive) == 0 || len(seen) != 3 || !seen["debian-binary"] ||
		!seen["control.tar.zst"] {
		return nil, errors.New("font package member set mismatch")
	}
	command := exec.Command("zstd", "--decompress", "--stdout", "--no-progress")
	command.Env = []string{"LC_ALL=C", "LANG=C", "PATH=/usr/bin:/bin", "TZ=UTC"}
	command.Stdin = bytes.NewReader(dataArchive)
	var decompressed bytes.Buffer
	command.Stdout = &boundedWriter{writer: &decompressed, remaining: 16 << 20}
	var stderr bytes.Buffer
	command.Stderr = &boundedWriter{writer: &stderr, remaining: 1 << 20}
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf(
			"decompress data.tar.zst: %w: %s",
			err,
			strings.TrimSpace(stderr.String()),
		)
	}
	reader := tar.NewReader(bytes.NewReader(decompressed.Bytes()))
	wanted := "./usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
	var font []byte
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read font data tar: %w", err)
		}
		if !safeTarName(header.Name) {
			return nil, errors.New("font package has unsafe tar path")
		}
		if header.Name != wanted {
			continue
		}
		if header.Typeflag != tar.TypeReg || header.Size != fontBytes || font != nil {
			return nil, errors.New("font package has invalid font member")
		}
		font, err = io.ReadAll(io.LimitReader(reader, fontBytes+1))
		if err != nil || len(font) != fontBytes {
			return nil, errors.New("font package font member is truncated")
		}
	}
	if len(font) != fontBytes || digestHex(font) != fontSHA256 {
		return nil, errors.New("extracted font byte identity mismatch")
	}
	return font, nil
}

type boundedWriter struct {
	writer    io.Writer
	remaining int64
}

func (writer *boundedWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > writer.remaining {
		return 0, errors.New("command output exceeds bound")
	}
	n, err := writer.writer.Write(data)
	writer.remaining -= int64(n)
	return n, err
}

func safeTarName(name string) bool {
	if name == "./" {
		return true
	}
	trimmed := strings.TrimPrefix(name, "./")
	trimmed = strings.TrimSuffix(trimmed, "/")
	return validRelativePath(trimmed) && !strings.ContainsRune(name, '\x00')
}

var pinnedFontDirectory = []fontTable{
	{Tag: "FFTM", Checksum: 0xa1f9a1d6, Bytes: 28, Offset: 332},
	{Tag: "GDEF", Checksum: 0x8eec94c3, Bytes: 658, Offset: 360},
	{Tag: "GPOS", Checksum: 0x5680c435, Bytes: 40586, Offset: 1020},
	{Tag: "GSUB", Checksum: 0xc1d04059, Bytes: 5598, Offset: 41608},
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
	{Tag: "kern", Checksum: 0x0c99083b, Bytes: 16380, Offset: 639232},
	{Tag: "loca", Checksum: 0x612061cc, Bytes: 25016, Offset: 655612},
	{Tag: "maxp", Checksum: 0x1cda0671, Bytes: 32, Offset: 680628},
	{Tag: "name", Checksum: 0x1f6f4da3, Bytes: 15624, Offset: 680660},
	{Tag: "post", Checksum: 0x49229654, Bytes: 62052, Offset: 696284},
	{Tag: "prep", Checksum: 0x3b07f100, Bytes: 1384, Offset: 758336},
}

var requiredTextRecordSizes = map[string]uint64{
	"TextProcessGovernorV1": 64, "TextDomainGovernorV1": 128,
	"TextDocumentHeaderV1": 256, "TextRopeNodeV1": 128,
	"TextRopeEdgeV1": 64, "TextChunkV1": 4224,
	"TextBlobHeaderV1": 128, "TextPositionV1": 24,
	"TextSelectionV1": 64, "TextHistoryEntryV1": 256,
	"TextLayoutJobV1": 256, "TextLayoutResultHeaderV1": 256,
	"TextSnapshotSectionV1": 64, "TextBidiRunV1": 32,
	"TextVisualLineV1": 48, "TextGlyphRunV1": 48,
	"TextGlyphInstanceV1": 24, "TextCaretStopV1": 32,
	"TextHitTestCellV1": 24, "TextLayoutDocumentEntryV1": 64,
	"TextSnapshotLeaseV1": 128, "TextReaderSlotV1": 64,
	"TextPublishedGenerationV1": 384, "TextSemanticReservationV1": 128,
	"TextGlyphSourceIdentityV1": 192, "TextImeTransactionV1": 256,
	"TextWebFormatSpanV1": 32, "TextImeHostCommandV1": 256,
	"TextA11ySnapshotHeaderV1": 192, "TextA11yNodeV1": 256,
	"TextA11yEventV1": 128, "TextA11yActionV1": 192,
	"TextA11yReplyV1": 160, "TextClipboardLeaseV1": 128,
}

func validatePinnedFont(font []byte, lock semanticLock) ([]fontTable, []byte, error) {
	if len(font) != fontBytes || digestHex(font) != fontSHA256 {
		return nil, nil, errors.New("font exact byte identity mismatch")
	}
	if len(font) < 12+16*len(pinnedFontDirectory) ||
		binary.BigEndian.Uint32(font[:4]) != 0x00010000 ||
		binary.BigEndian.Uint16(font[4:6]) != uint16(len(pinnedFontDirectory)) {
		return nil, nil, errors.New("font sfnt header mismatch")
	}
	if binary.BigEndian.Uint16(font[6:8]) != 256 || binary.BigEndian.Uint16(font[8:10]) != 4 ||
		binary.BigEndian.Uint16(font[10:12]) != 64 {
		return nil, nil, errors.New("font sfnt search fields mismatch")
	}
	observed := make([]fontTable, 0, len(pinnedFontDirectory))
	previousEnd := uint32(12 + 16*len(pinnedFontDirectory))
	for index, expected := range pinnedFontDirectory {
		record := font[12+16*index : 12+16*(index+1)]
		current := fontTable{
			Tag: string(record[:4]), Checksum: binary.BigEndian.Uint32(record[4:8]),
			Offset: binary.BigEndian.Uint32(
				record[8:12],
			), Bytes: binary.BigEndian.Uint32(record[12:16]),
		}
		if current.Tag != expected.Tag || current.Checksum != expected.Checksum ||
			current.Offset != expected.Offset || current.Bytes != expected.Bytes || current.Offset&3 != 0 ||
			current.Offset < previousEnd || uint64(current.Offset)+uint64(current.Bytes) > uint64(len(font)) {
			return nil, nil, fmt.Errorf("font table directory mismatch at %d", index)
		}
		table := font[current.Offset : current.Offset+current.Bytes]
		if tableChecksum(table, current.Tag == "head") != current.Checksum {
			return nil, nil, fmt.Errorf("font table %s checksum mismatch", current.Tag)
		}
		current.SHA256 = digestHex(table)
		observed = append(observed, current)
		previousEnd = (current.Offset + current.Bytes + 3) &^ 3
	}
	var wholeSum uint32
	for offset := 0; offset < len(font); offset += 4 {
		var word [4]byte
		copy(word[:], font[offset:minInt(offset+4, len(font))])
		wholeSum += binary.BigEndian.Uint32(word[:])
	}
	if wholeSum != 0xb1b0afba {
		return nil, nil, errors.New("font whole-file checksum mismatch")
	}
	for _, expected := range lock.Font.Tables {
		table, ok := findFontTable(observed, expected.Path)
		if !ok || table.Bytes != uint32(expected.Bytes) || table.SHA256 != expected.SHA256 {
			return nil, nil, fmt.Errorf("font semantic table %s digest mismatch", expected.Path)
		}
	}
	if err := validateFontCoreTables(font, observed); err != nil {
		return nil, nil, err
	}
	layoutManifest, err := buildFontLayoutManifest(font, observed)
	if err != nil {
		return nil, nil, err
	}
	return observed, layoutManifest, nil
}

func tableChecksum(data []byte, zeroHeadAdjustment bool) uint32 {
	var sum uint32
	for offset := 0; offset < len(data); offset += 4 {
		var word [4]byte
		copy(word[:], data[offset:minInt(offset+4, len(data))])
		if zeroHeadAdjustment && offset == 8 {
			word = [4]byte{}
		}
		sum += binary.BigEndian.Uint32(word[:])
	}
	return sum
}

func findFontTable(tables []fontTable, tag string) (fontTable, bool) {
	for _, table := range tables {
		if table.Tag == tag {
			return table, true
		}
	}
	return fontTable{}, false
}

func fontTableBytes(font []byte, tables []fontTable, tag string) ([]byte, error) {
	table, ok := findFontTable(tables, tag)
	if !ok || uint64(table.Offset)+uint64(table.Bytes) > uint64(len(font)) {
		return nil, fmt.Errorf("font table %s is absent", tag)
	}
	return font[table.Offset : table.Offset+table.Bytes], nil
}

func validateFontCoreTables(font []byte, tables []fontTable) error {
	head, _ := fontTableBytes(font, tables, "head")
	if len(head) != 54 || binary.BigEndian.Uint32(head[:4]) != 0x00010000 ||
		binary.BigEndian.Uint32(
			head[12:16],
		) != 0x5f0f3cf5 || binary.BigEndian.Uint16(head[16:18]) != 0x001f ||
		binary.BigEndian.Uint16(
			head[18:20],
		) != 2048 || int16(binary.BigEndian.Uint16(head[50:52])) != 1 ||
		int16(binary.BigEndian.Uint16(head[52:54])) != 0 {
		return errors.New("font head profile mismatch")
	}
	maxp, _ := fontTableBytes(font, tables, "maxp")
	wantMaxp := []uint16{6253, 852, 43, 104, 12, 2, 16, 153, 8, 0, 1045, 534, 8, 4}
	if len(maxp) != 32 || binary.BigEndian.Uint32(maxp[:4]) != 0x00010000 {
		return errors.New("font maxp header mismatch")
	}
	for index, want := range wantMaxp {
		if binary.BigEndian.Uint16(maxp[4+2*index:6+2*index]) != want {
			return errors.New("font maxp profile mismatch")
		}
	}
	hhea, _ := fontTableBytes(font, tables, "hhea")
	if len(hhea) != 36 || binary.BigEndian.Uint32(hhea[:4]) != 0x00010000 ||
		int16(
			binary.BigEndian.Uint16(hhea[4:6]),
		) != 1901 || int16(binary.BigEndian.Uint16(hhea[6:8])) != -483 ||
		int16(
			binary.BigEndian.Uint16(hhea[8:10]),
		) != 0 || binary.BigEndian.Uint16(hhea[10:12]) != 3838 ||
		binary.BigEndian.Uint16(hhea[34:36]) != 6238 {
		return errors.New("font hhea profile mismatch")
	}
	hmtx, _ := fontTableBytes(font, tables, "hmtx")
	if len(hmtx) != 6238*4+15*2 {
		return errors.New("font hmtx profile mismatch")
	}
	loca, _ := fontTableBytes(font, tables, "loca")
	glyf, _ := fontTableBytes(font, tables, "glyf")
	if len(loca) != 6254*4 || len(glyf) != 557508 {
		return errors.New("font loca/glyf size mismatch")
	}
	previous := uint32(0)
	simple, composite, empty := 0, 0, 0
	for glyph := 0; glyph < 6253; glyph++ {
		start := binary.BigEndian.Uint32(loca[glyph*4 : glyph*4+4])
		end := binary.BigEndian.Uint32(loca[(glyph+1)*4 : (glyph+1)*4+4])
		if start < previous || end < start || end > uint32(len(glyf)) || start&1 != 0 ||
			end&1 != 0 {
			return errors.New("font loca ordering mismatch")
		}
		previous = end
		if start == end {
			empty++
			continue
		}
		if end-start < 10 {
			return errors.New("font glyph header is truncated")
		}
		contours := int16(binary.BigEndian.Uint16(glyf[start : start+2]))
		if contours < 0 {
			composite++
		} else {
			simple++
		}
	}
	if previous != uint32(len(glyf)) || simple != 3583 || composite != 2607 || empty != 63 {
		return errors.New("font glyf population mismatch")
	}
	if err := validatePinnedCmap(font, tables); err != nil {
		return err
	}
	return validatePinnedKern(font, tables)
}

func buildFontLayoutManifest(font []byte, tables []fontTable) ([]byte, error) {
	gdef, err := parseGDEFTable(mustFontTable(font, tables, "GDEF"))
	if err != nil {
		return nil, fmt.Errorf("parse pinned GDEF: %w", err)
	}
	gsub, err := parseOpenTypeLayout(mustFontTable(font, tables, "GSUB"), "GSUB")
	if err != nil {
		return nil, fmt.Errorf("parse pinned GSUB: %w", err)
	}
	gpos, err := parseOpenTypeLayout(mustFontTable(font, tables, "GPOS"), "GPOS")
	if err != nil {
		return nil, fmt.Errorf("parse pinned GPOS: %w", err)
	}
	return canonicalJSON(map[string]any{
		"font_sha256": fontSHA256, "gdef": gdef, "gpos": gpos, "gsub": gsub,
		"schema": "tetra.surface.dejavu-lookup-manifest.v1",
	})
}

func mustFontTable(font []byte, tables []fontTable, tag string) []byte {
	table, ok := findFontTable(tables, tag)
	if !ok {
		return nil
	}
	return font[table.Offset : table.Offset+table.Bytes]
}

func parseGDEFTable(data []byte) (map[string]any, error) {
	if len(data) < 12 || binary.BigEndian.Uint32(data[:4]) != 0x00010000 {
		return nil, errors.New("GDEF version mismatch")
	}
	glyphClassOffset := int(binary.BigEndian.Uint16(data[4:6]))
	attachOffset := int(binary.BigEndian.Uint16(data[6:8]))
	ligCaretOffset := int(binary.BigEndian.Uint16(data[8:10]))
	markAttachOffset := int(binary.BigEndian.Uint16(data[10:12]))
	if glyphClassOffset == 0 || attachOffset != 0 || ligCaretOffset == 0 || markAttachOffset == 0 {
		return nil, errors.New("GDEF top-level offset profile mismatch")
	}
	glyphClasses, err := parseClassDef2(data, glyphClassOffset, 4)
	if err != nil {
		return nil, err
	}
	if glyphClasses[1] != 6026 || glyphClasses[2] != 54 || glyphClasses[3] != 170 ||
		glyphClasses[4] != 0 {
		return nil, errors.New("GDEF glyph class population mismatch")
	}
	markClasses, err := parseClassDef2(data, markAttachOffset, 4)
	if err != nil {
		return nil, err
	}
	if markClasses[1] != 37 || markClasses[2] != 37 || markClasses[3] != 1 || markClasses[4] != 1 {
		return nil, errors.New("GDEF mark attachment population mismatch")
	}
	ligCaret, err := boundedSlice(data, ligCaretOffset, 4)
	if err != nil {
		return nil, err
	}
	coverageOffset := int(binary.BigEndian.Uint16(ligCaret[:2]))
	ligGlyphCount := binary.BigEndian.Uint16(ligCaret[2:4])
	if coverageOffset < 4 || ligGlyphCount != 0 {
		return nil, errors.New("GDEF ligature caret profile mismatch")
	}
	coverage, err := boundedSlice(data, ligCaretOffset+coverageOffset, 4)
	if err != nil || binary.BigEndian.Uint16(coverage[:2]) != 2 ||
		binary.BigEndian.Uint16(coverage[2:4]) != 0 {
		return nil, errors.New("GDEF empty ligature coverage mismatch")
	}
	return map[string]any{
		"attach_list": "ABSENT", "glyph_class_counts": classCountMap(glyphClasses),
		"lig_caret_coverage_count": 0, "lig_glyph_count": 0,
		"mark_attach_class_counts": classCountMap(markClasses),
		"mark_glyph_sets":          "ABSENT", "version": "1.0",
	}, nil
}

func parseClassDef2(data []byte, offset, maxClass int) (map[uint16]uint64, error) {
	header, err := boundedSlice(data, offset, 4)
	if err != nil || binary.BigEndian.Uint16(header[:2]) != 2 {
		return nil, errors.New("ClassDef format mismatch")
	}
	count := int(binary.BigEndian.Uint16(header[2:4]))
	raw, err := boundedSlice(data, offset+4, count*6)
	if err != nil {
		return nil, err
	}
	result := make(map[uint16]uint64)
	previousEnd := -1
	for index := 0; index < count; index++ {
		row := raw[index*6 : index*6+6]
		start, end, class := int(
			binary.BigEndian.Uint16(row[:2]),
		), int(
			binary.BigEndian.Uint16(row[2:4]),
		), int(
			binary.BigEndian.Uint16(row[4:6]),
		)
		if start > end || start <= previousEnd || class < 1 || class > maxClass {
			return nil, errors.New("ClassDef range mismatch")
		}
		result[uint16(class)] += uint64(end - start + 1)
		previousEnd = end
	}
	return result, nil
}

func classCountMap(counts map[uint16]uint64) map[string]any {
	result := make(map[string]any, len(counts))
	for class, count := range counts {
		result[strconv.Itoa(int(class))] = count
	}
	return result
}

func parseOpenTypeLayout(data []byte, kind string) (map[string]any, error) {
	if len(data) < 10 || binary.BigEndian.Uint32(data[:4]) != 0x00010000 ||
		(kind != "GSUB" && kind != "GPOS") {
		return nil, errors.New("layout table version mismatch")
	}
	scriptOffset := int(binary.BigEndian.Uint16(data[4:6]))
	featureOffset := int(binary.BigEndian.Uint16(data[6:8]))
	lookupOffset := int(binary.BigEndian.Uint16(data[8:10]))
	if scriptOffset < 10 || featureOffset < 10 || lookupOffset < 10 {
		return nil, errors.New("layout table top-level offset mismatch")
	}
	features, err := parseFeatureList(data, featureOffset)
	if err != nil {
		return nil, err
	}
	lookups, formatCounts, err := parseLookupList(data, lookupOffset, kind)
	if err != nil {
		return nil, err
	}
	for _, feature := range features {
		indices := feature["lookup_indices"].([]uint64)
		for _, index := range indices {
			if index >= uint64(len(lookups)) {
				return nil, errors.New("feature lookup index is out of range")
			}
		}
	}
	scripts, langSysCount, err := parseScriptList(data, scriptOffset, len(features))
	if err != nil {
		return nil, err
	}
	wantScripts, wantFeatures, wantLookups, wantLangSys := 20, 29, 40, 36
	wantFormats := map[string]uint64{"1/1": 10, "1/2": 13, "3/1": 1, "4/1": 12, "6/2": 13}
	if kind == "GPOS" {
		wantFeatures, wantLookups, wantLangSys = 9, 16, 33
		wantFormats = map[string]uint64{"2/2": 2, "4/1": 11, "5/1": 3, "6/1": 6}
	}
	if len(scripts) != wantScripts || len(features) != wantFeatures ||
		len(lookups) != wantLookups ||
		langSysCount != wantLangSys ||
		!equalCountMap(formatCounts, wantFormats) {
		return nil, fmt.Errorf("%s closed profile counts mismatch", kind)
	}
	for _, required := range []string{"DFLT", "arab", "armn", "cyrl", "geor", "grek", "hebr", "latn"} {
		found := false
		for _, script := range scripts {
			if script["tag"] == required && script["default_langsys"] != nil {
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("%s required DefaultLangSys %s is absent", kind, required)
		}
	}
	return map[string]any{
		"features": features, "format_counts": formatCounts, "kind": kind,
		"langsys_count": langSysCount, "lookups": lookups, "scripts": scripts, "version": "1.0",
	}, nil
}

func parseFeatureList(data []byte, offset int) ([]map[string]any, error) {
	header, err := boundedSlice(data, offset, 2)
	if err != nil {
		return nil, err
	}
	count := int(binary.BigEndian.Uint16(header))
	records, err := boundedSlice(data, offset+2, count*6)
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0, count)
	previous := ""
	for index := 0; index < count; index++ {
		record := records[index*6 : index*6+6]
		tag := string(record[:4])
		if !validOpenTypeTag(tag) || tag < previous {
			return nil, errors.New("FeatureList tag order mismatch")
		}
		featureOffset := offset + int(binary.BigEndian.Uint16(record[4:6]))
		featureHeader, err := boundedSlice(data, featureOffset, 4)
		if err != nil || binary.BigEndian.Uint16(featureHeader[:2]) != 0 {
			return nil, errors.New("Feature table header mismatch")
		}
		lookupCount := int(binary.BigEndian.Uint16(featureHeader[2:4]))
		lookupRaw, err := boundedSlice(data, featureOffset+4, lookupCount*2)
		if err != nil {
			return nil, err
		}
		indices := make([]uint64, lookupCount)
		for item := 0; item < lookupCount; item++ {
			indices[item] = uint64(binary.BigEndian.Uint16(lookupRaw[item*2 : item*2+2]))
		}
		result = append(
			result,
			map[string]any{"index": index, "lookup_indices": indices, "tag": tag},
		)
		previous = tag
	}
	return result, nil
}

func parseLookupList(
	data []byte,
	offset int,
	kind string,
) ([]map[string]any, map[string]uint64, error) {
	header, err := boundedSlice(data, offset, 2)
	if err != nil {
		return nil, nil, err
	}
	count := int(binary.BigEndian.Uint16(header))
	offsets, err := boundedSlice(data, offset+2, count*2)
	if err != nil {
		return nil, nil, err
	}
	allowedFlags := map[uint16]bool{0x0000: true, 0x0001: true, 0x0009: true}
	if kind == "GPOS" {
		allowedFlags = map[uint16]bool{0x0000: true, 0x0001: true, 0x0004: true}
	}
	result := make([]map[string]any, 0, count)
	formatCounts := make(map[string]uint64)
	for index := 0; index < count; index++ {
		lookupOffset := offset + int(binary.BigEndian.Uint16(offsets[index*2:index*2+2]))
		lookupHeader, err := boundedSlice(data, lookupOffset, 6)
		if err != nil {
			return nil, nil, err
		}
		lookupType := binary.BigEndian.Uint16(lookupHeader[:2])
		flags := binary.BigEndian.Uint16(lookupHeader[2:4])
		subtableCount := int(binary.BigEndian.Uint16(lookupHeader[4:6]))
		if !allowedFlags[flags] || flags&0xff00 != 0 || flags&0x0010 != 0 || subtableCount == 0 {
			return nil, nil, errors.New("lookup flag or count mismatch")
		}
		subtableOffsets, err := boundedSlice(data, lookupOffset+6, subtableCount*2)
		if err != nil {
			return nil, nil, err
		}
		formats := make([]uint64, subtableCount)
		for subtable := 0; subtable < subtableCount; subtable++ {
			subOffset := lookupOffset + int(
				binary.BigEndian.Uint16(subtableOffsets[subtable*2:subtable*2+2]),
			)
			formatRaw, err := boundedSlice(data, subOffset, 2)
			if err != nil {
				return nil, nil, err
			}
			formatValue := binary.BigEndian.Uint16(formatRaw)
			if !allowedLayoutFormat(kind, lookupType, formatValue) {
				return nil, nil, errors.New("unlisted lookup type or format")
			}
			formats[subtable] = uint64(formatValue)
			formatCounts[fmt.Sprintf("%d/%d", lookupType, formatValue)]++
		}
		result = append(result, map[string]any{
			"flags": fmt.Sprintf("%04x", flags), "formats": formats,
			"index": index, "type": uint64(lookupType),
		})
	}
	return result, formatCounts, nil
}

func allowedLayoutFormat(kind string, lookupType, formatValue uint16) bool {
	if kind == "GSUB" {
		return (lookupType == 1 && (formatValue == 1 || formatValue == 2)) ||
			(lookupType == 3 && formatValue == 1) || (lookupType == 4 && formatValue == 1) ||
			(lookupType == 6 && formatValue == 2)
	}
	if kind == "GPOS" {
		return (lookupType == 2 && formatValue == 2) ||
			((lookupType == 4 || lookupType == 5 || lookupType == 6) && formatValue == 1)
	}
	return false
}

func parseScriptList(data []byte, offset, featureCount int) ([]map[string]any, int, error) {
	header, err := boundedSlice(data, offset, 2)
	if err != nil {
		return nil, 0, err
	}
	count := int(binary.BigEndian.Uint16(header))
	records, err := boundedSlice(data, offset+2, count*6)
	if err != nil {
		return nil, 0, err
	}
	result := make([]map[string]any, 0, count)
	langSysTotal := 0
	previous := ""
	for index := 0; index < count; index++ {
		record := records[index*6 : index*6+6]
		tag := string(record[:4])
		if !validOpenTypeTag(tag) || tag <= previous {
			return nil, 0, errors.New("ScriptList tag order mismatch")
		}
		scriptOffset := offset + int(binary.BigEndian.Uint16(record[4:6]))
		scriptHeader, err := boundedSlice(data, scriptOffset, 4)
		if err != nil {
			return nil, 0, err
		}
		defaultOffset := int(binary.BigEndian.Uint16(scriptHeader[:2]))
		langCount := int(binary.BigEndian.Uint16(scriptHeader[2:4]))
		langRecords, err := boundedSlice(data, scriptOffset+4, langCount*6)
		if err != nil {
			return nil, 0, err
		}
		var defaultLang any
		if defaultOffset != 0 {
			parsed, err := parseLangSys(data, scriptOffset+defaultOffset, featureCount)
			if err != nil {
				return nil, 0, err
			}
			defaultLang = parsed
			langSysTotal++
		}
		languages := make([]map[string]any, 0, langCount)
		previousLanguage := ""
		for language := 0; language < langCount; language++ {
			langRecord := langRecords[language*6 : language*6+6]
			langTag := string(langRecord[:4])
			if !validOpenTypeTag(langTag) || langTag <= previousLanguage {
				return nil, 0, errors.New("LangSys tag order mismatch")
			}
			parsed, err := parseLangSys(
				data,
				scriptOffset+int(binary.BigEndian.Uint16(langRecord[4:6])),
				featureCount,
			)
			if err != nil {
				return nil, 0, err
			}
			languages = append(languages, map[string]any{"langsys": parsed, "tag": langTag})
			previousLanguage = langTag
			langSysTotal++
		}
		result = append(result, map[string]any{
			"default_langsys": defaultLang, "languages": languages, "tag": tag,
		})
		previous = tag
	}
	return result, langSysTotal, nil
}

func parseLangSys(data []byte, offset, featureCount int) (map[string]any, error) {
	header, err := boundedSlice(data, offset, 6)
	if err != nil || binary.BigEndian.Uint16(header[:2]) != 0 {
		return nil, errors.New("LangSys lookup order mismatch")
	}
	required := binary.BigEndian.Uint16(header[2:4])
	count := int(binary.BigEndian.Uint16(header[4:6]))
	if required != 0xffff && int(required) >= featureCount {
		return nil, errors.New("LangSys required feature is out of range")
	}
	raw, err := boundedSlice(data, offset+6, count*2)
	if err != nil {
		return nil, err
	}
	features := make([]uint64, count)
	previous := -1
	for index := 0; index < count; index++ {
		value := int(binary.BigEndian.Uint16(raw[index*2 : index*2+2]))
		if value >= featureCount || value <= previous {
			return nil, errors.New("LangSys feature index order mismatch")
		}
		features[index] = uint64(value)
		previous = value
	}
	requiredValue := any("NONE")
	if required != 0xffff {
		requiredValue = uint64(required)
	}
	return map[string]any{"feature_indices": features, "required_feature": requiredValue}, nil
}

func validOpenTypeTag(tag string) bool {
	if len(tag) != 4 {
		return false
	}
	for _, value := range []byte(tag) {
		if value < 0x20 || value > 0x7e {
			return false
		}
	}
	return true
}

func boundedSlice(data []byte, offset, length int) ([]byte, error) {
	if offset < 0 || length < 0 || offset > len(data) || length > len(data)-offset {
		return nil, errors.New("OpenType offset exceeds table")
	}
	return data[offset : offset+length], nil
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

func validatePinnedCmap(font []byte, tables []fontTable) error {
	cmap, _ := fontTableBytes(font, tables, "cmap")
	if len(cmap) < 4+5*8 || binary.BigEndian.Uint16(cmap[:2]) != 0 ||
		binary.BigEndian.Uint16(cmap[2:4]) != 5 {
		return errors.New("font cmap header mismatch")
	}
	type cmapRecord struct{ platform, encoding, format, count uint32 }
	want := []cmapRecord{
		{0, 3, 4, 5370},
		{0, 4, 12, 5918},
		{1, 0, 6, 227},
		{3, 1, 4, 5370},
		{3, 10, 12, 5918},
	}
	var format12Mappings [2][]uint32
	format12Index := 0
	for index, expected := range want {
		record := cmap[4+index*8 : 12+index*8]
		platform := uint32(binary.BigEndian.Uint16(record[:2]))
		encoding := uint32(binary.BigEndian.Uint16(record[2:4]))
		offset := binary.BigEndian.Uint32(record[4:8])
		if platform != expected.platform || encoding != expected.encoding ||
			offset >= uint32(len(cmap)) {
			return errors.New("font cmap encoding record mismatch")
		}
		sub := cmap[offset:]
		formatValue := uint32(binary.BigEndian.Uint16(sub[:2]))
		count, mappings, err := cmapMappingCount(sub, formatValue)
		if err != nil || formatValue != expected.format || count != expected.count {
			return errors.New("font cmap subtable profile mismatch")
		}
		if formatValue == 12 {
			format12Mappings[format12Index] = mappings
			format12Index++
		}
	}
	if len(format12Mappings[0]) != len(format12Mappings[1]) {
		return errors.New("font cmap format-12 mapping mismatch")
	}
	for index := range format12Mappings[0] {
		if format12Mappings[0][index] != format12Mappings[1][index] {
			return errors.New("font cmap format-12 mapping mismatch")
		}
	}
	return nil
}

func cmapMappingCount(sub []byte, formatValue uint32) (uint32, []uint32, error) {
	switch formatValue {
	case 6:
		if len(sub) < 10 {
			return 0, nil, errors.New("short cmap format 6")
		}
		length := int(binary.BigEndian.Uint16(sub[2:4]))
		count := int(binary.BigEndian.Uint16(sub[8:10]))
		if binary.BigEndian.Uint16(sub[4:6]) != 0 || length != 10+2*count || length > len(sub) {
			return 0, nil, errors.New("invalid cmap format 6")
		}
		mapped := uint32(0)
		for index := 0; index < count; index++ {
			glyph := binary.BigEndian.Uint16(sub[10+2*index : 12+2*index])
			if glyph >= 6253 {
				return 0, nil, errors.New("cmap format 6 glyph is out of range")
			}
			if glyph != 0 {
				mapped++
			}
		}
		return mapped, nil, nil
	case 12:
		if len(sub) < 16 || binary.BigEndian.Uint16(sub[2:4]) != 0 ||
			binary.BigEndian.Uint32(sub[8:12]) != 0 {
			return 0, nil, errors.New("invalid cmap format 12 header")
		}
		length := binary.BigEndian.Uint32(sub[4:8])
		groups := binary.BigEndian.Uint32(sub[12:16])
		if length != 16+12*groups || uint64(length) > uint64(len(sub)) {
			return 0, nil, errors.New("invalid cmap format 12 length")
		}
		mappings := make([]uint32, 0, 5918)
		var previous uint32
		for index := uint32(0); index < groups; index++ {
			row := sub[16+12*index : 28+12*index]
			start, end, glyph := binary.BigEndian.Uint32(
				row[:4],
			), binary.BigEndian.Uint32(
				row[4:8],
			), binary.BigEndian.Uint32(
				row[8:12],
			)
			if end < start || (index > 0 && start <= previous) ||
				uint64(glyph)+uint64(end-start) >= 6253 {
				return 0, nil, errors.New("invalid cmap format 12 group")
			}
			for scalar := start; scalar <= end; scalar++ {
				mappings = append(mappings, scalar, glyph+(scalar-start))
				if scalar == ^uint32(0) {
					return 0, nil, errors.New("cmap format 12 range wraps")
				}
			}
			previous = end
		}
		return uint32(len(mappings) / 2), mappings, nil
	case 4:
		if len(sub) < 16 {
			return 0, nil, errors.New("short cmap format 4")
		}
		length := int(binary.BigEndian.Uint16(sub[2:4]))
		segCountX2 := int(binary.BigEndian.Uint16(sub[6:8]))
		if binary.BigEndian.Uint16(sub[4:6]) != 0 || segCountX2 == 0 || segCountX2&1 != 0 ||
			length > len(sub) {
			return 0, nil, errors.New("invalid cmap format 4 header")
		}
		segments := segCountX2 / 2
		endBase := 14
		startBase := endBase + 2*segments + 2
		deltaBase := startBase + 2*segments
		rangeBase := deltaBase + 2*segments
		if rangeBase+2*segments > length {
			return 0, nil, errors.New("short cmap format 4 arrays")
		}
		count := uint32(0)
		previousEnd := uint16(0)
		for index := 0; index < segments; index++ {
			end := binary.BigEndian.Uint16(sub[endBase+2*index : endBase+2*index+2])
			start := binary.BigEndian.Uint16(sub[startBase+2*index : startBase+2*index+2])
			if start > end || (index > 0 && end <= previousEnd) ||
				(index == segments-1 && end != 0xffff) {
				return 0, nil, errors.New("invalid cmap format 4 segments")
			}
			delta := binary.BigEndian.Uint16(sub[deltaBase+2*index : deltaBase+2*index+2])
			rangeOffset := binary.BigEndian.Uint16(sub[rangeBase+2*index : rangeBase+2*index+2])
			for scalar := uint32(start); scalar <= uint32(end); scalar++ {
				if scalar == 0xffff {
					continue
				}
				glyph := uint16(0)
				if rangeOffset == 0 {
					glyph = uint16(scalar) + delta
				} else {
					wordOffset := rangeBase + 2*index + int(rangeOffset) + 2*int(scalar-uint32(start))
					if wordOffset < 0 || wordOffset+2 > length {
						return 0, nil, errors.New("cmap format 4 glyph offset out of range")
					}
					glyph = binary.BigEndian.Uint16(sub[wordOffset : wordOffset+2])
					if glyph != 0 {
						glyph += delta
					}
				}
				if glyph != 0 {
					count++
				}
			}
			previousEnd = end
		}
		return count, nil, nil
	default:
		return 0, nil, errors.New("unsupported cmap format")
	}
}

func validatePinnedKern(font []byte, tables []fontTable) error {
	kern, _ := fontTableBytes(font, tables, "kern")
	if len(kern) < 18 || binary.BigEndian.Uint16(kern[:2]) != 0 || binary.BigEndian.Uint16(kern[2:4]) != 1 ||
		binary.BigEndian.Uint16(kern[4:6]) != 0 ||
		int(binary.BigEndian.Uint16(kern[6:8])) != len(kern)-4 ||
		binary.BigEndian.Uint16(kern[8:10]) != 0x0001 ||
		binary.BigEndian.Uint16(kern[10:12]) != 2727 {
		return errors.New("font kern profile mismatch")
	}
	if len(kern) != 18+2727*6 {
		return errors.New("font kern pair count mismatch")
	}
	previous := uint32(0)
	for index := 0; index < 2727; index++ {
		row := kern[18+6*index : 24+6*index]
		left, right := binary.BigEndian.Uint16(row[:2]), binary.BigEndian.Uint16(row[2:4])
		key := uint32(left)<<16 | uint32(right)
		if left >= 6253 || right >= 6253 || (index > 0 && key <= previous) {
			return errors.New("font kern pairs are invalid")
		}
		previous = key
	}
	return nil
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}

type tarInventoryEntry struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256,omitempty"`
	Link   string `json:"link,omitempty"`
}

func verifyArchiveInputs(lock semanticLock, sources map[string][]byte) (map[string][]byte, error) {
	inventories := make(map[string][]byte, 2)
	for _, oracle := range lock.OfflineOracles {
		filename := "oracles/harfbuzz-14.2.1.tar.gz"
		key := "harfbuzz"
		if oracle.Name == "FreeType" {
			filename = "oracles/freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7.tar.gz"
			key = "freetype"
		}
		inventory, _, err := inspectGzipTar(sources[filename], oracle.Prefix, oracle.Entries, nil)
		if err != nil {
			return nil, fmt.Errorf("verify %s archive: %w", oracle.Name, err)
		}
		inventories[key] = inventory
	}
	for _, item := range []struct {
		name       string
		pin        linuxPin
		archiveKey string
		prefix     string
	}{
		{"Sway", lock.PlatformProtocols.LinuxIME.Sway,
			"platform/linux/sway-" + lock.PlatformProtocols.LinuxIME.Sway.Commit + ".tar.gz",
			"sway-" + lock.PlatformProtocols.LinuxIME.Sway.Commit + "/"},
		{"wlroots", lock.PlatformProtocols.LinuxIME.Wlroots,
			"platform/linux/wlroots-" + lock.PlatformProtocols.LinuxIME.Wlroots.Commit + ".tar.gz",
			"wlroots-" + lock.PlatformProtocols.LinuxIME.Wlroots.Commit + "/"},
	} {
		wanted := map[string]byteIdentity{item.pin.Source.Path: item.pin.Source}
		_, extracted, err := inspectGzipTar(sources[item.archiveKey], item.prefix, 0, wanted)
		if err != nil {
			return nil, fmt.Errorf("verify %s archive: %w", item.name, err)
		}
		if data := extracted[item.pin.Source.Path]; uint64(len(data)) != item.pin.Source.Bytes ||
			digestHex(data) != item.pin.Source.SHA256 {
			return nil, fmt.Errorf("%s source identity mismatch", item.name)
		}
	}
	return inventories, nil
}

func inspectGzipTar(
	raw []byte,
	prefix string,
	wantEntries uint64,
	wanted map[string]byteIdentity,
) ([]byte, map[string][]byte, error) {
	if !validRelativePath(strings.TrimSuffix(prefix, "/")) || !strings.HasSuffix(prefix, "/") {
		return nil, nil, errors.New("invalid archive prefix")
	}
	gzipReader, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, err
	}
	gzipReader.Multistream(false)
	defer gzipReader.Close()
	reader := tar.NewReader(gzipReader)
	entries := make([]tarInventoryEntry, 0)
	extracted := make(map[string][]byte, len(wanted))
	seen := make(map[string]bool)
	seenGlobalHeader := false
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if header.Typeflag == tar.TypeXGlobalHeader {
			if seenGlobalHeader || len(entries) != 0 || header.Name != "pax_global_header" ||
				header.Size < 0 ||
				header.Size > 4096 {
				return nil, nil, errors.New("invalid tar global PAX header")
			}
			payload, err := io.ReadAll(io.LimitReader(reader, header.Size+1))
			if err != nil || int64(len(payload)) != header.Size {
				return nil, nil, errors.New("truncated tar global PAX header")
			}
			seenGlobalHeader = true
			continue
		}
		if !safeTarName(header.Name) || !strings.HasPrefix(header.Name, prefix) ||
			seen[header.Name] {
			return nil, nil, fmt.Errorf(
				"unsafe, out-of-prefix, or duplicate tar path %q",
				header.Name,
			)
		}
		seen[header.Name] = true
		entry := tarInventoryEntry{Name: header.Name, Bytes: header.Size}
		switch header.Typeflag {
		case tar.TypeReg, tar.TypeRegA:
			entry.Type = "file"
			if header.Size < 0 || header.Size > 64<<20 {
				return nil, nil, errors.New("tar file size exceeds bound")
			}
			content, err := io.ReadAll(io.LimitReader(reader, header.Size+1))
			if err != nil || int64(len(content)) != header.Size {
				return nil, nil, errors.New("truncated tar file")
			}
			entry.SHA256 = digestHex(content)
			relative := strings.TrimPrefix(header.Name, prefix)
			if identity, ok := wanted[relative]; ok {
				if uint64(len(content)) != identity.Bytes || entry.SHA256 != identity.SHA256 ||
					extracted[relative] != nil {
					return nil, nil, errors.New("archive selected source mismatch")
				}
				extracted[relative] = content
			}
		case tar.TypeDir:
			entry.Type = "directory"
			if header.Size != 0 {
				return nil, nil, errors.New("tar directory has payload")
			}
		case tar.TypeSymlink, tar.TypeLink:
			if header.Typeflag == tar.TypeSymlink {
				entry.Type = "symlink"
			} else {
				entry.Type = "hardlink"
			}
			entry.Link = header.Linkname
			if !safeArchiveLink(
				prefix,
				header.Name,
				header.Linkname,
				header.Typeflag == tar.TypeSymlink,
			) {
				return nil, nil, errors.New("unsafe tar link target")
			}
		default:
			return nil, nil, fmt.Errorf("unsupported tar member type %d", header.Typeflag)
		}
		entries = append(entries, entry)
	}
	if err := gzipReader.Close(); err != nil {
		return nil, nil, err
	}
	if wantEntries != 0 && uint64(len(entries)) != wantEntries {
		return nil, nil, fmt.Errorf(
			"archive entry count %d does not match %d",
			len(entries),
			wantEntries,
		)
	}
	for name := range wanted {
		if extracted[name] == nil {
			return nil, nil, fmt.Errorf("archive source %s is absent", name)
		}
	}
	inventory, err := canonicalJSON(map[string]any{
		"entries": entries, "entry_count": len(entries), "prefix": prefix,
		"schema": "tetra.surface.text-tar-inventory.v1",
	})
	if err != nil {
		return nil, nil, err
	}
	return inventory, extracted, nil
}

func safeArchiveLink(prefix, member, target string, symbolic bool) bool {
	if target == "" || strings.Contains(target, "\\") || strings.HasPrefix(target, "/") ||
		strings.ContainsRune(target, '\x00') {
		return false
	}
	resolved := target
	if symbolic {
		resolved = path.Join(path.Dir(member), target)
	}
	resolved = path.Clean(resolved)
	return resolved == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(resolved, prefix)
}

type bundleSection struct {
	Name   string `json:"name"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func buildUnicodeBundle(lock semanticLock, inputs verifiedInputs) ([]byte, error) {
	sectionNames := map[string]string{
		"ArabicShaping.txt":                   "arabic",
		"BidiBrackets.txt":                    "brackets",
		"BidiMirroring.txt":                   "mirroring",
		"DerivedCoreProperties.txt":           "coreprops",
		"LineBreak.txt":                       "linebreak",
		"PropertyValueAliases.txt":            "aliases",
		"ScriptExtensions.txt":                "scriptext",
		"Scripts.txt":                         "scripts",
		"UnicodeData.txt":                     "unicodedata",
		"auxiliary/GraphemeBreakProperty.txt": "grapheme",
		"auxiliary/WordBreakProperty.txt":     "wordbreak",
		"emoji/emoji-data.txt":                "emoji",
		"extracted/DerivedBidiClass.txt":      "bidiclass",
	}
	sections := map[string][]byte{"manifest": inputs.UnicodeManifest}
	for _, file := range lock.Unicode.Files {
		name, semantic := sectionNames[file.Path]
		if !semantic {
			continue
		}
		raw := inputs.Sources["unicode/17.0.0/"+file.Path]
		compacted, err := compactUnicodeSource(file.Path, raw)
		if err != nil {
			return nil, fmt.Errorf("compact %s: %w", file.Path, err)
		}
		sections[name] = compacted
	}
	if len(sections) != 14 {
		return nil, errors.New("Unicode semantic section closure mismatch")
	}
	manifest, err := canonicalJSON(map[string]any{
		"canonical_preimage_sha256": textProfileSHA,
		"format":                    "COMMENT_STRIPPED_SEMICOLON_ROWS_LF_V1",
		"lock_id":                   lockID,
		"schema":                    "tetra.surface.unicode17-runtime-manifest.v1",
		"source_manifest_bytes":     len(inputs.UnicodeManifest),
		"source_manifest_sha256":    digestHex(inputs.UnicodeManifest),
		"unicode_version":           "17.0.0",
	})
	if err != nil {
		return nil, err
	}
	sections["profile"] = manifest
	return buildBundle(unicodeMagic, sections)
}

func compactUnicodeSource(filename string, raw []byte) ([]byte, error) {
	if len(raw) == 0 || raw[len(raw)-1] != '\n' || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.IndexByte(raw, '\r') >= 0 || bytes.IndexByte(raw, 0) >= 0 {
		return nil, errors.New("Unicode source encoding is not canonical")
	}
	lines := strings.Split(string(raw[:len(raw)-1]), "\n")
	var output strings.Builder
	seen := make(map[string]bool)
	rows := 0
	for lineNumber, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "# @missing:") {
			trimmed = "@missing;" + strings.TrimSpace(strings.TrimPrefix(trimmed, "# @missing:"))
		} else {
			if comment := strings.IndexByte(trimmed, '#'); comment >= 0 {
				trimmed = strings.TrimSpace(trimmed[:comment])
			}
			if trimmed == "" {
				continue
			}
		}
		fields := strings.Split(trimmed, ";")
		for index := range fields {
			fields[index] = strings.Join(strings.Fields(fields[index]), " ")
		}
		if filename == "UnicodeData.txt" {
			if len(fields) != 15 || !validCodePointRange(fields[0], false) {
				return nil, fmt.Errorf("malformed UnicodeData row %d", lineNumber+1)
			}
		} else if filename == "PropertyValueAliases.txt" {
			if len(fields) < 3 || fields[0] == "" || fields[1] == "" {
				return nil, fmt.Errorf("malformed property alias row %d", lineNumber+1)
			}
		} else if fields[0] == "@missing" {
			if len(fields) < 2 {
				return nil, fmt.Errorf("malformed @missing row %d", lineNumber+1)
			}
			missing := strings.SplitN(fields[1], ";", 2)
			if !validCodePointRange(strings.TrimSpace(missing[0]), true) {
				return nil, fmt.Errorf("malformed @missing range %d", lineNumber+1)
			}
		} else if len(fields) < 2 || !validCodePointRange(fields[0], true) {
			return nil, fmt.Errorf("malformed property row %d", lineNumber+1)
		}
		canonical := strings.Join(fields, ";")
		if seen[canonical] {
			return nil, fmt.Errorf("duplicate semantic row %d", lineNumber+1)
		}
		seen[canonical] = true
		output.WriteString(canonical)
		output.WriteByte('\n')
		rows++
	}
	if rows == 0 {
		return nil, errors.New("Unicode source has no semantic rows")
	}
	return []byte(output.String()), nil
}

func validCodePointRange(value string, allowRange bool) bool {
	parts := strings.Split(value, "..")
	if len(parts) > 2 || (!allowRange && len(parts) != 1) {
		return false
	}
	var previous uint64
	for index, part := range parts {
		if len(part) < 4 || len(part) > 6 || strings.ToUpper(part) != part {
			return false
		}
		parsed, err := strconv.ParseUint(part, 16, 32)
		if err != nil || parsed > 0x10ffff || (index > 0 && parsed < previous) {
			return false
		}
		previous = parsed
	}
	return true
}

func buildOracleBundle(lock semanticLock, inputs verifiedInputs) ([]byte, []byte, error) {
	harfBuzzGolden, freeTypeGolden, err := produceExternalOracleGoldens(lock, inputs)
	if err != nil {
		return nil, nil, err
	}
	conformance := []struct {
		path, name string
	}{
		{"auxiliary/GraphemeBreakTest.txt", "grapheme.z"},
		{"auxiliary/WordBreakTest.txt", "word.z"},
		{"auxiliary/LineBreakTest.txt", "line.z"},
		{"BidiTest.txt", "bidi.z"},
		{"BidiCharacterTest.txt", "bidichar.z"},
	}
	sections := make(map[string][]byte)
	sectionMetadata := make([]map[string]any, 0, len(conformance))
	for _, item := range conformance {
		raw := inputs.Sources["unicode/17.0.0/"+item.path]
		if err := validateConformanceSource(item.path, raw); err != nil {
			return nil, nil, err
		}
		compressed, err := compressDeterministic(raw)
		if err != nil {
			return nil, nil, err
		}
		sections[item.name] = compressed
		sectionMetadata = append(sectionMetadata, map[string]any{
			"encoding": "ZLIB_BEST_COMPRESSION_V1", "path": item.path,
			"raw_bytes": len(raw), "raw_sha256": digestHex(raw),
			"section": item.name, "stored_bytes": len(compressed), "stored_sha256": digestHex(compressed),
		})
	}
	sections["hbinventory"] = inputs.ArchiveInventories["harfbuzz"]
	sections["ftinventory"] = inputs.ArchiveInventories["freetype"]
	sections["hbgolden"] = harfBuzzGolden
	sections["ftgolden"] = freeTypeGolden
	fontProfile, err := canonicalJSON(map[string]any{
		"directory":  inputs.FontDirectory,
		"font_bytes": len(inputs.Font), "font_sha256": digestHex(inputs.Font),
		"layout_descriptor_bytes":  fontProfileBytes,
		"layout_descriptor_sha256": fontProfileSHA,
		"lookup_manifest":          json.RawMessage(inputs.FontLayoutManifest),
		"schema":                   "tetra.surface.dejavu-font-oracle-input.v1",
	})
	if err != nil {
		return nil, nil, err
	}
	sections["fontprofile"] = fontProfile
	internalManifest, err := canonicalJSON(map[string]any{
		"conformance":             sectionMetadata,
		"font_sha256":             fontSHA256,
		"freetype_archive_sha256": lock.OfflineOracles[1].SHA256,
		"freetype_golden_sha256":  digestHex(freeTypeGolden),
		"harfbuzz_archive_sha256": lock.OfflineOracles[0].SHA256,
		"harfbuzz_golden_sha256":  digestHex(harfBuzzGolden),
		"lock_id":                 lockID,
		"role":                    "OFFLINE_GOLDEN_ONLY",
		"schema":                  "tetra.surface.text-oracle-bundle-profile.v1",
		"text_profile_sha256":     textProfileSHA,
	})
	if err != nil {
		return nil, nil, err
	}
	sections["profile"] = internalManifest
	bundle, err := buildBundle(oracleMagic, sections)
	if err != nil {
		return nil, nil, err
	}
	manifest, err := canonicalJSON(map[string]any{
		"bundle_bytes": len(bundle), "bundle_sha256": digestHex(bundle),
		"conformance": sectionMetadata,
		"font_sha256": fontSHA256,
		"freetype":    lock.OfflineOracles[1],
		"freetype_golden": map[string]any{
			"bytes":  len(freeTypeGolden),
			"sha256": digestHex(freeTypeGolden),
		},
		"harfbuzz": lock.OfflineOracles[0],
		"harfbuzz_golden": map[string]any{
			"bytes":  len(harfBuzzGolden),
			"sha256": digestHex(harfBuzzGolden),
		},
		"lock_id":             lockID,
		"nonclaim":            "OFFLINE_ORACLE_DOES_NOT_DEFINE_PRODUCTION_SEMANTICS",
		"schema":              "tetra.surface.text-oracle-manifest.v1",
		"text_profile_sha256": textProfileSHA,
	})
	if err != nil {
		return nil, nil, err
	}
	return bundle, manifest, nil
}

type shapingFixture struct {
	ID        string
	Direction string
	Script    string
	Language  string
	Text      string
}

var shapingFixtures = []shapingFixture{
	{ID: "latin-ligature", Direction: "ltr", Script: "latn", Language: "en", Text: "office"},
	{ID: "latin-mark", Direction: "ltr", Script: "latn", Language: "und", Text: "A\u0301ffin"},
	{ID: "greek", Direction: "ltr", Script: "grek", Language: "el", Text: "Καλημέρα"},
	{ID: "cyrillic", Direction: "ltr", Script: "cyrl", Language: "uk", Text: "Привіт"},
	{ID: "armenian", Direction: "ltr", Script: "armn", Language: "hy", Text: "Բարև"},
	{ID: "hebrew", Direction: "rtl", Script: "hebr", Language: "he", Text: "שָׁלוֹם"},
	{ID: "arabic", Direction: "rtl", Script: "arab", Language: "ar", Text: "السَّلَامُ"},
	{ID: "georgian", Direction: "ltr", Script: "geor", Language: "ka", Text: "ქართული"},
}

var freeTypeCodepoints = []string{
	"20",
	"41",
	"66",
	"69",
	"3A9",
	"41F",
	"532",
	"5E9",
	"627",
	"644",
	"10E5",
	"2022",
}

func produceExternalOracleGoldens(
	lock semanticLock,
	inputs verifiedInputs,
) ([]byte, []byte, error) {
	repoRoot, err := repositoryRoot()
	if err != nil {
		return nil, nil, err
	}
	cacheRoot := filepath.Join(repoRoot, ".cache")
	created, err := ensurePhysicalDirectory(repoRoot, cacheRoot)
	if err != nil {
		return nil, nil, err
	}
	stageRoot, err := os.MkdirTemp(cacheRoot, "surface-text-v1-oracle-")
	if err != nil {
		removeEmptyDirectories(created)
		return nil, nil, err
	}
	defer func() {
		_ = os.RemoveAll(stageRoot)
		removeEmptyDirectories(created)
	}()
	hbPrefix := lock.OfflineOracles[0].Prefix
	ftPrefix := lock.OfflineOracles[1].Prefix
	if err := extractVerifiedArchive(inputs.Sources["oracles/harfbuzz-14.2.1.tar.gz"], hbPrefix, stageRoot); err != nil {
		return nil, nil, fmt.Errorf("extract HarfBuzz oracle: %w", err)
	}
	if err := extractVerifiedArchive(inputs.Sources["oracles/freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7.tar.gz"], ftPrefix, stageRoot); err != nil {
		return nil, nil, fmt.Errorf("extract FreeType oracle: %w", err)
	}
	fontPath := filepath.Join(stageRoot, "DejaVuSans.ttf")
	hbSourcePath := filepath.Join(stageRoot, "hb_oracle.cc")
	ftSourcePath := filepath.Join(stageRoot, "ft_oracle.c")
	for filename, data := range map[string][]byte{
		fontPath: []byte(inputs.Font), hbSourcePath: []byte(harfBuzzOracleSource), ftSourcePath: []byte(freeTypeOracleSource),
	} {
		if err := writeSyncedRegular(filename, data, 0o600); err != nil {
			return nil, nil, err
		}
	}
	bwrap, err := requireExecutable("bwrap")
	if err != nil {
		return nil, nil, err
	}
	cmake, err := requireExecutable("cmake")
	if err != nil {
		return nil, nil, err
	}
	cc, err := requireExecutable("cc")
	if err != nil {
		return nil, nil, err
	}
	cxx, err := requireExecutable("c++")
	if err != nil {
		return nil, nil, err
	}
	toolPath := sandboxPATH(cmake, cc, cxx)
	run := func(executable string, arguments ...string) ([]byte, error) {
		return runNetworkDenied(stageRoot, stageRoot, bwrap, toolPath, executable, arguments...)
	}
	hbSourceDir := strings.TrimSuffix(hbPrefix, "/")
	ftSourceDir := strings.TrimSuffix(ftPrefix, "/")
	if _, err := run(cmake,
		"-S", hbSourceDir, "-B", "hb-build", "-G", "Unix Makefiles",
		"-DCMAKE_BUILD_TYPE=Release", "-DBUILD_SHARED_LIBS=OFF",
		"-DCMAKE_C_COMPILER="+cc, "-DCMAKE_CXX_COMPILER="+cxx, "-DCMAKE_MAKE_PROGRAM=/usr/bin/make",
		"-DHB_BUILD_UTILS=OFF", "-DHB_BUILD_SUBSET=OFF", "-DHB_BUILD_RASTER=OFF",
		"-DHB_BUILD_VECTOR=OFF", "-DHB_BUILD_GPU=OFF", "-DHB_HAVE_CAIRO=OFF",
		"-DHB_HAVE_FREETYPE=OFF", "-DHB_HAVE_GRAPHITE2=OFF", "-DHB_HAVE_GLIB=OFF",
		"-DHB_HAVE_ICU=OFF", "-DHB_HAVE_GOBJECT=OFF"); err != nil {
		return nil, nil, fmt.Errorf("configure HarfBuzz oracle: %w", err)
	}
	if _, err := run(cmake, "--build", "hb-build", "--target", "harfbuzz", "--", "-j1"); err != nil {
		return nil, nil, fmt.Errorf("build HarfBuzz oracle: %w", err)
	}
	if _, err := run(cmake,
		"-S", ftSourceDir, "-B", "ft-build", "-G", "Unix Makefiles",
		"-DCMAKE_BUILD_TYPE=Release", "-DBUILD_SHARED_LIBS=OFF", "-DCMAKE_C_COMPILER="+cc,
		"-DCMAKE_MAKE_PROGRAM=/usr/bin/make", "-DFT_DISABLE_ZLIB=TRUE", "-DFT_DISABLE_BZIP2=TRUE",
		"-DFT_DISABLE_PNG=TRUE", "-DFT_DISABLE_HARFBUZZ=TRUE", "-DFT_DISABLE_BROTLI=TRUE"); err != nil {
		return nil, nil, fmt.Errorf("configure FreeType oracle: %w", err)
	}
	if _, err := run(cmake, "--build", "ft-build", "--target", "freetype", "--", "-j1"); err != nil {
		return nil, nil, fmt.Errorf("build FreeType oracle: %w", err)
	}
	hbBinary := filepath.Join(stageRoot, "hb-oracle")
	ftBinary := filepath.Join(stageRoot, "ft-oracle")
	if _, err := run(cxx, "-std=c++17", "-O2", "-fno-exceptions", "-fno-rtti",
		"-I"+hbSourceDir+"/src", "hb_oracle.cc", "hb-build/libharfbuzz.a", "-pthread", "-lm", "-o", "hb-oracle"); err != nil {
		return nil, nil, fmt.Errorf("link HarfBuzz oracle harness: %w", err)
	}
	if _, err := run(cc, "-std=c11", "-O2", "-I"+ftSourceDir+"/include", "-Ift-build/include",
		"ft_oracle.c", "ft-build/libfreetype.a", "-lm", "-o", "ft-oracle"); err != nil {
		return nil, nil, fmt.Errorf("link FreeType oracle harness: %w", err)
	}
	if err := requireGeneratedExecutable(hbBinary); err != nil {
		return nil, nil, err
	}
	if err := requireGeneratedExecutable(ftBinary); err != nil {
		return nil, nil, err
	}
	hbRecords := make([]map[string]any, 0, len(shapingFixtures))
	for _, fixture := range shapingFixtures {
		arguments := []string{
			"DejaVuSans.ttf",
			fixture.Direction,
			fixture.Script,
			fixture.Language,
			fixture.Text,
		}
		first, err := run("./hb-oracle", arguments...)
		if err != nil {
			return nil, nil, fmt.Errorf("run HarfBuzz fixture %s: %w", fixture.ID, err)
		}
		second, err := run("./hb-oracle", arguments...)
		if err != nil || !bytes.Equal(first, second) {
			return nil, nil, fmt.Errorf("HarfBuzz fixture %s is not reproducible", fixture.ID)
		}
		if err := validateGoldenOutput(first, "hb-v1|"); err != nil {
			return nil, nil, fmt.Errorf("HarfBuzz fixture %s: %w", fixture.ID, err)
		}
		hbRecords = append(hbRecords, map[string]any{
			"direction": fixture.Direction, "id": fixture.ID, "language": fixture.Language,
			"output": string(first), "output_sha256": digestHex(first), "script": fixture.Script,
			"text_sha256": digestHex(
				[]byte(fixture.Text),
			), "text_utf8_hex": hex.EncodeToString([]byte(fixture.Text)),
		})
	}
	harfBuzzGolden, err := canonicalJSON(map[string]any{
		"archive_sha256": lock.OfflineOracles[0].SHA256, "fixtures": hbRecords,
		"font_sha256": fontSHA256, "role": "INDEPENDENT_OFFLINE_SHAPING_ORACLE",
		"schema": "tetra.surface.harfbuzz-golden.v1", "tool_commit": lock.OfflineOracles[0].Commit,
	})
	if err != nil {
		return nil, nil, err
	}
	ftArguments := append([]string{"DejaVuSans.ttf"}, freeTypeCodepoints...)
	ftFirst, err := run("./ft-oracle", ftArguments...)
	if err != nil {
		return nil, nil, fmt.Errorf("run FreeType oracle: %w", err)
	}
	ftSecond, err := run("./ft-oracle", ftArguments...)
	if err != nil || !bytes.Equal(ftFirst, ftSecond) {
		return nil, nil, errors.New("FreeType oracle is not reproducible")
	}
	if err := validateGoldenOutput(ftFirst, "ft-v1|"); err != nil {
		return nil, nil, fmt.Errorf("FreeType oracle: %w", err)
	}
	freeTypeGolden, err := canonicalJSON(map[string]any{
		"archive_sha256": lock.OfflineOracles[1].SHA256, "codepoints_hex": freeTypeCodepoints,
		"font_sha256": fontSHA256, "load_flags": "NO_SCALE|NO_HINTING|NO_BITMAP|NO_AUTOHINT|IGNORE_TRANSFORM",
		"output": string(ftFirst), "output_sha256": digestHex(ftFirst),
		"role": "INDEPENDENT_OFFLINE_OUTLINE_METRIC_ORACLE", "schema": "tetra.surface.freetype-golden.v1",
		"tool_commit": lock.OfflineOracles[1].Commit,
	})
	if err != nil {
		return nil, nil, err
	}
	return harfBuzzGolden, freeTypeGolden, nil
}

func requireExecutable(name string) (string, error) {
	filename, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("required oracle build tool %s is unavailable", name)
	}
	abs, err := filepath.Abs(filename)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("oracle build tool %s is not executable", name)
	}
	return abs, nil
}

func sandboxPATH(tools ...string) string {
	seen := make(map[string]bool)
	directories := make([]string, 0, len(tools)+2)
	for _, tool := range tools {
		directory := filepath.Dir(tool)
		if !seen[directory] {
			seen[directory] = true
			directories = append(directories, directory)
		}
	}
	for _, directory := range []string{"/usr/bin", "/bin"} {
		if !seen[directory] {
			directories = append(directories, directory)
		}
	}
	return strings.Join(directories, string(os.PathListSeparator))
}

func runNetworkDenied(
	stageRoot, cwd, bwrap, toolPath, executable string,
	arguments ...string,
) ([]byte, error) {
	contextWithTimeout, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	bwrapArguments := []string{
		"--unshare-net", "--die-with-parent", "--new-session", "--ro-bind", "/", "/",
		"--bind", stageRoot, stageRoot, "--dev", "/dev", "--proc", "/proc", "--chdir", cwd,
		"--setenv", "PATH", toolPath, "--setenv", "LC_ALL", "C", "--setenv", "LANG", "C",
		"--setenv", "TZ", "UTC", executable,
	}
	bwrapArguments = append(bwrapArguments, arguments...)
	command := exec.CommandContext(contextWithTimeout, bwrap, bwrapArguments...)
	command.Env = []string{"LC_ALL=C", "LANG=C", "PATH=" + toolPath, "TZ=UTC"}
	var stdout, stderr bytes.Buffer
	command.Stdout = &boundedWriter{writer: &stdout, remaining: 16 << 20}
	command.Stderr = &boundedWriter{writer: &stderr, remaining: 16 << 20}
	if err := command.Run(); err != nil {
		if errors.Is(contextWithTimeout.Err(), context.DeadlineExceeded) {
			return nil, errors.New("network-denied oracle command timed out")
		}
		return nil, fmt.Errorf(
			"%s: %w: %s",
			filepath.Base(executable),
			err,
			strings.TrimSpace(stderr.String()),
		)
	}
	return stdout.Bytes(), nil
}

func requireGeneratedExecutable(filename string) error {
	info, err := os.Lstat(filename)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 ||
		info.Mode()&0o111 == 0 {
		return fmt.Errorf(
			"oracle harness %s was not generated as a regular executable",
			filepath.Base(filename),
		)
	}
	return nil
}

func validateGoldenOutput(raw []byte, requiredPrefix string) error {
	if len(raw) == 0 || len(raw) > 8<<20 || !bytes.HasPrefix(raw, []byte(requiredPrefix)) ||
		raw[len(raw)-1] != '\n' ||
		bytes.IndexByte(raw, '\r') >= 0 ||
		bytes.IndexByte(raw, 0) >= 0 {
		return errors.New("oracle output encoding mismatch")
	}
	for _, line := range strings.Split(string(raw[:len(raw)-1]), "\n") {
		if line == "" {
			return errors.New("oracle output has an empty row")
		}
		for _, field := range strings.Split(line, "|") {
			if field == "" {
				return errors.New("oracle output has an empty field")
			}
		}
	}
	return nil
}

func extractVerifiedArchive(raw []byte, prefix, destination string) error {
	reader, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer reader.Close()
	tarReader := tar.NewReader(reader)
	type pendingLink struct {
		name, target string
		symbolic     bool
	}
	var links []pendingLink
	seen := make(map[string]bool)
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if header.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if !safeTarName(header.Name) || !strings.HasPrefix(header.Name, prefix) ||
			seen[header.Name] {
			return errors.New("unsafe oracle extraction path")
		}
		seen[header.Name] = true
		relative := strings.TrimSuffix(header.Name, "/")
		filename, err := safeJoin(destination, relative)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if _, err := ensurePhysicalDirectory(destination, filename); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if header.Size < 0 || header.Size > 64<<20 {
				return errors.New("oracle archive member exceeds extraction bound")
			}
			if _, err := ensurePhysicalDirectory(destination, filepath.Dir(filename)); err != nil {
				return err
			}
			content, err := io.ReadAll(io.LimitReader(tarReader, header.Size+1))
			if err != nil || int64(len(content)) != header.Size {
				return errors.New("oracle archive member is truncated")
			}
			mode := fs.FileMode(0o644)
			if header.Mode&0o111 != 0 {
				mode = 0o755
			}
			if err := writeSyncedRegular(filename, content, mode); err != nil {
				return err
			}
		case tar.TypeSymlink, tar.TypeLink:
			symbolic := header.Typeflag == tar.TypeSymlink
			if !safeArchiveLink(prefix, header.Name, header.Linkname, symbolic) {
				return errors.New("unsafe oracle archive link")
			}
			links = append(
				links,
				pendingLink{name: filename, target: header.Linkname, symbolic: symbolic},
			)
		default:
			return errors.New("unsupported oracle archive member type")
		}
	}
	for _, link := range links {
		if _, err := ensurePhysicalDirectory(destination, filepath.Dir(link.name)); err != nil {
			return err
		}
		if link.symbolic {
			if err := os.Symlink(link.target, link.name); err != nil {
				return err
			}
			continue
		}
		target, err := safeJoin(destination, link.target)
		if err != nil {
			return err
		}
		if err := os.Link(target, link.name); err != nil {
			return err
		}
	}
	return nil
}

const harfBuzzOracleSource = `#include "hb.h"
#include "hb-ot.h"
#include <cstdio>
int main(int argc, char **argv) {
  if (argc != 6) return 2;
  hb_blob_t *blob = hb_blob_create_from_file_or_fail(argv[1]); if (!blob) return 3;
  hb_face_t *face = hb_face_create(blob, 0); hb_font_t *font = hb_font_create(face);
  hb_ot_font_set_funcs(font); hb_font_set_scale(font, 2048, 2048);
  hb_buffer_t *buffer = hb_buffer_create();
  hb_buffer_set_direction(buffer, hb_direction_from_string(argv[2], -1));
  hb_buffer_set_script(buffer, hb_script_from_string(argv[3], -1));
  hb_buffer_set_language(buffer, hb_language_from_string(argv[4], -1));
  hb_buffer_set_cluster_level(buffer, HB_BUFFER_CLUSTER_LEVEL_MONOTONE_CHARACTERS);
  hb_buffer_add_utf8(buffer, argv[5], -1, 0, -1);
  hb_feature_t features[14];
  const char *feature_text[] = {"ccmp=1","locl=1","isol=1","fina=1","medi=1","init=1","rlig=1","rclt=1","calt=1","liga=1","clig=1","kern=1","mark=1","mkmk=1"};
  unsigned count = sizeof(feature_text) / sizeof(feature_text[0]);
  for (unsigned i = 0; i < count; i++) if (!hb_feature_from_string(feature_text[i], -1, &features[i])) return 4;
  hb_shape(font, buffer, features, count);
  unsigned length = 0; hb_glyph_info_t *info = hb_buffer_get_glyph_infos(buffer, &length);
  hb_glyph_position_t *pos = hb_buffer_get_glyph_positions(buffer, &length);
  std::printf("hb-v1|%u\n", length);
  for (unsigned i = 0; i < length; i++) std::printf("%u|%u|%d|%d|%d|%d\n", info[i].codepoint, info[i].cluster, pos[i].x_advance, pos[i].y_advance, pos[i].x_offset, pos[i].y_offset);
  hb_buffer_destroy(buffer); hb_font_destroy(font); hb_face_destroy(face); hb_blob_destroy(blob); return 0;
}
`

const freeTypeOracleSource = `#include <ft2build.h>
#include FT_FREETYPE_H
#include FT_OUTLINE_H
#include <stdio.h>
#include <stdlib.h>
int main(int argc, char **argv) {
  if (argc < 3) return 2; FT_Library library; FT_Face face;
  if (FT_Init_FreeType(&library)) return 3; if (FT_New_Face(library, argv[1], 0, &face)) return 4;
  for (int a = 2; a < argc; a++) {
    unsigned long cp = strtoul(argv[a], 0, 16); FT_UInt gid = FT_Get_Char_Index(face, cp);
    if (!gid || FT_Load_Glyph(face, gid, FT_LOAD_NO_SCALE|FT_LOAD_NO_HINTING|FT_LOAD_NO_BITMAP|FT_LOAD_NO_AUTOHINT|FT_LOAD_IGNORE_TRANSFORM)) return 5;
    FT_GlyphSlot g = face->glyph; FT_Outline *o = &g->outline;
    printf("ft-v1|%lX|%u|%ld|%ld|%ld|%ld|%ld|%ld|%d|%d\n", cp, gid, g->advance.x, g->advance.y, g->metrics.width, g->metrics.height, g->metrics.horiBearingX, g->metrics.horiBearingY, o->n_contours, o->n_points);
    for (int i = 0; i < o->n_contours; i++) printf("c|%d|%d\n", i, o->contours[i]);
    for (int i = 0; i < o->n_points; i++) printf("p|%d|%ld|%ld|%u\n", i, o->points[i].x, o->points[i].y, (unsigned char)o->tags[i]);
  }
  FT_Done_Face(face); FT_Done_FreeType(library); return 0;
}
`

func validateConformanceSource(name string, raw []byte) error {
	if len(raw) == 0 || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.IndexByte(raw, '\r') >= 0 || bytes.IndexByte(raw, 0) >= 0 {
		return fmt.Errorf("conformance source %s encoding mismatch", name)
	}
	rows := 0
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "@") {
			continue
		}
		if comment := strings.IndexByte(line, '#'); comment >= 0 {
			line = strings.TrimSpace(line[:comment])
		}
		if line != "" {
			rows++
		}
	}
	if rows == 0 {
		return fmt.Errorf("conformance source %s has no cases", name)
	}
	return nil
}

func compressDeterministic(raw []byte) ([]byte, error) {
	var output bytes.Buffer
	writer, err := zlib.NewWriterLevel(&output, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(raw); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func buildBundle(magic string, sections map[string][]byte) ([]byte, error) {
	if len(magic) != 8 || len(sections) == 0 || len(sections) > 128 {
		return nil, errors.New("invalid bundle header inputs")
	}
	names := make([]string, 0, len(sections))
	for name := range sections {
		if name == "" || len(name) > 15 || strings.IndexFunc(name, func(value rune) bool {
			return value < 0x21 || value > 0x7e
		}) >= 0 {
			return nil, errors.New("invalid bundle section name")
		}
		names = append(names, name)
	}
	sort.Strings(names)
	dataOffset := align8(bundleHeader + sectionBytes*len(names))
	total := dataOffset
	for _, name := range names {
		total = align8(total)
		if len(sections[name]) > maxRawFile || total > int(^uint(0)>>1)-len(sections[name]) {
			return nil, errors.New("bundle size overflow")
		}
		total += len(sections[name])
	}
	output := make([]byte, total)
	copy(output[:8], magic)
	binary.LittleEndian.PutUint32(output[8:12], 1)
	binary.LittleEndian.PutUint32(output[12:16], uint32(len(names)))
	binary.LittleEndian.PutUint64(output[16:24], uint64(total))
	binary.LittleEndian.PutUint64(output[24:32], bundleHeader)
	binary.LittleEndian.PutUint64(output[32:40], uint64(dataOffset))
	profileDigest, _ := hex.DecodeString(textProfileSHA)
	copy(output[40:72], profileDigest)
	cursor := dataOffset
	for index, name := range names {
		cursor = align8(cursor)
		record := output[bundleHeader+sectionBytes*index : bundleHeader+sectionBytes*(index+1)]
		copy(record[:16], name)
		binary.LittleEndian.PutUint64(record[16:24], uint64(cursor))
		binary.LittleEndian.PutUint64(record[24:32], uint64(len(sections[name])))
		digest := sha256.Sum256(sections[name])
		copy(record[32:64], digest[:])
		copy(output[cursor:cursor+len(sections[name])], sections[name])
		cursor += len(sections[name])
	}
	self := sha256.Sum256(output)
	copy(output[72:104], self[:])
	if _, err := validateBundleBytes(output, magic); err != nil {
		return nil, fmt.Errorf("self-validate generated bundle: %w", err)
	}
	return output, nil
}

func validateBundleBytes(raw []byte, magic string) (map[string][]byte, error) {
	if len(magic) != 8 || len(raw) < bundleHeader || string(raw[:8]) != magic ||
		binary.LittleEndian.Uint32(
			raw[8:12],
		) != 1 || binary.LittleEndian.Uint64(raw[16:24]) != uint64(len(raw)) ||
		binary.LittleEndian.Uint64(raw[24:32]) != bundleHeader {
		return nil, errors.New("bundle header mismatch")
	}
	count := int(binary.LittleEndian.Uint32(raw[12:16]))
	dataOffset := int(binary.LittleEndian.Uint64(raw[32:40]))
	if count < 1 || count > 128 || dataOffset != align8(bundleHeader+sectionBytes*count) ||
		dataOffset > len(raw) {
		return nil, errors.New("bundle directory shape mismatch")
	}
	if !allZero(raw[bundleHeader+sectionBytes*count : dataOffset]) {
		return nil, errors.New("bundle directory padding is nonzero")
	}
	profileDigest, _ := hex.DecodeString(textProfileSHA)
	if !bytes.Equal(raw[40:72], profileDigest) || !allZero(raw[104:bundleHeader]) {
		return nil, errors.New("bundle profile or reserved header mismatch")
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
		nameBytes := record[:16]
		endName := bytes.IndexByte(nameBytes, 0)
		if endName < 1 {
			return nil, errors.New("bundle section name is not terminated")
		}
		if !allZero(nameBytes[endName:]) {
			return nil, errors.New("bundle section name padding is nonzero")
		}
		name := string(nameBytes[:endName])
		offset := binary.LittleEndian.Uint64(record[16:24])
		length := binary.LittleEndian.Uint64(record[24:32])
		if name <= previousName || offset&7 != 0 || offset < uint64(previousEnd) ||
			offset > uint64(len(raw)) || length > uint64(len(raw))-offset {
			return nil, errors.New("bundle section order or range mismatch")
		}
		if !allZero(raw[previousEnd:int(offset)]) {
			return nil, errors.New("bundle alignment padding is nonzero")
		}
		content := raw[offset : offset+length]
		digest := sha256.Sum256(content)
		if !bytes.Equal(record[32:64], digest[:]) {
			return nil, errors.New("bundle section digest mismatch")
		}
		sections[name] = content
		previousName = name
		previousEnd = int(offset + length)
	}
	if previousEnd != len(raw) {
		return nil, errors.New("bundle has unclaimed trailing bytes")
	}
	return sections, nil
}

func allZero(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func align8(value int) int {
	return (value + 7) &^ 7
}

func buildTextProfile(
	lock semanticLock,
	inputs verifiedInputs,
	unicodeBundle, oracleBundle []byte,
) ([]byte, error) {
	specs, err := sourceSpecifications(lock)
	if err != nil {
		return nil, err
	}
	sources := make([]map[string]any, 0, len(specs))
	for _, spec := range specs {
		sources = append(sources, map[string]any{
			"bytes": spec.Bytes, "path": spec.Path, "representation": spec.Representation,
			"sha256": spec.SHA256,
		})
	}
	fontRows, err := canonicalSubprofile(inputs.TextPreimage, "font_profile")
	if err != nil || len(fontRows) != fontProfileBytes || digestHex(fontRows) != fontProfileSHA {
		return nil, errors.New("font layout descriptor mismatch")
	}
	return canonicalJSON(map[string]any{
		"acquisition_manifest_sha256": inputs.AcquisitionManifestSHA256,
		"authority": map[string]any{
			"text_document_bytes": textArchitectureBytes, "text_document_sha256": textArchitectureSHA,
			"text_preimage_bytes": textPreimageBytes, "text_preimage_sha256": textProfileSHA,
			"web_document_bytes": webArchitectureBytes, "web_document_sha256": webArchitectureSHA,
			"web_preimage_bytes": webPreimageBytes, "web_preimage_sha256": webPreimageSHA,
		},
		"font": map[string]any{
			"bytes": len(inputs.Font), "directory": inputs.FontDirectory,
			"layout_descriptor_bytes": len(
				fontRows,
			), "layout_descriptor_sha256": digestHex(fontRows),
			"lookup_manifest": json.RawMessage(
				inputs.FontLayoutManifest,
			), "sha256": digestHex(inputs.Font),
		},
		"forbidden_runtime_dependencies": []string{
			"fontconfig", "freetype", "harfbuzz", "icu", "pango", "system_font_discovery",
		},
		"lock_id": lockID,
		"opentype_manifest": map[string]any{
			"bytes": len(
				inputs.OpenTypeManifest,
			), "sha256": digestHex(inputs.OpenTypeManifest), "version": lock.OpenType.Version,
		},
		"oracle_bundle": map[string]any{
			"bytes":  len(oracleBundle),
			"sha256": digestHex(oracleBundle),
		},
		"schema":              "tetra.surface.text-profile.v1",
		"sources":             sources,
		"text_profile_sha256": textProfileSHA,
		"unicode_bundle": map[string]any{
			"bytes":  len(unicodeBundle),
			"sha256": digestHex(unicodeBundle),
		},
		"unicode_manifest": map[string]any{
			"bytes":   len(inputs.UnicodeManifest),
			"sha256":  digestHex(inputs.UnicodeManifest),
			"version": "17.0.0",
		},
		"version": 1,
	})
}

func canonicalSubprofile(preimage []byte, kind string) ([]byte, error) {
	if len(preimage) == 0 || preimage[len(preimage)-1] != '\n' ||
		bytes.IndexByte(preimage, '\r') >= 0 {
		return nil, errors.New("canonical preimage encoding mismatch")
	}
	var output bytes.Buffer
	for _, line := range strings.Split(string(preimage[:len(preimage)-1]), "\n") {
		if strings.HasPrefix(line, kind+"|") {
			output.WriteString(line)
			output.WriteByte('\n')
		}
	}
	if output.Len() == 0 {
		return nil, errors.New("canonical subprofile is absent")
	}
	return output.Bytes(), nil
}

type contractRow struct {
	Kind   string
	Fields []string
	Raw    string
}

type contractRecord struct {
	Name      string
	Bytes     uint64
	Alignment uint64
	Fields    []string
	RowSHA256 string
}

func buildContractOutputs(
	_ semanticLock,
	inputs verifiedInputs,
) ([]byte, []byte, []byte, []byte, error) {
	if len(inputs.TextPreimage) != textPreimageBytes ||
		digestHex(inputs.TextPreimage) != textProfileSHA ||
		len(inputs.WebPreimage) != webPreimageBytes ||
		digestHex(inputs.WebPreimage) != webPreimageSHA {
		return nil, nil, nil, nil, errors.New("contract authority preimage mismatch")
	}
	rows, err := parseContractRows(inputs.TextPreimage)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	records, err := parseContractRecords(rows)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	for name, size := range requiredTextRecordSizes {
		if record, ok := records[name]; !ok || record.Bytes != size {
			return nil, nil, nil, nil, fmt.Errorf("required text record %s mismatch", name)
		}
	}
	physical, err := buildPhysicalContract(records)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	web, err := buildWebContract(inputs.WebPreimage)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	a11, err := buildA11Contract(rows)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	runtimeSource, err := buildRuntimeContract(records)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return physical, web, a11, runtimeSource, nil
}

func parseContractRows(preimage []byte) ([]contractRow, error) {
	if len(preimage) == 0 || preimage[len(preimage)-1] != '\n' ||
		bytes.IndexByte(preimage, '\r') >= 0 {
		return nil, errors.New("contract preimage is not LF terminated")
	}
	lines := strings.Split(string(preimage[:len(preimage)-1]), "\n")
	rows := make([]contractRow, 0, len(lines))
	seen := make(map[string]bool, len(lines))
	for index, line := range lines {
		if line == "" || seen[line] {
			return nil, fmt.Errorf("empty or duplicate contract row %d", index+1)
		}
		seen[line] = true
		parts := strings.Split(line, "|")
		for _, part := range parts {
			if part == "" {
				return nil, fmt.Errorf("empty contract field in row %d", index+1)
			}
		}
		rows = append(
			rows,
			contractRow{Kind: parts[0], Fields: append([]string(nil), parts[1:]...), Raw: line},
		)
	}
	return rows, nil
}

func parseContractRecords(rows []contractRow) (map[string]contractRecord, error) {
	records := make(map[string]contractRecord)
	for _, row := range rows {
		if !strings.HasPrefix(row.Kind, "Text") {
			continue
		}
		var size, alignment uint64
		hasSize := false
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
		records[row.Kind] = contractRecord{
			Name: row.Kind, Bytes: size, Alignment: alignment,
			Fields: append(
				[]string(nil),
				row.Fields...), RowSHA256: digestHex([]byte(row.Raw + "\n")),
		}
	}
	return records, nil
}

func buildPhysicalContract(recordMap map[string]contractRecord) ([]byte, error) {
	names := make([]string, 0, len(recordMap))
	for name := range recordMap {
		names = append(names, name)
	}
	sort.Strings(names)
	records := make([]any, 0, len(names))
	for _, name := range names {
		record := recordMap[name]
		records = append(records, map[string]any{
			"alignment": record.Alignment, "bytes": record.Bytes, "fields": record.Fields,
			"name": record.Name, "row_sha256": record.RowSHA256,
		})
	}
	return canonicalJSON(map[string]any{
		"abi_version": 1, "canonical_preimage_bytes": textPreimageBytes,
		"canonical_preimage_sha256": textProfileSHA, "font_profile_sha256": fontProfileSHA,
		"record_count": len(records), "records": records,
		"schema":                       "tetra.surface.text-editing.physical-abi.v1",
		"source_abi_descriptor_sha256": "b412ff1066c0281d72b1ecee3c593d3139cfc1d784f8ce107c9327f180429a34",
		"source_api_descriptor_sha256": "3902d4a27ebfbe403431cc385c5dca1104358e47b5e903b88334b9213d3bdcda",
		"text_profile_sha256":          textProfileSHA,
	})
}

func buildWebContract(preimage []byte) ([]byte, error) {
	rows, err := parseContractRows(preimage)
	if err != nil {
		return nil, err
	}
	var header contractRow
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
	return canonicalJSON(map[string]any{
		"abi_version": 1, "alignment": 64,
		"canonical_preimage_bytes": webPreimageBytes, "canonical_preimage_sha256": webPreimageSHA,
		"fields": header.Fields[2:], "header_bytes": 320,
		"header_row_sha256": digestHex([]byte(header.Raw + "\n")),
		"max_ime_bytes":     3840, "max_nodes": 64,
		"max_snapshot_bytes": 1048576, "max_utf16_units": 1048576,
		"schema":              "tetra.surface.web-semantic-mirror.physical-abi.v1",
		"text_profile_sha256": textProfileSHA,
	})
}

func buildA11Contract(rows []contractRow) ([]byte, error) {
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
	return canonicalJSON(map[string]any{
		"capability_id": "CAP-A11-TEXT-SWAY19-V1", "immutable": true,
		"profile_id":  "A11-TEXT-SWAY19-v1",
		"schema":      "tetra.surface.a11-text-ime-environment-profile.v1",
		"source_rows": selected, "text_profile_sha256": textProfileSHA,
	})
}

func buildRuntimeContract(records map[string]contractRecord) ([]byte, error) {
	names := make([]string, 0, len(requiredTextRecordSizes))
	for name := range requiredTextRecordSizes {
		names = append(names, name)
	}
	sort.Strings(names)
	var source strings.Builder
	source.WriteString("// Code generated by generate-surface-text-v1; DO NOT EDIT.\n")
	source.WriteString("package runtimeabi\n\n")
	source.WriteString("const SurfaceTextABIVersionV1 uint32 = 1\n")
	source.WriteString("const SurfaceTextProfileSHA256V1 = \"")
	source.WriteString(textProfileSHA)
	source.WriteString("\"\n")
	source.WriteString(
		"const SurfaceTextSourceAPISHA256V1 = \"3902d4a27ebfbe403431cc385c5dca1104358e47b5e903b88334b9213d3bdcda\"\n",
	)
	source.WriteString(
		"const SurfaceTextSourceABISHA256V1 = \"b412ff1066c0281d72b1ecee3c593d3139cfc1d784f8ce107c9327f180429a34\"\n\nconst (\n",
	)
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
	source.WriteString(")\n")
	formatted, err := format.Source([]byte(source.String()))
	if err != nil {
		return nil, fmt.Errorf("format runtime ABI: %w", err)
	}
	return formatted, nil
}

type publicationStep struct {
	target    string
	staged    string
	backup    string
	hadTarget bool
	published bool
}

func publishTransaction(repoRoot string, outputs []generatedOutput) (returnErr error) {
	allowed := map[string]bool{
		"compiler/internal/runtimeabi/surface_text_v1.go":                 true,
		"compiler/internal/surfaceassets/text/dejavu_sans_v1.ttf":         true,
		"compiler/internal/surfaceassets/text/text-profile.v1.json":       true,
		"compiler/internal/surfaceassets/text/unicode17_v1.bin":           true,
		"compiler/tests/surface/testdata/text_v1/manifest.v1.json":        true,
		"compiler/tests/surface/testdata/text_v1/oracle.v1.bin":           true,
		"docs/contracts/surface/a11-text-ime-environment-profile.v1.json": true,
		"docs/contracts/surface/text-editing-physical-abi.v1.json":        true,
		"docs/contracts/surface/web-semantic-mirror-physical-abi.v1.json": true,
	}
	if len(outputs) != len(allowed) {
		return errors.New("publication output count does not match V1-076A contract")
	}
	seen := make(map[string]bool, len(outputs))
	for _, output := range outputs {
		absolute, err := filepath.Abs(output.Path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(repoRoot, filepath.Clean(absolute))
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if !allowed[relative] || seen[relative] || output.Mode != 0o644 || output.Data == nil {
			return fmt.Errorf("publication target %q violates V1-076A ownership", relative)
		}
		seen[relative] = true
	}
	cacheRoot := filepath.Join(repoRoot, ".cache")
	created, err := ensurePhysicalDirectory(repoRoot, cacheRoot)
	if err != nil {
		return err
	}
	stageRoot, err := os.MkdirTemp(cacheRoot, "surface-text-v1-publish-")
	if err != nil {
		removeEmptyDirectories(created)
		return err
	}
	defer func() {
		if err := os.RemoveAll(stageRoot); returnErr == nil && err != nil {
			returnErr = err
		}
		removeEmptyDirectories(created)
	}()
	steps := make([]publicationStep, 0, len(outputs))
	for index, output := range outputs {
		parentCreated, err := ensurePhysicalDirectory(repoRoot, filepath.Dir(output.Path))
		if err != nil {
			return err
		}
		created = append(created, parentCreated...)
		if err := rejectSymlinkPath(repoRoot, output.Path, true); err != nil {
			return err
		}
		staged := filepath.Join(stageRoot, fmt.Sprintf("new-%02d", index))
		if err := writeSyncedRegular(staged, output.Data, output.Mode); err != nil {
			return err
		}
		step := publicationStep{
			target: output.Path,
			staged: staged,
			backup: filepath.Join(stageRoot, fmt.Sprintf("old-%02d", index)),
		}
		info, err := os.Lstat(output.Path)
		if err == nil {
			if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
				return errors.New("publication target is not a regular file")
			}
			step.hadTarget = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		steps = append(steps, step)
	}
	rollback := func(last int) {
		for index := last; index >= 0; index-- {
			step := &steps[index]
			if step.published {
				_ = os.Remove(step.target)
			}
			if step.hadTarget {
				_ = os.Rename(step.backup, step.target)
			}
		}
	}
	for index := range steps {
		step := &steps[index]
		if step.hadTarget {
			if err := os.Rename(step.target, step.backup); err != nil {
				rollback(index - 1)
				return err
			}
		}
		if err := os.Rename(step.staged, step.target); err != nil {
			if step.hadTarget {
				_ = os.Rename(step.backup, step.target)
			}
			rollback(index - 1)
			return err
		}
		step.published = true
	}
	for _, step := range steps {
		if err := syncDirectory(filepath.Dir(step.target)); err != nil {
			rollback(len(steps) - 1)
			return err
		}
	}
	return nil
}

func ensurePhysicalDirectory(root, dirname string) ([]string, error) {
	root = filepath.Clean(root)
	dirname = filepath.Clean(dirname)
	relative, err := filepath.Rel(root, dirname)
	if err != nil || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil, errors.New("directory escaped repository root")
	}
	created := []string{}
	current := root
	if relative == "." {
		return created, nil
	}
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err == nil {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return created, errors.New("directory path contains a non-directory or symlink")
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return created, err
		}
		if err := os.Mkdir(current, 0o755); err != nil {
			return created, err
		}
		created = append(created, current)
	}
	return created, nil
}

func removeEmptyDirectories(directories []string) {
	for index := len(directories) - 1; index >= 0; index-- {
		_ = os.Remove(directories[index])
	}
}

func rejectSymlinkPath(root, target string, leafMayBeAbsent bool) error {
	relative, err := filepath.Rel(root, filepath.Clean(target))
	if err != nil || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("path escaped repository root")
	}
	current := filepath.Clean(root)
	parts := strings.Split(relative, string(filepath.Separator))
	for index, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) && leafMayBeAbsent && index == len(parts)-1 {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("path contains a symlink")
		}
	}
	return nil
}

func writeSyncedRegular(filename string, data []byte, mode fs.FileMode) error {
	file, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = os.Remove(filename)
		}
	}()
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}

func syncDirectory(dirname string) error {
	directory, err := os.Open(dirname)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

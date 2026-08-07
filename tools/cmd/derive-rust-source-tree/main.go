package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"hash"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"github.com/xi2/xz"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	decisionID          = "TD-010F-A8-PRODUCT-CAPSULE-V10"
	commandRowID        = "a76519019fda59d66788bec8b52cf702fb44ed45ecc891c2d7a9a8eccc83c3c2"
	expectedSourceID    = "SL-RUST-1_97_1"
	expectedRoot        = "rustc-1.97.1-src"
	expectedProfile     = "RUST_1_97_1_SOURCE_V2"
	archiveBytes        = int64(242787896)
	archiveSHA256       = "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2"
	exactEntries        = 323914
	exactDirectories    = 42427
	exactRegular        = 281339
	exactSymlinks       = 148
	exactExpandedBytes  = int64(3487143731)
	pathBytesMax        = 240
	targetBytesMax      = 240
	depthMax            = 32
	oneFileBytesMax     = int64(2147483648)
	expandedBytesMax    = int64(34359738368)
	manifestBytesMax    = 256 << 20
	sourceRowBytesMax   = 16 << 20
	diagnosticBytesMax  = 65536
	sysOpenat2          = 437
	oPath               = 0x200000
	atRemovedir         = 0x200
	resolveBeneath      = 0x08
	resolveNoMagicLinks = 0x02
	resolveNoSymlinks   = 0x04
	treeSchema          = "https://tetra-lang.org/schemas/release/rust-extracted-tree.v1.schema.json"
	failureSchema       = "https://tetra-lang.org/schemas/release/failure-receipt.v1.schema.json"
	limitSchema         = "https://tetra-lang.org/schemas/release/limit-profile.v1.schema.json"
	nonclaimSchema      = "https://tetra-lang.org/schemas/release/nonclaim-set.v1.schema.json"
	artifactBindingKind = "SOURCE_ARCHIVE"
	stage0Path          = "src/stage0"
	stage0Bytes         = int64(54643)
	stage0SHA256        = "be7f5a93b78128cb5d81e258261c3103eac251b912c1d59e77425045074d2a49"
)

var exactCasePairs = [][2]string{
	{"src/tools/rustfmt/tests/source/reorder_modules/ABCD", "src/tools/rustfmt/tests/source/reorder_modules/abcd"},
	{"src/tools/rustfmt/tests/source/reorder_modules/ZYXW", "src/tools/rustfmt/tests/source/reorder_modules/zyxw"},
	{"src/tools/rustfmt/tests/target/reorder_modules/ABCD", "src/tools/rustfmt/tests/target/reorder_modules/abcd"},
	{"src/tools/rustfmt/tests/target/reorder_modules/ZYXW", "src/tools/rustfmt/tests/target/reorder_modules/zyxw"},
	{"vendor/windows-sys-0.61.0/README.md", "vendor/windows-sys-0.61.0/readme.md"},
	{"vendor/windows-link-0.2.0/README.md", "vendor/windows-link-0.2.0/readme.md"},
	{"src/tools/rustfmt/tests/source/reorder_modules/ABCD/mod.rs", "src/tools/rustfmt/tests/source/reorder_modules/abcd/mod.rs"},
	{"src/tools/rustfmt/tests/target/reorder_modules/ABCD/mod.rs", "src/tools/rustfmt/tests/target/reorder_modules/abcd/mod.rs"},
	{"src/tools/rustfmt/tests/source/reorder_modules/ZYXW/mod.rs", "src/tools/rustfmt/tests/source/reorder_modules/zyxw/mod.rs"},
	{"src/tools/rustfmt/tests/target/reorder_modules/ZYXW/mod.rs", "src/tools/rustfmt/tests/target/reorder_modules/zyxw/mod.rs"},
}

type options struct {
	sourceFD, archiveFD, treeFD, manifestFD, receiptFD int
	expectedSource, expectedRoot, profile              string
}

type member struct {
	Path, Type, SHA256, LinkTarget string
	Mode                           int64
	Bytes                          int64
	ResolvedTarget                 string
}

type sourceDocument struct {
	raw, canonical []byte
	value          map[string]any
	rowID          string
	signature      map[string]any
}

type materializer struct {
	rootFD  int
	created []member
	dirs    map[string]inodeIdentity
}

type openHow struct{ Flags, Mode, Resolve uint64 }

type inodeIdentity struct {
	device uint64
	inode  uint64
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	return execute(o)
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("derive-rust-source-tree", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.IntVar(&o.sourceFD, "source-row-fd", -1, "")
	flags.IntVar(&o.archiveFD, "archive-fd", -1, "")
	flags.IntVar(&o.treeFD, "output-tree-fd", -1, "")
	flags.IntVar(&o.manifestFD, "manifest-fd", -1, "")
	flags.IntVar(&o.receiptFD, "receipt-fd", -1, "")
	flags.StringVar(&o.expectedSource, "expected-source-id", "", "")
	flags.StringVar(&o.expectedRoot, "expected-root", "", "")
	flags.StringVar(&o.profile, "archive-profile", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("NATIVE_SCHEMA_MISMATCH: invalid argument grammar")
	}
	if o.sourceFD != 3 || o.archiveFD != 4 || o.treeFD != 5 || o.manifestFD != 6 || o.receiptFD != 7 ||
		o.expectedSource != expectedSourceID || o.expectedRoot != expectedRoot || o.profile != expectedProfile {
		return o, errors.New("NATIVE_SCHEMA_MISMATCH: descriptor profile mismatch")
	}
	return o, nil
}

func execute(o options) error {
	var sourceRaw []byte
	var archiveDigest string
	manifestOwned := false
	m := &materializer{rootFD: o.treeFD}
	fail := func(cause error) error {
		rollbackErr := m.rollback()
		if rollbackErr != nil {
			cause = fmt.Errorf("%w; rollback: %v", cause, rollbackErr)
		}
		if manifestOwned {
			if clearErr := clearOutputFD(o.manifestFD); clearErr != nil {
				cause = fmt.Errorf("%w; manifest scrub: %v", cause, clearErr)
			}
		}
		_ = emitFailure(o, sourceRaw, archiveDigest, cause)
		return fmt.Errorf("RUST_TREE_INVALID: %w", cause)
	}
	if err := requireNewFD(o.manifestFD); err != nil {
		return fail(err)
	}
	manifestOwned = true
	if err := requireNewFD(o.receiptFD); err != nil {
		return fmt.Errorf("RUST_TREE_INVALID: receipt descriptor: %w", err)
	}
	if err := requireEmptyDirectory(o.treeFD); err != nil {
		return fail(err)
	}
	var err error
	sourceRaw, err = readBoundedFD(o.sourceFD, sourceRowBytesMax)
	if err != nil {
		return fail(err)
	}
	source, err := verifySourceRow(sourceRaw)
	if err != nil {
		return fail(err)
	}
	archive, err := duplicateFile(o.archiveFD, "archive")
	if err != nil {
		return fail(err)
	}
	defer archive.Close()
	archiveDigest, err = verifyArchive(archive)
	if err != nil {
		return fail(err)
	}
	members, err := scanArchive(archive, nil)
	if err != nil {
		return fail(err)
	}
	if err := validateExactTable(members); err != nil {
		return fail(err)
	}
	if err := m.prepareDirectories(members); err != nil {
		return fail(err)
	}
	second, err := scanArchive(archive, m.regularWriter)
	if err != nil {
		return fail(err)
	}
	if err := validateExactTable(second); err != nil {
		return fail(err)
	}
	if !equalMembers(members, second) {
		return fail(errors.New("second archive pass differs"))
	}
	if err := m.createSymlinks(members); err != nil {
		return fail(err)
	}
	if err := m.verifyCasePairs(); err != nil {
		return fail(err)
	}
	if err := m.verifyDirectoriesAndSync(members); err != nil {
		return fail(err)
	}
	manifest, err := buildManifest(source, archiveDigest, members)
	if err != nil {
		return fail(err)
	}
	if len(manifest) > manifestBytesMax {
		return fail(errors.New("manifest byte limit exceeded"))
	}
	if err := writeNewFD(o.manifestFD, manifest); err != nil {
		return fail(err)
	}
	return nil
}

func verifySourceRow(raw []byte) (sourceDocument, error) {
	limits := strictjson.Limits{MaxInputBytes: sourceRowBytesMax, MaxDepth: 32, MaxArrayItems: 1024, MaxObjectKeys: 1024, MaxValues: 16384, MaxStringBytes: 1 << 20}
	if err := strictjson.Validate(raw, limits); err != nil {
		return sourceDocument{}, err
	}
	canon, err := canonical.CanonicalizeBounded(raw, sourceRowBytesMax)
	if err != nil {
		return sourceDocument{}, err
	}
	var value map[string]any
	if err := strictjson.DecodeExtensible(canon, &value, limits); err != nil {
		return sourceDocument{}, err
	}
	keys := strings.Fields("ordinal source_id kind project version filename initial_origin initial_path redirect_count redirects terminal_host terminal_path expected_size sha256 authentication_mode authentication_object_count authentication_objects index_origin index_path selected_row_size selected_row_sha256 vcs_repository vcs_ref tag_object peeled_commit tree verification_level direct_consumer_count direct_consumers invalidation_descendant_count invalidation_descendants row_id")
	if !hasExactKeys(value, keys) || stringField(value, "source_id") != expectedSourceID || stringField(value, "kind") != "ARCHIVE" ||
		stringField(value, "project") != "rust" || stringField(value, "version") != "1.97.1" ||
		stringField(value, "filename") != "rustc-1.97.1-src.tar.xz" ||
		stringField(value, "initial_origin") != "https://static.rust-lang.org" ||
		stringField(value, "initial_path") != "/dist/2026-07-16/rustc-1.97.1-src.tar.xz" ||
		intField(value, "redirect_count") != 0 || stringField(value, "terminal_host") != "static.rust-lang.org" ||
		stringField(value, "terminal_path") != "/dist/2026-07-16/rustc-1.97.1-src.tar.xz" ||
		intField(value, "expected_size") != archiveBytes ||
		intField(value, "selected_row_size") != archiveBytes || stringField(value, "sha256") != archiveSHA256 ||
		stringField(value, "selected_row_sha256") != archiveSHA256 ||
		stringField(value, "authentication_mode") != "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1" ||
		stringField(value, "index_origin") != "https://static.rust-lang.org" ||
		stringField(value, "index_path") != "/dist/channel-rust-1.97.1.toml" ||
		stringField(value, "vcs_repository") != "https://github.com/rust-lang/rust" || stringField(value, "vcs_ref") != "refs/tags/1.97.1" ||
		stringField(value, "tag_object") != "bd3cd8fdf9945e13d317642df03363bfa1b4c30e" ||
		stringField(value, "peeled_commit") != "8bab26f4f68e0e26f0bb7960be334d5b520ea452" ||
		stringField(value, "tree") != "80301eeea621f74e1f9eedb2aea738a3c9ffa590" ||
		stringField(value, "verification_level") != "V1_000A_AUTHENTICATED" {
		return sourceDocument{}, errors.New("frozen source row mismatch")
	}
	redirects, redirectsOK := arrayField(value, "redirects")
	consumers, consumersOK := arrayField(value, "direct_consumers")
	descendants, descendantsOK := arrayField(value, "invalidation_descendants")
	if !redirectsOK || len(redirects) != 0 || !consumersOK || len(consumers) != 2 || consumers[0] != "V1-000B" || consumers[1] != "V1-000" ||
		intField(value, "direct_consumer_count") != 2 || !descendantsOK || intField(value, "invalidation_descendant_count") != int64(len(descendants)) {
		return sourceDocument{}, errors.New("frozen source dependency closure mismatch")
	}
	rowID := stringField(value, "row_id")
	if rowID != objectID("tetra.release.native-bootstrap-source-row.v2", cloneWithout(value, "row_id")) {
		return sourceDocument{}, errors.New("source row identity mismatch")
	}
	objects, ok := arrayField(value, "authentication_objects")
	if !ok || len(objects) != 5 || intField(value, "authentication_object_count") != 5 {
		return sourceDocument{}, errors.New("source authentication closure mismatch")
	}
	expectedIDs := []string{"AUTH-RUST-1971-MANIFEST", "AUTH-RUST-1971-SIGNATURE", "AUTH-RUST-RELEASE-KEY", expectedSourceID, "AUTH-RUST-1971-SIDECAR"}
	expectedKinds := []string{"MANIFEST", "SIGNATURE", "KEY", "SOURCE_ARCHIVE", "SIDECAR"}
	expectedPaths := []string{"/dist/channel-rust-1.97.1.toml", "/dist/channel-rust-1.97.1.toml.asc", "/rust-key.gpg.ascii", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz.sha256"}
	expectedBytes := []int64{845916, 801, 5326, archiveBytes, 90}
	expectedDigests := []string{
		"03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf",
		"14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017",
		"e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b",
		archiveSHA256,
		"42bbd1473d90ff4c54f831ece8e0dae15b7d83c0a5f918a3e274fc780040b503",
	}
	var signature map[string]any
	authKeys := strings.Fields("ordinal object_id kind origin path bytes sha256 authority_role signer_fingerprint verification_profile row_id")
	for index, rawObject := range objects {
		object, objectOK := rawObject.(map[string]any)
		if !objectOK || !hasExactKeys(object, authKeys) || intField(object, "ordinal") != int64(index) ||
			stringField(object, "object_id") != expectedIDs[index] || stringField(object, "kind") != expectedKinds[index] ||
			stringField(object, "origin") != "https://static.rust-lang.org" || stringField(object, "path") != expectedPaths[index] ||
			intField(object, "bytes") != expectedBytes[index] || stringField(object, "sha256") != expectedDigests[index] ||
			stringField(object, "authority_role") != "RUST_RELEASE_AUTHORITY" ||
			stringField(object, "signer_fingerprint") != "108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE" ||
			stringField(object, "verification_profile") != "OPENPGP_V1" ||
			stringField(object, "row_id") != objectID("tetra.release.authentication-object.v1", cloneWithout(object, "row_id")) {
			return sourceDocument{}, errors.New("Rust authentication object mismatch")
		}
		if index == 1 {
			signature = object
		}
	}
	return sourceDocument{raw: raw, canonical: canon, value: value, rowID: rowID, signature: signature}, nil
}

func verifyArchive(file *os.File) (string, error) {
	info, err := file.Stat()
	if err != nil || info.Mode()&os.ModeType != 0 || info.Size() != archiveBytes {
		return "", errors.New("archive size or type mismatch")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(file, archiveBytes+1))
	if err != nil || n != archiveBytes {
		return "", errors.New("archive read mismatch")
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if digest != archiveSHA256 {
		return digest, errors.New("archive digest mismatch")
	}
	return digest, nil
}

func scanArchive(file *os.File, writer func(member) (io.WriteCloser, error)) ([]member, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	xzr, err := xz.NewReader(file, 256<<20)
	if err != nil {
		return nil, err
	}
	return scanTar(xzr, writer)
}

func scanTar(reader io.Reader, writer func(member) (io.WriteCloser, error)) ([]member, error) {
	var result []member
	var longName, longLink string
	var pax map[string]string
	zeroBlocks := 0
	for {
		header := make([]byte, 512)
		if _, err := io.ReadFull(reader, header); err != nil {
			return nil, fmt.Errorf("tar header: %w", err)
		}
		if bytes.Equal(header, make([]byte, 512)) {
			zeroBlocks++
			if zeroBlocks == 2 {
				trailing, err := io.ReadAll(reader)
				if err != nil || containsNonzero(trailing) {
					return nil, errors.New("nonzero tar trailer")
				}
				if longName != "" || longLink != "" || pax != nil {
					return nil, errors.New("dangling tar extension")
				}
				return result, nil
			}
			continue
		}
		zeroBlocks = 0
		if err := verifyTarChecksum(header); err != nil {
			return nil, err
		}
		magic := string(header[257:263])
		if magic != "ustar\x00" && magic != "ustar " {
			return nil, errors.New("unsupported tar format")
		}
		if err := validateTarOwnership(header); err != nil {
			return nil, err
		}
		size, err := parseTarNumber(header[124:136])
		if err != nil || size < 0 || size > oneFileBytesMax {
			return nil, errors.New("tar member size invalid")
		}
		typeflag := header[156]
		if typeflag == 0 {
			typeflag = '0'
		}
		name, err := tarStringStrict(header[0:100])
		if err != nil {
			return nil, err
		}
		prefix, err := tarStringStrict(header[345:500])
		if err != nil {
			return nil, err
		}
		if prefix != "" {
			name = prefix + "/" + name
		}
		link, err := tarStringStrict(header[157:257])
		if err != nil {
			return nil, err
		}
		if typeflag == 'L' || typeflag == 'K' || typeflag == 'x' {
			if longName != "" || longLink != "" || pax != nil {
				return nil, errors.New("stacked tar extensions forbidden")
			}
			data, err := readTarPayload(reader, size, 4096)
			if err != nil {
				return nil, err
			}
			switch typeflag {
			case 'L':
				longName = strings.TrimSuffix(string(data), "\x00")
			case 'K':
				longLink = strings.TrimSuffix(string(data), "\x00")
			case 'x':
				pax, err = parsePAX(data)
				if err != nil {
					return nil, err
				}
			}
			continue
		}
		if typeflag == 'g' {
			return nil, errors.New("global PAX header forbidden")
		}
		if longName != "" {
			name, longName = longName, ""
		}
		if longLink != "" {
			link, longLink = longLink, ""
		}
		if pax != nil {
			if value, ok := pax["path"]; ok {
				name = value
			}
			if value, ok := pax["linkpath"]; ok {
				link = value
			}
			pax = nil
		}
		path, err := normalizeMemberPath(name)
		if err != nil {
			return nil, err
		}
		mode, err := parseTarNumber(header[100:108])
		if err != nil || mode&^0777 != 0 {
			return nil, errors.New("tar mode invalid")
		}
		current := member{Path: path, Mode: mode, LinkTarget: link}
		var digest hash.Hash
		switch typeflag {
		case '0':
			if mode != 0644 && mode != 0755 {
				return nil, errors.New("regular mode invalid")
			}
			current.Type, current.Bytes = "REGULAR", size
			digest = sha256.New()
			var output io.WriteCloser
			if writer != nil {
				output, err = writer(current)
				if err != nil {
					return nil, err
				}
			}
			var target io.Writer = digest
			if output != nil {
				target = io.MultiWriter(digest, output)
			}
			if _, err := io.CopyN(target, reader, size); err != nil {
				if output != nil {
					_ = output.Close()
				}
				return nil, err
			}
			if output != nil {
				if err := output.Close(); err != nil {
					return nil, err
				}
			}
			current.SHA256 = hex.EncodeToString(digest.Sum(nil))
		case '5':
			if size != 0 || mode != 0755 || link != "" {
				return nil, errors.New("directory header invalid")
			}
			current.Type = "DIRECTORY"
		case '2':
			if size != 0 || mode != 0755 {
				return nil, errors.New("symlink header invalid")
			}
			if err := validateRawLinkTarget(link); err != nil {
				return nil, err
			}
			current.Type = "SYMLINK"
		case '1':
			return nil, errors.New("hardlink forbidden for exact source")
		default:
			return nil, fmt.Errorf("forbidden tar member type %q", typeflag)
		}
		if current.Type != "REGULAR" {
			if _, err := readTarPayload(reader, size, 0); err != nil {
				return nil, err
			}
		} else if padding := (-size) & 511; padding != 0 {
			if _, err := io.CopyN(io.Discard, reader, padding); err != nil {
				return nil, err
			}
		}
		result = append(result, current)
		if len(result) > exactEntries {
			return nil, errors.New("entry cap exceeded")
		}
	}
}

func validateExactTable(members []member) error {
	if len(members) != exactEntries {
		return fmt.Errorf("entry count %d is not exact", len(members))
	}
	byPath := make(map[string]member, len(members))
	paths := make([]string, 0, len(members))
	var directories, regular, symlinks int
	var expanded int64
	for _, item := range members {
		if _, exists := byPath[item.Path]; exists {
			return errors.New("duplicate raw path")
		}
		byPath[item.Path] = item
		paths = append(paths, item.Path)
		switch item.Type {
		case "DIRECTORY":
			directories++
		case "REGULAR":
			regular++
			expanded += item.Bytes
			if expanded > expandedBytesMax {
				return errors.New("expanded byte cap exceeded")
			}
		case "SYMLINK":
			symlinks++
		}
	}
	if root, ok := byPath["."]; !ok || root.Type != "DIRECTORY" || root.Mode != 0755 ||
		directories != exactDirectories || regular != exactRegular || symlinks != exactSymlinks || expanded != exactExpandedBytes {
		return errors.New("exact type/root inventory mismatch")
	}
	if err := validateExactCollisions(paths); err != nil {
		return err
	}
	for index := range members {
		if members[index].Type != "SYMLINK" {
			continue
		}
		resolved, err := resolveLinkTarget(members[index].Path, members[index].LinkTarget)
		if err != nil {
			return err
		}
		target, ok := byPath[resolved]
		if !ok || (target.Type != "REGULAR" && target.Type != "DIRECTORY") {
			return errors.New("symlink target is absent or not terminal")
		}
		members[index].ResolvedTarget = resolved
	}
	stage, ok := byPath[stage0Path]
	if !ok || stage.Type != "REGULAR" || stage.Bytes != stage0Bytes || stage.SHA256 != stage0SHA256 {
		return errors.New("stage0 member mismatch")
	}
	return nil
}

func normalizeMemberPath(name string) (string, error) {
	if !utf8.ValidString(name) || !norm.NFC.IsNormalString(name) || strings.IndexByte(name, 0) >= 0 || strings.HasPrefix(name, "/") {
		return "", errors.New("member path encoding invalid")
	}
	if name == expectedRoot {
		return ".", nil
	}
	prefix := expectedRoot + "/"
	if !strings.HasPrefix(name, prefix) {
		return "", errors.New("member has wrong top-level root")
	}
	path := strings.TrimPrefix(name, prefix)
	if len(path) == 0 || len([]byte(path)) > pathBytesMax {
		return "", errors.New("member path byte limit")
	}
	parts := strings.Split(path, "/")
	if len(parts) > depthMax {
		return "", errors.New("member depth limit")
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("member traversal component")
		}
	}
	return path, nil
}

func validateRawLinkTarget(target string) error {
	if target == "" || len([]byte(target)) > targetBytesMax || !utf8.ValidString(target) || !norm.NFC.IsNormalString(target) ||
		strings.HasPrefix(target, "/") || strings.IndexByte(target, 0) >= 0 {
		return errors.New("symlink target encoding invalid")
	}
	return nil
}

func resolveLinkTarget(path, target string) (string, error) {
	if err := validateRawLinkTarget(target); err != nil {
		return "", err
	}
	stack := []string{}
	if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
		stack = append(stack, strings.Split(path[:slash], "/")...)
	}
	for _, part := range strings.Split(target, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(stack) == 0 {
				return "", errors.New("symlink target escapes root")
			}
			stack = stack[:len(stack)-1]
		default:
			stack = append(stack, part)
		}
	}
	if len(stack) == 0 {
		return "", errors.New("symlink target resolves to root")
	}
	return strings.Join(stack, "/"), nil
}

func validateExactCollisions(paths []string) error {
	fold := cases.Fold()
	seen := map[string]string{}
	actual := map[string]bool{}
	for _, path := range paths {
		key := fold.String(norm.NFC.String(path))
		if prior, ok := seen[key]; ok && prior != path {
			actual[pairKey(prior, path)] = true
		} else {
			seen[key] = path
		}
	}
	expected := map[string]bool{}
	for _, pair := range exactCasePairs {
		expected[pairKey(pair[0], pair[1])] = true
	}
	if len(actual) != len(expected) {
		return errors.New("case-fold collision cardinality mismatch")
	}
	for pair := range expected {
		if !actual[pair] {
			return errors.New("case-fold collision allowlist mismatch")
		}
	}
	return nil
}

func pairKey(left, right string) string {
	if right < left {
		left, right = right, left
	}
	return left + "\x00" + right
}

func (m *materializer) prepareDirectories(members []member) error {
	if err := syscall.Fchmod(m.rootFD, 0755); err != nil {
		return err
	}
	rootIdentity, err := statIdentity(m.rootFD)
	if err != nil {
		return err
	}
	m.dirs = map[string]inodeIdentity{".": rootIdentity}
	dirs := append([]member(nil), members...)
	sort.Slice(dirs, func(i, j int) bool {
		left, right := strings.Count(dirs[i].Path, "/"), strings.Count(dirs[j].Path, "/")
		if left != right {
			return left < right
		}
		return dirs[i].Path < dirs[j].Path
	})
	for _, item := range dirs {
		if item.Type != "DIRECTORY" || item.Path == "." {
			continue
		}
		parent, base := splitParent(item.Path)
		parentFD, err := m.openVerifiedDirectory(parent)
		if err != nil {
			return err
		}
		if err := syscall.Mkdirat(int(parentFD.Fd()), base, uint32(item.Mode)); err != nil {
			_ = parentFD.Close()
			return err
		}
		m.created = append(m.created, item)
		child, err := openAt2(int(parentFD.Fd()), base, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
		_ = parentFD.Close()
		if err != nil {
			return err
		}
		if err := syscall.Fchmod(int(child.Fd()), uint32(item.Mode)); err != nil {
			_ = child.Close()
			return err
		}
		identity, err := statIdentity(int(child.Fd()))
		_ = child.Close()
		if err != nil {
			return err
		}
		m.dirs[item.Path] = identity
		if err := m.verifyDirectory(parent); err != nil {
			return err
		}
	}
	return nil
}

func (m *materializer) regularWriter(item member) (io.WriteCloser, error) {
	if item.Type != "REGULAR" {
		return nil, nil
	}
	parent, base := splitParent(item.Path)
	parentFD, err := m.openVerifiedDirectory(parent)
	if err != nil {
		return nil, err
	}
	file, err := openAt2(int(parentFD.Fd()), base, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, uint64(item.Mode))
	_ = parentFD.Close()
	if err != nil {
		return nil, err
	}
	m.created = append(m.created, item)
	if err := syscall.Fchmod(int(file.Fd()), uint32(item.Mode)); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := m.verifyDirectory(parent); err != nil {
		_ = file.Close()
		return nil, err
	}
	return &syncCloser{File: file}, nil
}

type syncCloser struct{ *os.File }

func (file *syncCloser) Close() error {
	if err := file.Sync(); err != nil {
		_ = file.File.Close()
		return err
	}
	return file.File.Close()
}

func (m *materializer) createSymlinks(members []member) error {
	for _, item := range members {
		if item.Type != "SYMLINK" {
			continue
		}
		parent, base := splitParent(item.Path)
		parentFD, err := m.openVerifiedDirectory(parent)
		if err != nil {
			return err
		}
		if err := symlinkAt(item.LinkTarget, int(parentFD.Fd()), base); err != nil {
			_ = parentFD.Close()
			return err
		}
		m.created = append(m.created, item)
		created, err := openAt2(int(parentFD.Fd()), base, oPath|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
		_ = parentFD.Close()
		if err != nil {
			return err
		}
		var createdStat syscall.Stat_t
		createdErr := syscall.Fstat(int(created.Fd()), &createdStat)
		_ = created.Close()
		if createdErr != nil || createdStat.Mode&syscall.S_IFMT != syscall.S_IFLNK {
			return errors.New("created symlink inode mismatch")
		}
		if err := m.verifyDirectory(parent); err != nil {
			return err
		}
		resolved, err := openAt2(m.rootFD, item.ResolvedTarget, oPath|syscall.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		_ = resolved.Close()
	}
	return nil
}

func (m *materializer) verifyCasePairs() error {
	for _, pair := range exactCasePairs {
		left, err := openAt2(m.rootFD, pair[0], oPath|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return err
		}
		right, err := openAt2(m.rootFD, pair[1], oPath|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
		if err != nil {
			_ = left.Close()
			return err
		}
		var ls, rs syscall.Stat_t
		leftErr, rightErr := syscall.Fstat(int(left.Fd()), &ls), syscall.Fstat(int(right.Fd()), &rs)
		_ = left.Close()
		_ = right.Close()
		if leftErr != nil || rightErr != nil || (ls.Dev == rs.Dev && ls.Ino == rs.Ino) {
			return errors.New("case-fold pair is not inode-distinct")
		}
	}
	return nil
}

func (m *materializer) verifyDirectoriesAndSync(members []member) error {
	for _, item := range members {
		if item.Type != "DIRECTORY" || item.Path == "." {
			continue
		}
		file, err := m.openVerifiedDirectory(item.Path)
		if err != nil {
			return err
		}
		err = file.Sync()
		_ = file.Close()
		if err != nil {
			return err
		}
	}
	return syscall.Fsync(m.rootFD)
}

func (m *materializer) rollback() error {
	var first error
	for index := len(m.created) - 1; index >= 0; index-- {
		item := m.created[index]
		flags := 0
		if item.Type == "DIRECTORY" {
			flags = atRemovedir
		}
		parent, base := splitParent(item.Path)
		parentFD, openErr := m.openVerifiedDirectory(parent)
		if openErr != nil {
			if first == nil {
				first = openErr
			}
			continue
		}
		err := unlinkAt(int(parentFD.Fd()), base, flags)
		_ = parentFD.Close()
		if err != nil && !errors.Is(err, syscall.ENOENT) && first == nil {
			first = err
		}
		if item.Type == "DIRECTORY" {
			delete(m.dirs, item.Path)
		}
	}
	m.created = nil
	return first
}

func (m *materializer) openVerifiedDirectory(path string) (*os.File, error) {
	expected, ok := m.dirs[path]
	if !ok {
		return nil, errors.New("directory inode was not prevalidated")
	}
	var file *os.File
	var err error
	if path == "." {
		file, err = duplicateFile(m.rootFD, "tree-root")
	} else {
		file, err = openAt2(m.rootFD, path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	}
	if err != nil {
		return nil, err
	}
	actual, err := statIdentity(int(file.Fd()))
	if err != nil || actual != expected {
		_ = file.Close()
		return nil, errors.New("directory parent stat drift")
	}
	return file, nil
}

func (m *materializer) verifyDirectory(path string) error {
	file, err := m.openVerifiedDirectory(path)
	if err != nil {
		return err
	}
	return file.Close()
}

func statIdentity(fd int) (inodeIdentity, error) {
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return inodeIdentity{}, err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return inodeIdentity{}, errors.New("directory inode type mismatch")
	}
	return inodeIdentity{device: uint64(stat.Dev), inode: stat.Ino}, nil
}

func splitParent(path string) (string, string) {
	if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
		return path[:slash], path[slash+1:]
	}
	return ".", path
}

func buildManifest(source sourceDocument, archiveDigest string, members []member) ([]byte, error) {
	rows := make([]any, len(members))
	sorted := append([]member(nil), members...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	var directories, regular, symlinks int
	var expanded int64
	var stage map[string]any
	for index, item := range sorted {
		row := map[string]any{"ordinal": index, "path": item.Path, "type": item.Type, "mode": item.Mode, "bytes": item.Bytes,
			"sha256": nil, "link_target": nil, "hardlink_group": nil}
		switch item.Type {
		case "DIRECTORY":
			directories++
		case "REGULAR":
			regular++
			expanded += item.Bytes
			row["sha256"] = item.SHA256
		case "SYMLINK":
			symlinks++
			row["link_target"] = item.LinkTarget
		}
		row["row_id"] = objectID("tetra.release.rust-tree-entry-row.v1", row)
		if item.Path == stage0Path {
			stage = row
		}
		rows[index] = row
	}
	if stage == nil {
		return nil, errors.New("stage0 row absent")
	}
	executable, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		return nil, err
	}
	producerSum := sha256.Sum256(executable)
	inputHasher := sha256.New()
	writeFramed(inputHasher, source.canonical)
	writeFramed(inputHasher, []byte(archiveDigest))
	archiveBinding := map[string]any{"kind": artifactBindingKind, "path": "rustc-1.97.1-src.tar.xz", "bytes": archiveBytes,
		"sha256": archiveDigest, "producer": "derive-rust-source-tree", "producer_sha256": hex.EncodeToString(producerSum[:]),
		"input_set_id": hex.EncodeToString(inputHasher.Sum(nil)), "rust_signature": source.signature}
	archiveBinding["binding_id"] = objectID("tetra.release.artifact-binding.v1", archiveBinding)
	limits := limitProfile()
	nonclaims := nonclaimSet([]string{"NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION", "NO_G0_BINDING"})
	orderedRows, err := orderedDigestBoundedE("tetra.release.rust-extracted-tree.v1.ordered-rows", rows, manifestBytesMax)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"schema": treeSchema, "source_row": source.value, "archive_binding": archiveBinding,
		"root_name": expectedRoot, "archive_profile": expectedProfile, "entry_count": len(rows),
		"directory_count": directories, "regular_count": regular, "symlink_count": symlinks,
		"hardlink_group_count": 0, "expanded_bytes": expanded, "rows": rows,
		"ordered_rows_sha256": orderedRows,
		"stage0_row":          stage, "limits": limits, "nonclaims": nonclaims}
	treeID, err := objectIDBoundedE("tetra.release.rust-extracted-tree.v1", body, manifestBytesMax)
	if err != nil {
		return nil, err
	}
	body["source_tree_id"] = treeID
	return canonicalValueBoundedE(body, manifestBytesMax)
}

func emitFailure(o options, source []byte, archiveDigest string, cause error) error {
	if o.receiptFD != 7 {
		return cause
	}
	diagnostic := canonicalValue(map[string]any{"failure": "RUST_TREE_INVALID", "message": cause.Error()})
	if len(diagnostic) > diagnosticBytesMax {
		diagnostic = canonicalValue(map[string]any{"failure": "RUST_TREE_INVALID", "message": "diagnostic truncated"})
	}
	diagnosticSum := sha256.Sum256(diagnostic)
	inputHasher := sha256.New()
	writeFramed(inputHasher, source)
	writeFramed(inputHasher, []byte(archiveDigest))
	executable, _ := os.ReadFile("/proc/self/exe")
	producerSum := sha256.Sum256(executable)
	body := map[string]any{"schema": failureSchema, "decision_id": decisionID, "producer": "derive-rust-source-tree",
		"producer_sha256": hex.EncodeToString(producerSum[:]), "command_row_id": commandRowID,
		"attempt_id": hex.EncodeToString(diagnosticSum[:]), "failure_class": "RUST_TREE_INVALID", "exit_status": 1,
		"input_set_id": hex.EncodeToString(inputHasher.Sum(nil)), "diagnostic_bytes": len(diagnostic),
		"diagnostic_sha256": hex.EncodeToString(diagnosticSum[:]), "publication_state": "NO_PUBLICATION",
		"limits": limitProfile(), "nonclaims": nonclaimSet([]string{"NO_ACCEPTING_ARTIFACT", "NO_EXTERNAL_PUBLICATION"})}
	body["receipt_id"] = objectID("tetra.release.failure-receipt.v1", body)
	return writeNewFD(o.receiptFD, canonicalValue(body))
}

func limitProfile() map[string]any {
	body := map[string]any{"schema": limitSchema, "profile_kind": "RUST_1_97_1_SOURCE_V2", "cpu_max": 1,
		"wall_seconds": 7200, "rss_bytes": 2147483648, "fd_max": 8, "pids_max": 1,
		"output_bytes": manifestBytesMax, "log_bytes": diagnosticBytesMax, "instruction_cap": 0, "jobs": 1, "swap_bytes": 0}
	body["limits_id"] = objectID("tetra.release.limit-profile.v1", body)
	return body
}

func nonclaimSet(claims []string) map[string]any {
	sort.Strings(claims)
	rows := make([]any, len(claims))
	for i := range claims {
		rows[i] = claims[i]
	}
	body := map[string]any{"schema": nonclaimSchema, "claim_count": len(claims), "claims": claims,
		"ordered_claims_sha256": orderedDigest("tetra.release.nonclaim-set.v1.ordered-rows", rows)}
	body["nonclaim_set_id"] = objectID("tetra.release.nonclaim-set.v1", body)
	return body
}

func parsePAX(data []byte) (map[string]string, error) {
	result := map[string]string{}
	for len(data) > 0 {
		space := bytes.IndexByte(data, ' ')
		if space <= 0 {
			return nil, errors.New("malformed PAX record")
		}
		length, err := strconv.Atoi(string(data[:space]))
		if err != nil || length <= space+3 || length > len(data) || data[length-1] != '\n' {
			return nil, errors.New("malformed PAX length")
		}
		record := data[space+1 : length-1]
		equal := bytes.IndexByte(record, '=')
		if equal <= 0 {
			return nil, errors.New("malformed PAX key")
		}
		key, value := string(record[:equal]), string(record[equal+1:])
		if key != "path" && key != "linkpath" {
			return nil, errors.New("unrecognized PAX key")
		}
		if _, duplicate := result[key]; duplicate {
			return nil, errors.New("duplicate PAX key")
		}
		result[key] = value
		data = data[length:]
	}
	return result, nil
}

func readTarPayload(reader io.Reader, size int64, limit int64) ([]byte, error) {
	if limit > 0 && size > limit {
		return nil, errors.New("tar extension limit exceeded")
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(reader, data); err != nil {
		return nil, err
	}
	if padding := (-size) & 511; padding != 0 {
		if _, err := io.CopyN(io.Discard, reader, padding); err != nil {
			return nil, err
		}
	}
	return data, nil
}

func parseTarNumber(field []byte) (int64, error) {
	if len(field) == 0 {
		return 0, errors.New("empty tar number")
	}
	if field[0]&0x80 != 0 {
		if field[0]&0x40 != 0 {
			return 0, errors.New("negative tar number")
		}
		value := int64(field[0] & 0x3f)
		for _, b := range field[1:] {
			if value > (int64(^uint64(0)>>1)-int64(b))/256 {
				return 0, errors.New("tar number overflow")
			}
			value = value<<8 | int64(b)
		}
		return value, nil
	}
	text := strings.Trim(string(field), " \x00")
	if text == "" {
		return 0, nil
	}
	return strconv.ParseInt(text, 8, 64)
}

func validateTarOwnership(header []byte) error {
	uid, uidErr := parseTarNumber(header[108:116])
	gid, gidErr := parseTarNumber(header[116:124])
	devMajor, majorErr := parseTarNumber(header[329:337])
	devMinor, minorErr := parseTarNumber(header[337:345])
	mtime, mtimeErr := parseTarNumber(header[136:148])
	user, userErr := tarStringStrict(header[265:297])
	group, groupErr := tarStringStrict(header[297:329])
	if uidErr != nil || gidErr != nil || majorErr != nil || minorErr != nil || mtimeErr != nil || userErr != nil || groupErr != nil ||
		uid != 0 || gid != 0 || devMajor != 0 || devMinor != 0 || mtime < 0 || user != "" || group != "" {
		return errors.New("tar ownership or device metadata invalid")
	}
	return nil
}

func containsNonzero(value []byte) bool {
	for _, item := range value {
		if item != 0 {
			return true
		}
	}
	return false
}

func verifyTarChecksum(header []byte) error {
	expected, err := parseTarNumber(header[148:156])
	if err != nil {
		return err
	}
	var sum int64
	for index, value := range header {
		if index >= 148 && index < 156 {
			sum += ' '
		} else {
			sum += int64(value)
		}
	}
	if sum != expected {
		return errors.New("tar checksum mismatch")
	}
	return nil
}

func tarStringStrict(field []byte) (string, error) {
	if index := bytes.IndexByte(field, 0); index >= 0 {
		if containsNonzero(field[index+1:]) {
			return "", errors.New("tar string has nonzero padding")
		}
		field = field[:index]
	}
	return string(field), nil
}

func openAt2(rootFD int, path string, flags int, mode uint64) (*os.File, error) {
	pointer, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, err
	}
	how := openHow{Flags: uint64(flags), Mode: mode, Resolve: resolveBeneath | resolveNoMagicLinks | resolveNoSymlinks}
	fd, _, errno := syscall.Syscall6(sysOpenat2, uintptr(rootFD), uintptr(unsafe.Pointer(pointer)), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, path), nil
}

func symlinkAt(target string, rootFD int, path string) error {
	targetPointer, err := syscall.BytePtrFromString(target)
	if err != nil {
		return err
	}
	pathPointer, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall(syscall.SYS_SYMLINKAT, uintptr(unsafe.Pointer(targetPointer)), uintptr(rootFD), uintptr(unsafe.Pointer(pathPointer)))
	if errno != 0 {
		return errno
	}
	return nil
}

func unlinkAt(rootFD int, path string, flags int) error {
	pointer, err := syscall.BytePtrFromString(path)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall(syscall.SYS_UNLINKAT, uintptr(rootFD), uintptr(unsafe.Pointer(pointer)), uintptr(flags))
	if errno != 0 {
		return errno
	}
	return nil
}

func requireEmptyDirectory(fd int) error {
	duplicate, err := syscall.Dup(fd)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(duplicate), "tree-root")
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.IsDir() {
		return errors.New("output tree fd is not a directory")
	}
	names, err := file.Readdirnames(1)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if len(names) != 0 {
		return errors.New("output tree is not empty")
	}
	return nil
}

func requireNewFD(fd int) error {
	var info syscall.Stat_t
	if err := syscall.Fstat(fd, &info); err != nil || info.Mode&syscall.S_IFMT != syscall.S_IFREG || info.Size != 0 {
		return errors.New("output descriptor is not new")
	}
	return nil
}

func duplicateFile(fd int, name string) (*os.File, error) {
	duplicate, err := syscall.Dup(fd)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(duplicate), name), nil
}

func readBoundedFD(fd, limit int) ([]byte, error) {
	file, err := duplicateFile(fd, "input")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil || len(data) > limit {
		return nil, errors.New("input byte limit exceeded")
	}
	return data, nil
}

func writeNewFD(fd int, data []byte) error {
	if err := requireNewFD(fd); err != nil {
		return err
	}
	file, err := duplicateFile(fd, "output")
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Sync()
}

func clearOutputFD(fd int) error {
	if err := syscall.Ftruncate(fd, 0); err != nil {
		return err
	}
	_, err := syscall.Seek(fd, 0, io.SeekStart)
	return err
}

func equalMembers(left, right []member) bool {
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

func canonicalValue(value any) []byte {
	return canonicalValueBounded(value, canonical.MaxInputBytes)
}

func canonicalValueBounded(value any, limit int) []byte {
	result, err := canonicalValueBoundedE(value, limit)
	if err != nil {
		panic(err)
	}
	return result
}

func canonicalValueBoundedE(value any, limit int) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	result, err := canonical.CanonicalizeBounded(raw, limit)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func objectID(domain string, body map[string]any) string {
	return objectIDBounded(domain, body, canonical.MaxInputBytes)
}

func objectIDBounded(domain string, body map[string]any, limit int) string {
	result, err := objectIDBoundedE(domain, body, limit)
	if err != nil {
		panic(err)
	}
	return result
}

func objectIDBoundedE(domain string, body map[string]any, limit int) (string, error) {
	payload, err := canonicalValueBoundedE(body, limit)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, _ = h.Write([]byte(domain))
	_, _ = h.Write([]byte{0})
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(payload)))
	_, _ = h.Write(length[:])
	_, _ = h.Write(payload)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func orderedDigest(domain string, rows []any) string {
	return orderedDigestBounded(domain, rows, canonical.MaxInputBytes)
}

func orderedDigestBounded(domain string, rows []any, limit int) string {
	result, err := orderedDigestBoundedE(domain, rows, limit)
	if err != nil {
		panic(err)
	}
	return result
}

func orderedDigestBoundedE(domain string, rows []any, limit int) (string, error) {
	payload, err := canonicalValueBoundedE(rows, limit)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, _ = h.Write([]byte(domain))
	_, _ = h.Write([]byte{0})
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(payload)))
	_, _ = h.Write(length[:])
	_, _ = h.Write(payload)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeFramed(writer io.Writer, value []byte) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = writer.Write(length[:])
	_, _ = writer.Write(value)
}

func hasExactKeys(value map[string]any, keys []string) bool {
	if len(value) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := value[key]; !ok {
			return false
		}
	}
	return true
}

func cloneWithout(value map[string]any, key string) map[string]any {
	result := make(map[string]any, len(value)-1)
	for name, item := range value {
		if name != key {
			result[name] = item
		}
	}
	return result
}

func stringField(value map[string]any, key string) string {
	result, _ := value[key].(string)
	return result
}

func intField(value map[string]any, key string) int64 {
	switch number := value[key].(type) {
	case json.Number:
		result, err := strconv.ParseInt(string(number), 10, 64)
		if err == nil && result >= 0 && result <= 9007199254740991 {
			return result
		}
	case float64:
		return int64(number)
	case int:
		return int64(number)
	case int64:
		return number
	}
	return -1
}

func arrayField(value map[string]any, key string) ([]any, bool) {
	result, ok := value[key].([]any)
	return result, ok
}

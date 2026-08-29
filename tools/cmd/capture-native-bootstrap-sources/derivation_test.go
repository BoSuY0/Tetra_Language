package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDecodeDebianIndexRequiresAndExpandsXZBytes(t *testing.T) {
	compressed, err := base64.StdEncoding.DecodeString("/Td6WFoAAATm1rRGBMBflwEhARYAAAAAAAAAAFc62EjgAJYAV10AKBhIZtvaMIX+Fu6oLZ/4Oa1ztcCA1+Iz5Vp+IFSm+y3VjVH1emOi3TQcW3ZkOBRVYps8e6eOo4WQ9pyowJTre+ZaA25pJDQ87VYchB7FOwUEoN/Q7YEAAADTf9k/opaq4gABe5cBAAAAurUqebHEZ/sCAAAAAARZWg==")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeDebianIndex(compressed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(decoded, []byte("Package: root\n")) {
		t.Fatalf("decoded index = %q", decoded)
	}
	if _, err := decodeDebianIndex([]byte("Package: uncompressed\n")); err == nil {
		t.Fatal("uncompressed Debian index accepted")
	}
}

func TestDeriveOfficialDebianClosureWhenRequested(t *testing.T) {
	root := os.Getenv("TETRA_TEST_DEBIAN_ROOTS_DIR")
	if root == "" {
		t.Skip("official Debian roots not requested")
	}
	readIndex := func(name string) []byte {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := decodeDebianIndex(raw)
		if err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	closure, err := deriveDebianClosure(
		readIndex("Packages-all.xz"), readIndex("Packages-amd64.xz"), readIndex("Sources.xz"),
		strings.Fields("bash bc binutils bison build-essential bzip2 coreutils diffutils file findutils flex g++ gawk gcc grep gzip libssl-dev make patch perl pkgconf python3 qemu-system-x86 sed tar xz-utils"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(closure.Packages) != 197 || len(closure.Sources) != 414 {
		t.Fatalf("official closure changed: packages=%d sources=%d", len(closure.Packages), len(closure.Sources))
	}
}

func TestVerifyOfficialDebianSignedIndexesWhenRequested(t *testing.T) {
	root := os.Getenv("TETRA_TEST_DEBIAN_ROOTS_DIR")
	keyringPath := os.Getenv("TETRA_TEST_DEBIAN_KEYRING")
	if root == "" || keyringPath == "" {
		t.Skip("official Debian signature replay not requested")
	}
	read := func(path string) []byte {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	inRelease := read(filepath.Join(root, "InRelease"))
	keyring := read(keyringPath)
	stage := func(raw []byte) stagedObject {
		file, err := os.CreateTemp(t.TempDir(), "debian-auth")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(raw); err != nil {
			t.Fatal(err)
		}
		return stagedObject{capturedObject: capturedObject{bytes: uint64(len(raw)), sha256: digestBytes(raw)}, file: file}
	}
	objects := func(source []byte) []map[string]any {
		return []map[string]any{
			{"kind": "SOURCE_INDEX", "bytes": json.Number(strconv.Itoa(len(source))), "sha256": digestBytes(source), "signer_fingerprint": ""},
			{
				"kind": "SIGNED_INDEX", "object_id": "AUTH-DEBIAN-BOOKWORM-INRELEASE",
				"bytes":              json.Number(strconv.Itoa(len(inRelease))),
				"sha256":             digestBytes(inRelease),
				"signer_fingerprint": debianSignerOne + "+" + debianSignerTwo,
			},
			{
				"kind": "KEYRING", "object_id": "AUTH-DEBIAN-ARCHIVE-KEYRING",
				"bytes":              json.Number(strconv.Itoa(len(keyring))),
				"sha256":             digestBytes(keyring),
				"signer_fingerprint": debianSignerOne + "+" + debianSignerTwo,
			},
		}
	}
	for _, fixture := range []struct {
		name, path, sha string
		bytes           uint64
	}{
		{"Packages-all.xz", "/archive/debian/20260715T000000Z/dists/bookworm/main/binary-all/Packages.xz", "743228b0bd99db92c91c5c133952cea0ff0c93a2b5b47a058973f3cab40d6481", 4231936},
		{"Packages-amd64.xz", "/archive/debian/20260715T000000Z/dists/bookworm/main/binary-amd64/Packages.xz", "9e0b5aabb2465b3d2e7a7fe27f9913846277833f7a2826e7767acccff5b588c5", 8790396},
		{"Sources.xz", "/archive/debian/20260715T000000Z/dists/bookworm/main/source/Sources.xz", "92d11a035571df011f06f28c61cb9825130ef1d92abb2f2e0525e8674dc44af8", 9491888},
	} {
		sourceRaw := read(filepath.Join(root, fixture.name))
		staged := []stagedObject{stage(sourceRaw), stage(inRelease), stage(keyring)}
		byDigest := map[string]int{
			digestBytes(sourceRaw): 0,
			digestBytes(inRelease): 1,
			digestBytes(keyring):   2,
		}
		source := sourceModel{path: fixture.path, expectedBytes: fixture.bytes, expectedSHA256: fixture.sha, authenticationMode: "OPENPGP_THRESHOLD_2_SIGNED_INDEX_V1", authenticationObjects: objects(sourceRaw)}
		if err := verifyDebianSignedIndex(source, staged, byDigest, keyring); err != nil {
			t.Fatalf("%s: %v", fixture.name, err)
		}
	}

	packageRaw := read(filepath.Join(root, "Packages-all.xz"))
	staged := []stagedObject{stage(packageRaw), stage(inRelease), stage(keyring)}
	byDigest := map[string]int{digestBytes(packageRaw): 0, digestBytes(inRelease): 1, digestBytes(keyring): 2}
	valid := sourceModel{
		path:                  "/archive/debian/20260715T000000Z/dists/bookworm/main/binary-all/Packages.xz",
		expectedBytes:         4231936,
		expectedSHA256:        "743228b0bd99db92c91c5c133952cea0ff0c93a2b5b47a058973f3cab40d6481",
		authenticationMode:    "OPENPGP_THRESHOLD_2_SIGNED_INDEX_V1",
		authenticationObjects: objects(packageRaw),
	}
	for _, mutation := range []struct {
		name   string
		mutate func(*sourceModel, []byte) []byte
	}{
		{"source digest", func(source *sourceModel, key []byte) []byte {
			source.expectedSHA256 = strings.Repeat("0", 64)
			return key
		}},
		{"source path", func(source *sourceModel, key []byte) []byte {
			source.path = "/archive/debian/20260715T000000Z/dists/trixie/main/binary-all/Packages.xz"
			return key
		}},
		{"keyring", func(_ *sourceModel, key []byte) []byte {
			changed := append([]byte(nil), key...)
			changed[0] ^= 1
			return changed
		}},
	} {
		t.Run("rejects "+mutation.name, func(t *testing.T) {
			source := valid
			candidateKeyring := mutation.mutate(&source, keyring)
			if err := verifyDebianSignedIndex(source, staged, byDigest, candidateKeyring); err == nil {
				t.Fatal("expected fail-closed signed-index rejection")
			}
		})
	}
	for _, mutation := range []struct {
		name   string
		mutate func(*sourceModel)
	}{
		{"extra key object", func(source *sourceModel) {
			source.authenticationObjects = append(source.authenticationObjects, map[string]any{
				"kind": "KEY", "bytes": json.Number(strconv.Itoa(len(keyring))), "sha256": digestBytes(keyring), "signer_fingerprint": "",
			})
		}},
		{"divergent InRelease bytes", func(source *sourceModel) {
			source.authenticationObjects[2]["bytes"] = json.Number(strconv.Itoa(len(keyring)))
			source.authenticationObjects[2]["sha256"] = digestBytes(keyring)
		}},
	} {
		t.Run("rejects "+mutation.name, func(t *testing.T) {
			source := valid
			source.authenticationObjects = append([]map[string]any(nil), valid.authenticationObjects...)
			for index := range source.authenticationObjects {
				clone := make(map[string]any, len(source.authenticationObjects[index]))
				for key, value := range source.authenticationObjects[index] {
					clone[key] = value
				}
				source.authenticationObjects[index] = clone
			}
			mutation.mutate(&source)
			if err := verifyDebianSignedIndex(source, staged, byDigest, keyring); err == nil {
				t.Fatal("expected exact Debian authentication closure rejection")
			}
		})
	}
}

func TestDebianKeyringCannotAuthorizeUpstreamReleaseSignatureWhenRequested(t *testing.T) {
	archivePath := os.Getenv("TETRA_TEST_UPSTREAM_ARCHIVE")
	signaturePath := os.Getenv("TETRA_TEST_UPSTREAM_SIGNATURE")
	pinnedKeyPath := os.Getenv("TETRA_TEST_UPSTREAM_KEY")
	debianKeyringPath := os.Getenv("TETRA_TEST_DEBIAN_KEYRING")
	if archivePath == "" || signaturePath == "" || pinnedKeyPath == "" || debianKeyringPath == "" {
		t.Skip("upstream-versus-Debian OpenPGP counterexample not requested")
	}
	read := func(path string) []byte {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	archive := read(archivePath)
	signature := read(signaturePath)
	pinnedKey := read(pinnedKeyPath)
	debianKeyring := read(debianKeyringPath)
	const fingerprint = "34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48"
	if err := verifyDetachedOpenPGPBytes(archive, signature, pinnedKey, fingerprint); err != nil {
		t.Fatalf("exact upstream key rejected valid release signature: %v", err)
	}
	if err := verifyDetachedOpenPGPBytes(archive, signature, debianKeyring, fingerprint); err == nil {
		t.Fatal("Debian archive keyring unexpectedly authorized the Freedesktop release signature")
	}
	stage := func(raw []byte) stagedObject {
		file, err := os.CreateTemp(t.TempDir(), "openpgp-authority")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(raw); err != nil {
			t.Fatal(err)
		}
		return stagedObject{capturedObject: capturedObject{bytes: uint64(len(raw)), sha256: digestBytes(raw)}, file: file}
	}
	staged := []stagedObject{stage(archive), stage(signature), stage(pinnedKey)}
	byDigest := map[string]int{digestBytes(archive): 0, digestBytes(signature): 1, digestBytes(pinnedKey): 2}
	source := sourceModel{
		expectedBytes: uint64(len(archive)), expectedSHA256: digestBytes(archive),
		authenticationMode: "OPENPGP_DETACHED_V1",
		authenticationObjects: []map[string]any{
			{"kind": "SOURCE_ARCHIVE", "sha256": digestBytes(archive), "signer_fingerprint": fingerprint},
			{"kind": "DETACHED_SIGNATURE", "sha256": digestBytes(signature), "signer_fingerprint": fingerprint},
			{"kind": "KEY", "sha256": digestBytes(pinnedKey), "signer_fingerprint": fingerprint},
		},
	}
	if err := verifyOpenPGPProfile(source, staged, byDigest); err != nil {
		t.Fatalf("V13 source-row key must authorize independently of Debian fd 5: %v", err)
	}
}

func TestVerifyOfficialLinuxXZSignatureWhenRequested(t *testing.T) {
	archivePath := os.Getenv("TETRA_TEST_LINUX_ARCHIVE")
	signaturePath := os.Getenv("TETRA_TEST_LINUX_SIGNATURE")
	keyPath := os.Getenv("TETRA_TEST_LINUX_KEY")
	if archivePath == "" || signaturePath == "" || keyPath == "" {
		t.Skip("official Linux XZ signature replay not requested")
	}
	openStage := func(path, sha string, size uint64) stagedObject {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return stagedObject{capturedObject: capturedObject{bytes: size, sha256: sha}, file: file}
	}
	const archiveSHA = "ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045"
	const signatureSHA = "8a6f5151734c4a4838890c1bb806f66e920343fec0290e54f1ecb781ca04a007"
	const keySHA = "61b758f0d4a386fc83565b92cfd6c05879573df0e96d44b71a5a3e19e1a8581a"
	staged := []stagedObject{
		openStage(archivePath, archiveSHA, 154507736), openStage(signaturePath, signatureSHA, 991), openStage(keyPath, keySHA, 3576),
	}
	defer closeStages(staged)
	byDigest := map[string]int{archiveSHA: 0, signatureSHA: 1, keySHA: 2}
	source := sourceModel{
		sourceID: "SL-LINUX-6_18_38", expectedBytes: 154507736, expectedSHA256: archiveSHA,
		authenticationMode: "OPENPGP_DETACHED_XZ_TAR_KERNEL_V1",
		authenticationObjects: []map[string]any{
			{"kind": "SOURCE_ARCHIVE", "sha256": archiveSHA, "signer_fingerprint": "647F28654894E3BD457199BE38DBBDC86092693E"},
			{"kind": "DETACHED_SIGNATURE", "sha256": signatureSHA, "signer_fingerprint": "647F28654894E3BD457199BE38DBBDC86092693E"},
			{"kind": "KEY", "sha256": keySHA, "signer_fingerprint": "647F28654894E3BD457199BE38DBBDC86092693E"},
		},
	}
	if err := verifyOpenPGPProfile(source, staged, byDigest); err != nil {
		t.Fatalf("official Linux XZ signature replay: %v", err)
	}
}

func TestVerifyOfficialQEMUPostExpirySignatureWhenRequested(t *testing.T) {
	archivePath := os.Getenv("TETRA_TEST_QEMU_ARCHIVE")
	signaturePath := os.Getenv("TETRA_TEST_QEMU_SIGNATURE")
	keyPath := os.Getenv("TETRA_TEST_QEMU_KEY")
	if archivePath == "" || signaturePath == "" || keyPath == "" {
		t.Skip("official QEMU post-expiry signature replay not requested")
	}
	openStage := func(path, sha string, size uint64) stagedObject {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return stagedObject{capturedObject: capturedObject{bytes: size, sha256: sha}, file: file}
	}
	const archiveSHA = "3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5"
	const signatureSHA = "90930d077385f63676da944f9e849767eca75a25657425d7bdae968af7aaf811"
	const keySHA = "0ce28d0b02f2e36286be047e1c76558421c8b6324f729462a753cf6cb20fe368"
	staged := []stagedObject{
		openStage(archivePath, archiveSHA, 141403712), openStage(signaturePath, signatureSHA, 310), openStage(keyPath, keySHA, 2317),
	}
	defer closeStages(staged)
	byDigest := map[string]int{archiveSHA: 0, signatureSHA: 1, keySHA: 2}
	source := sourceModel{
		sourceID: "SL-QEMU-11_0_2", expectedBytes: 141403712, expectedSHA256: archiveSHA,
		authenticationMode: "OPENPGP_DETACHED_EXACT_POST_EXPIRY_V1",
		authenticationObjects: []map[string]any{
			{"kind": "SOURCE_ARCHIVE", "sha256": archiveSHA, "signer_fingerprint": "CEACC9E15534EBABB82D3FA03353C9CEF108B584"},
			{"kind": "DETACHED_SIGNATURE", "sha256": signatureSHA, "signer_fingerprint": "CEACC9E15534EBABB82D3FA03353C9CEF108B584"},
			{"kind": "KEY", "sha256": keySHA, "signer_fingerprint": "CEACC9E15534EBABB82D3FA03353C9CEF108B584"},
		},
	}
	if err := verifyOpenPGPProfile(source, staged, byDigest); err != nil {
		t.Fatalf("official QEMU post-expiry signature replay: %v", err)
	}
	strict := source
	strict.authenticationMode = "OPENPGP_DETACHED_V1"
	if err := verifyOpenPGPProfile(strict, staged, byDigest); err == nil {
		t.Fatal("official post-expiry QEMU signature unexpectedly passed strict lifetime policy")
	}
}

func TestDeriveOfficialSelectedReleaseRowsWhenRequested(t *testing.T) {
	fixtures := []struct {
		name, environment, sourceID, project, version, filename, kind, sha string
		size                                                               uint64
	}{
		{"Mako", "TETRA_TEST_PYPI_MAKO_API", "SL-MAKO-1_3_12", "Mako", "1.3.12", "mako-1.3.12.tar.gz", "PYPI_SELECTED_ROW_V1", "99e34eaafbae2ec4eeb6b1460ba7678c6e3a3d20f41272e5082bd55262baedaa", 564},
		{"MarkupSafe", "TETRA_TEST_PYPI_MARKUPSAFE_API", "SL-MARKUPSAFE-3_0_3", "MarkupSafe", "3.0.3", "markupsafe-3.0.3.tar.gz", "PYPI_SELECTED_ROW_V1", "c0f8bca50593fca9755db0794e2e582baccee8b4772b3c5bc23274f0387f8419", 578},
		{"PyYAML", "TETRA_TEST_PYPI_PYYAML_API", "SL-PYYAML-6_0_3", "PyYAML", "6.0.3", "pyyaml-6.0.3.tar.gz", "PYPI_SELECTED_ROW_V1", "2974da2e33e2c97a43b605bbb75256348264ca49756872841131aface8e32dc0", 567},
		{"packaging", "TETRA_TEST_PYPI_PACKAGING_API", "SL-PACKAGING-26_2", "packaging", "26.2", "packaging-26.2.tar.gz", "PYPI_SELECTED_ROW_V1", "1eba3d3d4bc252bb13246f1e208f588d004ea48f365f38bdecf144d5a21069fc", 573},
		{"LLVM", "TETRA_TEST_GITHUB_LLVM_RELEASE_API", "SL-LLVM-22_1_8", "LLVM", "22.1.8", "llvm-project-22.1.8.src.tar.xz", "GITHUB_RELEASE_ASSET_ROW_V1", "0977a8b84dfce5099a3c77246cdec030dc2f94062233329fcf5bb8d1bd1fa833", 623},
	}
	requested := false
	for _, fixture := range fixtures {
		path := os.Getenv(fixture.environment)
		if path == "" {
			continue
		}
		requested = true
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		source := sourceModel{sourceID: fixture.sourceID, expectedBytes: 0, value: map[string]any{
			"project": fixture.project, "version": fixture.version, "filename": fixture.filename,
		}}
		object := map[string]any{"kind": fixture.kind, "bytes": json.Number(strconv.FormatUint(fixture.size, 10)), "sha256": fixture.sha}
		selected, err := deriveSelectedAuthenticationRow(source, object, raw)
		if err != nil {
			t.Fatalf("%s: %v", fixture.name, err)
		}
		if uint64(len(selected)) != fixture.size || digestBytes(selected) != fixture.sha {
			t.Fatalf("%s selected row = %d %s", fixture.name, len(selected), digestBytes(selected))
		}
	}
	if !requested {
		t.Skip("official selected release-row replay not requested")
	}
}

func TestDeriveOfficialLiveBootstrapClosureWhenRequested(t *testing.T) {
	archivePath := os.Getenv("TETRA_TEST_LIVE_BOOTSTRAP_ARCHIVE")
	if archivePath == "" {
		t.Skip("official live-bootstrap archive not requested")
	}
	raw, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	root := "live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4"
	closure, err := deriveLiveBootstrapClosure(raw, root, "steps/manifest", "steps", "gcc-10.5.0", "https://live-bootstrap.stikonas.eu")
	if err != nil {
		t.Fatal(err)
	}
	if len(closure) != 283 || closure[len(closure)-1].Step != "gcc-10.5.0" {
		t.Fatalf("official live-bootstrap closure rows=%d last=%#v", len(closure), closure[len(closure)-1])
	}
	if closure[0].URL != "https://live-bootstrap.stikonas.eu/mes-0.27.1.tar.gz" || closure[0].SHA256 != "183a40ea47ea49f8a1e3bd1b9d12e676374d64d63bc79e7bc1ae7d673dfdf25d" {
		t.Fatalf("first official live-bootstrap row = %#v", closure[0])
	}
}

func TestGitObservationTransportRejectsRequestsOutsideFrozenRepository(t *testing.T) {
	request, err := http.NewRequest(http.MethodGet, "https://127.0.0.1:1/not-glibc/info/refs?service=git-upload-pack", nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &gitObservationTransport{
		roots:       x509.NewCertPool(),
		sourceID:    "SL-GLIBC-GIT-1C9988E",
		allowedHost: "sourceware.org",
		allowedPath: "/git/glibc.git",
	}
	if _, err := transport.RoundTrip(request); err == nil || err.Error() != "Git smart-HTTP request outside frozen repository" {
		t.Fatalf("outside request error = %v", err)
	}
}

func TestDeriveDebianClosureUsesFrozenDependencyPolicy(t *testing.T) {
	all := []byte("Package: docs\nVersion: 1\nArchitecture: all\nFilename: pool/docs_1_all.deb\nSize: 3\nSHA256: " + testSHA('d') + "\n\n")
	amd64 := []byte("Package: root\nVersion: 1\nArchitecture: amd64\nPre-Depends: pre (>= 1)\nDepends: missing | real (>= 2), virtual\nFilename: pool/root_1_amd64.deb\nSize: 4\nSHA256: " + testSHA('a') + "\nSource: rootsrc (1)\n\n" +
		"Package: pre\nVersion: 1\nArchitecture: amd64\nFilename: pool/pre_1_amd64.deb\nSize: 5\nSHA256: " + testSHA('b') + "\n\n" +
		"Package: real\nVersion: 2\nArchitecture: amd64\nFilename: pool/real_2_amd64.deb\nSize: 6\nSHA256: " + testSHA('c') + "\n\n" +
		"Package: provider-z\nVersion: 9\nArchitecture: amd64\nProvides: virtual (= 3)\nFilename: pool/provider-z_9_amd64.deb\nSize: 7\nSHA256: " + testSHA('e') + "\n\n" +
		"Package: provider-a\nVersion: 8\nArchitecture: amd64\nProvides: virtual (= 3)\nFilename: pool/provider-a_8_amd64.deb\nSize: 8\nSHA256: " + testSHA('f') + "\n\n")
	sources := []byte("Package: rootsrc\nVersion: 1\nDirectory: pool/r\nFiles:\n abc 10 rootsrc_1.orig.tar.xz\nChecksums-Sha256:\n " + testSHA('9') + " 10 rootsrc_1.orig.tar.xz\n\n")

	got, err := deriveDebianClosure(all, amd64, sources, []string{"root"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"root", "pre", "real", "provider-a"}
	if len(got.Packages) != len(want) {
		t.Fatalf("packages = %#v", got.Packages)
	}
	for index, name := range want {
		if got.Packages[index].Package != name {
			t.Fatalf("package[%d] = %s, want %s", index, got.Packages[index].Package, name)
		}
	}
	if len(got.Sources) != 1 || got.Sources[0].Filename != "pool/r/rootsrc_1.orig.tar.xz" || got.Sources[0].Bytes != 10 {
		t.Fatalf("sources = %#v", got.Sources)
	}
}

func TestDeriveLiveBootstrapClosureStopsAtCutAndUsesExactHTTPSMirror(t *testing.T) {
	repository := makeTar(t, map[string][]byte{
		"steps/manifest":           []byte("build: seed\nbuild: gcc-10.5.0\nbuild: gcc-15.2.0\n"),
		"steps/seed/sources":       []byte("f http://forbidden.invalid/a.tar " + testSHA('1') + "\nf https://mirror-a.invalid/a.tar " + testSHA('1') + "\nf https://mirror-b.invalid/a.tar " + testSHA('1') + "\n"),
		"steps/gcc-10.5.0/sources": []byte("f https://mirror.invalid/gcc.tar.xz " + testSHA('2') + "\n"),
		"steps/gcc-15.2.0/sources": []byte("f https://mirror.invalid/future.tar.xz " + testSHA('3') + "\n"),
	})
	got, err := deriveLiveBootstrapClosure(repository, "", "steps/manifest", "steps", "gcc-10.5.0", "https://live-bootstrap.stikonas.eu")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].URL != "https://live-bootstrap.stikonas.eu/a.tar" || got[1].Filename != "gcc.tar.xz" {
		t.Fatalf("closure = %#v", got)
	}
}

func TestDeriveLiveBootstrapClosureStripsOnlyBoundArchiveRoot(t *testing.T) {
	repository := makeTar(t, map[string][]byte{
		liveBootstrapArchiveRoot + "/steps/manifest":     []byte("build: seed\nbuild: gcc-10.5.0\n"),
		liveBootstrapArchiveRoot + "/steps/seed/sources": []byte("f https://mirror.invalid/seed.tar " + testSHA('1') + "\n"),
	})
	got, err := deriveLiveBootstrapClosure(repository, liveBootstrapArchiveRoot, "steps/manifest", "steps", "gcc-10.5.0", "https://live-bootstrap.stikonas.eu")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Filename != "seed.tar" {
		t.Fatalf("closure = %#v", got)
	}

	wrongRoot := makeTar(t, map[string][]byte{
		"wrong/steps/manifest": []byte("build: gcc-10.5.0\n"),
	})
	if _, err := deriveLiveBootstrapClosure(wrongRoot, liveBootstrapArchiveRoot, "steps/manifest", "steps", "gcc-10.5.0", "https://live-bootstrap.stikonas.eu"); err == nil || err.Error() != "live-bootstrap archive member outside bound root" {
		t.Fatalf("wrong root error = %v", err)
	}

	mixedRoot := makeTar(t, map[string][]byte{
		liveBootstrapArchiveRoot + "/steps/manifest": []byte("build: gcc-10.5.0\n"),
		"outside": []byte("forbidden\n"),
	})
	if _, err := deriveLiveBootstrapClosure(mixedRoot, liveBootstrapArchiveRoot, "steps/manifest", "steps", "gcc-10.5.0", "https://live-bootstrap.stikonas.eu"); err == nil || err.Error() != "live-bootstrap archive member outside bound root" {
		t.Fatalf("mixed root error = %v", err)
	}
}

func TestNormalizeGitArchiveBindsTreeAndCanonicalBytes(t *testing.T) {
	repository := makeTar(t, map[string][]byte{"README": []byte("tetra\n"), "src/main.c": []byte("int main(void){return 0;}\n")})
	tree, err := gitTreeSHA1(repository)
	if err != nil {
		t.Fatal(err)
	}
	commit := strings.Repeat("a", 40)
	first, err := normalizeGitArchive(repository, tree, "project-1/", commit, 946684800)
	if err != nil {
		t.Fatal(err)
	}
	second, err := normalizeGitArchive(repository, tree, "project-1/", commit, 946684800)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("normalized archive is not deterministic")
	}
	mutated := tree[:39] + "0"
	if mutated == tree {
		mutated = tree[:39] + "1"
	}
	if _, err := normalizeGitArchive(repository, mutated, "project-1/", commit, 946684800); err == nil {
		t.Fatal("tree mutation accepted")
	}
	if got := sha1.Sum([]byte("tree")); hex.EncodeToString(got[:]) == tree {
		t.Fatal("fixture tree accidentally equals sentinel")
	}
}

func TestNormalizeGitArchiveMatchesExactGitArchiveBytes(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	repository := t.TempDir()
	runGit := func(arguments ...string) []byte {
		command := exec.Command("git", append([]string{"-C", repository}, arguments...)...)
		command.Env = append(os.Environ(),
			"GIT_AUTHOR_DATE=2000-01-01T00:00:00Z",
			"GIT_COMMITTER_DATE=2000-01-01T00:00:00Z",
		)
		raw, err := command.Output()
		if err != nil {
			t.Fatalf("git %v: %v", arguments, err)
		}
		return raw
	}
	runGit("init", "-q")
	runGit("config", "user.name", "fixture")
	runGit("config", "user.email", "fixture@example.invalid")
	if err := os.Mkdir(filepath.Join(repository, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, "README"), []byte("tetra\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, "src", "main.c"), []byte("int main(void){return 0;}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README", "src/main.c")
	runGit("commit", "-qm", "fixture")
	commit := strings.TrimSpace(string(runGit("rev-parse", "HEAD")))
	tree := strings.TrimSpace(string(runGit("rev-parse", "HEAD^{tree}")))
	input := runGit("archive", "--format=tar", "HEAD")
	expected := runGit("archive", "--format=tar", "--prefix=project-1/", "HEAD")
	replayedTree, err := gitTreeSHA1(input)
	if err != nil {
		t.Fatal(err)
	}
	if replayedTree != tree {
		t.Fatalf("replayed tree = %s, want %s", replayedTree, tree)
	}
	got, err := normalizeGitArchive(input, tree, "project-1/", commit, 946684800)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, expected) {
		first := 0
		for first < len(got) && first < len(expected) && got[first] == expected[first] {
			first++
		}
		gotEnd, expectedEnd := first+32, first+32
		if gotEnd > len(got) {
			gotEnd = len(got)
		}
		if expectedEnd > len(expected) {
			expectedEnd = len(expected)
		}
		t.Fatalf("normalized archive differs: got sha256=%s want sha256=%s bytes=%d/%d first=%d got=%x want=%x",
			digestBytes(got), digestBytes(expected), len(got), len(expected), first,
			got[first:gotEnd], expected[first:expectedEnd])
	}
}

func TestNormalizeOfficialGlibcArchiveWhenMaterialized(t *testing.T) {
	inputPath := os.Getenv("TETRA_GLIBC_UNPREFIXED_ARCHIVE")
	if inputPath == "" {
		t.Skip("official glibc materialization not requested")
	}
	input, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	got, err := normalizeGitArchive(
		input,
		"0fa358553eb3ed41bbebeea5ea153b53b63b75d3",
		"glibc-2.43-tetra/",
		"1c9988e52540c844928c6d93ff45305adc2c24a0",
		1783990773,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 284293120 || digestBytes(got) != "667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525" {
		firstDifference := int64(-1)
		if expectedPath := os.Getenv("TETRA_GLIBC_EXPECTED_ARCHIVE"); expectedPath != "" {
			expected, openErr := os.Open(expectedPath)
			if openErr != nil {
				t.Fatal(openErr)
			}
			defer expected.Close()
			buffer := make([]byte, 1<<20)
			var offset int64
			for firstDifference < 0 {
				count, readErr := expected.Read(buffer)
				for index := 0; index < count; index++ {
					if int(offset)+index >= len(got) || buffer[index] != got[int(offset)+index] {
						firstDifference = offset + int64(index)
						break
					}
				}
				offset += int64(count)
				if readErr != nil {
					break
				}
			}
		}
		t.Fatalf("official normalized archive = bytes:%d sha256:%s first_difference:%d", len(got), digestBytes(got), firstDifference)
	}
}

func TestAcquireOfficialSourcewareGitArchiveWhenRequested(t *testing.T) {
	if os.Getenv("TETRA_TEST_SOURCEWARE_GIT") != "1" {
		t.Skip("official Sourceware smart-HTTP acquisition not requested")
	}
	caRaw, err := os.ReadFile(filepath.Join("..", "..", "roadmapexec", "capsule", "ca", "ca-bundle.pem"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caRaw) {
		t.Fatal("frozen CA bundle invalid")
	}
	commit := "1c9988e52540c844928c6d93ff45305adc2c24a0"
	tree := "0fa358553eb3ed41bbebeea5ea153b53b63b75d3"
	source := sourceModel{
		sourceID: "SL-GLIBC-GIT-1C9988E", origin: "https://sourceware.org", path: "/git/glibc.git",
		expectedBytes: 284293120, expectedSHA256: "59cbf8ee4222ab5e0f87fe1cc27852cd881e05ac22c535c9c566bca899aa6870",
		value: map[string]any{
			"vcs_repository": "https://sourceware.org/git/glibc.git",
			"vcs_ref":        "refs/tags/glibc-2.43",
			"tag_object":     "5d3654a1b7dccb7959df975ab26868612dbcd24e", "peeled_commit": commit, "tree": tree,
		},
	}
	rule := map[string]any{"parameters": []any{
		"repository_source_id=SL-GLIBC-GIT-1C9988E", "tag_ref=refs/tags/glibc-2.43",
		"tag_object=5d3654a1b7dccb7959df975ab26868612dbcd24e", "tag_target=f762ccf84f122d1354f103a151cba8bde797d521", "commit=" + commit,
		"commit_time_unix=1783990773", "tree=" + tree, "prefix=glibc-2.43-tetra/",
		"output_source_id=SL-GLIBC-2_43", "output_sha256=667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525",
		"project=glibc", "version=2.43",
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	raw, observations, err := acquireGitSmartHTTPArchive(ctx, roots, source, rule)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != int(source.expectedBytes) || digestBytes(raw) != source.expectedSHA256 || len(observations) < 2 {
		t.Fatalf("Sourceware archive bytes=%d sha256=%s observations=%d", len(raw), digestBytes(raw), len(observations))
	}
}

func TestDerivePlanDescriptorsExpandsRulesInAuthorityOrder(t *testing.T) {
	binaryAll := []byte("Package: docs\nVersion: 1\nArchitecture: all\nFilename: pool/docs_1_all.deb\nSize: 3\nSHA256: " + testSHA('d') + "\n\n")
	binaryAMD64 := []byte("Package: root\nVersion: 1\nArchitecture: amd64\nFilename: pool/root_1_amd64.deb\nSize: 4\nSHA256: " + testSHA('a') + "\n\n")
	sources := []byte("Package: root\nVersion: 1\nDirectory: pool/r\nChecksums-Sha256:\n " + testSHA('9') + " 10 root_1.orig.tar.xz\n\n")
	live := makeTar(t, map[string][]byte{
		"steps/manifest": []byte("build: seed\nbuild: gcc-10.5.0\n"),
		"steps/seed/sources": []byte("f http://legacy.invalid/a.tar " + strings.Repeat("1", 64) + "\n" +
			"g https://git.invalid/project.git~v1 _ " + strings.Repeat("2", 64) + " project-v1.tar.gz\n"),
	})
	gitArchive := makeTar(t, map[string][]byte{"README": []byte("tetra\n")})
	tree, err := gitTreeSHA1(gitArchive)
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := normalizeGitArchive(gitArchive, tree, "project-1/", strings.Repeat("b", 40), 946684800)
	if err != nil {
		t.Fatal(err)
	}
	rootBytes := map[string][]byte{
		"DEB-ALL":     mustXZFixture(t, "/Td6WFoAAATm1rRGBMBhmwEhARYAAAAAAAAAAJiSL7LgAJoAWV0AKBhIZtvaMIX+FuGwWGwKhLVRZ5ooFtybzIav2FA7EtgM7cyO6Z3QFbtjsUNXOSTfA76XpaiHWF0CxJ7Rc/hVaOqjSH1f8srW7VLCm/eRFwEeLF6+P2RpvQAAAAAAJOP2Bhcd8ecAAX2bAQAAAKa7g2qxxGf7AgAAAAAEWVo="),
		"DEB-AMD64":   mustXZFixture(t, "/Td6WFoAAATm1rRGBMBknwEhARYAAAAAAAAAAGOWNfbgAJ4AXF0AKBhIZtvaMIX+Fu6oLZ/4Oa1ztcCA1+Iz5Vp+IFSm+y3VjVH1emOi3TQcW3ZkOBRVYps8e6eOo4WQ9pys7QU4EXpCR2twQgOLl2NeQb5Qg7Up0CHg0Zysa8mjAAAAD6anvlO+5doAAYABnwEAAHByZASxxGf7AgAAAAAEWVo="),
		"DEB-SOURCES": mustXZFixture(t, "/Td6WFoAAATm1rRGBMBilgEhARYAAAAAAAAAAD3XYongAJUAWl0AKBhIZtvaMIX+Fu6oLZ/4Oa1ztcCA1+Iz5Vp/R39ebbKEWFV2Yd4XqNoRAP0GewCpSczL5KI8JfVEt6AOYBgQ659o4uAE4TKqoWyZht9loZ+nuIjmcx9pWwAAAAAAVpKWVyWS0LIAAX6WAQAAALkNhxSxxGf7AgAAAAAEWVo="),
		"LIVE-REPO":   live, "GIT-REPO": gitArchive,
	}
	_ = binaryAll
	_ = binaryAMD64
	_ = sources
	model := recipeModel{}
	staged := make([]stagedObject, 0, len(rootBytes))
	byDigest := map[string]int{}
	for _, sourceID := range []string{"DEB-ALL", "DEB-AMD64", "DEB-SOURCES", "LIVE-REPO", "GIT-REPO"} {
		raw := rootBytes[sourceID]
		digest := digestBytes(raw)
		value := map[string]any{
			"row_id": testSHA('7'), "vcs_repository": "https://root.invalid/repository.git",
			"tag_object": strings.Repeat("a", 40), "peeled_commit": strings.Repeat("b", 40), "tree": tree,
		}
		model.sources = append(model.sources, sourceModel{
			value: value, sourceID: sourceID, origin: "https://root.invalid", path: "/" + sourceID,
			terminalHost: "root.invalid", terminalPath: "/" + sourceID, expectedBytes: uint64(len(raw)), expectedSHA256: digest,
		})
		file, err := os.CreateTemp(t.TempDir(), "root")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(raw); err != nil {
			t.Fatal(err)
		}
		if _, err := file.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		byDigest[digest] = len(staged)
		staged = append(staged, stagedObject{capturedObject: capturedObject{bytes: uint64(len(raw)), sha256: digest}, file: file})
	}
	model.rules = []map[string]any{
		testRule("DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1", []string{"DEB-ALL", "DEB-AMD64", "DEB-SOURCES"}, []string{
			"binary_all_source_id=DEB-ALL", "binary_amd64_source_id=DEB-AMD64", "sources_source_id=DEB-SOURCES",
			"snapshot_origin=https://snapshot.debian.org", "snapshot_prefix=/archive/debian/snapshot", "root_packages=root",
			"package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1",
		}, 3),
		testRule("LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1", []string{"LIVE-REPO"}, []string{
			"repository_source_id=LIVE-REPO", "manifest_path=steps/manifest", "steps_root=steps", "cut_step=gcc-10.5.0",
			"mirror_origin=https://live-bootstrap.stikonas.eu", "mirror_policy=EXACT_HTTPS_CONTENT_MIRROR_V1",
		}, 2),
		testRule("NORMALIZED_GIT_ARCHIVE_V1", []string{"GIT-REPO"}, []string{
			"repository_source_id=GIT-REPO", "tag_ref=refs/tags/v1", "tag_object=" + strings.Repeat("a", 40), "tag_target=" + strings.Repeat("b", 40),
			"commit=" + strings.Repeat("b", 40), "commit_time_unix=946684800", "tree=" + tree, "prefix=project-1/",
			"output_source_id=SL-PROJECT-NORMALIZED", "output_sha256=" + digestBytes(normalized), "project=project", "version=1",
		}, 1),
	}
	got, err := derivePlanDescriptors(model, staged, byDigest)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 || got[0].kind != "DEBIAN_BINARY_PACKAGE" || got[1].kind != "DEBIAN_SOURCE_ARCHIVE" ||
		got[2].kind != "LIVE_BOOTSTRAP_SOURCE" || got[3].kind != "LIVE_BOOTSTRAP_SOURCE" || got[4].kind != "NORMALIZED_GIT_ARCHIVE" {
		t.Fatalf("descriptors = %#v", got)
	}
	if !got[0].debianSnapshotRedirect || !got[1].debianSnapshotRedirect {
		t.Fatalf("Debian redirect policy was not projected: %#v %#v", got[0], got[1])
	}
	if got[2].origin != "https://live-bootstrap.stikonas.eu" || got[2].urlPath != "/a.tar" ||
		got[3].urlPath != "/project-v1.tar.gz" {
		t.Fatalf("live-bootstrap mirror descriptors = %#v, %#v", got[2], got[3])
	}
	for index := range got {
		if got[index].debianSnapshotRedirect {
			destination := "/file/" + strings.Repeat("a", 40) + "/" + got[index].filename
			redirect := map[string]any{
				"ordinal": json.Number("0"), "status": json.Number("302"),
				"source_host": "snapshot.debian.org", "destination_host": "snapshot.debian.org",
				"destination_path": destination,
			}
			redirect["row_id"] = objectID("tetra.release.source-redirect-row.v1", redirect, "row_id")
			got[index].redirects, got[index].terminalPath = []any{redirect}, destination
		}
		size := uint64(1)
		if got[index].expectedBytes != nil {
			size = *got[index].expectedBytes
		}
		row := derivedSourceRow(got[index], len(model.sources)+index, size)
		if _, err := parseSource(row, len(model.sources)+index); err != nil {
			t.Fatalf("derived row %d: %v", index, err)
		}
	}
	model.rules[1]["maximum_output_rows"] = json.Number("0")
	if _, err := derivePlanDescriptors(model, staged, byDigest); err == nil {
		t.Fatal("derivation output limit mutation accepted")
	}
}

func mustXZFixture(t *testing.T, encoded string) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func testRule(kind string, roots, parameters []string, maximum int) map[string]any {
	rootValues := make([]any, len(roots))
	for index := range roots {
		rootValues[index] = roots[index]
	}
	parameterValues := make([]any, len(parameters))
	for index := range parameters {
		parameterValues[index] = parameters[index]
	}
	return map[string]any{
		"kind": kind, "root_source_ids": rootValues, "parameters": parameterValues,
		"maximum_output_rows": json.Number(strconv.Itoa(maximum)),
		"direct_consumers":    []any{"V1-000B"}, "invalidation_descendants": []any{"V1-000"},
	}
}

func makeTar(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	for _, name := range sortedMapKeys(files) {
		raw := files[name]
		if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(raw)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func sortedMapKeys(values map[string][]byte) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	for left := range keys {
		for right := left + 1; right < len(keys); right++ {
			if keys[right] < keys[left] {
				keys[left], keys[right] = keys[right], keys[left]
			}
		}
	}
	return keys
}

func TestReconcileDerivedDebianStageDeduplicatesOnlyAfterVerifiedDownload(t *testing.T) {
	stageFile := func(name string) *os.File {
		t.Helper()
		file, err := os.CreateTemp(t.TempDir(), name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = file.Close() })
		return file
	}
	digest := strings.Repeat("a", 64)

	t.Run("alias reuses content and closes duplicate stage", func(t *testing.T) {
		existingFile := stageFile("existing")
		duplicateFile := stageFile("duplicate")
		existing := stagedObject{capturedObject: capturedObject{
			bytes: 7, sha256: digest,
		}, file: existingFile}
		downloaded := stagedObject{capturedObject: capturedObject{
			bytes: 7, sha256: digest,
		}, file: duplicateFile}
		selected, stages, aggregate, err := reconcileDerivedDebianStage(
			[]stagedObject{existing}, map[string]int{digest: 0}, 7, downloaded,
		)
		if err != nil {
			t.Fatal(err)
		}
		if len(stages) != 1 || aggregate != 7 || selected.file != existingFile {
			t.Fatalf("alias reconciliation = stages:%d aggregate:%d selected_existing:%t", len(stages), aggregate, selected.file == existingFile)
		}
		if _, err := duplicateFile.Stat(); err == nil {
			t.Fatal("duplicate verified transport stage remained open")
		}
		if _, err := existingFile.Stat(); err != nil {
			t.Fatalf("retained content stage was closed: %v", err)
		}
	})

	t.Run("new content stays open and counts once", func(t *testing.T) {
		downloadedFile := stageFile("unique")
		downloaded := stagedObject{capturedObject: capturedObject{
			bytes: 7, sha256: digest,
		}, file: downloadedFile}
		byDigest := map[string]int{}
		selected, stages, aggregate, err := reconcileDerivedDebianStage(
			nil, byDigest, 11, downloaded,
		)
		if err != nil {
			t.Fatal(err)
		}
		if len(stages) != 1 || aggregate != 18 || byDigest[digest] != 0 || selected.file != downloadedFile {
			t.Fatalf("unique reconciliation = stages:%d aggregate:%d index:%d", len(stages), aggregate, byDigest[digest])
		}
		if _, err := downloadedFile.Stat(); err != nil {
			t.Fatalf("unique content stage was closed: %v", err)
		}
	})

	t.Run("aliased size mismatch fails closed", func(t *testing.T) {
		existingFile := stageFile("mismatch-existing")
		downloadedFile := stageFile("mismatch-downloaded")
		existing := stagedObject{capturedObject: capturedObject{
			bytes: 7, sha256: digest,
		}, file: existingFile}
		downloaded := stagedObject{capturedObject: capturedObject{
			bytes: 8, sha256: digest,
		}, file: downloadedFile}
		_, _, _, err := reconcileDerivedDebianStage(
			[]stagedObject{existing}, map[string]int{digest: 0}, 7, downloaded,
		)
		if err == nil || !strings.Contains(err.Error(), "SOURCE_ARTIFACT_SIZE_MISMATCH") {
			t.Fatalf("size mismatch error = %v", err)
		}
		if _, err := downloadedFile.Stat(); err == nil {
			t.Fatal("mismatched downloaded stage remained open")
		}
	})
}

func testSHA(character byte) string { return fmt.Sprintf("%064s", string(character)) }

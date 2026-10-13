package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/runtimeobjecttrust"
	"tetra_language/compiler/internal/version"
)

func projectionFixtureV3(t *testing.T) BundleV1 {
	t.Helper()
	bundle, err := BuildBundleV1(repositoryRootForGeneratorTest(t))
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}

func renderProjectionFixtureV3(t *testing.T, bundle BundleV1, identity string) []byte {
	t.Helper()
	var raw []byte
	var err error
	if identity == rtmLinuxSourceV3 {
		raw, err = RenderLinuxGoV1(bundle)
	} else {
		raw, err = RenderDenialsGoV1(bundle)
	}
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRTMV1ProjectionV3PinsEveryUnmaskedByte(t *testing.T) {
	bundle := projectionFixtureV3(t)
	for _, fixture := range []struct {
		identity string
		masked   int
	}{{rtmLinuxSourceV3, 320}, {rtmDenialSourceV3, 768}} {
		t.Run(fixture.identity, func(t *testing.T) {
			raw := renderProjectionFixtureV3(t, bundle, fixture.identity)
			if err := validateRTMV1GeneratedSourceV3(fixture.identity, raw, raw); err != nil {
				t.Fatalf("unchanged full binding refused: %v", err)
			}
			projected, positions, err := projectRTMV1GeneratedSourceV3(fixture.identity, raw)
			if err != nil || len(projected) != len(raw) || len(positions) != fixture.masked {
				t.Fatalf("positive projection: length=%d mask=%d err=%v",
					len(projected), len(positions), err)
			}
			masked := make(map[int]bool)
			for _, at := range positions {
				if masked[at] || projected[at] != '0' {
					t.Fatal("duplicate or nonzero masked digit")
				}
				masked[at] = true
			}
			for at := range raw {
				if !masked[at] && raw[at] != projected[at] {
					t.Fatalf("unmasked byte %d changed", at)
				}
			}
			for _, change := range []struct {
				name string
				at   int
			}{{"generator-comment", 3}, {"final-newline", len(raw) - 1}} {
				t.Run(change.name, func(t *testing.T) {
					mutated := bytes.Clone(raw)
					mutated[change.at] ^= 1
					actual, err := ProjectRTMV1GeneratedSourceV3(fixture.identity, mutated)
					if err == nil && sha256.Sum256(actual) == sha256.Sum256(projected) {
						t.Fatal("unmasked one-byte substitution retained the accepted digest")
					}
					if err := validateRTMV1GeneratedSourceV3(
						fixture.identity, mutated, raw,
					); err == nil {
						t.Fatal("unmasked one-byte substitution passed the full V1 binding")
					}
				})
			}
			mutated := bytes.Clone(raw)
			mutated[positions[0]] = 'f'
			if mutated[positions[0]] == raw[positions[0]] {
				mutated[positions[0]] = 'a'
			}
			actual, err := ProjectRTMV1GeneratedSourceV3(fixture.identity, mutated)
			if err != nil || !bytes.Equal(actual, projected) || bytes.Equal(mutated, raw) {
				t.Fatal("masked-digit control is not a real, projection-invariant change")
			}
			// The full construction binding cannot accept that masked mutation.
			expected := renderProjectionFixtureV3(t, bundle, fixture.identity)
			if err := validateRTMV1GeneratedSourceV3(fixture.identity, mutated, expected); err == nil {
				t.Fatal("changed masked byte passed the complete V1 construction binding")
			}
		})
	}
}

func TestRTMV1ProjectionV3MasksOnlyV2DependentOutputs(t *testing.T) {
	base := projectionFixtureV3(t)
	changed := base
	changed.ProducerRecords = append([]SourceRecordV1(nil), base.ProducerRecords...)
	changed.LinkerRecords = append([]SourceRecordV1(nil), base.LinkerRecords...)
	const dependency = "compiler/internal/runtimeobjecttrust/" +
		"generated_linux_x64_standalone_static_v2.go"
	for _, records := range [][]SourceRecordV1{changed.ProducerRecords, changed.LinkerRecords} {
		found := 0
		for index := range records {
			if records[index].Path == dependency {
				records[index].Digest[0] ^= 1
				found++
			}
		}
		if found != 1 {
			t.Fatal("V1 closure does not bind exactly one complete V2 generated source")
		}
	}
	var err error
	changed.LinkerSourceDigest, err = sourceClosureDigestV1(changed.LinkerRecords)
	if err != nil {
		t.Fatal(err)
	}
	changed.ProducerSetDigests = make(map[runtimeobjecttrust.TargetIDV1][32]byte)
	changed.DenialManifestBytes = make(map[runtimeobjecttrust.TargetIDV1][]byte)
	last := runtimeobjecttrust.TargetWasm32Web
	for target := runtimeobjecttrust.TargetLinuxX64; target <= last; target++ {
		producer, source, err := producerSetDigestV1(uint32(target), 1,
			version.CompilerVersion, changed.ProducerRecords)
		if err != nil {
			t.Fatal(err)
		}
		changed.ProducerSetDigests[target] = producer
		toolchain, err := toolchainContractDigestV1(uint32(target), version.CompilerVersion,
			runtimeobjecttrust.ArchitectureContractDigestV1, base.RegistrySchemaDigest,
			producer, changed.LinkerSourceDigest, base.GoDistributionDigest)
		if err != nil {
			t.Fatal(err)
		}
		manifest := base.LinuxManifest
		if target != runtimeobjecttrust.TargetLinuxX64 {
			manifest = base.DenialManifests[target]
		}
		manifest.ToolchainContractDigest, manifest.ProducerSetDigest = toolchain, producer
		raw, err := runtimeobjecttrust.MarshalManifestV1(manifest)
		if err != nil {
			t.Fatal(err)
		}
		if target == runtimeobjecttrust.TargetLinuxX64 {
			changed.LinuxManifest, changed.LinuxManifestBytes = manifest, raw
			changed.GeneratorSourceDigest = source
		} else {
			changed.DenialManifestBytes[target] = raw
		}
	}
	for _, identity := range []string{rtmLinuxSourceV3, rtmDenialSourceV3} {
		t.Run(identity, func(t *testing.T) {
			old, current := renderProjectionFixtureV3(t, base, identity),
				renderProjectionFixtureV3(t, changed, identity)
			if bytes.Equal(old, current) {
				t.Fatal("V2 dependency control produced no generated-byte difference")
			}
			oldProjection, positions, err := projectRTMV1GeneratedSourceV3(identity, old)
			if err != nil {
				t.Fatal(err)
			}
			currentProjection, err := ProjectRTMV1GeneratedSourceV3(identity, current)
			if err != nil || !bytes.Equal(oldProjection, currentProjection) {
				t.Fatalf("V2-only change escaped the exact projection: %v", err)
			}
			allowed := make(map[int]bool)
			for _, at := range positions {
				allowed[at] = true
			}
			for at := range old {
				if old[at] != current[at] && !allowed[at] {
					t.Fatalf("unclassified V2-derived byte %d", at)
				}
			}
		})
	}
}

func TestRTMV1ProjectionV3BootstrapMatchesGenerator(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	bundle := projectionFixtureV3(t)
	const python = "import runpy,sys; " +
		"m=runpy.run_path(sys.argv[1]); " +
		"sys.stdout.buffer.write(m['project'](sys.argv[2],sys.stdin.buffer.read()))"
	for _, identity := range []string{rtmLinuxSourceV3, rtmDenialSourceV3} {
		t.Run(identity, func(t *testing.T) {
			raw := renderProjectionFixtureV3(t, bundle, identity)
			for _, fixture := range []struct {
				name string
				raw  []byte
			}{{"unchanged", raw}, {"unmasked-change", bytes.Clone(raw)}} {
				t.Run(fixture.name, func(t *testing.T) {
					if fixture.name == "unmasked-change" {
						fixture.raw[3] ^= 1
					}
					want, err := ProjectRTMV1GeneratedSourceV3(identity, fixture.raw)
					if err != nil {
						t.Fatal(err)
					}
					command := exec.Command("/usr/bin/python3", "-c", python,
						filepath.Join(root, "scripts/tools/rtm_v1_projection_v3.py"), identity)
					command.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
					command.Stdin = bytes.NewReader(fixture.raw)
					var stderr bytes.Buffer
					command.Stderr = &stderr
					got, err := command.Output()
					if err != nil || !bytes.Equal(got, want) {
						t.Fatalf("bootstrap projection differs: %v: %s", err, stderr.String())
					}
				})
			}
		})
	}
}

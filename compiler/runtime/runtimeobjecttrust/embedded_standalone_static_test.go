package runtimeobjecttrust

import (
	"crypto/sha256"
	"runtime/debug"
	"testing"
)

func standaloneStaticBuildInfoFixtureV2() *debug.BuildInfo {
	return &debug.BuildInfo{
		GoVersion: "go1.26.5-X:nodwarf5",
		Settings: []debug.BuildSetting{
			{Key: "-buildmode", Value: "exe"},
			{Key: "-compiler", Value: "gc"},
			{Key: "CGO_ENABLED", Value: "0"},
			{Key: "GOARCH", Value: "amd64"},
			{Key: "GOAMD64", Value: "v1"},
			{Key: "GOEXPERIMENT", Value: "nodwarf5"},
			{Key: "GOOS", Value: "linux"},
		},
	}
}

func TestStandaloneStaticV2BuildInfoRequiresExactCompiledSettings(t *testing.T) {
	if err := validateStandaloneStaticBuildInfoV2(
		standaloneStaticBuildInfoFixtureV2(),
		true,
	); err != nil {
		t.Fatalf("exact pinned build settings refused: %v", err)
	}
	for name, change := range map[string]func(*debug.BuildInfo){
		"wrong go distribution": func(info *debug.BuildInfo) {
			info.GoVersion = "go1.26.3-X:nodwarf5"
		},
		"wrong cgo":                func(info *debug.BuildInfo) { info.Settings[2].Value = "1" },
		"wrong architecture level": func(info *debug.BuildInfo) { info.Settings[4].Value = "v2" },
		"missing experiment": func(info *debug.BuildInfo) {
			info.Settings = append(
				info.Settings[:5],
				info.Settings[6:]...,
			)
		},
		"conflicting experiment": func(info *debug.BuildInfo) {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: "GOEXPERIMENT", Value: ""})
		},
		"foreign build tag": func(info *debug.BuildInfo) {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: "-tags", Value: "foreign"})
		},
		"foreign flags": func(info *debug.BuildInfo) {
			info.Settings = append(
				info.Settings,
				debug.BuildSetting{Key: "-ldflags", Value: "-X main.proof=yes"},
			)
		},
		"vcs without source receipt": func(info *debug.BuildInfo) {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: "vcs.modified", Value: "true"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			info := standaloneStaticBuildInfoFixtureV2()
			change(info)
			if err := validateStandaloneStaticBuildInfoV2(info, true); err == nil {
				t.Fatal("unsupported build setting was accepted")
			}
		})
	}
	if err := validateStandaloneStaticBuildInfoV2(nil, true); err == nil {
		t.Fatal("missing build record was accepted")
	}
	if err := validateStandaloneStaticBuildInfoV2(
		standaloneStaticBuildInfoFixtureV2(),
		false,
	); err == nil {
		t.Fatal("unavailable build record was accepted")
	}
}

func TestStandaloneStaticV2AccessorRespectsCompiledCGOBranch(t *testing.T) {
	bundle, err := EmbeddedLinuxX64StandaloneStaticBundleV2()
	if !standaloneStaticCGO0V2() {
		if err == nil {
			t.Fatal("cgo-enabled binary accepted the pinned CGO0 trust root")
		}
		legacy, legacyErr := EmbeddedBundleForTargetV1(TargetLinuxX64)
		if legacyErr != nil || len(legacy.Manifest.Entries) != 4 {
			t.Fatalf("cgo-enabled V2 refusal changed the V1 root: %v", legacyErr)
		}
		return
	}
	if err != nil {
		t.Fatalf("pinned CGO0 candidate root refused: %v", err)
	}
	if len(bundle.Manifest.Entries) != 4 || bundle.Manifest.Entries[0].GeneratorVersion != 2 {
		t.Fatal("candidate root lost the versioned provider entry")
	}
	bundle.ManifestBytes[0] ^= 1
	second, err := EmbeddedLinuxX64StandaloneStaticBundleV2()
	if err != nil || second.ManifestBytes[0] == bundle.ManifestBytes[0] {
		t.Fatalf("candidate root alias changed retained bytes: %v", err)
	}
	sourceDigest := embeddedLinuxX64StandaloneStaticGeneratorSourceDigestV2
	defer func() { embeddedLinuxX64StandaloneStaticGeneratorSourceDigestV2 = sourceDigest }()
	embeddedLinuxX64StandaloneStaticGeneratorSourceDigestV2 = [32]byte{}
	if _, err := EmbeddedLinuxX64StandaloneStaticBundleV2(); err == nil {
		t.Fatal("missing generated source digest was accepted")
	}
}

func candidateStandaloneStaticFixtureV2(
	t *testing.T,
) ([]byte, [32]byte, []embeddedDeclarationRecordV1) {
	t.Helper()
	base, err := EmbeddedBundleForTargetV1(TargetLinuxX64)
	if err != nil {
		t.Fatal(err)
	}
	manifest := base.Manifest
	manifest.ProducerSetDigest = sha256.Sum256([]byte("separate unselected V2 producer set"))
	manifest.Entries[0].GeneratorVersion = 2
	records := make([]embeddedDeclarationRecordV1, 4)
	for index, declaration := range base.Declarations {
		if index == 0 {
			declaration.GeneratorVersion = 2
		}
		raw, err := MarshalDeclarationV1(declaration)
		if err != nil {
			t.Fatal(err)
		}
		records[index] = embeddedDeclarationRecordV1{
			EntryIndex: uint32(index),
			Bytes:      raw,
			Digest:     sha256.Sum256(raw),
		}
		manifest.Entries[index].DeclarationDigest = records[index].Digest
	}
	raw, err := MarshalManifestV1(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return raw, manifest.ProducerSetDigest, records
}

func TestStandaloneStaticV2PrivateCompiledRootChecksVersionAndFrozenRows(t *testing.T) {
	raw, producer, records := candidateStandaloneStaticFixtureV2(t)
	bundle, err := verifyStandaloneStaticCompiledV2(raw, sha256.Sum256(raw), producer, records)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Declarations) != 4 || bundle.Declarations[0].GeneratorVersion != 2 {
		t.Fatal("private parser lost the V2 declaration identity")
	}
	bundle.ManifestBytes[0] ^= 1
	if raw[0] == bundle.ManifestBytes[0] {
		t.Fatal("private parser returned an aliased manifest")
	}
	for name, mutate := range map[string]func(*[]byte, *[32]byte, *[]embeddedDeclarationRecordV1){
		"raw-byte": func(
			raw *[]byte,
			_ *[32]byte,
			_ *[]embeddedDeclarationRecordV1,
		) {
			(*raw)[0] ^= 1
		},
		"producer": func(
			_ *[]byte,
			producer *[32]byte,
			_ *[]embeddedDeclarationRecordV1,
		) {
			producer[0] ^= 1
		},
		"declaration": func(
			_ *[]byte,
			_ *[32]byte,
			records *[]embeddedDeclarationRecordV1,
		) {
			(*records)[0].Bytes[0] ^= 1
		},
		"declaration-order": func(
			_ *[]byte,
			_ *[32]byte,
			records *[]embeddedDeclarationRecordV1,
		) {
			(*records)[1].EntryIndex = 0
		},
	} {
		t.Run(name, func(t *testing.T) {
			changedRaw := append([]byte(nil), raw...)
			changedProducer := producer
			changedRecords := append([]embeddedDeclarationRecordV1(nil), records...)
			for index := range changedRecords {
				changedRecords[index].Bytes = append([]byte(nil), changedRecords[index].Bytes...)
			}
			mutate(&changedRaw, &changedProducer, &changedRecords)
			if _, err := verifyStandaloneStaticCompiledV2(
				changedRaw,
				sha256.Sum256(raw),
				changedProducer,
				changedRecords,
			); err == nil {
				t.Fatal("changed compiled-root identity was accepted")
			}
		})
	}
}

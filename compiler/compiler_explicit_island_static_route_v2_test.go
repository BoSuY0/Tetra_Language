package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitIslandStaticRouteV2CapturesOriginalSource(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "main.tetra")
	writeTestFiles(t, root, map[string]string{"main.tetra": explicitIslandStaticSourceV2})
	explicit := BuildOptions{Jobs: 1, Emit: EmitExe, MemoryRuntimePolicy: MemoryRuntimeV2}
	if err := resolveMemoryRuntimePolicyForBuild(&explicit); err != nil {
		t.Fatal(err)
	}
	build, err := loadCheckedBuildWorld(entry, explicit, true, "linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	if build.autoMemoryRuntimeRoute != autoMemoryRuntimeNone ||
		build.closedIslandSourceSnapshot != nil ||
		build.explicitIslandStaticSourceSnapshot == nil ||
		build.explicitIslandStaticSourceSnapshot.route != checkedSourceExplicitIslandStaticV2 ||
		!bytes.Equal(
			build.explicitIslandStaticSourceSnapshot.files[0].src,
			[]byte(explicitIslandStaticSourceV2),
		) {
		t.Fatal("explicit V2 source did not retain its distinct original-source snapshot")
	}
	auto, err := loadCheckedBuildWorld(
		entry, BuildOptions{Jobs: 1, Emit: EmitExe}, true, "linux-x64",
	)
	if err != nil {
		t.Fatal(err)
	}
	if auto.autoMemoryRuntimeRoute != autoMemoryRuntimeIslandClosedV2 ||
		auto.closedIslandSourceSnapshot == nil ||
		auto.explicitIslandStaticSourceSnapshot != nil {
		t.Fatal("Auto source acquired an explicit receipt route")
	}
}

func TestExplicitIslandStaticRouteV2LiteralGuardHasSeparatePolicy(t *testing.T) {
	t.Parallel()
	f := newExplicitIslandStaticFixtureV2(t)
	fresh, err := f.snapshot.freshWorldV2()
	if err != nil {
		t.Fatal(err)
	}
	if !islandStandaloneLiteralShapeEligibleV2(fresh, f.opt, true, "linux-x64") ||
		autoIslandStandaloneWorldEligible(fresh, f.opt, true, "linux-x64") {
		t.Fatal("literal shape or Auto-only policy changed")
	}
	if err := validateAutoIslandStandaloneObjectClosure(f.objects, f.opt.IslandsDebug); err != nil {
		t.Fatalf("explicit literal object lost its exact private-call inventory: %v", err)
	}
	auto := f.opt
	auto.MemoryRuntimePolicy = MemoryRuntimeAuto
	auto.MemoryRuntimeV2 = false
	if !autoIslandStandaloneWorldEligible(fresh, auto, true, "linux-x64") {
		t.Fatal("Auto literal policy changed")
	}
	broaderSource := strings.Replace(explicitIslandStaticSourceV2, "    return 0", "    return 1", 1)
	broader, err := ParseFile([]byte(broaderSource), "main.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &World{Files: []*FileAST{broader}, ByModule: map[string]*FileAST{broader.Module: broader}}
	if !explicitIslandStaticSourceEligibleV2(world, f.opt) ||
		islandStandaloneLiteralShapeEligibleV2(world, f.opt, true, "linux-x64") {
		t.Fatal("broader explicit source was lost or forced into the literal guard")
	}
}

func TestExplicitIslandStaticRouteV2PreWriteRefusals(t *testing.T) {
	t.Parallel()
	f := newExplicitIslandStaticFixtureV2(t)
	receipt, err := f.prepare()
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "prior-output")
	want := []byte("prior output must remain unchanged")
	if err := os.WriteFile(output, want, 0o600); err != nil {
		t.Fatal(err)
	}
	refuse := func(
		name string,
		opt BuildOptions,
		objects []*Object,
		route autoMemoryRuntimeRoute,
		reason string,
	) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			err := linkNativeExecutableWithClosedIslandReceiptsV2(
				output, nativeBuildTarget{triple: "linux-x64", selection: f.selection},
				opt, f.build.checked, objects, nil, route, nil, receipt,
			)
			if err == nil || !strings.Contains(err.Error(), reason) {
				t.Fatalf("wanted %q refusal, got %v", reason, err)
			}
			got, readErr := os.ReadFile(output)
			if readErr != nil || !bytes.Equal(got, want) {
				t.Fatalf("refusal changed the prior output: %v", readErr)
			}
		})
	}
	autoOpt := f.opt
	autoOpt.MemoryRuntimePolicy = MemoryRuntimeAuto
	refuse("Auto policy substitution", autoOpt, f.objects, autoMemoryRuntimeNone, "unproved product")
	refuse("Auto route substitution", f.opt, f.objects, autoMemoryRuntimeOrdinary, "foreign route")
	clone := *f.objects[0]
	refuse(
		"source pointer substitution",
		f.opt,
		[]*Object{&clone},
		autoMemoryRuntimeNone,
		"order changed",
	)
	f.objects[0].Relocs[0].Name = "__tetra_memory_domain_open_v2"
	refuse("source relocation substitution", f.opt, f.objects, autoMemoryRuntimeNone, "wire changed")
}

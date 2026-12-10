package linkcore

import (
	"crypto/sha256"
	"strings"
	"testing"

	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/runtime/runtimeobjecttrust"
)

func TestIslandRuntimeExecutableIdentitiesAreCurrent(t *testing.T) {
	for _, test := range []struct {
		name  string
		build func() (*tobj.Object, error)
		exact func(*tobj.Object) bool
	}{
		{"consumer", memrt.BuildLinuxX64IslandConsumerObject, isExactIslandConsumerV2},
		{"backing", memrt.BuildLinuxX64IslandBackingObject, isExactIslandBackingV1},
		{"bootstrap", memrt.BuildLinuxX64IslandBootstrapObject, isExactIslandBootstrapV1},
		{"hosted", memrt.BuildLinuxX64HostedIslandObject, IsExactHostedIslandMemoryProvider},
		{"hosted-backing", memrt.BuildLinuxX64HostedIslandBackingObject, isExactHostedIslandBacking},
	} {
		t.Run(test.name, func(t *testing.T) {
			object, err := test.build()
			if err != nil {
				t.Fatal(err)
			}
			wire, err := tobj.MarshalObject(object)
			if err != nil {
				t.Fatal(err)
			}
			if !test.exact(object) {
				t.Fatalf("Island executable identity is stale; current wire SHA-256: %x", sha256.Sum256(wire))
			}
			object.Code[0] ^= 1
			if test.exact(object) {
				t.Fatal("modified Island executable retained private-root authority")
			}
		})
	}
}

func islandTrustObjectsForTest(t *testing.T) []*tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementOwnerIslandV1|
			tobj.ObjectRequirementIslandBackingV1)
	if err != nil {
		t.Fatal(err)
	}
	objects := []*tobj.Object{{Target: "linux-x64", Module: "island.trust.caller",
		Code: []byte{0xe8, 0, 0, 0, 0, 0xc3}, RequirementProfile: &profile,
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1}},
		Relocs: []tobj.Reloc{{Kind: tobj.RelocCallRel32, At: 1,
			Name: runtimeabi.MemoryRuntimeIslandNewV2Symbol}}}}
	for _, build := range []func() (*tobj.Object, error){memrt.BuildLinuxX64IslandConsumerObject,
		memrt.BuildLinuxX64IslandBackingObject, memrt.BuildLinuxX64V2FullObject} {
		object, err := build()
		if err != nil {
			t.Fatal(err)
		}
		objects = append(objects, object)
	}
	return objects
}

func TestIslandRuntimeTrustRequiresCompleteExecutableClosure(t *testing.T) {
	objects := islandTrustObjectsForTest(t)
	stub := []byte{0xe8, 0, 0, 0, 0, 0xc3}
	if _, err := InspectX64ObjectsForRuntimeTrustV1(objects, "main", stub, 1, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := LinkX64Objects(objects, "main", stub, 1, 0); err == nil ||
		!strings.Contains(err.Error(), "requires runtime-trust Island selection") {
		t.Fatalf("legacy linker admitted Island private roots: %v", err)
	}
	for _, name := range []string{runtimeabi.MemoryRuntimeIslandCloseRetryV2Symbol,
		runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol, runtimeabi.MemoryRuntimeIslandNewV2Symbol,
		runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol} {
		_, err := InspectX64ObjectsForRuntimeTrustV1(objects, name, stub, 1, 0)
		if err == nil || !strings.Contains(err.Error(), "ISLANDTRUST3006") {
			t.Fatalf("private program entry %q was admitted: %v", name, err)
		}
	}
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileStandalone, objects[3])
	if err != nil {
		t.Fatal(err)
	}
	result, err := LinkX64ObjectsWithRuntimeTrustPlanV1(plan, objects, "main", stub, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.runtimeTrustOrdinary.deferredPrivateRoots) != 8 {
		t.Fatalf("Island deferred private roots = %d, want 8",
			len(result.runtimeTrustOrdinary.deferredPrivateRoots))
	}
	if _, exists := result.Symbols[runtimeabi.MemoryRuntimeInitV2Symbol]; exists {
		t.Fatal("ordinary full provider survived opaque trusted selection")
	}
}

func TestIslandRuntimeTrustRejectsBootstrapSubstitutionsAndImports(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func([]*tobj.Object) []*tobj.Object
	}{
		{"changed-code", func(objects []*tobj.Object) []*tobj.Object {
			objects[4].Code[0] ^= 1
			return objects
		}},
		{"changed-contract", func(objects []*tobj.Object) []*tobj.Object {
			objects[4].Symbols[0].ContractDigest[0] ^= 1
			return objects
		}},
		{"duplicate", func(objects []*tobj.Object) []*tobj.Object {
			return append(objects, objects[4])
		}},
		{"ordinary-import", func(objects []*tobj.Object) []*tobj.Object {
			objects[0].Relocs[0].Name = runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol
			return objects
		}},
		{"function-address", func(objects []*tobj.Object) []*tobj.Object {
			objects[0].Relocs[0].Name = runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol
			objects[0].Relocs[0].Kind = tobj.RelocFuncAddrDisp32
			return objects
		}},
		{"forged-definition", func(objects []*tobj.Object) []*tobj.Object {
			objects[0].Symbols[0].Name = runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol
			return objects
		}},
		{"kernel-mixing", func(objects []*tobj.Object) []*tobj.Object {
			profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
				objects[0].RequirementProfile.Requirements|tobj.ObjectRequirementKernelMemrtV1)
			if err != nil {
				t.Fatal(err)
			}
			objects[0].RequirementProfile = &profile
			return objects
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			bootstrap, err := memrt.BuildLinuxX64IslandBootstrapObject()
			if err != nil {
				t.Fatal(err)
			}
			objects := append(islandTrustObjectsForTest(t), bootstrap)
			objects = test.edit(objects)
			if _, err := InspectX64ObjectsForRuntimeTrustV1(objects, "main",
				[]byte{0xe8, 0, 0, 0, 0, 0xc3}, 1, 0); err == nil {
				t.Fatal("invalid standalone bootstrap authority was accepted")
			}
		})
	}
}

func TestIslandRuntimeTrustRejectsSubstitutionsAndPrivateImports(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func([]*tobj.Object) []*tobj.Object
		want string
	}{
		{"missing-consumer", func(o []*tobj.Object) []*tobj.Object {
			return append(o[:1], o[2:]...)
		}, "ISLANDTRUST3004"},
		{"missing-backing", func(o []*tobj.Object) []*tobj.Object {
			return append(o[:2], o[3:]...)
		}, "ISLANDTRUST3004"},
		{"missing-full", func(o []*tobj.Object) []*tobj.Object { return o[:3] }, "ISLANDTRUST3004"},
		{"changed-full", func(o []*tobj.Object) []*tobj.Object {
			o[3].Code[0] ^= 1
			return o
		}, "ISLANDTRUST3004"},
		{"changed-consumer", func(o []*tobj.Object) []*tobj.Object {
			o[1].Code[0] ^= 1
			return o
		}, "unauthenticated origin"},
		{"changed-backing", func(o []*tobj.Object) []*tobj.Object {
			o[2].Code[0] ^= 1
			return o
		}, "unauthenticated origin"},
		{"reordered-backing", func(o []*tobj.Object) []*tobj.Object {
			o[2].Symbols[0], o[2].Symbols[1] = o[2].Symbols[1], o[2].Symbols[0]
			return o
		}, "unauthenticated origin"},
		{"module-name-only", func(o []*tobj.Object) []*tobj.Object {
			o[1].Code, o[1].Relocs, o[1].Symbols = []byte{0xc3}, nil, o[1].Symbols[:1]
			return o
		}, "ISLANDTRUST3001"},
		{"backing-direct-import", func(o []*tobj.Object) []*tobj.Object {
			o[0].Relocs[0].Name = runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol
			return o
		}, "ISLANDTRUST3002"},
		{"cleanup-import", func(o []*tobj.Object) []*tobj.Object {
			o[0].Relocs[0].Name = runtimeabi.MemoryRuntimeIslandCloseRetryV2Symbol
			return o
		}, "ISLANDTRUST3002"},
		{"function-address", func(o []*tobj.Object) []*tobj.Object {
			o[0].Relocs[0].Kind = tobj.RelocFuncAddrDisp32
			return o
		}, "ISLANDTRUST3005"},
		{"data-function-address", func(o []*tobj.Object) []*tobj.Object {
			o[0].Relocs[0].Kind = tobj.RelocDataFuncAbs64
			return o
		}, "ISLANDTRUST3005"},
		{"non-call-opcode", func(o []*tobj.Object) []*tobj.Object {
			o[0].Code[0] = 0xe9
			return o
		}, "ISLANDTRUST3005"},
		{"nonzero-displacement", func(o []*tobj.Object) []*tobj.Object {
			o[0].Code[1] = 1
			return o
		}, "ISLANDTRUST3005"},
		{"addend", func(o []*tobj.Object) []*tobj.Object {
			o[0].Relocs[0].Addend = 1
			return o
		}, "ISLANDTRUST3005"},
		{"caller-requirements", func(o []*tobj.Object) []*tobj.Object {
			profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
			if err != nil {
				t.Fatal(err)
			}
			o[0].RequirementProfile = &profile
			return o
		}, "ISLANDTRUST3003"},
	} {
		t.Run(test.name, func(t *testing.T) {
			objects := test.edit(islandTrustObjectsForTest(t))
			_, err := InspectX64ObjectsForRuntimeTrustV1(objects, "main",
				[]byte{0xe8, 0, 0, 0, 0, 0xc3}, 1, 0)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("substitution %s: got %v, want %s", test.name, err, test.want)
			}
		})
	}
}

func TestHostedIslandRuntimeTrustCannotCrossProductBoundaries(t *testing.T) {
	stub := []byte{0xe8, 0, 0, 0, 0, 0xc3}
	for _, test := range []struct {
		name string
		want string
	}{
		{"ordinary", "ISLANDTRUST3007"},
		{"static-discovery", "ISLANDTRUST3007"},
		{"no-import", "ISLANDTRUST3007"},
		{"kernel", "ISLANDTRUST3007"},
		{"replaced-provider", "ISLANDTRUST3004"},
		{"static-bootstrap", "unauthenticated origin"},
		{"static-backing", "unauthenticated origin"},
		{"hosted-backing-static", "unauthenticated origin"},
		{"direct-root", "unauthenticated origin"},
	} {
		t.Run(test.name, func(t *testing.T) {
			objects := islandTrustObjectsForTest(t)
			hosted, err := memrt.BuildLinuxX64HostedIslandObject()
			if err != nil {
				t.Fatal(err)
			}
			objects[3] = hosted
			switch test.name {
			case "ordinary", "static-discovery", "static-backing":
			default:
				backing, err := memrt.BuildLinuxX64HostedIslandBackingObject()
				if err != nil {
					t.Fatal(err)
				}
				objects[2] = backing
			}
			caller := objects[0]
			if test.name != "no-import" {
				offset := uint32(len(caller.Code))
				caller.Code = append(caller.Code, stub...)
				caller.Relocs = append(caller.Relocs, tobj.Reloc{
					Kind: tobj.RelocImportCallRel32, At: offset + 1, Name: "libc.so.6:dlclose",
				})
			}
			switch test.name {
			case "kernel":
				profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
					caller.RequirementProfile.Requirements|tobj.ObjectRequirementKernelMemrtV1)
				if err != nil {
					t.Fatal(err)
				}
				caller.RequirementProfile = &profile
			case "replaced-provider":
				hosted.Code[0] ^= 1
			case "static-bootstrap":
				bootstrap, err := memrt.BuildLinuxX64IslandBootstrapObject()
				if err != nil {
					t.Fatal(err)
				}
				objects = append(objects, bootstrap)
			case "direct-root":
				caller.Relocs[0].Kind = tobj.RelocDataDisp32
				caller.Relocs[0].Name = runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1
			}
			switch test.name {
			case "ordinary", "hosted-backing-static":
				_, err = LinkX64Objects(objects, "main", stub, 1, 0)
			case "static-discovery":
				_, err = InspectX64ObjectsForRuntimeTrustV1(objects, "main", stub, 1, 0)
			default:
				_, err = LinkX64HostedIslandObjects(objects, "main", stub, 1, 0)
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("hosted trust boundary: got %v, want %s", err, test.want)
			}
		})
	}
}

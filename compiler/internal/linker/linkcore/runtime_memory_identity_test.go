package linkcore

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestMemoryRuntimeMaintenanceProviderIdentitiesAreCurrent(t *testing.T) {
	for _, actors := range []bool{false, true} {
		for _, surface := range []bool{false, true} {
			t.Run(fmt.Sprintf("actors-%v-surface-%v", actors, surface), func(t *testing.T) {
				var provider *tobj.Object
				var err error
				if actors {
					provider, err = memrt.BuildLinuxX64ActorMaintenanceObject(surface)
				} else if surface {
					provider, err = memrt.BuildLinuxX64SurfaceMaintenanceObject()
				} else {
					provider, err = memrt.BuildLinuxX64MaintenanceObject()
				}
				if err != nil {
					t.Fatal(err)
				}
				if !isExactMemoryRuntimeMaintenanceProviderV1(provider) {
					wire, err := tobj.MarshalObject(provider)
					if err != nil {
						t.Fatal(err)
					}
					t.Fatalf("maintenance identity is stale; wire SHA-256: %x", sha256.Sum256(wire))
				}
				provider.Code[0] ^= 1
				if isExactMemoryRuntimeMaintenanceProviderV1(provider) {
					t.Fatal("modified maintenance provider retained private-root authority")
				}
				provider.Code[0] ^= 1
				provider.Relocs[0].Addend++
				if isExactMemoryRuntimeMaintenanceProviderV1(provider) {
					t.Fatal("modified maintenance relocation retained private-root authority")
				}
			})
		}
	}
}

func TestMemoryRuntimeV2FullProviderIdentityIsCurrent(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(provider)
	if err != nil {
		t.Fatal(err)
	}
	if !isExactMemoryRuntimeV2FullProviderV1(provider) {
		t.Fatalf("full Memory provider identity is stale; current wire SHA-256: %x",
			sha256.Sum256(wire))
	}
	if len(provider.Code) == 0 {
		t.Fatal("full Memory provider has no executable code")
	}
	provider.Code[0] ^= 1
	if isExactMemoryRuntimeV2FullProviderV1(provider) {
		t.Fatal("modified Memory provider retained private-root authority")
	}
}

// The module-name check in front of the digest comparison changes no answer:
// the digest alone already rejects the provider under any other module name.
func TestMemoryRuntimeV2FullProviderIdentityCoversModuleName(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	if provider.Module != runtimeabi.MemoryRuntimeV2Module {
		t.Fatalf("full Memory provider module = %q", provider.Module)
	}
	provider.Module += ".renamed"
	if exactCompilerRuntimeObjectV1(provider, exactMemoryRuntimeV2FullObjectSHA256V1) {
		t.Fatal("full Memory provider digest does not cover the module name")
	}
	if isExactMemoryRuntimeV2FullProviderV1(provider) {
		t.Fatal("renamed Memory provider retained private-root authority")
	}
	if isExactMemoryRuntimeV2FullProviderV1(nil) {
		t.Fatal("missing object was accepted as the full Memory provider")
	}
}

// fourCallMaintenanceIdentityForTestV1 is the maintenance check as four
// separate whole-object comparisons, with no module-name check in front.
func fourCallMaintenanceIdentityForTestV1(obj *tobj.Object) bool {
	return exactCompilerRuntimeObjectV1(obj, exactMemoryRuntimeMaintenanceObjectSHA256V1) ||
		exactCompilerRuntimeObjectV1(obj, exactMemoryRuntimeSurfaceMaintenanceObjectSHA256V1) ||
		exactCompilerRuntimeObjectV1(obj, exactMemoryRuntimeActorMaintenanceObjectSHA256V1) ||
		exactCompilerRuntimeObjectV1(obj, exactMemoryRuntimeActorSurfaceMaintenanceObjectSHA256V1)
}

// The module-name check and the single digest change no answer of the
// maintenance check: it rules like four separate comparisons on every object.
func TestMemoryRuntimeMaintenanceProviderIdentityRulesLikeFourComparisons(t *testing.T) {
	build := func(name string, object *tobj.Object, err error) *tobj.Object {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return object
	}
	plain, err := memrt.BuildLinuxX64MaintenanceObject()
	objects := map[string]*tobj.Object{"plain": build("plain", plain, err)}
	surface, err := memrt.BuildLinuxX64SurfaceMaintenanceObject()
	objects["surface"] = build("surface", surface, err)
	actors, err := memrt.BuildLinuxX64ActorMaintenanceObject(false)
	objects["actors"] = build("actors", actors, err)
	actorSurface, err := memrt.BuildLinuxX64ActorMaintenanceObject(true)
	objects["actor-surface"] = build("actor-surface", actorSurface, err)
	full, err := memrt.BuildLinuxX64V2FullObject()
	objects["full-provider"] = build("full-provider", full, err)

	cases := map[string]struct {
		object *tobj.Object
		want   bool
	}{
		"missing":       {nil, false},
		"empty":         {&tobj.Object{}, false},
		"name-only":     {&tobj.Object{Module: runtimeabi.MemoryRuntimeMaintenanceModuleV1}, false},
		"full-provider": {objects["full-provider"], false},
	}
	for _, name := range []string{"plain", "surface", "actors", "actor-surface"} {
		object := objects[name]
		if object.Module != runtimeabi.MemoryRuntimeMaintenanceModuleV1 {
			t.Fatalf("%s: maintenance provider module = %q", name, object.Module)
		}
		cases[name] = struct {
			object *tobj.Object
			want   bool
		}{object, true}

		// The attestation fields are outside the identity; everything else is in.
		attested := tobj.CloneObject(object)
		attested.CodegenCacheVariant = "x64-target-features-v1|portable_baseline|sse2"
		cases[name+"/attested"] = struct {
			object *tobj.Object
			want   bool
		}{attested, true}
		for change, apply := range map[string]func(*tobj.Object){
			"renamed":  func(o *tobj.Object) { o.Module += ".renamed" },
			"unnamed":  func(o *tobj.Object) { o.Module = "" },
			"as-full":  func(o *tobj.Object) { o.Module = runtimeabi.MemoryRuntimeV2Module },
			"code":     func(o *tobj.Object) { o.Code[len(o.Code)-1] ^= 1 },
			"symbol":   func(o *tobj.Object) { o.Symbols[0].Offset++ },
			"reloc":    func(o *tobj.Object) { o.Relocs[0].Addend++ },
			"compiler": func(o *tobj.Object) { o.CompilerVersion += "-other" },
			"unmarshallable": func(o *tobj.Object) {
				o.Symbols = append(o.Symbols, o.Symbols[0])
			},
		} {
			changed := tobj.CloneObject(object)
			apply(changed)
			cases[name+"/"+change] = struct {
				object *tobj.Object
				want   bool
			}{changed, false}
		}
	}
	for name, test := range cases {
		got := isExactMemoryRuntimeMaintenanceProviderV1(test.object)
		if four := fourCallMaintenanceIdentityForTestV1(test.object); got != four || got != test.want {
			t.Errorf("%s: the maintenance check says %v, four comparisons say %v, want %v",
				name, got, four, test.want)
		}
	}
	for _, expected := range []string{
		exactMemoryRuntimeMaintenanceObjectSHA256V1,
		exactMemoryRuntimeSurfaceMaintenanceObjectSHA256V1,
		exactMemoryRuntimeActorMaintenanceObjectSHA256V1,
		exactMemoryRuntimeActorSurfaceMaintenanceObjectSHA256V1,
	} {
		if len(expected) != 64 {
			t.Fatalf("maintenance identity %q is not a SHA-256 digest", expected)
		}
	}
}

func TestCompilerRuntimeObjectDigestV1IsTheLowerCaseHexWireDigest(t *testing.T) {
	object, err := memrt.BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256(wire))
	object.CodegenCacheVariant = "x64-target-features-v1|portable_baseline|sse2"
	if got, ok := compilerRuntimeObjectDigestV1(object); !ok || got != want {
		t.Fatalf("digest = %q, %v; want %q", got, ok, want)
	}
	if object.CodegenCacheVariant == "" {
		t.Fatal("the digest cleared the caller's attestation")
	}
	if exactCompilerRuntimeObjectV1(object, want[:63]) ||
		exactCompilerRuntimeObjectV1(object, want+"0") ||
		exactCompilerRuntimeObjectV1(nil, want) || !exactCompilerRuntimeObjectV1(object, want) {
		t.Fatal("the exact check accepts a digest of another length or a missing object")
	}
}

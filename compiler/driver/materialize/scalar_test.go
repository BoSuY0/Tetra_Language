package materialize

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/driver/buildwasm"
	"tetra_language/compiler/ir/tsir"
	"tetra_language/compiler/opt/optlevel"
)

func TestTodexExecutesPortableGeometry(t *testing.T) {
	ctx := context.Background()
	root, err := filepath.Abs("../../../packages/tetra-surface")
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := Compile(ctx, "testdata/geometry.t4", SourceOptions{
		Allow: tsir.IO,
		World: compiler.WorldOptions{DependencyRoots: []compiler.ModuleRoot{{Root: root}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	bundle := verified(t, p)
	digest := bundle.Digest()
	t.Logf("signed geometry Todex SHA-256: %x", digest)
	for _, target := range []string{"linux-x64", "linux-arm64", "wasm32-web"} {
		t.Run(target, func(t *testing.T) {
			builder, err := Prepare(Options{Target: target, Optimization: optlevel.O2})
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			path := filepath.Join(root, "geometry")
			if target == "wasm32-web" {
				path += ".wasm"
			}
			if err := builder.Build(ctx, bundle, path, ProfileOptions{}); err != nil {
				t.Fatal(err)
			}
			const want = "Portable geometry OK\n"
			switch target {
			case "linux-x64":
				if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
					assertRun(t, path, want)
				}
			case "linux-arm64":
				if runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
					assertRun(t, path, want)
				} else if qemu, err := exec.LookPath("qemu-aarch64"); err == nil {
					got, err := exec.Command(qemu, path).CombinedOutput()
					if err != nil || string(got) != want {
						t.Fatalf("ARM64 geometry: %v, got %q, want %q", err, got, want)
					}
				} else {
					t.Log("ARM64 artifact built; qemu-aarch64 is unavailable")
				}
			case "wasm32-web":
				assertWebRun(t, path, want, 0)
			}
		})
	}
	if bundle.Digest() != digest {
		t.Fatal("materialization changed the signed bundle")
	}
}

func TestTodexMaterializesBrowserShadersAndLoader(t *testing.T) {
	ctx := context.Background()
	bundle := verified(t, example(t))
	path := filepath.Join(t.TempDir(), "portable.wasm")
	for _, render := range []string{"auto", "none"} {
		t.Run(render, func(t *testing.T) {
			builder, err := Prepare(Options{Target: "wasm32-web", Render: render})
			if err != nil {
				t.Fatal(err)
			}
			if err := builder.Build(ctx, bundle, path, ProfileOptions{}); err != nil {
				t.Fatal(err)
			}
			shaders := 0
			if render == "auto" {
				shaders = 1
			}
			assertWebRun(t, path, "Portable Todex OK\n", shaders)
		})
	}
}

func TestTodexExecutesOwnedBuffers(t *testing.T) {
	ctx := context.Background()
	p, _, err := Compile(ctx, "testdata/buffers.t4", SourceOptions{Allow: tsir.IO})
	if err != nil {
		t.Fatal(err)
	}
	bundle := verified(t, p)
	digest := bundle.Digest()
	t.Logf("signed buffer Todex SHA-256: %x", digest)
	const want = "Portable buffers OK\n"
	for _, tc := range []struct {
		name, target string
		sandbox      bool
	}{
		{"linux-x64", "linux-x64", false},
		{"linux-x64-sandbox", "linux-x64", true},
		{"wasm32-web", "wasm32-web", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := tc.target
			if target == "linux-x64" && (runtime.GOOS != "linux" || runtime.GOARCH != "amd64") {
				t.Skip("native execution requires Linux x64")
			}
			builder, err := Prepare(Options{
				Target: target, Optimization: optlevel.O2, Sandbox: tc.sandbox,
			})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "buffers")
			if target == "wasm32-web" {
				path += ".wasm"
			}
			if err := builder.Build(ctx, bundle, path, ProfileOptions{}); err != nil {
				t.Fatal(err)
			}
			if target == "linux-x64" {
				assertRun(t, path, want)
			} else {
				assertWebRun(t, path, want, 0)
			}
		})
	}
	if bundle.Digest() != digest {
		t.Fatal("materialization changed the signed bundle")
	}
}

func assertWebRun(t *testing.T, path, want string, shaders int) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required to execute the WebAssembly artifact")
	}
	const code = `
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";
const { instantiateTetra, readTetraWGSL } = await import(pathToFileURL(process.argv[1]));
const data = Uint8Array.from(readFileSync(process.argv[2])).buffer;
console.log = line => process.stdout.write(line);
const { instance, module } = await instantiateTetra(undefined, null, null, null, data);
if (readTetraWGSL(module).length !== Number(process.argv[3])) throw Error("wrong shader count");
const cursor = instance.exports.__tetra_heap_cursor.value;
process.exitCode = instance.exports.tetra_main();
if (instance.exports.__tetra_heap_cursor.value !== cursor) throw Error("leaked Wasm allocation");
`
	loader := buildwasm.WebLoaderPath(path)
	got, err := exec.Command(
		node, "--input-type=module", "-e", code, loader, path, strconv.Itoa(shaders),
	).CombinedOutput()
	if err != nil || string(got) != want {
		t.Fatalf("Web geometry: %v, got %q, want %q", err, got, want)
	}
}

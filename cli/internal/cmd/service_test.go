package cmd

import (
	"context"
	"crypto/ed25519"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/cli/internal/econet"
	"tetra_language/compiler"

	native "tetra_language/compiler/driver/materialize"
	"tetra_language/compiler/ir/tsir"
)

func shopRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../examples/econet/shop_mesh")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestServiceMesh(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	images, err := defaultCLI().meshImages(t.Context(), shopRoot(t), key)
	if err != nil {
		t.Fatal(err)
	}
	for name, im := range images {
		file, err := compiler.ParseFile(im.Interface, name+".t4i")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if file.ServiceName() != im.File.ServiceName() {
			t.Fatalf("%s: lost service interface", name)
		}
		if name == "auth" {
			fn := file.Funcs[0]
			if len(fn.Params[0].Type.Where) != 1 || len(fn.SemanticClauses) != 1 {
				t.Fatal("missing where or budget")
			}
		}
	}
	for _, topology := range []string{"local", "cluster"} {
		t.Run(topology, func(t *testing.T) {
			p, err := econet.NewPlan(images, topology)
			if err != nil {
				t.Fatal(err)
			}
			ctx := t.Context()
			mesh, err := econet.Start(ctx, p, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer mesh.Close()
			check := func() {
				t.Helper()
				for _, test := range [][3]int32{
					{42, 4, 28}, {5, 4, -1}, {-1, 3, -1}, {42, 20, -2}, {42, 10, 70},
				} {
					got, err := mesh.Call(ctx, "checkout", test[0], test[1])
					if err != nil || got != test[2] {
						t.Fatalf("%v: got %d, %v, trace=%v", test, got, err, mesh.Trace())
					}
				}
			}
			check()
			nodes := mesh.Status(ctx)
			t.Logf("%+v", nodes)
			if topology == "local" {
				if len(nodes) != 1 || nodes[0].PeakKiB <= 0 || nodes[0].PeakKiB >= 20*1024 {
					t.Fatal("local process count or memory budget exceeded")
				}
				return
			}
			if len(nodes) != 4 {
				t.Fatal("expected four processes")
			}
			for _, n := range nodes {
				if n.Name != "inventory" {
					continue
				}
				if !n.Healthy || n.PID <= 0 {
					t.Fatal(n)
				}
				proc, err := os.FindProcess(n.PID)
				if err != nil {
					t.Fatal(err)
				}
				if err := proc.Kill(); err != nil {
					t.Fatal(err)
				}
				if err := mesh.WaitReady(ctx, 5*time.Second); err != nil {
					t.Fatal(err)
				}
				for _, fresh := range mesh.Status(ctx) {
					if fresh.Name == n.Name && (fresh.PID == n.PID || fresh.Restarts != 1) {
						t.Fatal("inventory not restarted", fresh)
					}
				}
				check()
				t.Log(mesh.Trace())
				return
			}
			t.Fatal("missing inventory")
		})
	}
}

func TestServiceTodex(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	members, err := serviceMembers(shopRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(members) != 4 {
		t.Fatal("expected four members")
	}
	for name, pkg := range members {
		t.Run(filepath.Base(name), func(t *testing.T) {
			src, err := defaultCLI().resolveTodexInput(pkg.root)
			if err != nil {
				t.Fatal(err)
			}
			b, _, err := src.Load(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if b.Program().Allow&tsir.ServiceLibrary == 0 {
				t.Fatal("missing service")
			}
			builder, err := native.Prepare(native.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "selftest")
			if err := builder.Build(context.Background(), b, path, native.ProfileOptions{}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
			if raw, err := exec.Command(path).CombinedOutput(); err != nil {
				t.Fatalf("%s %v", raw, err)
			}
		})
	}
}

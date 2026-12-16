package wasm32_web_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Run the full Studio assertions against the same signed file passed to the
// Linux check. Neither test serves the bundle, its source, or the signing key.
func TestStudioTodex(t *testing.T) {
	bundle := os.Getenv("TETRA_STUDIO_TODEX")
	if bundle == "" {
		t.Skip("set TETRA_STUDIO_TODEX to the absolute path of the signed Studio bundle")
	}
	repo := findRealWebGPURepoRoot(t)
	if !filepath.IsAbs(bundle) {
		t.Fatal("TETRA_STUDIO_TODEX must be absolute")
	}
	root := t.TempDir()
	digest := todexDigest(t, bundle)
	t.Logf("Studio SHA-256: %x", digest)
	cmd := exec.CommandContext(t.Context(), filepath.Join(repo, "tetra"),
		"materialize", bundle, "--target", "wasm32-web", "-O2", "-o", "studio.wasm")
	cmd.Dir = root
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("materialize: %v: %s", err, data)
	}
	if todexDigest(t, bundle) != digest {
		t.Fatal("materialization changed the Studio bundle")
	}
	// The native materializer names its launch page after the output stem.
	launch := filepath.Join(root, "studio.surface.html")
	index := filepath.Join(root, "index.html")
	if _, err := os.Stat(index); os.IsNotExist(err) {
		if err := os.Rename(launch, index); err != nil {
			t.Fatal(err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
	t.Run("Firefox", func(t *testing.T) { checkStudioFirefox(t, root) })
	t.Run("Chromium", func(t *testing.T) { checkStudioChromium(t, root) })
	t.Run("Interaction", func(t *testing.T) { checkStudioInteraction(t, root) })
}

func todexDigest(t *testing.T, path string) [sha256.Size]byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(raw)
}

// Exercise the CLI as well as the host: neither backend may read the input
// project after signing. Keep the development key outside the served directory.
func TestSurfaceWindowTodexRoundTrip(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Surface requires Linux x64")
	}
	cli := os.Getenv("TETRA_SURFACE_TEST_CLI")
	if cli == "" {
		t.Skip("set TETRA_SURFACE_TEST_CLI to the reference CLI built from ./cli/cmd/tetra")
	}
	root := findRealWebGPURepoRoot(t)
	work, web := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	run := func(args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, cli, args...)
		cmd.Dir = work
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return out
	}
	project := filepath.Join(root, "compiler", "driver", "materialize", "testdata", "surface_window")
	bundle := filepath.Join(work, "window.tdx")
	run("build", "--emit", "todex", "-o", bundle, project)
	want := todexDigest(t, bundle)
	t.Logf("Surface window SHA-256: %x", want)
	if out := run("run", bundle); !bytes.Contains(out, []byte("Signed Surface window OK")) {
		t.Fatalf("Linux window: %s", out)
	}
	if todexDigest(t, bundle) != want {
		t.Fatal("native execution changed the signed bundle")
	}
	run("materialize", bundle, "--target", "wasm32-web", "-o", filepath.Join(web, "window.wasm"))
	if todexDigest(t, bundle) != want {
		t.Fatal("browser materialization changed the signed bundle")
	}
	const page = `<!doctype html>
<pre id="result">startup</pre>
<script type="module">
import { runTetra } from "./window.mjs";
const result = document.querySelector("#result");
try {
  result.textContent = "exit:" + await runTetra("./window.wasm");
} catch (error) {
  result.textContent = "error:" + error;
}
</script>`
	if err := os.WriteFile(filepath.Join(web, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := runSurfaceWebPage(t, web); got != "exit:0" {
		t.Fatalf("browser window: %s", got)
	}
}

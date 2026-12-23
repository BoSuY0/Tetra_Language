//go:build linux

package trust

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestRealSlotDerivationMatchesManualRestamp(t *testing.T) {
	if os.Getenv("TETRA_TRUST_INTEGRATION") != "1" {
		t.Skip("set TETRA_TRUST_INTEGRATION=1 with a task-owned writable verify slot")
	}
	root, slot := os.Getenv("TETRA_TRUST_ROOT"), os.Getenv("TETRA_TRUST_SLOT")
	heavy, goBinary := os.Getenv("TETRA_TRUST_HEAVY"), os.Getenv("TETRA_TRUST_GO")
	var reports []Derivation
	d := Deriver{LiveRoot: root, HeavyPath: heavy, GoBinary: goBinary,
		GoCache: os.Getenv("TETRA_TRUST_CACHE"), GoTmp: os.Getenv("TETRA_TRUST_TMP"),
		Output: os.Stderr, OnResult: func(r Derivation) { reports = append(reports, r) }}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	if err := d.Prepare(ctx, slot); err != nil {
		t.Fatal(err)
	}
	derived, err := readOutputs(slot)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Prepare(ctx, slot); err != nil {
		t.Fatal(err)
	}
	if len(reports) != 2 || reports[1].CacheHit || reports[1].FixedPointSkipped == "" {
		t.Fatalf("unchanged outputs did not skip the second pass: %+v", reports)
	}
	cached, err := readOutputs(slot)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range outputs {
		if !bytes.Equal(derived[i], cached[i]) {
			t.Fatalf("cached trust differs: %s", name)
		}
	}
	const manual = `
set -euo pipefail
v1() {
  "$TETRA_TRUST_HEAVY" "$TETRA_TRUST_GO" run -buildvcs=false \
    ./compiler/cmd/generate-runtime-object-trust-manifest-internal --target linux-x64 \
    --out-go compiler/runtime/runtimeobjecttrust/generated_linux_x64.go \
    --inventory docs/contracts/runtime/runtime-object-trust-manifest.v1.json
}
denials() {
  "$TETRA_TRUST_HEAVY" "$TETRA_TRUST_GO" run -buildvcs=false \
    ./compiler/cmd/generate-runtime-object-trust-manifest-internal \
    --denial-targets macos-x64,windows-x64,wasm32-wasi,wasm32-web \
    --out-go compiler/runtime/runtimeobjecttrust/generated_denials.go
}
v1
denials
"$TETRA_TRUST_HEAVY" bash scripts/dev/generate-runtime-object-trust-standalone-static-v2.sh
v1
denials
`
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c", manual)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = slot, os.Environ(), os.Stdout, os.Stderr
	started := time.Now()
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	manualTime := time.Since(started)
	want, err := readOutputs(slot)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range outputs {
		if !bytes.Equal(derived[i], want[i]) {
			t.Fatalf("manual restamp differs: %s", name)
		}
	}
	t.Logf("first_hit=%t first_total=%s lookup=%s generation=%s fixed-point=%s",
		reports[0].CacheHit, reports[0].TotalTime, reports[0].CacheLookupTime,
		reports[0].GenerateTime, reports[0].FixedPointTime)
	t.Logf("second_hit=%t second_total=%s lookup=%s", reports[1].CacheHit,
		reports[1].TotalTime, reports[1].CacheLookupTime)
	t.Logf("first_steps=%v first_fixed_steps=%v second_steps=%v", reports[0].GenerateSteps,
		reports[0].FixedPointSteps, reports[1].GenerateSteps)
	t.Logf("manual=%s digest=%s input=%s", manualTime, reports[1].OutputsDigest,
		reports[1].InputDigest)
}

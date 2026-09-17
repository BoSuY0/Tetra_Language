package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActorStaticABIBuildRejectsBeforeLegacyCachePlanning(t *testing.T) {
	for _, typeName := range []string{"ActorRef<Int>", "ReceiveResult<Int>", "TaskCancelCause"} {
		t.Run(typeName, func(t *testing.T) {
			testActorStaticABIBuildRejects(t, typeName)
		})
	}
}

func testActorStaticABIBuildRejects(t *testing.T, typeName string) {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	output := filepath.Join(dir, "main.bin")
	source := []byte("func echo(value: " + typeName + ") -> " + typeName + ":\n" +
		"    return value\nfunc main() -> Int:\n    return 0\n")
	if err := os.WriteFile(input, source, 0600); err != nil {
		t.Fatal(err)
	}
	if err := BuildFile(input, output, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "ACTV1099") {
		t.Fatalf("static-only type reached legacy module cache/code generation: %v", err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("static-only %s emitted an executable: %v", typeName, err)
	}
}

func TestActorStaticABIClockBuildRejectsLegacyLowering(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clock.tetra")
	output := filepath.Join(dir, "clock.bin")
	source := []byte("func main() -> Int uses runtime:\n" +
		"    monotonic_now()\n    instant_after_ms(0)\n    return 0\n")
	if err := os.WriteFile(input, source, 0600); err != nil {
		t.Fatal(err)
	}
	if err := BuildFile(input, output, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "ACTV1099") {
		t.Fatalf("full-v1 clock reached legacy code generation: %v", err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("unimplemented clock ABI emitted output: %v", err)
	}
}

func TestActorStaticABISendBuildRejectsLegacyLowering(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "send.tetra")
	output := filepath.Join(dir, "send.bin")
	source := []byte("func transmit(target: ActorRef<Int>, value: Int) -> " +
		"SendResult<Int> uses actors:\n    return send_typed(target, value)\n" +
		"func main() -> Int:\n    return 0\n")
	if err := os.WriteFile(input, source, 0600); err != nil {
		t.Fatal(err)
	}
	if err := BuildFile(input, output, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "ACTV1099") {
		t.Fatalf("full-v1 send reached legacy code generation: %v", err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("unimplemented send ABI emitted output: %v", err)
	}
}

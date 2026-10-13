//go:build linux && amd64

package linker

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

// This uses the actual combined entry stub and Memory/Kernel producers. The
// private identity check is the fixture main body; no P68 permit is granted and
// no Actor activation, locator or dispatch path is substituted by this test.
func TestP68WorkerIdentityV2MatchesNativeKernelBootstrap(t *testing.T) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	code, err := actorprogramrt.BuildWorkerIdentityCheckV2()
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "p68-worker-identity-native-bootstrap",
		RequirementProfile: &profile,
		Code:               code,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
	}
	objects, err := buildruntime.SelectKernelMemrtBindingV1(
		"linux-x64", []*tobj.Object{mainObject}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		objects, "main", runtimeobjecttrust.ProfileKernelCombined,
	)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/p68-worker-identity"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	outputPath := t.TempDir() + "/p68-worker-identity.output"
	outputFile, err := os.Create(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	command.Stdout, command.Stderr = outputFile, outputFile
	if err := command.Start(); err != nil {
		_ = outputFile.Close()
		t.Fatal(err)
	}
	pid := command.Process.Pid
	reaped := false
	t.Cleanup(func() {
		if !reaped {
			_ = command.Process.Kill()
			_ = syscall.Kill(pid, syscall.SIGCONT)
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(pid, &status, 0, nil)
		}
		_ = command.Process.Release()
		_ = outputFile.Close()
	})
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &status, syscall.WUNTRACED, nil); err != nil {
		t.Fatal(err)
	}
	if !status.Stopped() || status.StopSignal() != syscall.SIGSTOP {
		t.Fatalf("worker identity did not reach the lifecycle evidence stop: %v", status)
	}
	if err := syscall.Kill(pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	reaped = true
	if err := outputFile.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil || !status.Exited() || status.ExitStatus() != 0 {
		t.Fatalf("worker identity status=%v timeout=%v output=%q", status, ctx.Err(), output)
	}
}

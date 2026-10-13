//go:build linux && amd64

package x64core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
)

func TestBulkCopyV1NativeLengthsOffsetsAndForwardOverlap(t *testing.T) {
	for _, shift := range []int32{0, 1, 2} {
		width := 1 << shift
		for _, length := range []int{0, 1, 15, 16, 17, 4096, 65537} {
			for _, layout := range []string{"unaligned-disjoint", "same", "left", "right"} {
				t.Run(fmt.Sprintf("width%d/len%d/%s", width, length, layout), func(t *testing.T) {
					src, dst := 3, 3+length*width+7
					switch layout {
					case "same":
						dst = src
					case "left":
						dst = src - 1
					case "right":
						dst = src + 1
					}
					buffer := make([]byte, 2*length*width+32)
					for i := range buffer {
						buffer[i] = byte(i*29 + 3)
					}
					want := append([]byte(nil), buffer...)
					element := make([]byte, width)
					for i := 0; i < length; i++ {
						copy(element, want[src+i*width:src+(i+1)*width])
						copy(want[dst+i*width:dst+(i+1)*width], element)
					}
					fn := bulkCopyNativeFixtureV1(buffer, src, dst, length, length+2, shift)
					got, status := runBulkCopyNativeV1(t, fn, false)
					if status != 0 || !bytes.Equal(got, want) {
						t.Fatalf("bulk copy status=%d, output equals forward element copy=%t",
							status, bytes.Equal(got, want))
					}
					// Compare the former machine path on the dangerous unaligned
					// forward overlap as well as the independent element oracle.
					if layout == "right" {
						baseline, oldStatus := runBulkCopyNativeV1(t, fn, true)
						if oldStatus != 0 || !bytes.Equal(got, baseline) {
							t.Fatalf("former element path status=%d, output identical=%t",
								oldStatus, bytes.Equal(got, baseline))
						}
					}
				})
			}
		}
	}
}

func TestBulkCopyV1NativeBoundsAndEmptyRanges(t *testing.T) {
	for _, tc := range []struct {
		name       string
		length     int
		destLength int
		want       int
	}{
		{"empty", 0, 0, 0},
		{"destination-short", 17, 16, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := bulkCopyNativeFixtureV1(make([]byte, 80), 1, 40, tc.length, tc.destLength, 0)
			_, status := runBulkCopyNativeV1(t, fn, false)
			if status != tc.want {
				t.Fatalf("status=%d, want %d", status, tc.want)
			}
		})
	}
}

func TestBulkCopyV1RejectsNegativeLabelsOnBothMachinePaths(t *testing.T) {
	for _, tc := range []struct {
		name        string
		start, end  int
		wantInvalid int
	}{
		{"start", -10, 11, -10},
		{"end", 10, -11, -11},
		{"both", -10, -11, -10},
	} {
		for _, disabled := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/disabled%t", tc.name, disabled), func(t *testing.T) {
				fn := bulkCopyNativeFixtureV1(make([]byte, 80), 1, 40, 17, 17, 0)
				for i := range fn.Instrs {
					switch fn.Instrs[i].Label {
					case 10:
						fn.Instrs[i].Label = tc.start
					case 11:
						fn.Instrs[i].Label = tc.end
					}
				}
				_, err := x64obj.BuildObject([]ir.IRFunc{fn}, NewEmitFunc(x64abi.LinuxSysV()),
					x64.CodegenOptions{DisableMachinePaths: disabled}, x64obj.Options{})
				want := fmt.Sprintf("negative label %d", tc.wantInvalid)
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("backend error=%v, want %q", err, want)
				}
			})
		}
	}
}

func bulkCopyNativeFixtureV1(
	buffer []byte, sourceOffset, destinationOffset, length, destLength int, shift int32,
) ir.IRFunc {
	op := ir.IRBulkCopyV1{SourcePointerLocal: 0, SourceLengthLocal: 1,
		DestinationPointerLocal: 2, DestinationLengthLocal: 3,
		IndexLocal: 4, ValueLocal: 5, StartLabel: 10, EndLabel: 11,
		ElementShift: shift, ProofID: "proof:copy-loop:native-fixture"}
	code := []ir.IRInstr{
		{Kind: ir.IRStrLit, Str: buffer, BlobStorage: ir.IRBlobStorageMutableV1},
		{Kind: ir.IRStoreLocal, Local: 7}, {Kind: ir.IRStoreLocal, Local: 6},
		{Kind: ir.IRLoadLocal, Local: 6},
		{Kind: ir.IRConstI64, Imm64: uint64(sourceOffset)}, {Kind: ir.IRAddI64},
		{Kind: ir.IRStoreLocal, Local: 0},
		{Kind: ir.IRConstI32, Imm: int32(length)}, {Kind: ir.IRStoreLocal, Local: 1},
		{Kind: ir.IRLoadLocal, Local: 6},
		{Kind: ir.IRConstI64, Imm64: uint64(destinationOffset)}, {Kind: ir.IRAddI64},
		{Kind: ir.IRStoreLocal, Local: 2},
		{Kind: ir.IRConstI32, Imm: int32(destLength)}, {Kind: ir.IRStoreLocal, Local: 3},
	}
	code = append(code, op.ProofLoopV1()...)
	code = append(code,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 6}, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 7},
		ir.IRInstr{Kind: ir.IRWrite}, ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRReturn})
	return ir.IRFunc{Name: "main", LocalSlots: 8, ReturnSlots: 1, Instrs: code,
		ContractDigest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("bulk-copy-native-v1")))}
}

func runBulkCopyNativeV1(t *testing.T, fn ir.IRFunc, disabled bool) ([]byte, int) {
	t.Helper()
	object, err := x64obj.BuildObject([]ir.IRFunc{fn}, NewEmitFunc(x64abi.LinuxSysV()),
		x64.CodegenOptions{DisableMachinePaths: disabled}, x64obj.Options{})
	if err != nil {
		t.Fatal(err)
	}
	object.Target, object.Module = "linux-x64", "fixture.bulk.copy.v1"
	profile, err := tobj.DeriveObjectRequirementsV1(object.Target, []ir.IRFunc{fn})
	if err != nil {
		t.Fatal(err)
	}
	object.RequirementProfile = &profile
	image, err := linker.LinkLinuxX64([]*tobj.Object{object}, "main")
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/bulk-copy"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", "ulimit -v 1600000; exec \"$1\"", "sh", path)
	output, err := command.CombinedOutput()
	if command.ProcessState == nil || ctx.Err() != nil {
		t.Fatalf("native copy did not finish: %v/%v", err, ctx.Err())
	}
	return output, command.ProcessState.ExitCode()
}

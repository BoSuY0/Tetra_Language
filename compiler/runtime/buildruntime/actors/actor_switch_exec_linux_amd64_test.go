//go:build linux && amd64

package actors

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func asxRequireUserSHSTKV2(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		t.Fatalf("read CPU flags: %v", err)
	}
	seenFlags := false
	for _, line := range strings.Split(string(raw), "\n") {
		key, values, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "flags" {
			continue
		}
		seenFlags = true
		for _, flag := range strings.Fields(values) {
			if flag == "user_shstk" {
				t.Log("CPU flag user_shstk is present")
				return
			}
		}
	}
	if !seenFlags {
		t.Fatal("/proc/cpuinfo contains no CPU flags")
	}
	t.Skip("missing user_shstk flag in /proc/cpuinfo")
}

func asxChildV2(t *testing.T, image asxImageV2, trace bool) (
	*exec.Cmd, *os.File, context.Context, context.CancelFunc,
) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "actor-switch")
	if err := os.WriteFile(path, image.elf, 0o755); err != nil {
		t.Fatal(err)
	}
	stdout, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	command := exec.CommandContext(ctx, path)
	command.Stdout = stdout
	command.Stderr = stdout
	if trace {
		command.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	}
	return command, stdout, ctx, cancel
}

func asxReadOutputV2(t *testing.T, file *os.File) []byte {
	t.Helper()
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func asxRunChildV2(t *testing.T, image asxImageV2) []byte {
	t.Helper()
	command, stdout, ctx, cancel := asxChildV2(t, image, false)
	defer cancel()
	err := command.Run()
	raw := asxReadOutputV2(t, stdout)
	if err != nil || ctx.Err() != nil {
		prefix := raw[:min(len(raw), 160)]
		t.Fatalf("child failed: %v; timeout=%v; output=%x", err, ctx.Err(), prefix)
	}
	return raw
}

func asxWaitStopV2(pid int) (syscall.WaitStatus, error) {
	for {
		var status syscall.WaitStatus
		_, err := syscall.Wait4(pid, &status, 0, nil)
		if err == syscall.EINTR {
			continue
		}
		return status, err
	}
}

func asxTraceFaultV2(
	t *testing.T, image asxImageV2, signal syscall.Signal, wantRIP uint64, wantCode int32,
) []byte {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	command, stdout, ctx, cancel := asxChildV2(t, image, true)
	defer cancel()
	if err := command.Start(); err != nil {
		stdout.Close()
		t.Fatalf("start traced child: %v", err)
	}
	finished := false
	defer func() {
		if !finished {
			_ = command.Process.Kill()
			_ = command.Wait()
			_ = stdout.Close()
		}
	}()
	pid := command.Process.Pid
	status, err := asxWaitStopV2(pid)
	if err != nil || !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		t.Fatalf("initial ptrace stop: status=%v err=%v timeout=%v", status, err, ctx.Err())
	}
	if err := syscall.PtraceCont(pid, 0); err != nil {
		t.Fatalf("continue traced child: %v", err)
	}
	status, err = asxWaitStopV2(pid)
	if err != nil || !status.Stopped() || status.StopSignal() != signal {
		t.Fatalf("fault stop: status=%v err=%v timeout=%v", status, err, ctx.Err())
	}
	var regs syscall.PtraceRegs
	if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
		t.Fatalf("read fault registers: %v", err)
	}
	wantR15 := uint64(asxWorker)
	if signal == syscall.SIGILL {
		wantR15 += 8
	}
	var tlsWord, selfWord [8]byte
	_, tlsErr := syscall.PtracePeekData(pid, uintptr(asxTLS+32), tlsWord[:])
	_, selfErr := syscall.PtracePeekData(pid, uintptr(asxWorker), selfWord[:])
	if tlsErr != nil || selfErr != nil || regs.Fs_base != asxTLS || regs.R15 != wantR15 ||
		binary.LittleEndian.Uint64(tlsWord[:]) != asxWorker ||
		binary.LittleEndian.Uint64(selfWord[:]) != asxWorker {
		t.Fatalf("fault identity fs=%#x r15=%#x tls=%x self=%x errors=%v/%v",
			regs.Fs_base, regs.R15, tlsWord, selfWord, tlsErr, selfErr)
	}
	var info [128]byte
	_, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, syscall.PTRACE_GETSIGINFO,
		uintptr(pid), 0, uintptr(unsafe.Pointer(&info[0])), 0, 0)
	runtime.KeepAlive(&info)
	if errno != 0 {
		t.Fatalf("read fault siginfo: %v", errno)
	}
	gotSignal := int32(binary.LittleEndian.Uint32(info[0:4]))
	gotCode := int32(binary.LittleEndian.Uint32(info[8:12]))
	if gotSignal != int32(signal) || regs.Rip != wantRIP ||
		(wantCode != 0 && gotCode != wantCode) {
		t.Fatalf("fault signal=%d code=%d rip=%#x; want signal=%d code=%d rip=%#x",
			gotSignal, gotCode, regs.Rip, signal, wantCode, wantRIP)
	}
	if err := syscall.PtraceCont(pid, int(signal)); err != nil {
		t.Fatalf("deliver original fault: %v", err)
	}
	err = command.Wait()
	finished = true
	raw := asxReadOutputV2(t, stdout)
	exit, ok := err.(*exec.ExitError)
	if !ok || ctx.Err() != nil {
		t.Fatalf("traced child exit=%v timeout=%v", err, ctx.Err())
	}
	final, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !final.Signaled() || final.Signal() != signal {
		t.Fatalf("traced child final status=%v, want signal %d", exit.Sys(), signal)
	}
	t.Logf("fault signal=%d si_code=%d rip=%#x; final signal=%d",
		gotSignal, gotCode, regs.Rip, final.Signal())
	t.Logf("fault identity FS=%#x FS:32=%#x WorkerLocal.self=%#x r15=%#x",
		regs.Fs_base, binary.LittleEndian.Uint64(tlsWord[:]),
		binary.LittleEndian.Uint64(selfWord[:]), regs.R15)
	return raw
}

type asxRecordV2 [asxRecordWords]uint64

func asxWordV2(raw []byte, offset int) uint64 {
	return binary.LittleEndian.Uint64(raw[offset : offset+8])
}

func asxHeaderV2(t *testing.T, raw []byte, mode int) [asxHeaderBytes / 8]uint64 {
	t.Helper()
	var header [asxHeaderBytes / 8]uint64
	if len(raw) < asxHeaderBytes {
		t.Fatalf("child output has %d bytes, want at least %d", len(raw), asxHeaderBytes)
	}
	for index := range header {
		header[index] = asxWordV2(raw, index*8)
	}
	if header[0] != asxMagic || header[1] != 2 || header[2] != 1 ||
		header[3] != uint64(mode) || header[4] != asxRounds {
		t.Fatalf("child header=%#x", header[:6])
	}
	for _, offsets := range [][2]int{
		{asxHeaderNormalA, asxHeaderShadowA}, {asxHeaderNormalB, asxHeaderShadowB},
	} {
		normal, shadow := header[offsets[0]/8], header[offsets[1]/8]
		if normal < 1<<32 || shadow < 1<<32 || normal%4096 != 0 || shadow%4096 != 0 {
			t.Fatalf("invalid normal/shadow mapping %#x/%#x", normal, shadow)
		}
	}
	if header[asxHeaderTokenA/8] != (header[asxHeaderShadowA/8]+asxStackBytes)|1 ||
		header[asxHeaderTokenB/8] != (header[asxHeaderShadowB/8]+asxStackBytes)|1 {
		t.Fatalf("invalid initial restore tokens %#x/%#x",
			header[asxHeaderTokenA/8], header[asxHeaderTokenB/8])
	}
	return header
}

func asxDecodeLogV2(t *testing.T, raw []byte, mode int) (
	[asxHeaderBytes / 8]uint64, []asxRecordV2,
) {
	t.Helper()
	header := asxHeaderV2(t, raw, mode)
	count := header[asxHeaderCount/8]
	if count > (asxDataSize-asxHeaderBytes-0x1000)/asxRecordBytes ||
		uint64(len(raw)) != asxHeaderBytes+count*asxRecordBytes {
		t.Fatalf("record count=%d output bytes=%d", count, len(raw))
	}
	records := make([]asxRecordV2, count)
	for index := range records {
		for field := range records[index] {
			offset := asxHeaderBytes + index*asxRecordBytes + field*8
			records[index][field] = asxWordV2(raw, offset)
		}
	}
	return header, records
}

type asxTransitionV2 struct{ site, from, to int }

func asxVerifyRoundTripsV2(t *testing.T, image asxImageV2, mode int, raw []byte) {
	t.Helper()
	header, records := asxDecodeLogV2(t, raw, mode)
	steps := []asxTransitionV2{{1, 0, 1}, {2, 1, 0}, {3, 0, 2}, {4, 2, 1}, {5, 1, 0}}
	if mode == asxMediated {
		steps = []asxTransitionV2{
			{1, 0, 1}, {2, 1, 0}, {3, 0, 2}, {4, 2, 0}, {6, 0, 1}, {5, 1, 0},
		}
	}
	var pending [3]*asxRecordV2
	var fresh [3]int
	var schedulerRSP, schedulerSSP uint64
	before, after, rounds := 0, 0, 0
	awaiting, target := false, 0
	for index := range records {
		record := records[index]
		kind, id, site := int(record[0]), int(record[1]), int(record[2])
		if id < 0 || id > 2 || record[3]&7 != 0 || record[4]&7 != 0 ||
			record[10] != asxWorker {
			t.Fatalf("record %d has invalid context or pointers: %#x", index, record)
		}
		for reg := range asxRegs {
			if record[5+reg] != asxSentinel(id, reg) {
				t.Fatalf("record %d register %d=%#x, want %#x", index, reg,
					record[5+reg], asxSentinel(id, reg))
			}
		}
		if id != asxScheduler {
			normal := header[(asxHeaderNormalA+(id-1)*8)/8]
			shadow := header[(asxHeaderShadowA+(id-1)*8)/8]
			if record[3] < normal || record[3] > normal+asxStackBytes ||
				record[4] <= shadow || record[4] > shadow+asxStackBytes {
				t.Fatalf("record %d context %d rsp=%#x ssp=%#x outside mappings",
					index, id, record[3], record[4])
			}
		} else if record[3] == 0 || record[4] == 0 {
			t.Fatalf("record %d has zero scheduler stack pointer", index)
		}
		switch kind {
		case asxRecordFresh:
			if id == asxScheduler && index == 0 {
				schedulerRSP, schedulerSSP = record[3], record[4]
			} else if !awaiting || id != target {
				t.Fatalf("record %d unexpected fresh context %d", index, id)
			} else {
				awaiting = false
			}
			fresh[id]++
		case asxRecordBefore:
			step := steps[before%len(steps)]
			if awaiting || site != step.site || id != step.from || pending[id] != nil {
				t.Fatalf("record %d unexpected transition %d/%d, want %+v",
					index, id, site, step)
			}
			copy := record
			pending[id] = &copy
			before++
			awaiting, target = true, step.to
		case asxRecordAfter:
			if !awaiting || id != target || pending[id] == nil {
				t.Fatalf("record %d unexpected resumed context %d", index, id)
			}
			prior := pending[id]
			if site != int(prior[2]) || record[3] != prior[3] ||
				record[4] != prior[4] ||
				record[11] != prior[3]-56 || record[12] != image.switchResume ||
				record[13] != image.returnSites[site] {
				t.Fatalf("record %d resume=%#x prior=%#x want rip=%#x return=%#x",
					index, record, *prior, image.switchResume,
					image.returnSites[site])
			}
			pending[id] = nil
			awaiting = false
			after++
		case asxRecordRound:
			rounds++
			if awaiting || id != asxScheduler || record[3] != schedulerRSP ||
				record[4] != schedulerSSP || before != rounds*len(steps) {
				t.Fatalf("round %d scheduler rsp/ssp=%#x/%#x baseline=%#x/%#x",
					rounds, record[3], record[4], schedulerRSP, schedulerSSP)
			}
		default:
			t.Fatalf("record %d unknown type %d", index, kind)
		}
	}
	wantBefore := asxRounds * len(steps)
	if awaiting || rounds != asxRounds || before != wantBefore || after != wantBefore-2 ||
		fresh != [3]int{1, 1, 1} || pending[0] != nil || pending[1] == nil ||
		pending[2] == nil {
		t.Fatalf("incomplete log: rounds=%d before=%d after=%d fresh=%v awaiting=%v",
			rounds, before, after, fresh, awaiting)
	}
	t.Logf("status=%d rounds=%d pivots=%d resumes=%d records=%d scheduler rsp=%#x ssp=%#x",
		header[2], rounds, before, after, len(records), schedulerRSP, schedulerSSP)
	t.Logf("A normal=%#x shadow=%#x token=%#x; B normal=%#x shadow=%#x token=%#x",
		header[6], header[8], header[10], header[7], header[9], header[11])
	t.Logf("switch resume=%#x ret=%#x; return sites=%v", image.switchResume,
		image.switchRet, image.returnSites)
}

func TestActorSwitchExecV2BalancedPivotRoundTrips(t *testing.T) {
	asxRequireUserSHSTKV2(t)
	for _, tc := range []struct {
		name string
		mode int
	}{{"direct_primitive", asxDirect}, {"scheduler_mediated", asxMediated}} {
		t.Run(tc.name, func(t *testing.T) {
			image := asxEmitProgramV2(t, tc.mode)
			asxVerifyRoundTripsV2(t, image, tc.mode, asxRunChildV2(t, image))
		})
	}
}

func TestActorSwitchExecV2MismatchedRestoreTokenFaultsCPERR(t *testing.T) {
	asxRequireUserSHSTKV2(t)
	for _, tc := range []struct {
		name string
		mode int
	}{{"different_actor_token", asxMismatch}, {"consumed_token", asxUsed}} {
		t.Run(tc.name, func(t *testing.T) {
			image := asxEmitProgramV2(t, tc.mode)
			rip := image.switchRet
			if tc.mode == asxUsed {
				rip = image.switchPivot
			}
			raw := asxTraceFaultV2(t, image, syscall.SIGSEGV, rip, 10)
			if len(raw) != asxHeaderBytes {
				t.Fatalf("fault marker length=%d, want %d",
					len(raw), asxHeaderBytes)
			}
			header := asxHeaderV2(t, raw, tc.mode)
			t.Logf("fault marker confirms ARCH_SHSTK_STATUS=%d", header[2])
			evidence := header[asxHeaderEvidence/8:]
			if tc.mode == asxMismatch {
				tokenAddr := evidence[2]
				shadow := header[asxHeaderShadowB/8]
				if evidence[0] != image.returnSites[2] ||
					evidence[1] != image.returnSites[4] ||
					evidence[0] == evidence[1] || tokenAddr < shadow ||
					tokenAddr+16 > shadow+asxStackBytes ||
					evidence[3] != (tokenAddr+8)|1 {
					t.Fatalf("mismatched stack evidence=%#x", evidence)
				}
				t.Logf("A normal return=%#x B shadow return=%#x B token=%#x:%#x",
					evidence[0], evidence[1], evidence[2], evidence[3])
			} else {
				wantAddr := header[asxHeaderShadowA/8] + asxStackBytes - 8
				if evidence[0] != wantAddr ||
					evidence[1] != image.actorATrampolineReturn {
					t.Fatalf("consumed token evidence=%#x, want %#x:%#x",
						evidence[:2], wantAddr,
						image.actorATrampolineReturn)
				}
				t.Logf("consumed token slot=%#x now contains return RIP=%#x",
					evidence[0], evidence[1])
			}
		})
	}
}

func TestActorSwitchExecV2R15MismatchTraps(t *testing.T) {
	asxRequireUserSHSTKV2(t)
	image := asxEmitProgramV2(t, asxBadR15)
	raw := asxTraceFaultV2(t, image, syscall.SIGILL, image.switchTrap, 0)
	if len(raw) != asxHeaderBytes {
		t.Fatalf("fault marker length=%d, want %d", len(raw), asxHeaderBytes)
	}
	header := asxHeaderV2(t, raw, asxBadR15)
	t.Logf("fault marker confirms ARCH_SHSTK_STATUS=%d", header[2])
}

func TestActorSwitchExecV2SafepointPollReadsHandoff(t *testing.T) {
	asxRequireUserSHSTKV2(t)
	image := asxEmitProgramV2(t, asxPoll)
	raw := asxRunChildV2(t, image)
	if len(raw) != asxHeaderBytes {
		t.Fatalf("poll output length=%d, want %d", len(raw), asxHeaderBytes)
	}
	header := asxHeaderV2(t, raw, asxPoll)
	want := []uint64{0, 1, 0xa5a55a5a, 0xffffffff}
	got := header[asxHeaderPoll/8 : asxHeaderPoll/8+len(want)]
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("poll %d=%#x, want %#x", index, got[index], want[index])
		}
	}
	t.Logf("ARCH_SHSTK_STATUS=%d poll RAX=%s", header[2], fmt.Sprintf("%#x", got))
}

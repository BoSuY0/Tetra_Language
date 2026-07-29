package buildnative

import (
	"context"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestSurfaceHostV2LinuxObjectIsFreestanding(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 object contract")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("clang is unavailable")
	}
	object := filepath.Join(t.TempDir(), "surface-host-v2.o")
	command := exec.Command(clang,
		"-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", "-ffreestanding",
		"-fno-builtin", "-fno-stack-protector", "-fvisibility=hidden", "-c",
		filepath.Join("native", "surface_host_v2_linux_x64.c"), "-o", object,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile freestanding Host v2 object: %v\n%s", err, output)
	}
	file, err := elf.Open(object)
	if err != nil {
		t.Fatalf("open Host v2 object: %v", err)
	}
	defer file.Close()
	symbols, err := file.Symbols()
	if err != nil {
		t.Fatalf("Host v2 symbols: %v", err)
	}
	exports := map[string]bool{}
	for _, symbol := range symbols {
		if symbol.Section == elf.SHN_UNDEF && symbol.Name != "" {
			t.Fatalf("freestanding Host v2 object imports %q", symbol.Name)
		}
		if _, expected := compilerOwnedSurfaceHostV2Signatures[symbol.Name]; expected {
			exports[symbol.Name] = true
		}
	}
	if len(exports) != len(compilerOwnedSurfaceHostV2Signatures) {
		t.Fatalf("Host v2 exports = %#v", exports)
	}
	bundled, err := BuildCompilerOwnedSurfaceHostV2LinuxObject()
	if err != nil {
		t.Fatalf("BuildCompilerOwnedSurfaceHostV2LinuxObject: %v", err)
	}
	if bundled.Target != "linux-x64" || bundled.Module != "__surface_host_v2_linux_rt" {
		t.Fatalf("compiler-owned Host v2 identity = %s/%s", bundled.Target, bundled.Module)
	}
}

func TestSurfaceHostV2LinuxRejectsNonCanonicalWindowSpecBeforeConnecting(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 object contract")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("clang is unavailable")
	}
	dir := t.TempDir()
	harness := filepath.Join(dir, "window-spec.c")
	const source = `
#include <stdint.h>
int32_t __tetra_surface_host_v2_window_create(const int32_t *, int32_t, int32_t *);
int main(void) {
    int32_t handle = 99;
    int32_t extra[10] = {2, 320 * 64, 200 * 64, 64, 0, 0, 1, 0, 'T', 0};
    int32_t invalid_utf8[9] = {2, 320 * 64, 200 * 64, 64, 0, 0, 2, 0, 0x000020c2};
    int32_t negative_word[9] = {2, 320 * 64, 200 * 64, 64, 0, 0, 1, 0, -1};
    int32_t dirty_padding[9] = {2, 320 * 64, 200 * 64, 64, 0, 0, 1, 0, 0x00410054};
    if (__tetra_surface_host_v2_window_create(extra, 10, &handle) != 2 || handle != 99) return 1;
    if (__tetra_surface_host_v2_window_create(invalid_utf8, 9, &handle) != 2 || handle != 99) return 2;
    if (__tetra_surface_host_v2_window_create(negative_word, 9, &handle) != 2 || handle != 99) return 3;
    if (__tetra_surface_host_v2_window_create(dirty_padding, 9, &handle) != 2 || handle != 99) return 4;
    return 0;
}
`
	if err := os.WriteFile(harness, []byte(source), 0o600); err != nil {
		t.Fatalf("write window spec harness: %v", err)
	}
	executable := filepath.Join(dir, "surface-host-v2-window-spec")
	compile := exec.Command(clang, "-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", "-fno-builtin", "-fno-stack-protector", filepath.Join("native", "surface_host_v2_linux_x64.c"), harness, "-o", executable)
	if output, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile window spec harness: %v\n%s", err, output)
	}
	if output, err := exec.Command(executable).CombinedOutput(); err != nil {
		t.Fatalf("non-canonical window spec was accepted: %v\n%s", err, output)
	}
}

func TestSurfaceHostV2LinuxRealWaylandWindowLifecycle(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
		t.Skip("real Wayland compositor is unavailable")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("clang is unavailable")
	}
	dir := t.TempDir()
	harness := filepath.Join(dir, "lifecycle.c")
	const source = `
#include <stdint.h>
int32_t __tetra_surface_host_v2_abi_version(void);
int32_t __tetra_surface_host_v2_window_create(const int32_t *, int32_t, int32_t *);
int32_t __tetra_surface_host_v2_window_destroy(int32_t);
int32_t __tetra_surface_host_v2_acquire_frame(int32_t, int32_t, int32_t *, int32_t);
uintptr_t __tetra_surface_host_v2_frame_mapping(int32_t, int32_t);
int32_t __tetra_surface_host_v2_cancel_frame(int32_t, int32_t);
int32_t __tetra_surface_host_v2_present_damage(int32_t, const uint8_t *, int32_t);
int32_t __tetra_surface_host_v2_wait_events(int32_t *, int32_t, int32_t *, int32_t);
int32_t __tetra_surface_host_v2_resource_upload(int32_t, const int32_t *, int32_t, const uint8_t *, int32_t, int32_t *);
int32_t __tetra_surface_host_v2_resource_release(int32_t, int32_t);
int32_t __tetra_surface_host_v2_metrics(int32_t, int32_t, int32_t *, int32_t);
static void put(uint8_t *bytes, int word, uint32_t value) {
    bytes[word * 4] = (uint8_t)value; bytes[word * 4 + 1] = (uint8_t)(value >> 8);
    bytes[word * 4 + 2] = (uint8_t)(value >> 16); bytes[word * 4 + 3] = (uint8_t)(value >> 24);
}
int main(void) {
    int32_t spec[10] = {2, 320 * 64, 200 * 64, 64, 0, 0, 5, 0, 0, 0};
    int32_t handle = 0, second_handle = 0, lease[6] = {0}, events[256] = {0}, required = 0, wait_status = 0;
    int32_t metadata[10] = {1, 4, 0, 0, 0, 0, 0, 0, 0, 0}, resource = 0, metrics[12] = {0};
    uint8_t resource_bytes[4] = {1, 2, 3, 4}, packet[416] = {0}, *pixels;
    uint64_t pointer; int index;
    spec[8] = 'T' | ('e' << 8) | ('t' << 16); spec[9] = 'r' | ('a' << 8);
    if (__tetra_surface_host_v2_abi_version() != 2) return 10;
    if (__tetra_surface_host_v2_window_create(spec, 10, &handle) != 0 || handle <= 0) return 11;
    if (__tetra_surface_host_v2_window_create(spec, 10, &second_handle) != 0 || second_handle <= 0 || second_handle == handle) return 20;
    put(packet, 0, 843600724u); put(packet, 1, 2); put(packet, 2, 256); put(packet, 3, 416);
    put(packet, 5, (uint32_t)handle); put(packet, 6, 80); put(packet, 7, 320 * 64);
    put(packet, 8, 200 * 64); put(packet, 9, 64); put(packet, 10, 80); put(packet, 11, 5);
    put(packet, 13, 256); put(packet, 14, 76); put(packet, 15, 336); put(packet, 16, 0);
    put(packet, 17, 336); put(packet, 18, 32); put(packet, 19, 368); put(packet, 20, 48); put(packet, 21, 416); put(packet, 22, 0);
    put(packet + 256, 0, 843859028u); put(packet + 256, 1, 2); put(packet + 256, 2, 80);
    put(packet + 256, 3, 11); put(packet + 256, 4, 2); put(packet + 280, 0, 1145850956u);
    put(packet + 280, 1, 80); put(packet + 280, 2, 11); put(packet + 280, 7, 65536); put(packet + 280, 8, 65536);
    put(packet + 324, 0, 1145850956u); put(packet + 336, 0, 843924564u); put(packet + 336, 1, 2);
    put(packet + 336, 2, 80); put(packet + 336, 3, 1); put(packet + 336, 4, 64);
    put(packet + 368, 0, 844383565u); put(packet + 368, 1, 2); put(packet + 368, 2, 80);
    put(packet + 368, 3, 1); put(packet + 368, 4, 7000); put(packet + 368, 5, 3000);
    if (__tetra_surface_host_v2_acquire_frame(handle, 320 * 200 * 4, lease, 6) != 0 || lease[1] != 0 || lease[5] != 1280) return 12;
    pointer = __tetra_surface_host_v2_frame_mapping(handle, lease[0]);
    if (pointer == 0 || pointer != ((uint32_t)lease[2] | ((uint64_t)(uint32_t)lease[3] << 32)) || __tetra_surface_host_v2_frame_mapping(handle, lease[0] + 1) != 0) return 24;
    if (__tetra_surface_host_v2_cancel_frame(handle, lease[0] + 1) != 6 || __tetra_surface_host_v2_cancel_frame(handle, lease[0]) != 0 || __tetra_surface_host_v2_cancel_frame(handle, lease[0]) != 6) return 22;
    if (__tetra_surface_host_v2_frame_mapping(handle, lease[0]) != 0) return 25;
    if (__tetra_surface_host_v2_acquire_frame(handle, 320 * 200 * 4, lease, 6) != 0 || lease[1] != 0 || lease[5] != 1280) return 23;
    pointer = (uint32_t)lease[2] | ((uint64_t)(uint32_t)lease[3] << 32); pixels = (uint8_t *)(uintptr_t)pointer;
    if (!pixels) return 13;
    for (index = 0; index < 320 * 200; index++) { pixels[index * 4] = 48; pixels[index * 4 + 1] = 32; pixels[index * 4 + 2] = 180; pixels[index * 4 + 3] = 255; }
    put(packet + 368, 11, 1);
    if (__tetra_surface_host_v2_present_damage(handle, packet, 416) != 2) return 14;
    put(packet + 368, 11, 0);
    if (__tetra_surface_host_v2_present_damage(handle, packet, 416) != 0) return 15;
    wait_status = __tetra_surface_host_v2_wait_events(events, 256, &required, 1000);
    if (wait_status != 0) return 30 + wait_status;
    if (events[0] != 844125765) return 40;
    if (__tetra_surface_host_v2_resource_upload(handle, metadata, 10, resource_bytes, 4, &resource) != 0) return 16;
    if (__tetra_surface_host_v2_resource_release(handle, resource) != 0 || __tetra_surface_host_v2_resource_release(handle, resource) != 6) return 17;
    if (__tetra_surface_host_v2_metrics(handle, 0, metrics, 12) != 0 || metrics[1] <= 0 || metrics[2] <= 0 || metrics[3] <= 0 || metrics[4] <= 0 || metrics[5] <= 0 || metrics[6] != metrics[4] * 4 || metrics[7] != 1 || metrics[10] != 2) return 18;
    if (__tetra_surface_host_v2_window_destroy(handle) != 0 || __tetra_surface_host_v2_window_destroy(handle) != 6) return 19;
    if (__tetra_surface_host_v2_window_destroy(second_handle) != 0 || __tetra_surface_host_v2_window_destroy(second_handle) != 6) return 21;
    return 0;
}
`
	if err := os.WriteFile(harness, []byte(source), 0o600); err != nil {
		t.Fatalf("write lifecycle harness: %v", err)
	}
	executable := filepath.Join(dir, "surface-host-v2-lifecycle")
	compile := exec.Command(clang, "-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", "-fno-builtin", "-fno-stack-protector", filepath.Join("native", "surface_host_v2_linux_x64.c"), harness, "-o", executable)
	if output, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile real Wayland lifecycle harness: %v\n%s", err, output)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	run := exec.CommandContext(ctx, executable)
	run.Env = os.Environ()
	if output, err := run.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			t.Fatalf("real Wayland lifecycle timed out: %v", ctx.Err())
		}
		t.Fatalf("real Wayland lifecycle failed: %v\n%s", err, output)
	}
}

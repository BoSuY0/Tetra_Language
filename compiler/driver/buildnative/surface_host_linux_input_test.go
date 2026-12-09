package buildnative

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

const surfaceHostTestRoot = "../../../packages/tetra-surface"
const surfaceHostTestSource = surfaceHostTestRoot + "/native/surface_host_v2_linux_x64.c"

func compileAndRunSurfaceHostHarness(t *testing.T, name, source string) {
	t.Helper()
	compileAndRunSurfaceHostHarnessWithRunner(t, name, source, nil, nil)
}

func compileAndRunSurfaceHostHarnessWithRunner(
	t *testing.T, name, source string, prefix, env []string,
) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 Wayland wire contract")
	}
	clang, err := exec.LookPath("clang")
	if err != nil {
		t.Skip("clang is unavailable")
	}
	dir := t.TempDir()
	harness := filepath.Join(dir, name+".c")
	if err := os.WriteFile(harness, []byte(source), 0o600); err != nil {
		t.Fatalf("write Linux %s harness: %v", name, err)
	}
	executable := filepath.Join(dir, name)
	compile := exec.Command(clang,
		"-std=c11", "-O2", "-Wall", "-Wextra", "-Werror", "-fno-builtin", "-fno-stack-protector",
		"-I"+surfaceHostTestRoot, harness, "-o", executable,
	)
	if output, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("compile Linux %s harness: %v\n%s", name, err, output)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	command := append(append([]string(nil), prefix...), executable)
	run := exec.CommandContext(ctx, command[0], command[1:]...)
	run.Dir = dir
	run.Env = env
	run.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	run.Cancel = func() error {
		return syscall.Kill(-run.Process.Pid, syscall.SIGKILL)
	}
	run.WaitDelay = 2 * time.Second
	if output, err := run.CombinedOutput(); err != nil {
		t.Fatalf("Linux %s harness failed: %v\n%s", name, err, output)
	}
}

func TestSurfaceHostV2LinuxReportsBusyOnlyWhenPersistentBuffersAreInFlight(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "frame-busy-status", `
#include <stdint.h>
#include "native/surface_host_v2_linux_x64.c"
int main(void) {
    int32_t lease[6] = {0};
    host_windows[0].active = 1;
    host_windows[0].epoch = 2;
    host_windows[0].acquired_frame = -1;
    host_windows[0].frames[0].busy = 1;
    host_windows[0].frames[1].busy = 1;
    if (__tetra_surface_host_v2_acquire_frame(129, 0, lease, 6) != TETRA_BUSY) return 1;
    host_windows[0].disconnected = 1;
    if (__tetra_surface_host_v2_acquire_frame(129, 0, lease, 6) != TETRA_STATE) return 2;
    host_windows[0].active = 0;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxPointerAndLosslessEventBackpressure(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "pointer-events", `
#include <stdint.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#undef PROT_READ
#undef PROT_WRITE
#undef MAP_SHARED
#undef MAP_PRIVATE
#undef MAP_ANONYMOUS
#include "native/surface_host_v2_linux_x64.c"

static void send_word(int fd, uint32_t value) {
    uint8_t bytes[4];
    host_put_u32(bytes, value);
    if (write(fd, bytes, 4) != 4) _exit(90);
}

static void send_message(int fd, uint32_t object, uint16_t opcode, const uint32_t *words, uint32_t count) {
    send_word(fd, object);
    send_word(fd, ((8 + count * 4) << 16) | opcode);
    for (uint32_t index = 0; index < count; index++) send_word(fd, words[index]);
}

int main(void) {
    int sockets[2];
    host_window window = {0};
    host_event event = {0};
    uint32_t motion[3] = {123, 10 * 256, 20 * 256};
    uint32_t down[4] = {41, 124, 272, 1};
    uint32_t up[4] = {42, 125, 272, 0};
    uint32_t configure[3] = {640, 480, 0};
    int32_t short_packet[8] = {0};
    int32_t packet[64] = {0};
    int32_t lease[6] = {0};
    int32_t required = 0;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    window.fd = sockets[1];
    window.epoch = 3;
    window.pointer = 42;
    window.toplevel = 45;
    window.scale_26_6 = 64;
    send_message(sockets[0], 42, 2, motion, 3);
    if (host_handle_message(&window, 1, &event) != 1) return 2;
    if (event.kind != 4 || event.window != 194 || event.x != 10 * 64 || event.y != 20 * 64 || event.timestamp != 123) return 3;
    send_message(sockets[0], 42, 3, down, 4);
    if (host_handle_message(&window, 1, &event) != 1) return 4;
    if (event.kind != 2 || event.code != 1 || event.x != 10 * 64 || event.y != 20 * 64 || event.timestamp != 124) return 5;
    send_message(sockets[0], 42, 3, up, 4);
    if (host_handle_message(&window, 1, &event) != 1) return 6;
    if (event.kind != 3 || event.code != 1 || event.x != 10 * 64 || event.y != 20 * 64 || event.timestamp != 125) return 7;
    send_message(sockets[0], 45, 0, configure, 3);
    if (host_handle_message(&window, 1, &event) != 1) return 17;
    if (event.kind != 13 || event.x != 640 * 64 || event.y != 480 * 64) return 18;
    if (window.logical_width_26_6 != 640 * 64 || window.logical_height_26_6 != 480 * 64 || window.physical_width != 640 || window.physical_height != 480) return 19;
    close(sockets[0]);
    close(sockets[1]);

    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 8;
    host_windows[0].fd = sockets[1];
    host_windows[0].active = 1;
    host_windows[0].epoch = 1;
    host_windows[0].pointer = 42;
    send_message(sockets[0], 42, 2, motion, 3);
    send_message(sockets[0], 42, 3, down, 4);
    if (__tetra_surface_host_v2_wait_events(short_packet, 8, &required, 0) != TETRA_CAPACITY || required != 32) return 9;
    if (__tetra_surface_host_v2_wait_events(packet, 64, &required, 0) != TETRA_OK || required != 32) return 10;
    if (packet[0] != 844125765 || packet[3] != 2 || packet[8] != 4 || packet[20] != 2 || packet[22] != 1) return 11;
    host_windows[0].active = 0;
    close(sockets[0]);
    close(sockets[1]);

    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 12;
    host_windows[0].fd = sockets[1];
    host_windows[0].active = 1;
    host_windows[0].epoch = 2;
    close(sockets[0]);
    if (__tetra_surface_host_v2_wait_events(packet, 64, &required, 0) != TETRA_OK || required != 20) return 13;
    if (packet[3] != 1 || packet[8] != 18 || packet[9] != 129) return 14;
    if (__tetra_surface_host_v2_acquire_frame(129, 0, lease, 6) != TETRA_STATE) return 15;
    if (__tetra_surface_host_v2_window_destroy(129) != TETRA_OK) return 16;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxKeyboardAndUkrainianCompositionPacket(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "keyboard-ime", `
#include <stdint.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#include "native/surface_host_v2_linux_x64.c"

static void send_word(int fd, uint32_t value) {
    uint8_t bytes[4];
    host_put_u32(bytes, value);
    if (write(fd, bytes, 4) != 4) _exit(90);
}

static void send_message(int fd, uint32_t object, uint16_t opcode, const uint32_t *words, uint32_t count) {
    send_word(fd, object);
    send_word(fd, ((8 + count * 4) << 16) | opcode);
    for (uint32_t index = 0; index < count; index++) send_word(fd, words[index]);
}

int main(void) {
    int sockets[2];
    host_window window = {0};
    host_event events[2] = {0};
    uint32_t key[4] = {71, 900, 30, 1};
    uint32_t commit[2] = {3, 0x000097d1};
    uint32_t resize[3] = {640, 480, 0};
    int32_t packet[40] = {0};
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    window.fd = sockets[1];
    window.epoch = 4;
    window.scale_26_6 = 64;
    window.keyboard = 43;
    window.text_input = 44;
    send_message(sockets[0], 43, 3, key, 4);
    if (host_handle_message(&window, 2, &events[0]) != 1) return 2;
    if (events[0].kind != 6 || events[0].window != 259 || events[0].code != 30 || events[0].timestamp != 900) return 3;
    if (host_canonical_key_code(15) != 9 || host_canonical_key_code(28) != 13 || host_canonical_key_code(30) != 30) return 13;
    send_message(sockets[0], 44, 3, commit, 2);
    if (host_handle_message(&window, 2, &events[1]) != 1) return 4;
    if (events[1].kind != 11 || events[1].window != 259 || events[1].text_len != 2) return 5;
    if (events[1].text[0] != 0xd1 || events[1].text[1] != 0x97) return 6;
    if (host_event_packet_required_words(2, events) != 33) return 7;
    host_write_event_packet(packet, 2, events);
    if (packet[3] != 2 || packet[4] != 2 || packet[20] != 11) return 8;
    if (packet[29] != 0 || packet[30] != 2 || (packet[32] & 0xffff) != 0x97d1) return 9;
    window.toplevel = 45;
    send_message(sockets[0], 45, 0, resize, 3);
    if (host_handle_message(&window, 2, &events[0]) != 1) return 10;
    if (events[0].kind != 13) return 11;
    if (events[0].x != 640 * 64) return 12;
    if (events[0].y != 480 * 64) return 13;
    close(sockets[0]);
    close(sockets[1]);
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxFrameReplacementDestroysOldWaylandBuffer(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "frame-replacement", `
#include <stdint.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#undef PROT_READ
#undef PROT_WRITE
#undef MAP_SHARED
#undef MAP_PRIVATE
#undef MAP_ANONYMOUS
#include "native/surface_host_v2_linux_x64.c"

int main(void) {
    int sockets[2];
    host_window window = {0};
    host_frame frame = {0};
    uint8_t message[8] = {0};
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    window.fd = sockets[1];
    frame.buffer_id = 55;
    frame.lease_epoch = 7;
    host_release_frame(&window, &frame);
    if (read(sockets[0], message, 8) != 8) return 2;
    if (host_u32(message) != 55 || host_u32(message + 4) != (8u << 16)) return 3;
    if (frame.buffer_id != 0 || frame.mapping != 0 || frame.capacity != 0 || frame.lease_epoch != 8) return 4;
    close(sockets[0]);
    close(sockets[1]);
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxBlockingWaitSurvivesSignalInterruption(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "wait-eintr", `
#define _POSIX_C_SOURCE 200809L
#include <signal.h>
#include <stdint.h>
#include <sys/socket.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#undef PROT_READ
#undef PROT_WRITE
#undef MAP_SHARED
#undef MAP_PRIVATE
#undef MAP_ANONYMOUS
#include "native/surface_host_v2_linux_x64.c"

static void ignore_signal(int signal_number) { (void)signal_number; }
static void delay_ms(long milliseconds) {
    struct timespec delay = {milliseconds / 1000, (milliseconds % 1000) * 1000000L};
    nanosleep(&delay, 0);
}

int main(void) {
    int sockets[2], status = 0;
    int32_t words[32] = {0}, required = 0, wait_status;
    pid_t child;
    struct sigaction action = {0};
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    action.sa_handler = ignore_signal;
    sigemptyset(&action.sa_mask);
    if (sigaction(SIGUSR1, &action, 0) != 0) return 2;
    host_windows[0].active = 1;
    host_windows[0].epoch = 1;
    host_windows[0].fd = sockets[1];
    child = fork();
    if (child < 0) return 3;
    if (child == 0) {
        close(sockets[1]);
        delay_ms(20);
        kill(getppid(), SIGUSR1);
        delay_ms(20);
        close(sockets[0]);
        _exit(0);
    }
    close(sockets[0]);
    wait_status = __tetra_surface_host_v2_wait_events(words, 32, &required, -1);
    if (waitpid(child, &status, 0) != child || !WIFEXITED(status) || WEXITSTATUS(status) != 0) return 4;
    close(sockets[1]);
    if (wait_status != TETRA_OK) return 5;
    if (required != 20 || words[0] != 844125765 || words[3] != 1 || words[8] != 18) return 6;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxFiniteWaitKeepsOriginalDeadlineAcrossEINTR(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "wait-eintr-deadline", `
#define _POSIX_C_SOURCE 200809L
#include <signal.h>
#include <stdint.h>
#include <sys/socket.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#undef PROT_READ
#undef PROT_WRITE
#undef MAP_SHARED
#undef MAP_PRIVATE
#undef MAP_ANONYMOUS
#include "native/surface_host_v2_linux_x64.c"

static void ignore_signal(int signal_number) { (void)signal_number; }
static void delay_ms(long milliseconds) {
    struct timespec delay = {milliseconds / 1000, (milliseconds % 1000) * 1000000L};
    nanosleep(&delay, 0);
}
static long monotonic_ms(void) {
    struct timespec value;
    if (clock_gettime(CLOCK_MONOTONIC, &value) != 0) return -1;
    return value.tv_sec * 1000L + value.tv_nsec / 1000000L;
}

int main(void) {
    int sockets[2], status = 0;
    int32_t words[32] = {0}, required = 0, wait_status;
    long started, elapsed;
    pid_t child;
    struct sigaction action = {0};
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    action.sa_handler = ignore_signal;
    sigemptyset(&action.sa_mask);
    if (sigaction(SIGUSR1, &action, 0) != 0) return 2;
    host_windows[0].active = 1;
    host_windows[0].epoch = 1;
    host_windows[0].fd = sockets[1];
    child = fork();
    if (child < 0) return 3;
    if (child == 0) {
        close(sockets[1]);
        delay_ms(100);
        kill(getppid(), SIGUSR1);
        delay_ms(400);
        close(sockets[0]);
        _exit(0);
    }
    close(sockets[0]);
    started = monotonic_ms();
    wait_status = __tetra_surface_host_v2_wait_events(words, 32, &required, 200);
    elapsed = monotonic_ms() - started;
    if (waitpid(child, &status, 0) != child || !WIFEXITED(status) || WEXITSTATUS(status) != 0) return 4;
    close(sockets[1]);
    if (wait_status != TETRA_OK || required != 8 || words[3] != 0) return 5;
    if (elapsed < 150 || elapsed > 260) return 6;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxRejectsReservedAndMalformedDisplayPacketWords(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "packet-validation", `
#include <stdint.h>
#include "native/surface_host_v2_linux_x64.c"

static void put(uint8_t *bytes, int word, uint32_t value) { host_put_u32(bytes + word * 4, value); }

static void build_packet(uint8_t *packet, int32_t handle) {
    put(packet, 0, 843600724u); put(packet, 1, 2); put(packet, 2, 256); put(packet, 3, 416);
    put(packet, 5, (uint32_t)handle); put(packet, 6, 80); put(packet, 7, 320 * 64);
    put(packet, 8, 200 * 64); put(packet, 9, 64); put(packet, 10, 80); put(packet, 11, 5);
    put(packet, 13, 256); put(packet, 14, 76); put(packet, 15, 336); put(packet, 16, 0);
    put(packet, 17, 336); put(packet, 18, 32); put(packet, 19, 368); put(packet, 20, 48);
    put(packet, 21, 416); put(packet, 22, 0);
    put(packet + 256, 0, 843859028u); put(packet + 256, 1, 2); put(packet + 256, 2, 80);
    put(packet + 256, 3, 11); put(packet + 256, 4, 2); put(packet + 280, 0, 1145850956u);
    put(packet + 280, 1, 80); put(packet + 280, 2, 11); put(packet + 280, 7, 65536);
    put(packet + 280, 8, 65536); put(packet + 324, 0, 1145850956u);
    put(packet + 336, 0, 843924564u); put(packet + 336, 1, 2); put(packet + 336, 2, 80);
    put(packet + 336, 3, 1); put(packet + 336, 4, 64);
    put(packet + 368, 0, 844383565u); put(packet + 368, 1, 2); put(packet + 368, 2, 80);
    put(packet + 368, 3, 5); put(packet + 368, 4, 4000); put(packet + 368, 5, 3000);
    put(packet + 368, 8, 1234); put(packet + 368, 9, 77); put(packet + 368, 10, 2);
}

int main(void) {
    host_window window = {0};
    uint8_t packet[416] = {0};
    const uint8_t *damage = 0;
    int32_t count = 0, tile = 0, handle = 65;
    host_runtime_metrics runtime_metrics = {0};
    window.logical_width_26_6 = 320 * 64;
    window.logical_height_26_6 = 200 * 64;
    window.scale_26_6 = 64;
    build_packet(packet, handle);
    if (host_validate_frame_packet_metrics(&window, handle, packet, 416, &damage, &count, &tile, &runtime_metrics) != TETRA_OK ||
        !runtime_metrics.valid || runtime_metrics.generation != 80 || runtime_metrics.flags != 5 ||
        runtime_metrics.frame_build_micros != 4000 || runtime_metrics.raster_micros != 3000 ||
        runtime_metrics.input_timestamp_ms != 1234 || runtime_metrics.input_serial != 77 || runtime_metrics.worker_wakeups != 2) return 1;
    put(packet, 48, 1);
    if (host_validate_frame_packet_metrics(&window, handle, packet, 416, &damage, &count, &tile, &runtime_metrics) != TETRA_INVALID) return 2;
    put(packet, 48, 0); put(packet + 256, 5, 1);
    if (host_validate_frame_packet_metrics(&window, handle, packet, 416, &damage, &count, &tile, &runtime_metrics) != TETRA_INVALID) return 3;
    put(packet + 256, 5, 0); put(packet + 324, 0, 0);
    if (host_validate_frame_packet_metrics(&window, handle, packet, 416, &damage, &count, &tile, &runtime_metrics) != TETRA_INVALID) return 4;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxConsumesBoundedXKBKeymapFD(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "xkb-keymap-fd", `
#define _GNU_SOURCE
#include <stdint.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#undef PROT_READ
#undef PROT_WRITE
#undef MAP_SHARED
#undef MAP_PRIVATE
#undef MAP_ANONYMOUS
#include "native/surface_host_v2_linux_x64.c"

int main(void) {
    static const char keymap[] = "xkb_keymap {\n};\n";
    int sockets[2], fd;
    host_window window = {0};
    host_event event = {0};
    uint8_t message[16] = {0};
    uint8_t control[CMSG_SPACE(sizeof(int))] = {0};
    struct iovec iov = { .iov_base = message, .iov_len = sizeof(message) };
    struct msghdr header = {0};
    struct cmsghdr *control_header;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    fd = memfd_create("keymap", 0);
    if (fd < 0 || write(fd, keymap, sizeof(keymap)) != sizeof(keymap)) return 2;
    host_put_u32(message, 43); host_put_u32(message + 4, (16u << 16));
    host_put_u32(message + 8, 1); host_put_u32(message + 12, sizeof(keymap));
    header.msg_iov = &iov; header.msg_iovlen = 1;
    header.msg_control = control; header.msg_controllen = sizeof(control);
    control_header = CMSG_FIRSTHDR(&header);
    control_header->cmsg_level = SOL_SOCKET; control_header->cmsg_type = SCM_RIGHTS;
    control_header->cmsg_len = CMSG_LEN(sizeof(int));
    *((int *)CMSG_DATA(control_header)) = fd;
    if (sendmsg(sockets[0], &header, 0) != sizeof(message)) return 3;
    window.fd = sockets[1]; window.epoch = 1; window.keyboard = 43;
    if (host_handle_message(&window, 0, &event) != 0) return 4;
    if (window.keymap_bytes != sizeof(keymap) || window.keymap_hash == 0) return 5;
    close(fd); close(sockets[0]); close(sockets[1]);
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxMapsPrintableKeysFromUkrainianXKBLayout(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "xkb-ukrainian-symbols", `
#include <stdint.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#include "native/surface_host_v2_linux_x64.c"

static void send_word(int fd, uint32_t value) {
    uint8_t bytes[4];
    host_put_u32(bytes, value);
    if (write(fd, bytes, 4) != 4) _exit(90);
}

static void send_message(int fd, uint32_t object, uint16_t opcode, const uint32_t *words, uint32_t count) {
    send_word(fd, object);
    send_word(fd, ((8 + count * 4) << 16) | opcode);
    for (uint32_t index = 0; index < count; index++) send_word(fd, words[index]);
}

int main(void) {
    static const uint8_t keymap[] =
        "xkb_keymap {\n"
        "xkb_symbols \"ua\" {\n"
        "key <AE03> { [ 3, numerosign ] };\n"
        "key <AD01> { [ Cyrillic_shorti, Cyrillic_SHORTI, Cyrillic_je, Cyrillic_JE ] };\n"
        "key <AD02> { symbols[Group1]= [ w, W ], symbols[Group2]= [ Cyrillic_tse, Cyrillic_TSE ] };\n"
        "key <AC01> { [ Cyrillic_ef, Cyrillic_EF ] };\n"
        "key <AC02> { [ Ukrainian_i, Ukrainian_I ] };\n"
        "key <AD12> { [ Ukrainian_yi, Ukrainian_YI ] };\n"
        "key <BKSL> { [ Ukrainian_ghe_with_upturn, Ukrainian_GHE_WITH_UPTURN ] };\n"
        "key <TLDE> { [ apostrophe, U02BC ] };\n"
        "};\n};\n";
    host_window window = {0};
    host_event event = {0};
    uint32_t modifiers[5] = {1, 1, 0, 0, 0};
    uint32_t key[4] = {2, 100, 16, 1};
    int sockets[2];
    if (host_parse_xkb_symbols(&window, keymap, sizeof(keymap)) != TETRA_OK || !window.keymap_ready) return 1;
    if (host_layout_key_code(&window, 16) != 0x0439 || host_layout_key_code(&window, 30) != 0x0444 ||
        host_layout_key_code(&window, 31) != 0x0456 || host_layout_key_code(&window, 27) != 0x0457 ||
        host_layout_key_code(&window, 43) != 0x0491 || host_layout_key_code(&window, 41) != 0x27) return 2;
    window.raw_modifiers = 1;
    if (host_layout_key_code(&window, 16) != 0x0419 || host_layout_key_code(&window, 31) != 0x0406 ||
        host_layout_key_code(&window, 27) != 0x0407 || host_layout_key_code(&window, 43) != 0x0490 ||
        host_layout_key_code(&window, 41) != 0x02bc || host_layout_key_code(&window, 4) != 0x2116) return 3;
    window.raw_modifiers = 2;
    if (host_layout_key_code(&window, 30) != 0x0424) return 4;
    window.raw_modifiers = 0;
    if (host_layout_key_code(&window, 15) != 9 || host_layout_key_code(&window, 102) != 36) return 5;
    if (host_layout_key_code(&window, 17) != 'w') return 10;
    window.raw_group = 1;
    if (host_layout_key_code(&window, 17) != 0x0446) return 11;
    window.raw_modifiers = 1;
    if (host_layout_key_code(&window, 17) != 0x0426) return 12;
    window.raw_group = 0; window.raw_modifiers = 0;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 6;
    window.fd = sockets[1]; window.keyboard = 43; window.epoch = 2;
    send_message(sockets[0], 43, 4, modifiers, 5);
    if (host_handle_message(&window, 0, &event) != 0 || window.modifiers != 1) return 7;
    send_message(sockets[0], 43, 3, key, 4);
    if (host_handle_message(&window, 0, &event) != 1 || event.kind != 6 || event.code != 0x0419 || event.modifiers != 1) return 8;
    modifiers[0] = 3; modifiers[1] = 4;
    send_message(sockets[0], 43, 4, modifiers, 5);
    if (host_handle_message(&window, 0, &event) != 0 || window.modifiers != 2) return 9;
    close(sockets[0]); close(sockets[1]);
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxMapsPrintableKeysFromVirtualXKBLayout(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "xkb-virtual-symbols", `
#include <stdint.h>
#include "native/surface_host_v2_linux_x64.c"

int main(void) {
    static const uint8_t keymap[] =
        "xkb_keymap {\n"
        "xkb_keycodes \"virtual\" { minimum = 8; maximum = 10; <K1> = 9; <K2> = 10; };\n"
        "xkb_symbols \"virtual\" { key <K1> {[ 0x74 ]}; key <K2> {[ 0x1000457 ]}; };\n"
        "};\n";
    host_window window = {0};
    if (host_parse_xkb_symbols(&window, keymap, sizeof(keymap)) != TETRA_OK || !window.keymap_ready) return 1;
    window.raw_modifiers = 1u | 4u;
    if (host_layout_key_code(&window, 1) != 't') return 2;
    window.raw_modifiers = 0;
    if (host_layout_key_code(&window, 2) != 0x0457) return 3;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxClipboardOwnsUTF8AndServesDataSourceFD(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "clipboard-source", `
#define _GNU_SOURCE
#include <stdint.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#include "native/surface_host_v2_linux_x64.c"

int main(void) {
    int sockets[2], transfer[2];
    uint8_t text[2] = {0xd1, 0x97}, short_out[1] = {0}, out[2] = {0}, wire[68] = {0}, request[40] = {0};
    uint8_t control[CMSG_SPACE(sizeof(int))] = {0};
    struct iovec iov = { .iov_base = request, .iov_len = sizeof(request) };
    struct msghdr header = {0};
    struct cmsghdr *control_header;
    host_event event = {0};
    int32_t required = 0;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0 || pipe(transfer) != 0) return 1;
    host_windows[0].active = 1; host_windows[0].epoch = 1; host_windows[0].fd = sockets[1];
    host_windows[0].next_id = 20; host_windows[0].data_device_manager = 10; host_windows[0].data_device = 11;
    host_windows[0].input_serial = 55;
    if (__tetra_surface_host_v2_clipboard(65, 1, text, 2, &required) != TETRA_OK || required != 2) return 2;
    if (host_windows[0].data_source != 20 || read(sockets[0], wire, sizeof(wire)) != sizeof(wire)) return 3;
    if (host_u32(wire) != 10 || (host_u32(wire + 4) & 0xffff) != 0 || host_u32(wire + 8) != 20) return 4;
    if (host_u32(wire + 12) != 20 || (host_u32(wire + 16) & 0xffff) != 0) return 5;
    if (host_u32(wire + 52) != 11 || (host_u32(wire + 56) & 0xffff) != 1 || host_u32(wire + 60) != 20 || host_u32(wire + 64) != 55) return 6;
    if (__tetra_surface_host_v2_clipboard(65, 2, short_out, 1, &required) != TETRA_CAPACITY || required != 2) return 7;
    if (__tetra_surface_host_v2_clipboard(65, 2, out, 2, &required) != TETRA_OK || out[0] != 0xd1 || out[1] != 0x97) return 8;

    host_put_u32(request, 20); host_put_u32(request + 4, (40u << 16) | 1u);
    host_put_u32(request + 8, 25); for (int index = 0; index < 24; index++) request[12 + index] = "text/plain;charset=utf-8"[index];
    header.msg_iov = &iov; header.msg_iovlen = 1; header.msg_control = control; header.msg_controllen = sizeof(control);
    control_header = CMSG_FIRSTHDR(&header); control_header->cmsg_level = SOL_SOCKET; control_header->cmsg_type = SCM_RIGHTS;
    control_header->cmsg_len = CMSG_LEN(sizeof(int)); *((int *)CMSG_DATA(control_header)) = transfer[1];
    if (sendmsg(sockets[0], &header, 0) != sizeof(request)) return 9;
    if (host_handle_message(&host_windows[0], 0, &event) != 0) return 10;
    if (read(transfer[0], out, 2) != 2 || out[0] != 0xd1 || out[1] != 0x97) return 11;
    host_clear_clipboard(&host_windows[0]); host_windows[0].active = 0;
    close(transfer[0]); close(transfer[1]); close(sockets[0]); close(sockets[1]);
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxCursorShapeProtocol(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "cursor-shape", `
#include <stdint.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#include "native/surface_host_v2_linux_x64.c"

int main(void) {
    int sockets[2];
    uint8_t message[16] = {0};
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    host_windows[0].fd = sockets[1];
    host_windows[0].active = 1;
    host_windows[0].epoch = 1;
    host_windows[0].cursor_shape_device = 55;
    host_windows[0].pointer_serial = 99;
    if (__tetra_surface_host_v2_set_cursor(65, 2) != TETRA_OK) return 2;
    if (read(sockets[0], message, 16) != 16) return 3;
    if (host_u32(message) != 55 || host_u32(message + 4) != ((16u << 16) | 1u)) return 4;
    if (host_u32(message + 8) != 99 || host_u32(message + 12) != 9) return 5;
    if (__tetra_surface_host_v2_set_cursor(65, 8) != TETRA_INVALID) return 6;
    host_windows[0].pointer_serial = 0;
    if (__tetra_surface_host_v2_set_cursor(65, 0) != TETRA_STATE) return 7;
    close(sockets[0]);
    close(sockets[1]);
    return 0;
}
`)
}

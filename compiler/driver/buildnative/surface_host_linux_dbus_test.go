package buildnative

import (
	"os"
	"strings"
	"testing"
)

func compileAndRunSurfaceATSPIHarness(t *testing.T, name, source string) {
	t.Helper()
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("session D-Bus is unavailable")
	}
	// Use real D-Bus and AT-SPI services without connecting to the user's bus.
	// Their Unix sockets need a short path, independent of the Go cache paths.
	runtimeDir, err := os.MkdirTemp("/tmp", "tetra-atspi-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	var env []string
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		switch key {
		case "DBUS_SESSION_BUS_ADDRESS", "AT_SPI_BUS_ADDRESS", "DISPLAY", "WAYLAND_DISPLAY":
			continue
		}
		env = append(env, item)
	}
	env = append(env, "XDG_RUNTIME_DIR="+runtimeDir,
		"ATSPI_DBUS_IMPLEMENTATION=dbus-daemon", "GIO_USE_VFS=local")
	compileAndRunSurfaceHostHarnessWithRunner(t, name, source,
		[]string{"dbus-run-session", "--"}, env)
}

func TestSurfaceHostV2LinuxDBusAddressAndExternalAuthAreBounded(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "dbus-auth", `
#include <stdint.h>
#include <sys/socket.h>
#include <sys/wait.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#include "native/surface_host_v2_linux_x64.c"

int main(void) {
    int sockets[2], status = 0;
    char path[108] = {0};
    pid_t child;
    if (host_dbus_unix_path("unix:path=/run/user/1000/at-spi/bus_0,guid=abcd", path, sizeof(path)) != TETRA_OK) return 1;
    if (host_cstr_len(path, sizeof(path)) != 27 || !host_bytes_equal(path, "/run/user/1000/at-spi/bus_0", 27)) return 2;
    if (host_dbus_unix_path("tcp:host=localhost", path, sizeof(path)) != TETRA_INVALID) return 3;
    if (host_dbus_unix_path("unix:path=%2Ftmp%2Fbus", path, sizeof(path)) != TETRA_UNSUPPORTED) return 4;
    if (host_connect_dbus_address("tcp:host=localhost") != -TETRA_INVALID) return 9;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 5;
    child = fork();
    if (child < 0) return 6;
    if (child == 0) {
        uint8_t request[64] = {0}, begin[7] = {0};
        static const uint8_t expected[] = {0,'A','U','T','H',' ','E','X','T','E','R','N','A','L',' ','3','1','3','0','3','0','3','0','\r','\n'};
        static const uint8_t ok[] = {'O','K',' ','0','1','2','3','4','5','6','7','8','9','a','b','c','d','\r','\n'};
        int32_t index;
        close(sockets[0]);
        if (read(sockets[1], request, sizeof(expected)) != (int32_t)sizeof(expected)) _exit(20);
        for (index = 0; index < (int32_t)sizeof(expected); index++) if (request[index] != expected[index]) _exit(21);
        if (write(sockets[1], ok, sizeof(ok)) != (int32_t)sizeof(ok)) _exit(22);
        if (read(sockets[1], begin, sizeof(begin)) != (int32_t)sizeof(begin) || !host_bytes_equal((const char *)begin, "BEGIN\r\n", 7)) _exit(23);
        close(sockets[1]);
        _exit(0);
    }
    close(sockets[1]);
    if (host_dbus_auth_external(sockets[0], 1000) != TETRA_OK) return 7;
    close(sockets[0]);
    if (waitpid(child, &status, 0) != child || !WIFEXITED(status) || WEXITSTATUS(status) != 0) return 8;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxDiscoversAndGreetsRealATSPIBus(t *testing.T) {
	compileAndRunSurfaceATSPIHarness(t, "dbus-atspi-real", `
#include <stdint.h>
#include <stdio.h>
#include "native/surface_host_v2_linux_x64.c"

int main(void) {
    int32_t status = host_try_connect_atspi();
    if (status != TETRA_OK || !host_atspi_embedded) {
        fprintf(stderr, "AT-SPI connect: status=%d fd=%d embedded=%d\n",
            status, host_atspi_fd, host_atspi_embedded);
    }
    if (status == TETRA_UNSUPPORTED) return 77;
    if (status != TETRA_OK || host_atspi_fd < 0 || host_atspi_unique_name[0] != ':' || !host_atspi_embedded || host_atspi_registry_name[0] != ':' || host_atspi_registry_path[0] != '/') return 1;
    host_syscall3(SYS_CLOSE, host_atspi_fd, 0, 0);
    host_atspi_fd = -1;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxServesRealATSPIAccessibleRoot(t *testing.T) {
	compileAndRunSurfaceATSPIHarness(t, "dbus-atspi-root", `
#define _POSIX_C_SOURCE 200809L
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/wait.h>
#include <unistd.h>
#include "native/surface_host_v2_linux_x64.c"

static void put(uint8_t *bytes, int32_t offset, uint32_t value) { host_put_u32(bytes + offset, value); }

int main(void) {
    uint8_t payload[160] = {0};
    const uint8_t name[] = {'T','e','t','r','a',' ','S','t','u','d','i','o'};
    int32_t handle = 65, out[32] = {0}, required = 0, index, status = 0, reaped = 0, action_seen = 0;
    static const char command[] =
        "busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11y/at"
        "spi/accessible/root org.a11y.atspi.Accessible GetRole | grep -q '^u 75$'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/root org.a11y.atspi.Action DoAction i 0 | grep -q '^b true$'";
    pid_t child;
    host_windows[0].active = 1; host_windows[0].disconnected = 1; host_windows[0].epoch = 1; host_windows[0].fd = -1;
    put(payload, 0, HOST_ACCESSIBILITY_MAGIC); put(payload, 4, 2); put(payload, 8, 9); put(payload, 12, 1);
    put(payload, 16, 24); put(payload, 20, 128); put(payload, 24, sizeof(name)); put(payload, 28, 128 + sizeof(name));
    put(payload, 32, 1); put(payload, 36, 1); put(payload, 40, (uint32_t)-1); put(payload, 44, (uint32_t)-1);
    put(payload, 48, 1); put(payload, 60, 0); put(payload, 64, sizeof(name));
    put(payload, 56, 91);
    put(payload, 68, (uint32_t)-1); put(payload, 76, (uint32_t)-1);
    put(payload, 92, 120 * 64); put(payload, 96, 32 * 64);
    put(payload, 100, (uint32_t)-1); put(payload, 104, (uint32_t)-1); put(payload, 108, (uint32_t)-1); put(payload, 112, (uint32_t)-1);
    for (index = 0; index < (int32_t)sizeof(name); index++) payload[128 + index] = name[index];
    if (__tetra_surface_host_v2_accessibility(handle, 9, payload, 128 + sizeof(name)) != TETRA_OK || !host_atspi_embedded) return 1;
    child = fork();
    if (child < 0) return 3;
    if (child == 0) {
        if (setenv("TETRA_ATSPI_ADDRESS", host_atspi_bus_address, 1) != 0 ||
            setenv("TETRA_ATSPI_BUS_NAME", host_atspi_unique_name, 1) != 0) _exit(2);
        execlp("sh", "sh", "-c", command, (char *)0);
        _exit(90);
    }
    for (index = 0; index < 8 && !reaped; index++) {
        if (__tetra_surface_host_v2_wait_events(out, 32, &required, 1000) != TETRA_OK || (required != 8 && required != 20)) return 4;
        if (required == 20) {
            if (out[3] != 1 || out[8] != 19 || out[9] != handle || out[10] != 0 || out[11] != 1 || out[12] != 1) return 6;
            action_seen = 1;
        }
        reaped = waitpid(child, &status, WNOHANG) == child;
    }
    if (!reaped || !action_seen || !WIFEXITED(status) || WEXITSTATUS(status) != 0) return 5;
    host_clear_accessibility(&host_windows[0]);
    host_syscall3(SYS_CLOSE, host_atspi_fd, 0, 0); host_atspi_fd = -1;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxServesCanonicalATSPIChildTopology(t *testing.T) {
	compileAndRunSurfaceATSPIHarness(t, "dbus-atspi-child", `
#define _POSIX_C_SOURCE 200809L
#include <stdint.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/wait.h>
#include <unistd.h>
#include "native/surface_host_v2_linux_x64.c"

static void put(uint8_t *bytes, int32_t offset, uint32_t value) { host_put_u32(bytes + offset, value); }

static void kill_and_reap(pid_t child) {
    int status;
    if (child > 0) {
        kill(child, SIGKILL);
        waitpid(child, &status, 0);
    }
}

int main(void) {
    uint8_t payload[256] = {0};
    const uint8_t root_name[] = {'T','e','t','r','a',' ','S','t','u','d','i','o'};
    const uint8_t child_name[] = {0xd0,0x97,0xd1,0x96,0xd0,0xb1,0xd1,0x80,0xd0,0xb0,0xd1,0x82,0xd0,0xb8};
    int32_t out[32] = {0}, required = 0, index, status = 0, reaped = 0, action_seen = 0, focus_seen = 0;
    long deadline_ms;
    char bus_name_env[96];
    static const char atspi_script[] =
        "import ctypes, os\n"
		"lib = ctypes.CDLL('libatspi.so.0')\n"
		"ptr = ctypes.c_void_p\n"
		"class AtspiApplication(ctypes.Structure):\n"
		"    _fields_ = [('parent', ctypes.c_byte * 24), ('hash', ptr), ('bus_name', ptr), ('bus', ptr)]\n"
		"def api(name, args, result):\n"
		"    fn = getattr(lib, name); fn.argtypes = args; fn.restype = result; return fn\n"
		"init = api('atspi_init', [], ctypes.c_int)\n"
		"get_bus = api('_atspi_bus', [], ptr)\n"
		"new_app = api('_atspi_application_new', [ctypes.c_char_p], ptr)\n"
        "new_accessible = api('_atspi_accessible_new', [ptr, ctypes.c_char_p], ptr)\n"
        "get_name = api('atspi_accessible_get_name', [ptr, ptr], ctypes.c_char_p)\n"
        "get_role = api('atspi_accessible_get_role', [ptr, ptr], ctypes.c_int)\n"
        "get_child_count = api('atspi_accessible_get_child_count', [ptr, ptr], ctypes.c_int)\n"
        "get_child = api('atspi_accessible_get_child_at_index', [ptr, ctypes.c_int, ptr], ptr)\n"
        "get_states = api('atspi_accessible_get_state_set', [ptr], ptr)\n"
        "has_state = api('atspi_state_set_contains', [ptr, ctypes.c_int], ctypes.c_int)\n"
        "get_action = api('atspi_accessible_get_action_iface', [ptr], ptr)\n"
        "get_n_actions = api('atspi_action_get_n_actions', [ptr, ptr], ctypes.c_int)\n"
        "get_action_name = api('atspi_action_get_action_name', [ptr, ctypes.c_int, ptr], ctypes.c_char_p)\n"
        "do_action = api('atspi_action_do_action', [ptr, ctypes.c_int, ptr], ctypes.c_int)\n"
        "get_component = api('atspi_accessible_get_component_iface', [ptr], ptr)\n"
        "grab_focus = api('atspi_component_grab_focus', [ptr, ptr], ctypes.c_int)\n"
		"assert init() == 0\n"
		"app = new_app(os.environ['TETRA_ATSPI_BUS_NAME'].encode())\n"
		"ctypes.cast(app, ctypes.POINTER(AtspiApplication)).contents.bus = get_bus()\n"
		"root = new_accessible(app, b'/org/a11y/atspi/accessible/root')\n"
		"root_name = get_name(root, None)\n"
		"root_role = get_role(root, None)\n"
		"print(f'libatspi exact root: name={root_name!r} role={root_role}', file=__import__('sys').stderr)\n"
		"assert root_name == b'Tetra Studio'\n"
		"assert root_role == 75\n"
        "assert get_child_count(root, None) == 1\n"
        "button = get_child(root, 0, None)\n"
        "assert get_name(button, None) == 'Зібрати'.encode()\n"
        "assert get_role(button, None) == 43\n"
        "assert has_state(get_states(button), 12)\n"
        "action = get_action(button)\n"
        "assert get_n_actions(action, None) == 1\n"
        "assert get_action_name(action, 0, None) == b'activate'\n"
        "assert do_action(action, 0, None)\n"
        "assert grab_focus(get_component(button), None)\n";
    pid_t child;
    host_windows[0].active = 1; host_windows[0].disconnected = 1; host_windows[0].epoch = 1; host_windows[0].fd = -1;
    put(payload, 0, HOST_ACCESSIBILITY_MAGIC); put(payload, 4, 2); put(payload, 8, 11); put(payload, 12, 2);
    put(payload, 16, 24); put(payload, 20, 224); put(payload, 24, sizeof(root_name) + sizeof(child_name)); put(payload, 28, 224 + sizeof(root_name) + sizeof(child_name));
    put(payload, 32, 1); put(payload, 36, 1); put(payload, 40, (uint32_t)-1); put(payload, 44, (uint32_t)-1);
    put(payload, 48, 1); put(payload, 60, 0); put(payload, 64, sizeof(root_name)); put(payload, 68, (uint32_t)-1); put(payload, 76, (uint32_t)-1);
    put(payload, 92, 640 * 64); put(payload, 96, 480 * 64); put(payload, 100, (uint32_t)-1); put(payload, 104, (uint32_t)-1); put(payload, 108, (uint32_t)-1); put(payload, 112, (uint32_t)-1);
    put(payload, 128, 2); put(payload, 132, 2); put(payload, 136, 1); put(payload, 140, 1);
    put(payload, 144, 7); put(payload, 148, 32); put(payload, 152, 91); put(payload, 156, sizeof(root_name)); put(payload, 160, sizeof(child_name)); put(payload, 164, (uint32_t)-1); put(payload, 172, (uint32_t)-1);
    put(payload, 180, 8 * 64); put(payload, 184, 16 * 64); put(payload, 188, 120 * 64); put(payload, 192, 32 * 64); put(payload, 196, 1); put(payload, 200, 1); put(payload, 204, 1); put(payload, 208, 1);
    for (index = 0; index < (int32_t)sizeof(root_name); index++) payload[224 + index] = root_name[index];
    for (index = 0; index < (int32_t)sizeof(child_name); index++) payload[224 + sizeof(root_name) + index] = child_name[index];
    /* A fresh registry assigns zero first. Require it to replace this sentinel. */
    host_atspi_application_id = -1;
    status = __tetra_surface_host_v2_accessibility(65, 11, payload,
        224 + sizeof(root_name) + sizeof(child_name));
    if (status != TETRA_OK || !host_atspi_embedded || host_atspi_application_id != 0) {
        fprintf(stderr, "AT-SPI embed: status=%d embedded=%d application_id=%d\n",
            status, host_atspi_embedded, host_atspi_application_id);
        return 1;
    }
    static const char command[] =
        "busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11y/at"
        "spi/accessible/k00000002_00000002 org.a11y.atspi.Accessible GetRole | grep -q '^u 43$"
        "'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" get-property \"$TETRA_ATSPI_BUS_NAME\" "
        "/org/a11y/atspi/accessible/root org.a11y.atspi.Accessible ChildCount | grep -q '^i 1$"
        "'"
        " && busctl --json=short --address=\"$TETRA_ATSPI_ADDRESS\" get-property \"$TETRA_ATSP"
        "I_BUS_NAME\" /org/a11y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Accessible "
        "Name | grep -q 'Зібрати'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Accessible GetIndexInParent | gr"
        "ep -q '^i 0$'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Component GetExtents u 1 | grep "
        "-q '8 16 120 32'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/root org.a11y.atspi.Accessible GetChildAtIndex i 0 | grep -q 'k000"
        "00002_00000002'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" get-property \"$TETRA_ATSPI_BUS_NAME\" "
        "/org/a11y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Accessible Parent | grep"
        " -q '/org/a11y/atspi/accessible/root'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Accessible GetInterfaces | grep "
        "-q 'org.a11y.atspi.Action'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Accessible GetApplication | grep"
        " -q '/org/a11y/atspi/accessible/root'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Accessible GetState | grep -q '^"
        "au 2 1124079872 0$'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/root org.a11y.atspi.Accessible GetChildren | grep -q 'k00000002_00"
        "000002'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Accessible GetRelationSet | grep"
        " -q '/org/a11y/atspi/accessible/root'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" get-property \"$TETRA_ATSPI_BUS_NAME\" "
        "/org/a11y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Action NActions | grep -"
        "q '^i 1$'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Action GetName i 0 | grep -q 'ac"
        "tivate'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/k00000002_00000002 org.a11y.atspi.Component Contains iiu 8 16 1 | "
        "grep -q '^b true$'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/accessible/root org.a11y.atspi.Accessible GetInterfaces | grep -q 'org.a11y.a"
        "tspi.Application'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" get-property \"$TETRA_ATSPI_BUS_NAME\" "
        "/org/a11y/atspi/accessible/root org.a11y.atspi.Application ToolkitName | grep -q 'Tet"
        "ra Surface'"
        " && busctl --address=\"$TETRA_ATSPI_ADDRESS\" call \"$TETRA_ATSPI_BUS_NAME\" /org/a11"
        "y/atspi/cache org.a11y.atspi.Cache GetItems | grep -Eq 'a\\(\\(so\\)\\(so\\)\\(so\\)a"
        "\\(so\\)assusau\\) 1 .*accessible/root.*accessible/root.*org/a11y/atspi/accessible/ro"
        "ot.*k00000002_00000002.*org.a11y.atspi.Application.*Tetra Studio.* 75 '";
    child = fork();
    if (child < 0) return 3;
    if (child == 0) {
        if (setenv("TETRA_ATSPI_ADDRESS", host_atspi_bus_address, 1) != 0 ||
            setenv("TETRA_ATSPI_BUS_NAME", host_atspi_unique_name, 1) != 0) _exit(2);
        execlp("sh", "sh", "-c", command, (char *)0);
        _exit(90);
    }
    deadline_ms = host_monotonic_milliseconds() + 30000;
    for (index = 0; !reaped && host_monotonic_milliseconds() < deadline_ms; index++) {
        if (__tetra_surface_host_v2_wait_events(out, 16, &required, 100) != TETRA_OK || required != 8) { kill_and_reap(child); return 4; }
        reaped = waitpid(child, &status, WNOHANG) == child;
    }
    if (!reaped) { kill_and_reap(child); return 5; }
    if (!WIFEXITED(status) || WEXITSTATUS(status) != 0) return 5;
    if (snprintf(bus_name_env, sizeof(bus_name_env), "TETRA_ATSPI_BUS_NAME=%s", host_atspi_unique_name) <= 0) return 6;
    reaped = 0; status = 0;
    child = fork();
    if (child < 0) return 7;
    if (child == 0) { execlp("env", "env", "ATSPI_DISABLE_P2P=1", "ATSPI_NO_CACHE=1", bus_name_env, "python3", "-c", atspi_script, (char *)0); _exit(91); }
    deadline_ms = host_monotonic_milliseconds() + 30000;
    for (index = 0; !reaped && host_monotonic_milliseconds() < deadline_ms; index++) {
		int32_t wait_status = __tetra_surface_host_v2_wait_events(out, 32, &required, 100);
		if (wait_status != TETRA_OK || (required != 8 && required != 20 && required != 32)) {
			fprintf(stderr, "AT-SPI wait failed: status=%d required=%d index=%d\n", wait_status, required, index);
			kill_and_reap(child);
			return 8;
		}
        if (required > 8) {
            int32_t event_index;
            for (event_index = 0; event_index < out[3]; event_index++) {
                int32_t base = 8 + event_index * 12;
                if (out[base + 1] != 65 || out[base + 2] != 0 || out[base + 3] != 2 || out[base + 4] != 2) { kill_and_reap(child); return 10; }
                if (out[base] == 19) action_seen = 1;
                else if (out[base] == 21) focus_seen = 1;
                else { kill_and_reap(child); return 10; }
            }
        }
        reaped = waitpid(child, &status, WNOHANG) == child;
    }
	if (!reaped) {
		fprintf(stderr, "AT-SPI client deadline: action=%d focus=%d index=%d host_fd=%d embedded=%d\n", action_seen, focus_seen, index, host_atspi_fd, host_atspi_embedded);
		kill_and_reap(child);
		return 9;
	}
	if (!action_seen || !focus_seen || !WIFEXITED(status) || WEXITSTATUS(status) != 0) {
		fprintf(stderr, "AT-SPI client failed: action=%d focus=%d status=%d\n", action_seen, focus_seen, status);
		return 9;
	}
    host_clear_accessibility(&host_windows[0]);
    host_syscall3(SYS_CLOSE, host_atspi_fd, 0, 0); host_atspi_fd = -1;
    return 0;
}
`)
}

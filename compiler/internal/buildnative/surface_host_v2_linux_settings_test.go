package buildnative

import "testing"

func TestSurfaceHostV2LinuxSettingsAreBoundedAtomicAndCallerOwned(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "settings", `
#include <stdint.h>
#include <unistd.h>
#undef PROT_READ
#undef PROT_WRITE
#undef MAP_SHARED
#undef MAP_PRIVATE
#undef MAP_ANONYMOUS
#include "native/surface_host_v2_linux_x64.c"

int main(void) {
    static const uint8_t key[] = "surface2-test-state";
    static const uint8_t bad_key[] = "../surface2";
    uint8_t saved[5] = {1, 3, 5, 7, 9};
    uint8_t loaded[5] = {77, 77, 77, 77, 77};
    int32_t required = -1;
    int32_t handle = 65;
    host_windows[0].active = 1;
    host_windows[0].epoch = 1;
    if (__tetra_surface_host_v2_settings(handle, 1, key, 19, saved, 5, &required) != TETRA_OK || required != 5) return 1;
    if (__tetra_surface_host_v2_settings(handle, 2, key, 19, loaded, 4, &required) != TETRA_CAPACITY || required != 5) return 2;
    for (int index = 0; index < 5; index++) if (loaded[index] != 77) return 3;
    if (__tetra_surface_host_v2_settings(handle, 2, key, 19, loaded, 5, &required) != TETRA_OK || required != 5) return 4;
    for (int index = 0; index < 5; index++) if (loaded[index] != saved[index]) return 5;
    if (__tetra_surface_host_v2_settings(handle, 1, bad_key, 11, saved, 5, &required) != TETRA_INVALID) return 6;
    host_syscall6(SYS_UNLINKAT, AT_FDCWD, (long)".tetra-surface-state-v2.surface2-test-state", 0, 0, 0, 0);
    return 0;
}
`)
}

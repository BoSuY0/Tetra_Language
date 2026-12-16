// Exercise the actual ABI of the three independently compiled shader objects.
#include "compiler/codegen/cpuraster/runtime.h"

int tetra_shader_entry_screen(const tetra_shader_resources *, uint32_t, uint32_t,
                              const void *, size_t, void *, size_t);
int tetra_shader_entry_tint(const tetra_shader_resources *, const tetra_shader_frame *,
                            const tetra_shader_varyings *);
int tetra_shader_entry_divide(const tetra_shader_resources *, uint32_t, uint32_t, uint32_t);

int main(void) {
    float vertex[5] = {0};
    if (tetra_shader_entry_screen(NULL, 2, 0, NULL, 0, vertex, sizeof vertex) ||
        vertex[0] != -1 || vertex[1] != 3 || vertex[3] != 1 || vertex[4] != 2)
        return 1;
    if (!tetra_shader_entry_screen(NULL, 1, 0, NULL, 0, vertex, 16))
        return 2;

    // Odd width and height: padded neighbor lanes must not write pixels.
    float pixels[13] = {[12] = -10};
    float rg[] = {0.5f, 0.25f, 1, 0.5f, 0.25f, 0};
    tetra_shader_frame f = {pixels, 12, 12, 3, 1};
    tetra_shader_varyings v = {rg, sizeof rg, sizeof rg};
    if (tetra_shader_entry_tint(NULL, &f, &v) || pixels[2] != 0.125f ||
        pixels[6] != 0.5f || pixels[10] != 0 || pixels[11] != 1 || pixels[12] != -10)
        return 3;
    v.size--;
    if (!tetra_shader_entry_tint(NULL, &f, &v))
        return 4;

    int32_t input = -16;
    int32_t output[] = {1, 2, 3};
    tetra_shader_binding b[] = {
        {.data = &input, .size = sizeof input},
        {.data = output, .size = 2 * sizeof *output},
    };
    tetra_shader_resources r = {b, 2, NULL, 0};
    // y=0 tests division by zero, z=2 tests an out-of-bounds store.
    if (tetra_shader_entry_divide(&r, 1, 1, 3) || output[0] != -16 ||
        output[1] != -16 || output[2] != 3)
        return 5;
    if (tetra_shader_entry_divide(&r, 1, 3, 1) || output[0] != -24)
        return 6;
    if (tetra_shader_entry_divide(&r, 2, 1, 1) || output[0] != 0)
        return 7;
    return 0;
}

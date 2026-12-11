#include "frame.c"
#include "process.c"

int main(void) {
    float m[] = {2, 0, 0, 0, 0, 3, 0, 0, 0, 0, 1, 0, 5, 7, 0, 1};
    float offset[] = {0.5f, -1.0f}, input[] = {2, 4}, out[6];
    const tetra_shader_binding transform = {.data = m, .size = sizeof m};
    const tetra_shader_resources vertex = {&transform, 1, offset, sizeof offset};
    if (tetra_shader_entry_frame(&vertex, 0, 0, input, sizeof input, out, sizeof out)) return 1;
    const float geom[] = {10, 16, 0, 1, 2, 4};
    for (unsigned i = 0; i < 6; ++i) if (out[i] != geom[i]) return 2;

    int32_t data[] = {-6, 7, INT32_MIN};
    float dest[4], factor = 2.0f;
    const tetra_shader_binding buffers[] = {
        {.data = data, .size = sizeof data},
        {.data = dest, .size = sizeof dest},
        {.data = &factor, .size = sizeof factor},
    };
    const tetra_shader_resources compute = {buffers, 3, NULL, 0};
    if (tetra_shader_entry_process(&compute, 2, 1, 1)) return 3;
    const float expected[] = {12, 0, 10, 12};
    for (unsigned i = 0; i < 4; ++i) if (dest[i] != expected[i]) return 4;
    return 0;
}

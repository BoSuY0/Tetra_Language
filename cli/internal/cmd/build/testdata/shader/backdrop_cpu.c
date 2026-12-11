#include <stdio.h>

#include "shader_runtime.h"
#include "backdrop_input.h"

int tetra_shader_entry_backdrop(const tetra_shader_resources *, const tetra_shader_frame *,
                                const tetra_shader_varyings *);

int main(void) {
    float input[CHANNELS], output[CHANNELS];
    backdrop_pixels(input);
    const tetra_shader_binding bindings[] = {
        {.texture = {input, CHANNELS, WIDTH * 4, WIDTH, HEIGHT}},
        {.filter = TETRA_SHADER_NEAREST},
        {.data = (void *)scene_uniform, .size = sizeof scene_uniform},
    };
    const tetra_shader_resources resources = {bindings, 3, &scene_push, sizeof scene_push};
    const tetra_shader_frame frame = {output, CHANNELS, WIDTH * 4, WIDTH, HEIGHT};
    if (tetra_shader_entry_backdrop(&resources, &frame, NULL)) return 2;
    return fwrite(output, sizeof(float), CHANNELS, stdout) == CHANNELS ? 0 : 3;
}

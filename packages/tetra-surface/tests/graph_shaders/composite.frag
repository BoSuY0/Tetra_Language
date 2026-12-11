#version 450

layout(set = 0, binding = 0) uniform sampler2D backdrop;
layout(set = 0, binding = 1) uniform sampler2D blur;
layout(set = 0, binding = 2) uniform sampler2D atlas;
layout(push_constant) uniform Glyph { ivec4 box; } glyph;
layout(location = 0) out vec4 out_color;

void main() {
    ivec2 at = ivec2(gl_FragCoord.xy);
    vec2 uv = gl_FragCoord.xy / vec2(textureSize(backdrop, 0));
    vec4 source = texture(backdrop, uv);
    vec4 filtered = texture(blur, uv);
    out_color = vec4(source.r, filtered.g, filtered.r, 1.0);
    if (at.x < 16 && at.y < 16) {
        vec4 emoji = texelFetch(atlas, glyph.box.xy + at * glyph.box.zw / 16, 0);
        out_color = emoji + out_color * (1.0 - emoji.a);
    }
}

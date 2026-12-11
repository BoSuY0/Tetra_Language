#version 450

// The four stages use the same binding layout. See the package README for the uniforms.
layout(constant_id = 0) const int STAGE = 3;
layout(location = 0) in vec2 uv;
layout(location = 0) out vec4 color;
layout(set = 0, binding = 0) uniform sampler2D source;
layout(set = 0, binding = 1) uniform sampler2D backdrop;
layout(std140, set = 0, binding = 2) uniform Glass {
    vec4 first;
    vec4 second;
    vec4 shapes;
    vec4 optics;
    vec4 tint;
} material;

vec4 tap(vec2 offset, vec2 texel) {
    return texture(source, uv + offset * texel);
}

vec4 downsample(vec2 texel) {
    return (tap(vec2(0), texel) * 4.0 +
            tap(vec2(-1, -1), texel) + tap(vec2(1, -1), texel) +
            tap(vec2(-1, 1), texel) + tap(vec2(1, 1), texel)) / 8.0;
}

vec4 upsample(vec2 texel) {
    return (tap(vec2(-2, 0), texel) + tap(vec2(2, 0), texel) +
            tap(vec2(0, -2), texel) + tap(vec2(0, 2), texel) +
            2.0 * (tap(vec2(-1, -1), texel) + tap(vec2(1, -1), texel) +
                   tap(vec2(-1, 1), texel) + tap(vec2(1, 1), texel))) / 12.0;
}

// Negative distances are inside the shape. Round the corners in pixel units.
float rounded_rect(vec2 point, vec4 bounds, float radius) {
    vec2 half_size = bounds.zw * 0.5;
    float r = clamp(radius, 0.0, min(half_size.x, half_size.y));
    vec2 q = abs(point - bounds.xy - half_size) - half_size + r;
    return length(max(q, vec2(0))) + min(max(q.x, q.y), 0.0) - r;
}

float distance_at(vec2 point) {
    float a = rounded_rect(point, material.first, material.shapes.x);
    if (min(material.second.z, material.second.w) <= 0.0) {
        return a;
    }
    float b = rounded_rect(point, material.second, material.shapes.y);
    float k = material.shapes.z;
    if (k <= 0.0) {
        return min(a, b);
    }
    float h = max(k - abs(a - b), 0.0) / k;
    return min(a, b) - h * h * k * 0.25;
}

vec4 composite(vec2 size) {
    vec4 base = texture(backdrop, uv);
    vec2 point = uv * size;
    float distance = distance_at(point);
    float coverage = 1.0 - smoothstep(-0.5, 0.5, distance);
    if (coverage <= 0.0) {
        return base;
    }
    vec2 slope = vec2(distance_at(point + vec2(0.5, 0)) - distance_at(point - vec2(0.5, 0)),
                      distance_at(point + vec2(0, 0.5)) - distance_at(point - vec2(0, 0.5)));
    vec2 normal = slope / max(length(slope), 0.0001);
    float edge = 1.0 - smoothstep(0.0, 12.0, max(0.0, -distance));
    vec2 bend = normal * edge / size;
    vec2 refracted = uv - bend * material.optics.x;
    vec2 spread = bend * material.optics.y;
    vec3 dispersed = vec3(texture(source, refracted + spread).r,
                          texture(source, refracted).g,
                          texture(source, refracted - spread).b);
    float fresnel = pow(edge, material.optics.z);
    float specular = 0.35 + 0.65 * max(0.0, dot(normal, vec2(-0.6, -0.8)));
    vec3 tinted = mix(dispersed, material.tint.rgb, material.tint.a);
    vec3 glass = tinted + fresnel * specular * material.optics.w * (vec3(1.0) - tinted);
    return vec4(mix(base.rgb, glass, coverage), base.a);
}

void main() {
    vec2 size = vec2(textureSize(source, 0));
    vec2 texel = material.shapes.w / size;
    switch (STAGE) {
        case 0: color = texture(source, uv); break;
        case 1: color = downsample(texel); break;
        case 2: color = upsample(texel); break;
        default: color = composite(size); break;
    }
}

enum { WIDTH = 8, HEIGHT = 8, CHANNELS = WIDTH * HEIGHT * 4 };

static const float scene_uniform[] = {4.0f, 4.0f, 2.25f, 1.75f};
static const float scene_push = 0.8f;

static void backdrop_pixels(float *pixels) {
    for (unsigned y = 0; y < HEIGHT; ++y) {
        for (unsigned x = 0; x < WIDTH; ++x) {
            float *p = pixels + 4 * (y * WIDTH + x);
            p[0] = (float)(x * x + 2 * y) / 64.0f;
            p[1] = (float)(y * y + x) / 64.0f;
            p[2] = (float)((x ^ y) & 3u) / 4.0f;
            p[3] = 1.0f;
        }
    }
}

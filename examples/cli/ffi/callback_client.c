#include <stdint.h>

struct reading {
    int32_t samples;
    double weight;
};

typedef struct reading (*reading_callback)(struct reading, int32_t);

extern struct reading tetra_apply_reading(struct reading, int32_t, reading_callback);
extern reading_callback tetra_reading_callback(void);
extern void tetra_update_reading(struct reading *);

static struct reading adjust_in_c(struct reading input, int32_t delta) {
    return (struct reading){input.samples - delta, input.weight * 3.0};
}

int main(void) {
    struct reading input = {12, 1.5};
    struct reading result = tetra_apply_reading(input, 5, adjust_in_c);
    if (result.samples != 7 || result.weight != 4.5) return 1;
    reading_callback from_tetra = tetra_reading_callback();
    if (!from_tetra) return 2;
    result = from_tetra(input, 5);
    if (result.samples != 17 || result.weight != 4.0) return 3;
    tetra_update_reading(&result);
    if (result.samples != 18 || result.weight != 8.0) return 4;
    return 0;
}

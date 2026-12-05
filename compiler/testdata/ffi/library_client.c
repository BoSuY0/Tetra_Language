#include <stdint.h>

struct pair { double weight; int32_t count; };
struct __attribute__((packed)) packet {
    uint8_t tag;
    double time;
    int32_t count;
    uint8_t a, b, c, d, e;
};

extern struct pair tetra_rotate_pair(struct pair, int8_t);
extern struct packet tetra_update_packet(struct packet, int, int, int, int, int, int);

int main(void) {
    struct pair value = tetra_rotate_pair((struct pair){1.25, 1}, -3);
    if (value.weight != 1.75 || value.count != -2) return 1;
    struct packet p = tetra_update_packet((struct packet){9, 1.5, -2, 1, 2, 3, 4, 5},
                                          1, 2, 3, 4, 5, 6);
    if (p.tag != 9 || p.time != 3.5 || p.count != 89) return 2;
    if (p.a != 5 || p.b != 4 || p.c != 3 || p.d != 2 || p.e != 1) return 3;
    return 0;
}

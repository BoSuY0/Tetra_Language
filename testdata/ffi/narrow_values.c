#include <stdint.h>

/* The caller extends an argument to 32 bits. A result has undefined bits above its type, and so
   has an argument from a caller that extends nothing. */
#define SEEN(name) \
  uint64_t name(uint64_t v) { return v & 0xffffffff; }
SEEN(seen_u8) SEEN(seen_u16) SEEN(seen_i8) SEEN(seen_i16) SEEN(seen_bool)

#define DIRTY(name) \
  uint64_t name(uint64_t v) { return v * 3 + 0x1234567800000300ull; }
DIRTY(give_u8) DIRTY(give_u16) DIRTY(give_i8) DIRTY(give_i16) DIRTY(give_bool)
DIRTY(give_u32) DIRTY(give_i32)

extern int64_t take_u8(uint64_t), take_u16(uint64_t), take_i8(uint64_t), take_i16(uint64_t);
extern int64_t take_u32(uint64_t), take_i32(uint64_t), take_bool(uint64_t);

int64_t sent(int64_t kind) {
  const uint64_t v = 0x1234567890abc9f7ull;
  switch (kind) {
    case 0: return take_u8(v);
    case 1: return take_u16(v);
    case 2: return take_i8(v);
    case 3: return take_i16(v);
    case 4: return take_u32(v);
    case 5: return take_i32(v);
    default: return take_bool(0x1234567890abcd01ull);
  }
}

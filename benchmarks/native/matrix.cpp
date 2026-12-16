// Same input, matrix layout, digest and Linux checkpoint as main.c.
#include <array>
#include <csignal>
#include <cstdint>
#include <unistd.h>

constexpr unsigned side = 96;
constexpr unsigned cells = side * side;
using Matrix = std::array<std::uint32_t, cells>;

int main() {
    std::array<unsigned char, 13> input;
    if (read(0, input.data(), input.size()) != 13 || input[0] != 1) return 2;
    auto word = [&](unsigned i) {
        return std::uint32_t(input[i]) | std::uint32_t(input[i + 1]) << 8 |
               std::uint32_t(input[i + 2]) << 16 | std::uint32_t(input[i + 3]) << 24;
    };
    const auto repeats = word(1);
    auto state = word(5);
    auto next = [&]() {
        state = state * 1664525u + 1013904223u;
        return (state >> 16) & 127;
    };
    Matrix a, b, c;
    for (unsigned i = 0; i < cells; ++i) {
        a[i] = next();
        b[i] = next();
    }
    std::uint64_t digest = 0;
    for (unsigned round = 0; round < repeats; ++round) {
        a[round & 63] = (digest ^ round) & 127;
        for (unsigned row = 0; row < cells; row += side) {
            for (unsigned col = 0; col < cells; col += side) {
                std::uint32_t sum = 0;
                for (unsigned k = 0; k < side; ++k) sum += a[row + k] * b[col + k];
                c[row + col / side] = sum;
            }
        }
        for (unsigned i = 0; i < cells; ++i) digest += std::uint64_t(c[i]) * (i + 1);
    }
    if (write(1, &digest, sizeof(digest)) != 8) return 2;
    return std::raise(SIGSTOP) == 0 ? 0 : 2;
}

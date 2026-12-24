#include <stdarg.h>
#include <stdint.h>

#if TETRA_TEST_WIN64
#define C_ABI __attribute__((ms_abi))
#define ARG_LIST __builtin_ms_va_list
#define ARG_START __builtin_ms_va_start
#define ARG_END __builtin_ms_va_end
#else
#define C_ABI
#define ARG_LIST va_list
#define ARG_START va_start
#define ARG_END va_end
#endif

#define ARG_NEXT(args, type) __builtin_va_arg(args, type)

struct mixed {
    int32_t count;
    double weight;
};

float C_ABI c_echo_fraction(float value) {
    return 2.0f * value;
}

double C_ABI c_weighted_sum(double a, double b, double c, double d, double e, double f,
                            double g, double h, double i) {
    return a + 2*b + 3*c + 4*d + 5*e + 6*f + 7*g + 8*h + 9*i;
}

double C_ABI c_sum_values(int kind, ...) {
    ARG_LIST args;
    ARG_START(args, kind);
    double total;
    if (kind == 1) {
        double first = ARG_NEXT(args, double);
        int integer = ARG_NEXT(args, int);
        total = first + integer + ARG_NEXT(args, double);
    } else if (kind == 2) {
        int first = ARG_NEXT(args, int);
        total = first + ARG_NEXT(args, int);
    } else {
        struct mixed first = ARG_NEXT(args, struct mixed);
        total = first.count + first.weight + ARG_NEXT(args, double);
    }
    ARG_END(args);
    return total;
}

void C_ABI c_increment(struct mixed *value, double delta) {
    value->count += 1;
    value->weight += delta;
}

extern int32_t C_ABI tetra_abi_scalars(float, double, struct mixed *);

int main(void) {
    struct mixed value = {8, 2.0};
    int result = tetra_abi_scalars(1.25f, 4.0, &value);
    if (result != 0) return result;
    return value.count != 9 || value.weight != 6.0;
}

int external_bias = 11;

int external_adjust(int value) {
    return value * 2 + external_bias;
}

#include <signal.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

enum { TASK_COUNT = 100000, END = TASK_COUNT, DONE = 2 };

struct task {
    int64_t value;
    unsigned next;
    unsigned step;
};

struct queue {
    unsigned head;
    unsigned tail;
};

static void schedule(struct task *tasks, struct queue *queue, unsigned index) {
    tasks[index].next = END;
    if (queue->tail != END) tasks[queue->tail].next = index;
    else queue->head = index;
    queue->tail = index;
}

static bool run_tasks(struct task *tasks, int64_t start, uint64_t *digest) {
    struct queue queue = {END, END};
    for (unsigned index = 0; index < TASK_COUNT; ++index) {
        tasks[index] = (struct task){start + index, END, 0};
        schedule(tasks, &queue, index);
    }
    while (queue.head != END) {
        unsigned index = queue.head;
        struct task *current = &tasks[index];
        queue.head = current->next;
        if (queue.head == END) queue.tail = END;
        if (current->step < DONE) {
            int bias = current->step == 0 ? 1 : 7;
            current->value = (current->value * 48271 + bias) % 2147483647;
            ++current->step;
            schedule(tasks, &queue, index);
        } else {
            ++current->step;
        }
    }
    for (unsigned index = 0; index < TASK_COUNT; ++index) {
        if (tasks[index].step != DONE + 1) return false;
        *digest = (*digest ^ (uint64_t)tasks[index].value) * UINT64_C(1099511628211);
    }
    return true;
}

static uint32_t read_u32(const uint8_t *data) {
    return (uint32_t)data[0] | (uint32_t)data[1] << 8 |
           (uint32_t)data[2] << 16 | (uint32_t)data[3] << 24;
}

int main(void) {
    uint8_t header[13];
    if (fread(header, 1, sizeof header, stdin) != sizeof header) return 2;
    uint32_t rounds = read_u32(header + 1);
    uint32_t seed = read_u32(header + 5);
    if (header[0] != 8 || rounds == 0 || rounds > INT32_MAX || read_u32(header + 9)) return 2;
    struct task *tasks = malloc(sizeof(*tasks) * TASK_COUNT);
    if (!tasks) return 3;
    uint64_t digest = seed;
    for (uint32_t round = 0; round < rounds; ++round) {
        if (!run_tasks(tasks, (int64_t)seed + round, &digest)) {
            free(tasks);
            return 3;
        }
    }
    free(tasks);
    uint8_t output[8];
    for (unsigned i = 0; i < sizeof output; ++i) output[i] = (uint8_t)(digest >> (i * 8));
    if (fwrite(output, 1, sizeof output, stdout) != sizeof output || fflush(stdout) != 0) return 2;
    return raise(SIGSTOP) == 0 ? 0 : 2;
}

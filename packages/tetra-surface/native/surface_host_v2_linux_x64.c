#include <stddef.h>
#include <stdint.h>

#ifdef TETRA_SURFACE_MANAGED_WAYLAND
#include "surface_vulkan_wayland.h"
#include "surface_wayland_transport.h"
#endif

// The freestanding Host ABI v2 uses bounded wire messages. When Vulkan needs
// a real wl_surface, the managed transport preserves the same host messages.

#define TETRA_OK 0
#define TETRA_CAPACITY 1
#define TETRA_INVALID 2
#define TETRA_STATE 6
#define TETRA_UNSUPPORTED 8
#define TETRA_BUSY 9

#define SYS_READ 0
#define SYS_WRITE 1
#define SYS_CLOSE 3
#define SYS_POLL 7
#define SYS_MMAP 9
#define SYS_MUNMAP 11
#define SYS_FSYNC 74
#define SYS_SOCKET 41
#define SYS_CONNECT 42
#define SYS_SENDMSG 46
#define SYS_RECVMSG 47
#define SYS_FTRUNCATE 77
#define SYS_GETUID 102
#define SYS_CLOCK_GETTIME 228
#define SYS_OPENAT 257
#define SYS_UNLINKAT 263
#define SYS_RENAMEAT 264
#define SYS_PIPE2 293
#define SYS_MEMFD_CREATE 319

#define AT_FDCWD -100
#define AF_UNIX 1
#define SOCK_STREAM 1
#define SOCK_CLOEXEC 02000000

#define HOST_MAX_WINDOWS 4
#define HOST_ENV_BYTES 16384
#define HOST_WIRE_BYTES 4096
#define HOST_FRAME_BUFFERS 2
#define HOST_MAX_PENDING_EVENTS 64
#define HOST_MAX_RESOURCES 64
#define HOST_MAX_RESOURCE_BYTES (16 * 1024 * 1024)
#define HOST_MAX_CLIPBOARD_BYTES (1024 * 1024)
#define HOST_MAX_ACCESSIBILITY_BYTES (1024 * 1024)
#define HOST_MAX_SETTINGS_BYTES (64 * 1024)
#define HOST_ACCESSIBILITY_MAGIC 844644692u

#define HOST_POLL_IN 1
#define HOST_POLL_ERROR 8
#define HOST_POLL_HANGUP 16
#define HOST_POLL_INVALID 32
#define HOST_ERRNO_EINTR 4

#define PROT_READ 1
#define PROT_WRITE 2
#define MAP_SHARED 1
#define MAP_PRIVATE 2
#define MAP_ANONYMOUS 32
#define MEMFD_CLOEXEC 1

#define O_RDONLY 0
#define O_WRONLY 1
#define O_CREAT 0100
#define O_EXCL 0200
#define O_TRUNC 01000
#define O_CLOEXEC 02000000
#define O_NOFOLLOW 0400000

typedef struct {
    void *base;
    size_t length;
} host_iovec;

typedef struct {
    void *name;
    uint32_t name_len;
    host_iovec *iov;
    size_t iov_len;
    void *control;
    size_t control_len;
    uint32_t flags;
} host_msghdr;

typedef struct {
    size_t length;
    int32_t level;
    int32_t type;
} host_cmsghdr;

typedef struct {
    int32_t fd;
    int16_t events;
    int16_t revents;
} host_pollfd;

typedef struct {
    long seconds;
    long nanoseconds;
} host_timespec;

typedef struct host_event host_event;

typedef struct {
    uint8_t *mapping;
    int32_t capacity;
    int32_t stride;
    int32_t width;
    int32_t height;
    uint32_t buffer_id;
    int32_t busy;
    uint32_t lease_epoch;
} host_frame;

typedef struct {
    int32_t valid;
    int32_t generation;
    uint32_t flags;
    int32_t frame_build_micros;
    int32_t raster_micros;
    int32_t allocation_count;
    int32_t allocation_bytes;
    int32_t input_timestamp_ms;
    int32_t input_serial;
    int32_t worker_wakeups;
} host_runtime_metrics;

typedef struct {
    uint16_t family;
    char path[108];
} host_sockaddr_un;

typedef struct {
    int32_t fd;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    SurfaceWayland *wayland;
    SurfaceCanvas *swapchain;
#endif
    int32_t active;
    int32_t disconnected;
    uint32_t epoch;
    uint32_t next_id;
    uint32_t registry;
    uint32_t compositor_name;
    uint32_t compositor_version;
    uint32_t shm_name;
    uint32_t shm_version;
    uint32_t wm_name;
    uint32_t wm_version;
    uint32_t seat_name;
    uint32_t seat_version;
    uint32_t text_input_manager_name;
    uint32_t text_input_manager_version;
    uint32_t cursor_shape_manager_name;
    uint32_t cursor_shape_manager_version;
    uint32_t viewporter_name;
    uint32_t viewporter_version;
    uint32_t fractional_scale_manager_name;
    uint32_t fractional_scale_manager_version;
    uint32_t presentation_name;
    uint32_t presentation_version;
    uint32_t data_device_manager_name;
    uint32_t data_device_manager_version;
    uint32_t compositor;
    uint32_t shm;
    uint32_t wm_base;
    uint32_t seat;
    uint32_t pointer;
    uint32_t keyboard;
    uint32_t text_input_manager;
    uint32_t text_input;
    uint32_t cursor_shape_manager;
    uint32_t cursor_shape_device;
    uint32_t viewporter;
    uint32_t viewport;
    uint32_t fractional_scale_manager;
    uint32_t fractional_scale;
    uint32_t presentation;
    uint32_t presentation_feedback[HOST_FRAME_BUFFERS];
    int32_t presentation_feedback_count;
    int32_t presentation_feedback_new_slot;
    host_runtime_metrics presentation_frame_metrics[HOST_FRAME_BUFFERS];
    host_runtime_metrics last_presented_metrics;
    uint32_t data_device_manager;
    uint32_t data_device;
    uint32_t data_source;
    uint32_t selection_offer;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    uint32_t pending_offer;
    int32_t pending_offer_has_text;
#endif
    uint32_t surface;
    uint32_t xdg_surface;
    uint32_t toplevel;
    uint32_t frame_callback;
    uint32_t configure_serial;
    uint32_t pointer_serial;
    uint32_t input_serial;
    int32_t pointer_x_26_6;
    int32_t pointer_y_26_6;
    int32_t modifiers;
    uint32_t raw_modifiers;
    uint32_t raw_group;
    int32_t keymap_bytes;
    uint32_t keymap_hash;
    int32_t keymap_ready;
    uint32_t key_symbols[256][8];
    uint8_t *clipboard_bytes;
    int32_t clipboard_length;
    int32_t clipboard_capacity;
    uint32_t clipboard_offer;
    int32_t clipboard_valid;
    int32_t selection_has_text;
    uint8_t *accessibility_bytes;
    int32_t accessibility_length;
    int32_t accessibility_generation;
    int32_t accessibility_nodes;
    int32_t keyboard_focused;
    int32_t atspi_observed;
    int32_t atspi_active_announced;
    int32_t atspi_focus_announced;
    uint32_t atspi_focus_hi;
    uint32_t atspi_focus_lo;
    int32_t logical_width_26_6;
    int32_t logical_height_26_6;
    int32_t scale_26_6;
    int32_t physical_width;
    int32_t physical_height;
    int32_t acquired_frame;
    int32_t present_count;
    uint32_t presentation_clock_id;
    uint32_t presentation_sec_hi;
    uint32_t presentation_sec_lo;
    uint32_t presentation_nsec;
    uint32_t presentation_refresh_nsec;
    uint32_t presentation_seq_hi;
    uint32_t presentation_seq_lo;
    uint32_t presentation_flags;
    int32_t presentation_discarded;
    host_frame frames[HOST_FRAME_BUFFERS];
} host_window;

typedef struct {
    uint8_t *bytes;
    int32_t length;
    int32_t window_handle;
    uint32_t epoch;
    int32_t metadata[16];
    int32_t metadata_words;
} host_resource;

static host_window host_windows[HOST_MAX_WINDOWS];
static uint8_t host_environment[HOST_ENV_BYTES];
static uint8_t host_wire[HOST_WIRE_BYTES];
static uint32_t host_event_sequence = 1;
static uint32_t host_event_serial = 1;
static host_resource host_resources[HOST_MAX_RESOURCES];
static int32_t host_resource_bytes = 0;
static int32_t host_received_fd = -1;
static int32_t host_atspi_fd = -1;
static char host_atspi_unique_name[64];
static char host_atspi_registry_name[64];
static char host_atspi_registry_path[128];
static char host_atspi_bus_address[108];
static uint32_t host_atspi_serial = 2;
static int32_t host_atspi_embedded = 0;
static int32_t host_atspi_application_id = 0;
static int32_t host_action_ack_state = 0;
static int32_t host_action_channel_state = 0;
static int32_t host_action_command_fd = -1;
static int32_t host_action_receipt_fd = -1;
static uint32_t host_action_last_sequence = 0;
static uint32_t host_action_pending_sequence = 0;
static uint32_t host_action_pending_kind = 0;
static uint64_t host_action_generation = 0;

typedef struct {
    uint8_t type;
    uint32_t serial;
    uint32_t reply_serial;
    int32_t body_offset;
    int32_t body_length;
    char sender[64];
    char path[128];
    char interface[96];
    char member[64];
} host_dbus_frame;

static int32_t host_dbus_parse_body_string(const uint8_t *message, int32_t body_end, int32_t offset, char *out, int32_t capacity, int32_t *next);
static int32_t host_dbus_append_body_string(uint8_t *message, int32_t capacity, int32_t offset, const char *value);
static int32_t host_queue_accessibility_event(host_window *window, const uint8_t *record, int32_t kind);

static long host_syscall6(long number, long a, long b, long c, long d, long e, long f) {
    register long r10 __asm__("r10") = d;
    register long r8 __asm__("r8") = e;
    register long r9 __asm__("r9") = f;
    long result;
    __asm__ volatile(
        "syscall"
        : "=a"(result)
        : "a"(number), "D"(a), "S"(b), "d"(c), "r"(r10), "r"(r8), "r"(r9)
        : "rcx", "r11", "memory"
    );
    return result;
}

static long host_syscall3(long number, long a, long b, long c) {
    return host_syscall6(number, a, b, c, 0, 0, 0);
}

static long host_monotonic_milliseconds(void) {
    host_timespec value;
    if (host_syscall3(SYS_CLOCK_GETTIME, 1, (long)&value, 0) < 0) return -1;
    return value.seconds * 1000 + value.nanoseconds / 1000000;
}

static uint64_t host_monotonic_microseconds(void) {
    host_timespec value;
    if (host_syscall3(SYS_CLOCK_GETTIME, 1, (long)&value, 0) < 0 || value.seconds < 0 || value.nanoseconds < 0 || value.nanoseconds >= 1000000000L) return 0;
    return (uint64_t)value.seconds * 1000000u + (uint64_t)value.nanoseconds / 1000u;
}

static void *host_mmap(int32_t fd, int32_t bytes) {
    long result = host_syscall6(SYS_MMAP, 0, bytes, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    return result < 0 ? NULL : (void *)result;
}

static const uint8_t *host_mmap_read(int32_t fd, int32_t bytes) {
    long result = host_syscall6(SYS_MMAP, 0, bytes, PROT_READ, MAP_PRIVATE, fd, 0);
    return result < 0 ? NULL : (const uint8_t *)result;
}

static uint32_t host_u32(const uint8_t *bytes) {
    return (uint32_t)bytes[0] | ((uint32_t)bytes[1] << 8) |
        ((uint32_t)bytes[2] << 16) | ((uint32_t)bytes[3] << 24);
}

static void host_put_u32(uint8_t *bytes, uint32_t value) {
    bytes[0] = (uint8_t)value;
    bytes[1] = (uint8_t)(value >> 8);
    bytes[2] = (uint8_t)(value >> 16);
    bytes[3] = (uint8_t)(value >> 24);
}

static void host_put_u64(uint8_t *bytes, uint64_t value) {
    host_put_u32(bytes, (uint32_t)value);
    host_put_u32(bytes + 4, (uint32_t)(value >> 32));
}

static int32_t host_bytes_equal(const char *left, const char *right, int32_t count) {
    int32_t index;
    for (index = 0; index < count; index++) {
        if (left[index] != right[index]) return 0;
    }
    return 1;
}

static int32_t host_cstr_len(const char *value, int32_t limit) {
    int32_t count = 0;
    if (!value) return -1;
    while (count < limit && value[count] != 0) count++;
    return count < limit ? count : -1;
}

static int32_t host_atspi_observable_sender(const char *sender) {
    int32_t sender_length = host_cstr_len(sender, 64);
    int32_t registry_length = host_cstr_len(host_atspi_registry_name, (int32_t)sizeof(host_atspi_registry_name));
    if (sender_length <= 0) return 0;
    if (registry_length <= 0 || sender_length != registry_length) return 1;
    return !host_bytes_equal(sender, host_atspi_registry_name, sender_length);
}

static int32_t host_valid_utf8(const uint8_t *bytes, int32_t length) {
    int32_t index = 0;
    if (length < 0 || (length > 0 && !bytes)) return 0;
    while (index < length) {
        uint32_t value = bytes[index++];
        int32_t continuation;
        uint32_t minimum;
        if (value < 0x80) continue;
        if (value >= 0xc2 && value <= 0xdf) { continuation = 1; value &= 0x1f; minimum = 0x80; }
        else if (value >= 0xe0 && value <= 0xef) { continuation = 2; value &= 0x0f; minimum = 0x800; }
        else if (value >= 0xf0 && value <= 0xf4) { continuation = 3; value &= 0x07; minimum = 0x10000; }
        else return 0;
        if (continuation > length - index) return 0;
        while (continuation-- > 0) {
            uint32_t next = bytes[index++];
            if ((next & 0xc0) != 0x80) return 0;
            value = (value << 6) | (next & 0x3f);
        }
        if (value < minimum || value > 0x10ffff || (value >= 0xd800 && value <= 0xdfff)) return 0;
    }
    return 1;
}

static void host_clear_clipboard(host_window *window) {
    if (window->clipboard_bytes && window->clipboard_capacity > 0) host_syscall3(SYS_MUNMAP, (long)window->clipboard_bytes, window->clipboard_capacity, 0);
    window->clipboard_bytes = NULL;
    window->clipboard_length = 0;
    window->clipboard_capacity = 0;
    window->clipboard_offer = 0;
    window->clipboard_valid = 0;
}

static void host_clear_accessibility(host_window *window) {
    if (window->accessibility_bytes && window->accessibility_length > 0)
        host_syscall3(SYS_MUNMAP, (long)window->accessibility_bytes, window->accessibility_length, 0);
    window->accessibility_bytes = NULL;
    window->accessibility_length = 0;
    window->accessibility_generation = 0;
    window->accessibility_nodes = 0;
}

static int32_t host_accessibility_key_exists(const uint8_t *bytes, int32_t count, int32_t hi, int32_t lo) {
    int32_t index;
    if (hi == -1 && lo == -1) return 1;
    for (index = 0; index < count; index++) {
        const uint8_t *record = bytes + 32 + index * 96;
        if ((int32_t)host_u32(record) == hi && (int32_t)host_u32(record + 4) == lo) return 1;
    }
    return 0;
}

static int32_t host_accessibility_text_valid(const uint8_t *bytes, int32_t text_offset, int32_t text_length, const uint8_t *record, int32_t field) {
    int32_t start = (int32_t)host_u32(record + field);
    int32_t length = (int32_t)host_u32(record + field + 4);
    if (start == -1) return length == 0;
    if (start < 0 || length < 0 || start > text_length - length) return 0;
    return host_valid_utf8(bytes + text_offset + start, length);
}

static int32_t host_validate_accessibility(const uint8_t *bytes, int32_t byte_count, int32_t generation, int32_t *node_count) {
    int32_t count, record_words, text_offset, text_length, index;
    if (!bytes || byte_count < 32 || byte_count > HOST_MAX_ACCESSIBILITY_BYTES || generation <= 0) return 0;
    count = (int32_t)host_u32(bytes + 12);
    record_words = (int32_t)host_u32(bytes + 16);
    text_offset = (int32_t)host_u32(bytes + 20);
    text_length = (int32_t)host_u32(bytes + 24);
    if (host_u32(bytes) != HOST_ACCESSIBILITY_MAGIC || host_u32(bytes + 4) != 2u ||
        (int32_t)host_u32(bytes + 8) != generation || count <= 0 || record_words != 24 ||
        text_length < 0 || (int32_t)host_u32(bytes + 28) != byte_count ||
        count > (byte_count - 32) / 96 || text_offset != 32 + count * 96 || text_offset > byte_count - text_length) return 0;
    for (index = 0; index < count; index++) {
        const uint8_t *record = bytes + 32 + index * 96;
        int32_t key_hi = (int32_t)host_u32(record), key_lo = (int32_t)host_u32(record + 4);
        int32_t parent_hi = (int32_t)host_u32(record + 8), parent_lo = (int32_t)host_u32(record + 12);
        int32_t flags = (int32_t)host_u32(record + 20), width = (int32_t)host_u32(record + 60), height = (int32_t)host_u32(record + 64);
        int32_t duplicate;
        if ((key_hi == -1 && key_lo == -1) || flags < 0 || flags > 63 || width < 0 || height < 0 || host_u32(record + 92) != 0u ||
            !host_accessibility_key_exists(bytes, count, parent_hi, parent_lo) ||
            !host_accessibility_key_exists(bytes, count, (int32_t)host_u32(record + 68), (int32_t)host_u32(record + 72)) ||
            !host_accessibility_key_exists(bytes, count, (int32_t)host_u32(record + 76), (int32_t)host_u32(record + 80)) ||
            !host_accessibility_text_valid(bytes, text_offset, text_length, record, 28) ||
            !host_accessibility_text_valid(bytes, text_offset, text_length, record, 36) ||
            !host_accessibility_text_valid(bytes, text_offset, text_length, record, 44)) return 0;
        for (duplicate = 0; duplicate < index; duplicate++) {
            const uint8_t *previous = bytes + 32 + duplicate * 96;
            if ((int32_t)host_u32(previous) == key_hi && (int32_t)host_u32(previous + 4) == key_lo) return 0;
        }
    }
    *node_count = count;
    return 1;
}

static int32_t host_read_environment(void) {
    static const char path[] = "/proc/self/environ";
    long fd = host_syscall6(SYS_OPENAT, AT_FDCWD, (long)path, 0, 0, 0, 0);
    long count;
    if (fd < 0) return TETRA_STATE;
    count = host_syscall3(SYS_READ, fd, (long)host_environment, HOST_ENV_BYTES - 1);
    host_syscall3(SYS_CLOSE, fd, 0, 0);
    if (count <= 0 || count >= HOST_ENV_BYTES) return TETRA_STATE;
    host_environment[count] = 0;
    return (int32_t)count;
}

static const char *host_environment_value(int32_t bytes, const char *name, int32_t name_len) {
    int32_t offset = 0;
    while (offset < bytes) {
        int32_t remaining = bytes - offset;
        int32_t length = host_cstr_len((const char *)host_environment + offset, remaining);
        if (length < 0) return NULL;
        if (length > name_len && host_bytes_equal((const char *)host_environment + offset, name, name_len) && host_environment[offset + name_len] == '=') {
            return (const char *)host_environment + offset + name_len + 1;
        }
        offset += length + 1;
    }
    return NULL;
}

static int32_t host_wayland_path(char *out, int32_t capacity) {
    int32_t env_bytes = host_read_environment();
    const char *display;
    int32_t display_len;
    int32_t offset = 0;
    if (env_bytes < 0) return TETRA_STATE;
    display = host_environment_value(env_bytes, "WAYLAND_DISPLAY", 15);
    if (!display) return TETRA_STATE;
    display_len = host_cstr_len(display, 107);
    if (display_len <= 0) return TETRA_STATE;
    if (display[0] == '/') {
        if (display_len + 1 > capacity) return TETRA_CAPACITY;
    } else {
        const char *runtime = host_environment_value(env_bytes, "XDG_RUNTIME_DIR", 15);
        int32_t runtime_len;
        if (!runtime) return TETRA_STATE;
        runtime_len = host_cstr_len(runtime, 96);
        if (runtime_len <= 0 || runtime_len + 1 + display_len + 1 > capacity) return TETRA_CAPACITY;
        for (offset = 0; offset < runtime_len; offset++) out[offset] = runtime[offset];
        out[offset++] = '/';
    }
    {
        int32_t index;
        for (index = 0; index < display_len; index++) out[offset + index] = display[index];
        out[offset + display_len] = 0;
    }
    return TETRA_OK;
}

static int32_t host_connect_wayland(void) {
    host_sockaddr_un address;
    int32_t index;
    int32_t status;
    long fd;
    address.family = AF_UNIX;
    for (index = 0; index < 108; index++) address.path[index] = 0;
    status = host_wayland_path(address.path, 108);
    if (status != TETRA_OK) return -status;
    fd = host_syscall3(SYS_SOCKET, AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
    if (fd < 0) return -TETRA_STATE;
    if (host_syscall3(SYS_CONNECT, fd, (long)&address, (long)sizeof(address)) < 0) {
        host_syscall3(SYS_CLOSE, fd, 0, 0);
        return -TETRA_STATE;
    }
    return (int32_t)fd;
}

static int32_t host_dbus_unix_path(const char *address, char *out, int32_t capacity) {
    static const char prefix[] = "unix:path=";
    int32_t index = 0;
    int32_t length = 0;
    if (!address || !out || capacity <= 1 || !host_bytes_equal(address, prefix, 10)) return TETRA_INVALID;
    while (address[10 + length] && address[10 + length] != ',' && address[10 + length] != ';') {
        if (length >= capacity - 1) return TETRA_CAPACITY;
        out[length] = address[10 + length];
        length++;
    }
    if (length <= 0) return TETRA_INVALID;
    out[length] = 0;
    for (index = 0; index < length; index++) if (out[index] == '%') return TETRA_UNSUPPORTED;
    return TETRA_OK;
}

static int32_t host_connect_dbus_address(const char *address_value) {
    host_sockaddr_un address;
    int32_t index;
    long fd;
    address.family = AF_UNIX;
    for (index = 0; index < 108; index++) address.path[index] = 0;
    if (host_dbus_unix_path(address_value, address.path, 108) != TETRA_OK) return -TETRA_INVALID;
    fd = host_syscall3(SYS_SOCKET, AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
    if (fd < 0) return -TETRA_STATE;
    if (host_syscall3(SYS_CONNECT, fd, (long)&address, (long)sizeof(address)) < 0) {
        host_syscall3(SYS_CLOSE, fd, 0, 0);
        return -TETRA_STATE;
    }
    return (int32_t)fd;
}

static int32_t host_write_all(int32_t fd, const uint8_t *bytes, int32_t count) {
    int32_t offset = 0;
    while (offset < count) {
        long written = host_syscall3(SYS_WRITE, fd, (long)(bytes + offset), count - offset);
        if (written <= 0 || written > count - offset) return TETRA_STATE;
        offset += (int32_t)written;
    }
    return TETRA_OK;
}

static int32_t host_action_ack_append(uint8_t *out, int32_t capacity, int32_t offset, const char *value, int32_t length) {
    int32_t index;
    if (!out || !value || offset < 0 || length < 0 || length > capacity - offset) return -1;
    for (index = 0; index < length; index++) out[offset + index] = (uint8_t)value[index];
    return offset + length;
}

static int32_t host_action_ack_valid_sha256(const char *value) {
    int32_t index;
    if (host_cstr_len(value, 65) != 64) return 0;
    for (index = 0; index < 64; index++) {
        char digit = value[index];
        if (!((digit >= '0' && digit <= '9') || (digit >= 'a' && digit <= 'f'))) return 0;
    }
    return 1;
}

static int32_t host_action_ack_valid_identity(const char *value, int32_t length) {
    int32_t index;
    if (length <= 0 || length > 128 || value[0] < 'a' || value[0] > 'z') return 0;
    for (index = 1; index < length; index++) {
        char digit = value[index];
        if (!((digit >= 'a' && digit <= 'z') || (digit >= '0' && digit <= '9') || digit == '.' || digit == '_' || digit == '-')) return 0;
    }
    return 1;
}

static int32_t host_action_channel_parse_fd(const char *value) {
    int32_t length = host_cstr_len(value, 5);
    int32_t index;
    int32_t result = 0;
    if (length <= 0 || length > 4) return -1;
    for (index = 0; index < length; index++) {
        if (value[index] < '0' || value[index] > '9' || result > 1024 / 10) return -1;
        result = result * 10 + (int32_t)(value[index] - '0');
    }
    return result >= 3 && result <= 1024 ? result : -1;
}

static int32_t host_write_action_ready_ack(void) {
    static const char path_name[] = "TETRA_SURFACE2_ACTION_ACK_PATH";
    static const char trace_name[] = "TETRA_SURFACE2_ACTION_TRACE_SHA256";
    static const char workload_name[] = "TETRA_SURFACE2_WORKLOAD_ID";
    static const char command_name[] = "TETRA_SURFACE2_ACTION_COMMAND_FD";
    static const char receipt_name[] = "TETRA_SURFACE2_ACTION_RECEIPT_FD";
    static const char prefix[] = "{\n  \"schema\": \"tetra.surface2.performance.target-action-ack.v1\",\n  \"action_trace_sha256\": \"";
    static const char middle[] = "\",\n  \"workload_id\": \"";
    static const char suffix[] = "\",\n  \"completed_steps\": 2,\n  \"driver\": \"surface-linux-host-present-v1\"\n}\n";
    uint8_t record[512];
    int32_t env_bytes;
    const char *path;
    const char *trace;
    const char *workload;
    const char *command;
    const char *receipt;
    int32_t path_length;
    int32_t workload_length;
    int32_t offset = 0;
    long fd;
    int32_t status;
    if (host_action_ack_state > 0) return TETRA_OK;
    if (host_action_ack_state < 0) return TETRA_STATE;
    env_bytes = host_read_environment();
    if (env_bytes < 0) {
        host_action_ack_state = -1;
        return TETRA_STATE;
    }
    path = host_environment_value(env_bytes, path_name, (int32_t)sizeof(path_name) - 1);
    trace = host_environment_value(env_bytes, trace_name, (int32_t)sizeof(trace_name) - 1);
    workload = host_environment_value(env_bytes, workload_name, (int32_t)sizeof(workload_name) - 1);
    command = host_environment_value(env_bytes, command_name, (int32_t)sizeof(command_name) - 1);
    receipt = host_environment_value(env_bytes, receipt_name, (int32_t)sizeof(receipt_name) - 1);
    if (!path && !trace && !workload && !command && !receipt) {
        host_action_ack_state = 1;
        return TETRA_OK;
    }
    if (!path && trace && workload && command && receipt) {
        host_action_ack_state = 1;
        return TETRA_OK;
    }
    path_length = host_cstr_len(path, 4096);
    workload_length = host_cstr_len(workload, 129);
    if (!path || !trace || !workload || path_length <= 1 || path[0] != '/' ||
        !host_action_ack_valid_sha256(trace) || !host_action_ack_valid_identity(workload, workload_length)) {
        host_action_ack_state = -1;
        return TETRA_STATE;
    }
    offset = host_action_ack_append(record, (int32_t)sizeof(record), offset, prefix, (int32_t)sizeof(prefix) - 1);
    offset = host_action_ack_append(record, (int32_t)sizeof(record), offset, trace, 64);
    offset = host_action_ack_append(record, (int32_t)sizeof(record), offset, middle, (int32_t)sizeof(middle) - 1);
    offset = host_action_ack_append(record, (int32_t)sizeof(record), offset, workload, workload_length);
    offset = host_action_ack_append(record, (int32_t)sizeof(record), offset, suffix, (int32_t)sizeof(suffix) - 1);
    if (offset <= 0) {
        host_action_ack_state = -1;
        return TETRA_STATE;
    }
    fd = host_syscall6(SYS_OPENAT, AT_FDCWD, (long)path, O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC | O_NOFOLLOW, 0600, 0, 0);
    if (fd < 0) {
        host_action_ack_state = -1;
        return TETRA_STATE;
    }
    status = host_write_all((int32_t)fd, record, offset);
    if (status == TETRA_OK && host_syscall6(SYS_FSYNC, fd, 0, 0, 0, 0, 0) < 0) status = TETRA_STATE;
    if (host_syscall3(SYS_CLOSE, fd, 0, 0) < 0) status = TETRA_STATE;
    if (status != TETRA_OK) {
        host_syscall6(SYS_UNLINKAT, AT_FDCWD, (long)path, 0, 0, 0, 0);
        host_action_ack_state = -1;
        return status;
    }
    host_action_ack_state = 1;
    return TETRA_OK;
}

static int32_t host_action_channel_write_receipt(uint32_t sequence, uint32_t completion, uint64_t generation, const char *driver, int32_t driver_length) {
    uint8_t record[40 + 160];
    uint64_t monotonic_micros = host_monotonic_microseconds();
    int32_t index;
    if (host_action_channel_state != 1 || host_action_receipt_fd < 3 || sequence < 2 || sequence > 4096 ||
        completion < 1 || completion > 3 || generation == 0 || monotonic_micros == 0 || driver_length < 0 || driver_length > 160 ||
        (sequence == 2 && (!driver || driver_length == 0)) || (sequence != 2 && driver_length != 0)) return TETRA_STATE;
    host_put_u32(record, 0x52325354u);
    host_put_u32(record + 4, 1u);
    host_put_u32(record + 8, sequence);
    host_put_u32(record + 12, completion);
    host_put_u64(record + 16, generation);
    host_put_u64(record + 24, monotonic_micros);
    host_put_u32(record + 32, (uint32_t)driver_length);
    host_put_u32(record + 36, 0u);
    for (index = 0; index < driver_length; index++) record[40 + index] = (uint8_t)driver[index];
    if (host_write_all(host_action_receipt_fd, record, 40 + driver_length) != TETRA_OK) {
        host_action_channel_state = -1;
        return TETRA_STATE;
    }
    return TETRA_OK;
}

static int32_t host_action_channel_initialize(host_window *window) {
    static const char command_name[] = "TETRA_SURFACE2_ACTION_COMMAND_FD";
    static const char receipt_name[] = "TETRA_SURFACE2_ACTION_RECEIPT_FD";
    static const char trace_name[] = "TETRA_SURFACE2_ACTION_TRACE_SHA256";
    static const char workload_name[] = "TETRA_SURFACE2_WORKLOAD_ID";
    static const char driver[] = "surface-linux-host-action-channel-v1";
    int32_t env_bytes;
    const char *command;
    const char *receipt;
    const char *trace;
    const char *workload;
    int32_t workload_length;
    int32_t command_fd;
    int32_t receipt_fd;
    if (host_action_channel_state == 1 || host_action_channel_state == 2) return TETRA_OK;
    if (host_action_channel_state < 0 || !window || !window->active || window->present_count <= 0) return TETRA_STATE;
    env_bytes = host_read_environment();
    if (env_bytes < 0) {
        host_action_channel_state = -1;
        return TETRA_STATE;
    }
    command = host_environment_value(env_bytes, command_name, (int32_t)sizeof(command_name) - 1);
    receipt = host_environment_value(env_bytes, receipt_name, (int32_t)sizeof(receipt_name) - 1);
    trace = host_environment_value(env_bytes, trace_name, (int32_t)sizeof(trace_name) - 1);
    workload = host_environment_value(env_bytes, workload_name, (int32_t)sizeof(workload_name) - 1);
    if (!command && !receipt) {
        host_action_channel_state = 2;
        return TETRA_OK;
    }
    workload_length = host_cstr_len(workload, 129);
    command_fd = host_action_channel_parse_fd(command);
    receipt_fd = host_action_channel_parse_fd(receipt);
    if (!trace || !workload || !host_action_ack_valid_sha256(trace) || !host_action_ack_valid_identity(workload, workload_length) ||
        command_fd < 3 || receipt_fd < 3 || command_fd == receipt_fd) {
        host_action_channel_state = -1;
        return TETRA_STATE;
    }
    host_action_command_fd = command_fd;
    host_action_receipt_fd = receipt_fd;
    host_action_last_sequence = 2;
    host_action_pending_sequence = 0;
    host_action_pending_kind = 0;
    host_action_generation = 1;
    host_action_channel_state = 1;
    if (host_action_channel_write_receipt(2, 1, host_action_generation, driver, (int32_t)sizeof(driver) - 1) != TETRA_OK) return TETRA_STATE;
    return TETRA_OK;
}

static int32_t host_action_channel_complete_present(host_window *window) {
    uint32_t sequence;
    if (host_action_channel_state == 0 || host_action_channel_state == 2) return TETRA_OK;
    if (host_action_channel_state != 1 || !window || !window->active) return TETRA_STATE;
    if (host_action_pending_sequence == 0) return TETRA_OK;
    if (host_action_pending_kind == 5) return TETRA_STATE;
    sequence = host_action_pending_sequence;
    host_action_generation++;
    if (host_action_generation == 0 || host_action_channel_write_receipt(sequence, 2, host_action_generation, NULL, 0) != TETRA_OK) return TETRA_STATE;
    host_action_last_sequence = sequence;
    host_action_pending_sequence = 0;
    host_action_pending_kind = 0;
    return TETRA_OK;
}

static int32_t host_action_channel_complete_close(host_window *window) {
    uint32_t sequence;
    if (host_action_channel_state == 0 || host_action_channel_state == 2) return TETRA_OK;
    if (host_action_channel_state != 1 || !window || !window->active) return TETRA_STATE;
    if (host_action_pending_sequence == 0) return TETRA_OK;
    if (host_action_pending_kind != 5) return TETRA_STATE;
    sequence = host_action_pending_sequence;
    if (host_action_channel_write_receipt(sequence, 3, host_action_generation, NULL, 0) != TETRA_OK) return TETRA_STATE;
    host_action_last_sequence = sequence;
    host_action_pending_sequence = 0;
    host_action_pending_kind = 0;
    return TETRA_OK;
}

static int32_t host_read_exact(int32_t fd, uint8_t *bytes, int32_t count) {
    int32_t offset = 0;
    while (offset < count) {
        long read_count = host_syscall3(SYS_READ, fd, (long)(bytes + offset), count - offset);
        if (read_count <= 0 || read_count > count - offset) return TETRA_STATE;
        offset += (int32_t)read_count;
    }
    return TETRA_OK;
}

static int32_t host_read_line(int32_t fd, uint8_t *bytes, int32_t capacity) {
    int32_t count = 0;
    if (!bytes || capacity < 3) return -TETRA_INVALID;
    while (count < capacity - 1) {
        long result = host_syscall3(SYS_READ, fd, (long)(bytes + count), 1);
        if (result != 1) return -TETRA_STATE;
        count++;
        if (count >= 2 && bytes[count - 2] == '\r' && bytes[count - 1] == '\n') {
            bytes[count] = 0;
            return count;
        }
    }
    return -TETRA_CAPACITY;
}

static int32_t host_uid_decimal(uint32_t uid, uint8_t *out, int32_t capacity) {
    uint8_t reversed[16];
    int32_t count = 0;
    int32_t index;
    if (!out || capacity <= 0) return -TETRA_INVALID;
    do {
        if (count >= (int32_t)sizeof(reversed)) return -TETRA_CAPACITY;
        reversed[count++] = (uint8_t)('0' + uid % 10u);
        uid /= 10u;
    } while (uid > 0);
    if (count > capacity) return -TETRA_CAPACITY;
    for (index = 0; index < count; index++) out[index] = reversed[count - index - 1];
    return count;
}

static uint8_t host_hex_digit(uint8_t value) {
    return value < 10 ? (uint8_t)('0' + value) : (uint8_t)('a' + value - 10);
}

static int32_t host_dbus_auth_external(int32_t fd, uint32_t uid) {
    static const uint8_t prefix[] = {0,'A','U','T','H',' ','E','X','T','E','R','N','A','L',' '};
    static const uint8_t begin[] = {'B','E','G','I','N','\r','\n'};
    uint8_t decimal[16];
    uint8_t request[64];
    uint8_t response[256];
    int32_t decimal_len = host_uid_decimal(uid, decimal, (int32_t)sizeof(decimal));
    int32_t offset = 0;
    int32_t index;
    int32_t response_len;
    if (fd < 0 || decimal_len <= 0) return TETRA_INVALID;
    for (index = 0; index < (int32_t)sizeof(prefix); index++) request[offset++] = prefix[index];
    for (index = 0; index < decimal_len; index++) {
        request[offset++] = host_hex_digit((uint8_t)(decimal[index] >> 4));
        request[offset++] = host_hex_digit((uint8_t)(decimal[index] & 15));
    }
    request[offset++] = '\r'; request[offset++] = '\n';
    if (host_write_all(fd, request, offset) != TETRA_OK) return TETRA_STATE;
    response_len = host_read_line(fd, response, (int32_t)sizeof(response));
    if (response_len < 5 || response[0] != 'O' || response[1] != 'K' || response[2] != ' ') return TETRA_STATE;
    if (host_write_all(fd, begin, (int32_t)sizeof(begin)) != TETRA_OK) return TETRA_STATE;
    return TETRA_OK;
}

static int32_t host_align(int32_t value, int32_t alignment) {
    if (value < 0 || alignment <= 0 || value > 2147483647 - alignment + 1) return -1;
    return (value + alignment - 1) / alignment * alignment;
}

static int32_t host_dbus_append_field(uint8_t *message, int32_t capacity, int32_t offset, uint8_t code, uint8_t type, const char *value) {
    int32_t length = host_cstr_len(value, 1024);
    int32_t index;
    offset = host_align(offset, 8);
    if (!message || offset < 0 || length < 0 || offset > capacity - 8 || length > capacity - offset - 8) return -1;
    message[offset++] = code;
    message[offset++] = 1;
    message[offset++] = type;
    message[offset++] = 0;
    host_put_u32(message + offset, (uint32_t)length);
    offset += 4;
    for (index = 0; index < length; index++) message[offset + index] = (uint8_t)value[index];
    message[offset + length] = 0;
    offset += length + 1;
    return offset;
}

static int32_t host_dbus_append_field_u32(uint8_t *message, int32_t capacity, int32_t offset, uint8_t code, uint32_t value) {
    offset = host_align(offset, 8);
    if (!message || offset < 0 || offset > capacity - 8) return -1;
    message[offset++] = code; message[offset++] = 1; message[offset++] = 'u'; message[offset++] = 0;
    host_put_u32(message + offset, value);
    return offset + 4;
}

static int32_t host_dbus_append_signature_field(uint8_t *message, int32_t capacity, int32_t offset, const char *signature) {
    int32_t length = host_cstr_len(signature, 64);
    int32_t index;
    offset = host_align(offset, 8);
    if (!message || offset < 0 || length <= 0 || length > 63 || offset > capacity - length - 5) return -1;
    message[offset++] = 8; message[offset++] = 1; message[offset++] = 'g'; message[offset++] = 0;
    message[offset++] = (uint8_t)length;
    for (index = 0; index < length; index++) message[offset + index] = (uint8_t)signature[index];
    message[offset + length] = 0;
    return offset + length + 1;
}

static int32_t host_dbus_copy_string(char *out, int32_t capacity, const uint8_t *value, int32_t length) {
    int32_t index;
    if (!out || !value || capacity <= 0 || length < 0 || length >= capacity || value[length] != 0) return TETRA_INVALID;
    for (index = 0; index < length; index++) out[index] = (char)value[index];
    out[length] = 0;
    return TETRA_OK;
}

static int32_t host_dbus_read_frame(int32_t fd, uint8_t *message, int32_t capacity, host_dbus_frame *frame) {
    int32_t fields_length, fields_end, cursor, body_offset, body_length;
    if (fd < 0 || !message || capacity < 16 || !frame || host_read_exact(fd, message, 16) != TETRA_OK) return TETRA_STATE;
    if (message[0] != 'l' || message[1] < 1 || message[1] > 4 || message[3] != 1) return TETRA_INVALID;
    body_length = (int32_t)host_u32(message + 4);
    fields_length = (int32_t)host_u32(message + 12);
    body_offset = host_align(16 + fields_length, 8);
    if (body_length < 0 || fields_length < 0 || body_offset < 16 || body_offset > capacity - body_length) return TETRA_CAPACITY;
    if (host_read_exact(fd, message + 16, body_offset - 16 + body_length) != TETRA_OK) return TETRA_STATE;
    frame->type = message[1]; frame->serial = host_u32(message + 8); frame->reply_serial = 0;
    frame->body_offset = body_offset; frame->body_length = body_length;
    frame->sender[0] = 0; frame->path[0] = 0; frame->interface[0] = 0; frame->member[0] = 0;
    fields_end = 16 + fields_length;
    cursor = 16;
    while (cursor < fields_end) {
        uint8_t code, type;
        int32_t value_offset;
        cursor = host_align(cursor, 8);
        if (cursor < 0 || cursor > fields_end - 4 || message[cursor + 1] != 1 || message[cursor + 3] != 0) return TETRA_INVALID;
        code = message[cursor]; type = message[cursor + 2]; value_offset = cursor + 4;
        if (type == 'u') {
            if (value_offset > fields_end - 4) return TETRA_INVALID;
            if (code == 5) frame->reply_serial = host_u32(message + value_offset);
            cursor = value_offset + 4;
        } else if (type == 's' || type == 'o') {
            int32_t length;
            if (value_offset > fields_end - 4) return TETRA_INVALID;
            length = (int32_t)host_u32(message + value_offset); value_offset += 4;
            if (length < 0 || value_offset > fields_end - length - 1) return TETRA_INVALID;
            if (code == 1 && host_dbus_copy_string(frame->path, (int32_t)sizeof(frame->path), message + value_offset, length) != TETRA_OK) return TETRA_INVALID;
            if (code == 2 && host_dbus_copy_string(frame->interface, (int32_t)sizeof(frame->interface), message + value_offset, length) != TETRA_OK) return TETRA_INVALID;
            if (code == 3 && host_dbus_copy_string(frame->member, (int32_t)sizeof(frame->member), message + value_offset, length) != TETRA_OK) return TETRA_INVALID;
            if (code == 7 && host_dbus_copy_string(frame->sender, (int32_t)sizeof(frame->sender), message + value_offset, length) != TETRA_OK) return TETRA_INVALID;
            cursor = value_offset + length + 1;
        } else if (type == 'g') {
            int32_t length = message[value_offset];
            if (length < 0 || value_offset > fields_end - length - 2) return TETRA_INVALID;
            cursor = value_offset + length + 2;
        } else return TETRA_UNSUPPORTED;
    }
    return TETRA_OK;
}

static int32_t host_dbus_send_empty_reply(int32_t fd, const host_dbus_frame *call) {
    uint8_t message[256];
    int32_t offset = 16;
    int32_t fields_length;
    int32_t total;
    int32_t index;
    if (!call || call->serial == 0 || call->sender[0] == 0) return TETRA_INVALID;
    for (index = 0; index < (int32_t)sizeof(message); index++) message[index] = 0;
    offset = host_dbus_append_field_u32(message, (int32_t)sizeof(message), offset, 5, call->serial);
    offset = host_dbus_append_field(message, (int32_t)sizeof(message), offset, 6, 's', call->sender);
    if (offset < 0) return TETRA_CAPACITY;
    fields_length = offset - 16; total = host_align(offset, 8);
    message[0] = 'l'; message[1] = 2; message[3] = 1;
    host_put_u32(message + 8, host_atspi_serial++); host_put_u32(message + 12, (uint32_t)fields_length);
    return host_write_all(fd, message, total);
}

static int32_t host_dbus_send_error_reply(int32_t fd, const host_dbus_frame *call, const char *error_name) {
    uint8_t message[256];
    int32_t offset = 16;
    int32_t fields_length;
    int32_t total;
    int32_t index;
    if (!call || call->serial == 0 || call->sender[0] == 0 || !error_name) return TETRA_INVALID;
    for (index = 0; index < (int32_t)sizeof(message); index++) message[index] = 0;
    offset = host_dbus_append_field(message, (int32_t)sizeof(message), offset, 4, 's', error_name);
    offset = host_dbus_append_field_u32(message, (int32_t)sizeof(message), offset, 5, call->serial);
    offset = host_dbus_append_field(message, (int32_t)sizeof(message), offset, 6, 's', call->sender);
    if (offset < 0) return TETRA_CAPACITY;
    fields_length = offset - 16;
    total = host_align(offset, 8);
    if (total < 0) return TETRA_CAPACITY;
    message[0] = 'l'; message[1] = 3; message[3] = 1;
    host_put_u32(message + 8, host_atspi_serial++); host_put_u32(message + 12, (uint32_t)fields_length);
    return host_write_all(fd, message, total);
}

static int32_t host_dbus_send_reply(int32_t fd, const host_dbus_frame *call, const char *signature, const uint8_t *body, int32_t body_length) {
    uint8_t message[HOST_WIRE_BYTES];
    int32_t offset = 16;
    int32_t fields_length;
    int32_t body_offset;
    int32_t index;
    if (!call || call->serial == 0 || call->sender[0] == 0 || !signature || body_length < 0 || (body_length > 0 && !body)) return TETRA_INVALID;
    for (index = 0; index < HOST_WIRE_BYTES; index++) message[index] = 0;
    offset = host_dbus_append_field_u32(message, HOST_WIRE_BYTES, offset, 5, call->serial);
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 6, 's', call->sender);
    if (signature[0]) offset = host_dbus_append_signature_field(message, HOST_WIRE_BYTES, offset, signature);
    if (offset < 0) return TETRA_CAPACITY;
    fields_length = offset - 16; body_offset = host_align(offset, 8);
    if (body_offset < 0 || body_offset > HOST_WIRE_BYTES - body_length) return TETRA_CAPACITY;
    for (index = 0; index < body_length; index++) message[body_offset + index] = body[index];
    message[0] = 'l'; message[1] = 2; message[3] = 1;
    host_put_u32(message + 4, (uint32_t)body_length); host_put_u32(message + 8, host_atspi_serial++); host_put_u32(message + 12, (uint32_t)fields_length);
    return host_write_all(fd, message, body_offset + body_length);
}

static int32_t host_dbus_send_signal(int32_t fd, const char *path, const char *interface, const char *member, const char *signature, const uint8_t *body, int32_t body_length) {
    uint8_t message[HOST_WIRE_BYTES];
    int32_t offset = 16;
    int32_t fields_length;
    int32_t body_offset;
    int32_t index;
    if (fd < 0 || !path || !interface || !member || !signature || body_length < 0 || (body_length > 0 && !body)) return TETRA_INVALID;
    for (index = 0; index < HOST_WIRE_BYTES; index++) message[index] = 0;
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 1, 'o', path);
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 2, 's', interface);
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 3, 's', member);
    if (signature[0]) offset = host_dbus_append_signature_field(message, HOST_WIRE_BYTES, offset, signature);
    if (offset < 0) return TETRA_CAPACITY;
    fields_length = offset - 16;
    body_offset = host_align(offset, 8);
    if (body_offset < 0 || body_offset > HOST_WIRE_BYTES - body_length) return TETRA_CAPACITY;
    for (index = 0; index < body_length; index++) message[body_offset + index] = body[index];
    message[0] = 'l'; message[1] = 4; message[3] = 1;
    host_put_u32(message + 4, (uint32_t)body_length); host_put_u32(message + 8, host_atspi_serial++); host_put_u32(message + 12, (uint32_t)fields_length);
    return host_write_all(fd, message, body_offset + body_length);
}

static host_window *host_atspi_accessible_window(void) {
    int32_t index;
    for (index = 0; index < HOST_MAX_WINDOWS; index++)
        if (host_windows[index].active && host_windows[index].accessibility_bytes && host_windows[index].accessibility_nodes > 0) return &host_windows[index];
    return NULL;
}

static int32_t host_atspi_hex_value(char value) {
    if (value >= '0' && value <= '9') return value - '0';
    if (value >= 'a' && value <= 'f') return value - 'a' + 10;
    if (value >= 'A' && value <= 'F') return value - 'A' + 10;
    return -1;
}

static const uint8_t *host_atspi_record_for_path(host_window *window, const char *path, int32_t *record_index) {
    static const char prefix[] = "/org/a11y/atspi/accessible/k";
    uint32_t key_hi = 0, key_lo = 0;
    int32_t index;
    if (!window || !path || !record_index || !window->accessibility_bytes) return NULL;
    if (host_bytes_equal(path, "/org/a11y/atspi/accessible/root", 32)) {
        *record_index = 0;
        return window->accessibility_bytes + 32;
    }
    if (!host_bytes_equal(path, prefix, 28) || path[36] != '_' || path[45] != 0) return NULL;
    for (index = 0; index < 8; index++) {
        int32_t digit = host_atspi_hex_value(path[28 + index]);
        if (digit < 0) return NULL;
        key_hi = key_hi * 16u + (uint32_t)digit;
    }
    for (index = 0; index < 8; index++) {
        int32_t digit = host_atspi_hex_value(path[37 + index]);
        if (digit < 0) return NULL;
        key_lo = key_lo * 16u + (uint32_t)digit;
    }
    for (index = 0; index < window->accessibility_nodes; index++) {
        const uint8_t *record = window->accessibility_bytes + 32 + index * 96;
        if (host_u32(record) == key_hi && host_u32(record + 4) == key_lo) {
            *record_index = index;
            return record;
        }
    }
    return NULL;
}

static int32_t host_atspi_child_count(host_window *window, const uint8_t *parent) {
    int32_t count = 0, index;
    uint32_t hi, lo;
    if (!window || !parent) return 0;
    hi = host_u32(parent); lo = host_u32(parent + 4);
    for (index = 0; index < window->accessibility_nodes; index++) {
        const uint8_t *record = window->accessibility_bytes + 32 + index * 96;
        if (host_u32(record + 8) == hi && host_u32(record + 12) == lo) count++;
    }
    return count;
}

static int32_t host_atspi_index_in_parent(host_window *window, const uint8_t *record, int32_t record_index) {
    uint32_t parent_hi, parent_lo;
    int32_t index, sibling = 0;
    if (!window || !record || record_index <= 0) return -1;
    parent_hi = host_u32(record + 8); parent_lo = host_u32(record + 12);
    if (parent_hi == 0xffffffffu && parent_lo == 0xffffffffu) return -1;
    for (index = 0; index < window->accessibility_nodes; index++) {
        const uint8_t *candidate = window->accessibility_bytes + 32 + index * 96;
        if (host_u32(candidate + 8) == parent_hi && host_u32(candidate + 12) == parent_lo) {
            if (index == record_index) return sibling;
            sibling++;
        }
    }
    return -1;
}

static int32_t host_atspi_record_path(const uint8_t *record, int32_t record_index, char *out, int32_t capacity) {
    static const char root[] = "/org/a11y/atspi/accessible/root";
    static const char prefix[] = "/org/a11y/atspi/accessible/k";
    uint32_t hi, lo;
    int32_t index;
    if (!record || !out) return TETRA_INVALID;
    if (record_index == 0) {
        if (capacity < (int32_t)sizeof(root)) return TETRA_CAPACITY;
        for (index = 0; index < (int32_t)sizeof(root); index++) out[index] = root[index];
        return TETRA_OK;
    }
    if (capacity < 46) return TETRA_CAPACITY;
    for (index = 0; index < 28; index++) out[index] = prefix[index];
    hi = host_u32(record); lo = host_u32(record + 4);
    for (index = 0; index < 8; index++) out[28 + index] = (char)host_hex_digit((uint8_t)(hi >> (28 - index * 4) & 15u));
    out[36] = '_';
    for (index = 0; index < 8; index++) out[37 + index] = (char)host_hex_digit((uint8_t)(lo >> (28 - index * 4) & 15u));
    out[45] = 0;
    return TETRA_OK;
}

static int32_t host_atspi_append_event_body(uint8_t *body, int32_t capacity, const char *detail, int32_t detail1) {
    int32_t offset;
    int32_t aligned;
    if (!body || capacity < 32 || !detail) return -1;
    offset = host_dbus_append_body_string(body, capacity, 0, detail);
    aligned = host_align(offset, 4);
    if (aligned < 0 || aligned > capacity - 8) return -1;
    while (offset < aligned) body[offset++] = 0;
    host_put_u32(body + offset, (uint32_t)detail1); offset += 4;
    host_put_u32(body + offset, 0u); offset += 4;
    if (offset > capacity - 3) return -1;
    body[offset++] = 1; body[offset++] = 's'; body[offset++] = 0;
    aligned = host_align(offset, 4);
    if (aligned < 0 || aligned > capacity) return -1;
    while (offset < aligned) body[offset++] = 0;
    offset = host_dbus_append_body_string(body, capacity, offset, "");
    aligned = host_align(offset, 4);
    if (aligned < 0 || aligned > capacity - 4) return -1;
    while (offset < aligned) body[offset++] = 0;
    host_put_u32(body + offset, 0u); offset += 4;
    aligned = host_align(offset, 8);
    if (aligned < 0 || aligned > capacity) return -1;
    while (offset < aligned) body[offset++] = 0;
    return offset;
}

static int32_t host_atspi_emit_event(host_window *window, const uint8_t *record, int32_t record_index, const char *interface, const char *member, const char *detail, int32_t detail1) {
    uint8_t body[128];
    char path[64];
    int32_t body_length;
    if (host_atspi_fd < 0 || !window || !record || record_index < 0 || record_index >= window->accessibility_nodes || !interface || !member || !detail) return TETRA_INVALID;
    if (host_atspi_record_path(record, record_index, path, (int32_t)sizeof(path)) != TETRA_OK) return TETRA_INVALID;
    body_length = host_atspi_append_event_body(body, (int32_t)sizeof(body), detail, detail1);
    if (body_length < 0) return TETRA_CAPACITY;
    return host_dbus_send_signal(host_atspi_fd, path, interface, member, "siiva{sv}", body, body_length);
}

static const uint8_t *host_atspi_record_for_key(host_window *window, uint32_t hi, uint32_t lo, int32_t *record_index) {
    int32_t index;
    if (!window || !record_index) return NULL;
    for (index = 0; index < window->accessibility_nodes; index++) {
        const uint8_t *record = window->accessibility_bytes + 32 + index * 96;
        if (host_u32(record) == hi && host_u32(record + 4) == lo) {
            *record_index = index;
            return record;
        }
    }
    return NULL;
}

static const uint8_t *host_atspi_focused_record(host_window *window, int32_t *record_index) {
    int32_t index;
    if (!window || !record_index || !window->accessibility_bytes) return NULL;
    for (index = 0; index < window->accessibility_nodes; index++) {
        const uint8_t *record = window->accessibility_bytes + 32 + index * 96;
        if ((host_u32(record + 20) & 32u) != 0u) {
            *record_index = index;
            return record;
        }
    }
    return NULL;
}

static int32_t host_atspi_sync_accessibility_focus(host_window *window) {
    const uint8_t *root;
    const uint8_t *focused;
    const uint8_t *previous;
    int32_t focused_index = -1;
    int32_t previous_index = -1;
    int32_t status;
    if (!window) return TETRA_INVALID;
    if (host_atspi_fd < 0 || !host_atspi_embedded || !window->atspi_observed || !window->accessibility_bytes || window->accessibility_nodes <= 0) return TETRA_OK;
    root = window->accessibility_bytes + 32;
    if (!window->keyboard_focused) {
        if (window->atspi_focus_announced) {
            previous = host_atspi_record_for_key(window, window->atspi_focus_hi, window->atspi_focus_lo, &previous_index);
            if (previous) {
                status = host_atspi_emit_event(window, previous, previous_index, "org.a11y.atspi.Event.Object", "StateChanged", "focused", 0);
                if (status != TETRA_OK) return status;
            }
            window->atspi_focus_announced = 0;
        }
        if (window->atspi_active_announced) {
            status = host_atspi_emit_event(window, root, 0, "org.a11y.atspi.Event.Window", "Deactivate", "", 0);
            if (status != TETRA_OK) return status;
            window->atspi_active_announced = 0;
        }
        return TETRA_OK;
    }
    if (!window->atspi_active_announced) {
        status = host_atspi_emit_event(window, root, 0, "org.a11y.atspi.Event.Window", "Activate", "", 0);
        if (status != TETRA_OK) return status;
        window->atspi_active_announced = 1;
    }
    focused = host_atspi_focused_record(window, &focused_index);
    if (window->atspi_focus_announced && (!focused || host_u32(focused) != window->atspi_focus_hi || host_u32(focused + 4) != window->atspi_focus_lo)) {
        previous = host_atspi_record_for_key(window, window->atspi_focus_hi, window->atspi_focus_lo, &previous_index);
        if (previous) {
            status = host_atspi_emit_event(window, previous, previous_index, "org.a11y.atspi.Event.Object", "StateChanged", "focused", 0);
            if (status != TETRA_OK) return status;
        }
        window->atspi_focus_announced = 0;
    }
    if (focused && !window->atspi_focus_announced) {
        status = host_atspi_emit_event(window, focused, focused_index, "org.a11y.atspi.Event.Object", "StateChanged", "focused", 1);
        if (status != TETRA_OK) return status;
        window->atspi_focus_hi = host_u32(focused);
        window->atspi_focus_lo = host_u32(focused + 4);
        window->atspi_focus_announced = 1;
    }
    return TETRA_OK;
}

static int32_t host_atspi_observe_sender(host_window *window, const char *sender) {
    if (!window || !sender) return TETRA_INVALID;
    if (!host_atspi_observable_sender(sender)) return TETRA_OK;
    window->atspi_observed = 1;
    return host_atspi_sync_accessibility_focus(window);
}

static const uint8_t *host_atspi_child_at(host_window *window, const uint8_t *parent, int32_t child_index, int32_t *record_index) {
    uint32_t hi, lo;
    int32_t index, sibling = 0;
    if (!window || !parent || !record_index || child_index < 0) return NULL;
    hi = host_u32(parent); lo = host_u32(parent + 4);
    for (index = 0; index < window->accessibility_nodes; index++) {
        const uint8_t *record = window->accessibility_bytes + 32 + index * 96;
        if (host_u32(record + 8) == hi && host_u32(record + 12) == lo) {
            if (sibling == child_index) { *record_index = index; return record; }
            sibling++;
        }
    }
    return NULL;
}

static int32_t host_atspi_append_named_reference(uint8_t *body, int32_t capacity, int32_t offset, const char *name, const char *path) {
    if (!body || !name || !path || capacity <= 0) return -1;
    offset = host_dbus_append_body_string(body, capacity, offset, name);
    if (offset < 0) return -1;
    return host_dbus_append_body_string(body, capacity, offset, path);
}

static int32_t host_atspi_append_reference(uint8_t *body, int32_t capacity, int32_t offset, const uint8_t *record, int32_t record_index) {
    char path[64];
    const char *name = host_atspi_unique_name;
    if (!body || capacity <= 0) return -1;
    if (!record) {
        static const char null_path[] = "/org/a11y/atspi/null";
        int32_t index;
        name = "";
        for (index = 0; index < (int32_t)sizeof(null_path); index++) path[index] = null_path[index];
    } else if (host_atspi_record_path(record, record_index, path, (int32_t)sizeof(path)) != TETRA_OK) return -1;
    return host_atspi_append_named_reference(body, capacity, offset, name, path);
}

static int32_t host_atspi_append_interfaces_at(uint8_t *body, int32_t capacity, int32_t offset, const uint8_t *record, int32_t record_index) {
    int32_t array_length_offset, array_start;
    offset = host_align(offset, 4);
    if (!body || offset < 0 || offset > capacity - 4 || !record) return -1;
    array_length_offset = offset;
    host_put_u32(body + offset, 0u);
    offset += 4;
    array_start = offset;
    offset = host_dbus_append_body_string(body, capacity, offset, "org.a11y.atspi.Accessible");
    offset = host_dbus_append_body_string(body, capacity, offset, "org.a11y.atspi.Component");
    if (record_index == 0) offset = host_dbus_append_body_string(body, capacity, offset, "org.a11y.atspi.Application");
    if (host_u32(record + 24) != 0u) offset = host_dbus_append_body_string(body, capacity, offset, "org.a11y.atspi.Action");
    if (offset < 0) return -1;
    host_put_u32(body + array_length_offset, (uint32_t)(offset - array_start));
    return offset;
}

static int32_t host_atspi_append_interfaces(uint8_t *body, int32_t capacity, const uint8_t *record, int32_t record_index) {
    return host_atspi_append_interfaces_at(body, capacity, 0, record, record_index);
}

static void host_atspi_state_set(uint32_t *low, uint32_t *high, int32_t state) {
    if (state < 0 || state >= 64) return;
    if (state < 32) *low |= 1u << state;
    else *high |= 1u << (state - 32);
}

static uint32_t host_atspi_role(uint32_t role) {
    if (role == 1u) return 75u;
    if (role == 2u) return 63u;
    if (role == 3u) return 110u;
    if (role == 4u) return 65u;
    if (role == 5u) return 38u;
    if (role == 6u) return 99u;
    if (role == 7u) return 43u;
    if (role == 8u) return 79u;
    if (role == 9u) return 11u;
    if (role == 10u) return 33u;
    if (role == 11u) return 16u;
    if (role == 12u) return 42u;
    if (role == 13u) return 54u;
    if (role == 14u) return 64u;
    if (role == 15u) return 55u;
    if (role == 16u) return 31u;
    if (role == 17u) return 2u;
    if (role == 0u) return 0u;
    return 67u;
}

static int32_t host_atspi_append_state_at(uint8_t *body, int32_t capacity, int32_t offset, host_window *window, const uint8_t *record, int32_t record_index) {
    uint32_t low = 0, high = 0, flags;
    offset = host_align(offset, 4);
    if (!body || offset < 0 || offset > capacity - 12 || !record) return -1;
    flags = host_u32(record + 20);
    if ((flags & 1u) == 0u) {
        host_atspi_state_set(&low, &high, 25);
        host_atspi_state_set(&low, &high, 30);
    }
    if ((flags & 2u) == 0u) {
        host_atspi_state_set(&low, &high, 8);
        host_atspi_state_set(&low, &high, 24);
    }
    if (host_u32(record + 24) != 0u) host_atspi_state_set(&low, &high, 11);
    if (flags & 4u) host_atspi_state_set(&low, &high, 23);
    if (flags & 8u) host_atspi_state_set(&low, &high, 36);
    if (flags & 16u) host_atspi_state_set(&low, &high, 3);
    if (flags & 32u) host_atspi_state_set(&low, &high, 12);
    if (window && record_index == 0 && window->keyboard_focused) host_atspi_state_set(&low, &high, 1);
    host_put_u32(body + offset, 8u); host_put_u32(body + offset + 4, low); host_put_u32(body + offset + 8, high);
    return offset + 12;
}

static int32_t host_atspi_append_state(uint8_t *body, int32_t capacity, host_window *window, const uint8_t *record, int32_t record_index) {
    return host_atspi_append_state_at(body, capacity, 0, window, record, record_index);
}

static int32_t host_atspi_append_children_at(uint8_t *body, int32_t capacity, int32_t offset, host_window *window, const uint8_t *parent) {
    uint32_t hi, lo;
    int32_t index, array_length_offset, array_start;
    offset = host_align(offset, 4);
    if (!body || offset < 0 || offset > capacity - 4 || !window || !parent) return -1;
    array_length_offset = offset;
    host_put_u32(body + offset, 0u);
    offset += 4;
    array_start = host_align(offset, 8);
    if (array_start < 0 || array_start > capacity) return -1;
    while (offset < array_start) body[offset++] = 0;
    hi = host_u32(parent); lo = host_u32(parent + 4);
    for (index = 0; index < window->accessibility_nodes; index++) {
        const uint8_t *record = window->accessibility_bytes + 32 + index * 96;
        if (host_u32(record + 8) == hi && host_u32(record + 12) == lo) {
            int32_t aligned = host_align(offset, 8);
            while (offset < aligned && offset < capacity) body[offset++] = 0;
            offset = host_atspi_append_reference(body, capacity, offset, record, index);
            if (offset < 0) return -1;
        }
    }
    host_put_u32(body + array_length_offset, (uint32_t)(offset - array_start));
    return offset;
}

static int32_t host_atspi_append_children(uint8_t *body, int32_t capacity, host_window *window, const uint8_t *parent) {
    return host_atspi_append_children_at(body, capacity, 0, window, parent);
}

static int32_t host_atspi_append_relation(uint8_t *body, int32_t capacity, int32_t offset, uint32_t relation, host_window *window, uint32_t hi, uint32_t lo) {
    const uint8_t *target;
    int32_t target_index, aligned, array_length_offset, array_start;
    if (hi == 0xffffffffu && lo == 0xffffffffu) return offset;
    target = host_atspi_record_for_key(window, hi, lo, &target_index);
    if (!target) return -1;
    aligned = host_align(offset, 8);
    while (offset < aligned && offset < capacity) body[offset++] = 0;
    if (offset > capacity - 8) return -1;
    host_put_u32(body + offset, relation); offset += 4;
    array_length_offset = offset; host_put_u32(body + offset, 0u); offset += 4;
    array_start = offset;
    offset = host_atspi_append_reference(body, capacity, offset, target, target_index);
    if (offset < 0) return -1;
    host_put_u32(body + array_length_offset, (uint32_t)(offset - array_start));
    return offset;
}

static int32_t host_atspi_append_relations(uint8_t *body, int32_t capacity, host_window *window, const uint8_t *record) {
    int32_t offset = 8, index;
    if (!body || capacity < 8 || !window || !record) return -1;
    for (index = 0; index < 8; index++) body[index] = 0;
    offset = host_atspi_append_relation(body, capacity, offset, 2u, window, host_u32(record + 68), host_u32(record + 72));
    if (offset < 0) return -1;
    offset = host_atspi_append_relation(body, capacity, offset, 18u, window, host_u32(record + 76), host_u32(record + 80));
    if (offset < 0) return -1;
    host_put_u32(body, (uint32_t)(offset - 8));
    return offset;
}

static int32_t host_atspi_append_record_text(uint8_t *body, int32_t capacity, int32_t offset, host_window *window, const uint8_t *record, int32_t field) {
    int32_t text_offset, text_length, start, length, index;
    offset = host_align(offset, 4);
    if (!window || !record || !body || offset < 0 || offset > capacity - 5) return -1;
    text_offset = (int32_t)host_u32(window->accessibility_bytes + 20);
    text_length = (int32_t)host_u32(window->accessibility_bytes + 24);
    start = (int32_t)host_u32(record + field); length = (int32_t)host_u32(record + field + 4);
    if (start == -1) { start = 0; length = 0; }
    if (start < 0 || length < 0 || start > text_length - length || length > capacity - offset - 5) return -1;
    host_put_u32(body + offset, (uint32_t)length);
    for (index = 0; index < length; index++) body[offset + 4 + index] = window->accessibility_bytes[text_offset + start + index];
    body[offset + 4 + length] = 0;
    return offset + 5 + length;
}

static int32_t host_atspi_record_text(host_window *window, const uint8_t *record, int32_t field, uint8_t *body, int32_t capacity) {
    return host_atspi_append_record_text(body, capacity, 0, window, record, field);
}

static int32_t host_atspi_append_cache_root(uint8_t *body, int32_t capacity, host_window *window) {
    const uint8_t *root;
    int32_t offset = 8, aligned;
    if (!body || capacity < 8 || !window || !window->accessibility_bytes || window->accessibility_nodes <= 0 ||
        host_atspi_registry_name[0] != ':' || host_atspi_registry_path[0] != '/') return -1;
    root = window->accessibility_bytes + 32;
    for (aligned = 0; aligned < 8; aligned++) body[aligned] = 0;
    offset = host_atspi_append_reference(body, capacity, offset, root, 0);
    aligned = host_align(offset, 8);
    while (offset >= 0 && offset < aligned && offset < capacity) body[offset++] = 0;
    offset = host_atspi_append_reference(body, capacity, offset, root, 0);
    aligned = host_align(offset, 8);
    while (offset >= 0 && offset < aligned && offset < capacity) body[offset++] = 0;
    offset = host_atspi_append_named_reference(body, capacity, offset, host_atspi_registry_name, host_atspi_registry_path);
    offset = host_atspi_append_children_at(body, capacity, offset, window, root);
    offset = host_atspi_append_interfaces_at(body, capacity, offset, root, 0);
    offset = host_atspi_append_record_text(body, capacity, offset, window, root, 28);
    aligned = host_align(offset, 4);
    while (offset >= 0 && offset < aligned && offset < capacity) body[offset++] = 0;
    if (offset < 0 || offset > capacity - 4) return -1;
    host_put_u32(body + offset, host_atspi_role(host_u32(root + 16)));
    offset += 4;
    offset = host_atspi_append_record_text(body, capacity, offset, window, root, 36);
    offset = host_atspi_append_state_at(body, capacity, offset, window, root, 0);
    if (offset < 0) return -1;
    host_put_u32(body, (uint32_t)(offset - 8));
    return offset;
}

static int32_t host_atspi_dispatch_once(void) {
    uint8_t message[HOST_WIRE_BYTES];
    uint8_t body[1024];
    host_dbus_frame frame;
    host_window *window;
    const uint8_t *record;
    int32_t record_index;
    int32_t status;
    if (host_atspi_fd < 0) return TETRA_STATE;
    status = host_dbus_read_frame(host_atspi_fd, message, HOST_WIRE_BYTES, &frame);
    if (status != TETRA_OK) return status;
    if (frame.type != 1) return TETRA_OK;
    window = host_atspi_accessible_window();
    if (window && window->atspi_observed) {
        status = host_atspi_sync_accessibility_focus(window);
        if (status != TETRA_OK) return status;
    }
    if (host_bytes_equal(frame.interface, "org.freedesktop.DBus.Peer", 25) && host_bytes_equal(frame.member, "Ping", 4))
        return host_dbus_send_empty_reply(host_atspi_fd, &frame);
    if (host_bytes_equal(frame.path, "/org/a11y/atspi/cache", 22) &&
        host_bytes_equal(frame.interface, "org.a11y.atspi.Cache", 21) && host_bytes_equal(frame.member, "GetItems", 9)) {
        int32_t body_length;
        body_length = host_atspi_append_cache_root(body, (int32_t)sizeof(body), window);
        if (body_length < 0) return host_dbus_send_error_reply(host_atspi_fd, &frame, "org.freedesktop.DBus.Error.LimitsExceeded");
        status = host_atspi_observe_sender(window, frame.sender);
        if (status != TETRA_OK) return status;
        return host_dbus_send_reply(host_atspi_fd, &frame, "a((so)(so)(so)a(so)assusau)", body, body_length);
    }
    record = host_atspi_record_for_path(window, frame.path, &record_index);
    if (!record) return host_dbus_send_error_reply(host_atspi_fd, &frame, "org.freedesktop.DBus.Error.UnknownMethod");
    status = host_atspi_observe_sender(window, frame.sender);
    if (status != TETRA_OK) return status;
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Accessible", 26) && host_bytes_equal(frame.member, "GetRole", 7)) {
        host_put_u32(body, host_atspi_role(host_u32(record + 16)));
        return host_dbus_send_reply(host_atspi_fd, &frame, "u", body, 4);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Accessible", 26) && host_bytes_equal(frame.member, "GetIndexInParent", 16)) {
        host_put_u32(body, (uint32_t)host_atspi_index_in_parent(window, record, record_index));
        return host_dbus_send_reply(host_atspi_fd, &frame, "i", body, 4);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Accessible", 26) && host_bytes_equal(frame.member, "GetChildAtIndex", 15)) {
        const uint8_t *child;
        int32_t child_index, child_record_index, body_length;
        if (frame.body_length < 4) return TETRA_INVALID;
        child_index = (int32_t)host_u32(message + frame.body_offset);
        child = host_atspi_child_at(window, record, child_index, &child_record_index);
        if (!child) return TETRA_UNSUPPORTED;
        body_length = host_atspi_append_reference(body, (int32_t)sizeof(body), 0, child, child_record_index);
        if (body_length < 0) return TETRA_CAPACITY;
        return host_dbus_send_reply(host_atspi_fd, &frame, "(so)", body, body_length);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Accessible", 26) && host_bytes_equal(frame.member, "GetApplication", 14)) {
        int32_t body_length = host_atspi_append_reference(body, (int32_t)sizeof(body), 0, window->accessibility_bytes + 32, 0);
        if (body_length < 0) return TETRA_CAPACITY;
        return host_dbus_send_reply(host_atspi_fd, &frame, "(so)", body, body_length);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Accessible", 26) && host_bytes_equal(frame.member, "GetInterfaces", 13)) {
        int32_t body_length = host_atspi_append_interfaces(body, (int32_t)sizeof(body), record, record_index);
        if (body_length < 0) return TETRA_CAPACITY;
        return host_dbus_send_reply(host_atspi_fd, &frame, "as", body, body_length);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Accessible", 26) && host_bytes_equal(frame.member, "GetState", 8)) {
        int32_t body_length = host_atspi_append_state(body, (int32_t)sizeof(body), window, record, record_index);
        if (body_length < 0) return TETRA_CAPACITY;
        return host_dbus_send_reply(host_atspi_fd, &frame, "au", body, body_length);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Accessible", 26) && host_bytes_equal(frame.member, "GetChildren", 11)) {
        int32_t body_length = host_atspi_append_children(body, (int32_t)sizeof(body), window, record);
        if (body_length < 0) return TETRA_CAPACITY;
        return host_dbus_send_reply(host_atspi_fd, &frame, "a(so)", body, body_length);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Accessible", 26) && host_bytes_equal(frame.member, "GetRelationSet", 14)) {
        int32_t body_length = host_atspi_append_relations(body, (int32_t)sizeof(body), window, record);
        if (body_length < 0) return TETRA_CAPACITY;
        return host_dbus_send_reply(host_atspi_fd, &frame, "a(ua(so))", body, body_length);
    }
    if (record_index == 0 && host_bytes_equal(frame.interface, "org.a11y.atspi.Application", 27) && host_bytes_equal(frame.member, "GetLocale", 9)) {
        int32_t body_length = host_dbus_append_body_string(body, (int32_t)sizeof(body), 0, "");
        if (body_length < 0) return TETRA_CAPACITY;
        return host_dbus_send_reply(host_atspi_fd, &frame, "s", body, body_length);
    }
    if (record_index == 0 && host_bytes_equal(frame.interface, "org.a11y.atspi.Application", 27) && host_bytes_equal(frame.member, "GetApplicationBusAddress", 24)) {
        return host_dbus_send_error_reply(host_atspi_fd, &frame, "org.freedesktop.DBus.Error.UnknownMethod");
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Component", 25) && host_bytes_equal(frame.member, "GetExtents", 10)) {
        host_put_u32(body, host_u32(record + 52) / 64); host_put_u32(body + 4, host_u32(record + 56) / 64);
        host_put_u32(body + 8, host_u32(record + 60) / 64); host_put_u32(body + 12, host_u32(record + 64) / 64);
        return host_dbus_send_reply(host_atspi_fd, &frame, "(iiii)", body, 16);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Component", 25) && host_bytes_equal(frame.member, "Contains", 8)) {
        int32_t x, y, left, top, right, bottom;
        if (frame.body_length < 12) return TETRA_INVALID;
        x = (int32_t)host_u32(message + frame.body_offset); y = (int32_t)host_u32(message + frame.body_offset + 4);
        left = (int32_t)host_u32(record + 52) / 64; top = (int32_t)host_u32(record + 56) / 64;
        right = left + (int32_t)host_u32(record + 60) / 64; bottom = top + (int32_t)host_u32(record + 64) / 64;
        host_put_u32(body, x >= left && y >= top && x < right && y < bottom ? 1u : 0u);
        return host_dbus_send_reply(host_atspi_fd, &frame, "b", body, 4);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Component", 25) && host_bytes_equal(frame.member, "GetPosition", 11)) {
        host_put_u32(body, host_u32(record + 52) / 64); host_put_u32(body + 4, host_u32(record + 56) / 64);
        return host_dbus_send_reply(host_atspi_fd, &frame, "ii", body, 8);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Component", 25) && host_bytes_equal(frame.member, "GetSize", 7)) {
        host_put_u32(body, host_u32(record + 60) / 64); host_put_u32(body + 4, host_u32(record + 64) / 64);
        return host_dbus_send_reply(host_atspi_fd, &frame, "ii", body, 8);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Component", 25) && host_bytes_equal(frame.member, "GetLayer", 8)) {
        host_put_u32(body, record_index == 0 ? 7u : 3u);
        return host_dbus_send_reply(host_atspi_fd, &frame, "u", body, 4);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Component", 25) && host_bytes_equal(frame.member, "GetAlpha", 8)) {
        int32_t index;
        for (index = 0; index < 6; index++) body[index] = 0;
        body[6] = 0xf0; body[7] = 0x3f;
        return host_dbus_send_reply(host_atspi_fd, &frame, "d", body, 8);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Component", 25) && host_bytes_equal(frame.member, "GrabFocus", 9)) {
        int32_t focus_order = (int32_t)host_u32(record + 84);
        if (focus_order < 0 || (host_u32(record + 20) & 3u) != 0u) return TETRA_UNSUPPORTED;
        if (host_queue_accessibility_event(window, record, 21) != TETRA_OK) return TETRA_CAPACITY;
        host_put_u32(body, 1u);
        return host_dbus_send_reply(host_atspi_fd, &frame, "b", body, 4);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Action", 22) &&
        (host_bytes_equal(frame.member, "GetName", 7) || host_bytes_equal(frame.member, "GetLocalizedName", 16) || host_bytes_equal(frame.member, "GetKeyBinding", 13))) {
        int32_t action_index, body_length;
        const char *value = "activate";
        if (frame.body_length < 4) return TETRA_INVALID;
        action_index = (int32_t)host_u32(message + frame.body_offset);
        if (action_index != 0 || host_u32(record + 24) == 0u) return TETRA_UNSUPPORTED;
        if (host_bytes_equal(frame.member, "GetKeyBinding", 13)) value = "";
        body_length = host_dbus_append_body_string(body, (int32_t)sizeof(body), 0, value);
        if (body_length < 0) return TETRA_CAPACITY;
        return host_dbus_send_reply(host_atspi_fd, &frame, "s", body, body_length);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Action", 22) && host_bytes_equal(frame.member, "GetDescription", 14)) {
        int32_t action_index, body_length;
        if (frame.body_length < 4) return TETRA_INVALID;
        action_index = (int32_t)host_u32(message + frame.body_offset);
        if (action_index != 0 || host_u32(record + 24) == 0u) return TETRA_UNSUPPORTED;
        body_length = host_atspi_record_text(window, record, 36, body, (int32_t)sizeof(body));
        if (body_length < 0) return TETRA_INVALID;
        return host_dbus_send_reply(host_atspi_fd, &frame, "s", body, body_length);
    }
    if (host_bytes_equal(frame.interface, "org.a11y.atspi.Action", 22) && host_bytes_equal(frame.member, "DoAction", 8)) {
        int32_t action_index;
        if (frame.body_length < 4) return TETRA_INVALID;
        action_index = (int32_t)host_u32(message + frame.body_offset);
        if (action_index != 0 || host_u32(record + 24) == 0u || (host_u32(record + 20) & 3u) != 0u) return TETRA_UNSUPPORTED;
        if (host_queue_accessibility_event(window, record, 19) != TETRA_OK) return TETRA_CAPACITY;
        host_put_u32(body, 1u);
        return host_dbus_send_reply(host_atspi_fd, &frame, "b", body, 4);
    }
    if (host_bytes_equal(frame.interface, "org.freedesktop.DBus.Properties", 31) && host_bytes_equal(frame.member, "Get", 3)) {
        int32_t cursor = frame.body_offset;
        int32_t end = frame.body_offset + frame.body_length;
        char requested_interface[96];
        char property[64];
        int32_t value_length;
        if (host_dbus_parse_body_string(message, end, cursor, requested_interface, (int32_t)sizeof(requested_interface), &cursor) != TETRA_OK ||
            host_dbus_parse_body_string(message, end, cursor, property, (int32_t)sizeof(property), &cursor) != TETRA_OK) return TETRA_INVALID;
        if (host_bytes_equal(property, "Name", 4)) {
            body[0] = 1; body[1] = 's'; body[2] = 0; body[3] = 0;
            value_length = host_atspi_record_text(window, record, 28, body + 4, (int32_t)sizeof(body) - 4);
            if (value_length < 0) return TETRA_INVALID;
            return host_dbus_send_reply(host_atspi_fd, &frame, "v", body, 4 + value_length);
        }
        if (host_bytes_equal(property, "ChildCount", 10)) {
            body[0] = 1; body[1] = 'i'; body[2] = 0; body[3] = 0;
            host_put_u32(body + 4, (uint32_t)host_atspi_child_count(window, record));
            return host_dbus_send_reply(host_atspi_fd, &frame, "v", body, 8);
        }
        if (host_bytes_equal(property, "Parent", 6)) {
            const uint8_t *parent = NULL;
            int32_t parent_index = -1;
            int32_t reference_length;
            body[0] = 4; body[1] = '('; body[2] = 's'; body[3] = 'o'; body[4] = ')'; body[5] = 0; body[6] = 0; body[7] = 0;
            if (record_index > 0) parent = host_atspi_record_for_key(window, host_u32(record + 8), host_u32(record + 12), &parent_index);
            reference_length = host_atspi_append_reference(body, (int32_t)sizeof(body), 8, parent, parent_index);
            if (reference_length < 0) return TETRA_CAPACITY;
            return host_dbus_send_reply(host_atspi_fd, &frame, "v", body, reference_length);
        }
        if (host_bytes_equal(property, "NActions", 8)) {
            body[0] = 1; body[1] = 'i'; body[2] = 0; body[3] = 0;
            host_put_u32(body + 4, host_u32(record + 24) != 0u ? 1u : 0u);
            return host_dbus_send_reply(host_atspi_fd, &frame, "v", body, 8);
        }
        if (record_index == 0 && (host_bytes_equal(property, "ToolkitName", 11) || host_bytes_equal(property, "Version", 7) ||
            host_bytes_equal(property, "ToolkitVersion", 15) || host_bytes_equal(property, "AtspiVersion", 13))) {
            const char *value = "2";
            int32_t value_length;
            if (host_bytes_equal(property, "ToolkitName", 11)) value = "Tetra Surface";
            else if (host_bytes_equal(property, "AtspiVersion", 13)) value = "2.1";
            body[0] = 1; body[1] = 's'; body[2] = 0; body[3] = 0;
            value_length = host_dbus_append_body_string(body, (int32_t)sizeof(body), 4, value);
            if (value_length < 0) return TETRA_CAPACITY;
            return host_dbus_send_reply(host_atspi_fd, &frame, "v", body, value_length);
        }
        if (record_index == 0 && host_bytes_equal(property, "InterfaceVersion", 16)) {
            body[0] = 1; body[1] = 'u'; body[2] = 0; body[3] = 0; host_put_u32(body + 4, 1u);
            return host_dbus_send_reply(host_atspi_fd, &frame, "v", body, 8);
        }
        if (record_index == 0 && host_bytes_equal(property, "Id", 3)) {
            body[0] = 1; body[1] = 'i'; body[2] = 0; body[3] = 0; host_put_u32(body + 4, (uint32_t)host_atspi_application_id);
            return host_dbus_send_reply(host_atspi_fd, &frame, "v", body, 8);
        }
    }
    return host_dbus_send_error_reply(host_atspi_fd, &frame, "org.freedesktop.DBus.Error.UnknownMethod");
}

static int32_t host_dbus_append_body_string(uint8_t *message, int32_t capacity, int32_t offset, const char *value) {
    int32_t length = host_cstr_len(value, 1024);
    int32_t aligned;
    int32_t index;
    aligned = host_align(offset, 4);
    if (!message || aligned < 0 || length < 0 || aligned > capacity - length - 5) return -1;
    while (offset < aligned) message[offset++] = 0;
    host_put_u32(message + offset, (uint32_t)length); offset += 4;
    for (index = 0; index < length; index++) message[offset + index] = (uint8_t)value[index];
    message[offset + length] = 0;
    return offset + length + 1;
}

static int32_t host_dbus_parse_body_string(const uint8_t *message, int32_t body_end, int32_t offset, char *out, int32_t capacity, int32_t *next) {
    int32_t length;
    offset = host_align(offset, 4);
    if (!message || !out || !next || offset < 0 || offset > body_end - 4) return TETRA_INVALID;
    length = (int32_t)host_u32(message + offset); offset += 4;
    if (length < 0 || offset > body_end - length - 1 || host_dbus_copy_string(out, capacity, message + offset, length) != TETRA_OK) return TETRA_INVALID;
    *next = offset + length + 1;
    return TETRA_OK;
}

static int32_t host_atspi_embed(void) {
    static const char root_path[] = "/org/a11y/atspi/accessible/root";
    uint8_t message[HOST_WIRE_BYTES];
    host_dbus_frame frame;
    uint32_t serial;
    int32_t offset = 16;
    int32_t fields_length;
    int32_t body_offset;
    int32_t body_length;
    int32_t total;
    int32_t attempts = 0;
    int32_t index;
    if (host_atspi_embedded) return TETRA_OK;
    if (host_atspi_fd < 0 || host_atspi_unique_name[0] != ':') return TETRA_STATE;
    for (index = 0; index < HOST_WIRE_BYTES; index++) message[index] = 0;
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 1, 'o', "/org/a11y/atspi/accessible/root");
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 2, 's', "org.a11y.atspi.Socket");
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 3, 's', "Embed");
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 6, 's', "org.a11y.atspi.Registry");
    offset = host_dbus_append_signature_field(message, HOST_WIRE_BYTES, offset, "(so)");
    if (offset < 0) return TETRA_CAPACITY;
    fields_length = offset - 16; body_offset = host_align(offset, 8); offset = body_offset;
    offset = host_dbus_append_body_string(message, HOST_WIRE_BYTES, offset, host_atspi_unique_name);
    offset = host_dbus_append_body_string(message, HOST_WIRE_BYTES, offset, root_path);
    if (offset < 0) return TETRA_CAPACITY;
    body_length = offset - body_offset; total = offset;
    serial = host_atspi_serial++;
    message[0] = 'l'; message[1] = 1; message[3] = 1;
    host_put_u32(message + 4, (uint32_t)body_length); host_put_u32(message + 8, serial); host_put_u32(message + 12, (uint32_t)fields_length);
    if (host_write_all(host_atspi_fd, message, total) != TETRA_OK) return TETRA_STATE;
    while (attempts++ < 16) {
        int32_t status = host_dbus_read_frame(host_atspi_fd, message, HOST_WIRE_BYTES, &frame);
        if (status != TETRA_OK) return status;
        if (frame.type == 4) continue;
        if (frame.type == 1) {
            int32_t cursor = frame.body_offset;
            int32_t body_end = frame.body_offset + frame.body_length;
            char requested_interface[96];
            char property[64];
            if (!host_bytes_equal(frame.interface, "org.freedesktop.DBus.Properties", 31) || !host_bytes_equal(frame.member, "Set", 3) ||
                host_dbus_parse_body_string(message, body_end, cursor, requested_interface, (int32_t)sizeof(requested_interface), &cursor) != TETRA_OK ||
                host_dbus_parse_body_string(message, body_end, cursor, property, (int32_t)sizeof(property), &cursor) != TETRA_OK) return TETRA_STATE;
            if (host_bytes_equal(requested_interface, "org.a11y.atspi.Application", 27) && host_bytes_equal(property, "Id", 3)) {
                if (cursor > body_end - 3 || message[cursor] != 1 || message[cursor + 1] != 'i' || message[cursor + 2] != 0) return TETRA_INVALID;
                cursor = host_align(cursor + 3, 4);
                if (cursor < 0 || cursor > body_end - 4) return TETRA_INVALID;
                host_atspi_application_id = (int32_t)host_u32(message + cursor);
            }
            if (host_dbus_send_empty_reply(host_atspi_fd, &frame) != TETRA_OK) return TETRA_STATE;
            continue;
        }
        if (frame.type == 3) return TETRA_STATE;
        if (frame.type == 2 && frame.reply_serial == serial) {
            int32_t cursor = frame.body_offset;
            int32_t body_end = frame.body_offset + frame.body_length;
            if (host_dbus_parse_body_string(message, body_end, cursor, host_atspi_registry_name, (int32_t)sizeof(host_atspi_registry_name), &cursor) != TETRA_OK ||
                host_dbus_parse_body_string(message, body_end, cursor, host_atspi_registry_path, (int32_t)sizeof(host_atspi_registry_path), &cursor) != TETRA_OK) return TETRA_INVALID;
            host_atspi_embedded = 1;
            return TETRA_OK;
        }
    }
    return TETRA_STATE;
}

static int32_t host_dbus_call_string(int32_t fd, uint32_t serial, const char *destination, const char *path, const char *interface, const char *member, char *out, int32_t out_capacity) {
    uint8_t message[HOST_WIRE_BYTES];
    int32_t offset = 16;
    int32_t fields_length;
    int32_t total;
    int32_t body_length;
    int32_t body_offset;
    int32_t string_length;
    int32_t index;
    int32_t attempts = 0;
    if (fd < 0 || serial == 0 || !destination || !path || !interface || !member || !out || out_capacity <= 1) return TETRA_INVALID;
    for (index = 0; index < HOST_WIRE_BYTES; index++) message[index] = 0;
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 1, 'o', path);
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 2, 's', interface);
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 3, 's', member);
    offset = host_dbus_append_field(message, HOST_WIRE_BYTES, offset, 6, 's', destination);
    if (offset < 0) return TETRA_CAPACITY;
    fields_length = offset - 16;
    total = host_align(offset, 8);
    if (total < 16 || total > HOST_WIRE_BYTES) return TETRA_CAPACITY;
    message[0] = 'l'; message[1] = 1; message[2] = 0; message[3] = 1;
    host_put_u32(message + 4, 0);
    host_put_u32(message + 8, serial);
    host_put_u32(message + 12, (uint32_t)fields_length);
    if (host_write_all(fd, message, total) != TETRA_OK) return TETRA_STATE;
    do {
        if (host_read_exact(fd, message, 16) != TETRA_OK) return TETRA_STATE;
        if (message[0] != 'l' || (message[1] != 2 && message[1] != 3 && message[1] != 4) || message[3] != 1 || host_u32(message + 8) == 0) return TETRA_INVALID;
        body_length = (int32_t)host_u32(message + 4);
        fields_length = (int32_t)host_u32(message + 12);
        body_offset = host_align(16 + fields_length, 8);
        if (body_length < 0 || fields_length < 0 || body_offset < 16 || body_offset > HOST_WIRE_BYTES - body_length) return TETRA_CAPACITY;
        if (host_read_exact(fd, message + 16, body_offset - 16 + body_length) != TETRA_OK) return TETRA_STATE;
        attempts++;
    } while (message[1] == 4 && attempts < 8);
    if (message[1] == 4 || body_length < 5) return TETRA_STATE;
    if (message[1] == 3) return TETRA_STATE;
    string_length = (int32_t)host_u32(message + body_offset);
    if (string_length <= 0 || string_length >= out_capacity || string_length > body_length - 5 || message[body_offset + 4 + string_length] != 0) return TETRA_INVALID;
    for (index = 0; index < string_length; index++) out[index] = (char)message[body_offset + 4 + index];
    out[string_length] = 0;
    return TETRA_OK;
}

static int32_t host_try_connect_atspi(void) {
    const char *address;
    int32_t env_bytes;
    int32_t fd;
    int32_t session_fd = -1;
    char discovered_address[108];
    char session_unique[64];
    if (host_atspi_fd >= 0) return TETRA_OK;
    env_bytes = host_read_environment();
    if (env_bytes < 0) return TETRA_STATE;
    address = host_environment_value(env_bytes, "AT_SPI_BUS_ADDRESS", 18);
    if (!address) {
        const char *session_address = host_environment_value(env_bytes, "DBUS_SESSION_BUS_ADDRESS", 24);
        if (!session_address) return TETRA_UNSUPPORTED;
        session_fd = host_connect_dbus_address(session_address);
        if (session_fd < 0) return 0 - session_fd;
        if (host_dbus_auth_external(session_fd, (uint32_t)host_syscall6(SYS_GETUID, 0, 0, 0, 0, 0, 0)) != TETRA_OK ||
            host_dbus_call_string(session_fd, 1, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "Hello", session_unique, (int32_t)sizeof(session_unique)) != TETRA_OK ||
            host_dbus_call_string(session_fd, 2, "org.a11y.Bus", "/org/a11y/bus", "org.a11y.Bus", "GetAddress", discovered_address, (int32_t)sizeof(discovered_address)) != TETRA_OK) {
            host_syscall3(SYS_CLOSE, session_fd, 0, 0);
            return TETRA_STATE;
        }
        host_syscall3(SYS_CLOSE, session_fd, 0, 0);
        address = discovered_address;
    }
    {
        int32_t address_length = host_cstr_len(address, (int32_t)sizeof(host_atspi_bus_address));
        if (address_length <= 0 ||
            host_dbus_copy_string(host_atspi_bus_address, (int32_t)sizeof(host_atspi_bus_address), (const uint8_t *)address, address_length) != TETRA_OK)
            return TETRA_INVALID;
    }
    fd = host_connect_dbus_address(address);
    if (fd < 0) return 0 - fd;
    if (host_dbus_auth_external(fd, (uint32_t)host_syscall6(SYS_GETUID, 0, 0, 0, 0, 0, 0)) != TETRA_OK) {
        host_syscall3(SYS_CLOSE, fd, 0, 0);
        return TETRA_STATE;
    }
    if (host_dbus_call_string(fd, 1, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "Hello", host_atspi_unique_name, (int32_t)sizeof(host_atspi_unique_name)) != TETRA_OK) {
        host_syscall3(SYS_CLOSE, fd, 0, 0);
        return TETRA_STATE;
    }
    host_atspi_fd = fd;
    {
        int32_t embed_status = host_atspi_embed();
        if (embed_status != TETRA_OK) {
        host_syscall3(SYS_CLOSE, host_atspi_fd, 0, 0);
        host_atspi_fd = -1;
        host_atspi_unique_name[0] = 0;
        return embed_status;
        }
    }
    return TETRA_OK;
}

static int32_t host_receive_header(int32_t fd, uint8_t *bytes) {
    uint8_t control[24];
    host_iovec iov;
    host_msghdr message;
    host_cmsghdr *header;
    long received;
    int32_t index;
    for (index = 0; index < 24; index++) control[index] = 0;
    iov.base = bytes;
    iov.length = 8;
    message.name = NULL;
    message.name_len = 0;
    message.iov = &iov;
    message.iov_len = 1;
    message.control = control;
    message.control_len = sizeof(control);
    message.flags = 0;
    host_received_fd = -1;
    received = host_syscall3(SYS_RECVMSG, fd, (long)&message, 0);
    if (received <= 0 || received > 8) return TETRA_STATE;
    if (message.control_len >= 20) {
        header = (host_cmsghdr *)control;
        if (header->length >= 20 && header->length <= message.control_len && header->level == 1 && header->type == 1) {
            host_received_fd = *(int32_t *)(control + 16);
        }
    }
    if (received < 8 && host_read_exact(fd, bytes + received, 8 - (int32_t)received) != TETRA_OK) {
        if (host_received_fd >= 0) host_syscall3(SYS_CLOSE, host_received_fd, 0, 0);
        host_received_fd = -1;
        return TETRA_STATE;
    }
    return TETRA_OK;
}

static int32_t host_send(host_window *window, uint32_t object, uint16_t opcode, const uint8_t *payload, int32_t payload_len) {
    int32_t size = 8 + payload_len;
    int32_t index;
    if (!window || window->fd < 0 || payload_len < 0 || size > HOST_WIRE_BYTES || (size & 3) != 0) return TETRA_INVALID;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    if (window->wayland != NULL) {
        return surface_wayland_send(window->wayland, object, opcode, payload, payload_len, -1)
            ? TETRA_OK : TETRA_STATE;
    }
#endif
    host_put_u32(host_wire, object);
    host_put_u32(host_wire + 4, ((uint32_t)size << 16) | opcode);
    for (index = 0; index < payload_len; index++) host_wire[8 + index] = payload[index];
    return host_write_all(window->fd, host_wire, size);
}

static int32_t host_send_fd(host_window *window, uint32_t object, uint16_t opcode, const uint8_t *payload, int32_t payload_len, int32_t fd) {
    uint8_t control[24];
    host_iovec iov;
    host_msghdr message;
    host_cmsghdr *header = (host_cmsghdr *)control;
    int32_t size = 8 + payload_len;
    int32_t index;
    long sent;
    if (!window || window->fd < 0 || fd < 0 || payload_len < 0 || size > HOST_WIRE_BYTES || (size & 3) != 0) return TETRA_INVALID;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    if (window->wayland != NULL) {
        return surface_wayland_send(window->wayland, object, opcode, payload, payload_len, fd)
            ? TETRA_OK : TETRA_STATE;
    }
#endif
    host_put_u32(host_wire, object);
    host_put_u32(host_wire + 4, ((uint32_t)size << 16) | opcode);
    for (index = 0; index < payload_len; index++) host_wire[8 + index] = payload[index];
    for (index = 0; index < 24; index++) control[index] = 0;
    header->length = 20;
    header->level = 1;
    header->type = 1;
    *(int32_t *)(control + 16) = fd;
    iov.base = host_wire;
    iov.length = (size_t)size;
    message.name = NULL;
    message.name_len = 0;
    message.iov = &iov;
    message.iov_len = 1;
    message.control = control;
    message.control_len = sizeof(control);
    message.flags = 0;
    sent = host_syscall3(SYS_SENDMSG, window->fd, (long)&message, 0);
    return sent == size ? TETRA_OK : TETRA_STATE;
}

static int32_t host_read_message(host_window *window, uint32_t *object, uint16_t *opcode, uint8_t **payload, int32_t *payload_len) {
    uint32_t header;
    int32_t size;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    if (window->wayland != NULL) {
        size_t length;
        host_received_fd = -1;
        int received = surface_wayland_receive(window->wayland, !window->active,
            object, opcode, host_wire + 8, HOST_WIRE_BYTES - 8, &length, &host_received_fd);
        if (received <= 0) return received == 0 ? TETRA_BUSY : TETRA_STATE;
        *payload = host_wire + 8;
        *payload_len = (int32_t)length;
        return TETRA_OK;
    }
#endif
    if (host_receive_header(window->fd, host_wire) != TETRA_OK) return TETRA_STATE;
    *object = host_u32(host_wire);
    header = host_u32(host_wire + 4);
    *opcode = (uint16_t)header;
    size = (int32_t)(header >> 16);
    if (size < 8 || size > HOST_WIRE_BYTES || (size & 3) != 0) return TETRA_INVALID;
    if (host_read_exact(window->fd, host_wire + 8, size - 8) != TETRA_OK) return TETRA_STATE;
    *payload = host_wire + 8;
    *payload_len = size - 8;
    return TETRA_OK;
}

static void host_close_wayland(host_window *window) {
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    if (window->wayland != NULL) {
        surface_wayland_close(window->wayland);
        window->wayland = NULL;
        window->fd = -1;
        return;
    }
#endif
    host_syscall3(SYS_CLOSE, window->fd, 0, 0);
    window->fd = -1;
}

#ifdef TETRA_SURFACE_MANAGED_WAYLAND
static void host_close_swapchain(host_window *window) {
    if (window->swapchain != NULL) {
        surface_vulkan_wayland_close(window->swapchain);
        window->swapchain = NULL;
    }
}
#endif

static uint32_t host_new_id(host_window *window) {
    uint32_t id = window->next_id;
    window->next_id++;
    return id;
}

static int32_t host_send_new_id(host_window *window, uint32_t object, uint16_t opcode, uint32_t id) {
    uint8_t payload[4];
    host_put_u32(payload, id);
    return host_send(window, object, opcode, payload, 4);
}

static int32_t host_parse_global(host_window *window, const uint8_t *payload, int32_t length) {
    uint32_t name;
    uint32_t string_len;
    uint32_t version;
    const char *interface;
    if (length < 12) return TETRA_INVALID;
    name = host_u32(payload);
    string_len = host_u32(payload + 4);
    if (string_len == 0 || string_len > (uint32_t)(length - 12)) return TETRA_INVALID;
    interface = (const char *)(payload + 8);
    version = host_u32(payload + 8 + ((string_len + 3) & ~3u));
    if (string_len == 14 && host_bytes_equal(interface, "wl_compositor", 13)) {
        window->compositor_name = name;
        window->compositor_version = version;
    } else if (string_len == 7 && host_bytes_equal(interface, "wl_shm", 6)) {
        window->shm_name = name;
        window->shm_version = version;
    } else if (string_len == 12 && host_bytes_equal(interface, "xdg_wm_base", 11)) {
        window->wm_name = name;
        window->wm_version = version;
    } else if (string_len == 8 && host_bytes_equal(interface, "wl_seat", 7)) {
        window->seat_name = name;
        window->seat_version = version;
    } else if (string_len == 26 && host_bytes_equal(interface, "zwp_text_input_manager_v3", 25)) {
        window->text_input_manager_name = name;
        window->text_input_manager_version = version;
    } else if (string_len == 27 && host_bytes_equal(interface, "wp_cursor_shape_manager_v1", 26)) {
        window->cursor_shape_manager_name = name;
        window->cursor_shape_manager_version = version;
    } else if (string_len == 14 && host_bytes_equal(interface, "wp_viewporter", 13)) {
        window->viewporter_name = name;
        window->viewporter_version = version;
    } else if (string_len == 31 && host_bytes_equal(interface, "wp_fractional_scale_manager_v1", 30)) {
        window->fractional_scale_manager_name = name;
        window->fractional_scale_manager_version = version;
    } else if (string_len == 16 && host_bytes_equal(interface, "wp_presentation", 15)) {
        window->presentation_name = name;
        window->presentation_version = version;
    } else if (string_len == 23 && host_bytes_equal(interface, "wl_data_device_manager", 22)) {
        window->data_device_manager_name = name;
        window->data_device_manager_version = version;
    }
    return TETRA_OK;
}

static int32_t host_registry_roundtrip(host_window *window) {
    uint32_t callback = host_new_id(window);
    if (host_send_new_id(window, 1, 1, window->registry) != TETRA_OK || host_send_new_id(window, 1, 0, callback) != TETRA_OK) return TETRA_STATE;
    for (;;) {
        uint32_t object;
        uint16_t opcode;
        uint8_t *payload;
        int32_t length;
        int32_t status = host_read_message(window, &object, &opcode, &payload, &length);
        if (status != TETRA_OK) return status;
        if (object == window->registry && opcode == 0) {
            status = host_parse_global(window, payload, length);
            if (status != TETRA_OK) return status;
        }
        if (object == callback && opcode == 0) break;
        if (object == 1 && opcode == 0) return TETRA_STATE;
    }
    return window->compositor_name && window->shm_name && window->wm_name ? TETRA_OK : TETRA_UNSUPPORTED;
}

static int32_t host_append_u32(uint8_t *out, int32_t offset, uint32_t value) {
    host_put_u32(out + offset, value);
    return offset + 4;
}

static int32_t host_append_string(uint8_t *out, int32_t offset, const char *value, int32_t length) {
    int32_t index;
    int32_t padded = (length + 1 + 3) & ~3;
    offset = host_append_u32(out, offset, (uint32_t)(length + 1));
    for (index = 0; index < padded; index++) out[offset + index] = index < length ? (uint8_t)value[index] : 0;
    return offset + padded;
}

static int32_t host_bind(host_window *window, uint32_t name, const char *interface, int32_t interface_len, uint32_t version, uint32_t id) {
    uint8_t payload[128];
    int32_t offset = 0;
    offset = host_append_u32(payload, offset, name);
    offset = host_append_string(payload, offset, interface, interface_len);
    offset = host_append_u32(payload, offset, version);
    offset = host_append_u32(payload, offset, id);
    return host_send(window, window->registry, 0, payload, offset);
}

static int32_t host_scaled_pixels(int32_t logical_26_6, int32_t scale_26_6) {
    int64_t product;
    if (logical_26_6 <= 0 || scale_26_6 <= 0) return -1;
    product = (int64_t)logical_26_6 * scale_26_6;
    if (product > 2147483647LL * 4096LL) return -1;
    return (int32_t)((product + 4095) / 4096);
}

static int32_t host_allocate_frame(host_window *window, host_frame *frame, int32_t minimum_bytes) {
    static const char name[] = "tetra-surface-v2";
    uint8_t payload[24];
    uint32_t pool_id;
    uint32_t buffer_id;
    int32_t required;
    int32_t fd;
    uint8_t *mapping;
    if (!window || !frame || window->physical_width <= 0 || window->physical_height <= 0 || window->physical_width > 536870911) return TETRA_INVALID;
    frame->stride = window->physical_width * 4;
    if (window->physical_height > 2147483647 / frame->stride) return TETRA_CAPACITY;
    required = frame->stride * window->physical_height;
    if (minimum_bytes > required) required = minimum_bytes;
    if (required <= 0 || required > 64 * 1024 * 1024) return TETRA_CAPACITY;
    fd = (int32_t)host_syscall3(SYS_MEMFD_CREATE, (long)name, MEMFD_CLOEXEC, 0);
    if (fd < 0) return TETRA_STATE;
    if (host_syscall3(SYS_FTRUNCATE, fd, required, 0) < 0) {
        host_syscall3(SYS_CLOSE, fd, 0, 0);
        return TETRA_STATE;
    }
    mapping = (uint8_t *)host_mmap(fd, required);
    if (!mapping) {
        host_syscall3(SYS_CLOSE, fd, 0, 0);
        return TETRA_STATE;
    }
    pool_id = host_new_id(window);
    buffer_id = host_new_id(window);
    host_put_u32(payload, pool_id);
    host_put_u32(payload + 4, (uint32_t)required);
    if (host_send_fd(window, window->shm, 0, payload, 8, fd) != TETRA_OK) goto fail;
    host_put_u32(payload, buffer_id);
    host_put_u32(payload + 4, 0);
    host_put_u32(payload + 8, (uint32_t)window->physical_width);
    host_put_u32(payload + 12, (uint32_t)window->physical_height);
    host_put_u32(payload + 16, (uint32_t)frame->stride);
    host_put_u32(payload + 20, 0);
    if (host_send(window, pool_id, 0, payload, 24) != TETRA_OK || host_send(window, pool_id, 1, NULL, 0) != TETRA_OK) goto fail;
    host_syscall3(SYS_CLOSE, fd, 0, 0);
    frame->mapping = mapping;
    frame->capacity = required;
    frame->width = window->physical_width;
    frame->height = window->physical_height;
    frame->buffer_id = buffer_id;
    frame->busy = 0;
    if (frame->lease_epoch == 0) frame->lease_epoch = 1;
    return TETRA_OK;
fail:
    host_syscall3(SYS_MUNMAP, (long)mapping, required, 0);
    host_syscall3(SYS_CLOSE, fd, 0, 0);
    return TETRA_STATE;
}

static void host_release_frame(host_window *window, host_frame *frame) {
    if (frame->buffer_id && !window->disconnected) host_send(window, frame->buffer_id, 0, NULL, 0);
    if (frame->mapping && frame->capacity > 0) host_syscall3(SYS_MUNMAP, (long)frame->mapping, frame->capacity, 0);
    frame->mapping = NULL;
    frame->capacity = 0;
    frame->stride = 0;
    frame->width = 0;
    frame->height = 0;
    frame->busy = 0;
    frame->buffer_id = 0;
    frame->lease_epoch++;
    if (frame->lease_epoch == 0) frame->lease_epoch = 1;
}

static void host_release_frames(host_window *window) {
    int32_t index;
    for (index = 0; index < HOST_FRAME_BUFFERS; index++) host_release_frame(window, &window->frames[index]);
    window->acquired_frame = -1;
}

static int32_t host_validate_window_spec(const int32_t *spec, int32_t words) {
    uint8_t title[768];
    int32_t text_bytes;
    int32_t title_words;
    int32_t index;
    if (!spec || words < 8 || spec[0] != 2 || spec[1] <= 0 || spec[2] <= 0 || spec[3] <= 0 ||
        spec[4] < 0 || spec[5] < 0 || spec[6] < 0 || spec[6] > 767 || spec[7] != 0) return TETRA_INVALID;
    text_bytes = spec[6];
    title_words = (text_bytes + 2) / 3;
    if (words != 8 + title_words || host_scaled_pixels(spec[1], spec[3]) <= 0 || host_scaled_pixels(spec[2], spec[3]) <= 0) return TETRA_INVALID;
    for (index = 0; index < title_words; index++) {
        uint32_t word = (uint32_t)spec[8 + index];
        if (spec[8 + index] < 0 || word > 0x00ffffffu) return TETRA_INVALID;
        if (index == title_words - 1 && text_bytes % 3 == 1 && word > 0x000000ffu) return TETRA_INVALID;
        if (index == title_words - 1 && text_bytes % 3 == 2 && word > 0x0000ffffu) return TETRA_INVALID;
    }
    for (index = 0; index < text_bytes; index++) title[index] = (uint8_t)((uint32_t)spec[8 + index / 3] >> ((index % 3) * 8));
    return host_valid_utf8(title, text_bytes) ? TETRA_OK : TETRA_INVALID;
}

static int32_t host_set_title(host_window *window, const int32_t *spec, int32_t words) {
    uint8_t payload[1024];
    char title[768];
    int32_t text_bytes = spec[6];
    int32_t index;
    int32_t offset;
    if (text_bytes < 0 || text_bytes > 767 || 8 + (text_bytes + 2) / 3 > words) return TETRA_INVALID;
    for (index = 0; index < text_bytes; index++) title[index] = (char)((uint32_t)spec[8 + index / 3] >> ((index % 3) * 8));
    offset = host_append_string(payload, 0, title, text_bytes);
    return host_send(window, window->toplevel, 2, payload, offset);
}

static int32_t host_setup_seat_capabilities(host_window *window, uint32_t capabilities) {
    uint8_t payload[8];
    if (!window || !window->seat) return TETRA_INVALID;
    if ((capabilities & 1u) && !window->pointer) {
        window->pointer = host_new_id(window);
        if (host_send_new_id(window, window->seat, 0, window->pointer) != TETRA_OK) return TETRA_STATE;
        if (window->cursor_shape_manager && !window->cursor_shape_device) {
            window->cursor_shape_device = host_new_id(window);
            host_put_u32(payload, window->cursor_shape_device);
            host_put_u32(payload + 4, window->pointer);
            if (host_send(window, window->cursor_shape_manager, 1, payload, 8) != TETRA_OK) return TETRA_STATE;
        }
    }
    if ((capabilities & 2u) && !window->keyboard) {
        window->keyboard = host_new_id(window);
        if (host_send_new_id(window, window->seat, 1, window->keyboard) != TETRA_OK) return TETRA_STATE;
        if (window->text_input_manager && !window->text_input) {
            window->text_input = host_new_id(window);
            host_put_u32(payload, window->text_input);
            host_put_u32(payload + 4, window->seat);
            if (host_send(window, window->text_input_manager, 1, payload, 8) != TETRA_OK) return TETRA_STATE;
        }
    }
    return TETRA_OK;
}

static int32_t host_set_viewport_destination(host_window *window) {
    uint8_t payload[8];
    int32_t width;
    int32_t height;
    if (!window || !window->viewport || window->logical_width_26_6 <= 0 || window->logical_height_26_6 <= 0) return TETRA_INVALID;
    width = (window->logical_width_26_6 + 63) / 64;
    height = (window->logical_height_26_6 + 63) / 64;
    if (width <= 0 || height <= 0) return TETRA_INVALID;
    host_put_u32(payload, (uint32_t)width);
    host_put_u32(payload + 4, (uint32_t)height);
    return host_send(window, window->viewport, 2, payload, 8);
}

static int32_t host_apply_fractional_scale(host_window *window, uint32_t numerator, host_event *event);

static int32_t host_request_presentation_feedback(host_window *window) {
    uint8_t payload[8];
    uint32_t feedback;
    int32_t slot;
    if (!window) return TETRA_INVALID;
    window->presentation_feedback_new_slot = -1;
    if (!window->presentation) return TETRA_OK;
    if (!window->surface) return TETRA_INVALID;
    if (window->presentation_feedback_count >= HOST_FRAME_BUFFERS) return TETRA_OK;
    for (slot = 0; slot < HOST_FRAME_BUFFERS; slot++) if (!window->presentation_feedback[slot]) break;
    if (slot >= HOST_FRAME_BUFFERS) return TETRA_STATE;
    feedback = host_new_id(window);
    host_put_u32(payload, window->surface);
    host_put_u32(payload + 4, feedback);
    if (host_send(window, window->presentation, 1, payload, 8) != TETRA_OK) return TETRA_STATE;
    window->presentation_feedback[slot] = feedback;
    window->presentation_feedback_new_slot = slot;
    window->presentation_feedback_count++;
    return TETRA_OK;
}

static void host_bind_presentation_metrics(host_window *window, host_runtime_metrics runtime_metrics) {
    if (!window || window->presentation_feedback_new_slot < 0 || window->presentation_feedback_new_slot >= HOST_FRAME_BUFFERS) return;
    window->presentation_frame_metrics[window->presentation_feedback_new_slot] = runtime_metrics;
}

static int32_t host_wait_configure(host_window *window) {
    for (;;) {
        uint32_t object;
        uint16_t opcode;
        uint8_t *payload;
        int32_t length;
        int32_t status = host_read_message(window, &object, &opcode, &payload, &length);
        if (status != TETRA_OK) return status;
        if (object == window->wm_base && opcode == 0 && length >= 4) {
            uint8_t pong[4];
            host_put_u32(pong, host_u32(payload));
            if (host_send(window, window->wm_base, 3, pong, 4) != TETRA_OK) return TETRA_STATE;
        } else if (object == window->seat && opcode == 0 && length >= 4) {
            if (host_setup_seat_capabilities(window, host_u32(payload)) != TETRA_OK) return TETRA_STATE;
        } else if (object == window->fractional_scale && opcode == 0 && length >= 4) {
            if (host_apply_fractional_scale(window, host_u32(payload), NULL) != TETRA_OK) return TETRA_STATE;
        } else if (object == window->presentation && opcode == 0 && length >= 4) {
            window->presentation_clock_id = host_u32(payload);
        } else if (object == window->xdg_surface && opcode == 0 && length >= 4) {
            window->configure_serial = host_u32(payload);
            return TETRA_OK;
        } else if (object == 1 && opcode == 0) {
            return TETRA_STATE;
        }
    }
}

static int32_t host_slot_from_handle(int32_t handle) {
    int32_t slot = handle % 64 - 1;
    uint32_t epoch = (uint32_t)(handle / 64);
    if (handle <= 0 || slot < 0 || slot >= HOST_MAX_WINDOWS || !host_windows[slot].active || host_windows[slot].epoch != epoch) return -1;
    return slot;
}

static void host_release_window_resources(int32_t handle) {
    int32_t index;
    for (index = 0; index < HOST_MAX_RESOURCES; index++) {
        host_resource *resource = &host_resources[index];
        if (resource->bytes && resource->window_handle == handle) {
            host_syscall3(SYS_MUNMAP, (long)resource->bytes, resource->length, 0);
            host_resource_bytes -= resource->length;
            resource->bytes = NULL;
            resource->length = 0;
            resource->window_handle = 0;
            resource->metadata_words = 0;
            resource->epoch++;
            if (resource->epoch == 0) resource->epoch = 1;
        }
    }
}

int32_t __tetra_surface_host_v2_abi_version(void) {
    return 2;
}

int32_t __tetra_surface_host_v2_window_create(const int32_t *spec, int32_t spec_words, int32_t *out_handle) {
    int32_t slot;
    int32_t index;
    host_window *window;
    int32_t fd;
    uint8_t payload[8];
    uint32_t version;
    if (!out_handle || host_validate_window_spec(spec, spec_words) != TETRA_OK) return TETRA_INVALID;
    for (slot = 0; slot < HOST_MAX_WINDOWS && host_windows[slot].active; slot++) {}
    if (slot == HOST_MAX_WINDOWS) return TETRA_CAPACITY;
    window = &host_windows[slot];
    if (window->epoch == 0) window->epoch = 1;
    fd = host_connect_wayland();
    if (fd < 0) return -fd;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    window->wayland = surface_wayland_connect(fd);
    if (window->wayland == NULL) return TETRA_STATE;
#endif
    window->fd = fd;
    window->disconnected = 0;
    window->next_id = 2;
    window->registry = host_new_id(window);
    window->compositor_name = 0;
    window->shm_name = 0;
    window->wm_name = 0;
    window->seat_name = 0;
    window->text_input_manager_name = 0;
    window->cursor_shape_manager_name = 0;
    window->viewporter_name = 0;
    window->fractional_scale_manager_name = 0;
    window->presentation_name = 0;
    window->presentation_version = 0;
    window->data_device_manager_name = 0;
    window->compositor = 0;
    window->shm = 0;
    window->wm_base = 0;
    window->seat = 0;
    window->pointer = 0;
    window->keyboard = 0;
    window->text_input_manager = 0;
    window->text_input = 0;
    window->cursor_shape_manager = 0;
    window->cursor_shape_device = 0;
    window->viewporter = 0;
    window->viewport = 0;
    window->fractional_scale_manager = 0;
    window->fractional_scale = 0;
    window->presentation = 0;
    window->presentation_feedback_count = 0;
    window->presentation_feedback_new_slot = -1;
    window->data_device_manager = 0;
    window->data_device = 0;
    window->data_source = 0;
    window->selection_offer = 0;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    window->pending_offer = 0;
    window->pending_offer_has_text = 0;
#endif
    window->surface = 0;
    window->xdg_surface = 0;
    window->toplevel = 0;
    window->frame_callback = 0;
    window->configure_serial = 0;
    window->pointer_serial = 0;
    window->input_serial = 0;
    window->pointer_x_26_6 = 0;
    window->pointer_y_26_6 = 0;
    window->modifiers = 0;
    window->raw_modifiers = 0;
    window->raw_group = 0;
    window->keymap_ready = 0;
    window->clipboard_bytes = NULL;
    window->clipboard_length = 0;
    window->clipboard_capacity = 0;
    window->clipboard_offer = 0;
    window->clipboard_valid = 0;
    window->selection_has_text = 0;
    window->keyboard_focused = 0;
    window->atspi_observed = 0;
    window->atspi_active_announced = 0;
    window->atspi_focus_announced = 0;
    window->atspi_focus_hi = 0;
    window->atspi_focus_lo = 0;
    window->logical_width_26_6 = spec[1];
    window->logical_height_26_6 = spec[2];
    window->scale_26_6 = spec[3];
    window->physical_width = host_scaled_pixels(spec[1], spec[3]);
    window->physical_height = host_scaled_pixels(spec[2], spec[3]);
    window->acquired_frame = -1;
    window->presentation_clock_id = 0;
    window->presentation_sec_hi = 0;
    window->presentation_sec_lo = 0;
    window->presentation_nsec = 0;
    window->presentation_refresh_nsec = 0;
    window->presentation_seq_hi = 0;
    window->presentation_seq_lo = 0;
    window->presentation_flags = 0;
    window->presentation_discarded = 0;
    window->last_presented_metrics.valid = 0;
    for (index = 0; index < HOST_FRAME_BUFFERS; index++) {
        window->presentation_feedback[index] = 0;
        window->presentation_frame_metrics[index].valid = 0;
    }
    if (window->physical_width <= 0 || window->physical_height <= 0) goto fail;
    if (host_registry_roundtrip(window) != TETRA_OK) goto fail;
    window->compositor = host_new_id(window);
    window->shm = host_new_id(window);
    window->wm_base = host_new_id(window);
    version = window->compositor_version < 4 ? window->compositor_version : 4;
    if (host_bind(window, window->compositor_name, "wl_compositor", 13, version, window->compositor) != TETRA_OK) goto fail;
    version = window->shm_version < 1 ? window->shm_version : 1;
    if (host_bind(window, window->shm_name, "wl_shm", 6, version, window->shm) != TETRA_OK) goto fail;
    version = window->wm_version < 1 ? window->wm_version : 1;
    if (host_bind(window, window->wm_name, "xdg_wm_base", 11, version, window->wm_base) != TETRA_OK) goto fail;
    if (window->viewporter_name) {
        window->viewporter = host_new_id(window);
        if (host_bind(window, window->viewporter_name, "wp_viewporter", 13, 1, window->viewporter) != TETRA_OK) goto fail;
    }
    if (window->fractional_scale_manager_name) {
        window->fractional_scale_manager = host_new_id(window);
        if (host_bind(window, window->fractional_scale_manager_name, "wp_fractional_scale_manager_v1", 30, 1, window->fractional_scale_manager) != TETRA_OK) goto fail;
    }
    if (window->presentation_name) {
        window->presentation = host_new_id(window);
        if (host_bind(window, window->presentation_name, "wp_presentation", 15, 1, window->presentation) != TETRA_OK) goto fail;
    }
    if (window->data_device_manager_name) {
        window->data_device_manager = host_new_id(window);
        version = window->data_device_manager_version < 3 ? window->data_device_manager_version : 3;
        if (host_bind(window, window->data_device_manager_name, "wl_data_device_manager", 22, version, window->data_device_manager) != TETRA_OK) goto fail;
    }
    if (window->seat_name) {
        window->seat = host_new_id(window);
        version = window->seat_version < 7 ? window->seat_version : 7;
        if (host_bind(window, window->seat_name, "wl_seat", 7, version, window->seat) != TETRA_OK) goto fail;
        if (window->text_input_manager_name) {
            window->text_input_manager = host_new_id(window);
            if (host_bind(window, window->text_input_manager_name, "zwp_text_input_manager_v3", 25, 1, window->text_input_manager) != TETRA_OK) goto fail;
        }
        if (window->cursor_shape_manager_name) {
            window->cursor_shape_manager = host_new_id(window);
            if (host_bind(window, window->cursor_shape_manager_name, "wp_cursor_shape_manager_v1", 26, 1, window->cursor_shape_manager) != TETRA_OK) goto fail;
        }
        if (window->data_device_manager) {
            window->data_device = host_new_id(window);
            host_put_u32(payload, window->data_device);
            host_put_u32(payload + 4, window->seat);
            if (host_send(window, window->data_device_manager, 1, payload, 8) != TETRA_OK) goto fail;
        }
    }
    window->surface = host_new_id(window);
    if (host_send_new_id(window, window->compositor, 0, window->surface) != TETRA_OK) goto fail;
    if (window->viewporter) {
        window->viewport = host_new_id(window);
        host_put_u32(payload, window->viewport);
        host_put_u32(payload + 4, window->surface);
        if (host_send(window, window->viewporter, 1, payload, 8) != TETRA_OK || host_set_viewport_destination(window) != TETRA_OK) goto fail;
    }
    if (window->fractional_scale_manager) {
        window->fractional_scale = host_new_id(window);
        host_put_u32(payload, window->fractional_scale);
        host_put_u32(payload + 4, window->surface);
        if (host_send(window, window->fractional_scale_manager, 1, payload, 8) != TETRA_OK) goto fail;
    }
    window->xdg_surface = host_new_id(window);
    window->toplevel = host_new_id(window);
    host_put_u32(payload, window->xdg_surface);
    host_put_u32(payload + 4, window->surface);
    if (host_send(window, window->wm_base, 2, payload, 8) != TETRA_OK || host_send_new_id(window, window->xdg_surface, 1, window->toplevel) != TETRA_OK) goto fail;
    if (host_set_title(window, spec, spec_words) != TETRA_OK || host_send(window, window->surface, 6, NULL, 0) != TETRA_OK || host_wait_configure(window) != TETRA_OK) goto fail;
    host_put_u32(payload, window->configure_serial);
    if (host_send(window, window->xdg_surface, 4, payload, 4) != TETRA_OK) goto fail;
    window->active = 1;
    *out_handle = (int32_t)(window->epoch * 64u + (uint32_t)slot + 1u);
    return TETRA_OK;
fail:
    host_close_wayland(window);
    return TETRA_STATE;
}

int32_t __tetra_surface_host_v2_window_destroy(int32_t handle) {
    int32_t slot = host_slot_from_handle(handle);
    host_window *window;
    if (slot < 0) return TETRA_STATE;
    window = &host_windows[slot];
    if (host_action_channel_complete_close(window) != TETRA_OK) return TETRA_STATE;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    host_close_swapchain(window);
#endif
    host_release_window_resources(handle);
    host_clear_clipboard(window);
    host_clear_accessibility(window);
    if (!window->disconnected) {
        if (window->data_source) host_send(window, window->data_source, 1, NULL, 0);
        if (window->data_device) host_send(window, window->data_device, 2, NULL, 0);
        if (window->fractional_scale) host_send(window, window->fractional_scale, 0, NULL, 0);
        if (window->fractional_scale_manager) host_send(window, window->fractional_scale_manager, 0, NULL, 0);
        if (window->presentation) host_send(window, window->presentation, 0, NULL, 0);
        if (window->viewport) host_send(window, window->viewport, 0, NULL, 0);
        if (window->viewporter) host_send(window, window->viewporter, 0, NULL, 0);
        if (window->cursor_shape_device) host_send(window, window->cursor_shape_device, 0, NULL, 0);
        if (window->cursor_shape_manager) host_send(window, window->cursor_shape_manager, 0, NULL, 0);
        if (window->text_input) host_send(window, window->text_input, 0, NULL, 0);
        if (window->text_input_manager) host_send(window, window->text_input_manager, 0, NULL, 0);
        if (window->pointer) host_send(window, window->pointer, 1, NULL, 0);
        if (window->keyboard) host_send(window, window->keyboard, 0, NULL, 0);
        if (window->seat) host_send(window, window->seat, 3, NULL, 0);
        host_send(window, window->toplevel, 0, NULL, 0);
        host_send(window, window->xdg_surface, 0, NULL, 0);
        host_send(window, window->surface, 0, NULL, 0);
    }
    host_release_frames(window);
    host_close_wayland(window);
    window->active = 0;
    window->disconnected = 0;
    window->epoch++;
    if (window->epoch == 0 || window->epoch > 33554430u) window->epoch = 1;
    return TETRA_OK;
}

int32_t __tetra_surface_host_v2_acquire_frame(int32_t handle, int32_t minimum_bytes, int32_t *out_words, int32_t out_capacity) {
    int32_t slot = host_slot_from_handle(handle);
    host_window *window;
    int32_t index;
    host_frame *frame;
    uintptr_t pointer;
    int32_t status;
    if (slot < 0) return TETRA_STATE;
    if (!out_words || out_capacity < 6 || minimum_bytes < 0) return TETRA_CAPACITY;
    window = &host_windows[slot];
    if (window->disconnected) return TETRA_STATE;
    if (window->acquired_frame >= 0) return TETRA_STATE;
    for (index = 0; index < HOST_FRAME_BUFFERS; index++) {
        if (!window->frames[index].busy) break;
    }
    if (index == HOST_FRAME_BUFFERS) return TETRA_BUSY;
    frame = &window->frames[index];
    if (!frame->mapping || frame->capacity < minimum_bytes || frame->width != window->physical_width || frame->height != window->physical_height) {
        if (frame->mapping || frame->buffer_id) host_release_frame(window, frame);
        status = host_allocate_frame(window, frame, minimum_bytes);
        if (status != TETRA_OK) return status;
    }
    window->acquired_frame = index;
    pointer = (uintptr_t)frame->mapping;
    out_words[0] = (int32_t)(frame->lease_epoch * 8u + (uint32_t)index + 1u);
    out_words[1] = 0;
    out_words[2] = (int32_t)(uint32_t)pointer;
    out_words[3] = (int32_t)(uint32_t)(pointer >> 32);
    out_words[4] = frame->capacity;
    out_words[5] = frame->stride;
    return TETRA_OK;
}

uintptr_t __tetra_surface_host_v2_frame_mapping(int32_t handle, int32_t lease) {
    int32_t slot = host_slot_from_handle(handle);
    host_window *window;
    host_frame *frame;
    int32_t index;
    int32_t expected;
    if (slot < 0) return 0;
    window = &host_windows[slot];
    index = window->acquired_frame;
    if (index < 0 || index >= HOST_FRAME_BUFFERS) return 0;
    frame = &window->frames[index];
    expected = (int32_t)(frame->lease_epoch * 8u + (uint32_t)index + 1u);
    if (lease <= 0 || lease != expected || frame->busy || !frame->mapping) return 0;
    return (uintptr_t)frame->mapping;
}

int32_t __tetra_surface_host_v2_cancel_frame(int32_t handle, int32_t lease) {
    int32_t slot = host_slot_from_handle(handle);
    host_window *window;
    host_frame *frame;
    int32_t index;
    int32_t expected;
    if (slot < 0) return TETRA_STATE;
    window = &host_windows[slot];
    index = window->acquired_frame;
    if (index < 0 || index >= HOST_FRAME_BUFFERS) return TETRA_STATE;
    frame = &window->frames[index];
    expected = (int32_t)(frame->lease_epoch * 8u + (uint32_t)index + 1u);
    if (lease <= 0 || lease != expected || frame->busy) return TETRA_STATE;
    window->acquired_frame = -1;
    return TETRA_OK;
}

static int32_t host_validate_frame_packet_metrics(host_window *window, int32_t handle, const uint8_t *bytes, int32_t length, const uint8_t **damage, int32_t *damage_count, int32_t *tile_size, host_runtime_metrics *runtime_metrics) {
    int32_t expected = 256;
    int32_t section;
    int32_t generation;
    int32_t damage_offset;
    int32_t damage_length;
    if (!window || !bytes || !runtime_metrics || length < 256 || length > 16 * 1024 * 1024) return TETRA_INVALID;
    runtime_metrics->valid = 0;
    if (host_u32(bytes) != 843600724u || host_u32(bytes + 4) != 2 || host_u32(bytes + 8) != 256 || (int32_t)host_u32(bytes + 12) != length || host_u32(bytes + 16) != 0 || (int32_t)host_u32(bytes + 20) != handle || host_u32(bytes + 44) != 5 || host_u32(bytes + 48) != 0) return TETRA_INVALID;
    if ((int32_t)host_u32(bytes + 28) != window->logical_width_26_6 || (int32_t)host_u32(bytes + 32) != window->logical_height_26_6 || (int32_t)host_u32(bytes + 36) != window->scale_26_6) return TETRA_STATE;
    generation = (int32_t)host_u32(bytes + 24);
    if (generation <= 0) return TETRA_INVALID;
    for (section = 48; section < 64; section++) if (host_u32(bytes + section * 4) != 0) return TETRA_INVALID;
    for (section = 0; section < 5; section++) {
        int32_t offset = (int32_t)host_u32(bytes + (13 + section * 2) * 4);
        int32_t section_length = (int32_t)host_u32(bytes + (14 + section * 2) * 4);
        int32_t end;
        int32_t padding;
        if (offset != expected || (offset & 7) || section_length < 0 || offset < 0 || section_length > length - offset) return TETRA_INVALID;
        end = offset + section_length;
        expected = (end + 7) & ~7;
        if (expected < end || expected > length) return TETRA_INVALID;
        for (padding = end; padding < expected; padding++) if (bytes[padding] != 0) return TETRA_INVALID;
    }
    if (expected != length) return TETRA_INVALID;
    {
        int32_t display_offset = (int32_t)host_u32(bytes + 52);
        int32_t display_length = (int32_t)host_u32(bytes + 56);
        const uint8_t *display = bytes + display_offset;
        const uint8_t *display_words;
        const uint8_t *span_words;
        int32_t words;
        int32_t spans;
        int32_t command_count;
        int32_t command_cursor;
        int32_t command;
        int32_t span_count;
        if (display_length < 24 || host_u32(display) != 843859028u || host_u32(display + 4) != 2 || (int32_t)host_u32(display + 8) != generation) return TETRA_INVALID;
        words = (int32_t)host_u32(display + 12);
        spans = (int32_t)host_u32(display + 16);
        if (host_u32(display + 20) != 0 || words < 11 || spans < 2 || words > (display_length - 24) / 4 - spans || 24 + (words + spans) * 4 != display_length) return TETRA_INVALID;
        display_words = display + 24;
        if (host_u32(display_words) != 1145850956u || (int32_t)host_u32(display_words + 4) != generation || (int32_t)host_u32(display_words + 8) != words || host_u32(display_words + 16) != 0) return TETRA_INVALID;
        command_count = (int32_t)host_u32(display_words + 12);
        if (command_count < 0) return TETRA_INVALID;
        command_cursor = 11;
        for (command = 0; command < command_count; command++) {
            int32_t record_length;
            if (command_cursor > words - 12) return TETRA_INVALID;
            record_length = (int32_t)host_u32(display_words + (command_cursor + 1) * 4);
            if (record_length < 12 || record_length > words - command_cursor) return TETRA_INVALID;
            command_cursor += record_length;
        }
        if (command_cursor != words) return TETRA_INVALID;
        span_words = display_words + words * 4;
        span_count = (int32_t)host_u32(span_words + 4);
        if (host_u32(span_words) != 1145850956u || span_count < 0 || span_count > (spans - 2) / 6 || spans != 2 + span_count * 6) return TETRA_INVALID;
    }
    {
        int32_t metrics_offset = (int32_t)host_u32(bytes + 76);
        int32_t metrics_length = (int32_t)host_u32(bytes + 80);
        if (metrics_length != 0) {
            const uint8_t *metrics = bytes + metrics_offset;
            int32_t word;
            uint32_t flags;
            if (metrics_length != 48 || host_u32(metrics) != 844383565u || host_u32(metrics + 4) != 2u ||
                (int32_t)host_u32(metrics + 8) != generation || host_u32(metrics + 12) > 7u ||
                host_u32(metrics + 44) != 0u) return TETRA_INVALID;
            for (word = 4; word <= 10; word++) {
                if (host_u32(metrics + word * 4) > 2147483647u) return TETRA_INVALID;
            }
            flags = host_u32(metrics + 12);
            if (((flags & 1u) == 0u && (host_u32(metrics + 16) != 0u || host_u32(metrics + 20) != 0u)) ||
                ((flags & 2u) == 0u && (host_u32(metrics + 24) != 0u || host_u32(metrics + 28) != 0u)) ||
                ((flags & 4u) == 0u && (host_u32(metrics + 32) != 0u || host_u32(metrics + 36) != 0u))) return TETRA_INVALID;
            runtime_metrics->valid = 1;
            runtime_metrics->generation = generation;
            runtime_metrics->flags = flags;
            runtime_metrics->frame_build_micros = (int32_t)host_u32(metrics + 16);
            runtime_metrics->raster_micros = (int32_t)host_u32(metrics + 20);
            runtime_metrics->allocation_count = (int32_t)host_u32(metrics + 24);
            runtime_metrics->allocation_bytes = (int32_t)host_u32(metrics + 28);
            runtime_metrics->input_timestamp_ms = (int32_t)host_u32(metrics + 32);
            runtime_metrics->input_serial = (int32_t)host_u32(metrics + 36);
            runtime_metrics->worker_wakeups = (int32_t)host_u32(metrics + 40);
        }
    }
    damage_offset = (int32_t)host_u32(bytes + 68);
    damage_length = (int32_t)host_u32(bytes + 72);
    *damage = bytes + damage_offset;
    if (damage_length < 24 || host_u32(*damage) != 843924564u || host_u32(*damage + 4) != 2 || (int32_t)host_u32(*damage + 8) != generation) return TETRA_INVALID;
    *damage_count = (int32_t)host_u32(*damage + 12);
    *tile_size = (int32_t)host_u32(*damage + 16);
    if (*damage_count < 0 || *tile_size <= 0 || *damage_count > (damage_length - 24) / 8 || 24 + *damage_count * 8 != damage_length || host_u32(*damage + 20) != 0) return TETRA_INVALID;
    return TETRA_OK;
}

static int32_t host_before_present(host_window *window, host_runtime_metrics metrics) {
    if (window->frame_callback == 0) {
        uint32_t callback = host_new_id(window);
        if (host_send_new_id(window, window->surface, 3, callback) != TETRA_OK) return TETRA_STATE;
        window->frame_callback = callback;
    }
    if (host_request_presentation_feedback(window) != TETRA_OK) return TETRA_STATE;
    host_bind_presentation_metrics(window, metrics);
    return TETRA_OK;
}

static int32_t host_after_present(host_window *window) {
    ++window->present_count;
    int32_t status = host_write_action_ready_ack();
    if (status != TETRA_OK) return status;
    status = host_action_channel_initialize(window);
    if (status != TETRA_OK) return status;
    return host_action_channel_complete_present(window);
}

#ifdef TETRA_SURFACE_MANAGED_WAYLAND
typedef struct {
    host_window *window;
    host_runtime_metrics metrics;
    uint64_t started;
    int32_t status;
    bool registered;
} host_swapchain_frame;

static bool host_register_swapchain_frame(void *context) {
    host_swapchain_frame *frame = context;
    if (!frame->registered) {
        frame->registered = true;
        uint64_t now = host_monotonic_microseconds();
        if ((frame->metrics.flags & 1u) != 0 && frame->started != 0 &&
            now >= frame->started && now - frame->started <= INT32_MAX) {
            frame->metrics.raster_micros = (int32_t)(now - frame->started);
        }
        frame->status = host_before_present(frame->window, frame->metrics);
    }
    return frame->status == TETRA_OK;
}

int32_t __tetra_surface_host_v2_present_scene(int32_t handle, const uint8_t *packet,
        int32_t packet_length, const int32_t *spec, int32_t spec_words) {
    int32_t slot = host_slot_from_handle(handle);
    if (slot < 0) return TETRA_STATE;
    host_window *window = &host_windows[slot];
    if (window->wayland == NULL || window->disconnected) return TETRA_UNSUPPORTED;
    if (window->acquired_frame >= 0) return TETRA_STATE;

    host_swapchain_frame frame = {.window = window};
    const uint8_t *damage;
    int32_t damage_count, tile_size;
    int32_t status = host_validate_frame_packet_metrics(window, handle, packet, packet_length,
        &damage, &damage_count, &tile_size, &frame.metrics);
    if (status != TETRA_OK || damage_count == 0) return status;
    const uint32_t width = (uint32_t)window->physical_width;
    const uint32_t height = (uint32_t)window->physical_height;
    if (width == 0 || height == 0 || spec == NULL || spec_words < 3 ||
        spec[0] != (int32_t)width || spec[1] != (int32_t)height) return TETRA_INVALID;
    for (int32_t i = 0; i < damage_count; ++i) {
        const uint32_t x = host_u32(damage + 24 + i * 8);
        const uint32_t y = host_u32(damage + 28 + i * 8);
        if (x > (width - 1u) / (uint32_t)tile_size || y > (height - 1u) / (uint32_t)tile_size) {
            return TETRA_INVALID;
        }
    }
    if (window->swapchain == NULL) {
        window->swapchain = surface_vulkan_wayland_open(surface_wayland_display(window->wayland),
            surface_wayland_surface(window->wayland, window->surface), width, height);
        if (window->swapchain == NULL) return TETRA_UNSUPPORTED;
    }
    frame.started = host_monotonic_microseconds();
    status = surface_vulkan_wayland_present(window->swapchain, width, height, spec, spec_words,
        host_register_swapchain_frame, &frame);
    if (status == TETRA_OK) return host_after_present(window);
    if (status == TETRA_STATE) {
        host_close_swapchain(window);
        return frame.status == TETRA_OK ? TETRA_UNSUPPORTED : frame.status;
    }
    return status;
}
#else
int32_t __tetra_surface_host_v2_present_scene(int32_t handle, const uint8_t *packet,
        int32_t packet_length, const int32_t *spec, int32_t spec_words) {
    (void)handle;
    (void)packet;
    (void)packet_length;
    (void)spec;
    (void)spec_words;
    return TETRA_UNSUPPORTED;
}
#endif

int32_t __tetra_surface_host_v2_release_swapchain(int32_t handle) {
    int32_t slot = host_slot_from_handle(handle);
    if (slot < 0) return TETRA_STATE;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    host_close_swapchain(&host_windows[slot]);
#endif
    return TETRA_OK;
}

int32_t __tetra_surface_host_v2_present_damage(int32_t handle, const uint8_t *packet_bytes, int32_t packet_length) {
    int32_t slot = host_slot_from_handle(handle);
    host_window *window;
    host_frame *frame;
    const uint8_t *damage;
    int32_t damage_count;
    int32_t tile_size;
    int32_t status;
    int32_t index;
    host_runtime_metrics runtime_metrics = {0};
    uint8_t payload[20];
    if (slot < 0) return TETRA_STATE;
    window = &host_windows[slot];
    if (window->acquired_frame < 0 || window->acquired_frame >= HOST_FRAME_BUFFERS) return TETRA_STATE;
    frame = &window->frames[window->acquired_frame];
    status = host_validate_frame_packet_metrics(window, handle, packet_bytes, packet_length, &damage, &damage_count, &tile_size, &runtime_metrics);
    if (status != TETRA_OK) return status;
    if (damage_count == 0) {
        window->acquired_frame = -1;
        return TETRA_OK;
    }
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    // Do not attach a shared-memory buffer while a Vulkan swapchain owns this surface.
    host_close_swapchain(window);
#endif
    host_put_u32(payload, frame->buffer_id);
    host_put_u32(payload + 4, 0);
    host_put_u32(payload + 8, 0);
    if (host_send(window, window->surface, 1, payload, 12) != TETRA_OK) return TETRA_STATE;
    for (index = 0; index < damage_count; index++) {
        int32_t tile_x = (int32_t)host_u32(damage + 24 + index * 8);
        int32_t tile_y = (int32_t)host_u32(damage + 28 + index * 8);
        int32_t x;
        int32_t y;
        int32_t width;
        int32_t height;
        if (tile_x < 0 || tile_y < 0 || tile_x > 2147483647 / tile_size || tile_y > 2147483647 / tile_size) return TETRA_INVALID;
        x = tile_x * tile_size;
        y = tile_y * tile_size;
        if (x >= window->physical_width || y >= window->physical_height) return TETRA_INVALID;
        width = window->physical_width - x < tile_size ? window->physical_width - x : tile_size;
        height = window->physical_height - y < tile_size ? window->physical_height - y : tile_size;
        host_put_u32(payload, (uint32_t)x);
        host_put_u32(payload + 4, (uint32_t)y);
        host_put_u32(payload + 8, (uint32_t)width);
        host_put_u32(payload + 12, (uint32_t)height);
        if (host_send(window, window->surface, 9, payload, 16) != TETRA_OK) return TETRA_STATE;
    }
    status = host_before_present(window, runtime_metrics);
    if (status != TETRA_OK) return status;
    if (host_send(window, window->surface, 6, NULL, 0) != TETRA_OK) return TETRA_STATE;
    frame->busy = 1;
    window->acquired_frame = -1;
    return host_after_present(window);
}

struct host_event {
    int32_t kind;
    int32_t window;
    int32_t code;
    int32_t x;
    int32_t y;
    int32_t modifiers;
    int32_t timestamp;
    int32_t flags;
    int32_t serial;
    int32_t text_len;
    uint8_t text[256];
};

static int32_t host_action_channel_read_command(host_event *event) {
    uint8_t header[28];
    uint8_t payload[160 + 4096];
    uint32_t sequence;
    uint32_t kind;
    uint32_t target_length;
    uint32_t value_length;
    const uint8_t *target;
    const uint8_t *value;
    int32_t slot = -1;
    int32_t active_windows = 0;
    int32_t index;
    long timestamp;
    if (host_action_channel_state != 1 || host_action_command_fd < 3 || !event || host_action_pending_sequence != 0) return -TETRA_STATE;
    if (host_read_exact(host_action_command_fd, header, (int32_t)sizeof(header)) != TETRA_OK) {
        host_action_channel_state = -1;
        return -TETRA_STATE;
    }
    sequence = host_u32(header + 8);
    kind = host_u32(header + 12);
    target_length = host_u32(header + 16);
    value_length = host_u32(header + 20);
    if (host_u32(header) != 0x41325354u || host_u32(header + 4) != 1u || host_u32(header + 24) != 0u ||
        sequence != host_action_last_sequence + 1 || sequence < 3 || sequence > 4096 ||
        target_length == 0 || target_length > 160 || value_length > 4096 || target_length + value_length > (uint32_t)sizeof(payload)) {
        host_action_channel_state = -1;
        return -TETRA_INVALID;
    }
    if (host_read_exact(host_action_command_fd, payload, (int32_t)(target_length + value_length)) != TETRA_OK) {
        host_action_channel_state = -1;
        return -TETRA_STATE;
    }
    target = payload;
    value = payload + target_length;
    if (!host_action_ack_valid_identity((const char *)target, (int32_t)target_length) || !host_valid_utf8(value, (int32_t)value_length)) {
        host_action_channel_state = -1;
        return -TETRA_INVALID;
    }
    for (index = 0; index < HOST_MAX_WINDOWS; index++) {
        if (host_windows[index].active && !host_windows[index].disconnected) {
            slot = index;
            active_windows++;
        }
    }
    if (active_windows != 1 || slot < 0) {
        host_action_channel_state = -1;
        return -TETRA_STATE;
    }
    event->kind = 0;
    event->window = (int32_t)(host_windows[slot].epoch * 64u + (uint32_t)slot + 1u);
    event->code = 0;
    event->x = 0;
    event->y = 0;
    event->modifiers = 0;
    timestamp = host_monotonic_milliseconds();
    if (timestamp < 0) {
        host_action_channel_state = -1;
        return -TETRA_STATE;
    }
    event->timestamp = (int32_t)timestamp;
    event->flags = 0;
    event->serial = (int32_t)host_event_serial++;
    event->text_len = 0;
    if (host_event_serial == 0) host_event_serial = 1;
    if (kind == 2 && target_length == 6 && host_bytes_equal((const char *)target, "editor", 6) &&
        value_length == 6 && host_bytes_equal((const char *)value, "ctrl+p", 6)) {
        event->kind = 6;
        event->code = 80;
        event->modifiers = 2;
    } else if (kind == 2 && target_length == 15 && host_bytes_equal((const char *)target, "command-palette", 15) &&
        value_length == 6 && host_bytes_equal((const char *)value, "escape", 6)) {
        event->kind = 6;
        event->code = 27;
    } else if (kind == 5 && target_length == 6 && host_bytes_equal((const char *)target, "studio", 6) && value_length == 0) {
        event->kind = 1;
    } else {
        host_action_channel_state = -1;
        return -TETRA_UNSUPPORTED;
    }
    host_action_pending_sequence = sequence;
    host_action_pending_kind = kind;
    return 1;
}

static host_event host_pending_events[HOST_MAX_PENDING_EVENTS];
static int32_t host_pending_event_count = 0;

static int32_t host_apply_fractional_scale(host_window *window, uint32_t numerator, host_event *event) {
    int64_t scaled;
    int32_t scale_26_6;
    int32_t physical_width;
    int32_t physical_height;
    if (!window || numerator == 0 || numerator > 7680) return TETRA_INVALID;
    scaled = (int64_t)numerator * 64 + 60;
    scale_26_6 = (int32_t)(scaled / 120);
    physical_width = host_scaled_pixels(window->logical_width_26_6, scale_26_6);
    physical_height = host_scaled_pixels(window->logical_height_26_6, scale_26_6);
    if (scale_26_6 <= 0 || physical_width <= 0 || physical_height <= 0) return TETRA_INVALID;
    window->scale_26_6 = scale_26_6;
    window->physical_width = physical_width;
    window->physical_height = physical_height;
    if (event) {
        event->kind = 14;
        event->code = (int32_t)numerator;
        event->x = scale_26_6;
    }
    return TETRA_OK;
}

static int32_t host_canonical_key_code(uint32_t key) {
    if (key == 1u) return 27;
    if (key == 14u) return 8;
    if (key == 15u) return 9;
    if (key == 28u) return 13;
    if (key == 57u) return 32;
    if (key == 102u) return 36;
    if (key == 103u) return 38;
    if (key == 104u) return 33;
    if (key == 105u) return 37;
    if (key == 106u) return 39;
    if (key == 107u) return 35;
    if (key == 108u) return 40;
    if (key == 109u) return 34;
    if (key == 110u) return 45;
    if (key == 111u) return 46;
    if (key >= 59u && key <= 68u) return 112 + (int32_t)(key - 59u);
    return (int32_t)key;
}

typedef struct {
    const char *name;
    uint8_t length;
    uint32_t lower;
    uint32_t upper;
} host_cyrillic_keysym;

typedef struct {
    const char *name;
    uint8_t length;
    uint32_t value;
} host_named_keysym;

static uint8_t host_ascii_lower(uint8_t value) {
    return value >= 'A' && value <= 'Z' ? (uint8_t)(value + ('a' - 'A')) : value;
}

static int32_t host_token_equal_fold(const uint8_t *token, int32_t length, const char *name, int32_t name_length) {
    int32_t index;
    if (length != name_length) return 0;
    for (index = 0; index < length; index++) if (host_ascii_lower(token[index]) != host_ascii_lower((uint8_t)name[index])) return 0;
    return 1;
}

static uint32_t host_parse_hex_keysym(const uint8_t *token, int32_t length) {
    uint32_t value = 0;
    uint32_t limit;
    int32_t index, numeric = 0;
    if (length >= 2 && token[0] == 'U' && length <= 7) {
        index = 1;
    } else if (length >= 3 && length <= 10 && token[0] == '0' && (token[1] == 'x' || token[1] == 'X')) {
        index = 2;
        numeric = 1;
    } else {
        return 0;
    }
    limit = numeric ? 0x0110ffffu : 0x0010ffffu;
    for (; index < length; index++) {
        uint8_t digit = token[index];
        uint32_t part;
        if (digit >= '0' && digit <= '9') part = (uint32_t)(digit - '0');
        else if (digit >= 'A' && digit <= 'F') part = (uint32_t)(digit - 'A' + 10);
        else if (digit >= 'a' && digit <= 'f') part = (uint32_t)(digit - 'a' + 10);
        else return 0;
        if (value > (limit - part) / 16u) return 0;
        value = value * 16u + part;
    }
    if (numeric) {
        if (value <= 0xffu) return value;
        if ((value & 0xff000000u) != 0x01000000u) return 0;
        value &= 0x00ffffffu;
    }
    if (value == 0 || value > 0x10ffffu || (value >= 0xd800u && value <= 0xdfffu)) return 0;
    return value;
}

static uint32_t host_keysym_unicode(const uint8_t *token, int32_t length) {
    static const host_cyrillic_keysym cyrillic[] = {
        {"a", 1, 0x0430, 0x0410}, {"be", 2, 0x0431, 0x0411}, {"ve", 2, 0x0432, 0x0412},
        {"ghe", 3, 0x0433, 0x0413}, {"de", 2, 0x0434, 0x0414}, {"ie", 2, 0x0435, 0x0415},
        {"zhe", 3, 0x0436, 0x0416}, {"ze", 2, 0x0437, 0x0417}, {"i", 1, 0x0438, 0x0418},
        {"shorti", 6, 0x0439, 0x0419}, {"ka", 2, 0x043a, 0x041a}, {"el", 2, 0x043b, 0x041b},
        {"em", 2, 0x043c, 0x041c}, {"en", 2, 0x043d, 0x041d}, {"o", 1, 0x043e, 0x041e},
        {"pe", 2, 0x043f, 0x041f}, {"er", 2, 0x0440, 0x0420}, {"es", 2, 0x0441, 0x0421},
        {"te", 2, 0x0442, 0x0422}, {"u", 1, 0x0443, 0x0423}, {"ef", 2, 0x0444, 0x0424},
        {"ha", 2, 0x0445, 0x0425}, {"tse", 3, 0x0446, 0x0426}, {"che", 3, 0x0447, 0x0427},
        {"sha", 3, 0x0448, 0x0428}, {"shcha", 5, 0x0449, 0x0429}, {"hardsign", 8, 0x044a, 0x042a},
        {"yeru", 4, 0x044b, 0x042b}, {"softsign", 8, 0x044c, 0x042c}, {"e", 1, 0x044d, 0x042d},
        {"yu", 2, 0x044e, 0x042e}, {"ya", 2, 0x044f, 0x042f}, {"io", 2, 0x0451, 0x0401},
    };
    static const host_cyrillic_keysym ukrainian[] = {
        {"ie", 2, 0x0454, 0x0404}, {"i", 1, 0x0456, 0x0406}, {"yi", 2, 0x0457, 0x0407},
        {"ghe_with_upturn", 15, 0x0491, 0x0490},
    };
    static const host_named_keysym named[] = {
        {"space", 5, 0x20}, {"apostrophe", 10, 0x27}, {"quotedbl", 8, 0x22},
        {"exclam", 6, 0x21}, {"numbersign", 10, 0x23}, {"dollar", 6, 0x24},
        {"percent", 7, 0x25}, {"ampersand", 9, 0x26}, {"parenleft", 9, 0x28},
        {"parenright", 10, 0x29}, {"asterisk", 8, 0x2a}, {"plus", 4, 0x2b},
        {"comma", 5, 0x2c}, {"minus", 5, 0x2d}, {"period", 6, 0x2e}, {"slash", 5, 0x2f},
        {"colon", 5, 0x3a}, {"semicolon", 9, 0x3b}, {"less", 4, 0x3c}, {"equal", 5, 0x3d},
        {"greater", 7, 0x3e}, {"question", 8, 0x3f}, {"bracketleft", 11, 0x5b},
        {"backslash", 9, 0x5c}, {"bracketright", 12, 0x5d}, {"underscore", 10, 0x5f},
        {"braceleft", 9, 0x7b}, {"bar", 3, 0x7c}, {"braceright", 10, 0x7d},
        {"asciitilde", 10, 0x7e}, {"emdash", 6, 0x2014}, {"endash", 6, 0x2013},
        {"ellipsis", 8, 0x2026}, {"degree", 6, 0x00b0}, {"section", 7, 0x00a7},
        {"plusminus", 9, 0x00b1}, {"notequal", 8, 0x2260}, {"numerosign", 10, 0x2116},
        {"EuroSign", 8, 0x20ac}, {"registered", 10, 0x00ae}, {"copyright", 9, 0x00a9},
        {"trademark", 9, 0x2122}, {"guillemotleft", 13, 0x00ab}, {"guillemotright", 14, 0x00bb},
        {"doublelowquotemark", 18, 0x201e}, {"leftdoublequotemark", 19, 0x201c},
        {"combining_acute", 15, 0x0301}, {"brokenbar", 9, 0x00a6},
    };
    uint32_t hex;
    int32_t index;
    int32_t uppercase = 0;
    if (!token || length <= 0) return 0;
    if (length == 1 && token[0] >= 0x21 && token[0] <= 0x7e) return token[0];
    hex = host_parse_hex_keysym(token, length);
    if (hex) return hex;
    if (length > 9 && host_bytes_equal((const char *)token, "Cyrillic_", 9)) {
        token += 9; length -= 9;
        for (index = 0; index < length; index++) if (token[index] >= 'A' && token[index] <= 'Z') uppercase = 1;
        for (index = 0; index < (int32_t)(sizeof(cyrillic) / sizeof(cyrillic[0])); index++) {
            if (host_token_equal_fold(token, length, cyrillic[index].name, cyrillic[index].length)) return uppercase ? cyrillic[index].upper : cyrillic[index].lower;
        }
    }
    if (length > 10 && host_bytes_equal((const char *)token, "Ukrainian_", 10)) {
        token += 10; length -= 10;
        for (index = 0; index < length; index++) if (token[index] >= 'A' && token[index] <= 'Z') uppercase = 1;
        for (index = 0; index < (int32_t)(sizeof(ukrainian) / sizeof(ukrainian[0])); index++) {
            if (host_token_equal_fold(token, length, ukrainian[index].name, ukrainian[index].length)) return uppercase ? ukrainian[index].upper : ukrainian[index].lower;
        }
    }
    for (index = 0; index < (int32_t)(sizeof(named) / sizeof(named[0])); index++) {
        if (length == named[index].length && host_bytes_equal((const char *)token, named[index].name, length)) return named[index].value;
    }
    return 0;
}

static int32_t host_evdev_for_xkb_name(const uint8_t *name, int32_t length) {
    int32_t position;
    int32_t index;
    if (!name) return -1;
    if (length >= 2 && length <= 4 && name[0] == 'K') {
        position = 0;
        for (index = 1; index < length; index++) {
            if (name[index] < '0' || name[index] > '9') return -1;
            position = position * 10 + (int32_t)(name[index] - '0');
        }
        if (position >= 1 && position < 256) return position;
        return -1;
    }
    if (length != 4) return -1;
    if (name[2] >= '0' && name[2] <= '9' && name[3] >= '0' && name[3] <= '9') {
        position = (int32_t)(name[2] - '0') * 10 + (int32_t)(name[3] - '0');
        if (name[0] == 'A' && name[1] == 'E' && position >= 1 && position <= 12) return 1 + position;
        if (name[0] == 'A' && name[1] == 'D' && position >= 1 && position <= 12) return 15 + position;
        if (name[0] == 'A' && name[1] == 'C' && position >= 1 && position <= 11) return 29 + position;
        if (name[0] == 'A' && name[1] == 'B' && position >= 1 && position <= 10) return 43 + position;
    }
    if (host_bytes_equal((const char *)name, "TLDE", 4)) return 41;
    if (host_bytes_equal((const char *)name, "BKSL", 4)) return 43;
    if (host_bytes_equal((const char *)name, "SPCE", 4)) return 57;
    return -1;
}

static int32_t host_parse_xkb_symbols(host_window *window, const uint8_t *bytes, int32_t length) {
    uint32_t parsed[256][8];
    int32_t index, key, level, count = 0;
    if (!window || !bytes || length <= 0) return TETRA_INVALID;
    for (key = 0; key < 256; key++) for (level = 0; level < 8; level++) parsed[key][level] = 0;
    for (index = 0; index <= length - 5; index++) {
        int32_t name_start, name_end, cursor, block_end, pending_group = -1, sequential_group = 0;
        if (!host_bytes_equal((const char *)(bytes + index), "key <", 5)) continue;
        name_start = index + 5;
        name_end = name_start;
        while (name_end < length && name_end - name_start <= 8 && bytes[name_end] != '>') name_end++;
        if (name_end >= length || bytes[name_end] != '>') continue;
        key = host_evdev_for_xkb_name(bytes + name_start, name_end - name_start);
        if (key < 0 || key >= 256) continue;
        cursor = name_end + 1;
        while (cursor < length && bytes[cursor] != '{' && bytes[cursor] != ';') cursor++;
        if (cursor >= length || bytes[cursor] != '{') continue;
        block_end = cursor + 1;
        while (block_end < length && bytes[block_end] != ';') block_end++;
        if (block_end >= length) continue;
        cursor++;
        while (cursor < block_end) {
            int32_t bracket = cursor;
            int32_t close;
            int32_t after;
            int32_t group;
            int32_t token_start;
            while (bracket < block_end && bytes[bracket] != '[') bracket++;
            if (bracket >= block_end) break;
            close = bracket + 1;
            while (close < block_end && bytes[close] != ']') close++;
            if (close >= block_end) break;
            after = close + 1;
            while (after < block_end && (bytes[after] == ' ' || bytes[after] == '\t' || bytes[after] == '\r' || bytes[after] == '\n')) after++;
            if (after < block_end && bytes[after] == '=') {
                int32_t qualifier;
                pending_group = 0;
                for (qualifier = bracket + 1; qualifier < close; qualifier++) if (bytes[qualifier] == '2') pending_group = 1;
                cursor = after + 1;
                continue;
            }
            group = pending_group >= 0 ? pending_group : sequential_group;
            pending_group = -1;
            if (group < 0 || group >= 2) {
                cursor = close + 1;
                continue;
            }
            if (group >= sequential_group) sequential_group = group + 1;
            level = 0;
            token_start = bracket + 1;
            while (token_start < close && level < 4) {
                int32_t token_end = token_start;
                int32_t separator;
                int32_t output = group * 4 + level;
                while (token_end < close && bytes[token_end] != ',') token_end++;
                separator = token_end;
                while (token_start < token_end && (bytes[token_start] == ' ' || bytes[token_start] == '\t' || bytes[token_start] == '\r' || bytes[token_start] == '\n')) token_start++;
                while (token_end > token_start && (bytes[token_end - 1] == ' ' || bytes[token_end - 1] == '\t' || bytes[token_end - 1] == '\r' || bytes[token_end - 1] == '\n')) token_end--;
                parsed[key][output] = host_keysym_unicode(bytes + token_start, token_end - token_start);
                if (parsed[key][output]) count++;
                level++;
                token_start = separator + 1;
            }
            cursor = close + 1;
        }
        index = block_end;
    }
    for (key = 0; key < 256; key++) for (level = 0; level < 8; level++) window->key_symbols[key][level] = parsed[key][level];
    window->keymap_ready = count > 0;
    return TETRA_OK;
}

static int32_t host_layout_key_code(const host_window *window, uint32_t key) {
    uint32_t base;
    int32_t group;
    int32_t level;
    int32_t shift;
    if (!window || key >= 256 || !window->keymap_ready) return host_canonical_key_code(key);
    group = window->raw_group < 2u ? (int32_t)window->raw_group : 0;
    shift = (window->raw_modifiers & 1u) != 0;
    base = window->key_symbols[key][group * 4];
    if ((window->raw_modifiers & 2u) != 0 && ((base >= 'a' && base <= 'z') || (base >= 0x0430u && base <= 0x045fu) || base == 0x0491u)) shift = !shift;
    level = group * 4 + (shift ? 1 : 0);
    if ((window->raw_modifiers & 128u) != 0) level += 2;
    if (window->key_symbols[key][level]) return (int32_t)window->key_symbols[key][level];
    if (window->key_symbols[key][group * 4]) return (int32_t)window->key_symbols[key][group * 4];
    return host_canonical_key_code(key);
}

static int32_t host_handle_message(host_window *window, int32_t slot, host_event *event) {
    uint32_t object;
    uint16_t opcode;
    uint8_t *payload;
    int32_t length;
    int32_t status = host_read_message(window, &object, &opcode, &payload, &length);
    int32_t received_fd = host_received_fd;
    int32_t index;
    host_received_fd = -1;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    if (status == TETRA_BUSY) return 0;
#endif
    if (status != TETRA_OK) return -status;
    if (received_fd >= 0 && !(object == window->keyboard && opcode == 0) && !(object == window->data_source && opcode == 1)) {
        host_syscall3(SYS_CLOSE, received_fd, 0, 0);
        received_fd = -1;
    }
    event->kind = 0;
    event->window = 0;
    event->code = 0;
    event->x = 0;
    event->y = 0;
    event->modifiers = 0;
    event->timestamp = 0;
    event->flags = 0;
    event->serial = 0;
    event->text_len = 0;
    for (index = 0; index < HOST_FRAME_BUFFERS; index++) {
        host_frame *frame = &window->frames[index];
        if (frame->buffer_id != 0 && object == frame->buffer_id && opcode == 0) {
            frame->busy = 0;
            frame->lease_epoch++;
            if (frame->lease_epoch == 0) frame->lease_epoch = 1;
            return 0;
        }
    }
    if (object == window->wm_base && opcode == 0) {
        uint8_t pong[4];
        if (length < 4) return -TETRA_INVALID;
        host_put_u32(pong, host_u32(payload));
        return host_send(window, window->wm_base, 3, pong, 4) == TETRA_OK ? 0 : -TETRA_STATE;
    }
    if (object == window->xdg_surface && opcode == 0) {
        uint8_t ack[4];
        if (length < 4) return -TETRA_INVALID;
        window->configure_serial = host_u32(payload);
        host_put_u32(ack, window->configure_serial);
        return host_send(window, window->xdg_surface, 4, ack, 4) == TETRA_OK ? 0 : -TETRA_STATE;
    }
    if (window->frame_callback && object == window->frame_callback && opcode == 0) {
        if (length < 4) return -TETRA_INVALID;
        window->frame_callback = 0;
        event->kind = 17;
        event->timestamp = (int32_t)host_u32(payload);
    }
    if (window->presentation && object == window->presentation && opcode == 0) {
        if (length < 4) return -TETRA_INVALID;
        window->presentation_clock_id = host_u32(payload);
        return 0;
    }
    {
        int32_t feedback_slot = -1;
        for (index = 0; index < HOST_FRAME_BUFFERS; index++) {
            if (window->presentation_feedback[index] && object == window->presentation_feedback[index]) {
                feedback_slot = index;
                break;
            }
        }
        if (feedback_slot >= 0) {
        if (opcode == 0) return 0;
        if (opcode == 1) {
            if (length < 28) return -TETRA_INVALID;
            if (host_u32(payload + 8) >= 1000000000u || (host_u32(payload + 24) & ~15u) != 0) return -TETRA_INVALID;
            window->presentation_sec_hi = host_u32(payload);
            window->presentation_sec_lo = host_u32(payload + 4);
            window->presentation_nsec = host_u32(payload + 8);
            window->presentation_refresh_nsec = host_u32(payload + 12);
            window->presentation_seq_hi = host_u32(payload + 16);
            window->presentation_seq_lo = host_u32(payload + 20);
            window->presentation_flags = host_u32(payload + 24);
            window->last_presented_metrics = window->presentation_frame_metrics[feedback_slot];
            window->presentation_frame_metrics[feedback_slot].valid = 0;
            window->presentation_feedback[feedback_slot] = 0;
            window->presentation_feedback_count--;
            return 0;
        }
        if (opcode == 2) {
            if (length != 0) return -TETRA_INVALID;
            window->presentation_feedback[feedback_slot] = 0;
            window->presentation_frame_metrics[feedback_slot].valid = 0;
            window->presentation_feedback_count--;
            window->presentation_discarded++;
            return 0;
        }
        return -TETRA_INVALID;
        }
    }
    if (object == window->seat && opcode == 0 && length >= 4) {
        return host_setup_seat_capabilities(window, host_u32(payload)) == TETRA_OK ? 0 : -TETRA_STATE;
    }
    if (object == window->fractional_scale && opcode == 0) {
        if (length < 4) return -TETRA_INVALID;
        if (host_apply_fractional_scale(window, host_u32(payload), event) != TETRA_OK) return -TETRA_INVALID;
    }
    if (object == window->pointer) {
        if (opcode == 0 && length >= 16) {
            window->pointer_serial = host_u32(payload);
            window->input_serial = window->pointer_serial;
            event->kind = 15;
            window->pointer_x_26_6 = (int32_t)host_u32(payload + 8) / 4;
            window->pointer_y_26_6 = (int32_t)host_u32(payload + 12) / 4;
            event->x = window->pointer_x_26_6;
            event->y = window->pointer_y_26_6;
        } else if (opcode == 1 && length >= 8) {
            window->pointer_serial = host_u32(payload);
            window->input_serial = window->pointer_serial;
            event->kind = 16;
        } else if (opcode == 2 && length >= 12) {
            event->kind = 4;
            event->timestamp = (int32_t)host_u32(payload);
            window->pointer_x_26_6 = (int32_t)host_u32(payload + 4) / 4;
            window->pointer_y_26_6 = (int32_t)host_u32(payload + 8) / 4;
            event->x = window->pointer_x_26_6;
            event->y = window->pointer_y_26_6;
            event->flags = 1;
        } else if (opcode == 3 && length >= 16) {
            uint32_t button = host_u32(payload + 8);
            uint32_t pressed = host_u32(payload + 12);
            window->pointer_serial = host_u32(payload);
            window->input_serial = window->pointer_serial;
            event->kind = pressed ? 2 : 3;
            event->timestamp = (int32_t)host_u32(payload + 4);
            event->code = button >= 0x110u && button <= 0x11fu ? (int32_t)(button - 0x10fu) : (int32_t)button;
            event->x = window->pointer_x_26_6;
            event->y = window->pointer_y_26_6;
            event->flags = 1;
        }
        event->modifiers = window->modifiers;
    } else if (object == window->keyboard) {
        if (opcode == 0 && length >= 8) {
            static const char signature[] = "xkb_keymap";
            uint32_t format = host_u32(payload);
            int32_t keymap_bytes = (int32_t)host_u32(payload + 4);
            const uint8_t *mapping;
            uint32_t hash = 2166136261u;
            if (format != 1 || received_fd < 0 || keymap_bytes < 12 || keymap_bytes > 1024 * 1024) {
                if (received_fd >= 0) host_syscall3(SYS_CLOSE, received_fd, 0, 0);
                return -TETRA_INVALID;
            }
            mapping = host_mmap_read(received_fd, keymap_bytes);
            if (!mapping) {
                host_syscall3(SYS_CLOSE, received_fd, 0, 0);
                return -TETRA_STATE;
            }
            for (index = 0; index < 10; index++) {
                if (mapping[index] != (uint8_t)signature[index]) {
                    host_syscall3(SYS_MUNMAP, (long)mapping, keymap_bytes, 0);
                    host_syscall3(SYS_CLOSE, received_fd, 0, 0);
                    return -TETRA_INVALID;
                }
            }
            if (mapping[keymap_bytes - 1] != 0) {
                host_syscall3(SYS_MUNMAP, (long)mapping, keymap_bytes, 0);
                host_syscall3(SYS_CLOSE, received_fd, 0, 0);
                return -TETRA_INVALID;
            }
            for (index = 0; index < keymap_bytes - 1; index++) hash = (hash ^ mapping[index]) * 16777619u;
            if (host_parse_xkb_symbols(window, mapping, keymap_bytes) != TETRA_OK) {
                host_syscall3(SYS_MUNMAP, (long)mapping, keymap_bytes, 0);
                host_syscall3(SYS_CLOSE, received_fd, 0, 0);
                return -TETRA_INVALID;
            }
            host_syscall3(SYS_MUNMAP, (long)mapping, keymap_bytes, 0);
            host_syscall3(SYS_CLOSE, received_fd, 0, 0);
            window->keymap_bytes = keymap_bytes;
            window->keymap_hash = hash;
        } else if (opcode == 2 && length >= 8) {
            window->keyboard_focused = 0;
            if (host_atspi_sync_accessibility_focus(window) != TETRA_OK) return -TETRA_STATE;
            event->kind = 15;
        } else if (opcode == 3 && length >= 16) {
            event->kind = host_u32(payload + 12) ? 6 : 7;
            event->timestamp = (int32_t)host_u32(payload + 4);
            event->code = host_layout_key_code(window, host_u32(payload + 8));
            window->input_serial = host_u32(payload);
            event->modifiers = window->modifiers;
        } else if (opcode == 4 && length >= 20) {
            window->raw_modifiers = host_u32(payload + 4) | host_u32(payload + 8) | host_u32(payload + 12);
            window->raw_group = host_u32(payload + 16);
            window->modifiers = 0;
            if (window->raw_modifiers & 1u) window->modifiers |= 1;
            if (window->raw_modifiers & 4u) window->modifiers |= 2;
            if (window->raw_modifiers & 8u) window->modifiers |= 4;
            if (window->raw_modifiers & 64u) window->modifiers |= 8;
        } else if (opcode == 1 && length >= 4) {
            window->keyboard_focused = 1;
            if (host_atspi_sync_accessibility_focus(window) != TETRA_OK) return -TETRA_STATE;
            event->kind = 16;
        }
    } else if (object == window->text_input) {
        if (opcode == 0) {
            event->kind = 9;
        } else if (opcode == 1) {
            event->kind = 12;
        } else if ((opcode == 2 || opcode == 3) && length >= 4) {
            uint32_t string_bytes = host_u32(payload);
            int32_t text_bytes;
            if (string_bytes == 0 || string_bytes > (uint32_t)(length - 4) || string_bytes > 257) return -TETRA_INVALID;
            text_bytes = (int32_t)string_bytes - 1;
            for (index = 0; index < text_bytes; index++) event->text[index] = payload[4 + index];
            event->text_len = text_bytes;
            event->kind = opcode == 2 ? 10 : 11;
        }
    } else if (object == window->data_device) {
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
        if (opcode == 0 && length >= 4) {
            if (window->pending_offer != 0) host_send(window, window->pending_offer, 2, NULL, 0);
            window->pending_offer = host_u32(payload);
            window->pending_offer_has_text = 0;
        } else if (opcode == 1 && length >= 20 && window->pending_offer == host_u32(payload + 16)) {
            // This host does not use drag offers.
            if (window->pending_offer != 0) host_send(window, window->pending_offer, 2, NULL, 0);
            window->pending_offer = 0;
        } else if (opcode == 5 && length >= 4) {
            uint32_t offer = host_u32(payload);
            if (offer != window->selection_offer) {
                if (window->selection_offer != 0) {
                    host_send(window, window->selection_offer, 2, NULL, 0);
                }
                window->selection_offer = offer;
                window->selection_has_text = offer != 0 && offer == window->pending_offer &&
                    window->pending_offer_has_text;
            }
            if (offer == window->pending_offer) window->pending_offer = 0;
        }
#else
        if (opcode == 0 && length >= 4) {
            window->selection_offer = host_u32(payload);
            window->selection_has_text = 0;
        } else if (opcode == 5 && length >= 4) {
            uint32_t offer = host_u32(payload);
            if (offer == 0) {
                window->selection_offer = 0;
                window->selection_has_text = 0;
            } else if (offer != window->selection_offer) {
                window->selection_offer = offer;
                window->selection_has_text = 0;
            }
        }
#endif
    } else if (opcode == 0 && length >= 4 && (object == window->selection_offer
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
            || object == window->pending_offer
#endif
            )) {
        static const char plain[] = "text/plain";
        static const char utf8_plain[] = "text/plain;charset=utf-8";
        uint32_t string_bytes = host_u32(payload);
        if ((string_bytes == 11 && length >= 15 && host_bytes_equal((const char *)payload + 4, plain, 10)) ||
            (string_bytes == 25 && length >= 29 && host_bytes_equal((const char *)payload + 4, utf8_plain, 24))) {
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
            if (object == window->pending_offer) window->pending_offer_has_text = 1;
            else
#endif
                window->selection_has_text = 1;
        }
    } else if (object == window->data_source) {
        if (opcode == 1 && received_fd >= 0) {
            if (window->clipboard_bytes && window->clipboard_length > 0) host_write_all(received_fd, window->clipboard_bytes, window->clipboard_length);
            host_syscall3(SYS_CLOSE, received_fd, 0, 0);
            received_fd = -1;
        } else if (opcode == 2) {
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
            if (object != 0) host_send(window, object, 1, NULL, 0);
#endif
            window->data_source = 0;
        }
    }
    if (object == window->toplevel && opcode == 1) {
        event->kind = 1;
    } else if (object == window->toplevel && opcode == 0 && length >= 12) {
        int32_t width = (int32_t)host_u32(payload);
        int32_t height = (int32_t)host_u32(payload + 4);
        if (width > 0 && height > 0) {
            int32_t physical_width;
            int32_t physical_height;
            if (width > 2147483647 / 64 || height > 2147483647 / 64) return -TETRA_INVALID;
            window->logical_width_26_6 = width * 64;
            window->logical_height_26_6 = height * 64;
            physical_width = host_scaled_pixels(window->logical_width_26_6, window->scale_26_6);
            physical_height = host_scaled_pixels(window->logical_height_26_6, window->scale_26_6);
            if (physical_width <= 0 || physical_height <= 0) return -TETRA_INVALID;
            window->physical_width = physical_width;
            window->physical_height = physical_height;
            if (window->viewport && host_set_viewport_destination(window) != TETRA_OK) return -TETRA_STATE;
            event->kind = 13;
            event->x = window->logical_width_26_6;
            event->y = window->logical_height_26_6;
        }
    } else if (object == 1 && opcode == 0) {
        return -TETRA_STATE;
    }
    if (event->kind != 0) {
        event->window = (int32_t)(window->epoch * 64u + (uint32_t)slot + 1u);
        event->serial = (int32_t)host_event_serial++;
        if (host_event_serial == 0) host_event_serial = 1;
    }
    return event->kind != 0 ? 1 : 0;
}

static int32_t host_event_packet_required_words(int32_t event_count, const host_event *events) {
    int32_t text_bytes = 0;
    int32_t index;
    for (index = 0; index < event_count; index++) {
        if (events[index].text_len < 0 || events[index].text_len > 256 || text_bytes > 1048576 - events[index].text_len) return -1;
        text_bytes += events[index].text_len;
    }
    return 8 + event_count * 12 + (text_bytes + 2) / 3;
}

static void host_write_event_packet(int32_t *out, int32_t event_count, const host_event *events) {
    int32_t total = host_event_packet_required_words(event_count, events);
    int32_t text_bytes = 0;
    int32_t text_offset = 0;
    int32_t index;
    int32_t field;
    for (index = 0; index < event_count; index++) text_bytes += events[index].text_len;
    for (index = 0; index < total; index++) out[index] = 0;
    out[0] = 844125765;
    out[1] = 2;
    out[2] = total;
    out[3] = event_count;
    out[4] = text_bytes;
    out[5] = 0;
    out[6] = (int32_t)host_event_sequence++;
    if (host_event_sequence == 0) host_event_sequence = 1;
    for (index = 0; index < event_count; index++) {
        int32_t base = 8 + index * 12;
        const int32_t *source = &events[index].kind;
        for (field = 0; field < 8; field++) out[base + field] = source[field];
        out[base + 8] = events[index].serial;
        out[base + 9] = text_offset;
        out[base + 10] = events[index].text_len;
        out[base + 11] = 0;
        for (field = 0; field < events[index].text_len; field++) {
            int32_t byte_index = text_offset + field;
            int32_t word = 8 + event_count * 12 + byte_index / 3;
            int32_t shift = (byte_index % 3) * 8;
            out[word] |= (int32_t)events[index].text[field] << shift;
        }
        text_offset += events[index].text_len;
    }
}

static void host_store_event(host_event *destination, const host_event *source) {
    volatile uint8_t *text;
    int32_t index;
    destination->kind = source->kind;
    destination->window = source->window;
    destination->code = source->code;
    destination->x = source->x;
    destination->y = source->y;
    destination->modifiers = source->modifiers;
    destination->timestamp = source->timestamp;
    destination->flags = source->flags;
    destination->serial = source->serial;
    destination->text_len = source->text_len;
    text = destination->text;
    for (index = 0; index < source->text_len; index++) text[index] = source->text[index];
}

static int32_t host_queue_event(const host_event *event) {
    if (event->kind == 4 && event->text_len == 0 && host_pending_event_count > 0) {
        host_event *tail = &host_pending_events[host_pending_event_count - 1];
        if (tail->kind == 4 && tail->window == event->window && tail->code == event->code && tail->flags == event->flags && tail->text_len == 0) {
            host_store_event(tail, event);
            return TETRA_OK;
        }
    }
    if (host_pending_event_count >= HOST_MAX_PENDING_EVENTS) return TETRA_CAPACITY;
    host_store_event(&host_pending_events[host_pending_event_count], event);
    host_pending_event_count++;
    return TETRA_OK;
}

static int32_t host_queue_accessibility_event(host_window *window, const uint8_t *record, int32_t kind) {
    host_event event;
    int32_t slot;
    if (!window || !record || (kind != 19 && kind != 21)) return TETRA_INVALID;
    slot = (int32_t)(window - host_windows);
    if (slot < 0 || slot >= HOST_MAX_WINDOWS || !window->active) return TETRA_STATE;
    event.kind = kind;
    event.window = (int32_t)(window->epoch * 64u + (uint32_t)slot + 1u);
    event.code = 0;
    event.x = (int32_t)host_u32(record);
    event.y = (int32_t)host_u32(record + 4);
    event.modifiers = 0;
    event.timestamp = 0;
    event.flags = 0;
    event.serial = (int32_t)host_event_serial++;
    event.text_len = 0;
    if (host_event_serial == 0) host_event_serial = 1;
    return host_queue_event(&event);
}

int32_t __tetra_surface_host_v2_wait_events(int32_t *out_words, int32_t out_capacity, int32_t *required_words, int32_t timeout_ms) {
    host_pollfd polls[HOST_MAX_WINDOWS + 2];
    int32_t slots[HOST_MAX_WINDOWS + 2];
    int32_t poll_count = 0;
    int32_t slot;
    long ready;
    if (!required_words || timeout_ms < -1) return TETRA_INVALID;
    for (slot = 0; slot < HOST_MAX_WINDOWS; slot++) {
        if (host_windows[slot].active && !host_windows[slot].disconnected) {
            polls[poll_count].fd = host_windows[slot].fd;
            polls[poll_count].events = HOST_POLL_IN;
            polls[poll_count].revents = 0;
            slots[poll_count] = slot;
            poll_count++;
        }
    }
    if (host_atspi_fd >= 0) {
        polls[poll_count].fd = host_atspi_fd;
        polls[poll_count].events = HOST_POLL_IN;
        polls[poll_count].revents = 0;
        slots[poll_count] = -1;
        poll_count++;
    }
    if (host_action_channel_state == 1 && host_action_command_fd >= 3) {
        polls[poll_count].fd = host_action_command_fd;
        polls[poll_count].events = HOST_POLL_IN;
        polls[poll_count].revents = 0;
        slots[poll_count] = -2;
        poll_count++;
    }
    if (poll_count > 0) {
        int32_t wait = host_pending_event_count > 0 ? 0 : timeout_ms;
        long deadline_ms = -1;
        if (wait > 0) {
            long started_ms = host_monotonic_milliseconds();
            if (started_ms < 0) return TETRA_STATE;
            deadline_ms = started_ms + wait;
        }
        do {
            int32_t poll_index;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
            int32_t pending[HOST_MAX_WINDOWS + 2] = {0};
            int32_t pending_count = 0;
            for (poll_index = 0; poll_index < poll_count; ++poll_index) {
                if (slots[poll_index] < 0 || polls[poll_index].fd < 0) continue;
                SurfaceWayland *wayland = host_windows[slots[poll_index]].wayland;
                if (wayland != NULL) {
                    pending[poll_index] = surface_wayland_pending(wayland);
                    if (pending[poll_index] != 0) ++pending_count;
                }
            }
            ready = host_syscall3(SYS_POLL, (long)polls, poll_count, pending_count > 0 ? 0 : wait);
#else
            ready = host_syscall3(SYS_POLL, (long)polls, poll_count, wait);
#endif
            if (ready == -HOST_ERRNO_EINTR) {
                if (deadline_ms >= 0) {
                    long current_ms = host_monotonic_milliseconds();
                    long remaining_ms;
                    if (current_ms < 0) return TETRA_STATE;
                    remaining_ms = deadline_ms - current_ms;
                    if (remaining_ms <= 0) break;
                    wait = (int32_t)remaining_ms;
                }
                continue;
            }
            if (ready < 0) return TETRA_STATE;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
            for (poll_index = 0; poll_index < poll_count; ++poll_index) {
                if (pending[poll_index] != 0) {
                    polls[poll_index].revents |= pending[poll_index] > 0
                        ? HOST_POLL_IN : HOST_POLL_ERROR;
                }
            }
            ready += pending_count;
#endif
            if (ready == 0) break;
            for (poll_index = 0; poll_index < poll_count && host_pending_event_count < HOST_MAX_PENDING_EVENTS; poll_index++) {
                if (polls[poll_index].revents & (HOST_POLL_ERROR | HOST_POLL_HANGUP | HOST_POLL_INVALID)) {
                    if (slots[poll_index] == -2) {
                        host_action_channel_state = -1;
                        return TETRA_STATE;
                    }
                    if (slots[poll_index] == -1) {
                        host_syscall3(SYS_CLOSE, host_atspi_fd, 0, 0);
                        host_atspi_fd = -1;
                        host_atspi_embedded = 0;
                        polls[poll_index].fd = -1;
                        continue;
                    }
                    host_window *window = &host_windows[slots[poll_index]];
                    host_event event;
                    event.kind = 18;
                    event.window = (int32_t)(window->epoch * 64u + (uint32_t)slots[poll_index] + 1u);
                    event.code = 0;
                    event.x = 0;
                    event.y = 0;
                    event.modifiers = 0;
                    event.timestamp = 0;
                    event.flags = polls[poll_index].revents;
                    event.serial = (int32_t)host_event_serial++;
                    event.text_len = 0;
                    if (host_event_serial == 0) host_event_serial = 1;
                    window->disconnected = 1;
                    polls[poll_index].fd = -1;
                    if (host_queue_event(&event) != TETRA_OK) return TETRA_CAPACITY;
                } else if (polls[poll_index].revents & HOST_POLL_IN) {
                    if (slots[poll_index] == -2) {
                        host_event event;
                        int32_t handled = host_action_channel_read_command(&event);
                        if (handled < 0) return -handled;
                        if (handled > 0 && host_queue_event(&event) != TETRA_OK) {
                            host_action_channel_state = -1;
                            return TETRA_CAPACITY;
                        }
                        polls[poll_index].revents = 0;
                        continue;
                    }
                    if (slots[poll_index] == -1) {
                        int32_t dispatch_status = host_atspi_dispatch_once();
                        if (dispatch_status != TETRA_OK && dispatch_status != TETRA_UNSUPPORTED) return dispatch_status;
                        polls[poll_index].revents = 0;
                        continue;
                    }
                    host_event event;
                    int32_t handled = host_handle_message(&host_windows[slots[poll_index]], slots[poll_index], &event);
                    if (handled < 0) return -handled;
                    if (handled > 0 && host_queue_event(&event) != TETRA_OK) return TETRA_CAPACITY;
                }
                polls[poll_index].revents = 0;
            }
            wait = 0;
        } while (host_pending_event_count < HOST_MAX_PENDING_EVENTS);
    }
    *required_words = host_event_packet_required_words(host_pending_event_count, host_pending_events);
    if (*required_words < 8) return TETRA_INVALID;
    if (!out_words || out_capacity < *required_words) return TETRA_CAPACITY;
    host_write_event_packet(out_words, host_pending_event_count, host_pending_events);
    host_pending_event_count = 0;
    return TETRA_OK;
}

int32_t __tetra_surface_host_v2_resource_upload(int32_t window_handle, const int32_t *metadata, int32_t metadata_words, const uint8_t *bytes, int32_t byte_count, int32_t *out_handle) {
    int32_t index;
    int32_t offset;
    host_resource *resource;
    long mapping;
    if (host_slot_from_handle(window_handle) < 0) return TETRA_STATE;
    if (!metadata || !bytes || !out_handle || metadata_words < 8 || metadata_words > 16 || byte_count <= 0 || byte_count > HOST_MAX_RESOURCE_BYTES) return TETRA_INVALID;
    if (byte_count > HOST_MAX_RESOURCE_BYTES - host_resource_bytes) return TETRA_CAPACITY;
    for (index = 0; index < HOST_MAX_RESOURCES && host_resources[index].bytes; index++) {}
    if (index == HOST_MAX_RESOURCES) return TETRA_CAPACITY;
    mapping = host_syscall6(SYS_MMAP, 0, byte_count, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (mapping < 0) return TETRA_STATE;
    resource = &host_resources[index];
    resource->bytes = (uint8_t *)mapping;
    for (offset = 0; offset < byte_count; offset++) resource->bytes[offset] = bytes[offset];
    for (offset = 0; offset < metadata_words; offset++) resource->metadata[offset] = metadata[offset];
    if (resource->epoch == 0) resource->epoch = 1;
    resource->length = byte_count;
    resource->window_handle = window_handle;
    resource->metadata_words = metadata_words;
    host_resource_bytes += byte_count;
    *out_handle = (int32_t)(resource->epoch * 128u + (uint32_t)index + 1u);
    return TETRA_OK;
}

int32_t __tetra_surface_host_v2_resource_release(int32_t window_handle, int32_t resource_handle) {
    int32_t index = resource_handle % 128 - 1;
    uint32_t epoch = (uint32_t)(resource_handle / 128);
    host_resource *resource;
    if (host_slot_from_handle(window_handle) < 0) return TETRA_STATE;
    if (resource_handle <= 0 || index < 0 || index >= HOST_MAX_RESOURCES) return TETRA_STATE;
    resource = &host_resources[index];
    if (!resource->bytes || resource->epoch != epoch || resource->window_handle != window_handle) return TETRA_STATE;
    host_syscall3(SYS_MUNMAP, (long)resource->bytes, resource->length, 0);
    host_resource_bytes -= resource->length;
    resource->bytes = NULL;
    resource->length = 0;
    resource->window_handle = 0;
    resource->metadata_words = 0;
    resource->epoch++;
    if (resource->epoch == 0) resource->epoch = 1;
    return TETRA_OK;
}

int32_t __tetra_surface_host_v2_set_cursor(int32_t window_handle, int32_t cursor) {
    static const uint8_t shapes[8] = {1, 4, 9, 8, 16, 17, 26, 27};
    int32_t slot = host_slot_from_handle(window_handle);
    host_window *window;
    uint8_t payload[8];
    if (slot < 0) return TETRA_STATE;
    if (cursor < 0 || cursor >= 8) return TETRA_INVALID;
    window = &host_windows[slot];
    if (window->disconnected) return TETRA_STATE;
    if (!window->cursor_shape_device) return TETRA_UNSUPPORTED;
    if (!window->pointer_serial) return TETRA_STATE;
    host_put_u32(payload, window->pointer_serial);
    host_put_u32(payload + 4, shapes[cursor]);
    return host_send(window, window->cursor_shape_device, 1, payload, 8);
}

int32_t __tetra_surface_host_v2_clipboard(int32_t window_handle, int32_t operation, uint8_t *bytes, int32_t byte_capacity, int32_t *required_bytes) {
    static const char mime[] = "text/plain;charset=utf-8";
    int32_t slot = host_slot_from_handle(window_handle);
    host_window *window;
    uint8_t payload[40];
    int32_t payload_length;
    if (slot < 0) return TETRA_STATE;
    if (operation < 1 || operation > 2 || byte_capacity < 0 || !required_bytes || (byte_capacity > 0 && !bytes)) return TETRA_INVALID;
    if (byte_capacity > HOST_MAX_CLIPBOARD_BYTES) return TETRA_CAPACITY;
    window = &host_windows[slot];
    if (window->disconnected) return TETRA_STATE;
    *required_bytes = 0;
    if (!window->data_device_manager || !window->data_device) return TETRA_UNSUPPORTED;
    if (operation == 1) {
        uint32_t source;
        uint8_t *mapping = NULL;
        int32_t index;
        if (!host_valid_utf8(bytes, byte_capacity)) return TETRA_INVALID;
        if (!window->input_serial) return TETRA_STATE;
        if (byte_capacity > 0) {
            long result = host_syscall6(SYS_MMAP, 0, byte_capacity, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
            if (result < 0) return TETRA_STATE;
            mapping = (uint8_t *)result;
            for (index = 0; index < byte_capacity; index++) mapping[index] = bytes[index];
        }
        if (window->data_source) host_send(window, window->data_source, 1, NULL, 0);
        source = host_new_id(window);
        if (host_send_new_id(window, window->data_device_manager, 0, source) != TETRA_OK) {
            if (mapping) host_syscall3(SYS_MUNMAP, (long)mapping, byte_capacity, 0);
            return TETRA_STATE;
        }
        payload_length = host_append_string(payload, 0, mime, 24);
        if (host_send(window, source, 0, payload, payload_length) != TETRA_OK) {
            if (mapping) host_syscall3(SYS_MUNMAP, (long)mapping, byte_capacity, 0);
            return TETRA_STATE;
        }
        host_put_u32(payload, source);
        host_put_u32(payload + 4, window->input_serial);
        if (host_send(window, window->data_device, 1, payload, 8) != TETRA_OK) {
            if (mapping) host_syscall3(SYS_MUNMAP, (long)mapping, byte_capacity, 0);
            return TETRA_STATE;
        }
        host_clear_clipboard(window);
        window->clipboard_bytes = mapping;
        window->clipboard_length = byte_capacity;
        window->clipboard_capacity = byte_capacity;
        window->clipboard_valid = 1;
        window->data_source = source;
        *required_bytes = byte_capacity;
        return TETRA_OK;
    }
    if (window->clipboard_valid && (window->data_source || window->clipboard_offer == window->selection_offer)) {
        *required_bytes = window->clipboard_length;
        if (byte_capacity < window->clipboard_length) return TETRA_CAPACITY;
        {
            int32_t index;
            for (index = 0; index < window->clipboard_length; index++) bytes[index] = window->clipboard_bytes[index];
        }
        return TETRA_OK;
    }
    if (!window->selection_offer || !window->selection_has_text) return TETRA_UNSUPPORTED;
    {
        int32_t pipes[2];
        long mapping_result;
        uint8_t *mapping;
        int32_t length = 0;
        if (host_syscall3(SYS_PIPE2, (long)pipes, SOCK_CLOEXEC, 0) < 0) return TETRA_STATE;
        payload_length = host_append_string(payload, 0, mime, 24);
        if (host_send_fd(window, window->selection_offer, 1, payload, payload_length, pipes[1]) != TETRA_OK) {
            host_syscall3(SYS_CLOSE, pipes[0], 0, 0); host_syscall3(SYS_CLOSE, pipes[1], 0, 0);
            return TETRA_STATE;
        }
        host_syscall3(SYS_CLOSE, pipes[1], 0, 0);
        mapping_result = host_syscall6(SYS_MMAP, 0, HOST_MAX_CLIPBOARD_BYTES + 1, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
        if (mapping_result < 0) { host_syscall3(SYS_CLOSE, pipes[0], 0, 0); return TETRA_STATE; }
        mapping = (uint8_t *)mapping_result;
        for (;;) {
            host_pollfd pollfd;
            long ready;
            long count;
            pollfd.fd = pipes[0]; pollfd.events = HOST_POLL_IN; pollfd.revents = 0;
            ready = host_syscall3(SYS_POLL, (long)&pollfd, 1, 1000);
            if (ready <= 0 || (pollfd.revents & (HOST_POLL_ERROR | HOST_POLL_INVALID))) {
                host_syscall3(SYS_CLOSE, pipes[0], 0, 0); host_syscall3(SYS_MUNMAP, (long)mapping, HOST_MAX_CLIPBOARD_BYTES + 1, 0);
                return TETRA_STATE;
            }
            count = host_syscall3(SYS_READ, pipes[0], (long)(mapping + length), HOST_MAX_CLIPBOARD_BYTES + 1 - length);
            if (count < 0 || count > HOST_MAX_CLIPBOARD_BYTES + 1 - length) {
                host_syscall3(SYS_CLOSE, pipes[0], 0, 0); host_syscall3(SYS_MUNMAP, (long)mapping, HOST_MAX_CLIPBOARD_BYTES + 1, 0);
                return TETRA_STATE;
            }
            if (count == 0) break;
            length += (int32_t)count;
            if (length > HOST_MAX_CLIPBOARD_BYTES) break;
        }
        host_syscall3(SYS_CLOSE, pipes[0], 0, 0);
        if (length > HOST_MAX_CLIPBOARD_BYTES) {
            *required_bytes = HOST_MAX_CLIPBOARD_BYTES + 1;
            host_syscall3(SYS_MUNMAP, (long)mapping, HOST_MAX_CLIPBOARD_BYTES + 1, 0);
            return TETRA_CAPACITY;
        }
        if (!host_valid_utf8(mapping, length)) { host_syscall3(SYS_MUNMAP, (long)mapping, HOST_MAX_CLIPBOARD_BYTES + 1, 0); return TETRA_INVALID; }
        host_clear_clipboard(window);
        window->clipboard_bytes = mapping;
        window->clipboard_length = length;
        window->clipboard_capacity = HOST_MAX_CLIPBOARD_BYTES + 1;
        window->clipboard_offer = window->selection_offer;
        window->clipboard_valid = 1;
        *required_bytes = length;
        if (byte_capacity < length) return TETRA_CAPACITY;
        {
            int32_t index;
            for (index = 0; index < length; index++) bytes[index] = mapping[index];
        }
    }
    return TETRA_OK;
}

static int32_t host_settings_path(const uint8_t *key, int32_t key_length, char *path, int32_t capacity, int32_t temporary) {
    static const char prefix[] = ".tetra-surface-state-v2.";
    int32_t prefix_length = 24;
    int32_t index;
    if (!key || key_length < 1 || key_length > 64 || !path || capacity < prefix_length + key_length + (temporary ? 5 : 1)) return TETRA_INVALID;
    for (index = 0; index < key_length; index++) {
        uint8_t value = key[index];
        if (!((value >= 'a' && value <= 'z') || (value >= '0' && value <= '9') || value == '.' || value == '_' || value == '-')) return TETRA_INVALID;
    }
    for (index = 0; index < prefix_length; index++) path[index] = prefix[index];
    for (index = 0; index < key_length; index++) path[prefix_length + index] = (char)key[index];
    index = prefix_length + key_length;
    if (temporary) { path[index++] = '.'; path[index++] = 't'; path[index++] = 'm'; path[index++] = 'p'; }
    path[index] = 0;
    return TETRA_OK;
}

int32_t __tetra_surface_host_v2_settings(int32_t window_handle, int32_t operation, const uint8_t *key, int32_t key_length, uint8_t *bytes, int32_t byte_capacity, int32_t *required_bytes) {
    char path[96];
    char temporary[96];
    int32_t status;
    if (host_slot_from_handle(window_handle) < 0) return TETRA_STATE;
    if (operation < 1 || operation > 2 || byte_capacity < 0 || byte_capacity > HOST_MAX_SETTINGS_BYTES || !required_bytes || (byte_capacity > 0 && !bytes)) return TETRA_INVALID;
    status = host_settings_path(key, key_length, path, 96, 0);
    if (status != TETRA_OK) return status;
    if (operation == 1) {
        int32_t fd;
        status = host_settings_path(key, key_length, temporary, 96, 1);
        if (status != TETRA_OK) return status;
        host_syscall6(SYS_UNLINKAT, AT_FDCWD, (long)temporary, 0, 0, 0, 0);
        fd = (int32_t)host_syscall6(SYS_OPENAT, AT_FDCWD, (long)temporary, O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC | O_NOFOLLOW, 0600, 0, 0);
        if (fd < 0) return TETRA_STATE;
        status = host_write_all(fd, bytes, byte_capacity);
        if (status == TETRA_OK && host_syscall3(SYS_FSYNC, fd, 0, 0) < 0) status = TETRA_STATE;
        if (host_syscall3(SYS_CLOSE, fd, 0, 0) < 0) status = TETRA_STATE;
        if (status == TETRA_OK && host_syscall6(SYS_RENAMEAT, AT_FDCWD, (long)temporary, AT_FDCWD, (long)path, 0, 0) < 0) status = TETRA_STATE;
        if (status != TETRA_OK) { host_syscall6(SYS_UNLINKAT, AT_FDCWD, (long)temporary, 0, 0, 0, 0); return status; }
        *required_bytes = byte_capacity;
        return TETRA_OK;
    }
    {
        int32_t fd = (int32_t)host_syscall6(SYS_OPENAT, AT_FDCWD, (long)path, O_RDONLY | O_CLOEXEC | O_NOFOLLOW, 0, 0, 0);
        long mapped;
        uint8_t *scratch;
        int32_t length = 0;
        if (fd == -2) { *required_bytes = 0; return TETRA_OK; }
        if (fd < 0) return TETRA_STATE;
        mapped = host_syscall6(SYS_MMAP, 0, HOST_MAX_SETTINGS_BYTES + 1, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
        if (mapped < 0) { host_syscall3(SYS_CLOSE, fd, 0, 0); return TETRA_STATE; }
        scratch = (uint8_t *)mapped;
        for (;;) {
            long count = host_syscall3(SYS_READ, fd, (long)(scratch + length), HOST_MAX_SETTINGS_BYTES + 1 - length);
            if (count < 0 || count > HOST_MAX_SETTINGS_BYTES + 1 - length) { status = TETRA_STATE; break; }
            if (count == 0) { status = TETRA_OK; break; }
            length += (int32_t)count;
            if (length > HOST_MAX_SETTINGS_BYTES) { status = TETRA_CAPACITY; break; }
        }
        host_syscall3(SYS_CLOSE, fd, 0, 0);
        *required_bytes = length;
        if (status == TETRA_OK && byte_capacity < length) status = TETRA_CAPACITY;
        if (status == TETRA_OK) {
            int32_t index;
            for (index = 0; index < length; index++) bytes[index] = scratch[index];
        }
        host_syscall3(SYS_MUNMAP, (long)scratch, HOST_MAX_SETTINGS_BYTES + 1, 0);
        return status;
    }
}

int32_t __tetra_surface_host_v2_ime(int32_t window_handle, int32_t operation, const int32_t *payload, int32_t payload_words, const uint8_t *text, int32_t text_bytes) {
    int32_t slot = host_slot_from_handle(window_handle);
    host_window *window;
    if (slot < 0) return TETRA_STATE;
    if (operation < 1 || operation > 3 || payload_words < 0 || text_bytes < 0 || text_bytes > 4096 || (payload_words > 0 && !payload) || (text_bytes > 0 && !text)) return TETRA_INVALID;
    window = &host_windows[slot];
    if (!window->text_input) return TETRA_UNSUPPORTED;
    if (operation == 1 || operation == 2) {
        if (host_send(window, window->text_input, operation, NULL, 0) != TETRA_OK || host_send(window, window->text_input, 7, NULL, 0) != TETRA_OK) return TETRA_STATE;
        return TETRA_OK;
    }
    if (payload_words < 6) return TETRA_CAPACITY;
    if (text_bytes > 0) {
        uint8_t surrounding[4140];
        int32_t offset = host_append_string(surrounding, 0, (const char *)text, text_bytes);
        if (payload[4] < 0 || payload[4] > text_bytes || payload[5] < 0 || payload[5] > text_bytes) return TETRA_INVALID;
        offset = host_append_u32(surrounding, offset, (uint32_t)payload[4]);
        offset = host_append_u32(surrounding, offset, (uint32_t)payload[5]);
        if (host_send(window, window->text_input, 3, surrounding, offset) != TETRA_OK) return TETRA_STATE;
    }
    {
        uint8_t rectangle[16];
        int32_t index;
        if (payload[2] < 0 || payload[3] < 0) return TETRA_INVALID;
        for (index = 0; index < 4; index++) host_put_u32(rectangle + index * 4, (uint32_t)payload[index]);
        if (host_send(window, window->text_input, 6, rectangle, 16) != TETRA_OK || host_send(window, window->text_input, 7, NULL, 0) != TETRA_OK) return TETRA_STATE;
    }
    return TETRA_OK;
}

int32_t __tetra_surface_host_v2_accessibility(int32_t window_handle, int32_t generation, const uint8_t *bytes, int32_t byte_count) {
    int32_t slot = host_slot_from_handle(window_handle);
    host_window *window;
    uint8_t *mapping;
    int32_t node_count, index;
    long result;
    if (slot < 0) return TETRA_STATE;
    window = &host_windows[slot];
    if (generation <= window->accessibility_generation || !host_validate_accessibility(bytes, byte_count, generation, &node_count)) return TETRA_INVALID;
    result = host_syscall6(SYS_MMAP, 0, byte_count, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (result < 0) return TETRA_STATE;
    mapping = (uint8_t *)result;
    for (index = 0; index < byte_count; index++) mapping[index] = bytes[index];
    host_clear_accessibility(window);
    window->accessibility_bytes = mapping;
    window->accessibility_length = byte_count;
    window->accessibility_generation = generation;
    window->accessibility_nodes = node_count;
    (void)host_try_connect_atspi();
    if (host_atspi_sync_accessibility_focus(window) != TETRA_OK) return TETRA_STATE;
    return TETRA_OK;
}

int32_t __tetra_surface_host_v2_metrics(int32_t window_handle, int32_t flags, int32_t *out_words, int32_t out_capacity) {
    int32_t slot = host_slot_from_handle(window_handle);
    host_window *window;
    int32_t index;
    int32_t busy = 0;
    if (slot < 0) return TETRA_STATE;
    if (!out_words) return TETRA_INVALID;
    window = &host_windows[slot];
    if (flags == 2) {
        if (out_capacity < 18) return TETRA_CAPACITY;
        for (index = 0; index < 18; index++) out_words[index] = 0;
        out_words[0] = 2;
        if (!window->last_presented_metrics.valid) return TETRA_OK;
        out_words[1] = 1;
        out_words[2] = window->last_presented_metrics.generation;
        out_words[3] = (int32_t)window->last_presented_metrics.flags;
        out_words[4] = window->last_presented_metrics.frame_build_micros;
        out_words[5] = window->last_presented_metrics.raster_micros;
        out_words[6] = window->last_presented_metrics.allocation_count;
        out_words[7] = window->last_presented_metrics.allocation_bytes;
        out_words[8] = window->last_presented_metrics.input_timestamp_ms;
        out_words[9] = window->last_presented_metrics.input_serial;
        out_words[10] = window->last_presented_metrics.worker_wakeups;
        out_words[11] = (int32_t)window->presentation_clock_id;
        out_words[12] = (int32_t)window->presentation_sec_hi;
        out_words[13] = (int32_t)window->presentation_sec_lo;
        out_words[14] = (int32_t)window->presentation_nsec;
        out_words[15] = (int32_t)window->presentation_seq_hi;
        out_words[16] = (int32_t)window->presentation_seq_lo;
        out_words[17] = (int32_t)window->presentation_flags;
        return TETRA_OK;
    }
    if (flags == 1) {
        if (out_capacity < 10) return TETRA_CAPACITY;
        out_words[0] = 2;
        out_words[1] = (int32_t)window->presentation_clock_id;
        out_words[2] = (int32_t)window->presentation_sec_hi;
        out_words[3] = (int32_t)window->presentation_sec_lo;
        out_words[4] = (int32_t)window->presentation_nsec;
        out_words[5] = (int32_t)window->presentation_refresh_nsec;
        out_words[6] = (int32_t)window->presentation_seq_hi;
        out_words[7] = (int32_t)window->presentation_seq_lo;
        out_words[8] = (int32_t)window->presentation_flags;
        out_words[9] = window->presentation_discarded;
        return TETRA_OK;
    }
    if (flags != 0) return TETRA_INVALID;
    if (out_capacity < 12) return TETRA_CAPACITY;
    for (index = 0; index < HOST_FRAME_BUFFERS; index++) if (window->frames[index].busy) busy++;
    out_words[0] = 2;
    out_words[1] = window->logical_width_26_6;
    out_words[2] = window->logical_height_26_6;
    out_words[3] = window->scale_26_6;
    out_words[4] = window->physical_width;
    out_words[5] = window->physical_height;
    out_words[6] = window->physical_width * 4;
    out_words[7] = 1;
    out_words[8] = window->present_count;
    out_words[9] = busy;
    out_words[10] = HOST_FRAME_BUFFERS;
    out_words[11] = 0;
    return TETRA_OK;
}

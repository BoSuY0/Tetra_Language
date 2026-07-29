package buildnative

import "testing"

func TestSurfaceHostV2LinuxReadsExternalClipboardOfferThroughFD(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "clipboard-external", `
#include <stdint.h>
#include <sys/socket.h>
#include <sys/wait.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#include "native/surface_host_v2_linux_x64.c"

static int source_process(int socket_fd) {
    uint8_t bytes[64] = {0};
    uint8_t control[CMSG_SPACE(sizeof(int))];
    struct iovec iov = {.iov_base = bytes, .iov_len = sizeof(bytes)};
    struct msghdr message = {0};
    struct cmsghdr *header;
    int target_fd;
    message.msg_iov = &iov;
    message.msg_iovlen = 1;
    message.msg_control = control;
    message.msg_controllen = sizeof(control);
    if (recvmsg(socket_fd, &message, 0) < 40) return 20;
    if (host_u32(bytes) != 77 || host_u32(bytes + 4) != ((40u << 16) | 1u)) return 21;
    header = CMSG_FIRSTHDR(&message);
    if (!header || header->cmsg_level != SOL_SOCKET || header->cmsg_type != SCM_RIGHTS) return 22;
    target_fd = *(int *)CMSG_DATA(header);
    {
        const uint8_t text[2] = {0xd1, 0x97};
        if (write(target_fd, text, 2) != 2) return 23;
    }
    close(target_fd);
    return 0;
}

int main(void) {
    int sockets[2];
    int32_t required = 0;
    uint8_t short_out[1] = {0};
    uint8_t out[2] = {0};
    pid_t child;
    int child_status = 0;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    child = fork();
    if (child < 0) return 2;
    if (child == 0) {
        int status;
        close(sockets[1]);
        status = source_process(sockets[0]);
        close(sockets[0]);
        _exit(status);
    }
    close(sockets[0]);
    host_windows[0].fd = sockets[1];
    host_windows[0].active = 1;
    host_windows[0].epoch = 1;
    host_windows[0].data_device_manager = 60;
    host_windows[0].data_device = 61;
    host_windows[0].selection_offer = 77;
    host_windows[0].selection_has_text = 1;
    if (__tetra_surface_host_v2_clipboard(65, 2, short_out, 1, &required) != TETRA_CAPACITY || required != 2) return 3;
    if (__tetra_surface_host_v2_clipboard(65, 2, out, 2, &required) != TETRA_OK || out[0] != 0xd1 || out[1] != 0x97) return 4;
    if (waitpid(child, &child_status, 0) != child || !WIFEXITED(child_status) || WEXITSTATUS(child_status) != 0) return 5;
    host_clear_clipboard(&host_windows[0]);
    host_windows[0].active = 0;
    close(sockets[1]);
    return 0;
}
`)
}

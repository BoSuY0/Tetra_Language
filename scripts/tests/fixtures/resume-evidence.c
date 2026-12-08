/* Run one compiler-produced test program through its Linux evidence stop. */
#include <errno.h>
#include <signal.h>
#include <stdio.h>
#include <sys/wait.h>
#include <unistd.h>

int main(int argc, char **argv)
{
    if (argc < 2)
        return 2;
    pid_t child = fork();
    if (child < 0)
        return 2;
    if (child == 0) {
        execv(argv[1], argv + 1);
        perror("execv");
        _exit(127);
    }
    int stopped = 0;
    for (;;) {
        int status;
        pid_t result = waitpid(child, &status, WUNTRACED);
        if (result < 0 && errno == EINTR)
            continue;
        if (result != child)
            return 2;
        if (WIFEXITED(status))
            return stopped ? WEXITSTATUS(status) : 125;
        if (WIFSIGNALED(status))
            return 128 + WTERMSIG(status);
        if (!WIFSTOPPED(status) || WSTOPSIG(status) != SIGSTOP || stopped != 0) {
            kill(child, SIGKILL);
            waitpid(child, NULL, 0);
            return 125;
        }
        stopped = 1;
        if (kill(child, SIGCONT) != 0)
            return 2;
    }
}

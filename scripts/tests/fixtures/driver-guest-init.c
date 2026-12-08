// SPDX-License-Identifier: GPL-2.0
/* Init for the disposable Linux guest in driver-qemu-smoke.sh. */
#include <errno.h>
#include <fcntl.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/mount.h>
#include <sys/reboot.h>
#include <sys/stat.h>
#include <sys/wait.h>
#include <unistd.h>

static int command(const char *path, char *name, char *argument)
{
	char *args[] = {name, argument, NULL};
	pid_t pid = fork();
	int status;

	if (pid == 0) {
		execv(path, args);
		perror(path);
		_exit(127);
	}
	if (pid < 0 || waitpid(pid, &status, 0) < 0)
		return 1;
	if (!WIFEXITED(status))
		return 1;
	if (WEXITSTATUS(status) != 0)
		fprintf(stderr, "%s exited with status %d\n", name, WEXITSTATUS(status));
	return WEXITSTATUS(status);
}

static int verify_ring(void)
{
	unsigned char first[220], second[110], data[256];
	unsigned int used;
	int fd = open("/dev/tetra_ring", O_RDWR);
	bool valid;

	if (fd < 0) {
		perror("open /dev/tetra_ring");
		return 1;
	}
	for (size_t i = 0; i < sizeof(first); i++)
		first[i] = (unsigned char)i;
	for (size_t i = 0; i < sizeof(second); i++)
		second[i] = (unsigned char)(0xff - i);
	valid = read(fd, data, 1) == 0 &&
		write(fd, first, sizeof(first)) == sizeof(first) &&
		read(fd, data, 200) == 200 &&
		memcmp(data, first, 200) == 0 &&
		write(fd, second, sizeof(second)) == sizeof(second) &&
		ioctl(fd, _IOR('T', 1, uint32_t), &used) == 0 && used == 130 &&
		read(fd, data, sizeof(data)) == 130 &&
		memcmp(data, first + 200, 20) == 0 &&
		memcmp(data + 20, second, sizeof(second)) == 0 &&
		read(fd, data, 1) == 0 &&
		ioctl(fd, _IO('T', 2), 0) == -1 && errno == ENOTTY;
	close(fd);
	if (!valid) {
		fputs("Tetra ring device check failed\n", stderr);
		return 1;
	}
	puts("Tetra ring write, read, wrap and ioctl passed");
	return 0;
}

static int load_dependencies(void)
{
	FILE *list = fopen("/modules.list", "r");
	char path[128];
	if (!list)
		return 1;
	while (fgets(path, sizeof(path), list)) {
		char *end = strchr(path, '\n');
		if (!end) {
			fclose(list);
			return 1;
		}
		*end = '\0';
		if (command("/bin/kmod", "insmod", path) != 0) {
			fclose(list);
			return 1;
		}
	}
	int failed = ferror(list);
	fclose(list);
	return failed;
}

int main(void)
{
	int out, failed = 1;

	if (mount("devtmpfs", "/dev", "devtmpfs", 0, NULL) < 0)
		goto done;
	out = open("/dev/console", O_RDWR);
	if (out >= 0) {
		for (int fd = 0; fd < 3; fd++)
			dup2(out, fd);
		if (out > 2)
			close(out);
	}
	if (mkdir("/sys", 0755) < 0 || mount("sysfs", "/sys", "sysfs", 0, NULL) < 0 ||
	    mkdir("/proc", 0755) < 0 || mount("proc", "/proc", "proc", 0, NULL) < 0) {
		perror("mount kernel state");
		goto done;
	}
	if ((mkdir("/dev/pts", 0755) < 0 && errno != EEXIST) ||
	    mount("devpts", "/dev/pts", "devpts", 0, "newinstance,ptmxmode=0666") < 0 ||
	    (unlink("/dev/ptmx") < 0 && errno != ENOENT) ||
	    symlink("pts/ptmx", "/dev/ptmx") < 0) {
		perror("prepare pseudo-terminals");
		goto done;
	}
	setenv("LD_LIBRARY_PATH", "/lib:/lib64:/usr/lib:/usr/lib64", 1);
	if (load_dependencies() != 0)
		goto done;
	if (command("/bin/kmod", "insmod", "/tetra_chrdev.ko") != 0)
		goto done;
	puts("Tetra module insmod passed");
	if (verify_ring() != 0)
		goto done;
	if (command("/linux-devices", "linux-devices", NULL) != 0)
		goto done;
	if (command("/bin/kmod", "rmmod", "tetra_chrdev") != 0 ||
	    access("/dev/tetra_ring", F_OK) == 0 || access("/dev/uio0", F_OK) == 0)
		goto done;
	puts("Tetra module rmmod passed");
	if (command("/linux-userspace-driver", "linux-userspace-driver", NULL) != 0)
		goto done;
	failed = 0;
done:
	puts(failed ? "TETRA DRIVER TEST FAILED" : "TETRA LINUX DRIVER TEST PASSED");
	fflush(NULL);
	reboot(RB_POWER_OFF);
	return failed;
}

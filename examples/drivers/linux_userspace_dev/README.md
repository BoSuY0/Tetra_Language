# Linux userspace driver

Build on x86-64 Linux with the local compiler:

```sh
./tetra build --target linux-x64 -o .cache/linux-userspace-driver examples/drivers/linux_userspace_dev/driver.t4
.cache/linux-userspace-driver
```

The driver reads a pseudo-terminal number with `ioctl`. It uses a shared
`memfd` mapping for the kernel's packed `epoll_event` and the event counter.
It registers an event descriptor with epoll and checks the returned event.
The program uses only Tetra and direct system calls. It needs no root
permissions and does not open a physical device.

`lib.sys.linux` returns the raw Linux syscall result, including negative
error numbers. Supply NUL-terminated paths. VFIO group paths, UIO paths, and
PCI configuration paths are selected by the caller. DMA allocation returns
page-aligned virtual memory. A driver must still ask VFIO to map and pin it
before giving an I/O virtual address to a device.

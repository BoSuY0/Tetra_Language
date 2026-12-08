// SPDX-License-Identifier: GPL-2.0
#include <linux/fs.h>
#include <linux/miscdevice.h>
#include <linux/mm.h>
#include <linux/module.h>
#include <linux/mutex.h>
#include <linux/uaccess.h>
#include <linux/uio_driver.h>

enum { RING_CAPACITY = 256 };
static DEFINE_MUTEX(ring_lock);
static u8 ring_bytes[RING_CAPACITY];
static u32 ring_head, ring_used;

extern int tetra_ring_open(u32 head, u32 used);
extern u32 tetra_ring_write(u8 *bytes, u32 head, u32 *used,
			    const u8 *source, u32 limit);
extern u32 tetra_ring_peek(const u8 *bytes, u32 head, u32 used,
			   u8 *out, u32 limit);
extern void tetra_ring_consume(u32 *head, u32 *used, u32 count);
extern int tetra_ring_ioctl(u32 request, u32 used, u32 *answer);

static int driver_open(struct inode *inode, struct file *file)
{
	int result;

	if (mutex_lock_interruptible(&ring_lock))
		return -ERESTARTSYS;
	result = tetra_ring_open(ring_head, ring_used);
	mutex_unlock(&ring_lock);
	return result ? result : nonseekable_open(inode, file);
}

static ssize_t driver_read(struct file *file, char __user *buffer,
			   size_t size, loff_t *offset)
{
	u8 bounce[RING_CAPACITY];
	u32 count, copied;

	if (size == 0)
		return 0;
	if (mutex_lock_interruptible(&ring_lock))
		return -ERESTARTSYS;
	count = tetra_ring_peek(ring_bytes, ring_head, ring_used, bounce,
				min(size, sizeof(bounce)));
	copied = count - copy_to_user(buffer, bounce, count);
	tetra_ring_consume(&ring_head, &ring_used, copied);
	mutex_unlock(&ring_lock);
	return count && !copied ? -EFAULT : (ssize_t)copied;
}

static ssize_t driver_write(struct file *file, const char __user *buffer,
			    size_t size, loff_t *offset)
{
	u8 bounce[RING_CAPACITY];
	u32 count, copied;

	if (size == 0)
		return 0;
	if (mutex_lock_interruptible(&ring_lock))
		return -ERESTARTSYS;
	count = min_t(size_t, size, RING_CAPACITY - ring_used);
	if (count == 0) {
		mutex_unlock(&ring_lock);
		return -EAGAIN;
	}
	copied = count - copy_from_user(bounce, buffer, count);
	copied = tetra_ring_write(ring_bytes, ring_head, &ring_used, bounce, copied);
	mutex_unlock(&ring_lock);
	return copied ? (ssize_t)copied : -EFAULT;
}

static long driver_ioctl(struct file *file, unsigned int command,
			 unsigned long argument)
{
	u32 answer;
	int result;

	if (mutex_lock_interruptible(&ring_lock))
		return -ERESTARTSYS;
	result = tetra_ring_ioctl(command, ring_used, &answer);
	mutex_unlock(&ring_lock);
	if (result)
		return result;
	return copy_to_user((void __user *)argument, &answer, sizeof(answer)) ? -EFAULT : 0;
}

static const struct file_operations driver_fops = {
	.owner = THIS_MODULE,
	.open = driver_open,
	.read = driver_read,
	.write = driver_write,
	.unlocked_ioctl = driver_ioctl,
};

static struct miscdevice driver = {
	.minor = MISC_DYNAMIC_MINOR,
	.name = "tetra_ring",
	.fops = &driver_fops,
	.mode = 0600,
};

/* Export a separate zeroed page through UIO. It never aliases the ring. */
static struct uio_info ring_uio = {
	.name = "tetra-ring",
	.version = "1",
	.irq = UIO_IRQ_NONE,
};

static int __init tetra_init(void)
{
	int status = misc_register(&driver);
	unsigned long shared;

	if (status)
		return status;
	shared = get_zeroed_page(GFP_KERNEL);
	if (!shared) {
		misc_deregister(&driver);
		return -ENOMEM;
	}
	*(u32 *)shared = 0x54455452;
	ring_uio.mem[0].addr = shared;
	ring_uio.mem[0].size = PAGE_SIZE;
	ring_uio.mem[0].memtype = UIO_MEM_LOGICAL;
	status = uio_register_device(driver.this_device, &ring_uio);
	if (status) {
		free_page(shared);
		misc_deregister(&driver);
	}
	return status;
}

static void __exit tetra_exit(void)
{
	uio_unregister_device(&ring_uio);
	free_page(ring_uio.mem[0].addr);
	misc_deregister(&driver);
}

module_init(tetra_init);
module_exit(tetra_exit);
MODULE_DESCRIPTION("Tetra ring buffer character device");
MODULE_LICENSE("GPL");

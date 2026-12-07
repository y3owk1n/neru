#include "shm_file.h"

#include <errno.h>
#include <stdlib.h>
#include <sys/syscall.h>
#include <sys/types.h>
#include <unistd.h>

// Retries on EINTR. An interrupted ftruncate keeps the old length, which shows
// up later as a short mapping. A size above OFF_T_MAX fails with EINVAL.
static int neru_shm_file_truncate(int fd, size_t size) {
	int rc;

	do {
		rc = ftruncate(fd, (off_t)size);
	} while (rc < 0 && errno == EINTR);

	return rc;
}

int neru_shm_file_create(const char *name, size_t size) {
#ifdef __NR_memfd_create
	int memfd = (int)syscall(__NR_memfd_create, name, 0);
	if (memfd >= 0) {
		if (neru_shm_file_truncate(memfd, size) >= 0) {
			return memfd;
		}

		close(memfd);
	}
#else
	(void)name;
#endif

	// Unlinked right after creation, so only mkstemp's collision check sees
	// this path.
	char path[] = "/tmp/neru-shm-XXXXXX";

	int fd = mkstemp(path);
	if (fd < 0) {
		return -1;
	}

	// Fail if unlink fails, so a named file of screen pixels never stays in
	// /tmp. Callers degrade on -1.
	if (unlink(path) < 0) {
		close(fd);

		return -1;
	}

	if (neru_shm_file_truncate(fd, size) < 0) {
		close(fd);

		return -1;
	}

	return fd;
}

#ifndef SHM_FILE_H
#define SHM_FILE_H

#include <stddef.h>

// Returns a descriptor onto `size` bytes of anonymous shared memory for
// wl_shm_create_pool, or -1. Caller owns and closes it.
//
// Uses memfd_create when the headers have it (since 3.17), else a file under
// /tmp unlinked at once. That fallback lives on whatever backs /tmp, so it can
// reach disk.
//
// `name` labels the memfd in /proc/<pid>/fd. Must not be NULL.
int neru_shm_file_create(const char *name, size_t size);

#endif /* SHM_FILE_H */

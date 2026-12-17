#include "Heap.h"
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <unistd.h>

// Test the same path with and without App Sandbox. No user grant.
int main(int argc, char **argv) {
    if (argc != 2) return 2;
    int fd = open(argv[1], O_RDONLY | O_NOFOLLOW | O_NONBLOCK);
    if (fd < 0) { int reason = errno; perror("open"); return reason == EPERM ? 1 : 2; }
    uint64_t used;
    if (!read_heap(fd, &used)) return 2;
    printf("%llu\n", (unsigned long long)used);
    return 0;
}

#include "../../packaging/macos/HotSpotCounters.h"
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
    Counters c = {0};
    if (!read_heap(fd, &used, &c)) return 2;
    if (getenv("PROBE_METRICS")) {
        printf("%llu %u", (unsigned long long)used, c.mask);
        for (int k=0; k<8; k++) printf(" %llu", (unsigned long long)c.values[k]);
        puts("");
        return 0;
    }
    printf("%llu\n", (unsigned long long)used);
    return 0;
}

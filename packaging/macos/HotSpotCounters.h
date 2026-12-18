// HotSpot v2 little-endian G1 and Parallel GC. Consume a bounded snapshot, never mmap a live file.
#include <stdint.h>
#include <stdbool.h>
#include <string.h>
#include <unistd.h>
#include <stdlib.h>
#include <sys/stat.h>

static uint32_t word(const uint8_t *p) {
    uint32_t v;
    memcpy(&v, p, sizeof v);
    return v;
}

typedef struct {
    uint64_t values[8];
    unsigned mask;
    bool parallel;
} Counters;

static bool used_heap(const uint8_t *b, size_t n, uint64_t *result, Counters *extra) {
    static const char *keys[] = {
        "sun.gc.generation.0.space.0.used", "sun.gc.generation.0.space.1.used",
        "sun.gc.generation.0.space.2.used", "sun.gc.generation.1.space.0.used"
    };
    if (n < 32 || n > 1048576 || memcmp(b, "\xca\xfe\xc0\xc0\x01\x02\x00\x01", 8)) return false;
    static const char *metrics[] = {
        "sun.gc.metaspace.used", "sun.gc.collector.0.invocations",
        "sun.gc.collector.1.invocations", "sun.gc.collector.0.time",
        "sun.gc.collector.1.time", "sun.os.hrt.frequency",
        "sun.gc.collector.2.invocations", "sun.gc.collector.2.time"
    };
    static const unsigned units[] = {2, 4, 4, 3, 3, 6, 4, 3};
    if (extra) extra->mask = 0;
    uint32_t end = word(b+8), pos = word(b+24), count = word(b+28);
    if (word(b+12) || pos < 32 || pos > end || end > n || count > (end-pos)/20) return false;
    uint64_t sum = 0;
    unsigned seen = 0;
    unsigned collectors = 0, parallel = 0;
    static const char *collectorKeys[] = {"sun.gc.collector.0.name", "sun.gc.collector.1.name",
                                          "sun.gc.collector.2.name"};
    static const char *collectorNames[] = {"G1 young collection pauses", "G1 full collection pauses",
                                           "G1 concurrent cycle pauses"};
    static const char *parallelNames[] = {"Parallel young collection pauses", "Parallel full collection pauses"};
    for (uint32_t i = 0; i < count; i++) {
        if (end-pos < 20) return false;
        const uint8_t *p = b+pos;
        uint32_t len = word(p), key = word(p+4), vec = word(p+8), val = word(p+16);
        if (len > end-pos || key < 20 || key >= val || val >= len || vec > len-val ||
            !memchr(p+key, 0, val-key)) return false;
        const char *name = (const char *)(p+key);
        for (unsigned k = 0; k < 3; k++) {
            if (strcmp(name, collectorKeys[k])) continue;
            unsigned bit = 1u << k;
            if (((collectors | parallel) & bit) || p[12] != 'B' || !memchr(p+val, 0, vec)) return false;
            const char *label = (const char *)(p+val);
            if (!strcmp(label, collectorNames[k])) collectors |= bit;
            else if (k < 2 && !strcmp(label, parallelNames[k])) parallel |= bit;
            else return false;
        }
        for (unsigned k = 0; k < 4; k++) {
            if (strcmp(name, keys[k])) continue;
            if (seen & (1u << k) || vec || p[12] != 'J' || p[14] != 2 || len-val < 8) return false;
            uint64_t bytes;
            memcpy(&bytes, p+val, 8);
            if (bytes > INT64_MAX-sum) return false;
            sum += bytes;
            seen |= 1u << k;
        }
        if (extra) {
            for (unsigned k = 0; k < 8; k++) {
                if (strcmp(name, metrics[k])) continue;
                if (extra->mask & (1u << k) || vec || p[12] != 'J' ||
                    p[14] != units[k] || len-val < 8) return false;
                memcpy(&extra->values[k], p+val, 8);
                if (extra->values[k] > INT64_MAX) return false;
                extra->mask |= 1u << k;
            }
        }
        pos += len;
    }
    if (seen != 15 || pos != end) return false;
    if (collectors != 7 && !(parallel == 3 && collectors == 0)) return false;
    if (parallel && extra && (extra->mask & 0xc0)) return false;
    if (extra) extra->parallel = parallel != 0;
    *result = sum;
    return true;
}

static bool read_heap(int fd, uint64_t *result, Counters *extra) {
    struct stat st;
    if (fstat(fd, &st) || !S_ISREG(st.st_mode) || st.st_uid != getuid() ||
        st.st_size < 32 || st.st_size > 1048576) return false;
    size_t n = (size_t)st.st_size;
    uint8_t *b = malloc(n), header[32];
    if (!b) return false;
    bool ok = pread(fd, b, n, 0) == st.st_size && pread(fd, header, 32, 0) == 32 &&
        !memcmp(header, b, 32) && used_heap(b, n, result, extra);
    free(b);
    return ok;
}

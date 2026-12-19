#import <AppKit/AppKit.h>
#include <jni.h>
#include <sys/sysctl.h>
#include <fcntl.h>
#include <errno.h>
#include "HotSpotCounters.h"

// Panel and scope changes run on AppKit's queue. A worker may hold the lock
// for one bounded read, never while waiting for that queue or a user action.
static NSURL *scope;
static NSString *const bookmarkKey = @"DaemonitorHotSpotBookmark";
static int directory = -1;

// Only retain descriptors validated under the current folder grant. A full
// cache falls back to one-shot reads so a large build cannot exhaust fds.
typedef struct { pid_t pid; jlong start; int fd; } CounterFile;
static CounterFile files[64];
static bool sweepScheduled;

static void releaseFile(CounterFile *file) {
    if (file->pid) close(file->fd);
    *file = (CounterFile){0};
}

static void clearFiles(void) {
    for (size_t i = 0; i < sizeof files / sizeof *files; ++i) releaseFile(&files[i]);
}

static void disconnect(void) {
    @synchronized (bookmarkKey) {
        clearFiles();
        if (directory >= 0) close(directory);
        directory = -1;
        [scope stopAccessingSecurityScopedResource];
        scope = nil;
    }
    [NSUserDefaults.standardUserDefaults removeObjectForKey:bookmarkKey];
}

static int update(int action) {
    NSUserDefaults *defaults = NSUserDefaults.standardUserDefaults;
    if (action == 2) { disconnect(); return 0; }
    NSString *name = [@"hsperfdata_" stringByAppendingString:NSUserName()];
    NSData *data = [defaults dataForKey:bookmarkKey];
    if (action == 1) {
        NSOpenPanel *panel = NSOpenPanel.openPanel;
        panel.canChooseDirectories = YES;
        panel.canChooseFiles = NO;
        panel.allowsMultipleSelection = NO;
        panel.showsHiddenFiles = YES;
        // The sandbox redirects TMPDIR to the container. The per-user
        // directory is normally .../0/<bundle id>/ with T beside 0.
        // Only use this as a picker hint. Access still requires selection.
        char path[PATH_MAX];
        size_t n = confstr(_CS_DARWIN_USER_DIR, path, sizeof path);
        if (n && n <= sizeof path) {
            NSURL *base = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path] isDirectory:YES];
            if ([base.lastPathComponent isEqual:NSBundle.mainBundle.bundleIdentifier])
                base = base.URLByDeletingLastPathComponent;
            if ([base.lastPathComponent isEqual:@"0"]) {
                NSURL *temp = [base.URLByDeletingLastPathComponent URLByAppendingPathComponent:@"T" isDirectory:YES];
                panel.directoryURL = [temp URLByAppendingPathComponent:name isDirectory:YES];
            }
        }
        panel.message = [@"Choose your JVM counters folder named " stringByAppendingString:name];
        if ([panel runModal] != NSModalResponseOK) return 0;
        if (![panel.URL.lastPathComponent isEqual:name]) return -1;
        data = [panel.URL bookmarkDataWithOptions:NSURLBookmarkCreationWithSecurityScope |
            NSURLBookmarkCreationSecurityScopeAllowOnlyReadAccess
            includingResourceValuesForKeys:nil relativeToURL:nil error:NULL];
        if (!data) return -1;
    }
    if (!data) return 0;
    BOOL stale = NO;
    NSURL *url = [NSURL URLByResolvingBookmarkData:data options:NSURLBookmarkResolutionWithSecurityScope |
        NSURLBookmarkResolutionWithoutUI relativeToURL:nil bookmarkDataIsStale:&stale error:NULL];
    if (!url.isFileURL || stale || ![url.lastPathComponent isEqual:name] ||
        ![url startAccessingSecurityScopedResource]) {
        disconnect();
        return -1;
    }
    int fd = open(url.fileSystemRepresentation, O_DIRECTORY | O_NOFOLLOW | O_RDONLY | O_CLOEXEC);
    struct stat st;
    if (fd < 0 || fstat(fd, &st) || st.st_uid != getuid() || (st.st_mode & 0022)) {
        if (fd >= 0) close(fd);
        [url stopAccessingSecurityScopedResource];
        disconnect();
        return -1;
    }
    @synchronized (bookmarkKey) {
        clearFiles();
        if (directory >= 0) close(directory);
        [scope stopAccessingSecurityScopedResource];
        directory = fd;
        scope = url;
    }
    [defaults setObject:data forKey:bookmarkKey];
    return 1;
}

JNIEXPORT jint JNICALL Java_io_github_cdsap_daemonitor_StoreJvm_access(
    JNIEnv *env, jobject self, jint action) {
    @autoreleasepool {
        __block int result = -1;
        if (NSThread.isMainThread) result = update(action);
        else dispatch_sync(dispatch_get_main_queue(), ^{ result = update(action); });
        return result;
    }
}

// Match the local Go collector's KERN_PROC_PID identity to millisecond precision.
static bool matches(pid_t pid, jlong start) {
    int mib[] = {CTL_KERN, KERN_PROC, KERN_PROC_PID, pid};
    struct kinfo_proc info;
    size_t size = sizeof info;
    if (sysctl(mib, 4, &info, &size, NULL, 0) || size != sizeof info ||
        info.kp_eproc.e_ucred.cr_uid != getuid() || info.kp_proc.p_pid != pid) return false;
    struct timeval t = info.kp_proc.p_starttime;
    return t.tv_sec * 1000LL + t.tv_usec / 1000 == start;
}

// Reap even when live polling is paused. All cache operations use the
// same lock as disconnect and folder replacement.
static void scheduleSweep(void) {
    if (sweepScheduled) return;
    sweepScheduled = true;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC),
                   dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
        @synchronized (bookmarkKey) {
            sweepScheduled = false;
            for (size_t i = 0; i < sizeof files / sizeof *files; ++i) {
                CounterFile *file = &files[i];
                if (!file->pid) continue;
                if (!matches(file->pid, file->start)) releaseFile(file);
                else scheduleSweep();
            }
        }
    });
}

static bool sampleCounters(pid_t pid, jlong start, uint64_t *used, Counters *c) {
    if (directory < 0 || pid <= 0 || start <= 0 || !matches(pid, start)) return false;
    CounterFile *slot = NULL;
    for (size_t i = 0; i < sizeof files / sizeof *files; ++i) {
        if (files[i].pid == pid) {
            slot = &files[i];
            if (slot->start != start) releaseFile(slot);
            break;
        }
        if (!slot && !files[i].pid) slot = &files[i];
    }
    char name[16];
    snprintf(name, sizeof name, "%d", pid);
    bool retained = slot && slot->pid;
    int fd = retained ? slot->fd :
        openat(directory, name, O_RDONLY | O_NOFOLLOW | O_NONBLOCK | O_CLOEXEC);
    if (fd < 0) return false;
    struct stat st, path;
    bool valid = !fstat(fd, &st) && !(st.st_mode & 0022) &&
        st.st_birthtimespec.tv_sec * 1000LL + st.st_birthtimespec.tv_nsec / 1000000 >= start;
    if (valid && retained) {
        // Only a previously validated fd can survive unlink. Fail closed
        // on a replacement, permission error, rename or extra hard link.
        if (fstatat(directory, name, &path, AT_SYMLINK_NOFOLLOW) == 0)
            valid = st.st_nlink == 1 && path.st_dev == st.st_dev && path.st_ino == st.st_ino;
        else
            valid = errno == ENOENT && st.st_nlink == 0;
    } else if (valid) {
        valid = st.st_nlink == 1;
    }
    if (!valid || !matches(pid, start)) {
        if (retained) releaseFile(slot);
        else close(fd);
        return false;
    }
    // Always read fresh bytes. A transient inconsistent snapshot is never
    // served from memory and need not discard a previously verified fd.
    bool ok = read_heap(fd, used, c) && matches(pid, start);
    if (!retained) {
        if (ok && slot) {
            *slot = (CounterFile){pid, start, fd};
            scheduleSweep();
        } else close(fd);
    }
    return ok;
}

JNIEXPORT jlongArray JNICALL Java_io_github_cdsap_daemonitor_StoreJvm_sample(
    JNIEnv *env, jobject self, jint pid, jlong start) {
    @synchronized (bookmarkKey) {
        uint64_t used;
        Counters c = {0};
        if (!sampleCounters(pid, start, &used, &c)) return NULL;
        // Parallel GC used-space counters can remain frozen between collections.
        jlong values[9] = {c.parallel ? -1 : (jlong)used};
        for (int i = 0; i < 8; ++i) values[i+1] = (c.mask & (1u << i)) ? (jlong)c.values[i] : -1;
        jlongArray out = (*env)->NewLongArray(env, 9);
        if (out) (*env)->SetLongArrayRegion(env, out, 0, 9, values);
        return out;
    }
}

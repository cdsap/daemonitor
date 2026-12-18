#import <AppKit/AppKit.h>
#include <jni.h>
#include <sys/sysctl.h>
#include <fcntl.h>
#include "HotSpotCounters.h"

// Panel and scope changes run on AppKit's queue. A worker may hold the lock
// for one bounded read, never while waiting for that queue or a user action.
static NSURL *scope;
static NSString *const bookmarkKey = @"DaemonitorHotSpotBookmark";
static int directory = -1;

static void disconnect(void) {
    @synchronized (bookmarkKey) {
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

JNIEXPORT jlongArray JNICALL Java_io_github_cdsap_daemonitor_StoreJvm_sample(
    JNIEnv *env, jobject self, jint pid, jlong start) {
    if (pid <= 0 || start <= 0) return NULL;
    @synchronized (bookmarkKey) {
        if (directory < 0 || !matches(pid, start)) return NULL;
        char name[16];
        snprintf(name, sizeof name, "%d", pid);
        int fd = openat(directory, name, O_RDONLY | O_NOFOLLOW | O_NONBLOCK | O_CLOEXEC);
        if (fd < 0) return NULL;
        struct stat st;
        uint64_t used;
        Counters c = {0};
        bool valid = !fstat(fd, &st) && st.st_nlink == 1 && !(st.st_mode & 0022) &&
            st.st_birthtimespec.tv_sec * 1000LL + st.st_birthtimespec.tv_nsec / 1000000 >= start &&
            read_heap(fd, &used, &c);
        close(fd);
        if (!valid || !matches(pid, start)) return NULL;
        // Parallel GC used-space counters can remain frozen between collections.
        jlong values[9] = {c.parallel ? -1 : (jlong)used};
        for (int i = 0; i < 8; ++i) values[i+1] = (c.mask & (1u << i)) ? (jlong)c.values[i] : -1;
        jlongArray out = (*env)->NewLongArray(env, 9);
        if (out) (*env)->SetLongArrayRegion(env, out, 0, 9, values);
        return out;
    }
}

// Test the production reader without changing the installed app's bookmark.
#import "../../packaging/macos/JvmAccess.m"
#include <assert.h>

static bool sample(pid_t pid, jlong start) {
    @synchronized (bookmarkKey) {
        Counters c = {0};
        uint64_t used = 0;
        bool ok = sampleCounters(pid, start, &used, &c);
        printf("%llu\n", ok ? (unsigned long long)used : 0);
        fflush(stdout);
        return ok;
    }
}

int main(int argc, char **argv) {
    @autoreleasepool {
        assert(argc == 3);
        pid_t pid = atoi(argv[2]);
        bool sandbox = !strcmp(argv[1], "choose");
        if (sandbox) {
            [NSApplication sharedApplication];
            [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
            [NSApp activateIgnoringOtherApps:YES];
            if (update(1) != 1) return 2;
            [NSUserDefaults.standardUserDefaults removeObjectForKey:bookmarkKey];
        } else {
            directory = open(argv[1], O_DIRECTORY | O_RDONLY | O_CLOEXEC);
        }
        assert(directory >= 0);
        int mib[] = {CTL_KERN, KERN_PROC, KERN_PROC_PID, pid};
        struct kinfo_proc info;
        size_t size = sizeof info;
        assert(!sysctl(mib, 4, &info, &size, NULL, 0) && size == sizeof info);
        struct timeval t = info.kp_proc.p_starttime;
        jlong start = t.tv_sec * 1000LL + t.tv_usec / 1000;
        assert(sample(pid, start));
        int fd = files[0].fd;
        assert((fcntl(fd, F_GETFL) & O_ACCMODE) == O_RDONLY);
        assert(fcntl(fd, F_GETFD) & FD_CLOEXEC);
        assert(!sample(pid, start + 1));
        assert(getchar() == 'u');
        assert(sample(pid, start));
        switch (getchar()) {
            case 'r':
                assert(!sample(pid, start));
                break;
            case 'd':
                disconnect();
                assert(!sample(pid, start));
                break;
            case 'e':
                sleep(7);
                break;
            default: abort();
        }
        @synchronized (bookmarkKey) {
            assert(!files[0].pid);
            assert(fcntl(fd, F_GETFD) == -1 && errno == EBADF);
        }
    }
}

#include "../../packaging/macos/HotSpotCounters.h"
#import <AppKit/AppKit.h>
#include <fcntl.h>
#include <sys/stat.h>
#include <unistd.h>

// Compare the granted file with the fixture by device and inode. Never enumerate
// other JVMs or return command lines, bookmark bytes or raw counter data.
static int sample(NSURL *folder, const char *pid, dev_t device, ino_t inode) {
    int dir = open(folder.fileSystemRepresentation, O_DIRECTORY | O_NOFOLLOW | O_RDONLY);
    if (dir < 0) return 10;
    int fd = openat(dir, pid, O_NOFOLLOW | O_RDONLY | O_NONBLOCK);
    close(dir);
    if (fd < 0) return 11;
    struct stat info;
    uint64_t used;
    BOOL ok = fstat(fd, &info) == 0 && S_ISREG(info.st_mode) &&
        info.st_uid == getuid() && info.st_dev == device && info.st_ino == inode &&
        read_heap(fd, &used, NULL);
    if (ok) printf("used=%llu\n", (unsigned long long)used);
    close(fd);
    return ok ? 0 : 12;
}

int main(int argc, char **argv) {
    @autoreleasepool {
        if (argc != 7 || !*argv[3] || strspn(argv[3], "0123456789") != strlen(argv[3])) return 2;
        NSString *mode = @(argv[1]);
        NSURL *expected = [NSURL fileURLWithPath:@(argv[2]) isDirectory:YES];
        NSUUID *token = [[NSUUID alloc] initWithUUIDString:@(argv[6])];
        if (!token) return 2;
        NSString *file = [NSTemporaryDirectory() stringByAppendingPathComponent:token.UUIDString];
        if ([mode isEqual:@"forget"]) {
            if (unlink(file.fileSystemRepresentation) && errno != ENOENT) return 13;
            return 0;
        }
        dev_t device = (dev_t)strtoul(argv[4], NULL, 10);
        ino_t inode = strtoull(argv[5], NULL, 10);
        NSError *error = nil;
        if ([mode isEqual:@"choose"]) {
            [NSApplication sharedApplication];
            [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
            [NSApp activateIgnoringOtherApps:YES];
            NSOpenPanel *panel = NSOpenPanel.openPanel;
            panel.canChooseFiles = NO;
            panel.canChooseDirectories = YES;
            panel.showsHiddenFiles = YES;
            panel.directoryURL = expected;
            panel.message = [@"Daemonitor heap test — select only " stringByAppendingString:expected.path];
            if ([panel runModal] != NSModalResponseOK) return 3;
            if (![panel.URL.path isEqual:expected.path]) return 4;
            int status = sample(panel.URL, argv[3], device, inode);
            if (status) return status;
            puts("Selected folder: fixture heap verified");
            NSData *data = [panel.URL bookmarkDataWithOptions:NSURLBookmarkCreationWithSecurityScope |
                NSURLBookmarkCreationSecurityScopeAllowOnlyReadAccess
                includingResourceValuesForKeys:nil relativeToURL:nil error:&error];
            if (!data || ![data writeToFile:file options:NSDataWritingWithoutOverwriting error:&error]) {
                fprintf(stderr, "Save failed: %ld\n", (long)error.code);
                return 5;
            }
            return 0;
        }
        if (![mode isEqual:@"restore"]) return 2;
        NSData *data = [NSData dataWithContentsOfFile:file];
        if (!data) return 6;
        BOOL stale = NO;
        NSURL *url = [NSURL URLByResolvingBookmarkData:data
            options:NSURLBookmarkResolutionWithSecurityScope | NSURLBookmarkResolutionWithoutUI
            relativeToURL:nil bookmarkDataIsStale:&stale error:&error];
        if (!url || stale || ![url.path isEqual:expected.path]) return 7;
        if (![url startAccessingSecurityScopedResource]) return 8;
        int status = sample(url, argv[3], device, inode);
        [url stopAccessingSecurityScopedResource];
        return status;
    }
}

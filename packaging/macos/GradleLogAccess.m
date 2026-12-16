#import <AppKit/AppKit.h>
#include <jni.h>

// Confine panel and security scope ownership to the AppKit main queue.
static NSURL *active;
static NSString *const key = @"DaemonitorGradleDaemonBookmark";
static void onMain(dispatch_block_t block) {
    if (NSThread.isMainThread) block();
    else dispatch_sync(dispatch_get_main_queue(), block);
}

JNIEXPORT jstring JNICALL Java_io_github_cdsap_daemonitor_StoreLogs_access(
    JNIEnv *env, jobject instance, jint action) {
    __block NSString *result = nil;
    @autoreleasepool {
        onMain(^{
            NSUserDefaults *defaults = NSUserDefaults.standardUserDefaults;
            if (action == 2) {
                [active stopAccessingSecurityScopedResource];
                active = nil;
                [defaults removeObjectForKey:key];
                return;
            }
            NSData *bookmark = [defaults dataForKey:key];
            NSURL *url = nil;
            BOOL stale = NO;
            if (action == 1) {
                NSOpenPanel *panel = NSOpenPanel.openPanel;
                panel.canChooseDirectories = YES;
                panel.canChooseFiles = NO;
                panel.allowsMultipleSelection = NO;
                panel.showsHiddenFiles = YES;
                panel.message = @"Choose the daemon folder inside your Gradle user home (usually ~/.gradle/daemon). Daemonitor reads logs and saves build history locally.";
                if ([panel runModal] != NSModalResponseOK) return;
                url = panel.URL;
            } else if (bookmark) {
                url = [NSURL URLByResolvingBookmarkData:bookmark
                    options:NSURLBookmarkResolutionWithSecurityScope | NSURLBookmarkResolutionWithoutUI
                    relativeToURL:nil bookmarkDataIsStale:&stale error:NULL];
            } else return;
            result = @"";
            if (![url.lastPathComponent isEqualToString:@"daemon"] || !url.isFileURL) return;
            if (action == 1 || stale) {
                bookmark = [url bookmarkDataWithOptions:NSURLBookmarkCreationWithSecurityScope |
                    NSURLBookmarkCreationSecurityScopeAllowOnlyReadAccess
                    includingResourceValuesForKeys:nil relativeToURL:nil error:NULL];
                if (!bookmark) return;
                if (action == 1) {
                    url = [NSURL URLByResolvingBookmarkData:bookmark options:NSURLBookmarkResolutionWithSecurityScope |
                        NSURLBookmarkResolutionWithoutUI relativeToURL:nil bookmarkDataIsStale:&stale error:NULL];
                }
            }
            if (![url startAccessingSecurityScopedResource]) return;
            if (![NSFileManager.defaultManager contentsOfDirectoryAtURL:url includingPropertiesForKeys:nil options:0 error:NULL]) {
                [url stopAccessingSecurityScopedResource];
                return;
            }
            [active stopAccessingSecurityScopedResource];
            active = url;
            [defaults setObject:bookmark forKey:key];
            result = url.path;
        });
        if (!result) return NULL;
        NSData *chars = [result dataUsingEncoding:NSUTF16LittleEndianStringEncoding];
        return (*env)->NewString(env, chars.bytes, (jsize)result.length);
    }
}

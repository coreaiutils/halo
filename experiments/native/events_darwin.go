//go:build nativeprobe && darwin && cgo

package native

/*
#cgo LDFLAGS: -framework CoreServices -framework CoreFoundation
#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>
#include <stdlib.h>
#include <stdio.h>
#include <string.h>

typedef struct {
    char *target;
    dispatch_semaphore_t signal;
    FSEventStreamRef stream;
    dispatch_queue_t queue;
} watcher;

static void changed(ConstFSEventStreamRef stream, void *info, size_t n,
                    void *paths, const FSEventStreamEventFlags flags[],
                    const FSEventStreamEventId ids[]) {
    watcher *w = info;
    for (size_t i=0; i<n; i++) {
        if (!strcmp(((char **)paths)[i], w->target) &&
            (flags[i] & (kFSEventStreamEventFlagItemModified |
                         kFSEventStreamEventFlagItemCreated |
                         kFSEventStreamEventFlagItemRemoved |
                         kFSEventStreamEventFlagItemRenamed)))
            dispatch_semaphore_signal(w->signal);
    }
}

static void barrier(void *unused) {}

static void dispose(watcher *w) {
    if (w->stream) {
        FSEventStreamInvalidate(w->stream);
        FSEventStreamRelease(w->stream);
    }
    dispatch_sync_f(w->queue, NULL, barrier);
    dispatch_release(w->queue);
    dispatch_release(w->signal);
    free(w->target);
    free(w);
}

static watcher *watch(const char *dir, const char *target) {
    watcher *w = calloc(1, sizeof(*w));
    w->target = strdup(target);
    w->signal = dispatch_semaphore_create(0);
    w->queue = dispatch_queue_create("halo.probe", DISPATCH_QUEUE_SERIAL);
    CFStringRef path = CFStringCreateWithCString(NULL, dir, kCFStringEncodingUTF8);
    CFArrayRef paths = CFArrayCreate(NULL, (const void **)&path, 1, &kCFTypeArrayCallBacks);
    FSEventStreamContext ctx = {0, w, NULL, NULL, NULL};
    w->stream = FSEventStreamCreate(NULL, changed, &ctx, paths,
        kFSEventStreamEventIdSinceNow, 0.01, kFSEventStreamCreateFlagFileEvents);
    CFRelease(paths);
    CFRelease(path);
    if (w->stream) {
        FSEventStreamSetDispatchQueue(w->stream, w->queue);
        if (FSEventStreamStart(w->stream)) return w;
    }
    dispose(w);
    return NULL;
}

static int waitChange(watcher *w) {
    return dispatch_semaphore_wait(w->signal, dispatch_time(DISPATCH_TIME_NOW, 2*NSEC_PER_SEC));
}

static void finish(watcher *w) {
    FSEventStreamStop(w->stream);
    dispose(w);
}
*/
import "C"

import (
	"testing"
	"unsafe"
)

func watchFile(t *testing.T, dir, target string) func() bool {
	t.Helper()
	name := C.CString(target)
	defer C.free(unsafe.Pointer(name))
	path := C.CString(dir)
	defer C.free(unsafe.Pointer(path))
	w := C.watch(path, name)
	if w == nil {
		t.Fatal("FSEventStreamStart failed")
	}
	t.Cleanup(func() { C.finish(w) })
	return func() bool { return C.waitChange(w) == 0 }
}

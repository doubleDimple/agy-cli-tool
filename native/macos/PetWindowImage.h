#pragma once
#import <Foundation/Foundation.h>
#import <CoreGraphics/CoreGraphics.h>
#import <dlfcn.h>
#import <math.h>

// Only the explicit permission command calls the requesting API.
static inline BOOL requestPetScreenAccess(void) {
    if (@available(macOS 10.15, *))
        return CGPreflightScreenCaptureAccess() || CGRequestScreenCaptureAccess();
    return NO;
}

typedef void (^PetImageResult)(CGImageRef image);

// These public ScreenCaptureKit selectors are resolved at runtime so using
// the macOS 11/12 developer tools does not introduce a newer link dependency.
@protocol PetCaptureKitAPI <NSObject>
+ (void)getShareableContentExcludingDesktopWindows:(BOOL)exclude onScreenWindowsOnly:(BOOL)onScreen
                                 completionHandler:(void (^)(id content, NSError *error))completion;
@property(readonly) NSArray *windows;
@property(readonly) CGWindowID windowID;
- (id)initWithDesktopIndependentWindow:(id)window;
@property(assign) size_t width, height;
@property(assign) BOOL showsCursor, ignoreShadowsSingleWindow, includeChildWindows;
+ (void)captureImageWithFilter:(id)filter configuration:(id)configuration
             completionHandler:(void (^)(CGImageRef image, NSError *error))completion;
@end

static Class<PetCaptureKitAPI> petScreenshotManager(void) {
    static Class manager;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        if (dlopen("/System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit", RTLD_LAZY | RTLD_LOCAL))
            manager = NSClassFromString(@"SCScreenshotManager");
    });
    return manager;
}

@interface PetWindowImage : NSObject
// Main-thread API. Overlapping polls share the in-flight request. The image
// is valid during the callback and is never saved or sent off the machine.
- (void)inspectWindow:(CGWindowID)window frame:(CGRect)frame callback:(PetImageResult)callback;
@end

@implementation PetWindowImage {
    BOOL _busy;
    CGWindowID _window;
    CGRect _frame;
    id _filter;
}

- (void)finish:(CGImageRef)image window:(CGWindowID)window frame:(CGRect)frame callback:(PetImageResult)callback {
    if (image) CGImageRetain(image);
    dispatch_async(dispatch_get_main_queue(), ^{
        self->_busy = NO;
        BOOL current = self->_window == window && CGRectEqualToRect(self->_frame, frame);
        if (!image && current) self->_filter = nil;
        callback(current ? image : NULL);
        if (image) CGImageRelease(image);
    });
}

- (void)captureWithFilter:(id)filter window:(CGWindowID)window frame:(CGRect)frame callback:(PetImageResult)callback {
    id<PetCaptureKitAPI> config = [NSClassFromString(@"SCStreamConfiguration") new];
    Class<PetCaptureKitAPI> manager = petScreenshotManager();
    if (!filter || !config || !manager) {
        [self finish:NULL window:window frame:frame callback:callback];
        return;
    }
    config.width = (size_t)ceil(CGRectGetWidth(frame));
    config.height = (size_t)ceil(CGRectGetHeight(frame));
    config.showsCursor = NO;
    config.ignoreShadowsSingleWindow = YES;
    if ([config respondsToSelector:@selector(setIncludeChildWindows:)]) config.includeChildWindows = NO;
    [manager captureImageWithFilter:filter configuration:config completionHandler:^(CGImageRef image, NSError *error) {
        [self finish:error ? NULL : image window:window frame:frame callback:callback];
    }];
}

- (void)inspectWindow:(CGWindowID)window frame:(CGRect)frame callback:(PetImageResult)callback {
    if (_window != window || !CGRectEqualToRect(_frame, frame)) _filter = nil;
    _window = window;
    _frame = frame;
    if (_busy) return;
    if (!window || CGRectIsEmpty(frame) || !isfinite(frame.size.width) || !isfinite(frame.size.height)
        || frame.size.width > 16384 || frame.size.height > 16384) {
        callback(NULL);
        return;
    }
    if (@available(macOS 10.15, *)) {
        if (!CGPreflightScreenCaptureAccess()) { callback(NULL); return; }
    } else {
        callback(NULL);
        return;
    }
    _busy = YES;
    if (@available(macOS 14.0, *)) {
        if (_filter) {
            [self captureWithFilter:_filter window:window frame:frame callback:callback];
            return;
        }
        Class<PetCaptureKitAPI> contentClass = petScreenshotManager() ? NSClassFromString(@"SCShareableContent") : Nil;
        if (!contentClass) { [self finish:NULL window:window frame:frame callback:callback]; return; }
        [contentClass getShareableContentExcludingDesktopWindows:YES onScreenWindowsOnly:YES completionHandler:^(id content, NSError *error) {
            // Read only IDs from the enumerated windows. A desktop-independent
            // filter captures exactly this terminal, even when partly occluded.
            id selected = nil;
            if (!error) for (id<PetCaptureKitAPI> entry in [(id<PetCaptureKitAPI>)content windows]) {
                if (entry.windowID == window) { selected = entry; break; }
            }
            dispatch_async(dispatch_get_main_queue(), ^{
                if (!selected || self->_window != window || !CGRectEqualToRect(self->_frame, frame)) {
                    [self finish:NULL window:window frame:frame callback:callback];
                    return;
                }
                id<PetCaptureKitAPI> filter = [NSClassFromString(@"SCContentFilter") alloc];
                self->_filter = [filter initWithDesktopIndependentWindow:selected];
                [self captureWithFilter:self->_filter window:window frame:frame callback:callback];
            });
        }];
    } else {
        // The legacy API is available on Big Sur through Ventura, but no
        // longer declared callable in current SDKs. Restrict it to one ID.
        typedef CGImageRef (*WindowImageFn)(CGRect, CGWindowListOption, CGWindowID, CGWindowImageOption);
        dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
            WindowImageFn capture = (WindowImageFn)dlsym(RTLD_DEFAULT, "CGWindowListCreateImage");
            CGImageRef image = capture ? capture(CGRectNull, kCGWindowListOptionIncludingWindow, window,
                    kCGWindowImageBoundsIgnoreFraming | kCGWindowImageNominalResolution) : NULL;
            [self finish:image window:window frame:frame callback:callback];
            if (image) CGImageRelease(image);
        });
    }
}
@end

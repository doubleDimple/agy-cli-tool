#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>
#import <signal.h>
#import <sys/file.h>
#import <fcntl.h>
#import <unistd.h>
#import <libproc.h>
#import "PetWindowImage.h"
#import "PetAnchor.h"

static const unsigned ink = 0x342936, fur = 0xe8a05e, cream = 0xffdaa1,
    stripe = 0xb76c49, teal = 0x619d9a, bed = 0x395b65, furShadow = 0x59404b;
enum { spriteW = 47, spriteH = 28 };

static void fill(CGContextRef c, unsigned rgb) {
    CGContextSetRGBFillColor(c, ((rgb >> 16) & 255) / 255., ((rgb >> 8) & 255) / 255., (rgb & 255) / 255., 1);
}
static void rect(CGContextRef c, unsigned rgb, int x, int y, int w, int h) {
    fill(c, rgb);
    CGContextFillRect(c, CGRectMake(x, y, w, h));
}
static void polygon(CGContextRef c, unsigned rgb, const CGPoint *p, size_t count) {
    fill(c, rgb);
    CGContextBeginPath(c);
    CGContextMoveToPoint(c, p[0].x, p[0].y);
    for (size_t i = 1; i < count; i++) CGContextAddLineToPoint(c, p[i].x, p[i].y);
    CGContextClosePath(c);
    CGContextFillPath(c);
}
#define SHAPE(c, color, ...) do { const CGPoint points[] = {__VA_ARGS__}; polygon(c, color, points, sizeof(points)/sizeof(*points)); } while (0)

// Pixel coordinates are shared by the live drawing and offscreen snapshots.
static void head(CGContextRef c, int x, int y, BOOL sleeping) {
    CGContextSaveGState(c);
    CGContextTranslateCTM(c, x, y);
    SHAPE(c, ink, {0,9},{1,3},{2,0},{7,3},{11,3},{15,0},{16,7},{17,9},{19,10},{18,13},{15,15},{11,16},{4,15},{1,13});
    SHAPE(c, fur, {1,9},{2,2},{7,5},{11,4},{14,2},{15,7},{16,9},{18,10},{17,12},{14,14},{8,15},{3,13});
    SHAPE(c, 0xefaa92, {3,3},{6,5},{3,6});
    SHAPE(c, 0xefaa92, {12,5},{14,3},{14,6});
    SHAPE(c, cream, {7,11},{10,10},{13,11},{16,10},{18,11},{16,13},{11,15},{7,14});
    rect(c, stripe, 6, 5, 2, 2); rect(c, stripe, 9, 4, 2, 2);
    rect(c, stripe, 2, 9, 3, 1); rect(c, stripe, 2, 11, 2, 1);
    if (sleeping) {
        rect(c, ink, 6, 9, 3, 1); rect(c, ink, 13, 8, 2, 1);
    } else {
        rect(c, ink, 7, 8, 2, 3); rect(c, ink, 14, 7, 1, 3);
        rect(c, 0xffebc4, 7, 8, 1, 1);
    }
    rect(c, furShadow, 13, 11, 2, 1);
    rect(c, stripe, 5, 11, 2, 1);
    CGContextRestoreGState(c);
}

static void brush(CGContextRef c, unsigned rgb, int radius, const CGPoint *points, size_t n) {
    for (size_t i = 1; i < n; i++) {
        CGFloat dx = points[i].x-points[i-1].x, dy = points[i].y-points[i-1].y;
        int steps = MAX(1, (int)MAX(fabs(dx), fabs(dy)));
        for (int j = 0; j <= steps; j++) {
            int x = (int)round(points[i-1].x + dx*j/steps), y = (int)round(points[i-1].y + dy*j/steps);
            rect(c, rgb, x-radius, y-radius, radius*2+1, radius*2+1);
        }
    }
}
static void limb(CGContextRef c, CGPoint a, CGPoint b, CGPoint d, unsigned color) {
    CGPoint p[] = {a, b, d};
    brush(c, ink, 2, p, 3);
    brush(c, color, 1, p, 3);
    rect(c, cream, d.x, d.y, 2, 1);
}

static CGImageRef catImage(BOOL running, int frame) CF_RETURNS_RETAINED;
static CGImageRef catImage(BOOL running, int frame) {
    CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
    CGContextRef c = CGBitmapContextCreate(NULL, spriteW, spriteH, 8, spriteW*4, cs, kCGImageAlphaPremultipliedLast);
    CGColorSpaceRelease(cs);
    CGContextTranslateCTM(c, 0, spriteH);
    CGContextScaleCTM(c, 1, -1);
    CGContextSetShouldAntialias(c, false);
    if (!running) {
        SHAPE(c, ink, {3,17},{8,14},{34,14},{43,17},{45,20},{43,24},{36,27},{9,27},{3,24},{1,20});
        SHAPE(c, teal, {3,18},{9,16},{34,16},{42,18},{43,20},{39,23},{7,23},{3,21});
        SHAPE(c, furShadow, {6,19},{12,17},{34,17},{40,20},{36,23},{9,23});
        SHAPE(c, ink, {8,19},{8,14},{11,10},{16,8},{23,8},{29,12},{31,18},{29,22},{13,23});
        SHAPE(c, fur, {10,18},{10,14},{13,11},{18,10},{23,10},{26,13},{28,19},{24,21},{14,21});
        SHAPE(c, stripe, {14,11},{16,10},{18,11},{17,14},{15,13});
        SHAPE(c, stripe, {19,10},{21,10},{23,12},{21,14});
        head(c, 21, 4, YES);
        CGPoint tail[] = {{12,16},{10,18},{12,20},{17,21},{22,20},{25,18}};
        brush(c, ink, 2, tail, 6); brush(c, fur, 1, tail, 6);
        rect(c, cream, 24, 17, 3, 2);
        SHAPE(c, bed, {3,21},{9,23},{36,23},{43,20},{41,23},{35,25},{10,25},{4,23});
        rect(c, 0x88b6ad, 8, 22, 6, 1); rect(c, teal, 16, 23, 9, 1);
        rect(c, teal, 36, 22, 3, 1);
    } else {
        int f = frame % 6, bob = (f == 1 || f == 4) ? 1 : 0;
        CGContextTranslateCTM(c, 0, bob);
        int tailY[] = {8,6,5,6,8,10}, tailX[] = {4,5,6,5,4,3};
        CGPoint tail[] = {{16,14},{10,13},{7,tailY[f]+3},{tailX[f],tailY[f]},{tailX[f],tailY[f]-2}};
        brush(c, ink, 2, tail, 5); brush(c, fur, 1, tail, 5);
        rect(c, cream, tailX[f]-1, tailY[f]-3, 3, 2);
        int backX[] = {5,10,17,22,18,10}, frontX[] = {39,36,28,24,29,36};
        int backY[] = {19,22,24,22,20,18}, frontY[] = {16,20,24,23,19,17};
        limb(c, CGPointMake(18,16), CGPointMake(17,20), CGPointMake(backX[(f+3)%6],backY[(f+3)%6]), stripe);
        limb(c, CGPointMake(29,16), CGPointMake(29,19), CGPointMake(frontX[(f+3)%6],frontY[(f+3)%6]), stripe);
        SHAPE(c, ink, {10,14},{12,10},{18,8},{26,9},{31,10},{34,14},{32,18},{26,20},{18,19},{13,18});
        SHAPE(c, fur, {12,14},{14,11},{18,10},{25,10},{30,12},{32,14},{30,17},{26,18},{18,17},{13,17});
        SHAPE(c, cream, {18,16},{23,16},{26,15},{31,15},{30,17},{25,18},{20,17});
        SHAPE(c, stripe, {16,11},{19,10},{19,13},{17,14});
        SHAPE(c, stripe, {21,10},{23,10},{23,13},{21,12});
        limb(c, CGPointMake(15,16), CGPointMake(13,19), CGPointMake(backX[f],backY[f]), fur);
        limb(c, CGPointMake(29,16), CGPointMake(31,18), CGPointMake(frontX[f],frontY[f]), fur);
        SHAPE(c, teal, {28,10},{31,13},{31,16},{28,18},{27,16},{25,17},{25,15},{28,13});
        head(c, 26, 1, NO);
    }
    CGImageRef image = CGBitmapContextCreateImage(c);
    CGContextRelease(c);
    return image;
}

static CGImageRef sprite(int index) {
    static CGImageRef images[7];
    if (!images[index]) images[index] = catImage(index != 0, MAX(0,index-1));
    return images[index];
}

// Discard clicks on the transparent corners of the cat's tiny overlay.
static BOOL emptyPetPixel(NSRect frame, int image) {
    NSPoint point = NSEvent.mouseLocation;
    if (!NSPointInRect(point,frame)) return NO;
    int x = (int)((point.x-NSMinX(frame))*spriteW/NSWidth(frame));
    int y = MIN(spriteH-1,(int)((NSMaxY(frame)-point.y)*spriteH/NSHeight(frame)));
    static CFDataRef pixels[7];
    if (!pixels[image]) pixels[image] = CGDataProviderCopyData(CGImageGetDataProvider(sprite(image)));
    return pixels[image] && CFDataGetBytePtr(pixels[image])[(y*spriteW+x)*4+3] == 0;
}

static NSString *textField(NSDictionary *s, NSString *key) {
    id v = s[key];
    if (![v isKindOfClass:NSString.class]) return @"";
    return [[v componentsSeparatedByCharactersInSet:NSCharacterSet.controlCharacterSet] componentsJoinedByString:@" "];
}
static BOOL flag(NSDictionary *s, NSString *key) {
    id v = s[key];
    return [v isKindOfClass:NSNumber.class] && [v boolValue];
}
static NSString *phase(NSDictionary *s) {
    if (flag(s, @"confirm")) return @"confirm";
    NSString *state = textField(s, @"state");
    if ([state isEqual:@"idle"] && (flag(s,@"agents") || flag(s,@"tasks"))) state = @"working";
    if ([@[@"working",@"thinking",@"tool_use",@"reviewing"] containsObject:state] && flag(s, @"planning")) return @"planning";
    id until = s[@"done_until"];
    if (([state isEqual:@"idle"] || !state.length) && [until isKindOfClass:NSNumber.class] &&
        [until doubleValue] > NSDate.date.timeIntervalSince1970) return @"finished";
    return state.length ? state : @"unknown";
}
static BOOL active(NSString *p) {
    return [@[@"working",@"thinking",@"tool_use",@"reviewing",@"planning",@"confirm"] containsObject:p];
}
static BOOL chinese(NSDictionary *s) { return [s[@"lang"] isEqual:@"zh"]; }
static BOOL hasTurn(NSDictionary *s) {
    return [s[@"turn_input"] isKindOfClass:NSNumber.class] || [s[@"turn_output"] isKindOfClass:NSNumber.class];
}
static NSString *stateTitle(NSDictionary *s) {
    static NSDictionary *labels;
    if (!labels) labels = @{
        @"idle": @[@"Ready",@"就绪"], @"finished": @[@"Done",@"已完成"], @"working": @[@"Working",@"处理中"],
        @"thinking": @[@"Thinking",@"思考中"], @"planning": @[@"Planning",@"规划中"], @"tool_use": @[@"Running tool",@"执行工具"],
        @"reviewing": @[@"Reviewing",@"审阅中"], @"confirm": @[@"Needs approval",@"待确认"], @"error": @[@"Error",@"错误"],
        @"initializing": @[@"Starting",@"启动中"], @"authenticating": @[@"Signing in",@"认证中"]
    };
    NSArray *label = labels[phase(s)] ?: @[@"Unknown",@"状态未知"];
    return label[chinese(s) ? 1 : 0];
}
static NSString *number(NSDictionary *s, NSString *key) {
    id v = s[key];
    if (![v isKindOfClass:NSNumber.class] || [v longLongValue] < 0) return @"—";
    return [NSNumberFormatter localizedStringFromNumber:v numberStyle:NSNumberFormatterDecimalStyle];
}

static BOOL terminalApp(NSRunningApplication *app) {
    NSArray *ids = @[@"com.apple.terminal", @"com.googlecode.iterm2", @"com.termius.mac",
        @"dev.warp.warp-stable", @"dev.warp.warp-preview", @"com.github.wez.wezterm",
        @"com.mitchellh.ghostty", @"net.kovidgoyal.kitty", @"com.microsoft.vscode",
        @"com.microsoft.vscodeinsiders", @"org.alacritty", @"co.zeit.hyper"];
    NSArray *names = @[@"terminal", @"iterm2", @"termius", @"warp", @"wezterm", @"ghostty",
        @"kitty", @"visual studio code", @"code - insiders", @"alacritty", @"hyper"];
    return [ids containsObject:app.bundleIdentifier.lowercaseString ?: @""] ||
           [names containsObject:app.localizedName.lowercaseString ?: @""];
}

static char visiblePath[PATH_MAX];
static void clearVisible(void) { if (visiblePath[0]) unlink(visiblePath); }
static void stopHelper(int sig) { (void)sig; clearVisible(); _exit(0); }

@interface PetView : NSView
@property(nonatomic, copy) NSDictionary *state;
@property(nonatomic, copy) void (^clicked)(void);
@property(nonatomic) int tick;
@property(nonatomic) BOOL bubble, details;
@end

static NSColor *color(unsigned value) {
    return [NSColor colorWithSRGBRed:((value>>16)&255)/255. green:((value>>8)&255)/255. blue:(value&255)/255. alpha:1];
}
static void drawText(NSString *str, NSRect rect, NSFont *font, NSColor *inkColor, BOOL right) {
    NSMutableParagraphStyle *style = [NSMutableParagraphStyle new];
    style.lineBreakMode = NSLineBreakByTruncatingTail;
    style.alignment = right ? NSTextAlignmentRight : NSTextAlignmentLeft;
    [str drawInRect:rect withAttributes:@{NSFontAttributeName:font, NSForegroundColorAttributeName:inkColor,
                                         NSParagraphStyleAttributeName:style}];
}
static NSArray *infoRows(NSDictionary *state, BOOL details) {
    BOOL zh = chinese(state);
    NSString *p = phase(state);
    NSMutableArray *rows = [NSMutableArray array];
    if (details) {
        NSString *branch = textField(state, @"branch");
        if (branch.length) [rows addObject:@[zh?@"分支":@"Branch",branch]];
        NSString *model = textField(state, @"model");
        if (model.length) [rows addObject:@[zh?@"模型":@"Model",model]];
    }
    if (!details || hasTurn(state) || [p isEqual:@"finished"]) {
        [rows addObject:@[zh?@"本轮输入 / 输出":@"Turn in / out",
                          [NSString stringWithFormat:@"%@ / %@",number(state,@"turn_input"),number(state,@"turn_output")]]];
    }
    if (details) {
        [rows addObject:@[zh?@"会话输入 / 输出":@"Session in / out",
                          [NSString stringWithFormat:@"%@ / %@",number(state,@"input"),number(state,@"output")]]];
    }
    NSString *quota = textField(state,@"quota"), *other = textField(state,@"other_quota");
    [rows addObject:@[zh?@"额度":@"Quota",quota.length ? quota : @"—"]];
    if (details && other.length) [rows addObject:@[@"",other]];
    if (details && [state[@"context_percent"] isKindOfClass:NSNumber.class])
        [rows addObject:@[zh?@"上下文":@"Context",[NSString stringWithFormat:@"%.0f%%",[state[@"context_percent"] doubleValue]]]];
    if (details && [state[@"agents"] isKindOfClass:NSNumber.class])
        [rows addObject:@[zh?@"子代理":@"Subagents",number(state,@"agents")]];
    if (details && flag(state,@"tasks"))
        [rows addObject:@[zh?@"后台任务":@"Background tasks",number(state,@"tasks")]];
    return rows;
}
static CGFloat infoHeight(NSDictionary *state, BOOL details) {
    return 39 + 19 * infoRows(state, details).count;
}

@implementation PetView
- (BOOL)isFlipped { return YES; }
- (BOOL)acceptsFirstMouse:(NSEvent *)event { return YES; }
- (void)mouseDown:(NSEvent *)event { if (self.clicked) self.clicked(); }
- (void)resetCursorRects {
    [super resetCursorRects];
    [self addCursorRect:self.bounds cursor:NSCursor.pointingHandCursor];
}
- (void)drawRect:(NSRect)dirtyRect {
    NSRect bounds = self.bounds;
    if (!self.bubble) {
        int n = active(phase(self.state)) ? 1+self.tick%6 : 0;
        CGContextRef c = NSGraphicsContext.currentContext.CGContext;
        CGContextSaveGState(c);
        CGContextTranslateCTM(c, 0, NSHeight(bounds)); CGContextScaleCTM(c, 1, -1);
        CGContextSetInterpolationQuality(c, kCGInterpolationNone);
        CGContextDrawImage(c, bounds, sprite(n));
        CGContextRestoreGState(c);
        return;
    }
    BOOL zh = chinese(self.state);
    NSBezierPath *background = [NSBezierPath bezierPathWithRoundedRect:NSInsetRect(bounds, .5, .5) xRadius:11 yRadius:11];
    [color(0x20252b) setFill]; [background fill];
    [color(0x4a535d) setStroke]; [background stroke];
    CGFloat w = NSWidth(bounds);
    NSFont *strong = [NSFont systemFontOfSize:13 weight:NSFontWeightSemibold];
    NSFont *small = [NSFont systemFontOfSize:11.5];
    NSFont *digits = [NSFont monospacedDigitSystemFontOfSize:11.5 weight:NSFontWeightMedium];
    NSString *project = textField(self.state, @"project");
    if (!project.length) project = @"agy";
    drawText(project, NSMakeRect(14,10,w-135,19),strong,color(0xf1e7d9),NO);
    NSString *p = phase(self.state);
    unsigned accent = [p isEqual:@"confirm"] ? 0xeecc76 : ([p isEqual:@"error"] ? 0xff9383 : 0x8ed5cc);
    drawText(stateTitle(self.state),NSMakeRect(w-126,11,112,18),small,color(accent),YES);
    NSArray *rows = infoRows(self.state, self.details);
    CGFloat y = 37;
    for (NSArray *row in rows) {
        BOOL quotaRow = [row[0] isEqual:(zh?@"额度":@"Quota")] || ![row[0] length];
        CGFloat labelWidth = quotaRow ? 40 : 105;
        drawText(row[0],NSMakeRect(14,y,labelWidth,16),small,color(0xa3afb9),NO);
        drawText(row[1],NSMakeRect(16+labelWidth,y,w-30-labelWidth,16),digits,color(0xe3e9ed),YES);
        y += 19;
    }
}
@end

@interface PetPanel : NSPanel @end
@implementation PetPanel
- (BOOL)canBecomeKeyWindow { return NO; }
- (BOOL)canBecomeMainWindow { return NO; }
@end

static PetPanel *makePanel(PetView *view) {
    PetPanel *w = [[PetPanel alloc] initWithContentRect:view.frame
         styleMask:NSWindowStyleMaskBorderless|NSWindowStyleMaskNonactivatingPanel
         backing:NSBackingStoreBuffered defer:NO];
    w.opaque = NO; w.backgroundColor = NSColor.clearColor; w.hasShadow = view.bubble;
    w.hidesOnDeactivate = NO; w.level = NSNormalWindowLevel; w.releasedWhenClosed = NO;
    w.collectionBehavior = NSWindowCollectionBehaviorMoveToActiveSpace | NSWindowCollectionBehaviorFullScreenAuxiliary | NSWindowCollectionBehaviorIgnoresCycle;
    w.contentView = view;
    return w;
}

@interface PetController : NSObject
@property(nonatomic, copy) NSString *path;
@property(nonatomic, copy) NSString *quitPath;
@property(nonatomic) pid_t owner, terminal, firstFront;
@property(nonatomic) CGWindowID bound;
@property(nonatomic, strong) PetWindowImage *reader;
@property(nonatomic) NSUInteger generation;
@property(nonatomic) double verifiedAt;
@property(nonatomic, strong) PetView *cat, *bubble;
@property(nonatomic, strong) PetPanel *catPanel, *infoPanel;
@property(nonatomic, copy) NSDictionary *state;
@property(nonatomic) BOOL expanded, dismissed;
@property(nonatomic) BOOL advertised;
@property(nonatomic) double lastUpdate, doneKey;
@property(nonatomic) int tick;
@end

@implementation PetController
- (void)toggle {
    if ([phase(self.state) isEqual:@"finished"] && !self.expanded && !self.dismissed) self.expanded = YES;
    else {
        self.expanded = !self.expanded;
        self.dismissed = !self.expanded;
    }
    [self updateWindows];
}
- (void)connectClicks {
    __weak PetController *weakSelf = self;
    self.cat.clicked = ^{ [weakSelf toggle]; };
    self.bubble.clicked = self.cat.clicked;
}
- (void)start {
    self.firstFront = NSWorkspace.sharedWorkspace.frontmostApplication.processIdentifier;
    self.reader = [PetWindowImage new];
    self.cat = [[PetView alloc] initWithFrame:NSMakeRect(0,0,94,56)];
    self.bubble = [[PetView alloc] initWithFrame:NSMakeRect(0,0,296,94)];
    self.bubble.bubble = YES;
    self.catPanel = makePanel(self.cat); self.infoPanel = makePanel(self.bubble);
    __weak PetController *weakSelf = self;
    [self connectClicks];
    self.quitPath = [self.path.stringByDeletingLastPathComponent stringByAppendingPathComponent:@"quit"];
    [NSWorkspace.sharedWorkspace.notificationCenter addObserver:self selector:@selector(appChanged:)
        name:NSWorkspaceDidActivateApplicationNotification object:nil];
    [self step];
    NSTimer *timer = [NSTimer timerWithTimeInterval:0.125 repeats:YES block:^(__unused NSTimer *timer){ [weakSelf step]; }];
    [NSRunLoop.mainRunLoop addTimer:timer forMode:NSRunLoopCommonModes];
}
- (void)appChanged:(NSNotification *)note { [self hide]; [self updateWindows]; }
- (void)step {
    if ((kill(self.owner,0) && errno == ESRCH) || [NSFileManager.defaultManager fileExistsAtPath:self.quitPath]) {
        [NSApp terminate:nil]; return;
    }
    double now = NSProcessInfo.processInfo.systemUptime;
    if (!self.state || now-self.lastUpdate >= .25) {
        NSData *data = [NSData dataWithContentsOfFile:self.path];
        NSDictionary *fresh = data.length && data.length < 1048576 ? [NSJSONSerialization JSONObjectWithData:data options:0 error:nil] : nil;
        if ([fresh isKindOfClass:NSDictionary.class]) self.state = fresh;
        self.lastUpdate = now;
        id value = self.state[@"done_until"];
        double key = [value isKindOfClass:NSNumber.class] ? [value doubleValue] : 0;
        if (key != self.doneKey) {self.doneKey = key; self.dismissed = NO;}
        [self updateWindows];
    }
    if (self.catPanel.visible && active(phase(self.state))) {
        self.tick = (self.tick+1)%6;
        self.cat.tick = self.tick;
        [self.cat setNeedsDisplay:YES];
    }
    if (self.catPanel.visible) {
        int image = active(phase(self.state)) ? 1+self.tick%6 : 0;
        self.catPanel.ignoresMouseEvents = emptyPetPixel(self.catPanel.frame,image);
    }
}
- (void)hide {
    self.generation++;
    self.verifiedAt = 0;
    [self.catPanel orderOut:nil]; [self.infoPanel orderOut:nil];
    if (self.advertised) { clearVisible(); self.advertised = NO; }
}
// A stopped/background agy can leave its last status line in scrollback.
// Only its terminal's foreground process group can own a visible companion.
- (BOOL)ownerInForeground {
    struct proc_bsdinfo info = {0};
    return proc_pidinfo(self.owner, PROC_PIDTBSDINFO, 0, &info, sizeof(info)) == sizeof(info)
        && info.pbi_pgid && info.e_tpgid == info.pbi_pgid;
}

- (NSDictionary *)targetWindow {
    NSRunningApplication *app = NSWorkspace.sharedWorkspace.frontmostApplication;
    pid_t terminal = self.terminal ?: self.firstFront;
    if (app.processIdentifier != terminal || !terminalApp(app) || ![self ownerInForeground]) return nil;
    NSArray *windows = CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements, kCGNullWindowID));
    for (NSDictionary *w in windows) {
        if ([w[(id)kCGWindowOwnerPID] intValue] != terminal || [w[(id)kCGWindowLayer] intValue] != 0) continue;
        // Do not skip over a frontmost, unrelated window to reach an agy behind it.
        CGWindowID window = [w[(id)kCGWindowNumber] unsignedIntValue];
        if (self.bound && self.bound != window) return nil;
        CGRect r;
        return CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)w[(id)kCGWindowBounds], &r)
            && r.size.width >= 180 && r.size.height >= 100 ? w : nil;
    }
    return nil;
}
- (void)updateWindows {
    NSDictionary *top = [self targetWindow];
    NSArray *marker = self.state[@"marker"];
    CGRect cg;
    if (!top || ![marker isKindOfClass:NSArray.class] || marker.count != 4 ||
        !CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)top[(id)kCGWindowBounds], &cg)) { [self hide]; return; }
    NSScreen *primary = NSScreen.screens.firstObject;
    if (!primary) { [self hide]; return; }
    NSRect terminalRect = NSMakeRect(cg.origin.x,NSMaxY(primary.frame)-CGRectGetMaxY(cg),cg.size.width,cg.size.height);
    CGWindowID window = [top[(id)kCGWindowNumber] unsignedIntValue];
    if (self.verifiedAt && NSProcessInfo.processInfo.systemUptime-self.verifiedAt > .7) [self hide];
    NSUInteger generation = self.generation;
    [self.reader inspectWindow:window frame:cg callback:^(CGImageRef image) {
        if (generation != self.generation) return;
        if (!image || ![marker isEqual:self.state[@"marker"]]) { [self hide]; return; }
        NSDictionary *current = [self targetWindow];
        if ([current[(id)kCGWindowNumber] unsignedIntValue] != window ||
            ![current[(id)kCGWindowBounds] isEqual:top[(id)kCGWindowBounds]]) { [self hide]; return; }
        NSRect catRect = findPromptCatFrame(image, terminalRect, self.state);
        if (NSIsEmptyRect(catRect)) { [self hide]; return; }
        self.bound = window;
        self.verifiedAt = NSProcessInfo.processInfo.systemUptime;
        [self showCat:catRect inTerminal:terminalRect];
    }];
}
- (void)showCat:(NSRect)catRect inTerminal:(NSRect)terminalRect {
    BOOL changed = active(phase(self.cat.state)) != active(phase(self.state));
    self.cat.state = self.state;
    if (!NSEqualRects(catRect,self.catPanel.frame)) [self.catPanel setFrame:catRect display:YES];
    if (changed) [self.cat setNeedsDisplay:YES];
    // The target's CGWindowID belongs to another process. Raise our
    // nonactivating panel at normal window level only after a fresh match.
    if (!self.catPanel.visible || !(self.catPanel.occlusionState & NSWindowOcclusionStateVisible))
        [self.catPanel orderFrontRegardless];
    if (!self.advertised) {
        int fd = open(visiblePath, O_WRONLY|O_CREAT|O_NOFOLLOW|O_CLOEXEC, 0600);
        if (fd >= 0) { close(fd); self.advertised = YES; }
    }
    if (!self.expanded && (self.dismissed || ![phase(self.state) isEqual:@"finished"])) { [self.infoPanel orderOut:nil]; return; }
    self.bubble.state=self.state; self.bubble.details=self.expanded;
    CGFloat infoW = MIN(320, NSWidth(terminalRect)-10), infoH = infoHeight(self.state,self.expanded);
    NSRect infoRect = NSMakeRect(NSMaxX(catRect)-infoW,NSMaxY(catRect)+2,infoW,infoH);
    if (NSMaxY(infoRect) > NSMaxY(terminalRect)-4) {
        infoRect.origin.x = MAX(NSMinX(terminalRect)+4, NSMinX(catRect)-infoW-4);
        infoRect.origin.y = MAX(NSMinY(terminalRect)+4, NSMaxY(terminalRect)-infoH-4);
    }
    [self.infoPanel setFrame:infoRect display:YES]; [self.bubble setNeedsDisplay:YES];
    if (!self.infoPanel.visible || !(self.infoPanel.occlusionState & NSWindowOcclusionStateVisible))
        [self.infoPanel orderWindow:NSWindowAbove relativeTo:self.catPanel.windowNumber];
}
@end

int main(int argc, const char **argv) {
    @autoreleasepool {
        if (argc == 2 && strcmp(argv[1],"--request-window-access") == 0) {
            return requestPetScreenAccess() ? 0 : 1;
        }
        NSMutableDictionary *a = [NSMutableDictionary dictionary];
        for (int i=1;i+1<argc;i+=2) a[@(argv[i])]=@(argv[i+1]);
        __attribute__((objc_precise_lifetime)) PetController *controller=[PetController new];
        controller.path=a[@"--state"];
        controller.owner=[a[@"--pid"] intValue]; controller.terminal=[a[@"--terminal"] intValue];
        if (!controller.path.length || controller.owner<=1 || controller.terminal<0 || controller.terminal==1) return 2;
        NSString *dir = controller.path.stringByDeletingLastPathComponent;
        int lock = open([dir stringByAppendingPathComponent:@"pet.lock"].fileSystemRepresentation,
                        O_RDWR|O_CREAT|O_NOFOLLOW|O_CLOEXEC,0600);
        if (lock<0 || flock(lock, LOCK_EX|LOCK_NB)<0) return 1;
        if (![[dir stringByAppendingPathComponent:@"visible"] getFileSystemRepresentation:visiblePath maxLength:sizeof(visiblePath)]) return 2;
        clearVisible();
        atexit(clearVisible); signal(SIGTERM,stopHelper); signal(SIGHUP,stopHelper); signal(SIGINT,stopHelper);
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        [controller start]; [NSApp run];
        clearVisible(); visiblePath[0]=0; close(lock);
    }
    return 0;
}

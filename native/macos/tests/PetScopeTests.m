// xcrun clang -fobjc-arc -framework Cocoa -framework CoreGraphics PetScopeTests.m -o /tmp/PetScopeTests
#import <Cocoa/Cocoa.h>
#include <sys/wait.h>
#include <util.h>

// The controller only needs the primary display's frame for its Y conversion.
// Supply a display without opening a window or contacting the WindowServer.
@interface TestDisplay : NSObject
+ (NSArray *)screens;
- (NSRect)frame;
@end
@implementation TestDisplay
+ (NSArray *)screens { return @[[self new]]; }
- (NSRect)frame { return NSMakeRect(0,0,1100,800); }
@end
#define NSScreen TestDisplay
#define main petAppMain
#import "../Pet.m"
#undef main
#undef NSScreen

@interface TestPanel : NSObject
@property(nonatomic,getter=isVisible) BOOL visible;
@property(nonatomic) NSRect frame;
@property(nonatomic) NSInteger windowNumber;
@end
@implementation TestPanel
- (void)setFrame:(NSRect)frame display:(BOOL)display { (void)display; self.frame = frame; }
- (void)orderOut:(id)sender { (void)sender; self.visible = NO; }
- (void)orderFrontRegardless { self.visible = YES; }
- (NSWindowOcclusionState)occlusionState { return self.visible ? NSWindowOcclusionStateVisible : 0; }
- (void)orderWindow:(NSWindowOrderingMode)order relativeTo:(NSInteger)parent {
    NSCAssert(order == NSWindowAbove && parent > 0, @"details must stay above the companion");
    self.visible = YES;
}
@end

@interface TestReader : PetWindowImage
@property(nonatomic,copy) PetImageResult result;
@end
@implementation TestReader
- (void)inspectWindow:(CGWindowID)window frame:(CGRect)frame callback:(PetImageResult)callback {
    NSCAssert(window==41 && frame.size.width==640, @"unexpected window request");
    self.result = callback;
}
@end

@interface ScopeController : PetController
@property(nonatomic,copy) NSDictionary *foreground;
@end
@implementation ScopeController
- (NSDictionary *)targetWindow { return self.foreground; }
@end

static void check(BOOL ok, const char *reason) {
    if (!ok) { fprintf(stderr,"FAIL: %s\n", reason); exit(1); }
}

// Only four colored cells vary between an agy tab, its sibling, and a shell.
static CGImageRef fixtureImage(NSArray<NSNumber *> *colors) CF_RETURNS_RETAINED;
static CGImageRef fixtureImage(NSArray<NSNumber *> *colors) {
    CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    CGContextRef c = CGBitmapContextCreate(NULL,640,400,8,0,space,kCGImageAlphaPremultipliedLast);
    CGContextSetRGBFillColor(c,.1,.1,.1,1);
    CGContextFillRect(c,CGRectMake(0,0,640,400));
    CGFloat x = 12;
    for (NSNumber *color in colors) {
        unsigned rgb = color.unsignedIntValue;
        CGContextSetRGBFillColor(c,((rgb>>16)&255)/255.,((rgb>>8)&255)/255.,(rgb&255)/255.,1);
        CGContextFillRect(c,CGRectMake(x,85,8,16));
        x += 8;
    }
    CGImageRef image = CGBitmapContextCreateImage(c);
    CGContextRelease(c); CGColorSpaceRelease(space);
    return image;
}

static void testVisibleSession(void) {
    ScopeController *controller = [ScopeController new];
    TestReader *reader = [TestReader new];
    TestPanel *cat = [TestPanel new], *details = [TestPanel new];
    cat.windowNumber = 42;
    controller.reader = reader;
    controller.catPanel = (PetPanel *)(id)cat;
    controller.infoPanel = (PetPanel *)(id)details;
    NSDictionary *window = @{(id)kCGWindowNumber:@41,(id)kCGWindowBounds:
        CFBridgingRelease(CGRectCreateDictionaryRepresentation(CGRectMake(20,40,640,400)))};
    NSArray *ownColors = @[@0x4087ae,@0xbf6f55,@0x6560bb,@0x65b995];
    controller.state = @{@"marker":ownColors,@"terminal_width":@80,@"state":@"idle"};
    controller.foreground = window;
    CGImageRef own = fixtureImage(ownColors), shell = fixtureImage(@[]);
    CGImageRef sibling = fixtureImage(@[@0xb849ba,@0xbd8159,@0x6094bd,@0xa1ac8c]);
    [controller updateWindows];
    check(!cat.visible && !details.visible,"no overlay before the first confirmation");
    reader.result(own);
    check(cat.visible && !details.visible,"matching tab shows only the cat");
    [controller toggle];
    reader.result(own);
    check(cat.visible && details.visible,"confirmed cat can expand details");

    for (id image in @[(__bridge id)shell,(__bridge id)sibling]) {
        [controller updateWindows]; reader.result((__bridge CGImageRef)image);
        check(!cat.visible && !details.visible,"shell or sibling tab hides both panels");
        [controller updateWindows];
        check(!cat.visible && !details.visible,"returning needs a new confirmation");
        reader.result(own);
        check(cat.visible && details.visible,"verified return to the same session");
    }

    [controller updateWindows];
    PetImageResult old = reader.result;
    controller.foreground = nil;
    [controller appChanged:nil];
    check(!cat.visible && !details.visible,"switching app hides both panels");
    controller.foreground = window;
    [controller appChanged:nil];
    old(own);
    check(!cat.visible && !details.visible,"pre-switch result cannot resurrect either panel");
    reader.result(own);
    check(cat.visible && details.visible,"fresh result restores only a verified session");

    [controller updateWindows];
    controller.foreground = nil;
    reader.result(own);
    check(!cat.visible && !details.visible,"callback rechecks the front window before presenting");
    CGImageRelease(sibling); CGImageRelease(shell); CGImageRelease(own);
}

// Run only in an isolated PTY. Both processes and their groups belong to this test.
static int testTTYChild(void) {
    PetController *controller = [PetController new];
    controller.owner = getpid();
    if (getpgrp()!=tcgetpgrp(STDIN_FILENO) || ![controller ownerInForeground]) return 10;
    pid_t job = fork();
    if (job < 0) return 11;
    if (job == 0) { for (;;) pause(); }
    signal(SIGTTOU,SIG_IGN);
    BOOL ok = setpgid(job,job)==0 && tcsetpgrp(STDIN_FILENO,job)==0 && ![controller ownerInForeground];
    controller.owner = job;
    ok = ok && [controller ownerInForeground];
    controller.owner = getpid();
    ok = tcsetpgrp(STDIN_FILENO,getpgrp())==0 && [controller ownerInForeground] && ok;
    kill(job,SIGTERM); waitpid(job,NULL,0);
    return ok ? 0 : 12;
}

int main(int argc, const char **argv) {
    @autoreleasepool {
        if (argc==2 && strcmp(argv[1],"--tty-child")==0) return testTTYChild();
        testVisibleSession();
        int master;
        pid_t pid = forkpty(&master,NULL,NULL,NULL);
        if (pid < 0) { perror("forkpty"); return 1; }
        if (pid == 0) { execlp(argv[0],argv[0],"--tty-child",NULL); _exit(127); }
        int status;
        check(waitpid(pid,&status,0)==pid, "PTY child completed");
        close(master);
        if (!WIFEXITED(status) || WEXITSTATUS(status)!=0) {
            fprintf(stderr,"PTY foreground-group check failed, wait status %d\n",status);
            return 1;
        }
        puts("PetScope session isolation and PTY foreground-group tests passed");
    }
    return 0;
}

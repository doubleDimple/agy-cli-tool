// xcrun clang -fobjc-arc -framework Cocoa -framework CoreGraphics PetAnchorTests.m -o /tmp/PetAnchorTests
#import "../PetAnchor.h"

static const unsigned markerColors[4] = {0x73b4be,0xc18f5e,0x6d88b8,0xbb7c9c};

static void paint(NSMutableData *data, int width, int height, int x, int y, int w, int h, unsigned rgb) {
    unsigned char *bits = data.mutableBytes;
    for (int j = MAX(0,y); j < MIN(y+h,height); j++) {
        for (int i = MAX(0,x); i < MIN(x+w,width); i++) {
            unsigned char *p = bits+4*(j*width+i);
            p[0] = rgb >> 16; p[1] = rgb >> 8; p[2] = rgb; p[3] = 255;
        }
    }
}

static void drawMark(NSMutableData *data, int w, int h, int x, int y, int cellW, int cellH) {
    for (int i = 0; i < 4; i++) paint(data,w,h,x+i*cellW,y,cellW,cellH,markerColors[i]);
}

static CGImageRef testImage(NSData *data, int w, int h) CF_RETURNS_RETAINED;
static CGImageRef testImage(NSData *data, int w, int h) {
    CGDataProviderRef provider = CGDataProviderCreateWithCFData((__bridge CFDataRef)data);
    CGColorSpaceRef cs = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    CGImageRef image = CGImageCreate(w,h,8,32,4*w,cs,kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big,
                                     provider,NULL,false,kCGRenderingIntentDefault);
    CGColorSpaceRelease(cs);
    CGDataProviderRelease(provider);
    return image;
}

static NSRect locate(NSData *data, int w, int h, NSRect bounds, NSDictionary *state) {
    CGImageRef image = testImage(data,w,h);
    NSRect frame = findPromptCatFrame(image,bounds,state);
    CGImageRelease(image);
    return frame;
}

static NSDictionary *stateForColumns(int columns) {
    return @{@"terminal_width":@(columns), @"marker":@[@(markerColors[0]),@(markerColors[1]),@(markerColors[2]),@(markerColors[3])]};
}

static void require(BOOL success, const char *name) {
    if (!success) { fprintf(stderr,"FAILED: %s\n",name); exit(1); }
}

int main(void) {
    @autoreleasepool {
        // A fictitious Retina terminal with the proportions of a Termius
        // window. The prompt is halfway down an otherwise blank viewport.
        int w=2522, h=1594;
        NSRect bounds = NSMakeRect(-1250,52,1261,797);
        NSMutableData *pixels=[NSMutableData dataWithLength:4*w*h];
        paint(pixels,w,h,0,0,w,h,0x201f29);
        paint(pixels,w,h,18,666,2470,2,0x646369);
        paint(pixels,w,h,18,746,2470,2,0x646369);
        drawMark(pixels,w,h,18,806,19,40);
        NSDictionary *state = stateForColumns(132);
        NSRect frame=locate(pixels,w,h,bounds,state);
        NSRect target=NSMakeRect(NSMinX(bounds)+950,NSMaxY(bounds)-332.5,293.5,141.5);
        require(NSContainsRect(target,frame) && frame.size.height==56,"resting cat lies inside selected area");
        require(fabs(NSMinY(frame)-(NSMaxY(bounds)-333+4)) <= 2,"cat feet above input upper border");
        require(fabs(NSMaxX(frame)-(NSMinX(bounds)+1244-4)) <= 2,"right end aligned to the actual rule");
        require(NSIsEmptyRect(locate(pixels,w,h,bounds,@{})),"missing marker metadata hides panel");
        NSDictionary *other=@{@"marker":@[@11,@22,@33,@44],@"terminal_width":@132};
        require(NSIsEmptyRect(locate(pixels,w,h,bounds,other)),"wrong session tab hides panel");
        NSMutableArray *neighbor = [state[@"marker"] mutableCopy];
        neighbor[3] = @(markerColors[3]+30);
        require(NSIsEmptyRect(locate(pixels,w,h,bounds,@{@"marker":neighbor})),
                "a neighboring session's marker differing by one channel hides the panel");
        // Scroll/multiline prompt in a split, with two dark lines on a light theme.
        w=1000; h=800; bounds=NSMakeRect(93,-45,w,h);
        pixels=[NSMutableData dataWithLength:4*w*h];
        paint(pixels,w,h,0,0,w,h,0xefefee);
        paint(pixels,w,h,115,451,672,1,0x48484a);
        paint(pixels,w,h,115,547,672,1,0x48484a);
        drawMark(pixels,w,h,115,583,12,24);
        state=stateForColumns(56);
        frame=locate(pixels,w,h,bounds,state);
        require(fabs(NSMinY(frame)-(NSMaxY(bounds)-451+4)) <= 1,"tracks a multiline prompt's upper border");
        require(fabs(NSMaxX(frame)-(NSMinX(bounds)+787-4)) <= 1,"tracks the split's right edge");
        paint(pixels,w,h,115,451,672,1,0xefefee);
        paint(pixels,w,h,115,547,672,1,0xefefee);
        require(!NSIsEmptyRect(locate(pixels,w,h,bounds,state)),"a measured unique HUD anchors the estimate if borders are absent");
        drawMark(pixels,w,h,150,141,12,24);
        require(NSIsEmptyRect(locate(pixels,w,h,bounds,state)),"ambiguous repeated session marks hide panel");
        puts("PetAnchor geometry tests passed");
    }
    return 0;
}

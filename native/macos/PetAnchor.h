// Coordinates in the sampled bitmap start at its top left. Only the final
// conversion uses Cocoa screen points, whose origin is at the bottom left.
#pragma once
#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>

typedef struct { int w, h; const unsigned char *rgba; } PetRaster;
typedef struct { int left, top, bottom; double pitch; } PetMark;
typedef struct { int left, right, y; } PetStroke;
enum { petMarkerTolerance = 14 };

static inline const unsigned char *petPixel(PetRaster r, int x, int y) {
    return r.rgba + 4*((size_t)y*r.w + x);
}

static inline BOOL petNear(const unsigned char *a, const unsigned char *b, int tolerance) {
    return abs(a[0]-b[0]) <= tolerance && abs(a[1]-b[1]) <= tolerance && abs(a[2]-b[2]) <= tolerance;
}

// A terminal font can leave a narrow antialiased seam between adjacent cells.
// Check their measured widths and spacing rather than assuming a font size.
static int petMarkRow(const unsigned char *row, int width, int x,
                      unsigned char colors[4][3], double *pitch) {
    int start = x, firstWidth = 0, lastStart = x;
    for (int i = 0; i < 4; i++) {
        int gap = 0;
        while (x < width && !petNear(row+4*x, colors[i], petMarkerTolerance)) {
            if (++gap > MIN(5, 1+firstWidth/3)) return 0;
            x++;
        }
        int begin = x;
        while (x < width && petNear(row+4*x, colors[i], petMarkerTolerance)) x++;
        int n = x-begin;
        if (n < 2 || n > 100 || (i && abs(n-firstWidth) > MAX(2,firstWidth/3))) return 0;
        if (!i) firstWidth = n;
        lastStart = begin;
    }
    *pitch = (lastStart-start)/3.0;
    return x-start;
}

static BOOL petFindMark(PetRaster r, unsigned char colors[4][3], PetMark *mark) {
    int hits = 0;
    for (int y = 0; y < r.h; y += 2) {
        const unsigned char *row = petPixel(r,0,y);
        for (int x = 0; x < r.w-7; x++) {
            if (!petNear(row+4*x,colors[0],petMarkerTolerance)) continue;
            if (x && petNear(row+4*(x-1),colors[0],petMarkerTolerance)) continue;
            double pitch = 0;
            int width = petMarkRow(row,r.w,x,colors,&pitch);
            if (!width) continue;
            if (!hits) *mark = (PetMark){x,y,y,pitch};
            else if (abs(x-mark->left) > 2 || y-mark->bottom > 5 ||
                     fabs(pitch-mark->pitch) > 2 || y == mark->bottom) return NO;
            mark->bottom = y;
            hits++;
            x += width-1;
        }
    }
    return hits >= 2;
}

// Find a long, thin prompt separator on light or dark terminal themes. Its
// color should differ from both rows beside it and stay constant horizontally.
static BOOL petStrokeAt(PetRaster r, int y, PetMark mark, int paneWidth, PetStroke *stroke) {
    int dy = MAX(2, (int)ceil(mark.pitch*.25));
    if (y < dy || y >= r.h-dy) return NO;
    int left = MAX(0, mark.left-(int)ceil(2*mark.pitch));
    int right = MIN(r.w, mark.left+paneWidth+(int)ceil(2*mark.pitch));
    int maxGap = MAX(2,(int)ceil(.5*mark.pitch));
    int minimum = MAX(15,(int)(.66*paneWidth));
    const unsigned char *row = petPixel(r,0,y), *above = petPixel(r,0,y-dy), *below = petPixel(r,0,y+dy);
    int start = -1, last = -1, count = 0;
    for (int x = left; x <= right; x++) {
        if (x < right) {
            const unsigned char *p = row+4*x;
            if (!petNear(p,above+4*x,8) && !petNear(p,below+4*x,8) &&
                (start < 0 || petNear(p,row+4*start,22))) {
                if (start < 0) start = x;
                count++;
                last = x;
                continue;
            }
            if (start < 0 || x-last <= maxGap) continue;
        }
        if (start >= 0 && abs(start-mark.left) <= 4*mark.pitch && last-start+1 >= minimum &&
            count >= .72*(last-start+1)) {
            *stroke = (PetStroke){start,last+1,y};
            return YES;
        }
        start = last = -1;
        count = 0;
        if (x > mark.left+4*mark.pitch) return NO;
    }
    return NO;
}

static NSRect petFrameFromMark(PetRaster r, NSRect terminal, NSDictionary *state, PetMark mark) {
    double center = .5*(mark.top+mark.bottom);
    double cellH = MIN(3.1*mark.pitch,MAX(1.55*mark.pitch,mark.bottom-mark.top+2.0));
    NSInteger columns = [state[@"terminal_width"] integerValue];
    int paneW = r.w-mark.left;
    if (columns >= 8 && columns <= 4096) paneW = MIN(paneW,(int)round(columns*mark.pitch));
    if (paneW < 8*mark.pitch) return NSZeroRect;
    // The HUD marker is one row below the native model line. In a one-line
    // input, the bottom and top borders sit two and four rows above its center.
    double top = center-4*cellH;
    double right = MIN(r.w,mark.left + paneW - 1.5*mark.pitch);
    PetStroke lower = {0}, candidate;
    double best = DBL_MAX;
    for (int y = MAX(0,(int)(center-3.3*cellH)); y < center-.8*cellH; y++) {
        if (petStrokeAt(r,y,mark,paneW,&candidate) && fabs(y-center+2*cellH) < best) {
            lower = candidate;
            best = fabs(y-center+2*cellH);
        }
    }
    if (lower.right) {
        right = lower.right;
        top = lower.y-2*cellH;
        int first = MAX(0,(int)(lower.y-18*cellH));
        for (int y = (int)(lower.y-1.15*cellH); y >= first; y--) {
            if (petStrokeAt(r,y,mark,paneW,&candidate) &&
                abs(candidate.right-lower.right) <= 2*mark.pitch && abs(candidate.left-lower.left) <= 2*mark.pitch) {
                top = y;
                right = candidate.right;
                break;
            }
        }
    }
    CGFloat sx = NSWidth(terminal)/r.w, sy = NSHeight(terminal)/r.h;
    CGFloat availableH = top*sy-8;
    int scale = availableH >= 56 ? 2 : availableH >= 28 ? 1 : 0;
    CGFloat w = 47*scale, h = 28*scale;
    if (!scale || (right-mark.left)*sx < w+8) return NSZeroRect;
    return NSMakeRect(round(NSMinX(terminal)+right*sx-w-4),
                      round(NSMaxY(terminal)-top*sy+4),w,h);
}

// The capture must contain the complete, unshadowed target window (no global
// screen coordinates or private terminal text needed). No matching unique
// marker means there is no proven association with the foreground terminal tab.
static NSRect findPromptCatFrame(CGImageRef image, NSRect terminal, NSDictionary *state) {
    NSArray *values = state[@"marker"];
    if (!image || NSIsEmptyRect(terminal) || ![values isKindOfClass:NSArray.class] || values.count != 4) return NSZeroRect;
    unsigned char colors[4][3];
    for (int i = 0; i < 4; i++) {
        if (![values[i] isKindOfClass:NSNumber.class] || [values[i] longLongValue] < 0 ||
            [values[i] longLongValue] > 0xffffff) return NSZeroRect;
        unsigned value = [values[i] unsignedIntValue];
        colors[i][0] = value >> 16; colors[i][1] = value >> 8; colors[i][2] = value;
    }
    size_t srcW = CGImageGetWidth(image), srcH = CGImageGetHeight(image);
    if (!srcW || !srcH) return NSZeroRect;
    double factor = MIN(1.0,MIN(2500.0/srcW,2000.0/srcH));
    int w = (int)floor(srcW*factor), h = (int)floor(srcH*factor);
    if (w < 16 || h < 16) return NSZeroRect;
    CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    if (!space) return NSZeroRect;
    CGContextRef bitmap = CGBitmapContextCreate(NULL,w,h,8,4*w,space,
        kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
    CGColorSpaceRelease(space);
    if (!bitmap) return NSZeroRect;
    CGContextSetInterpolationQuality(bitmap,kCGInterpolationLow);
    CGContextSetBlendMode(bitmap,kCGBlendModeCopy);
    CGContextDrawImage(bitmap,CGRectMake(0,0,w,h),image);
    PetRaster raster = { w,h,CGBitmapContextGetData(bitmap) };
    PetMark mark = {0};
    NSRect frame = NSZeroRect;
    if (raster.rgba && petFindMark(raster,colors,&mark)) frame = petFrameFromMark(raster,terminal,state,mark);
    CGContextRelease(bitmap);
    return frame;
}

// Synthetic scrolling desktop. Uses the production encoder without screen or accessibility access.
#define QD_BENCH 1
#import "../video_darwin.m"
#import <CoreText/CoreText.h>
#import <ImageIO/ImageIO.h>
#import <QuartzCore/QuartzCore.h>
#include <stdatomic.h>
static double start, first, latencies[180];
static int frames;
static FILE *out;
static dispatch_semaphore_t slots;
void qdVideoPacket(unsigned long long token, void *data, int size, void *cfg, int n, long long pts) {
    if (!size) {
        fprintf(stderr, "Encoder error\n");
        exit(3);
    }
    double now = CACurrentMediaTime();
    if (!frames) {
        first = now;
        if (!n)
            exit(4);
    }
    latencies[frames++] = (now - start - pts / 1e6) * 1000;
    uint32_t header[] = {htonl(size + n), htonl(n), htonl(pts >> 32), htonl(pts)};
    fwrite(header, 1, 16, out);
    if (n)
        fwrite(cfg, 1, n, out);
    fwrite(data, 1, size, out);
    dispatch_semaphore_signal(slots);
}
static void save(CGImageRef image, int w, int h, int jpeg) {
    CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
    CGContextRef c =
        CGBitmapContextCreate(NULL, w, h, 8, w * 4, cs, (CGBitmapInfo)kCGImageAlphaNoneSkipLast);
    CGContextSetInterpolationQuality(c, kCGInterpolationHigh);
    CGContextDrawImage(c, CGRectMake(0, 0, w, h), image);
    CGImageRef snap = CGBitmapContextCreateImage(c);
    NSString *file = jpeg ? [NSString stringWithFormat:@"old-%d.jpg", w] : @"source.png";
    CGImageDestinationRef dest =
        CGImageDestinationCreateWithURL((CFURLRef)[NSURL fileURLWithPath:file],
                                        jpeg ? CFSTR("public.jpeg") : CFSTR("public.png"), 1, NULL);
    CGImageDestinationAddImage(
        dest, snap,
        (CFDictionaryRef)
            @{(id)kCGImageDestinationLossyCompressionQuality : @(w == 1152 ? .54 : .8)});
    CGImageDestinationFinalize(dest);
    CFRelease(dest);
    CGImageRelease(snap);
    CGContextRelease(c);
    CGColorSpaceRelease(cs);
}
int main(int argc, char **argv) {
    @autoreleasepool {
        int w = argc > 1 ? atoi(argv[1]) : 2560, h = w * 10 / 16,
            bitrate = w == 2560 ? 26000000 : 48000000;
        out = fopen("test.qdv", "wb");
        slots = dispatch_semaphore_create(4);
        VTCompressionSessionRef vt = makeEncoder(1, w, h, 60, bitrate);
        if (!vt) {
            fprintf(stderr, "VideoToolbox unavailable\n");
            return 2;
        }
        CFTypeRef hw = NULL;
        OSStatus info = VTSessionCopyProperty(
            vt, kVTCompressionPropertyKey_UsingHardwareAcceleratedVideoEncoder, NULL, &hw);
        printf("%dx%d hardware_report=%d property=%d\n", w, h, hw == kCFBooleanTrue, info);
        if (hw)
            CFRelease(hw);
        CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
        int rows = h + 900;
        CGContextRef c = CGBitmapContextCreate(NULL, w, rows, 8, w * 4, cs,
                                               kCGBitmapByteOrder32Little | kCGImageAlphaNoneSkipFirst);
        CGColorSpaceRelease(cs);
        CGContextSetRGBFillColor(c, 1, 1, 1, 1);
        CGContextFillRect(c, CGRectMake(0, 0, w, rows));
        for (int i = 0; i < rows / 32; i++) {
            CTFontRef font = CTFontCreateWithName(CFSTR("PingFangSC-Regular"), 14 + (i % 5) * 2, NULL);
            CGContextSetRGBFillColor(c, 0.11, 0.17, 0.25, 1);
            NSString *s =
                [NSString stringWithFormat:@"%04d   轻渡 | 文档预览 · 文件传输 · 屏幕共享      "
                                           @"Abcdefghij  0123456789   1Il ! |  输入文字   {:.3f}    ",
                                           i];
            NSAttributedString *str = [[[NSAttributedString alloc]
                initWithString:s
                    attributes:@{
                        (id)kCTFontAttributeName : (id)font,
                        (id)kCTForegroundColorFromContextAttributeName : @YES
                    }] autorelease];
            CTLineRef line = CTLineCreateWithAttributedString((CFAttributedStringRef)str);
            for (int x = 16; x < w; x += 1050) {
                CGContextSetTextPosition(c, x, i * 32 + 6);
                CTLineDraw(line, c);
            }
            CFRelease(line);
            CFRelease(font);
        }
        CGImageRef source = CGBitmapContextCreateImage(c);
        CGImageRef firstImage = CGImageCreateWithImageInRect(source, CGRectMake(0, 0, w, h));
        save(firstImage, w, h, 0);
        save(firstImage, 1152, 720, 1);
        save(firstImage, 1920, 1200, 1);
        CGImageRelease(firstImage);
        CGImageRelease(source);
        CVPixelBufferPoolRef pool;
        CVPixelBufferPoolCreate(
            NULL, NULL, (CFDictionaryRef) @{
                (id)kCVPixelBufferWidthKey : @(w),
                (id)kCVPixelBufferHeightKey : @(h),
                (id)kCVPixelBufferPixelFormatTypeKey : @(kCVPixelFormatType_32BGRA),
                (id)kCVPixelBufferIOSurfacePropertiesKey : @{}
            },
            &pool);
        start = CACurrentMediaTime();
        for (int i = 0; i < 180; i++) {
            double wait = start + i / 60.0 - CACurrentMediaTime();
            if (wait > 0)
                usleep((int)(wait * 1e6));
            if (dispatch_semaphore_wait(slots, dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC)))
                return 5;
            CVPixelBufferRef buf = NULL;
            CVPixelBufferPoolCreatePixelBuffer(NULL, pool, &buf);
            CVPixelBufferLockBaseAddress(buf, 0);
            int offset = i < 30 ? 0 : (i - 30) * 5;
            for (int y = 0; y < h; y++)
                memcpy(CVPixelBufferGetBaseAddress(buf) + y * CVPixelBufferGetBytesPerRow(buf),
                       CGBitmapContextGetData(c) + (y + offset) * w * 4, w * 4);
            CVPixelBufferUnlockBaseAddress(buf, 0);
            OSStatus rc = VTCompressionSessionEncodeFrame(vt, buf, CMTimeMake(i, 60), CMTimeMake(1, 60),
                                                          NULL, NULL, NULL);
            CVPixelBufferRelease(buf);
            if (rc)
                return 6;
        }
        VTCompressionSessionCompleteFrames(vt, kCMTimeInvalid);
        VTCompressionSessionInvalidate(vt);
        CFRelease(vt);
        CVPixelBufferPoolRelease(pool);
        CGContextRelease(c);
        double end = CACurrentMediaTime();
        qsort_b(latencies, frames, sizeof(double), ^int(const void *a, const void *b) {
          return *(double *)a > *(double *)b ? 1 : -1;
        });
        printf("frames=%d rate=%.1f first=%.1fms median=%.1fms p95=%.1fms bitrate=%.2fMbps\n", frames,
               frames / (end - start), 1000 * (first - start), latencies[frames / 2],
               latencies[(int)(frames * .95)], ftell(out) * 8 / 3e6);
        fclose(out);
        return frames == 180 ? 0 : 7;
    }
}

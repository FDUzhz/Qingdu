// SCStream -> VideoToolbox. Pixel buffers stay on the native side. Only compressed
// access units cross into Go. Each key frame carries the decoder configuration.
#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <VideoToolbox/VideoToolbox.h>

extern void qdVideoPacket(unsigned long long token, void *data, int size, void *config, int configSize,
                          long long timestamp);

// A revoked selection must end the grant, including the JPEG fallback and
// control channel. Encoder or transport errors may still be retried.
BOOL qdCaptureRevoked(NSError *error) {
    if (![error.domain isEqualToString:SCStreamErrorDomain])
        return NO;
    if (@available(macOS 15.0, *)) {
        if (error.code == SCStreamErrorSystemStoppedStream)
            return YES;
    }
    return error.code == SCStreamErrorUserStopped || error.code == SCStreamErrorUserDeclined ||
           error.code == SCStreamErrorNoCaptureSource;
}

static void encoded(void *context, void *source, OSStatus err, VTEncodeInfoFlags flags,
                    CMSampleBufferRef sample) {
    @autoreleasepool {
        uintptr_t token = (uintptr_t)context;
        if (flags & kVTEncodeInfo_FrameDropped)
            return;
        if (err || !sample || !CMSampleBufferDataIsReady(sample)) {
            qdVideoPacket(token, NULL, 0, NULL, 0, 0);
            return;
        }
        NSArray *attachments = (NSArray *)CMSampleBufferGetSampleAttachmentsArray(sample, false);
        BOOL key = ![attachments.firstObject[(id)kCMSampleAttachmentKey_NotSync] boolValue];
        NSData *avcc = nil;
        if (key) {
            NSDictionary *atoms = (NSDictionary *)CMFormatDescriptionGetExtension(
                CMSampleBufferGetFormatDescription(sample),
                kCMFormatDescriptionExtension_SampleDescriptionExtensionAtoms);
            avcc = atoms[@"avcC"];
            if (avcc.length < 7) {
                qdVideoPacket(token, NULL, 0, NULL, 0, 0);
                return;
            }
        }
        CMBlockBufferRef block = CMSampleBufferGetDataBuffer(sample);
        size_t length = CMBlockBufferGetDataLength(block);
        size_t contiguous = 0;
        char *data = NULL;
        NSMutableData *copy = nil;
        if (CMBlockBufferGetDataPointer(block, 0, &contiguous, NULL, &data) || contiguous != length) {
            copy = [NSMutableData dataWithLength:length];
            data = copy.mutableBytes;
            if (CMBlockBufferCopyDataBytes(block, 0, length, data))
                length = 0;
        }
        CMTime time = CMTimeConvertScale(CMSampleBufferGetPresentationTimeStamp(sample), 1000000,
                                         kCMTimeRoundingMethod_Default);
        qdVideoPacket(token, data, (int)length, (void *)avcc.bytes, (int)avcc.length, time.value);
    }
}

static VTCompressionSessionRef makeEncoder(uintptr_t token, int width, int height, int fps,
                                           int bitrate) {
    VTCompressionSessionRef vt = NULL;
    // Older encoders may not accept the low-latency specification.
    for (int low = 1; low >= -1 && !vt; low--) {
        NSMutableDictionary *spec =
            [@{(id)kVTVideoEncoderSpecification_RequireHardwareAcceleratedVideoEncoder : @YES}
                mutableCopy];
        if (low < 0)
            [spec removeAllObjects];
        if (low > 0)
            spec[(id)kVTVideoEncoderSpecification_EnableLowLatencyRateControl] = @YES;
        OSStatus err =
            VTCompressionSessionCreate(NULL, width, height, kCMVideoCodecType_H264,
                                       (CFDictionaryRef)spec, NULL, NULL, encoded, (void *)token, &vt);
        [spec release];
        if (err)
            vt = NULL;
#ifdef QD_BENCH
        fprintf(stderr, "hardware required=%d low latency=%d create=%d\n", low >= 0, low > 0, err);
#endif
    }
    if (!vt)
        return NULL;
    VTSessionSetProperty(vt, kVTCompressionPropertyKey_RealTime, kCFBooleanTrue);
    VTSessionSetProperty(vt, kVTCompressionPropertyKey_AllowFrameReordering, kCFBooleanFalse);
    VTSessionSetProperty(vt, kVTCompressionPropertyKey_ProfileLevel,
                         kVTProfileLevel_H264_High_AutoLevel);
    VTSessionSetProperty(vt, kVTCompressionPropertyKey_ExpectedFrameRate, (CFNumberRef) @(fps));
    VTSessionSetProperty(vt, kVTCompressionPropertyKey_MaxKeyFrameInterval, (CFNumberRef) @(fps * 2));
    VTSessionSetProperty(vt, kVTCompressionPropertyKey_MaxKeyFrameIntervalDuration, (CFNumberRef) @2);
    VTSessionSetProperty(vt, kVTCompressionPropertyKey_MaxFrameDelayCount, (CFNumberRef) @0);
    VTSessionSetProperty(vt, kVTCompressionPropertyKey_PrioritizeEncodingSpeedOverQuality,
                         kCFBooleanTrue);
    if (VTSessionSetProperty(vt, kVTCompressionPropertyKey_AverageBitRate, (CFNumberRef) @(bitrate)) ||
        VTCompressionSessionPrepareToEncodeFrames(vt)) {
        VTCompressionSessionInvalidate(vt);
        CFRelease(vt);
        return NULL;
    }
    return vt;
}

@interface QDVideo : NSObject <SCStreamOutput, SCStreamDelegate> {
  @public
    uintptr_t token;
    CGDirectDisplayID display;
    SCStream *stream;
    VTCompressionSessionRef encoder;
    dispatch_queue_t queue;
    BOOL stopped;
    int frameRate;
    uint64_t generation;
    BOOL flushPending;
}
@end

@implementation QDVideo
- (void)stream:(SCStream *)s didStopWithError:(NSError *)error {
    qdVideoPacket(token, NULL, qdCaptureRevoked(error) ? -1 : 0, NULL, 0, 0);
}
- (void)scheduleFlush {
    if (flushPending || stopped)
        return;
    flushPending = YES;
    uint64_t last = generation;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 90 * NSEC_PER_MSEC), queue, ^{
      self->flushPending = NO;
      if (self->stopped)
          return;
      if (self->generation == last)
          VTCompressionSessionCompleteFrames(self->encoder, kCMTimeInvalid);
      else
          [self scheduleFlush];
    });
}
- (void)stream:(SCStream *)s
    didOutputSampleBuffer:(CMSampleBufferRef)sample
                   ofType:(SCStreamOutputType)type {
    @autoreleasepool {
        if (stopped || type != SCStreamOutputTypeScreen || !CMSampleBufferIsValid(sample))
            return;
        NSArray *metadata = (NSArray *)CMSampleBufferGetSampleAttachmentsArray(sample, false);
        NSNumber *status = metadata.firstObject[SCStreamFrameInfoStatus];
        if (!CGDisplayIsActive(display)) {
            qdVideoPacket(token, NULL, -1, NULL, 0, 0);
            return;
        }
        if (status && status.integerValue == SCFrameStatusIdle)
            return;
        if (status && (status.integerValue == SCFrameStatusBlank ||
                       status.integerValue == SCFrameStatusStopped)) {
            qdVideoPacket(token, NULL, 0, NULL, 0, 0);
            return;
        }
        if (status && status.integerValue != SCFrameStatusComplete &&
            status.integerValue != SCFrameStatusStarted)
            return;
        CVPixelBufferRef pixels = CMSampleBufferGetImageBuffer(sample);
        if (!pixels)
            return;
        OSStatus err = VTCompressionSessionEncodeFrame(encoder, pixels,
                                                       CMSampleBufferGetPresentationTimeStamp(sample),
                                                       CMTimeMake(1, frameRate), NULL, NULL, NULL);
        if (err) {
            qdVideoPacket(token, NULL, 0, NULL, 0, 0);
            return;
        }
        // An unchanged desktop may never supply a subsequent frame. Flush
        // buffered work after motion stops, without blocking every sample.
        generation++;
        [self scheduleFlush];
    }
}
- (void)dealloc {
    if (encoder) {
        VTCompressionSessionInvalidate(encoder);
        CFRelease(encoder);
    }
    [stream release];
    if (queue)
        dispatch_release(queue);
    [super dealloc];
}
@end

#ifndef QD_BENCH
extern SCContentFilter *copyAuthorizedFilter(CGDirectDisplayID *);
int qdCanControl(void) {
    @autoreleasepool {
        CGDirectDisplayID display;
        SCContentFilter *filter = [copyAuthorizedFilter(&display) autorelease];
        return filter && CGDisplayIsActive(display) && AXIsProcessTrusted();
    }
}

void *startVideo(unsigned long long token, int maxWidth, int fps, int bitrate) {
    @autoreleasepool {
        CGDirectDisplayID display;
        SCContentFilter *filter = [copyAuthorizedFilter(&display) autorelease];
        if (!filter || !CGDisplayIsActive(display)) {
            qdVideoPacket(token, NULL, -1, NULL, 0, 0);
            return NULL;
        }
        QDVideo *v = [QDVideo new];
        v->token = token;
        v->display = display;
        v->frameRate = fps;
        v->queue = dispatch_queue_create("local.qingdu.encode",
                                         dispatch_queue_attr_make_with_qos_class(
                                             DISPATCH_QUEUE_SERIAL, QOS_CLASS_USER_INTERACTIVE, 0));
        dispatch_async(v->queue, ^{
          @autoreleasepool {
              if (v->stopped)
                  return;
              CGSize size = filter.contentRect.size;
              if (size.width < 1 || size.height < 1) {
                  qdVideoPacket(token, NULL, 0, NULL, 0, 0);
                  return;
              }
              double scale = MIN(filter.pointPixelScale, maxWidth / MAX(size.width, size.height));
              // H.264 level 5.2 supports 36,864 macroblocks per frame.
              scale = MIN(scale, sqrt(9200000.0 / (size.width * size.height)));
              int width = 2 * (int)floor(size.width * scale / 2);
              int height = 2 * (int)floor(size.height * scale / 2);
              v->encoder = makeEncoder(token, width, height, fps, bitrate);
              if (!v->encoder) {
                  qdVideoPacket(token, NULL, 0, NULL, 0, 0);
                  return;
              }
              SCStreamConfiguration *c = [[[SCStreamConfiguration alloc] init] autorelease];
              c.width = width;
              c.height = height;
              c.queueDepth = 3;
              c.showsCursor = YES;
              c.minimumFrameInterval = CMTimeMake(1, fps);
              c.pixelFormat = kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange;
              c.colorMatrix = kCGDisplayStreamYCbCrMatrix_ITU_R_709_2;
              v->stream = [[SCStream alloc] initWithFilter:filter configuration:c delegate:v];
              NSError *addError = nil;
              if (![v->stream addStreamOutput:v
                                         type:SCStreamOutputTypeScreen
                           sampleHandlerQueue:v->queue
                                        error:&addError]) {
                  qdVideoPacket(token, NULL, 0, NULL, 0, 0);
                  return;
              }
              [v->stream startCaptureWithCompletionHandler:^(NSError *e) {
                if (e)
                    qdVideoPacket(token, NULL, qdCaptureRevoked(e) ? -1 : 0, NULL, 0, 0);
              }];
          }
        });
        return v;
    }
}
void stopVideo(void *ptr) {
    QDVideo *v = ptr;
    if (!v)
        return;
    dispatch_async(v->queue, ^{
      @autoreleasepool {
          v->stopped = YES;
          if (v->stream) {
              [v->stream removeStreamOutput:v type:SCStreamOutputTypeScreen error:NULL];
              [v->stream stopCaptureWithCompletionHandler:nil];
              [v->stream release];
              v->stream = nil;
          }
          if (v->encoder) {
              VTCompressionSessionInvalidate(v->encoder);
              CFRelease(v->encoder);
              v->encoder = NULL;
          }
      }
    });
    [v release];
}

#endif

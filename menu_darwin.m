#import <ApplicationServices/ApplicationServices.h>
#import <Carbon/Carbon.h>
#import <Cocoa/Cocoa.h>
#import <ImageIO/ImageIO.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <WebKit/WebKit.h>
extern void stopSharing(void);
static NSStatusItem *tray;
static NSMenuItem *stop;
static NSURL *home;
static id wakeToken;
extern int quickFile(const char *);
extern int quickText(const char *);
extern int quickImage(const void *, int);

static void report(BOOL success) {
    dispatch_async(dispatch_get_main_queue(), ^{
      tray.button.image = [NSImage
          imageWithSystemSymbolName:success ? @"checkmark.circle.fill" : @"exclamationmark.triangle.fill"
           accessibilityDescription:@"轻渡"];
      if (!success)
          NSBeep();
      dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
        tray.button.image = [NSImage imageWithSystemSymbolName:@"paperplane.fill"
                                      accessibilityDescription:@"轻渡"];
      });
    });
}
static void sendFiles(NSArray<NSURL *> *list) {
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
      @autoreleasepool {
          BOOL ok = YES;
          for (NSURL *url in list)
              if (!quickFile(url.fileSystemRepresentation))
                  ok = NO;
          report(ok);
      }
    });
}
static NSWindow *mainWindow;
static WKWebView *web;
static void openHome(void) {
    if (mainWindow.miniaturized)
        [mainWindow deminiaturize:nil];
    [mainWindow makeKeyAndOrderFront:nil];
    [NSApp activate];
}
extern void qdHotkey(void);
extern void qdHotkeyStatus(int);
static EventHotKeyRef shotKey;
static OSStatus shotPressed(EventHandlerCallRef handler, EventRef event, void *context) {
    EventHotKeyID identifier = {0};
    if (GetEventParameter(event, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof(identifier),
                          NULL, &identifier) != noErr ||
        identifier.signature != 'QdSc')
        return eventNotHandledErr;
    qdHotkey();
    return noErr;
}
int prepareShot(int hide) {
    __block BOOL allowed = NO;
    dispatch_sync(dispatch_get_main_queue(), ^{
      allowed = CGPreflightScreenCaptureAccess() || CGRequestScreenCaptureAccess();
      if (allowed && hide)
          [mainWindow orderOut:nil];
    });
    return allowed;
}
void restoreShot(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
      openHome();
      [web evaluateJavaScript:@"window.qingduRefresh?.()" completionHandler:nil];
    });
}
static void installMenu(void) {
    NSMenu *bar = [[[NSMenu alloc] init] autorelease];
    NSMenu *app = [[[NSMenu alloc] initWithTitle:@"轻渡"] autorelease];
    [bar addItemWithTitle:@"轻渡" action:NULL keyEquivalent:@""].submenu = app;
    [app addItemWithTitle:@"关于轻渡" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
    [app addItem:[NSMenuItem separatorItem]];
    [app addItemWithTitle:@"隐藏轻渡" action:@selector(hide:) keyEquivalent:@"h"];
    [app addItemWithTitle:@"退出轻渡" action:@selector(terminate:) keyEquivalent:@"q"];
    NSMenu *file = [[[NSMenu alloc] initWithTitle:@"文件"] autorelease];
    [bar addItemWithTitle:@"文件" action:NULL keyEquivalent:@""].submenu = file;
    [file addItemWithTitle:@"发送文件…" action:@selector(sendFiles:) keyEquivalent:@"o"].target =
        NSApp.delegate;
    [file addItemWithTitle:@"关闭窗口" action:@selector(performClose:) keyEquivalent:@"w"];
    NSMenu *edit = [[[NSMenu alloc] initWithTitle:@"编辑"] autorelease];
    [bar addItemWithTitle:@"编辑" action:NULL keyEquivalent:@""].submenu = edit;
    [edit addItemWithTitle:@"撤销" action:@selector(undo:) keyEquivalent:@"z"];
    [edit addItemWithTitle:@"重做" action:@selector(redo:) keyEquivalent:@"Z"];
    [edit addItem:[NSMenuItem separatorItem]];
    [edit addItemWithTitle:@"剪切" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"拷贝" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"粘贴" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"全选" action:@selector(selectAll:) keyEquivalent:@"a"];
    NSMenu *window = [[[NSMenu alloc] initWithTitle:@"窗口"] autorelease];
    [bar addItemWithTitle:@"窗口" action:NULL keyEquivalent:@""].submenu = window;
    [window addItemWithTitle:@"打开轻渡" action:@selector(openWindow:) keyEquivalent:@"1"].target =
        NSApp.delegate;
    [window addItemWithTitle:@"最小化" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [window addItemWithTitle:@"缩放" action:@selector(performZoom:) keyEquivalent:@""];
    NSApp.mainMenu = bar;
    NSApp.windowsMenu = window;
}

@interface QingduDelegate
    : NSObject <NSApplicationDelegate, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate>
@end
@implementation QingduDelegate
- (void)createMainWindow {
    installMenu();
    mainWindow = [[NSWindow alloc]
        initWithContentRect:NSMakeRect(0, 0, 1090, 754)
                  styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
                            NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
                    backing:NSBackingStoreBuffered
                      defer:NO];
    mainWindow.releasedWhenClosed = NO;
    mainWindow.title = @"轻渡";
    mainWindow.minSize = NSMakeSize(760, 540);
    [mainWindow center];
    [mainWindow setFrameAutosaveName:@"QingduMainWindow"];
    WKWebViewConfiguration *config = [[[WKWebViewConfiguration alloc] init] autorelease];
    config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
    config.preferences.elementFullscreenEnabled = YES;
    web = [[WKWebView alloc] initWithFrame:mainWindow.contentView.bounds configuration:config];
    web.navigationDelegate = self;
    web.UIDelegate = self;
    mainWindow.contentView = web;
    [mainWindow makeFirstResponder:web];
    [web loadRequest:[NSURLRequest requestWithURL:home]];
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)view {
    [view loadRequest:[NSURLRequest requestWithURL:home]];
}
- (void)webView:(WKWebView *)view
    decidePolicyForNavigationAction:(WKNavigationAction *)action
                    decisionHandler:(void (^)(WKNavigationActionPolicy))done {
    NSURL *url = action.request.URL;
    BOOL local = [url.scheme isEqualToString:home.scheme] && [url.host isEqualToString:home.host] &&
                 [url.port isEqual:home.port];
    if (local) {
        done(action.shouldPerformDownload ? WKNavigationActionPolicyDownload
                                          : WKNavigationActionPolicyAllow);
    } else if ([url.absoluteString isEqualToString:@"about:blank"] && !action.targetFrame.isMainFrame) {
        done(WKNavigationActionPolicyAllow);
    } else {
        if (action.navigationType == WKNavigationTypeLinkActivated &&
            ([url.scheme isEqualToString:@"https"] || [url.scheme isEqualToString:@"http"]))
            [[NSWorkspace sharedWorkspace] openURL:url];
        done(WKNavigationActionPolicyCancel);
    }
}
- (void)webView:(WKWebView *)view
    decidePolicyForNavigationResponse:(WKNavigationResponse *)resp
                      decisionHandler:(void (^)(WKNavigationResponsePolicy))done {
    NSHTTPURLResponse *r = (NSHTTPURLResponse *)resp.response;
    BOOL download =
        [r isKindOfClass:NSHTTPURLResponse.class] &&
        [[[r valueForHTTPHeaderField:@"Content-Disposition"] lowercaseString] hasPrefix:@"attachment"];
    done(download ? WKNavigationResponsePolicyDownload : WKNavigationResponsePolicyAllow);
}
- (void)webView:(WKWebView *)view
     navigationAction:(WKNavigationAction *)action
    didBecomeDownload:(WKDownload *)download {
    download.delegate = self;
}
- (void)webView:(WKWebView *)view
    navigationResponse:(WKNavigationResponse *)response
     didBecomeDownload:(WKDownload *)download {
    download.delegate = self;
}
- (void)download:(WKDownload *)download
    decideDestinationUsingResponse:(NSURLResponse *)response
                 suggestedFilename:(NSString *)filename
                 completionHandler:(void (^)(NSURL *))done {
    NSSavePanel *panel = [NSSavePanel savePanel];
    panel.nameFieldStringValue = filename.lastPathComponent;
    panel.canCreateDirectories = YES;
    [panel beginSheetModalForWindow:mainWindow
                  completionHandler:^(NSModalResponse result) {
                    done(result == NSModalResponseOK ? panel.URL : nil);
                  }];
}
- (void)download:(WKDownload *)download didFailWithError:(NSError *)error resumeData:(NSData *)data {
    if (error.code != NSURLErrorCancelled)
        [mainWindow presentError:error];
}
- (void)webView:(WKWebView *)view
    runOpenPanelWithParameters:(WKOpenPanelParameters *)params
              initiatedByFrame:(WKFrameInfo *)frame
             completionHandler:(void (^)(NSArray<NSURL *> *))done {
    NSOpenPanel *p = [NSOpenPanel openPanel];
    p.canChooseDirectories = NO;
    p.canChooseFiles = YES;
    p.allowsMultipleSelection = params.allowsMultipleSelection;
    [p beginSheetModalForWindow:mainWindow
              completionHandler:^(NSModalResponse result) {
                done(result == NSModalResponseOK ? p.URLs : nil);
              }];
}
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    tray = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength] retain];
    tray.button.image = [NSImage imageWithSystemSymbolName:@"paperplane.fill"
                                  accessibilityDescription:@"轻渡"];
    tray.button.imagePosition = NSImageLeading;
    NSMenu *menu = [[NSMenu alloc] init];
    [menu addItemWithTitle:@"打开轻渡" action:@selector(openWindow:) keyEquivalent:@""].target = self;
    [menu addItemWithTitle:@"发送文件…" action:@selector(sendFiles:) keyEquivalent:@""].target = self;
    [menu addItemWithTitle:@"发送当前剪贴板" action:@selector(sendClip:) keyEquivalent:@""].target =
        self;
    [menu addItemWithTitle:@"截取屏幕区域…" action:@selector(captureRegion:) keyEquivalent:@""].target =
        self;
    EventTypeSpec type = {kEventClassKeyboard, kEventHotKeyPressed};
    EventHotKeyID key = {'QdSc', 1};
    BOOL registered = InstallApplicationEventHandler(&shotPressed, 1, &type, NULL, NULL) == noErr &&
                      RegisterEventHotKey(kVK_ANSI_A, controlKey | optionKey, key,
                                          GetApplicationEventTarget(), 0, &shotKey) == noErr;
    qdHotkeyStatus(registered);
    stop = [menu addItemWithTitle:@"立即停止共享与控制" action:@selector(stopNow:) keyEquivalent:@""];
    stop.target = self;
    stop.hidden = YES;
    [menu addItem:NSMenuItem.separatorItem];
    [menu addItemWithTitle:@"退出轻渡" action:@selector(terminate:) keyEquivalent:@"q"];
    tray.menu = menu;
    [self createMainWindow];
    openHome();
}
- (void)captureRegion:(id)sender {
    qdHotkey();
}
- (void)sendFiles:(id)sender {
    [NSApp activate];
    NSOpenPanel *p = [NSOpenPanel openPanel];
    p.canChooseDirectories = NO;
    p.canChooseFiles = YES;
    p.allowsMultipleSelection = YES;
    p.prompt = @"发送到传输台";
    if ([p runModal] == NSModalResponseOK)
        sendFiles(p.URLs);
}
- (void)sendClip:(id)sender {
    NSPasteboard *pb = NSPasteboard.generalPasteboard;
    NSArray *files = [pb readObjectsForClasses:@[ NSURL.class ]
                                       options:@{NSPasteboardURLReadingFileURLsOnlyKey : @YES}];
    if (files.count) {
        sendFiles(files);
        return;
    }
    NSString *s = [pb stringForType:NSPasteboardTypeString];
    if (s.length) {
        report(quickText(s.UTF8String));
        return;
    }
    NSImage *im = [[[NSImage alloc] initWithPasteboard:pb] autorelease];
    if (!im) {
        report(NO);
        return;
    }
    NSData *data = [[NSBitmapImageRep imageRepWithData:im.TIFFRepresentation]
        representationUsingType:NSBitmapImageFileTypePNG
                     properties:@{}];
    report(data.length > 0 && data.length < INT_MAX && quickImage(data.bytes, (int)data.length));
}
- (void)openWindow:(id)sender {
    openHome();
}
- (void)stopNow:(id)sender {
    stopSharing();
}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)flag {
    openHome();
    return YES;
}
- (void)applicationWillTerminate:(NSNotification *)note {
    if (shotKey)
        UnregisterEventHotKey(shotKey);
    stopSharing();
}
@end
void runApp(const char *url) {
    @autoreleasepool {
        home = [[NSURL URLWithString:@(url)] retain];
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        QingduDelegate *delegate = [QingduDelegate new];
        NSApp.delegate = delegate;
        [NSApp run];
        [delegate release];
    }
}
void showError(const char *s) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSAlert *a = [NSAlert new];
        a.messageText = @"轻渡";
        a.informativeText = @(s);
        [a runModal];
        [a release];
    }
}
void status(int mode) {
    dispatch_async(dispatch_get_main_queue(), ^{
      if (wakeToken) {
          [NSProcessInfo.processInfo endActivity:wakeToken];
          [wakeToken release];
          wakeToken = nil;
      }
      if (mode)
          wakeToken =
              [[NSProcessInfo.processInfo beginActivityWithOptions:NSActivityIdleSystemSleepDisabled
                                                            reason:@"轻渡限时屏幕共享"] retain];
      stop.hidden = mode == 0;
      tray.button.title = mode == 2 ? @" 🔴 可控制" : mode == 1 ? @" 🔴 共享中" : @"";
    });
}
char *pick(void) {
    __block char *dir = NULL;
    dispatch_sync(dispatch_get_main_queue(), ^{
      [NSApp activate];
      NSOpenPanel *p = [NSOpenPanel openPanel];
      p.canChooseDirectories = YES;
      p.canChooseFiles = NO;
      p.allowsMultipleSelection = NO;
      p.prompt = @"只读共享";
      p.message = @"配对的电脑将可以浏览和下载该目录及其子目录中的非隐藏文件。";
      if ([p runModal] == NSModalResponseOK)
          dir = strdup(p.URL.fileSystemRepresentation);
    });
    return dir;
}
static SCContentFilter *authorizedFilter;
static CGDirectDisplayID selectedDisplay;

// The system picker issues a filter for the user's selection. Neither the
// video encoder nor still capture may substitute a different display.
@interface QDSelection : NSObject <SCContentSharingPickerObserver> {
  @public
    dispatch_semaphore_t done;
    int result;
    BOOL observing;
}
@end
@implementation QDSelection
- (instancetype)init {
    if ((self = [super init])) {
        done = dispatch_semaphore_create(0);
        result = -1;
    }
    return self;
}
- (void)dealloc {
    dispatch_release(done);
    [super dealloc];
}
- (void)finish:(int)code filter:(SCContentFilter *)filter {
    // Main queue only, including timeout and late system callbacks.
    if (result != -1)
        return;
    SCContentSharingPicker *picker = SCContentSharingPicker.sharedPicker;
    if (observing)
        [picker removeObserver:self];
    if (!code) {
        CGDirectDisplayID display = CGMainDisplayID();
        uint32_t count = 0;
        CGGetActiveDisplayList(0, NULL, &count);
        if (@available(macOS 15.2, *)) {
            if (filter.includedDisplays.count == 1)
                display = filter.includedDisplays.firstObject.displayID;
            else if (count != 1)
                code = 1;
        } else if (count != 1)
            code = 5;
        if (!code && (filter.contentRect.size.width < 1 || filter.contentRect.size.height < 1 ||
                      !CGDisplayIsActive(display)))
            code = 1;
        if (!code) {
            @synchronized([QDSelection class]) {
                authorizedFilter = [filter retain];
                selectedDisplay = display;
            }
        }
    }
    if (code)
        picker.active = NO;
    result = code;
    dispatch_semaphore_signal(done);
}
- (void)contentSharingPicker:(SCContentSharingPicker *)picker didCancelForStream:(SCStream *)stream {
    dispatch_async(dispatch_get_main_queue(), ^{
      [self finish:3 filter:nil];
    });
}
- (void)contentSharingPicker:(SCContentSharingPicker *)picker
         didUpdateWithFilter:(SCContentFilter *)filter
                   forStream:(SCStream *)stream {
    if (!stream)
        dispatch_async(dispatch_get_main_queue(), ^{
          [self finish:0 filter:filter];
        });
}
- (void)contentSharingPickerStartDidFailWithError:(NSError *)error {
    dispatch_async(dispatch_get_main_queue(), ^{
      [self finish:1 filter:nil];
    });
}
@end

void clearCapture(void) {
    @synchronized([QDSelection class]) {
        [authorizedFilter release];
        authorizedFilter = nil;
        selectedDisplay = 0;
    }
    dispatch_async(dispatch_get_main_queue(), ^{
      SCContentSharingPicker.sharedPicker.active = NO;
    });
}
SCContentFilter *copyAuthorizedFilter(CGDirectDisplayID *display) {
    @synchronized([QDSelection class]) {
        *display = selectedDisplay;
        return [authorizedFilter retain];
    }
}
int permission(int control) {
    @autoreleasepool {
        QDSelection *request = [QDSelection new];
        dispatch_sync(dispatch_get_main_queue(), ^{
          [NSApp activate];
          NSAlert *a = [[[NSAlert alloc] init] autorelease];
          a.messageText =
              control ? @"允许已配对的 Windows 查看并控制 Mac？" : @"允许已配对的 Windows 查看 Mac？";
          a.informativeText =
              control
                  ? @"接下来请选择共享屏幕。对方可用键鼠操作整台 Mac。点击菜单栏纸飞机可停止共享。"
                  : @"接下来请选择共享屏幕。对方可看到屏幕上的所有信息。点击菜单栏纸飞机可停止共享。";
          [a addButtonWithTitle:@"选择屏幕"];
          [a addButtonWithTitle:@"取消"];
          if ([a runModal] != NSAlertFirstButtonReturn) {
              [request finish:3 filter:nil];
              return;
          }
          if (control && !AXIsProcessTrustedWithOptions((CFDictionaryRef)
                                                            @{(id)kAXTrustedCheckOptionPrompt : @YES})) {
              [request finish:2 filter:nil];
              return;
          }
          SCContentSharingPicker *picker = SCContentSharingPicker.sharedPicker;
          SCContentSharingPickerConfiguration *config =
              [[[SCContentSharingPickerConfiguration alloc] init] autorelease];
          config.allowedPickerModes = SCContentSharingPickerModeSingleDisplay;
          config.allowsChangingSelectedContent = NO;
          picker.defaultConfiguration = config;
          [picker addObserver:request];
          request->observing = YES;
          picker.active = YES;
          [picker presentPickerUsingContentStyle:SCShareableContentStyleDisplay];
        });
        if (dispatch_semaphore_wait(request->done, dispatch_time(DISPATCH_TIME_NOW, 75 * NSEC_PER_SEC)))
            dispatch_sync(dispatch_get_main_queue(), ^{
              [request finish:4 filter:nil];
            });
        int result = request->result;
        [request release];
        return result;
    }
}
extern BOOL qdCaptureRevoked(NSError *);
void *grab(int high, int *len) {
    @autoreleasepool {
        CGDirectDisplayID d;
        SCContentFilter *filter = [copyAuthorizedFilter(&d) autorelease];
        if (!filter || !CGDisplayIsActive(d)) {
            *len = -1;
            return NULL;
        }
        CGRect b = filter.contentRect;
        SCStreamConfiguration *config = [SCStreamConfiguration new];
        config.width = high == 2 ? round(filter.contentRect.size.width * filter.pointPixelScale)
                                 : (high ? 1920 : 1280);
        config.height = round(config.width * b.size.height / b.size.width);
        config.showsCursor = YES;
        // The system can complete a screenshot after a display is unplugged
        // or a request has timed out. The copied block retains this condition
        // and only hands ownership of a buffer to a still-waiting caller.
        NSCondition *done = [NSCondition new];
        __block BOOL finished = NO;
        __block void *bytes = NULL;
        __block int count = 0;
        [SCScreenshotManager
            captureImageWithFilter:filter
                     configuration:config
                 completionHandler:^(CGImageRef im, NSError *e) {
                   NSMutableData *data = nil;
                   if (im) {
                       data = [NSMutableData data];
                       CGImageDestinationRef dest = CGImageDestinationCreateWithData(
                           (CFMutableDataRef)data,
                           high == 2 ? CFSTR("public.png") : CFSTR("public.jpeg"), 1, NULL);
                       if (dest) {
                           CGImageDestinationAddImage(
                               dest, im, (CFDictionaryRef) @{
                                   (id)kCGImageDestinationLossyCompressionQuality : @(high ? .90 : .72)
                               });
                           if (!CGImageDestinationFinalize(dest))
                               data = nil;
                           CFRelease(dest);
                       }
                   }
                   [done lock];
                   if (!finished) {
                       if (qdCaptureRevoked(e))
                           count = -1;
                       else if (data.length && data.length <= INT_MAX) {
                           count = (int)data.length;
                           bytes = malloc(count);
                           if (bytes)
                               memcpy(bytes, data.bytes, count);
                       }
                       finished = YES;
                       [done signal];
                   }
                   [done unlock];
                 }];
        [done lock];
        NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:high == 2 ? 12 : 4];
        while (!finished && [done waitUntilDate:deadline]) {
        }
        finished = YES;
        [done unlock];
        [done release];
        [config release];
        *len = count;
        return bytes;
    }
}
static int held = -1;
static CGPoint last;
static void emit(CGEventRef ev, CGEventFlags flags) {
    if (ev) {
        CGEventSetFlags(ev, flags);
        CGEventPost(kCGHIDEventTap, ev);
        CFRelease(ev);
    }
}
void sendInput(const char *kind, int key, const char *text, double x, double y, int delta, int btn,
               int clicks, int mods) {
    @autoreleasepool {
        CGEventFlags flags = 0;
        if (mods & 1)
            flags |= kCGEventFlagMaskCommand;
        if (mods & 2)
            flags |= kCGEventFlagMaskShift;
        if (mods & 4)
            flags |= kCGEventFlagMaskAlternate;
        if (mods & 8)
            flags |= kCGEventFlagMaskControl;
        if (!strcmp(kind, "key") || !strcmp(kind, "text")) {
            NSString *s = @(text);
            UniChar chars[2048];
            [s getCharacters:chars range:NSMakeRange(0, s.length)];
            for (int i = 0; i < 2; i++) {
                CGEventRef e = CGEventCreateKeyboardEvent(NULL, key, i == 0);
                if (s.length && e)
                    CGEventKeyboardSetUnicodeString(e, s.length, chars);
                emit(e, flags);
            }
            return;
        }
        if (!strcmp(kind, "scroll")) {
            emit(CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitPixel, 1, -delta), flags);
            return;
        }
        CGRect b = CGDisplayBounds(selectedDisplay);
        CGPoint pt =
            CGPointMake(b.origin.x + (b.size.width - 1) * x, b.origin.y + (b.size.height - 1) * y);
        CGEventType t;
        if (!strcmp(kind, "release")) {
            if (held < 0)
                return;
            pt = last;
            btn = held;
            kind = "up";
        }
        if (!strcmp(kind, "down")) {
            held = btn;
            t = btn == 2 ? kCGEventRightMouseDown : kCGEventLeftMouseDown;
        } else if (!strcmp(kind, "up")) {
            held = -1;
            t = btn == 2 ? kCGEventRightMouseUp : kCGEventLeftMouseUp;
        } else if (!strcmp(kind, "move")) {
            btn = held;
            t = held == 2   ? kCGEventRightMouseDragged
                : held == 0 ? kCGEventLeftMouseDragged
                            : kCGEventMouseMoved;
        } else
            return;
        last = pt;
        CGEventRef ev =
            CGEventCreateMouseEvent(NULL, t, pt, btn == 2 ? kCGMouseButtonRight : kCGMouseButtonLeft);
        if (ev && clicks)
            CGEventSetIntegerValueField(ev, kCGMouseEventClickState, clicks);
        emit(ev, flags);
    }
}

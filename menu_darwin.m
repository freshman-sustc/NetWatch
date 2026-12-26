#import <Cocoa/Cocoa.h>

extern void nwMenuAction(int action);

// Wails owns the NSApplication delegate. Install a status item on its main
// run loop without replacing the delegate or starting a second event loop.
@interface NWStatusTarget : NSObject
- (void)perform:(NSMenuItem *)sender;
@end
@implementation NWStatusTarget
- (void)perform:(NSMenuItem *)sender { nwMenuAction((int)sender.tag); }
@end

static NSStatusItem *status;
static NWStatusTarget *target;

void nwInstallMenu(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        target = [NWStatusTarget new];
        status = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];
        status.button.image = [NSImage imageWithSystemSymbolName:@"waveform.path.ecg"
                                       accessibilityDescription:@"NetWatch"];
        if (status.button.image == nil) status.button.title = @"NW";
        status.button.toolTip = @"NetWatch · 网络质量记录仪";
        NSMenu *menu = [[NSMenu alloc] initWithTitle:@"NetWatch"];
        NSArray *titles = @[@"打开 NetWatch", @"暂停 / 继续监测", @"退出 NetWatch"];
        for (NSInteger i = 0; i < titles.count; ++i) {
            if (i == 2) [menu addItem:NSMenuItem.separatorItem];
            NSMenuItem *entry = [menu addItemWithTitle:titles[i] action:@selector(perform:) keyEquivalent:@""];
            entry.target = target;
            entry.tag = i + 1;
        }
        status.menu = menu;
        NSNotificationCenter *events = NSWorkspace.sharedWorkspace.notificationCenter;
        [events addObserverForName:NSWorkspaceWillSleepNotification object:nil queue:NSOperationQueue.mainQueue
                       usingBlock:^(NSNotification *note) { nwMenuAction(4); }];
        [events addObserverForName:NSWorkspaceDidWakeNotification object:nil queue:NSOperationQueue.mainQueue
                       usingBlock:^(NSNotification *note) { nwMenuAction(5); }];
        [NSNotificationCenter.defaultCenter addObserverForName:NSApplicationDidBecomeActiveNotification
            object:nil queue:NSOperationQueue.mainQueue usingBlock:^(NSNotification *note) { nwMenuAction(6); }];
        if (status != nil) nwMenuAction(0);
    });
}

void nwDisplayError(const char *msg) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSAlert *alert = [NSAlert new];
        alert.messageText = @"NetWatch 启动失败";
        alert.informativeText = [NSString stringWithUTF8String:msg];
        [alert runModal];
    }
}

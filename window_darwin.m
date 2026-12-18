//go:build darwin

// Native window for the macOS app: a WKWebView showing the local UI, with standard menus.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include <stdlib.h>

extern int goBusy(void);
extern void goWillTerminate(void);
extern void goShowLibrary(void);

@interface LibrarianApp : NSObject <NSApplicationDelegate, NSWindowDelegate, WKUIDelegate>
@property (strong) NSWindow *window;
@property (strong) WKWebView *web;
@property (copy) NSString *url;
@end

static LibrarianApp *librarian;

// Ask before quitting while an import is copying files.
static BOOL okToQuit(void) {
	if (!goBusy()) return YES;
	NSAlert *a = [NSAlert new];
	a.messageText = @"An import is still running";
	a.informativeText = @"Quitting now stops it. Files already copied stay in the library; you can import the rest again later.";
	[a addButtonWithTitle:@"Keep Running"];
	[a addButtonWithTitle:@"Quit Anyway"];
	return [a runModal] != NSAlertFirstButtonReturn;
}

@implementation LibrarianApp

- (void)applicationDidFinishLaunching:(NSNotification *)n {
	NSWindow *w = [[NSWindow alloc]
		initWithContentRect:NSMakeRect(0, 0, 1440, 900)
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
		          NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
		backing:NSBackingStoreBuffered
		defer:NO];
	w.title = @"Librarian";
	w.minSize = NSMakeSize(900, 560);
	w.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
	w.backgroundColor = [NSColor colorWithSRGBRed:0x17/255.0 green:0x18/255.0 blue:0x1b/255.0 alpha:1];
	w.tabbingMode = NSWindowTabbingModeDisallowed;
	w.releasedWhenClosed = NO;
	w.delegate = self;
	[w center];
	[w setFrameAutosaveName:@"LibrarianMainWindow"];

	WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
	if (@available(macOS 12.3, *)) {
		cfg.preferences.elementFullscreenEnabled = YES;
	}
	WKWebView *web = [[WKWebView alloc] initWithFrame:w.contentView.bounds configuration:cfg];
	web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	web.UIDelegate = self;
	[web setValue:@NO forKey:@"drawsBackground"]; // no white flash while loading
	w.contentView = web;
	[web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:self.url]]];

	self.window = w;
	self.web = web;
	[w makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app { return YES; }

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)app {
	return okToQuit() ? NSTerminateNow : NSTerminateCancel;
}

- (BOOL)windowShouldClose:(NSWindow *)w { return okToQuit(); }

- (void)applicationWillTerminate:(NSNotification *)n { goWillTerminate(); }

- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)visible {
	[self.window makeKeyAndOrderFront:nil];
	return NO;
}

- (void)showLibrary:(id)sender { goShowLibrary(); }
- (void)reloadPage:(id)sender { [self.web reload]; }

// JavaScript alert(), confirm() and prompt() as native sheets.
- (void)webView:(WKWebView *)wv runJavaScriptAlertPanelWithMessage:(NSString *)msg
	initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(void))done {
	NSAlert *a = [NSAlert new];
	a.messageText = msg;
	[a addButtonWithTitle:@"OK"];
	[a beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) { done(); }];
}

- (void)webView:(WKWebView *)wv runJavaScriptConfirmPanelWithMessage:(NSString *)msg
	initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(BOOL))done {
	NSAlert *a = [NSAlert new];
	a.messageText = msg;
	[a addButtonWithTitle:@"OK"];
	[a addButtonWithTitle:@"Cancel"];
	[a beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) {
		done(r == NSAlertFirstButtonReturn);
	}];
}

- (void)webView:(WKWebView *)wv runJavaScriptTextInputPanelWithPrompt:(NSString *)prompt
	defaultText:(NSString *)text initiatedByFrame:(WKFrameInfo *)frame
	completionHandler:(void (^)(NSString *))done {
	NSAlert *a = [NSAlert new];
	a.messageText = prompt;
	[a addButtonWithTitle:@"OK"];
	[a addButtonWithTitle:@"Cancel"];
	NSTextField *field = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 300, 24)];
	field.stringValue = text ?: @"";
	a.accessoryView = field;
	a.window.initialFirstResponder = field;
	[a beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) {
		done(r == NSAlertFirstButtonReturn ? field.stringValue : nil);
	}];
}
@end

static NSMenuItem *item(NSMenu *m, NSString *title, SEL action, NSString *key, NSEventModifierFlags mods, id target) {
	NSMenuItem *i = [m addItemWithTitle:title action:action keyEquivalent:key];
	if (mods) i.keyEquivalentModifierMask = mods;
	if (target) i.target = target;
	return i;
}

static NSMenu *submenu(NSMenu *bar, NSString *title) {
	NSMenuItem *top = [bar addItemWithTitle:title action:nil keyEquivalent:@""];
	NSMenu *m = [[NSMenu alloc] initWithTitle:title];
	top.submenu = m;
	return m;
}

static void buildMenus(LibrarianApp *d) {
	NSEventModifierFlags cmd = NSEventModifierFlagCommand;
	NSMenu *bar = [NSMenu new];

	NSMenu *app = submenu(bar, @"Librarian");
	item(app, @"About Librarian", @selector(orderFrontStandardAboutPanel:), @"", 0, nil);
	[app addItem:[NSMenuItem separatorItem]];
	item(app, @"Show Library in Finder", @selector(showLibrary:), @"l", cmd | NSEventModifierFlagShift, d);
	[app addItem:[NSMenuItem separatorItem]];
	item(app, @"Hide Librarian", @selector(hide:), @"h", 0, nil);
	item(app, @"Hide Others", @selector(hideOtherApplications:), @"h", cmd | NSEventModifierFlagOption, nil);
	item(app, @"Show All", @selector(unhideAllApplications:), @"", 0, nil);
	[app addItem:[NSMenuItem separatorItem]];
	item(app, @"Quit Librarian", @selector(terminate:), @"q", 0, nil);

	NSMenu *edit = submenu(bar, @"Edit");
	item(edit, @"Undo", @selector(undo:), @"z", 0, nil);
	item(edit, @"Redo", @selector(redo:), @"z", cmd | NSEventModifierFlagShift, nil);
	[edit addItem:[NSMenuItem separatorItem]];
	item(edit, @"Cut", @selector(cut:), @"x", 0, nil);
	item(edit, @"Copy", @selector(copy:), @"c", 0, nil);
	item(edit, @"Paste", @selector(paste:), @"v", 0, nil);
	item(edit, @"Select All", @selector(selectAll:), @"a", 0, nil);

	NSMenu *view = submenu(bar, @"View");
	item(view, @"Reload", @selector(reloadPage:), @"r", 0, d);
	item(view, @"Enter Full Screen", @selector(toggleFullScreen:), @"f", cmd | NSEventModifierFlagControl, nil);

	NSMenu *win = submenu(bar, @"Window");
	item(win, @"Minimize", @selector(performMiniaturize:), @"m", 0, nil);
	item(win, @"Zoom", @selector(performZoom:), @"", 0, nil);
	NSApp.windowsMenu = win;

	NSApp.mainMenu = bar;
}

void runApp(const char *url) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		librarian = [LibrarianApp new];
		librarian.url = [NSString stringWithUTF8String:url];
		NSApp.delegate = librarian;
		buildMenus(librarian);
		[NSApp run];
	}
}

void quitApp(void) {
	dispatch_async(dispatch_get_main_queue(), ^{ [NSApp terminate:nil]; });
}

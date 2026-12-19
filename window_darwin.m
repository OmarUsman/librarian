//go:build darwin

// Native window for the macOS app: a WKWebView showing the local UI under a
// hidden title bar, with standard menus and a small bridge (window.webkit.
// messageHandlers.native) for native context menus, the folder picker and
// dragging the window from the page's toolbar.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import "video_darwin.h"
#include <stdlib.h>
#include <string.h>

extern int goBusy(void);
extern void goWillTerminate(void);
extern void goShowLibrary(void);

@interface LibrarianApp : NSObject <NSApplicationDelegate, NSWindowDelegate, WKUIDelegate, WKScriptMessageHandlerWithReply>
@property (strong) NSWindow *window;
@property (strong) WKWebView *web;
@property (copy) NSString *url;
@property (copy) NSString *picked; // id chosen in a popup menu
@property BOOL welcome;            // small fixed window while no library is open
@property (strong) LibVideo *video; // native video under the page (video_darwin.m)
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

static NSString *hexColor(NSColor *c) {
	NSColor *s = [c colorUsingColorSpace:[NSColorSpace sRGBColorSpace]];
	if (!s) return @"#0a84ff";
	return [NSString stringWithFormat:@"#%02x%02x%02x",
		(int)lround(s.redComponent * 255), (int)lround(s.greenComponent * 255), (int)lround(s.blueComponent * 255)];
}

static NSString *accentScript(void) {
	return [NSString stringWithFormat:
		@"window.librarianNative=true;document.documentElement.style.setProperty('--accent','%@');",
		hexColor([NSColor controlAccentColor])];
}

@implementation LibrarianApp

- (void)applicationDidFinishLaunching:(NSNotification *)n {
	NSWindow *w = [[NSWindow alloc]
		initWithContentRect:NSMakeRect(0, 0, 1440, 900)
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable |
		          NSWindowStyleMaskResizable | NSWindowStyleMaskFullSizeContentView
		backing:NSBackingStoreBuffered
		defer:NO];
	w.title = @"Librarian";
	w.titleVisibility = NSWindowTitleHidden;
	w.titlebarAppearsTransparent = YES;
	// An empty unified toolbar makes the title bar 52pt tall, so the traffic
	// lights line up with the page's own toolbar.
	w.toolbar = [[NSToolbar alloc] initWithIdentifier:@"LibrarianToolbar"];
	if (@available(macOS 11.0, *)) {
		w.toolbarStyle = NSWindowToolbarStyleUnified;
		w.titlebarSeparatorStyle = NSTitlebarSeparatorStyleNone;
	}
	w.minSize = NSMakeSize(980, 600);
	w.collectionBehavior = NSWindowCollectionBehaviorFullScreenPrimary;
	w.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
	w.backgroundColor = [NSColor colorWithSRGBRed:0x1c/255.0 green:0x1c/255.0 blue:0x1e/255.0 alpha:1];
	w.tabbingMode = NSWindowTabbingModeDisallowed;
	w.releasedWhenClosed = NO;
	w.delegate = self;
	[w center];

	WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
	if (@available(macOS 12.3, *)) {
		cfg.preferences.elementFullscreenEnabled = YES;
	}
	WKUserContentController *ucc = cfg.userContentController;
	[ucc addUserScript:[[WKUserScript alloc] initWithSource:accentScript()
		injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES]];
	[ucc addScriptMessageHandlerWithReply:self contentWorld:[WKContentWorld pageWorld] name:@"native"];

	WKWebView *web = [[WKWebView alloc] initWithFrame:w.contentView.bounds configuration:cfg];
	web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	web.UIDelegate = self;
	[web setValue:@NO forKey:@"drawsBackground"]; // no white flash while loading
	// the page sits over a view that shows native video through it
	LibFlipView *root = [[LibFlipView alloc] initWithFrame:w.contentView.bounds];
	LibFlipView *host = [[LibFlipView alloc] initWithFrame:root.bounds];
	host.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	[root addSubview:host];
	web.frame = root.bounds;
	[root addSubview:web];
	w.contentView = root;
	self.video = [[LibVideo alloc] initWithHost:host web:web];
	[web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:self.url]]];

	self.window = w;
	self.web = web;
	BOOL startSmall = self.welcome;
	self.welcome = !startSmall; // force applyMode to act
	[self applyMode:startSmall animate:NO];
	[[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(colorsChanged:)
		name:NSSystemColorsDidChangeNotification object:nil];
	[w makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];
}

// The welcome screen is a small fixed window, like Obsidian's vault picker;
// a library gets the full, resizable window with its saved size.
- (void)applyMode:(BOOL)welcome animate:(BOOL)animate {
	if (welcome == self.welcome) return;
	self.welcome = welcome;
	NSWindow *w = self.window;
	if (welcome) {
		if (w.styleMask & NSWindowStyleMaskFullScreen) [w toggleFullScreen:nil];
		[w setFrameAutosaveName:@""];
		w.styleMask &= ~NSWindowStyleMaskResizable;
		[w standardWindowButton:NSWindowZoomButton].enabled = NO;
		w.minSize = NSMakeSize(720, 460);
		NSRect vis = (w.screen ?: [NSScreen mainScreen]).visibleFrame;
		NSRect f = NSMakeRect(NSMidX(vis) - 380, NSMidY(vis) - 240, 760, 480);
		[w setFrame:f display:YES animate:animate];
	} else {
		w.styleMask |= NSWindowStyleMaskResizable;
		[w standardWindowButton:NSWindowZoomButton].enabled = YES;
		w.minSize = NSMakeSize(980, 600);
		NSRect old = w.frame;
		if (![w setFrameUsingName:@"LibrarianMainWindow"]) {
			NSRect vis = (w.screen ?: [NSScreen mainScreen]).visibleFrame;
			CGFloat fw = MIN(1440, vis.size.width), fh = MIN(900, vis.size.height);
			[w setFrame:NSMakeRect(NSMidX(vis) - fw / 2, NSMidY(vis) - fh / 2, fw, fh) display:NO];
		}
		NSRect target = w.frame;
		if (animate) {
			[w setFrame:old display:NO];
			[w setFrame:target display:YES animate:YES];
		}
		[w setFrameAutosaveName:@"LibrarianMainWindow"];
	}
}

- (void)colorsChanged:(NSNotification *)n {
	[self.web evaluateJavaScript:accentScript() completionHandler:nil];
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

// ---- menu bar actions ----

- (void)showLibrary:(id)sender { goShowLibrary(); }
- (void)reloadPage:(id)sender { [self.video stop]; [self.web reload]; }

// Menu items tagged with a command name run librarian.command(name) in the page.
- (void)pageCommand:(NSMenuItem *)sender {
	NSString *js = [NSString stringWithFormat:@"window.librarian&&librarian.command('%@')", sender.representedObject];
	[self.web evaluateJavaScript:js completionHandler:nil];
}

// ---- bridge from the page ----

- (void)userContentController:(WKUserContentController *)ucc didReceiveScriptMessage:(WKScriptMessage *)msg
	replyHandler:(void (^)(id, NSString *))reply {
	NSDictionary *m = [msg.body isKindOfClass:[NSDictionary class]] ? msg.body : @{};
	NSString *cmd = m[@"cmd"];
	if ([cmd hasPrefix:@"video"]) {
		reply([self.video handle:m], nil);
	} else if ([cmd isEqual:@"fullscreen"]) {
		[self.window toggleFullScreen:nil];
		reply(nil, nil);
	} else if ([cmd isEqual:@"drag"]) {
		NSEvent *e = [NSApp currentEvent];
		if (e.type == NSEventTypeLeftMouseDown) [self.window performWindowDragWithEvent:e];
		reply(nil, nil);
	} else if ([cmd isEqual:@"zoom"]) {
		NSString *action = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleActionOnDoubleClick"];
		if ([action isEqual:@"Minimize"]) [self.window performMiniaturize:nil];
		else if (![action isEqual:@"None"]) [self.window performZoom:nil];
		reply(nil, nil);
	} else if ([cmd isEqual:@"menu"]) {
		NSMenu *menu = [self buildMenu:m[@"items"]];
		self.picked = nil;
		[menu popUpMenuPositioningItem:nil atLocation:[NSEvent mouseLocation] inView:nil];
		reply(self.picked, nil);
	} else if ([cmd isEqual:@"windowMode"]) {
		[self applyMode:[m[@"mode"] isEqual:@"welcome"] animate:YES];
		reply(nil, nil);
	} else if ([cmd isEqual:@"copy"]) {
		NSString *text = [m[@"text"] isKindOfClass:[NSString class]] ? m[@"text"] : @"";
		[[NSPasteboard generalPasteboard] clearContents];
		[[NSPasteboard generalPasteboard] setString:text forType:NSPasteboardTypeString];
		reply(nil, nil);
	} else if ([cmd isEqual:@"pickFolder"]) {
		NSOpenPanel *p = [NSOpenPanel openPanel];
		p.canChooseDirectories = YES;
		p.canChooseFiles = NO;
		p.allowsMultipleSelection = NO;
		p.prompt = @"Choose";
		p.message = @"Choose the folder to import from";
		NSString *start = m[@"start"];
		if ([start isKindOfClass:[NSString class]] && start.length) p.directoryURL = [NSURL fileURLWithPath:start];
		[p beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) {
			reply(r == NSModalResponseOK ? p.URL.path : nil, nil);
		}];
	} else if ([cmd isEqual:@"pickFiles"]) {
		NSOpenPanel *p = [NSOpenPanel openPanel];
		p.canChooseDirectories = NO;
		p.canChooseFiles = YES;
		p.allowsMultipleSelection = YES;
		p.prompt = @"Import";
		NSString *msg = m[@"message"];
		if ([msg isKindOfClass:[NSString class]]) p.message = msg;
		NSArray *ext = m[@"extensions"];
		if ([ext isKindOfClass:[NSArray class]] && ext.count) {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
			p.allowedFileTypes = ext;
#pragma clang diagnostic pop
		}
		[p beginSheetModalForWindow:self.window completionHandler:^(NSModalResponse r) {
			if (r != NSModalResponseOK) { reply(nil, nil); return; }
			NSMutableArray *paths = [NSMutableArray array];
			for (NSURL *u in p.URLs) [paths addObject:u.path];
			reply(paths, nil);
		}];
	} else {
		reply(nil, @"unknown command");
	}
}

// items: [{id,label,key,checked,disabled,items:[…]} | {sep:true}]
- (NSMenu *)buildMenu:(NSArray *)items {
	NSMenu *menu = [NSMenu new];
	menu.autoenablesItems = NO;
	if (![items isKindOfClass:[NSArray class]]) return menu;
	for (NSDictionary *it in items) {
		if (![it isKindOfClass:[NSDictionary class]]) continue;
		if ([it[@"sep"] boolValue]) { [menu addItem:[NSMenuItem separatorItem]]; continue; }
		NSString *label = [it[@"label"] isKindOfClass:[NSString class]] ? it[@"label"] : @"";
		NSMenuItem *mi = [[NSMenuItem alloc] initWithTitle:label action:@selector(pickItem:) keyEquivalent:@""];
		mi.target = self;
		mi.representedObject = it[@"id"];
		NSString *key = it[@"key"];
		if ([key isKindOfClass:[NSString class]] && key.length) {
			mi.keyEquivalent = [key lowercaseString];
			NSEventModifierFlags mods = 0;
			NSString *m = it[@"mods"];
			if ([m isKindOfClass:[NSString class]]) {
				if ([m containsString:@"cmd"]) mods |= NSEventModifierFlagCommand;
				if ([m containsString:@"shift"]) mods |= NSEventModifierFlagShift;
				if ([m containsString:@"alt"]) mods |= NSEventModifierFlagOption;
			}
			mi.keyEquivalentModifierMask = mods;
		}
		if ([it[@"checked"] boolValue]) mi.state = NSControlStateValueOn;
		if ([it[@"disabled"] boolValue]) mi.enabled = NO;
		if ([it[@"items"] isKindOfClass:[NSArray class]]) {
			mi.action = nil;
			mi.submenu = [self buildMenu:it[@"items"]];
		}
		[menu addItem:mi];
	}
	return menu;
}

- (void)pickItem:(NSMenuItem *)sender {
	self.picked = [sender.representedObject isKindOfClass:[NSString class]] ? sender.representedObject : nil;
}

// ---- JavaScript alert(), confirm() and prompt() as native sheets ----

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

static void command(NSMenu *m, NSString *title, NSString *name, NSString *key, NSEventModifierFlags mods, LibrarianApp *d) {
	NSMenuItem *i = item(m, title, @selector(pageCommand:), key, mods, d);
	i.representedObject = name;
}

static NSMenu *submenu(NSMenu *bar, NSString *title) {
	NSMenuItem *top = [bar addItemWithTitle:title action:nil keyEquivalent:@""];
	NSMenu *m = [[NSMenu alloc] initWithTitle:title];
	top.submenu = m;
	return m;
}

static void buildMenus(LibrarianApp *d) {
	NSEventModifierFlags cmd = NSEventModifierFlagCommand;
	NSEventModifierFlags shift = NSEventModifierFlagShift;
	NSMenu *bar = [NSMenu new];

	NSMenu *app = submenu(bar, @"Librarian");
	item(app, @"About Librarian", @selector(orderFrontStandardAboutPanel:), @"", 0, nil);
	[app addItem:[NSMenuItem separatorItem]];
	item(app, @"Hide Librarian", @selector(hide:), @"h", 0, nil);
	item(app, @"Hide Others", @selector(hideOtherApplications:), @"h", cmd | NSEventModifierFlagOption, nil);
	item(app, @"Show All", @selector(unhideAllApplications:), @"", 0, nil);
	[app addItem:[NSMenuItem separatorItem]];
	item(app, @"Quit Librarian", @selector(terminate:), @"q", 0, nil);

	NSMenu *file = submenu(bar, @"File");
	command(file, @"Open Library…", @"libraries", @"o", 0, d);
	[file addItem:[NSMenuItem separatorItem]];
	command(file, @"Import…", @"import", @"i", cmd | shift, d);
	command(file, @"Look for New Files", @"rescan", @"", 0, d);
	[file addItem:[NSMenuItem separatorItem]];
	item(file, @"Show Library in Finder", @selector(showLibrary:), @"l", cmd | shift, d);
	[file addItem:[NSMenuItem separatorItem]];
	item(file, @"Close Window", @selector(performClose:), @"w", 0, nil);

	NSMenu *edit = submenu(bar, @"Edit");
	item(edit, @"Undo", @selector(undo:), @"z", 0, nil);
	item(edit, @"Redo", @selector(redo:), @"z", cmd | shift, nil);
	[edit addItem:[NSMenuItem separatorItem]];
	item(edit, @"Cut", @selector(cut:), @"x", 0, nil);
	item(edit, @"Copy", @selector(copy:), @"c", 0, nil);
	item(edit, @"Paste", @selector(paste:), @"v", 0, nil);
	item(edit, @"Select All", @selector(selectAll:), @"a", 0, nil);
	[edit addItem:[NSMenuItem separatorItem]];
	command(edit, @"Find", @"find", @"f", 0, d);

	NSMenu *view = submenu(bar, @"View");
	command(view, @"Show or Hide Sidebar", @"sidebar", @"s", cmd | NSEventModifierFlagControl, d);
	command(view, @"Show or Hide Info", @"inspector", @"i", 0, d);
	[view addItem:[NSMenuItem separatorItem]];
	command(view, @"Zoom In", @"zoomIn", @"=", 0, d);
	command(view, @"Zoom Out", @"zoomOut", @"-", 0, d);
	[view addItem:[NSMenuItem separatorItem]];
	item(view, @"Reload", @selector(reloadPage:), @"r", 0, d);
	item(view, @"Enter Full Screen", @selector(toggleFullScreen:), @"f", cmd | NSEventModifierFlagControl, nil);

	NSMenu *win = submenu(bar, @"Window");
	item(win, @"Minimize", @selector(performMiniaturize:), @"m", 0, nil);
	item(win, @"Zoom", @selector(performZoom:), @"", 0, nil);
	NSApp.windowsMenu = win;

	NSApp.mainMenu = bar;
}

void runApp(const char *url, int welcome) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		librarian = [LibrarianApp new];
		librarian.url = [NSString stringWithUTF8String:url];
		librarian.welcome = welcome != 0;
		NSApp.delegate = librarian;
		buildMenus(librarian);
		[NSApp run];
	}
}

// trashFile moves a file to the Trash; returns NULL or an error message to free().
char *trashFile(const char *path) {
	@autoreleasepool {
		NSError *err = nil;
		NSURL *u = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		if ([[NSFileManager defaultManager] trashItemAtURL:u resultingItemURL:nil error:&err]) return NULL;
		return strdup((err.localizedDescription ?: @"couldn't move to Trash").UTF8String);
	}
}

void quitApp(void) {
	dispatch_async(dispatch_get_main_queue(), ^{ [NSApp terminate:nil]; });
}

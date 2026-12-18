//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>

extern void goReopen(void);

@interface LibrarianReopen : NSObject
@end
@implementation LibrarianReopen
- (void)handle:(NSAppleEventDescriptor *)event reply:(NSAppleEventDescriptor *)reply {
	goReopen();
}
@end

static LibrarianReopen *reopenHandler;

// Double-clicking Librarian.app while it is already running sends a "reopen"
// Apple event to the running copy; open the browser when it arrives.
static void installReopenHandler(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		reopenHandler = [LibrarianReopen new];
		[[NSAppleEventManager sharedAppleEventManager]
			setEventHandler:reopenHandler
			andSelector:@selector(handle:reply:)
			forEventClass:kCoreEventClass
			andEventID:kAEReopenApplication];
	});
}
*/
import "C"

import (
	_ "embed"
	"log"
	"os"
	"os/exec"

	"fyne.io/systray"
)

//go:embed assets/tray.png
var trayIcon []byte

var reopen = make(chan struct{}, 1)

//export goReopen
func goReopen() {
	select {
	case reopen <- struct{}{}:
	default:
	}
}

// runTray shows the menu bar icon and blocks until the user quits.
func runTray(app *App, url string, sig <-chan os.Signal) {
	onReady := func() {
		systray.SetTemplateIcon(trayIcon, trayIcon)
		systray.SetTooltip("Librarian")
		open := systray.AddMenuItem("Open Librarian", "Open the library in your browser")
		finder := systray.AddMenuItem("Show Library in Finder", app.Library)
		systray.AddSeparator()
		quit := systray.AddMenuItem("Quit Librarian", "Stop Librarian")
		C.installReopenHandler()
		go func() {
			for {
				select {
				case <-open.ClickedCh:
					openURL(url)
				case <-reopen:
					log.Println("reopened from Finder")
					openURL(url)
				case <-finder.ClickedCh:
					_ = exec.Command("open", app.Library).Start()
				case <-quit.ClickedCh:
					systray.Quit()
					return
				case <-sig:
					systray.Quit()
					return
				}
			}
		}()
	}
	systray.Run(onReady, func() {})
}

// alert shows a native dialog; used when there is no terminal to print to.
func alert(title, msg string) {
	script := `on run argv
display alert (item 1 of argv) message (item 2 of argv) as critical buttons {"OK"} default button "OK"
end run`
	_ = exec.Command("osascript", "-e", script, title, msg).Run()
}

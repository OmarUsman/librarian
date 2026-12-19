// Native video playback for the Mac app (video_darwin.m).
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

// A view with its origin at the top left, like the page.
@interface LibFlipView : NSView
@end

@interface LibVideo : NSObject
@property (weak) NSView *host;    // under the web view; holds the picture
@property (weak) WKWebView *web;  // gets the player's state
- (instancetype)initWithHost:(NSView *)host web:(WKWebView *)web;
// videoOpen {path, token, volume, muted, rate, autoplay, bg}, videoRect {x, y, w, h, turn},
// videoCtl {op: play|pause|seek|rate|volume|muted, v}, videoClose
- (id)handle:(NSDictionary *)m;
- (void)stop;
@end

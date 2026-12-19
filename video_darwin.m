//go:build darwin

// Video in the Mac app plays in AVPlayer, as in QuickTime, rather than in the
// web view's <video>, which stutters on 4K 60 fps HEVC. The picture is a layer
// in a view under the (see-through) web view; the page keeps drawing its own
// controls on top and tells us where the picture goes. We send the page the
// player's state about 30 times a second.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <AVFoundation/AVFoundation.h>
#import <QuartzCore/QuartzCore.h>
#import "video_darwin.h"

@implementation LibFlipView
- (BOOL)isFlipped { return YES; }
@end

static double num(id v, double def) { return [v isKindOfClass:[NSNumber class]] ? [v doubleValue] : def; }

static CGColorRef hexCG(NSString *hex) {
	unsigned int rgb = 0x0b0b0c;
	if ([hex isKindOfClass:[NSString class]] && [hex hasPrefix:@"#"] && hex.length == 7)
		[[NSScanner scannerWithString:[hex substringFromIndex:1]] scanHexInt:&rgb];
	return [NSColor colorWithSRGBRed:((rgb >> 16) & 255) / 255.0 green:((rgb >> 8) & 255) / 255.0 blue:(rgb & 255) / 255.0 alpha:1].CGColor;
}

@implementation LibVideo {
	AVPlayer *_player;
	AVPlayerLayer *_layer;
	NSTimer *_timer;
	id _endObs;
	double _token;
	float _rate;
	BOOL _ended;
	NSString *_last;
}

- (instancetype)initWithHost:(NSView *)host web:(WKWebView *)web {
	if ((self = [super init])) {
		_host = host;
		_web = web;
		host.wantsLayer = YES;
		host.hidden = YES;
	}
	return self;
}

- (id)handle:(NSDictionary *)m {
	NSString *cmd = m[@"cmd"];
	if ([cmd isEqual:@"videoOpen"]) return @([self open:m]);
	if ([cmd isEqual:@"videoRect"]) { [self place:m]; return nil; }
	if ([cmd isEqual:@"videoCtl"]) { [self control:m[@"op"] value:m[@"v"]]; return nil; }
	if ([cmd isEqual:@"videoClose"]) { [self stop]; return nil; }
	if ([cmd isEqual:@"videoStats"]) { // frames the player had to skip so far, for checking smoothness
		NSInteger dropped = 0;
		for (AVPlayerItemAccessLogEvent *e in _player.currentItem.accessLog.events) dropped += MAX(0, e.numberOfDroppedVideoFrames);
		return @{ @"dropped": @(dropped), @"events": @(_player.currentItem.accessLog.events.count) };
	}
	return nil;
}

- (BOOL)open:(NSDictionary *)m {
	[self stop];
	NSString *path = m[@"path"];
	if (![path isKindOfClass:[NSString class]] || ![[NSFileManager defaultManager] fileExistsAtPath:path]) return NO;
	_token = num(m[@"token"], 0);
	_rate = (float)num(m[@"rate"], 1);
	_ended = NO;
	_last = nil;
	AVPlayerItem *item = [AVPlayerItem playerItemWithURL:[NSURL fileURLWithPath:path]];
	_player = [AVPlayer playerWithPlayerItem:item];
	_player.actionAtItemEnd = AVPlayerActionAtItemEndPause;
	_player.volume = (float)num(m[@"volume"], 1);
	_player.muted = [m[@"muted"] boolValue];
	_layer = [AVPlayerLayer playerLayerWithPlayer:_player];
	_layer.videoGravity = AVLayerVideoGravityResizeAspect;
	_layer.cornerRadius = 10;
	_layer.masksToBounds = YES;
	_layer.frame = CGRectZero;
	[CATransaction begin];
	[CATransaction setDisableActions:YES];
	self.host.layer.backgroundColor = hexCG(m[@"bg"]);
	[self.host.layer addSublayer:_layer];
	[CATransaction commit];
	self.host.hidden = NO;
	__weak LibVideo *weak = self;
	_endObs = [[NSNotificationCenter defaultCenter] addObserverForName:AVPlayerItemDidPlayToEndTimeNotification
		object:item queue:[NSOperationQueue mainQueue] usingBlock:^(NSNotification *n) { [weak markEnded]; }];
	_timer = [NSTimer scheduledTimerWithTimeInterval:1.0 / 30 repeats:YES block:^(NSTimer *t) { [weak post]; }];
	[[NSRunLoop mainRunLoop] addTimer:_timer forMode:NSRunLoopCommonModes];
	if ([m[@"autoplay"] boolValue]) [self control:@"play" value:nil];
	return YES;
}

- (void)markEnded { _ended = YES; [self post]; }

// x, y, w, h: where the picture shows, in page points; turn: degrees clockwise.
- (void)place:(NSDictionary *)m {
	if (!_layer) return;
	double x = num(m[@"x"], 0), y = num(m[@"y"], 0), w = num(m[@"w"], 0), h = num(m[@"h"], 0);
	int turn = ((int)num(m[@"turn"], 0) % 360 + 360) % 360;
	BOOL side = turn % 180 != 0;
	[CATransaction begin];
	[CATransaction setDisableActions:YES];
	_layer.affineTransform = CGAffineTransformIdentity;
	_layer.bounds = CGRectMake(0, 0, side ? h : w, side ? w : h);
	_layer.position = CGPointMake(x + w / 2, y + h / 2);
	_layer.affineTransform = CGAffineTransformMakeRotation(turn * M_PI / 180);
	[CATransaction commit];
}

- (void)control:(NSString *)op value:(id)v {
	if (!_player) return;
	if ([op isEqual:@"play"]) {
		if (_ended) { [_player seekToTime:kCMTimeZero]; _ended = NO; }
		[_player play];
		if (_rate != 1) _player.rate = _rate;
	} else if ([op isEqual:@"pause"]) {
		[_player pause];
	} else if ([op isEqual:@"seek"]) {
		_ended = NO;
		[_player seekToTime:CMTimeMakeWithSeconds(num(v, 0), 600) toleranceBefore:kCMTimeZero toleranceAfter:kCMTimeZero];
	} else if ([op isEqual:@"rate"]) {
		_rate = (float)num(v, 1);
		if (_player.rate != 0) _player.rate = _rate;
	} else if ([op isEqual:@"volume"]) {
		_player.volume = (float)num(v, 1);
	} else if ([op isEqual:@"muted"]) {
		_player.muted = [v boolValue];
	}
	[self post];
}

- (void)post {
	if (!_player) return;
	AVPlayerItem *item = _player.currentItem;
	double t = CMTimeGetSeconds(_player.currentTime), dur = CMTimeGetSeconds(item.duration), buf = 0;
	for (NSValue *r in item.loadedTimeRanges) buf = MAX(buf, CMTimeGetSeconds(CMTimeRangeGetEnd(r.CMTimeRangeValue)));
	NSDictionary *s = @{
		@"t": @(isfinite(t) ? t : 0),
		@"dur": @(isfinite(dur) ? dur : 0),
		@"buf": @(isfinite(buf) ? buf : 0),
		@"rate": @(_player.rate),
		@"waiting": @(_player.timeControlStatus == AVPlayerTimeControlStatusWaitingToPlayAtSpecifiedRate),
		@"ready": @(item.status == AVPlayerItemStatusReadyToPlay),
		@"shown": @(_layer.readyForDisplay),
		@"ended": @(_ended),
		@"w": @(item.presentationSize.width),
		@"h": @(item.presentationSize.height),
		@"error": item.error ? item.error.localizedDescription : @"",
	};
	NSData *d = [NSJSONSerialization dataWithJSONObject:s options:0 error:nil];
	NSString *json = [[NSString alloc] initWithData:d encoding:NSUTF8StringEncoding];
	if ([json isEqual:_last]) return;
	_last = json;
	[self.web evaluateJavaScript:[NSString stringWithFormat:@"window.__nv&&__nv(%@,%.17g)", json, _token] completionHandler:nil];
}

- (void)stop {
	[_timer invalidate];
	_timer = nil;
	if (_endObs) [[NSNotificationCenter defaultCenter] removeObserver:_endObs];
	_endObs = nil;
	[_player pause];
	[CATransaction begin];
	[CATransaction setDisableActions:YES];
	[_layer removeFromSuperlayer];
	[CATransaction commit];
	_layer = nil;
	_player = nil;
	self.host.hidden = YES;
}

@end

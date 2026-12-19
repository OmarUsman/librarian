// Phones and cameras plugged in over USB, through ImageCaptureCore (the same
// framework as Image Capture). Everything runs on the main thread; Go reads a
// JSON snapshot of the state, so it never touches these objects itself.
#import <Foundation/Foundation.h>
#import <ImageCaptureCore/ImageCaptureCore.h>
#include <stdlib.h>
#include <string.h>

@interface LibPhone : NSObject <ICDeviceBrowserDelegate, ICCameraDeviceDelegate>
- (void)deleteKeys:(NSArray<NSString *> *)keys;
@end

static LibPhone *phone;
static NSString *snapshot = @"{\"state\":\"none\"}";
static long long snapshotVersion = 1;

static NSString *keyOf(ICCameraItem *it) {
	return [NSString stringWithFormat:@"%@/%@", it.parentFolder.name ?: @"", it.name ?: @""];
}

@implementation LibPhone {
	ICDeviceBrowser *_browser;
	NSMutableArray<ICCameraDevice *> *_devices;
	ICCameraDevice *_cam;
	NSString *_state; // none, opening, locked, listing, ready, error
	NSString *_error;
	BOOL _deleting, _publishQueued;
	NSInteger _deleteTotal, _deleted, _failed;
	NSMutableArray<NSArray<ICCameraItem *> *> *_queue;
}

- (instancetype)init {
	if (!(self = [super init])) return nil;
	_devices = [NSMutableArray new];
	_state = @"none";
	_browser = [ICDeviceBrowser new];
	_browser.delegate = self;
	_browser.browsedDeviceTypeMask = (ICDeviceTypeMask)(ICDeviceTypeMaskCamera | ICDeviceLocationTypeMaskLocal);
	[_browser start];
	[self publish];
	return self;
}

- (void)use:(ICCameraDevice *)cam {
	_cam = cam;
	_error = nil;
	if (!cam) { _state = @"none"; [self publish]; return; }
	cam.delegate = self;
	_state = @"opening";
	[cam requestOpenSession];
	[self publish];
}

// ---- browser ----
- (void)deviceBrowser:(ICDeviceBrowser *)browser didAddDevice:(ICDevice *)device moreComing:(BOOL)moreComing {
	if (![device isKindOfClass:[ICCameraDevice class]]) return;
	[_devices addObject:(ICCameraDevice *)device];
	if (!_cam) [self use:(ICCameraDevice *)device];
}
- (void)deviceBrowser:(ICDeviceBrowser *)browser didRemoveDevice:(ICDevice *)device moreGoing:(BOOL)moreGoing {
	[_devices removeObject:(ICCameraDevice *)device];
	if (device == _cam) {
		_deleting = NO;
		[_queue removeAllObjects];
		[self use:_devices.firstObject];
	}
}

// ---- device ----
- (void)didRemoveDevice:(ICDevice *)device {}
- (void)device:(ICDevice *)device didOpenSessionWithError:(NSError *)error {
	if (device != _cam) return;
	if (error) { _state = @"error"; _error = error.localizedDescription; }
	else if (_cam.isAccessRestrictedAppleDevice) _state = @"locked";
	else _state = @"listing";
	[self publish];
}
- (void)device:(ICDevice *)device didCloseSessionWithError:(NSError *)error {}
- (void)deviceDidBecomeReadyWithCompleteContentCatalog:(ICCameraDevice *)device {
	if (device != _cam) return;
	_state = @"ready";
	[self publish];
}
- (void)cameraDeviceDidRemoveAccessRestriction:(ICDevice *)device {
	if (device == _cam && ![_state isEqualToString:@"ready"]) { _state = @"listing"; [self publish]; }
}
- (void)cameraDeviceDidEnableAccessRestriction:(ICDevice *)device {
	if (device == _cam && ![_state isEqualToString:@"ready"]) { _state = @"locked"; [self publish]; }
}
- (void)cameraDevice:(ICCameraDevice *)camera didAddItems:(NSArray<ICCameraItem *> *)items { [self publishSoon]; }
- (void)cameraDevice:(ICCameraDevice *)camera didRemoveItems:(NSArray<ICCameraItem *> *)items { [self publishSoon]; }
- (void)cameraDevice:(ICCameraDevice *)camera didRenameItems:(NSArray<ICCameraItem *> *)items { [self publishSoon]; }
- (void)cameraDevice:(ICCameraDevice *)camera didReceiveThumbnail:(CGImageRef)thumbnail forItem:(ICCameraItem *)item error:(NSError *)error {}
- (void)cameraDevice:(ICCameraDevice *)camera didReceiveMetadata:(NSDictionary *)metadata forItem:(ICCameraItem *)item error:(NSError *)error {}
- (void)cameraDeviceDidChangeCapability:(ICCameraDevice *)camera { [self publishSoon]; }
- (void)cameraDevice:(ICCameraDevice *)camera didReceivePTPEvent:(NSData *)eventData {}

// ---- deleting, in batches so progress shows ----
- (void)deleteKeys:(NSArray<NSString *> *)keys {
	if (!_cam || _deleting || ![_state isEqualToString:@"ready"]) return;
	NSMutableDictionary<NSString *, ICCameraItem *> *byKey = [NSMutableDictionary new];
	for (ICCameraItem *it in _cam.mediaFiles) byKey[keyOf(it)] = it;
	NSMutableArray<ICCameraItem *> *items = [NSMutableArray new];
	_failed = 0;
	for (NSString *k in keys) {
		ICCameraItem *it = byKey[k];
		if (it) [items addObject:it]; else _failed++;
	}
	_queue = [NSMutableArray new];
	for (NSUInteger i = 0; i < items.count; i += 50)
		[_queue addObject:[items subarrayWithRange:NSMakeRange(i, MIN(50, items.count - i))]];
	_deleteTotal = keys.count;
	_deleted = 0;
	_deleting = YES;
	[self publish];
	[self nextBatch];
}
- (void)nextBatch {
	if (!_queue.count || !_cam) { _deleting = NO; [self publish]; return; }
	NSArray<ICCameraItem *> *batch = _queue.firstObject;
	[_queue removeObjectAtIndex:0];
	ICCameraDevice *cam = _cam;
	NSProgress *p = [cam requestDeleteFiles:batch
		deleteFailed:^(NSDictionary<ICDeleteError, ICCameraItem *> *failed) {}
		completion:^(NSDictionary<ICDeleteResult, NSArray<ICCameraItem *> *> *result, NSError *error) {
			dispatch_async(dispatch_get_main_queue(), ^{
				NSUInteger ok = [result[ICDeleteSuccessful] count];
				self->_deleted += ok;
				self->_failed += batch.count - ok;
				if (error && !ok) self->_error = error.localizedDescription;
				[self publish];
				[self nextBatch];
			});
		}];
	if (!p) { _failed += batch.count; [self nextBatch]; }
}

// ---- snapshot for Go ----
- (void)publishSoon {
	if (_publishQueued) return;
	_publishQueued = YES;
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.4 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
		self->_publishQueued = NO;
		[self publish];
	});
}
- (void)publish {
	NSMutableDictionary *d = [NSMutableDictionary new];
	d[@"state"] = _state;
	if (_cam) {
		d[@"name"] = _cam.name ?: @"Phone";
		BOOL apple = [_cam.productKind isEqualToString:@"iPhone"] || [_cam.productKind isEqualToString:@"iPad"];
		d[@"apple"] = apple ? @YES : @NO; // @YES/@NO, so JSON gets true/false, not 1/0
		d[@"canDelete"] = [_cam.capabilities containsObject:ICCameraDeviceCanDeleteOneFile] ? @YES : @NO;
	}
	if (_error) d[@"error"] = _error;
	d[@"deleting"] = _deleting ? @YES : @NO;
	d[@"deleteTotal"] = @(_deleteTotal);
	d[@"deleted"] = @(_deleted);
	d[@"failed"] = @(_failed);
	if ([_state isEqualToString:@"ready"]) {
		NSMutableArray *files = [NSMutableArray new];
		for (ICCameraItem *it in _cam.mediaFiles) {
			if (![it isKindOfClass:[ICCameraFile class]]) continue;
			ICCameraFile *f = (ICCameraFile *)it;
			NSMutableArray *side = [NSMutableArray new];
			for (ICCameraItem *s in f.sidecarFiles) {
				if ([s isKindOfClass:[ICCameraFile class]]) [side addObject:@{@"name": s.name ?: @"", @"size": @(((ICCameraFile *)s).fileSize)}];
			}
			NSDate *when = f.exifCreationDate ?: f.creationDate ?: f.fileCreationDate;
			[files addObject:@{@"key": keyOf(f), @"name": f.name ?: @"", @"size": @(f.fileSize),
			                   @"created": @(when ? (long long)when.timeIntervalSince1970 : 0), @"sidecars": side}];
		}
		d[@"files"] = files;
	}
	NSData *json = [NSJSONSerialization dataWithJSONObject:d options:0 error:nil];
	NSString *s = json ? [[NSString alloc] initWithData:json encoding:NSUTF8StringEncoding] : @"{\"state\":\"error\"}";
	@synchronized([LibPhone class]) {
		snapshot = s;
		snapshotVersion++;
	}
}
@end

void libPhoneStart(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (!phone) phone = [LibPhone new];
	});
}

long long libPhoneVersion(void) {
	@synchronized([LibPhone class]) { return snapshotVersion; }
}

char *libPhoneSnapshot(void) {
	@synchronized([LibPhone class]) { return strdup(snapshot.UTF8String); }
}

void libPhoneDelete(const char *keysJSON) {
	NSData *data = [NSData dataWithBytes:keysJSON length:strlen(keysJSON)];
	NSArray *keys = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
	if (![keys isKindOfClass:[NSArray class]]) return;
	dispatch_async(dispatch_get_main_queue(), ^{ [phone deleteKeys:keys]; });
}

// Without a window the main thread runs this loop, so the phone's callbacks
// (delivered on the main queue) still arrive.
static volatile int mainLoopStop;
void libRunMainLoop(void) {
	CFRunLoopTimerRef keep = CFRunLoopTimerCreateWithHandler(NULL, CFAbsoluteTimeGetCurrent() + 1e9, 1e9, 0, 0, ^(CFRunLoopTimerRef t) {});
	CFRunLoopAddTimer(CFRunLoopGetMain(), keep, kCFRunLoopCommonModes);
	while (!mainLoopStop) CFRunLoopRunInMode(kCFRunLoopDefaultMode, 1.0, false);
}
void libStopMainLoop(void) {
	mainLoopStop = 1;
	CFRunLoopStop(CFRunLoopGetMain());
}

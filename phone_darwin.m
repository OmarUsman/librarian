// Phones and cameras plugged in over USB, through ImageCaptureCore (the same
// framework as Image Capture). Every device has its own session, file list and
// delete queue, so several can work at once. Everything runs on the main
// thread; Go reads a JSON snapshot of the state and never touches these objects.
#import <Foundation/Foundation.h>
#import <ImageCaptureCore/ImageCaptureCore.h>
#include <stdlib.h>
#include <string.h>

@class LibDevices;
static LibDevices *devices;
static NSString *snapshot = @"{\"devices\":[]}";
static long long snapshotVersion = 1;

static NSString *keyOf(ICCameraItem *it) {
	return [NSString stringWithFormat:@"%@/%@", it.parentFolder.name ?: @"", it.name ?: @""];
}

// ---- one device ----
@interface LibDevice : NSObject
@property(nonatomic, strong) ICCameraDevice *cam;
@property(nonatomic, copy) NSString *ident, *state, *error; // state: opening, locked, listing, ready, error
@property(nonatomic) BOOL deleting;
@property(nonatomic) NSInteger deleteTotal, deleted, failed;
@property(nonatomic, strong) NSMutableArray<NSArray<ICCameraItem *> *> *queue;
@end
@implementation LibDevice
- (NSDictionary *)json {
	NSMutableDictionary *d = [NSMutableDictionary new];
	NSString *kind = self.cam.productKind ?: @"";
	d[@"id"] = self.ident;
	d[@"name"] = self.cam.name ?: @"Device";
	d[@"kind"] = kind;
	d[@"apple"] = ([kind isEqualToString:@"iPhone"] || [kind isEqualToString:@"iPad"]) ? @YES : @NO;
	d[@"state"] = self.state ?: @"opening";
	d[@"canDelete"] = [self.cam.capabilities containsObject:ICCameraDeviceCanDeleteOneFile] ? @YES : @NO;
	if (self.error) d[@"error"] = self.error;
	d[@"deleting"] = self.deleting ? @YES : @NO;
	d[@"deleteTotal"] = @(self.deleteTotal);
	d[@"deleted"] = @(self.deleted);
	d[@"failed"] = @(self.failed);
	if ([self.state isEqualToString:@"ready"]) {
		NSMutableArray *files = [NSMutableArray new];
		for (ICCameraItem *it in self.cam.mediaFiles) {
			if (![it isKindOfClass:[ICCameraFile class]]) continue;
			ICCameraFile *f = (ICCameraFile *)it;
			NSMutableArray *side = [NSMutableArray new];
			for (ICCameraItem *s in f.sidecarFiles)
				if ([s isKindOfClass:[ICCameraFile class]]) [side addObject:@{@"name": s.name ?: @"", @"size": @(((ICCameraFile *)s).fileSize)}];
			NSDate *when = f.exifCreationDate ?: f.creationDate ?: f.fileCreationDate;
			[files addObject:@{@"key": keyOf(f), @"name": f.name ?: @"", @"size": @(f.fileSize),
			                   @"created": @(when ? (long long)when.timeIntervalSince1970 : 0), @"sidecars": side}];
		}
		d[@"files"] = files;
	}
	return d;
}
@end

// ---- all devices ----
@interface LibDevices : NSObject <ICDeviceBrowserDelegate, ICCameraDeviceDelegate>
- (void)deleteKeys:(NSArray<NSString *> *)keys on:(NSString *)ident;
@end
@implementation LibDevices {
	ICDeviceBrowser *_browser;
	NSMutableArray<LibDevice *> *_list;
	BOOL _publishQueued;
}

- (instancetype)init {
	if (!(self = [super init])) return nil;
	_list = [NSMutableArray new];
	_browser = [ICDeviceBrowser new];
	_browser.delegate = self;
	_browser.browsedDeviceTypeMask = (ICDeviceTypeMask)(ICDeviceTypeMaskCamera | ICDeviceLocationTypeMaskLocal);
	[_browser start];
	[self publish];
	return self;
}

- (LibDevice *)find:(ICDevice *)cam {
	for (LibDevice *d in _list) if (d.cam == cam) return d;
	return nil;
}

// browser
- (void)deviceBrowser:(ICDeviceBrowser *)browser didAddDevice:(ICDevice *)device moreComing:(BOOL)moreComing {
	if (![device isKindOfClass:[ICCameraDevice class]] || [self find:device]) return;
	LibDevice *d = [LibDevice new];
	d.cam = (ICCameraDevice *)device;
	d.ident = device.UUIDString ?: [NSUUID UUID].UUIDString;
	d.state = @"opening";
	[_list addObject:d];
	d.cam.delegate = self;
	[d.cam requestOpenSession];
	[self publish];
}
- (void)deviceBrowser:(ICDeviceBrowser *)browser didRemoveDevice:(ICDevice *)device moreGoing:(BOOL)moreGoing {
	LibDevice *d = [self find:device];
	if (!d) return;
	[d.queue removeAllObjects];
	[_list removeObject:d];
	[self publish];
}

// device
- (void)didRemoveDevice:(ICDevice *)device {}
- (void)device:(ICDevice *)device didOpenSessionWithError:(NSError *)error {
	LibDevice *d = [self find:device];
	if (!d) return;
	if (error) { d.state = @"error"; d.error = error.localizedDescription; }
	else if (d.cam.isAccessRestrictedAppleDevice) d.state = @"locked";
	else d.state = @"listing";
	[self publish];
}
- (void)device:(ICDevice *)device didCloseSessionWithError:(NSError *)error {}
- (void)deviceDidBecomeReadyWithCompleteContentCatalog:(ICCameraDevice *)device {
	LibDevice *d = [self find:device];
	if (!d) return;
	d.state = @"ready";
	[self publish];
}
- (void)cameraDeviceDidRemoveAccessRestriction:(ICDevice *)device {
	LibDevice *d = [self find:device];
	if (d && ![d.state isEqualToString:@"ready"]) { d.state = @"listing"; [self publish]; }
}
- (void)cameraDeviceDidEnableAccessRestriction:(ICDevice *)device {
	LibDevice *d = [self find:device];
	if (d && ![d.state isEqualToString:@"ready"]) { d.state = @"locked"; [self publish]; }
}
- (void)cameraDevice:(ICCameraDevice *)camera didAddItems:(NSArray<ICCameraItem *> *)items { [self publishSoon]; }
- (void)cameraDevice:(ICCameraDevice *)camera didRemoveItems:(NSArray<ICCameraItem *> *)items { [self publishSoon]; }
- (void)cameraDevice:(ICCameraDevice *)camera didRenameItems:(NSArray<ICCameraItem *> *)items { [self publishSoon]; }
- (void)cameraDevice:(ICCameraDevice *)camera didReceiveThumbnail:(CGImageRef)thumbnail forItem:(ICCameraItem *)item error:(NSError *)error {}
- (void)cameraDevice:(ICCameraDevice *)camera didReceiveMetadata:(NSDictionary *)metadata forItem:(ICCameraItem *)item error:(NSError *)error {}
- (void)cameraDeviceDidChangeCapability:(ICCameraDevice *)camera { [self publishSoon]; }
- (void)cameraDevice:(ICCameraDevice *)camera didReceivePTPEvent:(NSData *)eventData {}

// deleting, in batches so progress shows; each device has its own queue
- (void)deleteKeys:(NSArray<NSString *> *)keys on:(NSString *)ident {
	LibDevice *d = nil;
	for (LibDevice *x in _list) if ([x.ident isEqualToString:ident]) d = x;
	if (!d || d.deleting || ![d.state isEqualToString:@"ready"]) return;
	NSMutableDictionary<NSString *, ICCameraItem *> *byKey = [NSMutableDictionary new];
	for (ICCameraItem *it in d.cam.mediaFiles) byKey[keyOf(it)] = it;
	NSMutableArray<ICCameraItem *> *items = [NSMutableArray new];
	d.failed = 0;
	for (NSString *k in keys) {
		ICCameraItem *it = byKey[k];
		if (it) [items addObject:it]; else d.failed++;
	}
	d.queue = [NSMutableArray new];
	for (NSUInteger i = 0; i < items.count; i += 50)
		[d.queue addObject:[items subarrayWithRange:NSMakeRange(i, MIN(50, items.count - i))]];
	d.deleteTotal = keys.count;
	d.deleted = 0;
	d.error = nil;
	d.deleting = YES;
	[self publish];
	[self nextBatch:d];
}
- (void)nextBatch:(LibDevice *)d {
	if (!d.queue.count || ![_list containsObject:d]) { d.deleting = NO; [self publish]; return; }
	NSArray<ICCameraItem *> *batch = d.queue.firstObject;
	[d.queue removeObjectAtIndex:0];
	NSProgress *p = [d.cam requestDeleteFiles:batch
		deleteFailed:^(NSDictionary<ICDeleteError, ICCameraItem *> *failed) {}
		completion:^(NSDictionary<ICDeleteResult, NSArray<ICCameraItem *> *> *result, NSError *error) {
			dispatch_async(dispatch_get_main_queue(), ^{
				NSUInteger ok = [result[ICDeleteSuccessful] count];
				d.deleted += ok;
				d.failed += batch.count - ok;
				if (error && !ok) d.error = error.localizedDescription;
				[self publish];
				[self nextBatch:d];
			});
		}];
	if (!p) { d.failed += batch.count; [self nextBatch:d]; }
}

// snapshot for Go
- (void)publishSoon {
	if (_publishQueued) return;
	_publishQueued = YES;
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.4 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
		self->_publishQueued = NO;
		[self publish];
	});
}
- (void)publish {
	NSMutableArray *all = [NSMutableArray new];
	for (LibDevice *d in _list) [all addObject:[d json]];
	NSData *json = [NSJSONSerialization dataWithJSONObject:@{@"devices": all} options:0 error:nil];
	NSString *s = json ? [[NSString alloc] initWithData:json encoding:NSUTF8StringEncoding] : @"{\"devices\":[]}";
	@synchronized([LibDevices class]) {
		snapshot = s;
		snapshotVersion++;
	}
}
@end

void libPhoneStart(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (!devices) devices = [LibDevices new];
	});
}

long long libPhoneVersion(void) {
	@synchronized([LibDevices class]) { return snapshotVersion; }
}

char *libPhoneSnapshot(void) {
	@synchronized([LibDevices class]) { return strdup(snapshot.UTF8String); }
}

void libPhoneDelete(const char *ident, const char *keysJSON) {
	NSString *dev = [NSString stringWithUTF8String:ident];
	NSData *data = [NSData dataWithBytes:keysJSON length:strlen(keysJSON)];
	NSArray *keys = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
	if (![keys isKindOfClass:[NSArray class]] || !dev) return;
	dispatch_async(dispatch_get_main_queue(), ^{ [devices deleteKeys:keys on:dev]; });
}

// Without a window the main thread runs this loop, so the devices' callbacks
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

// On-device photo checks with Apple's Vision framework (macOS): an overall
// aesthetic score, face capture quality, and whether people's eyes are closed.
// Nothing leaves the Mac.

#import <Foundation/Foundation.h>
#import <ImageIO/ImageIO.h>
#import <Vision/Vision.h>

typedef struct {
	int ok;
	double aesthetic;   // -1 (poor) .. 1 (great); 0 if unavailable
	int utility;        // 1: a screenshot, receipt or other non-memorable picture
	int faces;          // faces large enough to matter
	double faceQuality; // best face capture quality, 0..1
	int eyesClosed;     // faces with both eyes closed
	double minEye;      // smallest eye openness seen (height / width), -1 if none
} LibVision;

// openness of one eye: the outline's height over its width
static double eyeOpenness(VNFaceLandmarkRegion2D *eye) {
	if (!eye || eye.pointCount < 4) return -1;
	const CGPoint *p = eye.normalizedPoints;
	double minX = 1e9, maxX = -1e9, minY = 1e9, maxY = -1e9;
	for (NSUInteger i = 0; i < eye.pointCount; i++) {
		minX = MIN(minX, p[i].x); maxX = MAX(maxX, p[i].x);
		minY = MIN(minY, p[i].y); maxY = MAX(maxY, p[i].y);
	}
	double w = maxX - minX;
	return w > 0 ? (maxY - minY) / w : -1;
}

LibVision libVisionAnalyze(const char *path, double closedBelow) {
	LibVision r = {0};
	r.minEye = -1;
	@autoreleasepool {
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		CGImageSourceRef src = CGImageSourceCreateWithURL((__bridge CFURLRef)url, NULL);
		if (!src) return r;
		NSDictionary *opts = @{
			(id)kCGImageSourceCreateThumbnailFromImageAlways : @YES,
			(id)kCGImageSourceThumbnailMaxPixelSize : @1600,
			(id)kCGImageSourceCreateThumbnailWithTransform : @YES,
		};
		CGImageRef img = CGImageSourceCreateThumbnailAtIndex(src, 0, (__bridge CFDictionaryRef)opts);
		CFRelease(src);
		if (!img) return r;

		VNImageRequestHandler *h = [[VNImageRequestHandler alloc] initWithCGImage:img options:@{}];
		NSMutableArray *reqs = [NSMutableArray array];
		VNRequest *aes = nil;
		if (@available(macOS 15.0, *)) {
			aes = [VNCalculateImageAestheticsScoresRequest new];
			[reqs addObject:aes];
		}
		VNDetectFaceCaptureQualityRequest *fq = [VNDetectFaceCaptureQualityRequest new];
		VNDetectFaceLandmarksRequest *lm = [VNDetectFaceLandmarksRequest new];
		[reqs addObject:fq];
		[reqs addObject:lm];
		NSError *err = nil;
		BOOL done = [h performRequests:reqs error:&err];
		CGImageRelease(img);
		if (!done) return r;
		r.ok = 1;

		if (@available(macOS 15.0, *)) {
			VNImageAestheticsScoresObservation *o = (VNImageAestheticsScoresObservation *)aes.results.firstObject;
			if (o) {
				r.aesthetic = o.overallScore;
				r.utility = o.isUtility ? 1 : 0;
			}
		}
		for (VNFaceObservation *f in fq.results) {
			if (f.boundingBox.size.width < 0.06) continue; // faces far in the background don't count
			r.faces++;
			if (f.faceCaptureQuality) r.faceQuality = MAX(r.faceQuality, f.faceCaptureQuality.doubleValue);
		}
		for (VNFaceObservation *f in lm.results) {
			if (f.boundingBox.size.width < 0.10) continue; // eyes are only judged on faces big enough to see them
			double l = eyeOpenness(f.landmarks.leftEye), e = eyeOpenness(f.landmarks.rightEye);
			if (l < 0 || e < 0) continue;
			double m = MAX(l, e);
			if (r.minEye < 0 || m < r.minEye) r.minEye = m;
			if (m < closedBelow) r.eyesClosed++;
		}
	}
	return r;
}

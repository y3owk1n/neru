#import <CoreGraphics/CoreGraphics.h>

typedef struct {
	double x;
	double y;
	double width;
	double height;
	double score;
	char *label;  // text label if recognized, empty otherwise
	int isText;   // 1 if this region was detected as text
} VisionRegion;

typedef struct {
	VisionRegion *regions;
	int count;
} VisionResult;

typedef struct {
	int detectText;
	int detectRectangles;
	int requestTimeoutMS;
	int rectangleMaxCandidates;
	double rectangleMinSize;
	double rectangleMinAspect;
	double rectangleMaxAspect;
	int wordLevel;
} NeruVisionConfig;

// Captures the display holding detectionRect and runs Vision text and rectangle
// detection on it. Caller frees the result with NeruFreeVisionResult().
VisionResult *NeruDetectElements(CGRect detectionRect, NeruVisionConfig config);

// One word of a read line, boxed in global top-left points.
typedef struct {
	char *text;
	double x;
	double y;
	double width;
	double height;
	int line;             // line index
	int word;             // word index within the line
	uint32_t background;  // color behind the word, 0xRRGGBB
	double borderAbove;   // points up to the nearest border, 0 for none
	double borderBelow;   // points down to the nearest border, 0 for none
} NeruTextPiece;

typedef struct {
	NeruTextPiece *pieces;
	int count;
} NeruTextResult;

// Captures rect (global top-left points) at scale and reads its text, accurate
// or fast recognizer, language correction off. Waits up to timeoutMS for the
// capture and again for the read. Returns NULL on failure. Caller frees with
// NeruFreeTextResult.
NeruTextResult *NeruReadLines(CGRect rect, double scale, int accurate, int64_t timeoutMS);

// Reads image like NeruReadLines reads a capture. bounds is the global rect in
// points the image shows. Used by the accurate read helper process and tests.
// An accurate read uses language ("zh-Hans"), or the user's preferred CJK
// language when empty or NULL. Returns NULL once *cancel is nonzero, if cancel
// is set.
NeruTextResult *NeruReadImageLines(
    CGImageRef image, CGRect bounds, int accurate, const char *language, int64_t timeoutMS, const int *cancel);

// Draws a line each of Latin, Arabic, Devanagari and Chinese, black on white.
// An accurate read of it makes Vision compile every model a later read needs.
// Returns NULL on failure. Caller releases it.
CF_RETURNS_RETAINED CGImageRef NeruTextSampleImage(void);

// NeruCancelRead sets flag to stop the NeruReadImageLines it was passed to.
void NeruCancelRead(int *flag);

// Frees what NeruReadLines returned.
void NeruFreeTextResult(NeruTextResult *result);

// Returns 1 when two captures hold the same pixels. Used to wait for the screen
// to stop changing.
int NeruImagesEqual(CGImageRef first, CGImageRef second);

// Captures the main display. Caller must CFRelease.
CGImageRef NeruCaptureScreen(void);

// Captures the display holding rect (global top-left points) and writes its
// bounds to outBounds. Waits up to timeoutMS. Returns NULL on failure or
// timeout. Caller must CFRelease.
CGImageRef NeruCaptureDisplayContaining(CGRect rect, CGRect *outBounds, int64_t timeoutMS);

// Captures rect (global top-left points) clipped to its display, at its point
// size, and writes the captured part to outCaptured. Caches the shareable
// content list. Returns NULL before macOS 14, on failure or after timeoutMS.
// Callers fall back to NeruCaptureDisplayContaining. Caller must CFRelease.
CGImageRef NeruCaptureRect(CGRect rect, CGRect *outCaptured, int64_t timeoutMS);

// NeruCaptureRectAtScale is NeruCaptureRect at scale, for reading small text.
CGImageRef NeruCaptureRectAtScale(CGRect rect, double scale, CGRect *outCaptured, int64_t timeoutMS);

// NeruReadText reads image top to bottom, joining lines with a space. A
// one-line image is read at several heights and the majority read wins.
// Returns a malloc'd UTF-8 string the caller frees, or NULL for no text.
char *NeruReadText(CGImageRef image);

// Makes a 32-bit little-endian premultiplied BGRA context over data. The flags
// are built in C because SDKs disagree on the parameter type (uint32_t vs
// CGBitmapInfo) and cgo only takes one. Returns NULL on failure. Caller
// releases it.
CGContextRef NeruCreateBGRABitmapContext(void *data, size_t width, size_t height, size_t stride, CGColorSpaceRef space);

// Frees what NeruDetectElements returned.
void NeruFreeVisionResult(VisionResult *result);

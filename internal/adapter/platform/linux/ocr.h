#ifndef OCR_H
#define OCR_H

// Tesseract text recognition for the Linux side of ports.VisionPort. Only the
// text request is supported, so the rectangle options are macOS only
// (docs/adr/0013-parity-is-measured-in-words-not-subsystems.md).
//
// Privacy: recognized text is screen content and goes only into the result.
// neru_ocr_result_free wipes the strings, `tessedit_write_images` and
// `debug_file` are set so tesseract writes no image or log, and every
// recognition ends with TessBaseAPIClear.

#define NERU_OCR_OK 0
// The engine couldn't init for the tessdata directory and language, usually
// because the language data is missing or unreadable.
#define NERU_OCR_ERR_INIT 1
// Out of memory building the result.
#define NERU_OCR_ERR_ALLOC 2
// No pixels, or a degenerate image.
#define NERU_OCR_ERR_IMAGE 3
// Recognition failed.
#define NERU_OCR_ERR_RECOGNIZE 4
// The engine stayed busy with another recognition past this caller's wait.
#define NERU_OCR_ERR_BUSY 5
// Recognition ran past the deadline. Separate from ERR_RECOGNIZE since the fix
// is a bigger budget or smaller region.
#define NERU_OCR_ERR_TIMEOUT 6
// Canceled through the config's cancel flag. Returns no lines, even if some
// were read.
#define NERU_OCR_ERR_CANCELED 7
// libtesseract isn't installed, or lacks a function Neru calls.
#define NERU_OCR_ERR_LIBRARY 8

typedef struct {
	// NUL terminated UTF-8, owned by the result.
	char *text;
	// Bounding box in the captured image's pixels. (0, 0) is the top left of
	// the buffer passed in.
	int x;
	int y;
	int width;
	int height;
	// 0..1. Tesseract's 0..100 is normalized so hints.vision.minimum_confidence
	// uses the macOS scale.
	float confidence;
} NeruOCRWord;

typedef struct {
	NeruOCRWord *words;
	int count;
	// Recognition time in ms, set on failure too, to tell a timeout from an
	// early bail. Loggable.
	int elapsedMS;
} NeruOCRResult;

// Engines kept cached at once.
#define NERU_OCR_ENGINES 2

typedef struct {
	// Directory holding <language>.traineddata. Never NULL. Resolved in Go so a
	// missing file is named.
	const char *datapath;
	const char *language;
	// Per word boxes (1) or per line boxes (0). `neru hints --split-word` asks
	// for words.
	int wordLevel;
	// Bounds one recognition. <= 0 means no deadline.
	int timeoutMS;
	// Cached engine slot, below NERU_OCR_ENGINES. One language per slot, each
	// with its own lock.
	int engine;
	// When not NULL, stops recognition once it reads nonzero. neru_ocr_cancel
	// sets it from another thread.
	int *cancel;
} NeruOCRConfig;

// Loads libtesseract, or tries again after a failed load. NERU_OCR_OK or
// NERU_OCR_ERR_LIBRARY. The calls below load it too.
int neru_ocr_load(void);

// Sets a cancel flag a recognition is watching.
void neru_ocr_cancel(int *flag);

// One character of a line read, with its ink box. line and word count from 0
// in reading order, so a word's characters share a word number in their line.
typedef struct {
	// The character as NUL terminated UTF-8, owned by the result.
	char *text;
	// Ink bounding box in the captured image's pixels.
	int x;
	int y;
	int width;
	int height;
	int line;
	int word;
} NeruOCRSymbol;

typedef struct {
	NeruOCRSymbol *symbols;
	int count;
	// Recognition time in ms, as in NeruOCRResult.
	int elapsedMS;
} NeruOCRLines;

// Reports whether the engine can init for this datapath and language, warming
// it. NERU_OCR_OK or NERU_OCR_ERR_INIT.
int neru_ocr_probe(const NeruOCRConfig *config);

// Reads RGBA8888 pixels into out as words. stride is bytes per row. No text is
// NERU_OCR_OK with a zero count.
int neru_ocr_recognize(
    const unsigned char *pixels, int width, int height, int stride, const NeruOCRConfig *config, NeruOCRResult *out);

// Wipes and releases a result. Safe on a zeroed struct.
void neru_ocr_result_free(NeruOCRResult *result);

// Like neru_ocr_recognize but fills out with every character and its line and
// word, for callers laying text out as on screen. Ignores config->wordLevel.
int neru_ocr_recognize_lines(
    const unsigned char *pixels, int width, int height, int stride, const NeruOCRConfig *config, NeruOCRLines *out);

// Wipes and releases what neru_ocr_recognize_lines filled. Safe on a zeroed
// struct.
void neru_ocr_lines_free(NeruOCRLines *lines);

#endif /* OCR_H */

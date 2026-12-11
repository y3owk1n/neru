#include "ocr.h"

#include "screencapture.h"

#include <dlfcn.h>
#include <errno.h>
#include <pthread.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <tesseract/capi.h>
#include <time.h>

// Tesseract is loaded at first use rather than linked, so a system without it
// still starts and only text recognition reports it missing.
#define NERU_TESS_FUNCS(X)                                                                                             \
	X(TessBaseAPIClear)                                                                                                \
	X(TessBaseAPICreate)                                                                                               \
	X(TessBaseAPIDelete)                                                                                               \
	X(TessBaseAPIEnd)                                                                                                  \
	X(TessBaseAPIGetIterator)                                                                                          \
	X(TessBaseAPIInit2)                                                                                                \
	X(TessBaseAPIRecognize)                                                                                            \
	X(TessBaseAPISetImage)                                                                                             \
	X(TessBaseAPISetPageSegMode)                                                                                       \
	X(TessBaseAPISetSourceResolution)                                                                                  \
	X(TessBaseAPISetVariable)                                                                                          \
	X(TessDeleteText)                                                                                                  \
	X(TessMonitorCreate)                                                                                               \
	X(TessMonitorDelete)                                                                                               \
	X(TessMonitorSetCancelFunc)                                                                                        \
	X(TessMonitorSetCancelThis)                                                                                        \
	X(TessMonitorSetDeadlineMSecs)                                                                                     \
	X(TessPageIteratorBoundingBox)                                                                                     \
	X(TessPageIteratorIsAtBeginningOf)                                                                                 \
	X(TessResultIteratorConfidence)                                                                                    \
	X(TessResultIteratorDelete)                                                                                        \
	X(TessResultIteratorGetPageIteratorConst)                                                                          \
	X(TessResultIteratorGetUTF8Text)                                                                                   \
	X(TessResultIteratorNext)

static struct {
#define NERU_TESS_FIELD(name) __typeof__(&name) name;
	NERU_TESS_FUNCS(NERU_TESS_FIELD)
#undef NERU_TESS_FIELD
} neru_tess;

// A failed load is tried again on the next call, so installing tesseract
// needs no restart.
static pthread_mutex_t neru_tess_mutex = PTHREAD_MUTEX_INITIALIZER;
static int neru_tess_status = NERU_OCR_ERR_LIBRARY;

// Fedora names the library after its full version (libtesseract.so.5.5).
static void *neru_tess_open(void) {
	void *handle = dlopen("libtesseract.so.5", RTLD_NOW | RTLD_LOCAL);
	char name[32];

	for (int minor = 20; handle == NULL && minor >= 0; minor--) {
		snprintf(name, sizeof(name), "libtesseract.so.5.%d", minor);
		handle = dlopen(name, RTLD_NOW | RTLD_LOCAL);
	}

	return handle;
}

static void neru_tess_load_locked(void) {
	void *handle = neru_tess_open();
	if (handle == NULL) {
		return;
	}

#define NERU_TESS_LOOKUP(name)                                                                                         \
	neru_tess.name = (__typeof__(&name))dlsym(handle, #name);                                                          \
	if (neru_tess.name == NULL) {                                                                                      \
		dlclose(handle);                                                                                               \
		memset(&neru_tess, 0, sizeof(neru_tess));                                                                      \
		return;                                                                                                        \
	}
	NERU_TESS_FUNCS(NERU_TESS_LOOKUP)
#undef NERU_TESS_LOOKUP

	neru_tess_status = NERU_OCR_OK;
}

int neru_ocr_load(void) {
	pthread_mutex_lock(&neru_tess_mutex);
	if (neru_tess_status != NERU_OCR_OK) {
		neru_tess_load_locked();
	}
	int status = neru_tess_status;
	pthread_mutex_unlock(&neru_tess_mutex);

	return status;
}

// Cached for the daemon's lifetime, since TessBaseAPIInit2 takes hundreds of
// ms. Frames never are. TessBaseAPI isn't thread safe, so recognition holds the
// engine's mutex. The wait for it is bounded (neru_ocr_lock), since one bad
// frame can overrun tesseract's deadline and block activations in cgo.
typedef struct {
	pthread_mutex_t mutex;
	TessBaseAPI *api;
	char *datapath;
	char *language;
} NeruOCREngine;

// One engine and lock per slot (NeruOCRConfig.engine), so a slow read in one
// language doesn't hold up another.
static NeruOCREngine neru_ocr_engines[NERU_OCR_ENGINES] = {
    {.mutex = PTHREAD_MUTEX_INITIALIZER},
    {.mutex = PTHREAD_MUTEX_INITIALIZER},
};

// The slot config names, or the first.
static NeruOCREngine *neru_ocr_engine_for(const NeruOCRConfig *config) {
	int slot = config != NULL && config->engine > 0 && config->engine < NERU_OCR_ENGINES ? config->engine : 0;

	return &neru_ocr_engines[slot];
}

// Engine wait for a caller with no budget. Enough to queue behind a normal
// recognition (tens of ms), short enough to report a wedged one.
#define NERU_OCR_DEFAULT_WAIT_MS 3000

// Monotonic, so a clock change mid recognition can't fake a timeout.
static int64_t neru_ocr_now_ms(void) {
	struct timespec now;
	if (clock_gettime(CLOCK_MONOTONIC, &now) != 0) {
		return 0;
	}

	return (int64_t)now.tv_sec * 1000 + now.tv_nsec / 1000000;
}

// Takes engine's lock, waiting at most wait_ms. NERU_OCR_OK when held,
// NERU_OCR_ERR_BUSY otherwise.
static int neru_ocr_lock(NeruOCREngine *engine, int wait_ms) {
	if (wait_ms <= 0) {
		wait_ms = NERU_OCR_DEFAULT_WAIT_MS;
	}

	struct timespec deadline;
	if (clock_gettime(CLOCK_REALTIME, &deadline) != 0) {
		// No clock for a deadline. Blocking beats refusing every recognition.
		return pthread_mutex_lock(&engine->mutex) == 0 ? NERU_OCR_OK : NERU_OCR_ERR_BUSY;
	}

	deadline.tv_sec += wait_ms / 1000;
	deadline.tv_nsec += (long)(wait_ms % 1000) * 1000000L;

	if (deadline.tv_nsec >= 1000000000L) {
		deadline.tv_sec += 1;
		deadline.tv_nsec -= 1000000000L;
	}

	return pthread_mutex_timedlock(&engine->mutex, &deadline) == 0 ? NERU_OCR_OK : NERU_OCR_ERR_BUSY;
}

// Screens are close to 96 dpi. Saying so improves segmentation and silences
// tesseract's "Invalid resolution 0 dpi" warning.
#define NERU_OCR_SOURCE_DPI 96

// RGBA8888, as NeruCapture and Go's image.RGBA use.
#define NERU_OCR_BYTES_PER_PIXEL 4

// Initial word capacity, doubled when exceeded.
#define NERU_OCR_INITIAL_CAPACITY 64

static int neru_ocr_string_equal(const char *a, const char *b) {
	if (a == NULL || b == NULL) {
		return a == b;
	}

	return strcmp(a, b) == 0;
}

static void neru_ocr_release_locked(NeruOCREngine *engine) {
	if (engine->api != NULL) {
		neru_tess.TessBaseAPIEnd(engine->api);
		neru_tess.TessBaseAPIDelete(engine->api);
		engine->api = NULL;
	}

	free(engine->datapath);
	engine->datapath = NULL;
	free(engine->language);
	engine->language = NULL;
}

// Returns engine's tesseract for this datapath and language, creating it on
// first use and rebuilding it when either changes. NULL when tesseract won't
// init, meaning unreadable or unusable language data.
static TessBaseAPI *neru_ocr_acquire_locked(NeruOCREngine *engine, const NeruOCRConfig *config) {
	if (config == NULL || config->datapath == NULL || config->language == NULL) {
		return NULL;
	}

	if (engine->api != NULL && neru_ocr_string_equal(engine->datapath, config->datapath) &&
	    neru_ocr_string_equal(engine->language, config->language)) {
		return engine->api;
	}

	neru_ocr_release_locked(engine);

	TessBaseAPI *api = neru_tess.TessBaseAPICreate();
	if (api == NULL) {
		return NULL;
	}

	// LSTM only. Legacy is slower, needs extra data files, and tesseract 5
	// moved off it.
	int initialized = neru_tess.TessBaseAPIInit2(api, config->datapath, config->language, OEM_LSTM_ONLY) == 0;

	if (!initialized) {
		neru_tess.TessBaseAPIDelete(api);

		return NULL;
	}

	// Sparse text. UI text is scattered labels, and document layout analysis
	// merges unrelated controls into "paragraphs".
	neru_tess.TessBaseAPISetPageSegMode(api, PSM_SPARSE_TEXT);

	// Privacy settings. tessedit_write_images dumps the input to tessinput.tif
	// in the working directory, and debug_file can quote recognized text.
	neru_tess.TessBaseAPISetVariable(api, "tessedit_write_images", "F");
	neru_tess.TessBaseAPISetVariable(api, "debug_file", "/dev/null");

	engine->datapath = strdup(config->datapath);
	engine->language = strdup(config->language);

	if (engine->datapath == NULL || engine->language == NULL) {
		neru_tess.TessBaseAPIEnd(api);
		neru_tess.TessBaseAPIDelete(api);
		free(engine->datapath);
		engine->datapath = NULL;
		free(engine->language);
		engine->language = NULL;

		return NULL;
	}

	engine->api = api;

	return engine->api;
}

// Drops the frame and results. Every exit from a recognition goes through it,
// so no pixels or text reach the next one.
//
// Skips TessBaseAPIClearAdaptiveClassifier on purpose. It also resets the
// document dictionary, which took a 1904x994 frame from 0.5s to 3.5s. What
// stays is character shape templates, never text or pixels, and never on disk.
static void neru_ocr_reset_locked(TessBaseAPI *api) { neru_tess.TessBaseAPIClear(api); }

int neru_ocr_probe(const NeruOCRConfig *config) {
	int loaded = neru_ocr_load();
	if (loaded != NERU_OCR_OK) {
		return loaded;
	}

	NeruOCREngine *engine = neru_ocr_engine_for(config);

	int locked = neru_ocr_lock(engine, config != NULL ? config->timeoutMS : 0);
	if (locked != NERU_OCR_OK) {
		return locked;
	}

	TessBaseAPI *api = neru_ocr_acquire_locked(engine, config);
	pthread_mutex_unlock(&engine->mutex);

	if (api == NULL) {
		return NERU_OCR_ERR_INIT;
	}

	return NERU_OCR_OK;
}

// Grows words and copies one finding in, so the tesseract string can be wiped
// and freed at once and screen text lives in one buffer.
static int neru_ocr_append(
    NeruOCRWord **words, int *count, int *capacity, const char *text, float confidence, int left, int top, int right,
    int bottom) {
	if (*count == *capacity) {
		int next = (*capacity == 0) ? NERU_OCR_INITIAL_CAPACITY : (*capacity * 2);

		NeruOCRWord *grown = realloc(*words, (size_t)next * sizeof(NeruOCRWord));
		if (grown == NULL) {
			return NERU_OCR_ERR_ALLOC;
		}

		*words = grown;
		*capacity = next;
	}

	char *copy = strdup(text);
	if (copy == NULL) {
		return NERU_OCR_ERR_ALLOC;
	}

	NeruOCRWord *word = &(*words)[*count];
	word->text = copy;
	word->x = left;
	word->y = top;
	word->width = right - left;
	word->height = bottom - top;
	word->confidence = confidence;

	(*count)++;

	return NERU_OCR_OK;
}

// Walks the result at one iterator level. Split out so the caller can release
// the iterator and clear the engine on every path.
static int neru_ocr_collect(
    TessResultIterator *iterator, TessPageIteratorLevel level, NeruOCRWord **words, int *count, int *capacity) {
	do {
		char *text = neru_tess.TessResultIteratorGetUTF8Text(iterator, level);
		if (text == NULL) {
			// continue in a do-while runs the advance, so this skips the
			// element.
			continue;
		}

		int left = 0;
		int top = 0;
		int right = 0;
		int bottom = 0;

		const TessPageIterator *page = neru_tess.TessResultIteratorGetPageIteratorConst(iterator);

		int status = NERU_OCR_OK;
		if (page != NULL && neru_tess.TessPageIteratorBoundingBox(page, level, &left, &top, &right, &bottom) &&
		    right > left && bottom > top) {
			float confidence = neru_tess.TessResultIteratorConfidence(iterator, level) / 100.0f;
			if (confidence < 0.0f) {
				confidence = 0.0f;
			}
			if (confidence > 1.0f) {
				confidence = 1.0f;
			}

			status = neru_ocr_append(words, count, capacity, text, confidence, left, top, right, bottom);
		}

		// The tesseract string held screen text. Wipe it before freeing.
		neru_capture_wipe((unsigned char *)text, strlen(text));
		neru_tess.TessDeleteText(text);

		if (status != NERU_OCR_OK) {
			return status;
		}
	} while (neru_tess.TessResultIteratorNext(iterator, level));

	return NERU_OCR_OK;
}

// Monitor cancel callback. cancel_this is the config's cancel flag.
static bool neru_ocr_canceled(void *cancel_this, int words) {
	(void)words;
	return __atomic_load_n((int *)cancel_this, __ATOMIC_ACQUIRE) != 0;
}

void neru_ocr_cancel(int *flag) {
	if (flag != NULL) {
		__atomic_store_n(flag, 1, __ATOMIC_RELEASE);
	}
}

// Takes engine and recognizes pixels within the deadline. On NERU_OCR_OK it
// returns with the tesseract in *api and engine's mutex held. The caller
// collects, resets the engine, and unlocks. Any other status releases the
// mutex.
static int neru_ocr_run_locked(
    NeruOCREngine *engine, const unsigned char *pixels, int width, int height, int stride, const NeruOCRConfig *config,
    int *elapsedMS, TessBaseAPI **api_out) {
	if (pixels == NULL || width <= 0 || height <= 0 || stride < width * NERU_OCR_BYTES_PER_PIXEL) {
		return NERU_OCR_ERR_IMAGE;
	}

	int locked = neru_ocr_lock(engine, config->timeoutMS);
	if (locked != NERU_OCR_OK) {
		return locked;
	}

	TessBaseAPI *api = neru_ocr_acquire_locked(engine, config);
	if (api == NULL) {
		pthread_mutex_unlock(&engine->mutex);

		return NERU_OCR_ERR_INIT;
	}

	neru_tess.TessBaseAPISetImage(api, pixels, width, height, NERU_OCR_BYTES_PER_PIXEL, stride);
	neru_tess.TessBaseAPISetSourceResolution(api, NERU_OCR_SOURCE_DPI);

	// A monitor is the only way to stop tesseract on a deadline or cancel, and
	// a caller blocked in cgo can't be canceled from Go.
	ETEXT_DESC *monitor = NULL;
	if (config->timeoutMS > 0 || config->cancel != NULL) {
		monitor = neru_tess.TessMonitorCreate();
		if (monitor == NULL) {
			neru_ocr_reset_locked(api);
			pthread_mutex_unlock(&engine->mutex);

			return NERU_OCR_ERR_ALLOC;
		}

		if (config->timeoutMS > 0) {
			neru_tess.TessMonitorSetDeadlineMSecs(monitor, config->timeoutMS);
		}

		if (config->cancel != NULL) {
			neru_tess.TessMonitorSetCancelFunc(monitor, neru_ocr_canceled);
			neru_tess.TessMonitorSetCancelThis(monitor, config->cancel);
		}
	}

	int64_t started = neru_ocr_now_ms();

	int recognized = neru_tess.TessBaseAPIRecognize(api, monitor);

	int64_t elapsed = neru_ocr_now_ms() - started;
	*elapsedMS = (int)(elapsed > 0 ? elapsed : 0);

	if (monitor != NULL) {
		neru_tess.TessMonitorDelete(monitor);
	}

	// A canceled read returns nothing, whether tesseract stopped or finished
	// first.
	if (config->cancel != NULL && __atomic_load_n(config->cancel, __ATOMIC_ACQUIRE) != 0) {
		neru_ocr_reset_locked(api);
		pthread_mutex_unlock(&engine->mutex);

		return NERU_OCR_ERR_CANCELED;
	}

	if (recognized != 0) {
		neru_ocr_reset_locked(api);
		pthread_mutex_unlock(&engine->mutex);

		// Tesseract uses one failure code for a missed deadline and an
		// unreadable frame. A run that reached the budget was stopped by it.
		if (config->timeoutMS > 0 && elapsed >= (int64_t)config->timeoutMS) {
			return NERU_OCR_ERR_TIMEOUT;
		}

		return NERU_OCR_ERR_RECOGNIZE;
	}

	*api_out = api;

	return NERU_OCR_OK;
}

int neru_ocr_recognize(
    const unsigned char *pixels, int width, int height, int stride, const NeruOCRConfig *config, NeruOCRResult *out) {
	if (out == NULL) {
		return NERU_OCR_ERR_IMAGE;
	}

	out->words = NULL;
	out->count = 0;
	out->elapsedMS = 0;

	int loaded = neru_ocr_load();
	if (loaded != NERU_OCR_OK) {
		return loaded;
	}

	NeruOCREngine *engine = neru_ocr_engine_for(config);
	TessBaseAPI *api = NULL;
	int ran = neru_ocr_run_locked(engine, pixels, width, height, stride, config, &out->elapsedMS, &api);
	if (ran != NERU_OCR_OK) {
		return ran;
	}

	TessPageIteratorLevel level = config->wordLevel ? RIL_WORD : RIL_TEXTLINE;

	NeruOCRWord *words = NULL;
	int count = 0;
	int capacity = 0;
	int status = NERU_OCR_OK;

	TessResultIterator *iterator = neru_tess.TessBaseAPIGetIterator(api);
	if (iterator != NULL) {
		status = neru_ocr_collect(iterator, level, &words, &count, &capacity);
		neru_tess.TessResultIteratorDelete(iterator);
	}

	neru_ocr_reset_locked(api);
	pthread_mutex_unlock(&engine->mutex);

	if (status != NERU_OCR_OK) {
		NeruOCRResult partial = {words, count};
		neru_ocr_result_free(&partial);

		return status;
	}

	out->words = words;
	out->count = count;

	return NERU_OCR_OK;
}

// Walks the result one character at a time, numbering each one's line and its
// word in the line.
static int neru_ocr_collect_symbols(TessResultIterator *iterator, NeruOCRSymbol **symbols, int *count, int *capacity) {
	const TessPageIterator *page = neru_tess.TessResultIteratorGetPageIteratorConst(iterator);
	if (page == NULL) {
		return NERU_OCR_OK;
	}

	int line = -1;
	int word = -1;

	do {
		if (neru_tess.TessPageIteratorIsAtBeginningOf(page, RIL_TEXTLINE)) {
			line++;
			word = -1;
		}
		if (neru_tess.TessPageIteratorIsAtBeginningOf(page, RIL_WORD)) {
			word++;
		}

		int left = 0;
		int top = 0;
		int right = 0;
		int bottom = 0;
		if (!neru_tess.TessPageIteratorBoundingBox(page, RIL_SYMBOL, &left, &top, &right, &bottom) || right <= left ||
		    bottom <= top) {
			continue;
		}

		char *text = neru_tess.TessResultIteratorGetUTF8Text(iterator, RIL_SYMBOL);
		if (text == NULL) {
			continue;
		}

		int status = NERU_OCR_OK;
		if (*count == *capacity) {
			int next = (*capacity == 0) ? NERU_OCR_INITIAL_CAPACITY : (*capacity * 2);
			NeruOCRSymbol *grown = realloc(*symbols, (size_t)next * sizeof(NeruOCRSymbol));
			if (grown == NULL) {
				status = NERU_OCR_ERR_ALLOC;
			} else {
				*symbols = grown;
				*capacity = next;
			}
		}

		char *copy = status == NERU_OCR_OK ? strdup(text) : NULL;
		if (status == NERU_OCR_OK && copy == NULL) {
			status = NERU_OCR_ERR_ALLOC;
		}

		// The tesseract string held screen text. Wipe it before freeing.
		neru_capture_wipe((unsigned char *)text, strlen(text));
		neru_tess.TessDeleteText(text);

		if (status != NERU_OCR_OK) {
			return status;
		}

		(*symbols)[*count] = (NeruOCRSymbol){
		    .text = copy,
		    .x = left,
		    .y = top,
		    .width = right - left,
		    .height = bottom - top,
		    .line = line < 0 ? 0 : line,
		    .word = word < 0 ? 0 : word,
		};
		(*count)++;
	} while (neru_tess.TessResultIteratorNext(iterator, RIL_SYMBOL));

	return NERU_OCR_OK;
}

int neru_ocr_recognize_lines(
    const unsigned char *pixels, int width, int height, int stride, const NeruOCRConfig *config, NeruOCRLines *out) {
	if (out == NULL) {
		return NERU_OCR_ERR_IMAGE;
	}

	out->symbols = NULL;
	out->count = 0;
	out->elapsedMS = 0;

	int loaded = neru_ocr_load();
	if (loaded != NERU_OCR_OK) {
		return loaded;
	}

	NeruOCREngine *engine = neru_ocr_engine_for(config);
	TessBaseAPI *api = NULL;
	int ran = neru_ocr_run_locked(engine, pixels, width, height, stride, config, &out->elapsedMS, &api);
	if (ran != NERU_OCR_OK) {
		return ran;
	}

	NeruOCRSymbol *symbols = NULL;
	int count = 0;
	int capacity = 0;
	int status = NERU_OCR_OK;

	TessResultIterator *iterator = neru_tess.TessBaseAPIGetIterator(api);
	if (iterator != NULL) {
		status = neru_ocr_collect_symbols(iterator, &symbols, &count, &capacity);
		neru_tess.TessResultIteratorDelete(iterator);
	}

	neru_ocr_reset_locked(api);
	pthread_mutex_unlock(&engine->mutex);

	if (status != NERU_OCR_OK) {
		NeruOCRLines partial = {symbols, count, 0};
		neru_ocr_lines_free(&partial);

		return status;
	}

	out->symbols = symbols;
	out->count = count;

	return NERU_OCR_OK;
}

void neru_ocr_lines_free(NeruOCRLines *lines) {
	if (lines == NULL) {
		return;
	}

	for (int i = 0; i < lines->count; i++) {
		char *text = lines->symbols[i].text;
		if (text == NULL) {
			continue;
		}

		neru_capture_wipe((unsigned char *)text, strlen(text));
		free(text);
	}

	free(lines->symbols);
	lines->symbols = NULL;
	lines->count = 0;
}

void neru_ocr_result_free(NeruOCRResult *result) {
	if (result == NULL) {
		return;
	}

	for (int i = 0; i < result->count; i++) {
		char *text = result->words[i].text;
		if (text == NULL) {
			continue;
		}

		neru_capture_wipe((unsigned char *)text, strlen(text));
		free(text);
	}

	free(result->words);
	result->words = NULL;
	result->count = 0;
}

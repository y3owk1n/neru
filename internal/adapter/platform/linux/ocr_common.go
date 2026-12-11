//go:build linux

package linux

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/y3owk1n/neru/internal/derrors"
)

// ocrLanguage is tesseract's default language. Deliberately not an option.
// Latin script UI text reads fine under eng, and users who need another model
// point TESSDATA_PREFIX at it.
const ocrLanguage = "eng"

// ocrLanguageData is the file the vision strategy needs. Errors name it so
// users know what to install.
const ocrLanguageData = ocrLanguage + ".traineddata"

// tessdataEnvVar lets a user or Nix wrapper pick the tessdata directory.
const tessdataEnvVar = "TESSDATA_PREFIX"

// tessdataSystemDirs are distro language data paths, in try order. They vary
// by distro and tesseract major version.
var tessdataSystemDirs = []string{
	"/usr/share/tessdata",
	tessdataDebianDir,
	"/usr/share/tesseract-ocr/4.00/tessdata",
	"/usr/share/tesseract-ocr/tessdata",
	"/usr/share/tesseract/tessdata",
	"/usr/local/share/tessdata",
}

// tessdataDebianDir is Debian and Ubuntu's tesseract 5 data path. Named for
// tests.
const tessdataDebianDir = "/usr/share/tesseract-ocr/5/tessdata"

// ocrStatus mirrors the NERU_OCR_* codes in ocr.h so ocrError is testable
// without cgo. ocr_cgo.go fails to compile if they drift.
type ocrStatus int

const (
	ocrStatusOK ocrStatus = iota
	ocrStatusInit
	ocrStatusAlloc
	ocrStatusImage
	ocrStatusRecognize
	ocrStatusBusy
	ocrStatusTimeout
	ocrStatusCanceled
	ocrStatusLibrary
)

// OCRWord is one run of recognized text. Bounds are relative to the image's
// top left. Text is screen content, so never log it, write it to disk, or keep
// it past the detection that asked for it.
type OCRWord struct {
	Text   string
	Bounds image.Rectangle
	// Confidence is 0..1, scaled from tesseract's 0..100 to match
	// hints.vision.minimum_confidence and macOS.
	Confidence float64
}

// OCRSymbol is one recognized character with its ink box in image
// coordinates. Line and Word count from 0 in reading order. Word numbers are
// per line.
type OCRSymbol struct {
	Text   string
	Bounds image.Rectangle
	Line   int
	Word   int
}

// OCRStats holds loggable durations and counts for one recognition.
type OCRStats struct {
	// Recognition is engine time on the frame. Tells a timeout from an
	// instant failure.
	Recognition time.Duration
}

// OCRParams are the options for one recognition.
type OCRParams struct {
	// WordLevel returns per-word boxes, for `neru hints --split-word`.
	// Otherwise boxes are per line.
	WordLevel bool
	// TimeoutMS bounds the recognition. Zero or less means no deadline.
	TimeoutMS int
	// Language is a tesseract language spec such as "chi_sim+eng". Empty
	// means eng. Non-eng specs use a separate engine so they never block eng.
	Language string
	// Done cancels the recognition when closed, like a context's Done. A
	// canceled recognition returns no lines. Nil runs to the end.
	Done <-chan struct{}
}

// ocrError maps a native OCR status to a derrors error. A missing library or
// failed init is CodeNotSupported, so callers degrade. Everything else is one
// failed read.
func ocrError(status ocrStatus) error {
	switch status {
	case ocrStatusLibrary:
		return derrors.New(
			derrors.CodeNotSupported,
			"text recognition needs tesseract 5, which could not be loaded, so install "+
				"the tesseract package (tesseract-ocr on Debian and Ubuntu)",
		)
	case ocrStatusInit:
		return derrors.New(
			derrors.CodeNotSupported,
			"the OCR engine could not be initialized: the tesseract language data "+
				"was found but could not be loaded, so reinstall the "+ocrLanguageData+" package",
		)
	case ocrStatusAlloc:
		return derrors.New(
			derrors.CodeInternal,
			"could not allocate memory for the text recognition result",
		)
	case ocrStatusImage:
		return derrors.New(
			derrors.CodeActionFailed,
			"the captured frame is not a shape the OCR engine can read",
		)
	case ocrStatusBusy:
		return derrors.New(
			derrors.CodeActionFailed,
			"the OCR engine was busy with an earlier frame, so try again",
		)
	case ocrStatusCanceled:
		return derrors.New(derrors.CodeContextCanceled, "text recognition was canceled")
	case ocrStatusTimeout:
		return derrors.New(
			derrors.CodeActionFailed,
			"text recognition ran past hints.vision.request_timeout_ms, so raise it or "+
				"narrow what is being read by hinting a smaller window",
		)
	// ocrStatusOK here means a caller bug. Return an error so it isn't a
	// silent success, as captureError does with captureStatusOK.
	case ocrStatusOK, ocrStatusRecognize:
		return derrors.New(
			derrors.CodeActionFailed,
			"the OCR engine could not read the captured frame",
		)
	default:
		return derrors.New(
			derrors.CodeActionFailed,
			"text recognition failed for an unknown reason",
		)
	}
}

// localeEnvVars are the locale variables in gettext order. LANGUAGE is a
// colon separated list.
var localeEnvVars = []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"}

// tesseractTraditionalChinese is tesseract's name for Traditional Chinese.
const tesseractTraditionalChinese = "chi_tra"

// localeScripts maps locale prefixes for non-Latin scripts to tesseract
// languages. Traditional Chinese goes first so zh_TW doesn't match zh.
var localeScripts = []struct{ prefix, language string }{
	{"zh_tw", tesseractTraditionalChinese},
	{"zh_hk", tesseractTraditionalChinese},
	{"zh_mo", tesseractTraditionalChinese},
	{"zh_hant", tesseractTraditionalChinese},
	{"yue", tesseractTraditionalChinese},
	{"zh", "chi_sim"},
	{"ja", "jpn"},
	{"ko", "kor"},
	{"ru", "rus"},
	{"uk", "ukr"},
	{"be", "bel"},
	{"bg", "bul"},
	{"sr", "srp"},
	{"mk", "mkd"},
	{"kk", "kaz"},
	{"el", "ell"},
	{"he", "heb"},
	{"yi", "yid"},
	{"ar", "ara"},
	{"fa", "fas"},
	{"ur", "urd"},
	{"hi", "hin"},
	{"mr", "mar"},
	{"ne", "nep"},
	{"bn", "ben"},
	{"pa", "pan"},
	{"gu", "guj"},
	{"ta", "tam"},
	{"te", "tel"},
	{"kn", "kan"},
	{"ml", "mal"},
	{"si", "sin"},
	{"th", "tha"},
	{"lo", "lao"},
	{"km", "khm"},
	{"my", "mya"},
	{"ka", "kat"},
	{"hy", "hye"},
	{"am", "amh"},
}

// localeLanguages returns the tesseract languages for the non-Latin locales
// named in env, in order, without duplicates.
func localeLanguages(env func(string) string) []string {
	var languages []string

	for _, name := range localeEnvVars {
		for tag := range strings.SplitSeq(env(name), ":") {
			tag = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(tag), "-", "_"))

			for _, script := range localeScripts {
				rest, ok := strings.CutPrefix(tag, script.prefix)
				if ok && (rest == "" || strings.ContainsRune("_.@", rune(rest[0]))) {
					if !slices.Contains(languages, script.language) {
						languages = append(languages, script.language)
					}

					break
				}
			}
		}
	}

	return languages
}

// SecondLanguage returns a tesseract spec such as "rus+eng" for a second read
// in the locale's non-Latin languages. It's "" when none are installed. If
// some data is missing, it returns CodeNotSupported naming those files along
// with a spec of the installed ones.
func SecondLanguage() (string, error) {
	languages := localeLanguages(os.Getenv)
	if len(languages) == 0 {
		return "", nil
	}

	dir, err := tessdataDir()
	if err != nil {
		return "", err
	}

	var installed, missing []string

	for _, language := range languages {
		info, statErr := os.Stat(filepath.Join(dir, language+".traineddata"))
		if statErr != nil || info.IsDir() {
			missing = append(missing, language+".traineddata")
		} else {
			installed = append(installed, language)
		}
	}

	spec := ""
	if len(installed) > 0 {
		spec = strings.Join(append(installed, ocrLanguage), "+")
	}

	if len(missing) > 0 {
		return spec, derrors.Newf(
			derrors.CodeNotSupported,
			"the locale reads %s, which was not found in %s, so text in it reads as Latin. "+
				"Install it beside %s",
			strings.Join(missing, ", "),
			dir,
			ocrLanguageData,
		)
	}

	return spec, nil
}

// resolveTessdataDir finds the language data directory, or returns
// CodeNotSupported naming the missing file. TESSDATA_PREFIX wins over system
// paths and may be the tessdata dir (tesseract 5) or its parent (tesseract 4).
// env and exists are injected for tests.
func resolveTessdataDir(env func(string) string, exists func(string) bool) (string, error) {
	var candidates []string

	if prefix := strings.TrimSpace(env(tessdataEnvVar)); prefix != "" {
		candidates = append(candidates, prefix, filepath.Join(prefix, "tessdata"))
	}

	candidates = append(candidates, tessdataSystemDirs...)

	for _, dir := range candidates {
		if exists(filepath.Join(dir, ocrLanguageData)) {
			return dir, nil
		}
	}

	return "", derrors.Newf(
		derrors.CodeNotSupported,
		"the vision hint strategy needs tesseract language data, and %s was not found "+
			"in %s or any of %s. Install it (tesseract-ocr-eng on Debian and Ubuntu, "+
			"tesseract-langpack-eng on Fedora, tesseract-data-eng on Arch) or point %s at it",
		ocrLanguageData,
		tessdataEnvVar,
		strings.Join(tessdataSystemDirs, ", "),
		tessdataEnvVar,
	)
}

// tessdataDir is resolveTessdataDir against the real environment and disk.
func tessdataDir() (string, error) {
	return resolveTessdataDir(os.Getenv, func(path string) bool {
		info, err := os.Stat(path)

		return err == nil && !info.IsDir()
	})
}

//go:build linux

package linux

import (
	"slices"
	"strings"
	"testing"

	"github.com/y3owk1n/neru/internal/derrors"
)

// Tesseract finds its language data at use time, and distros put tessdata in
// different places with the language pack shipped separately. So whether
// eng.traineddata is missing is decided here in Go, where the message can name
// the file and tests run without an engine.

func TestResolveTessdataDir_EnvFirst(t *testing.T) {
	env := stubEnv{tessdataEnvVar: "/opt/tessdata"}
	exists := stubExists{
		"/opt/tessdata/eng.traineddata":       true,
		"/usr/share/tessdata/eng.traineddata": true,
	}

	dir, err := resolveTessdataDir(env.get, exists.has)
	if err != nil {
		t.Fatalf("resolveTessdataDir: %v", err)
	}

	if dir != "/opt/tessdata" {
		t.Errorf("resolved %q, want the directory TESSDATA_PREFIX names", dir)
	}
}

// TestResolveTessdataDir_PrefixMeanings handles tesseract 4,
// which reads TESSDATA_PREFIX as the parent of tessdata/, and tesseract 5, which
// reads it as the directory itself.
func TestResolveTessdataDir_PrefixMeanings(t *testing.T) {
	env := stubEnv{tessdataEnvVar: "/usr/share/tesseract-ocr/5"}
	exists := stubExists{
		tessdataDebianDir + "/" + ocrLanguageData: true,
	}

	dir, err := resolveTessdataDir(env.get, exists.has)
	if err != nil {
		t.Fatalf("resolveTessdataDir: %v", err)
	}

	if dir != tessdataDebianDir {
		t.Errorf("resolved %q, want the tessdata subdirectory", dir)
	}
}

func TestResolveTessdataDir_DistroPaths(t *testing.T) {
	env := stubEnv{}
	exists := stubExists{tessdataDebianDir + "/" + ocrLanguageData: true}

	dir, err := resolveTessdataDir(env.get, exists.has)
	if err != nil {
		t.Fatalf("resolveTessdataDir: %v", err)
	}

	if dir != tessdataDebianDir {
		t.Errorf("resolved %q, want the Debian tessdata directory", dir)
	}
}

func TestResolveTessdataDir_Missing(t *testing.T) {
	dir, err := resolveTessdataDir(stubEnv{}.get, stubExists{}.has)
	if err == nil {
		t.Fatalf("resolveTessdataDir succeeded with %q and no tessdata anywhere", dir)
	}

	if !derrors.IsNotSupported(err) {
		t.Errorf("code %q, want CodeNotSupported so callers degrade", derrors.GetCode(err))
	}

	if !strings.Contains(err.Error(), ocrLanguageData) {
		t.Errorf("message %q does not name %q", err.Error(), ocrLanguageData)
	}
}

func TestResolveTessdataDir_EmptyEnv(t *testing.T) {
	env := stubEnv{tessdataEnvVar: ""}
	exists := stubExists{"/usr/share/tessdata/eng.traineddata": true}

	dir, err := resolveTessdataDir(env.get, exists.has)
	if err != nil {
		t.Fatalf("resolveTessdataDir: %v", err)
	}

	if dir != "/usr/share/tessdata" {
		t.Errorf("resolved %q, want the system path", dir)
	}
}

func TestOCRError_EveryStatus(t *testing.T) {
	tests := []struct {
		status       ocrStatus
		notSupported bool
	}{
		{ocrStatusOK, false},
		{ocrStatusInit, true},
		{ocrStatusAlloc, false},
		{ocrStatusImage, false},
		{ocrStatusRecognize, false},
		{ocrStatusBusy, false},
		{ocrStatusTimeout, false},
		{ocrStatusCanceled, false},
		{ocrStatusLibrary, true},
		{ocrStatus(99), false},
	}

	for _, test := range tests {
		err := ocrError(test.status)
		if err == nil {
			t.Errorf("status %d produced no error", test.status)

			continue
		}

		if strings.TrimSpace(err.Error()) == "" {
			t.Errorf("status %d produced an empty message", test.status)
		}

		if got := derrors.IsNotSupported(err); got != test.notSupported {
			t.Errorf(
				"status %d: IsNotSupported=%v, want %v (%v)",
				test.status,
				got,
				test.notSupported,
				err,
			)
		}
	}
}

type stubEnv map[string]string

func (s stubEnv) get(key string) string { return s[key] }

type stubExists map[string]bool

func (s stubExists) has(path string) bool { return s[path] }

func TestLocaleLanguages_OtherScripts(t *testing.T) {
	const lang = "LANG"

	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{name: "no locale", env: map[string]string{}, want: nil},
		{name: "English", env: map[string]string{lang: "en_US.UTF-8"}, want: nil},
		{name: "a Latin language", env: map[string]string{lang: "fr_FR.UTF-8"}, want: nil},
		{
			name: "Simplified Chinese",
			env:  map[string]string{lang: "zh_CN.UTF-8"},
			want: []string{"chi_sim"},
		},
		{
			name: "Taiwan reads Traditional",
			env:  map[string]string{lang: "zh_TW.UTF-8"},
			want: []string{"chi_tra"},
		},
		{
			name: "Hong Kong reads Traditional",
			env:  map[string]string{"LC_ALL": "zh_HK"},
			want: []string{"chi_tra"},
		},
		{
			name: "Japanese",
			env:  map[string]string{"LC_MESSAGES": "ja_JP.UTF-8"},
			want: []string{"jpn"},
		},
		{name: "Russian", env: map[string]string{lang: "ru_RU.UTF-8"}, want: []string{"rus"}},
		{
			name: "every language LANGUAGE lists, in order",
			env:  map[string]string{"LANGUAGE": "en_US:ru_RU:ko_KR", lang: "en_US.UTF-8"},
			want: []string{"rus", "kor"},
		},
		{
			name: "LANGUAGE before LANG, each once",
			env:  map[string]string{"LANGUAGE": "ja", lang: "ja_JP.UTF-8"},
			want: []string{"jpn"},
		},
		{
			name: "a language merely starting with ja",
			env:  map[string]string{lang: "jam_JM"},
			want: nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := localeLanguages(func(name string) string { return testCase.env[name] })
			if !slices.Equal(got, testCase.want) {
				t.Fatalf("localeLanguages = %q, want %q", got, testCase.want)
			}
		})
	}
}

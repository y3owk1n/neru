# Neru reads text with its own OCR

**Status**: accepted

The `vision` hint strategy and vim mode read screen text with each platform's
OCR: Apple's Vision framework on macOS, tesseract on Linux and
Windows.Media.Ocr on Windows. Each engine read differently, so the same window
gave different words, boxes and cursor places on each platform. ADR 0013
counts that as a parity gap. Two of them also depended on the user's install.
Linux needed tesseract and a language data package per script, and Windows
read with the engine of the account's first language, so an English account
lost most accents on a Hungarian page. Vision's accurate read was slow enough
that vim mode ran it in a helper process.

So **Neru reads text with yomi**, a pure-Go OCR library with its models
compiled in, on every platform. Screen capture stays native. yomi lives in its
own repository with its training pipeline and benchmarks, and Neru pins its
releases.

## Considered options

- **Keep the platform engines.** It needs no new code, but the platforms keep
  reading differently, and a placement or language fix has to be made once
  per engine.
- **tesseract everywhere.** One engine, but it reads less than yomi on nearly
  every evaluation set, and it brings the native library and its language
  data to every platform.
- **A larger model through a native runtime**, such as PaddleOCR on ONNX
  Runtime. It reads Simplified Chinese better, but it needs cgo and a native
  runtime on every platform. ADR 0013 already found that install cost too
  high for tesseract.

## Consequences

- Text reads the same on all three platforms, word for word. It needs no
  install and does not depend on the account's language. Vim reads take 36 to 41 ms where Vision took about
  726 ms, so the helper process and the hidden `read-text-lines` command are
  gone.
- The binary is about 7 MB larger, the size of the models.
- A misread is fixed by training yomi, not by a platform update. yomi still
  trails Vision on Hindi and PaddleOCR on Simplified Chinese.
- Button shapes on macOS come from the contour detector, as on Linux and
  Windows, since Vision's rectangle detector went with Vision. The default
  `rectangle_min_size` rose to 0.07 to match.
- `TESSDATA_PREFIX` is no longer read. The nix package dropped tesseract once
  it pinned v1.65.0, the first release that reads with yomi.

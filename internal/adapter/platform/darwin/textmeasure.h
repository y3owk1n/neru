//
//  textmeasure.h
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#ifndef TEXTMEASURE_H
#define TEXTMEASURE_H

#import <Foundation/Foundation.h>

#pragma mark - Text Measurement Functions

/// Measure one line of text with CoreText.
///
/// Safe on any thread and never dispatches to main. Styles get built on the
/// main thread before its run loop runs, where a dispatch_sync would deadlock.
///
/// Fonts resolve like OverlayView's resolveFont:size:bold: (PostScript or full
/// name, then family, then system font), so the measured font is the drawn one.
/// @param text UTF-8 text to measure
/// @param family Font name (PostScript or family), or empty for the system font
/// @param size Font size in points
/// @param bold Whether to measure the bold variant
/// @param outWidth Receives the typographic width of the line
/// @param outHeight Receives the line height (ascent + descent + leading)
/// @return 1 on success, 0 when the text could not be measured
int NeruMeasureText(const char *text, const char *family, double size, int bold, double *outWidth, double *outHeight);

#endif /* TEXTMEASURE_H */

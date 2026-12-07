// Package fontcache caches what a platform font resolver returns for a font
// family name, so the font system is asked once per name.
//
// Names are keyed exactly as written, so a caller always gets the answer for
// its own spelling. See ADR 0007.
package fontcache

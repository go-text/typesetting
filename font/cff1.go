// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

import "github.com/go-text/typesetting/font/cff"

// CFF1Glyph pairs an unscaled CFF1 outline with its vertical hints.
// TypoAscender and TypoDescender are the OS/2 values in font units.
// They are zero when unavailable. Unlike line metrics these values can
// describe the em box used by hints in CJK fonts.
type CFF1Glyph struct {
	Outline                     GlyphOutline
	Hints                       cff.GlyphHints
	TypoAscender, TypoDescender int16
}

// GlyphDataCFF1 returns the outline and hint information from the same
// Type 2 program. It returns false for other formats or an invalid glyph.
// Callers that only need the path can keep using [Face.GlyphDataOutline].
func (f *Face) GlyphDataCFF1(gid GID) (CFF1Glyph, bool) {
	if f.cff == nil || gid >= GID(f.nGlyphs) {
		return CFF1Glyph{}, false
	}
	segments, hints, err := f.cff.LoadGlyphWithHints(gID(gid))
	if err != nil {
		return CFF1Glyph{}, false
	}
	return CFF1Glyph{
		Outline:       GlyphOutline{Segments: segments},
		Hints:         hints,
		TypoAscender:  int16(f.os2.sTypoAscender),
		TypoDescender: int16(f.os2.sTypoDescender),
	}, true
}

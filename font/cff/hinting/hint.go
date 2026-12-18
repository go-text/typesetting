// SPDX-License-Identifier: FTL
// Derived from freetype-go v0.3.0. See doc.go and FTL.TXT.

package hinting

import (
	"math"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/cff"
	ot "github.com/go-text/typesetting/font/opentype"
)

type parameters struct {
	cff.PrivateHints
	upem, ppem64, scale266 int32
	top, bottom            int32
}

// GlyphOutline returns a fresh outline in font units for rasterization at
// ppem pixels per em. It applies vertical CFF1 hints at 1/64 pixel resolution.
// Both axes use 26.6 pixel precision. Only the Y axis is grid-fitted.
// For other formats, missing hints and sizes outside [1, 4096] ppem,
// it returns the original outline. It does not change the face's state.
func GlyphOutline(face *font.Face, gid font.GID, ppem float32) (font.GlyphOutline, bool) {
	if gid > 0xffff {
		return font.GlyphOutline{}, false
	}
	if !(ppem >= 1 && ppem <= 4096) {
		return face.GlyphDataOutline(gid)
	}
	glyph, ok := face.GlyphDataCFF1(gid)
	if !ok {
		return face.GlyphDataOutline(gid)
	}
	apply(glyph.Outline.Segments, glyph.Hints, face.Upem(), ppem, int32(glyph.TypoAscender), int32(glyph.TypoDescender))
	return glyph.Outline, true
}

// apply fits a fresh glyph outline in place, retaining font-unit coordinates.
// The caller owns the segments. Advances and layout metrics are independent.
func apply(segs []ot.Segment, hints cff.GlyphHints, upem uint16, ppem float32, top, bottom int32) {
	priv := hints.Private
	if len(segs) == 0 || upem == 0 || !(ppem >= 1 && ppem <= 4096) {
		return
	}
	if len(hints.HStems) == 0 && len(priv.BlueValues) == 0 && len(priv.OtherBlues) == 0 && priv.StdHW <= 0 && len(priv.StemSnapH) == 0 {
		return
	}
	size := int32(math.Round(float64(ppem) * 64))
	// As in FreeType's psft.c, round the 26.6 pixel scale to a 16.16 grid.
	scale266 := cf2DivFix(size, int32(upem))
	scale := (scale266 + 32) / 64
	if scale <= 0 {
		return
	}
	params := parameters{priv, int32(upem), size, scale266, top, bottom}
	blues := prepareCF2Blues16(&params, scale)
	if len(hints.HStems) == 0 && !blues.doEmBoxHints {
		return
	}
	stems := make([]cf2Stem16, 0, len(hints.HStems))
	for _, h := range hints.HStems {
		var ghost int8
		if h.Width == -20 || h.Width == -21 {
			ghost = int8(h.Width)
		}
		lo := int32(math.Round(h.Y * 65536))
		hi := int32(math.Round((h.Y + h.Width) * 65536))
		stems = append(stems, cf2Stem16{
			bottomCS16: lo, topCS16: hi,
			bottomDS0: cf2MulFix(lo, scale), topDS0: cf2MulFix(hi, scale),
			widthFU: math.Abs(h.Width), ghostKind: ghost,
		})
	}
	// A mask changes between path operators, never inside a cubic. Preserve
	// the original contour start even if another mask is active at closure.
	var edges []cf2HintEdge16
	var start, fitted ot.SegmentPoint
	next := 0
	units := float32(upem) / float32(size)
	for i := range segs {
		changed := i == 0
		var mask []byte
		for next < len(hints.Masks) && hints.Masks[next].Segment == i {
			m := hints.Masks[next]
			if !m.Counter {
				mask = m.Bits
				changed = true
			}
			next++
		}
		if changed {
			edges = buildCF2HintMap16(stems, mask, &blues, scale)
		}
		args := segs[i].ArgsSlice()
		move := segs[i].Op == ot.SegmentOpMoveTo
		last := i+1 == len(segs) || segs[i+1].Op == ot.SegmentOpMoveTo
		for j, p := range args {
			if !move && last && j == len(args)-1 && p == start {
				args[j] = fitted
				continue
			}
			x := int32(math.Round(float64(p.X) * 64))
			y := int32(math.Round(float64(p.Y)*64)) << 10
			args[j].X = float32(cf2FixedTo26Dot6(cf2ScalePoint16(x, scale))) * units
			args[j].Y = float32(cf2FixedTo26Dot6(mapCF2Coord16(y, edges, scale))) * units
			if move {
				start = p
				fitted = args[j]
			}
		}
	}
}

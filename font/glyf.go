// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

import (
	"encoding/binary"
	"fmt"
	"sync/atomic"

	"github.com/go-text/typesetting/font/opentype/tables"
)

// glyfTable gives access to the glyphs of a 'glyf' table.
//
// Glyphs are parsed when they are used, as HarfBuzz does: parsing every
// glyph when loading a font costs time and memory proportional to the size
// of the font (tens of megabytes for CJK fonts) even if only a few glyphs
// are ever used.
type glyfTable struct {
	data []byte
	loca []uint32 // one offset per glyph, plus the end of the last glyph

	// cache holds the glyphs already parsed, so that a glyph is parsed at
	// most once (or a few times under concurrent access). It is shared by
	// all the Faces of a Font, hence the atomic access.
	cache []atomic.Pointer[tables.Glyph]
}

// newGlyfTable checks the loca offsets against the glyf data, like
// [tables.ParseGlyf], without parsing the glyphs.
func newGlyfTable(data []byte, loca []uint32) (glyfTable, error) {
	for i := 0; i+1 < len(loca); i++ {
		start, end := loca[i], loca[i+1]
		if start > end || uint64(end) > uint64(len(data)) {
			return glyfTable{}, fmt.Errorf("invalid loca offsets for glyph %d: [%d, %d] (glyf length %d)", i, start, end, len(data))
		}
	}
	out := glyfTable{data: data, loca: loca}
	if len(loca) > 1 {
		out.cache = make([]atomic.Pointer[tables.Glyph], len(loca)-1)
	}
	return out, nil
}

// len returns the number of glyphs, or 0 if there is no valid 'glyf' table.
func (g glyfTable) len() int {
	if len(g.loca) == 0 {
		return 0
	}
	return len(g.loca) - 1
}

// glyph parses the glyph gid, which must be less than g.len().
// A glyph without outline, or a malformed one, is returned empty.
func (g glyfTable) glyph(gid tables.GlyphID) tables.Glyph {
	if cached := g.cache[gid].Load(); cached != nil {
		return *cached
	}
	var out tables.Glyph
	if start, end := g.loca[gid], g.loca[gid+1]; start != end {
		parsed, _, err := tables.ParseGlyph(g.data[start:end])
		if err == nil {
			out = parsed
		}
	}
	g.cache[gid].Store(&out)
	return out
}

// pointCount returns the same as pointNumbersCount(g.glyph(gid)), but only
// parses the header of simple glyphs.
func (g glyfTable) pointCount(gid tables.GlyphID) int {
	start, end := g.loca[gid], g.loca[gid+1]
	data := g.data[start:end]
	if len(data) < 10 {
		return 0
	}
	contours := int16(binary.BigEndian.Uint16(data))
	if contours < 0 {
		return pointNumbersCount(g.glyph(gid))
	}
	if contours == 0 {
		return 0
	}
	// endPtsOfContours follows the 10 bytes header; the last one gives the
	// number of points.
	last := 10 + 2*(int(contours)-1)
	if len(data) < last+2 {
		return 0
	}
	return int(binary.BigEndian.Uint16(data[last:])) + 1
}

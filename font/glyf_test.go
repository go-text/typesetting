// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

import (
	"reflect"
	"testing"

	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	tu "github.com/go-text/typesetting/testutils"
)

func TestGlyfTableMatchesParseGlyf(t *testing.T) {
	for _, filename := range []string{
		"common/DejaVuSans.ttf",
		"common/Roboto-BoldItalic.ttf",
		"common/Commissioner-VF.ttf",
		"common/mplus-1p-regular.ttf",
	} {
		ld := readFontFile(t, filename)
		head, _, err := LoadHeadTable(ld, nil)
		tu.AssertNoErr(t, err)
		raw, _ := ld.RawTable(ot.MustNewTag("maxp"))
		maxp, _, err := tables.ParseMaxp(raw)
		tu.AssertNoErr(t, err)
		glyfRaw, _ := ld.RawTable(ot.MustNewTag("glyf"))
		locaRaw, _ := ld.RawTable(ot.MustNewTag("loca"))
		loca, err := tables.ParseLoca(locaRaw, int(maxp.NumGlyphs), head.IndexToLocFormat == 1)
		tu.AssertNoErr(t, err)

		eager, err := tables.ParseGlyf(glyfRaw, loca)
		tu.AssertNoErr(t, err)
		lazy, err := newGlyfTable(glyfRaw, loca)
		tu.AssertNoErr(t, err)

		tu.Assert(t, lazy.len() == len(eager))
		for gid, want := range eager {
			got := lazy.glyph(tables.GlyphID(gid))
			tu.AssertC(t, reflect.DeepEqual(got, want), filename)
			tu.AssertC(t, lazy.pointCount(tables.GlyphID(gid)) == pointNumbersCount(want), filename)
		}
	}
}

func TestGlyfTableKeepsValidGlyphsOfMalformedFont(t *testing.T) {
	// glyph 1 claims 3 contours but is truncated
	data := []byte{
		// glyph 0: one contour with a single on-curve point at (0, 0)
		0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x31,
		// glyph 1
		0, 3, 0, 0, 0, 0, 0, 0, 0, 0,
	}
	glyf, err := newGlyfTable(data, []uint32{0, 15, uint32(len(data))})
	tu.AssertNoErr(t, err)
	simple, ok := glyf.glyph(0).Data.(tables.SimpleGlyph)
	tu.Assert(t, ok && len(simple.Points) == 1)
	tu.Assert(t, glyf.glyph(1).Data == nil)
	tu.Assert(t, glyf.pointCount(1) == 0)
}

func TestNewGlyfTableChecksLoca(t *testing.T) {
	_, err := newGlyfTable([]byte{0, 0, 0, 0}, []uint32{100, 50})
	tu.Assert(t, err != nil)
	_, err = newGlyfTable([]byte{0, 0, 0, 0}, []uint32{0, 500})
	tu.Assert(t, err != nil)
}

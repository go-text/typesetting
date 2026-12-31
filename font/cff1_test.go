// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

import (
	"slices"
	"testing"
)

func TestGlyphDataCFF1(t *testing.T) {
	for _, file := range []string{"common/Lmmono-italic.otf", "common/DejaVuSans.ttf", "common/NotoSansCJKjp-VF.otf"} {
		t.Run(file, func(t *testing.T) {
			f := NewFace(loadFont(t, file))
			g, ok := f.NominalGlyph('A')
			if !ok {
				t.Fatal("missing A")
			}
			if _, ok = f.GlyphDataCFF1(EmptyGlyph); ok {
				t.Fatal("accepted an out-of-range glyph")
			}
			data, ok := f.GlyphDataCFF1(g)
			if file != "common/Lmmono-italic.otf" {
				if ok {
					t.Fatal("got CFF1 data for another format")
				}
				return
			}
			if !ok || len(data.Hints.HStems) == 0 {
				t.Fatal("missing CFF1 stem hints")
			}
			raw, ok := f.GlyphDataOutline(g)
			if !ok || !slices.Equal(raw.Segments, data.Outline.Segments) {
				t.Fatal("collecting hints changed the outline")
			}
		})
	}
}

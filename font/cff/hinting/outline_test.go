// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package hinting

import (
	"bytes"
	"slices"
	"testing"

	td "github.com/go-text/typesetting-utils/opentype"
	"github.com/go-text/typesetting/font"
)

func TestOutlineIsolation(t *testing.T) {
	for _, file := range []string{"common/Lmmono-italic.otf", "common/DejaVuSans.ttf", "common/NotoSansCJKjp-VF.otf"} {
		t.Run(file, func(t *testing.T) {
			data, err := td.Files.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			face, err := font.ParseTTF(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			g, ok := face.NominalGlyph('A')
			if !ok {
				t.Fatal("missing A")
			}
			raw, ok := face.GlyphDataOutline(g)
			if !ok {
				t.Fatal("missing outline")
			}
			advance := face.HorizontalAdvance(g)
			ext, _ := face.GlyphExtents(g)
			a, ok := GlyphOutline(face, g, 13.25)
			if !ok || len(a.Segments) == 0 {
				t.Fatal("empty hinted outline")
			}
			if slices.Equal(a.Segments, raw.Segments) != (file != "common/Lmmono-italic.otf") {
				t.Fatal("expected only CFF1 to change")
			}
			GlyphOutline(face, g, 19.5)
			b, ok := GlyphOutline(face, g, 13.25)
			if !ok || !slices.Equal(a.Segments, b.Segments) {
				t.Fatal("another size affected the result")
			}
			a.Segments[0].Args[0].Y++
			again, _ := face.GlyphDataOutline(g)
			after, _ := face.GlyphExtents(g)
			if !slices.Equal(raw.Segments, again.Segments) || ext != after || advance != face.HorizontalAdvance(g) {
				t.Fatal("changed design outline or metrics")
			}
		})
	}
}

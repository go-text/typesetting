// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package font

import (
	"bytes"
	"reflect"
	"slices"
	"testing"

	td "github.com/go-text/typesetting-utils/opentype"
	ot "github.com/go-text/typesetting/font/opentype"
)

func cffCollection(t testing.TB) []byte {
	t.Helper()
	data, err := td.Files.ReadFile("collections/NotoSansCJK-Bold.ttc")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func BenchmarkParseTTCSharedCFF(b *testing.B) {
	data := cffCollection(b)
	for _, tc := range []struct {
		name  string
		input Resource
	}{
		{"Reader", bytes.NewReader(data)},
		{"Sliced", ot.NewSlicedResource(data)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := ParseTTC(tc.input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestParseTTCSharedCFF(t *testing.T) {
	data := cffCollection(t)
	for _, tc := range []struct {
		name  string
		input Resource
	}{
		{"Reader", bytes.NewReader(data)},
		{"Sliced", ot.NewSlicedResource(data)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			faces, err := ParseTTC(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if len(faces) < 2 || faces[0].cff == nil {
				t.Fatal("expected a CFF collection")
			}
			first := faces[0]
			for _, f := range faces[1:] {
				if f.cff != first.cff {
					t.Fatal("identical CFF tables were parsed separately")
				}
				if f == first || f.Font == first.Font {
					t.Fatal("distinct faces must retain separate font data")
				}
			}
			// Compare the second face to an independent load of its own tables.
			loaders, err := ot.NewLoaders(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			font, err := NewFont(loaders[1])
			if err != nil {
				t.Fatal(err)
			}
			other := NewFace(font)
			for _, r := range "字体骨" {
				g, ok := other.NominalGlyph(r)
				h, found := faces[1].NominalGlyph(r)
				if !ok || !found || g != h || other.HorizontalAdvance(g) != faces[1].HorizontalAdvance(h) {
					t.Fatalf("unexpected mapping or advance for %U", r)
				}
				a, ok := other.GlyphDataOutline(g)
				b, found := faces[1].GlyphDataOutline(h)
				if !ok || !found || len(a.Segments) == 0 || !slices.Equal(a.Segments, b.Segments) {
					t.Fatalf("unexpected outline for %U", r)
				}
			}
		})
	}
}

func TestCollectionCFFDistinctTables(t *testing.T) {
	a := readFontFile(t, "common/Lmmono-italic.otf")
	b := readFontFile(t, "common/OldaniaADFStd-Bold.otf")
	fa, err := NewFont(a)
	if err != nil {
		t.Fatal(err)
	}
	fb, err := NewFont(b)
	if err != nil {
		t.Fatal(err)
	}
	var shared collectionCFF
	first, err := loadCff(a, fa.nGlyphs, &shared)
	if err != nil {
		t.Fatal(err)
	}
	// A cache hit leaves a scratch buffer for the next table.
	if again, err := loadCff(a, fa.nGlyphs, &shared); err != nil || again != first {
		t.Fatal("expected a cache hit")
	}
	if _, err := loadCff(a, fa.nGlyphs+1, &shared); err == nil {
		t.Fatal("a hit bypassed glyph count validation")
	}
	second, err := loadCff(b, fb.nGlyphs, &shared)
	if err != nil || second == first {
		t.Fatalf("distinct table: %v", err)
	}
	if !reflect.DeepEqual(first.Charstrings, fa.cff.Charstrings) || !reflect.DeepEqual(second.Charstrings, fb.cff.Charstrings) {
		t.Fatal("a reused buffer overwrote a retained table")
	}
}

package harfbuzz

import (
	"bytes"
	"embed"
	"testing"

	td "github.com/go-text/typesetting-utils/harfbuzz"
	otTD "github.com/go-text/typesetting-utils/opentype"
	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/language"
	tu "github.com/go-text/typesetting/testutils"
)

// Each case is a valid font with one byte replaced, which used to crash in the function given.
// Loading such a font may fail or not, but using it should not crash.
func TestInvalidFonts(t *testing.T) {
	for _, test := range []struct {
		files  embed.FS
		name   string
		offset int
		value  byte
	}{
		{otTD.Files, "toys/KacstQurn.ttf", 365, 46},                                                             // tables.ParseHmtx
		{td.Files, "harfbuzz_reference/aots/fonts/gpos2_2_font2.otf", 4727, 0},                                  // tables.Hmtx.Advance
		{td.Files, "harfbuzz_reference/in-house/fonts/34da9aab7bee86c4dfc3b85e423435822fdf4b62.ttf", 1668, 231}, // tables.(*GDEF).parseMarkGlyphSetsDef
		{td.Files, "harfbuzz_reference/in-house/fonts/c825900b8a5b6571f0eb6c8c25c6512880bc42e9.ttf", 427, 78},   // tables.(*GDEF).parseItemVarStore
		{td.Files, "harfbuzz_reference/aots/fonts/gsub_context1_lookupflag_f1.otf", 4535, 0},                    // tables.MultipleSubs.Sanitize
		{td.Files, "harfbuzz_reference/aots/fonts/gsub_context2_lookupflag_f1.otf", 4623, 0},                    // tables.LigatureSubs.Sanitize
		{otTD.Files, "toys/gpos/gpos_context2_simple_f1.otf", 4603, 0},                                          // tables.(*PairPos).Sanitize
		{otTD.Files, "morx/Twentyeight.ttf", 2610, 255},                                                         // harfbuzz.(*driverContextLigature).transition
		{td.Files, "harfbuzz_reference/text-rendering-tests/fonts/TestMORXTwentynine.ttf", 2921, 0},             // harfbuzz.(*Buffer).reverseRange
		{td.Files, "harfbuzz_reference/in-house/fonts/5479969a7d35aabd6a39dcfacb88e36a8f42a7ac.ttf", 1269, 199}, // harfbuzz.(*otMap).apply
		{td.Files, "harfbuzz_reference/text-rendering-tests/fonts/TestShapeLana.ttf", 34338, 9},                 // harfbuzz.findFeatureForLang
		{otTD.Files, "toys/CFF2-VF.otf", 2369, 128},                                                             // cff.(*cff2CharstringHandler).setVSIndex
		{td.Files, "harfbuzz_reference/aots/fonts/gpos2_2_font1.otf", 4335, 0},                                  // tables.(*PairPos).Sanitize
		{td.Files, "harfbuzz_reference/in-house/fonts/7d18685e1529e4ceaad5b6095dfab2f9789e5bce.ttf", 3393, 0},   // tables.(*PairPos).Sanitize
		{td.Files, "harfbuzz_reference/text-rendering-tests/fonts/TestMORXTwentyfour.ttf", 1763, 0},             // harfbuzz.(*driverContextContextual).transition
		{otTD.Files, "morx/Forty.ttf", 2279, 0},                                                                 // harfbuzz.collectLookupGlyphs
		{td.Files, "harfbuzz_reference/text-rendering-tests/fonts/TestGPOSOne.ttf", 7095, 0},                    // harfbuzz.(*otApplyContext).matchPropertiesMark
		{td.Files, "harfbuzz_reference/in-house/fonts/9d8c53cb64b8747abdd2b70755cce2ee0eb42ef7.ttf", 1341, 86},  // harfbuzz.applyRecurseGSUB
	} {
		content, err := test.files.ReadFile(test.name)
		tu.AssertNoErr(t, err)
		content = append([]byte(nil), content...)
		content[test.offset] = test.value

		t.Run(test.name, func(t *testing.T) { useFont(content) })
	}
}

// useFont loads, shapes and reads the glyphs of a font, which may be invalid.
func useFont(content []byte) {
	ld, err := ot.NewLoader(bytes.NewReader(content))
	if err != nil {
		return
	}
	ft, err := font.NewFont(ld)
	if err != nil {
		return
	}
	face := font.NewFace(ft)
	for _, coords := range [][]font.Variation{nil, {{Tag: ot.MustNewTag("wght"), Value: 650}}} {
		face.SetVariations(coords)
		for gid := font.GID(0); gid < 200; gid++ {
			face.HorizontalAdvance(gid)
			face.VerticalAdvance(gid)
			face.GlyphExtents(gid)
			face.GlyphData(gid)
		}
		for _, input := range []struct {
			text      string
			direction Direction
			script    language.Script
		}{
			{"office -> != AVAT e\u0301 123 1/2", LeftToRight, language.Latin},
			{"السلام عليكم مُحَمَّد", RightToLeft, language.Arabic},
			{"क्षत्रिय र्कि नमस्ते", LeftToRight, language.Devanagari},
		} {
			buffer := NewBuffer()
			buffer.AddRunes([]rune(input.text), 0, -1)
			buffer.Props.Direction = input.direction
			buffer.Props.Script = input.script
			buffer.Props.Language = language.NewLanguage("en")
			buffer.Shape(NewFont(face), nil)
		}
	}
}

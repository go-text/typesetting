// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package cff

import (
	"reflect"
	"testing"
)

func TestLoadGlyphWithHints(t *testing.T) {
	// The first stem has an optional width. A local subroutine adds a ghost stem.
	// Seven implicit vertical stems on cntrmask bring the mask size to nine bits.
	program := []byte{
		169, 149, 159, 18, 32, 10,
		140, 140, 140, 140, 140, 140, 140, 140, 140, 140, 140, 140, 140, 140, 20, 0x80, 0x80,
		19, 0x40, 0, 139, 139, 21, 159, 139, 5, 19, 0x80, 0, 139, 159, 5, 14,
	}
	f := CFF{Charstrings: [][]byte{program}, fdSelect: fdSelect0{fds: []byte{1}},
		localSubrs:   [][][]byte{nil, {{144, 119, 1, 11}}},
		privateHints: []PrivateHints{{}, {BlueValues: []float64{-8, 8}, LanguageGroup: 1}}}
	plain, _, err := f.LoadGlyph(0)
	if err != nil {
		t.Fatal(err)
	}
	segs, h, err := f.LoadGlyphWithHints(0)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plain, segs) || len(segs) != 4 {
		t.Fatalf("outline changed %v", segs)
	}
	if !reflect.DeepEqual(h.HStems, []HorizontalStem{{10, 20}, {35, -20}}) {
		t.Fatalf("unexpected horizontal stems %v", h.HStems)
	}
	want := []HintMask{{0, []byte{128, 128}, true}, {0, []byte{64, 0}, false}, {2, []byte{128, 0}, false}}
	if !reflect.DeepEqual(h.Masks, want) || h.Private.LanguageGroup != 1 {
		t.Fatalf("unexpected dictionary or masks %+v", h)
	}
	h.Private.BlueValues[0] = 99
	h.Masks[0].Bits[0] = 0
	_, again, err := f.LoadGlyphWithHints(0)
	if err != nil || again.Private.BlueValues[0] != -8 || again.Masks[0].Bits[0] != 128 {
		t.Fatalf("glyph data aliased across loads %v %v", again, err)
	}
}

func TestHintParsingLimits(t *testing.T) {
	f := CFF{Charstrings: [][]byte{{139, 149, 1, 19}}, localSubrs: [][][]byte{nil}, privateHints: []PrivateHints{{}}}
	if _, _, err := f.LoadGlyphWithHints(0); err == nil {
		t.Fatal("accepted a truncated mask")
	}
	f.Charstrings[0] = nil
	for i := 0; i < 97; i++ {
		f.Charstrings[0] = append(f.Charstrings[0], 139, 140, 1)
	}
	if _, _, err := f.LoadGlyphWithHints(0); err == nil {
		t.Fatal("accepted too many stems")
	}
}

func TestPrivateHints(t *testing.T) {
	// Keep delta-encoded arrays and use the defaults for omitted entries.
	p := cffParser{src: []byte{131, 147, 6, 129, 143, 7, 189, 10, 140, 12, 17, 142, 12, 10, 179, 142, 12, 12}}
	var h PrivateHints
	if _, err := p.parsePrivateDICT(0, int32(len(p.src)), &h); err != nil {
		t.Fatal(err)
	}
	want := PrivateHints{BlueValues: []float64{-8, 8}, OtherBlues: []float64{-10, 4}, StdHW: 50, BlueScale: 0.039625, BlueShift: 3, BlueFuzz: 1, LanguageGroup: 1, StemSnapH: []float64{40, 3}}
	if !reflect.DeepEqual(h, want) {
		t.Fatalf("unexpected Private DICT %+v", h)
	}
}

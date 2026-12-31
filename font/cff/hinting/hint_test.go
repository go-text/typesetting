// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package hinting

import (
	"math"
	"reflect"
	"testing"

	"github.com/go-text/typesetting/font/cff"
	ot "github.com/go-text/typesetting/font/opentype"
)

func TestFractionalEmBox(t *testing.T) {
	// At 10 pt and 96 dpi the em box spans about 13.33 pixels.
	// The two edges round independently to -2 and 12, 14 pixels apart.
	p := parameters{PrivateHints: cff.PrivateHints{LanguageGroup: 1}, upem: 1000, ppem64: 853, top: 880, bottom: -120}
	b := prepareCF2Blues16(&p, 873)
	if !b.doEmBoxHints || b.emBoxBottomDS != -2<<16 || b.emBoxTopDS != 12<<16 {
		t.Fatalf("unexpected em box edges %+v", b)
	}
}

func TestMaskTransitionAndClosure(t *testing.T) {
	// At 16 ppem and 1024 UPEM, y=80 is 1.25px. The stem snaps to 1px.
	// After a mask change, the closing point must still meet the start.
	seg := func(op ot.SegmentOp, x float32) ot.Segment {
		return ot.Segment{Op: op, Args: [3]ot.SegmentPoint{{X: x, Y: 80}}}
	}
	path := []ot.Segment{seg(ot.SegmentOpMoveTo, 0), seg(ot.SegmentOpLineTo, 64), seg(ot.SegmentOpLineTo, 128), seg(ot.SegmentOpLineTo, 0)}
	raw := append([]ot.Segment(nil), path...)
	hints := cff.GlyphHints{
		HStems: []cff.HorizontalStem{{Y: 80, Width: 64}},
		Masks:  []cff.HintMask{{Segment: 0, Bits: []byte{128}}, {Segment: 1, Counter: true, Bits: []byte{0}}, {Segment: 2, Bits: []byte{0}}},
	}
	for _, size := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1))} {
		apply(path, hints, 1024, size, 0, 0)
		if !reflect.DeepEqual(path, raw) {
			t.Fatal("invalid size changed the path")
		}
	}
	apply(path, cff.GlyphHints{}, 1024, 16, 0, 0)
	if !reflect.DeepEqual(path, raw) {
		t.Fatal("missing hints changed the path")
	}
	apply(path, hints, 1024, 16, 0, 0)
	for i, y := range []float32{64, 64, 80, 64} {
		if p := path[i].Args[0]; p.Y != y || p.X != raw[i].Args[0].X {
			t.Fatalf("unexpected location of point %d %+v", i, p)
		}
	}
}

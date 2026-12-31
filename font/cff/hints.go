// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package cff

import (
	"errors"

	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

// PrivateHints holds the selected CFF1 Private DICT's vertical alignment
// parameters. BlueValues and OtherBlues use the original delta encoding.
type PrivateHints struct {
	BlueValues, OtherBlues         []float64
	BlueScale, BlueShift, BlueFuzz float64
	LanguageGroup                  int
	StdHW                          float64
	StemSnapH                      []float64
}

// HorizontalStem describes a Type 2 horizontal stem in font units.
// Width is signed. The values -20 and -21 denote ghost hints.
type HorizontalStem struct{ Y, Width float64 }

// HintMask applies at the given segment index, including MoveTo segments.
// Bits are ordered most significant first. Counter masks describe groups
// and do not change the set of active stems.
type HintMask struct {
	Segment int
	Bits    []byte
	Counter bool
}

// GlyphHints holds the vertical hints for one CFF1 glyph.
type GlyphHints struct {
	Private PrivateHints
	HStems  []HorizontalStem
	Masks   []HintMask
}

// LoadGlyphWithHints decodes the outline and its hints together. Returned
// slices belong to the caller. LoadGlyph avoids collecting per-glyph hints.
func (f *CFF) LoadGlyphWithHints(glyph tables.GlyphID) ([]ot.Segment, GlyphHints, error) {
	var hints GlyphHints
	segs, _, err := f.loadGlyph(glyph, &hints)
	if err != nil {
		return nil, GlyphHints{}, err
	}
	return segs, hints, nil
}

func (h PrivateHints) clone() PrivateHints {
	h.BlueValues = append([]float64(nil), h.BlueValues...)
	h.OtherBlues = append([]float64(nil), h.OtherBlues...)
	h.StemSnapH = append([]float64(nil), h.StemSnapH...)
	return h
}

func (h *GlyphHints) stems(args []float64) error {
	// The first stem operator may include an optional advance width.
	args = args[len(args)%2:]
	if len(h.HStems)+len(args)/2 > 96 {
		return errors.New("too many CFF stems")
	}
	var y float64
	if n := len(h.HStems); n > 0 {
		prev := h.HStems[n-1]
		y = prev.Y + prev.Width
	}
	for i := 0; i < len(args); i += 2 {
		y += args[i]
		h.HStems = append(h.HStems, HorizontalStem{y, args[i+1]})
		y += args[i+1]
	}
	return nil
}

// SPDX-License-Identifier: FTL
// Derived from freetype-go v0.3.0. See doc.go and FTL.TXT.

package hinting

import (
	"math"
	"sort"
)

const cf2MaxBlueZones = 64

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func hintBitActive(mask []byte, idx int) bool {
	if len(mask) == 0 {
		return true
	}
	byteIdx := idx >> 3
	if byteIdx >= len(mask) {
		return false
	}
	bit := byte(0x80 >> uint(idx&7))
	return mask[byteIdx]&bit != 0
}

const (
	cf2FixedOne     int32 = 1 << 16
	cf2FixedHalf    int32 = 1 << 15
	cf2BoostMax     int32 = 0x7FFF // just under 0.5px per FreeType psblues.c
	cf2EmBoxFracMax int32 = 0x7333 // 0.45px inner-edge snap threshold for CJK em-box stems
)

func cf2DivFix(a, b int32) int32 {
	if b == 0 {
		return 0
	}
	sign := int64(1)
	ua := int64(a)
	if ua < 0 {
		ua = -ua
		sign = -sign
	}
	ub := int64(b)
	if ub < 0 {
		ub = -ub
		sign = -sign
	}
	q := ((ua << 16) + (ub >> 1)) / ub
	if sign < 0 {
		return int32(-q)
	}
	return int32(q)
}

func cf2MulFix(a, b int32) int32 {
	if a == 0 || b == 0 {
		return 0
	}
	sign := int64(1)
	ua := int64(a)
	if ua < 0 {
		ua = -ua
		sign = -sign
	}
	ub := int64(b)
	if ub < 0 {
		ub = -ub
		sign = -sign
	}
	q := (ua*ub + 0x8000) >> 16
	if sign < 0 {
		return int32(-q)
	}
	return int32(q)
}

func cf2FixedRound(x int32) int32 {
	return (x + cf2FixedHalf) &^ 0xFFFF
}

func cf2FixedFloor(x int32) int32 {
	return x &^ 0xFFFF
}

func cf2FixedTo26Dot6(x int32) int32 {
	return x >> 10
}

func cf2ScalePoint16(pt26Dot6FU, scale16 int32) int32 {
	// Input point is in 26.6 font units (FUnits * 64).
	// Convert to 16.16 font units (pt26Dot6FU << 10) and multiply by 16.16 scale.
	return cf2MulFix(pt26Dot6FU<<10, scale16)
}

func cf2ScaleFU16(fu float64, scale16 int32) int32 {
	fu16 := int32(math.Round(fu * 65536.0))
	return cf2MulFix(fu16, scale16)
}

type cf2BlueZone16 struct {
	flatCS      int32
	overshootCS int32
	flatDS      int32
	overshootDS int32
	minCapture  int32
	maxCapture  int32
	isBottom    bool
}

type cf2Blues16 struct {
	zones             []cf2BlueZone16
	suppressOvershoot bool
	doEmBoxHints      bool
	emBoxBottomFU16   int32
	emBoxBottomCS     int32
	emBoxBottomDS     int32
	emBoxTopFU16      int32
	emBoxTopCS        int32
	emBoxTopDS        int32
	blueFuzzCS        int32
	yScale266         int32
}

type cf2Stem16 struct {
	bottomCS16 int32 // unscaled character space (16.16 font units)
	topCS16    int32 // unscaled character space (16.16 font units)
	bottomDS0  int32 // unhinted device space (16.16 pixels)
	topDS0     int32 // unhinted device space (16.16 pixels)
	widthFU    float64
	ghostKind  int8
}

type cf2EdgePair16 struct {
	hasBottom bool
	hasTop    bool
	locked    bool
	bottomCS  int32 // unscaled character space (16.16 font units)
	topCS     int32 // unscaled character space (16.16 font units)
	bottomDS  int32 // hinted device space (16.16 pixels)
	topDS     int32 // hinted device space (16.16 pixels)
}

type cf2HintEdge16 struct {
	cs    int32 // unscaled character space (16.16 font units)
	ds    int32 // hinted device space (16.16 pixels)
	scale int32 // FT_DivFix(ds_next - ds, cs_next - cs)
	isTop bool
}

func prepareCF2Blues16(params *parameters, yScale16 int32) cf2Blues16 {
	blueScale := params.BlueScale
	if blueScale <= 0 {
		blueScale = 0.039625
	}
	blueShiftFU := params.BlueShift
	if blueShiftFU < 0 {
		blueShiftFU = 0
	}
	blueFuzzFU := params.BlueFuzz
	if blueFuzzFU < 0 {
		blueFuzzFU = 0
	}

	scaleFloat := float64(params.ppem64) / (64 * float64(params.upem))
	suppressOvershoot := scaleFloat < blueScale

	doEmBox := params.LanguageGroup == 1 &&
		params.top-params.bottom == params.upem

	boost16 := int32(0)
	if suppressOvershoot && !doEmBox {
		b := 0.6 - 0.6*(scaleFloat/blueScale)
		if b > 0 {
			boost16 = int32(math.Round(b * 65536.0))
			if boost16 > cf2BoostMax {
				boost16 = cf2BoostMax
			}
		}
	}

	blueShiftDS := cf2ScaleFU16(blueShiftFU, yScale16)
	blueFuzzDS := cf2ScaleFU16(blueFuzzFU, yScale16)

	blues := cf2Blues16{
		suppressOvershoot: suppressOvershoot,
		doEmBoxHints:      doEmBox,
		blueFuzzCS:        blueFuzzDS,
		yScale266:         params.scale266,
	}
	if doEmBox {
		blues.emBoxBottomFU16 = params.bottom << 16
		blues.emBoxBottomCS = cf2ScaleFU16(float64(params.bottom), yScale16)
		blues.emBoxBottomDS = cf2FixedRound(blues.emBoxBottomCS)
		blues.emBoxTopFU16 = params.top << 16
		blues.emBoxTopCS = cf2ScaleFU16(float64(params.top), yScale16)
		// At fractional ppem the two edges can have different pixel phases.
		blues.emBoxTopDS = cf2FixedRound(blues.emBoxTopCS)
	}

	appendZones := func(vals []float64, allBottom bool) {
		var cur float64
		for i := 0; i+1 < len(vals) && len(blues.zones) < cf2MaxBlueZones; i += 2 {
			cur += vals[i]
			loFU := cur
			cur += vals[i+1]
			hiFU := cur
			isBottom := allBottom || i == 0
			var flatFU, overFU float64
			if isBottom {
				overFU = loFU
				flatFU = hiFU
			} else {
				flatFU = loFU
				overFU = hiFU
			}
			flatCS := cf2ScaleFU16(flatFU, yScale16)
			overCS := cf2ScaleFU16(overFU, yScale16)
			var flatDS int32
			if flatCS > 0 {
				flatDS = cf2FixedRound(flatCS + boost16)
			} else if flatCS < 0 {
				flatDS = cf2FixedRound(flatCS - boost16)
			} else {
				flatDS = 0
			}
			overDS := flatDS
			if !suppressOvershoot {
				diff := overCS - flatCS
				rounded := cf2FixedRound(diff)
				if rounded == 0 && blueShiftDS > 0 && abs(diff) >= blueShiftDS {
					if diff > 0 {
						rounded = cf2FixedOne
					} else {
						rounded = -cf2FixedOne
					}
				}
				overDS = flatDS + rounded
			}
			loCS, hiCS := flatCS, overCS
			if loCS > hiCS {
				loCS, hiCS = hiCS, loCS
			}
			blues.zones = append(blues.zones, cf2BlueZone16{
				flatCS:      flatCS,
				overshootCS: overCS,
				flatDS:      flatDS,
				overshootDS: overDS,
				minCapture:  loCS - blueFuzzDS,
				maxCapture:  hiCS + blueFuzzDS,
				isBottom:    isBottom,
			})
		}
	}
	appendZones(params.BlueValues, false)
	appendZones(params.OtherBlues, true)
	return blues
}

func (b *cf2Blues16) capture(yCS int32, isBottom bool) (int32, bool) {
	for _, z := range b.zones {
		if z.isBottom != isBottom {
			continue
		}
		if yCS >= z.minCapture && yCS <= z.maxCapture {
			if b.suppressOvershoot {
				return z.flatDS, true
			}
			if abs(yCS-z.flatCS) <= abs(yCS-z.overshootCS) {
				return z.flatDS, true
			}
			return z.overshootDS, true
		}
	}
	return 0, false
}

func (b *cf2Blues16) captureEmBox(bCS, tCS int32, widthFU float64) (bDS, tDS int32, ok bool) {
	if !b.doEmBoxHints {
		return 0, 0, false
	}
	width := tCS - bCS
	// Compute width fraction using FreeType's 26.6 y_scale precision so exact
	// 0.45-pixel stems (e.g. 50 FUnits at 9/29 ppem) stay <= 0x7333.
	var widthFrac int32
	if b.yScale266 > 0 {
		w266 := cf2MulFix(int32(math.Round(widthFU*1024.0)), b.yScale266)
		widthFrac = w266 & 0xFFFF
	} else {
		widthFrac = width & 0xFFFF
	}

	if bCS >= b.emBoxBottomCS-b.blueFuzzCS && bCS <= b.emBoxBottomCS+b.blueFuzzCS {
		if widthFrac <= cf2EmBoxFracMax {
			tDS = b.emBoxBottomDS + cf2FixedFloor(width)
			bDS = tDS - width
		} else {
			bDS = b.emBoxBottomDS
			tDS = bDS + width
		}
		return bDS, tDS, true
	}
	if tCS >= b.emBoxTopCS-b.blueFuzzCS && tCS <= b.emBoxTopCS+b.blueFuzzCS {
		if widthFrac <= cf2EmBoxFracMax {
			bDS = b.emBoxTopDS - cf2FixedFloor(width)
			tDS = bDS + width
		} else {
			tDS = b.emBoxTopDS
			bDS = tDS - width
		}
		return bDS, tDS, true
	}
	return 0, 0, false
}

func buildCF2HintMap16(stems []cf2Stem16, mask []byte, blues *cf2Blues16, yScale16 int32) []cf2HintEdge16 {
	type pendingStem struct {
		ghostKind int8
		bCS       int32
		tCS       int32
		width     int32
	}

	lockedPairs := make([]cf2EdgePair16, 0, len(stems)+2)
	unlocked := make([]pendingStem, 0, len(stems))
	emBoxBotCaptured := false
	emBoxTopCaptured := false

	for i, st := range stems {
		if !hintBitActive(mask, i) {
			continue
		}
		switch st.ghostKind {
		case -21:
			yCS := st.topCS16
			yDS0 := st.topDS0
			if yDS, locked := blues.capture(yDS0, true); locked {
				lockedPairs = append(lockedPairs, cf2EdgePair16{
					hasBottom: true,
					bottomCS:  yCS,
					bottomDS:  yDS,
				})
			} else {
				unlocked = append(unlocked, pendingStem{ghostKind: -21, bCS: yCS})
			}
		case -20:
			yCS := st.bottomCS16
			yDS0 := st.bottomDS0
			if yDS, locked := blues.capture(yDS0, false); locked {
				lockedPairs = append(lockedPairs, cf2EdgePair16{
					hasTop: true,
					topCS:  yCS,
					topDS:  yDS,
				})
			} else {
				unlocked = append(unlocked, pendingStem{ghostKind: -20, tCS: yCS})
			}
		default:
			bCS := st.bottomCS16
			tCS := st.topCS16
			bDS0 := st.bottomDS0
			tDS0 := st.topDS0
			if tCS < bCS {
				bCS, tCS = tCS, bCS
				bDS0, tDS0 = tDS0, bDS0
			}
			width := tDS0 - bDS0

			bDS, bLocked := blues.capture(bDS0, true)
			tDS, tLocked := blues.capture(tDS0, false)

			if !bLocked && !tLocked {
				if eb, et, ok := blues.captureEmBox(bDS0, tDS0, st.widthFU); ok {
					bDS, tDS = eb, et
					bLocked, tLocked = true, true
					if bDS0 >= blues.emBoxBottomCS-blues.blueFuzzCS && bDS0 <= blues.emBoxBottomCS+blues.blueFuzzCS {
						emBoxBotCaptured = true
					}
					if tDS0 >= blues.emBoxTopCS-blues.blueFuzzCS && tDS0 <= blues.emBoxTopCS+blues.blueFuzzCS {
						emBoxTopCaptured = true
					}
				}
			}

			if bLocked || tLocked {
				switch {
				case bLocked && tLocked:
				case bLocked:
					tDS = bDS + width
				case tLocked:
					bDS = tDS - width
				}
				lockedPairs = append(lockedPairs, cf2EdgePair16{
					hasBottom: true,
					hasTop:    true,
					bottomCS:  bCS,
					topCS:     tCS,
					bottomDS:  bDS,
					topDS:     tDS,
				})
			} else {
				unlocked = append(unlocked, pendingStem{
					bCS:   bCS,
					tCS:   tCS,
					width: width,
				})
			}
		}
	}

	// For CJK LanguageGroup=1 fonts with em-box hints (FreeType psblues.c /
	// pshints.c cf2_hintmap_build), insert virtual em-box boundary edges offset
	// outward by 0.5px so interior stems and overhang points scale cleanly across
	// the (ppem + 1)-pixel em-box envelope unless a real stem already locks that
	// em-box boundary.
	if blues.doEmBoxHints {
		if !emBoxBotCaptured {
			lockedPairs = append(lockedPairs, cf2EdgePair16{
				hasBottom: true,
				locked:    true,
				bottomCS:  blues.emBoxBottomFU16,
				bottomDS:  blues.emBoxBottomDS - cf2FixedHalf,
			})
		}
		if !emBoxTopCaptured {
			lockedPairs = append(lockedPairs, cf2EdgePair16{
				hasTop: true,
				locked: true,
				topCS:  blues.emBoxTopFU16,
				topDS:  blues.emBoxTopDS + cf2FixedHalf,
			})
		}
	}
	for i := range lockedPairs {
		lockedPairs[i].locked = true
	}

	// Pass 1: build the locked-only reference hintmap. For non-CJK fonts, if
	// every locked edge lies strictly above the baseline (cs > 0), anchor the
	// origin (0 -> 0) in the reference map so a top blue zone's boost never
	// drags unrelated descender stems (e.g. '[', ']', 'j', 'y', '@') upward.
	lockedEdges := assembleCF2HintEdges16(lockedPairs, yScale16)
	refEdges := lockedEdges
	if !blues.doEmBoxHints && len(lockedEdges) > 0 && lockedEdges[0].cs > 0 {
		withOrigin := make([]cf2EdgePair16, 0, len(lockedPairs)+1)
		withOrigin = append(withOrigin, cf2EdgePair16{
			hasBottom: true,
			bottomCS:  0,
			bottomDS:  0,
		})
		withOrigin = append(withOrigin, lockedPairs...)
		refEdges = assembleCF2HintEdges16(withOrigin, yScale16)
	}

	// Pass 2: map each remaining non-locked stem through the reference hintmap
	// (including extrapolation above/below locked edges, matching FreeType's
	// cf2_hintmap_insertHint), snap to the pixel grid with minimal movement,
	// and assemble the final hintmap.
	if len(unlocked) > 0 {
		allPairs := make([]cf2EdgePair16, len(lockedPairs), len(lockedPairs)+len(unlocked))
		copy(allPairs, lockedPairs)
		for _, u := range unlocked {
			switch u.ghostKind {
			case -21:
				mapped := mapCF2Coord16(u.bCS, refEdges, yScale16)
				allPairs = append(allPairs, cf2EdgePair16{
					hasBottom: true,
					bottomCS:  u.bCS,
					bottomDS:  cf2FixedRound(mapped),
				})
			case -20:
				mapped := mapCF2Coord16(u.tCS, refEdges, yScale16)
				allPairs = append(allPairs, cf2EdgePair16{
					hasTop: true,
					topCS:  u.tCS,
					topDS:  cf2FixedRound(mapped),
				})
			default:
				// Map the stem midpoint through the reference hintmap (matching
				// FreeType pshints.c cf2_hintmap_insertHint) so wide stems stay
				// centered inside stretched CJK/Latin blue-zone envelopes.
				csMid := u.bCS + ((u.tCS - u.bCS) >> 1)
				dsMid := mapCF2Coord16(csMid, refEdges, yScale16)
				bMapped := dsMid - (u.width >> 1)
				tMapped := bMapped + u.width
				bRound := cf2FixedRound(bMapped)
				tRound := cf2FixedRound(tMapped)
				var bDS, tDS int32
				if abs(bRound-bMapped) <= abs(tRound-tMapped) {
					bDS = bRound
					tDS = bDS + u.width
				} else {
					tDS = tRound
					bDS = tDS - u.width
				}
				allPairs = append(allPairs, cf2EdgePair16{
					hasBottom: true,
					hasTop:    true,
					bottomCS:  u.bCS,
					topCS:     u.tCS,
					bottomDS:  bDS,
					topDS:     tDS,
				})
			}
		}
		return assembleCF2HintEdges16(allPairs, yScale16)
	}

	return lockedEdges
}

func cf2EdgePairMinCS(p cf2EdgePair16) int32 {
	if p.hasBottom {
		return p.bottomCS
	}
	return p.topCS
}

func assembleCF2HintEdges16(pairs []cf2EdgePair16, yScale16 int32) []cf2HintEdge16 {
	if len(pairs) == 0 {
		return nil
	}
	sorted := make([]cf2EdgePair16, len(pairs))
	copy(sorted, pairs)
	sort.SliceStable(sorted, func(i, j int) bool {
		return cf2EdgePairMinCS(sorted[i]) < cf2EdgePairMinCS(sorted[j])
	})

	edges := make([]cf2HintEdge16, 0, len(sorted)*2)
	for idx, p := range sorted {
		minCS := cf2EdgePairMinCS(p)
		if len(edges) > 0 && minCS <= edges[len(edges)-1].cs {
			continue
		}
		if p.hasBottom && p.hasTop && p.topCS > p.bottomCS {
			bDS := p.bottomDS
			tDS := p.topDS
			// Enforce minimum 0.5-pixel counter separation above a preceding
			// stem's top edge (matching FreeType pshints.c cf2_hintmap_insertHint)
			// so adjacent stems don't collapse across the same pixel boundary.
			if len(edges) > 0 && edges[len(edges)-1].isTop && bDS < edges[len(edges)-1].ds+cf2FixedHalf && !p.locked {
				minB := cf2FixedFloor(edges[len(edges)-1].ds) + cf2FixedOne
				if minB < edges[len(edges)-1].ds+cf2FixedHalf {
					minB += cf2FixedOne
				}
				shift := minB - bDS
				canShift := true
				if idx+1 < len(sorted) && sorted[idx+1].locked {
					nextDS := sorted[idx+1].bottomDS
					if !sorted[idx+1].hasBottom {
						nextDS = sorted[idx+1].topDS
					}
					if tDS+shift > nextDS {
						canShift = false
					}
				}
				if canShift {
					bDS += shift
					tDS += shift
				}
			}
			if len(edges) > 0 && bDS < edges[len(edges)-1].ds {
				bDS = edges[len(edges)-1].ds
			}
			edges = append(edges, cf2HintEdge16{cs: p.bottomCS, ds: bDS, isTop: false})
			if tDS < bDS {
				tDS = bDS
			}
			edges = append(edges, cf2HintEdge16{cs: p.topCS, ds: tDS, isTop: true})
			continue
		}
		if p.hasBottom {
			bDS := p.bottomDS
			if len(edges) > 0 && bDS < edges[len(edges)-1].ds {
				bDS = edges[len(edges)-1].ds
			}
			edges = append(edges, cf2HintEdge16{cs: p.bottomCS, ds: bDS, isTop: false})
		}
		if p.hasTop && (!p.hasBottom || p.topCS > p.bottomCS) {
			tDS := p.topDS
			if len(edges) > 0 && tDS < edges[len(edges)-1].ds {
				tDS = edges[len(edges)-1].ds
			}
			edges = append(edges, cf2HintEdge16{cs: p.topCS, ds: tDS, isTop: true})
		}
	}

	for i := 0; i+1 < len(edges); i++ {
		dcs := edges[i+1].cs - edges[i].cs
		if dcs != 0 {
			edges[i].scale = cf2DivFix(edges[i+1].ds-edges[i].ds, dcs)
		} else {
			edges[i].scale = yScale16
		}
	}
	return edges
}

func mapCF2Coord16(y int32, edges []cf2HintEdge16, yScale16 int32) int32 {
	if len(edges) == 0 {
		return cf2MulFix(y, yScale16)
	}
	last := len(edges) - 1
	if y <= edges[0].cs {
		return edges[0].ds + cf2MulFix(y-edges[0].cs, yScale16)
	}
	if y >= edges[last].cs {
		return edges[last].ds + cf2MulFix(y-edges[last].cs, yScale16)
	}
	lo, hi := 0, last
	for lo+1 < hi {
		mid := (lo + hi) >> 1
		if edges[mid].cs <= y {
			lo = mid
		} else {
			hi = mid
		}
	}
	return edges[lo].ds + cf2MulFix(y-edges[lo].cs, edges[lo].scale)
}

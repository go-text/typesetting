package font

// Each block has one validity bit per glyph. Keep the bits together so a
// ppem or variation change can invalidate the cache without visiting blocks.
const extentsBlockSize = 64

type extentsCache struct {
	blocks []*[extentsBlockSize]GlyphExtents
	valid  []uint64
}

func (ec *extentsCache) get(gid GID) (GlyphExtents, bool) {
	block, bit := gid/extentsBlockSize, gid%extentsBlockSize
	if uint(block) >= uint(len(ec.valid)) || ec.valid[block]&(1<<bit) == 0 {
		return GlyphExtents{}, false
	}
	return ec.blocks[block][bit], true
}

func (ec *extentsCache) set(gid GID, extents GlyphExtents, nGlyphs int) {
	if uint(gid) >= uint(nGlyphs) {
		return
	}
	// Some faces only need advances. Others may use a small part of a large font.
	if ec.blocks == nil {
		n := (nGlyphs + extentsBlockSize - 1) / extentsBlockSize
		ec.blocks = make([]*[extentsBlockSize]GlyphExtents, n)
		ec.valid = make([]uint64, n)
	}
	block, bit := gid/extentsBlockSize, gid%extentsBlockSize
	if ec.blocks[block] == nil {
		ec.blocks[block] = new([extentsBlockSize]GlyphExtents)
	}
	ec.blocks[block][bit] = extents
	ec.valid[block] |= 1 << bit
}

func (ec *extentsCache) reset() {
	clear(ec.valid)
}

func (f *Face) GlyphExtents(glyph GID) (GlyphExtents, bool) {
	if e, ok := f.extentsCache.get(glyph); ok {
		return e, ok
	}
	e, ok := f.glyphExtentsRaw(glyph)
	if ok {
		f.extentsCache.set(glyph, e, f.nGlyphs)
	}
	return e, ok
}

// advanceCache stores one direction of advances of variable fonts
// without HVAR/VVAR tables. Computing one resolves the full glyph
// outline. The horizontal and vertical caches are separate slices,
// since most fonts are never asked for vertical advances.
// Advances are never negative, so -1 marks an empty entry.
type advanceCache []float32

func newAdvanceCache(nGlyphs int) advanceCache {
	ac := make(advanceCache, nGlyphs)
	ac.reset()
	return ac
}

func (ac advanceCache) get(gid gID) (float32, bool) {
	if int(gid) >= len(ac) {
		return 0, false
	}
	adv := ac[gid]
	return adv, adv >= 0
}

func (ac advanceCache) set(gid gID, advance float32) {
	if int(gid) >= len(ac) {
		return
	}
	ac[gid] = advance
}

func (ac advanceCache) reset() {
	for i := range ac {
		ac[i] = -1
	}
}

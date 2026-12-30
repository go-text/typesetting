package fontscan

import (
	"encoding/binary"
	"hash/maphash"
	"slices"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/internal/lru"
	"github.com/go-text/typesetting/language"
)

// queryKey identifies a query and a script in a [queryCache].
type queryKey struct {
	familiesHash uint64
	s            language.Script
	aspect       font.Aspect
}

// runeKey identifies a rune resolved for a query and a script.
type runeKey struct {
	queryKey
	r rune
}

// familiesSeed is the seed of the hashes of families.
var familiesSeed = maphash.MakeSeed()

func newQueryKey(q Query, s language.Script) queryKey {
	var h maphash.Hash
	h.SetSeed(familiesSeed)
	var length [8]byte
	for _, s := range q.Families {
		binary.LittleEndian.PutUint64(length[:], uint64(len(s)))
		h.Write(length[:])
		h.WriteString(s)
	}
	return queryKey{
		familiesHash: h.Sum64(),
		s:            s,
		aspect:       q.Aspect,
	}
}

// queryCache is a least-recently-used cache for values depending on a query.
// As the families of a query can only be hashed in the keys K, they are also
// stored with the values, to detect hash collisions.
type queryCache[K comparable, V any] struct {
	lru.Cache[K, queryEntry[V]]
}

type queryEntry[V any] struct {
	families []string // a copy of the query families
	v        V
}

// Get fetches the value associated with the given key and query, if any.
func (c *queryCache[K, V]) Get(k K, q Query) (v V, ok bool) {
	e, ok := c.Cache.Get(k)
	if !ok || !slices.Equal(e.families, q.Families) {
		return v, false
	}
	return e.v, true
}

// Put inserts the given value with the given key and query, evicting old
// cache entries if necessary. The families are copied, as the caller may
// change them in place.
func (c *queryCache[K, V]) Put(k K, q Query, v V) {
	c.Cache.Put(k, queryEntry[V]{families: slices.Clone(q.Families), v: v})
}

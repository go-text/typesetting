package fontscan

import "testing"

func TestQueryCacheCollision(t *testing.T) {
	var c queryCache[queryKey, int]
	c.MaxSize = 1
	first, second := Query{Families: []string{"ab", "c"}}, Query{Families: []string{"a", "bc"}}
	key := newQueryKey(first, 0)
	if key == newQueryKey(second, 0) {
		t.Fatal("family boundaries omitted from hash")
	}
	// Even a genuine hash collision must replace the old entry.
	for i := 0; i < 100; i++ {
		q := first
		if i%2 != 0 {
			q = second
		}
		c.Put(key, q, i)
		if v, ok := c.Get(key, q); !ok || v != i {
			t.Fatal("replacement was not cached")
		}
		if c.Len() != 1 {
			t.Fatal("replaced cache entry retained")
		}
	}
	if _, ok := c.Get(key, first); ok {
		t.Fatal("hash collision returned the wrong families")
	}
	c.Put(newQueryKey(Query{}, 0), Query{}, 0)
	if _, ok := c.Get(key, second); ok {
		t.Fatal("replaced entry was not evicted")
	}
}

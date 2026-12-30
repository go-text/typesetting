// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

package lru

import (
	"math/rand"
	"slices"
	"testing"
)

// keys returns the keys of the cache, from the least to the most recently
// used, checking that the list is consistent with the map.
func keys(t *testing.T, c *Cache[int, int]) []int {
	t.Helper()
	var out []int
	if c.m != nil {
		for e := c.tail.next; e != c.head; e = e.next {
			if c.m[e.key] != e || e.next.prev != e || e.prev.next != e {
				t.Fatalf("inconsistent entry for key %d", e.key)
			}
			out = append(out, e.key)
		}
	}
	if len(out) != c.Len() {
		t.Fatalf("got %d elements in the list, %d in the map", len(out), c.Len())
	}
	return out
}

// TestCache compares the cache to a slice ordered by last use,
// for a random sequence of operations.
func TestCache(t *testing.T) {
	type pair struct{ key, value int }
	var (
		c        Cache[int, int]
		expected []pair
	)
	index := func(key int) int {
		return slices.IndexFunc(expected, func(p pair) bool { return p.key == key })
	}

	rng := rand.New(rand.NewSource(1))
	for step := 0; step < 10_000; step++ {
		key := rng.Intn(12)
		switch op := rng.Intn(100); {
		case op == 0:
			c.Clear()
			expected = nil
		case op < 5: // applied by the next Put
			c.MaxSize = rng.Intn(10) - 1
		case op < 50:
			value, ok := c.Get(key)
			i := index(key)
			if ok != (i != -1) {
				t.Fatalf("step %d: key %d: got %v", step, key, ok)
			}
			if ok {
				p := expected[i]
				if value != p.value {
					t.Fatalf("step %d: key %d: got %d, expected %d", step, key, value, p.value)
				}
				expected = append(slices.Delete(expected, i, i+1), p)
			}
		default:
			c.Put(key, step)
			if i := index(key); i != -1 {
				expected = slices.Delete(expected, i, i+1)
			}
			expected = append(expected, pair{key, step})
			if excess := len(expected) - max(c.MaxSize, 0); excess > 0 {
				expected = slices.Delete(expected, 0, excess)
			}
		}

		got := keys(t, &c)
		if !slices.EqualFunc(got, expected, func(key int, p pair) bool { return key == p.key }) {
			t.Fatalf("step %d: got keys %v, expected %v", step, got, expected)
		}
	}
}

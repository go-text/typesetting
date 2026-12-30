// SPDX-License-Identifier: Unlicense OR BSD-3-Clause

// Package lru provides the least-recently-used cache
// shared by the other packages.
package lru

// entry holds a single key-value pair of a [Cache].
type entry[K comparable, V any] struct {
	next, prev *entry[K, V]
	key        K
	value      V
}

// Cache is a least-recently-used cache. It uses a doubly-linked list to track
// how recently elements have been used and a map to store element data for
// quick access.
//
// The zero value is an empty cache, which is ready to use once MaxSize is set.
// It is not safe for concurrent use.
type Cache[K comparable, V any] struct {
	// This implementation is derived from the one here under the terms of the UNLICENSE:
	//
	// https://git.sr.ht/~eliasnaur/gio/tree/e768fe347a732056031100f2c66987d6db258ea4/item/text/lru.go
	m          map[K]*entry[K, V]
	head, tail *entry[K, V]

	// MaxSize is the number of elements to keep. Nothing is kept if it is zero
	// or negative. When it is reduced, the excess elements are evicted by the
	// next call to [Cache.Put].
	MaxSize int
}

// Len returns the number of elements in the cache.
func (c *Cache[K, V]) Len() int { return len(c.m) }

// Clear removes all the elements, keeping MaxSize.
func (c *Cache[K, V]) Clear() { c.m, c.head, c.tail = nil, nil, nil }

// Get fetches the value associated with the given key, if any,
// and marks it as the most recently used.
func (c *Cache[K, V]) Get(key K) (value V, ok bool) {
	e, ok := c.m[key]
	if !ok {
		return value, false
	}
	c.remove(e)
	c.insert(e)
	return e.value, true
}

// Put inserts the given value with the given key, replacing the previous
// value for this key, if any, and evicting old elements if necessary.
func (c *Cache[K, V]) Put(key K, value V) {
	if c.m == nil {
		c.m = make(map[K]*entry[K, V])
		c.head = new(entry[K, V])
		c.tail = new(entry[K, V])
		c.head.prev = c.tail
		c.tail.next = c.head
	}

	if previous, ok := c.m[key]; ok {
		c.remove(previous)
	}
	e := &entry[K, V]{key: key, value: value}
	c.m[key] = e
	c.insert(e)

	for len(c.m) > max(c.MaxSize, 0) {
		oldest := c.tail.next
		c.remove(oldest)
		delete(c.m, oldest.key)
	}
}

// remove cuts e out of the linked list.
func (c *Cache[K, V]) remove(e *entry[K, V]) {
	e.next.prev = e.prev
	e.prev.next = e.next
}

// insert adds e to the linked list, as the most recently used.
func (c *Cache[K, V]) insert(e *entry[K, V]) {
	e.next = c.head
	e.prev = c.head.prev
	e.prev.next = e
	e.next.prev = e
}

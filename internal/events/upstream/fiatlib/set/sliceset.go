// Derived from fiatjaf.com/lib v0.3.7 (Unlicense). ADR-021 documents the
// concurrency patch: locked mutations/reads and detached iteration snapshots.
package set

import (
	"slices"
	"sync"

	"golang.org/x/exp/constraints"
)

type SliceSet[A constraints.Ordered] struct {
	mu    sync.RWMutex
	items []A
}

func NewSliceSet[A constraints.Ordered](items ...A) Set[A] {
	items = slices.Clone(items)
	slices.Sort(items)
	items = slices.Compact(items)
	return &SliceSet[A]{items: items}
}

func NewEmptySliceSetReusing[A constraints.Ordered](items []A) Set[A] {
	return &SliceSet[A]{items: items[:0]}
}

func (s *SliceSet[A]) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = s.items[:0]
}

func (s *SliceSet[A]) Add(items ...A) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range items {
		idx, exists := slices.BinarySearch(s.items, a)
		if exists {
			continue
		}
		s.items = append(s.items, a)
		copy(s.items[idx+1:], s.items[idx:])
		s.items[idx] = a
	}
}

func (s *SliceSet[A]) Has(item A) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, exists := slices.BinarySearch(s.items, item)
	return exists
}

func (s *SliceSet[V]) Intersection(other Set[V]) Set[V] {
	inter := NewSliceSet[V]()
	for _, item := range s.Slice() {
		if other.Has(item) {
			inter.Add(item)
		}
	}
	return inter
}

func (s *SliceSet[V]) Union(other Set[V]) Set[V] {
	union := NewSliceSet(s.Slice()...)
	union.Add(other.Slice()...)
	return union
}

func (s *SliceSet[V]) Difference(other Set[V]) Set[V] {
	diff := NewSliceSet[V]()
	for _, item := range s.Slice() {
		if !other.Has(item) {
			diff.Add(item)
		}
	}
	return diff
}

func (s *SliceSet[A]) Remove(items ...A) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range items {
		idx, exists := slices.BinarySearch(s.items, a)
		if !exists {
			continue
		}
		copy(s.items[idx:], s.items[idx+1:])
		s.items = s.items[:len(s.items)-1]
	}
}

func (s *SliceSet[A]) Slice() []A {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.items)
}

func (s *SliceSet[A]) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.items)
}

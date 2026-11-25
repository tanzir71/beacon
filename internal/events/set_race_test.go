package events

import (
	"slices"
	"sync"
	"testing"

	"fiatjaf.com/lib/set"
)

func TestKhatruSliceSetConcurrentSnapshots(t *testing.T) {
	input := []int{3, 1, 2, 2}
	shared := set.NewSliceSet(input...)
	input[0] = 999
	if !slices.Equal(shared.Slice(), []int{1, 2, 3}) {
		t.Fatal("set retained caller-owned constructor storage")
	}
	snapshot := shared.Slice()
	snapshot[0] = 999
	if shared.Has(999) {
		t.Fatal("set exposed mutable dispatch backing storage")
	}
	other := set.NewSliceSet(2, 4)
	if !slices.Equal(shared.Intersection(other).Slice(), []int{2}) || !slices.Equal(shared.Union(other).Slice(), []int{1, 2, 3, 4}) || !slices.Equal(shared.Difference(other).Slice(), []int{1, 3}) {
		t.Fatal("set algebra changed")
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 1000 {
			shared.Add(i % 32)
			shared.Remove((i + 7) % 32)
			if i%100 == 0 {
				shared.Reset()
			}
		}
	})
	for range 4 {
		wg.Go(func() {
			for range 1000 {
				if values := shared.Slice(); !slices.IsSorted(values) || len(slices.Compact(values)) != len(values) {
					t.Error("torn/duplicate dispatch snapshot")
				}
				_ = shared.Has(1)
				_ = shared.Len()
				_ = shared.Intersection(shared)
				_ = shared.Union(shared)
				_ = shared.Difference(shared)
			}
		})
	}
	wg.Wait()
}

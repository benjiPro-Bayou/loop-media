package feed

import (
	"slices"
	"testing"
)

func TestSlots(t *testing.T) {
	for n, want := range map[int]int{0: 0, 8: 0, 9: 1, 16: 1, 17: 2, 20: 2, 50: 6} {
		if got := slotsFor(n); got != want {
			t.Fatalf("slotsFor(%d) = %d, want %d", n, got, want)
		}
		got := 0
		for i := range n {
			if isSlot(i, n) {
				got++
			}
		}
		if got != want {
			t.Fatalf("isSlot count for %d = %d, want %d", n, got, want)
		}
	}
}

func TestHashtags(t *testing.T) {
	got := hashtags("Sunset #Beach walk #dogs_of_loop, #éclair!#two")
	want := []string{"beach", "dogs_of_loop", "éclair", "two"}
	if !slices.Equal(got, want) {
		t.Fatalf("hashtags = %q, want %q", got, want)
	}
}

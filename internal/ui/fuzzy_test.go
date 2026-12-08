package ui

import (
	"slices"
	"testing"
)

func TestFuzzyMatch(t *testing.T) {
	tests := []struct {
		query, s string
		ok       bool
		pos      []int
	}{
		{"", "Stash", true, nil},
		{"sta", "Stash", true, []int{0, 1, 2}},
		{"STA", "stash", true, []int{0, 1, 2}},
		{"nb", "New branch", true, []int{0, 4}},
		// The later, consecutive run beats the leftmost scattered runes.
		{"ran", "brxaxn bran", true, []int{8, 9, 10}},
		{"ñu", "Ñandú ñu", true, []int{6, 7}},
		{"zz", "Stash", false, nil},
		{"hs", "Stash", false, nil},
		{"stashes", "Stash", false, nil},
		{"a", "", false, nil},
	}
	for _, tt := range tests {
		score, pos, ok := fuzzyMatch(tt.query, tt.s)
		if ok != tt.ok || !slices.Equal(pos, tt.pos) {
			t.Errorf("fuzzyMatch(%q, %q) = %v, %v; want %v, %v", tt.query, tt.s, pos, ok, tt.pos, tt.ok)
		}
		if tt.query == "" && score != 0 {
			t.Errorf("empty query scored %d", score)
		}
	}
}

func TestFuzzyScore(t *testing.T) {
	for _, tt := range []struct{ query, better, worse string }{
		{"st", "Stash", "Set upstream"},
		{"nb", "New branch", "Unblock"},
		{"push", "Push", "Pull and publish"},
	} {
		high, _, ok1 := fuzzyMatch(tt.query, tt.better)
		low, _, ok2 := fuzzyMatch(tt.query, tt.worse)
		if !ok1 || ok2 && high <= low {
			t.Errorf("%q: %q (%d) should beat %q (%d)", tt.query, tt.better, high, tt.worse, low)
		}
	}
}

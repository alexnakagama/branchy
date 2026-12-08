package ui

import (
	"slices"
	"unicode"
)

// Points of one matched rune and the bonuses on top of it.
const (
	fuzzyHit         = 1
	fuzzyConsecutive = 5
	fuzzyWordStart   = 8
)

// fuzzyMatch reports whether the runes of query appear in s in order, ignoring
// case. Of all the ways they do, it scores the best one: runs of consecutive
// runes and starts of words count more. pos are the matched rune indices of s,
// ascending. An empty query matches everything with score 0.
func fuzzyMatch(query, s string) (score int, pos []int, ok bool) {
	q, r := []rune(query), []rune(s)
	if len(q) == 0 {
		return 0, nil, true
	}
	if len(q) > len(r) {
		return 0, nil, false
	}
	const none = -1
	// best[i][j] is the score of q[:i+1] with q[i] matched at r[j], and
	// from[i][j] where q[i-1] was matched then.
	best, from := make([][]int, len(q)), make([][]int, len(q))
	for i := range q {
		best[i], from[i] = make([]int, len(r)), make([]int, len(r))
		want := unicode.ToLower(q[i])
		far := none // the best end of q[:i] at least two runes back
		for j := range r {
			best[i][j] = none
			if i > 0 && j >= 2 && best[i-1][j-2] != none && (far == none || best[i-1][j-2] > best[i-1][far]) {
				far = j - 2
			}
			if unicode.ToLower(r[j]) != want {
				continue
			}
			points := fuzzyHit
			if wordStart(r, j) {
				points += fuzzyWordStart
			}
			if i == 0 {
				best[i][j] = points
				continue
			}
			if far != none {
				best[i][j], from[i][j] = best[i-1][far]+points, far
			}
			if j > 0 && best[i-1][j-1] != none {
				if v := best[i-1][j-1] + points + fuzzyConsecutive; v > best[i][j] {
					best[i][j], from[i][j] = v, j-1
				}
			}
		}
	}
	last := len(q) - 1
	end := none
	for j, v := range best[last] {
		if v != none && (end == none || v > best[last][end]) {
			end = j
		}
	}
	if end == none {
		return 0, nil, false
	}
	score = best[last][end]
	pos = make([]int, 0, len(q))
	for i, j := last, end; i >= 0; i, j = i-1, from[i][j] {
		pos = append(pos, j)
	}
	slices.Reverse(pos)
	return score, pos, true
}

// wordStart reports whether r[i] begins a word.
func wordStart(r []rune, i int) bool {
	return i == 0 || !unicode.IsLetter(r[i-1]) && !unicode.IsDigit(r[i-1])
}

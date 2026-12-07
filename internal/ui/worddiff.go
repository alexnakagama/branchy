package ui

import (
	"unicode"
	"unicode/utf8"
)

// Intraline highlights: which words of a removed line changed in the added line
// paired with it.

const (
	// maxDiffTokens bounds the quadratic comparison; longer lines (minified
	// files) are tinted without highlights.
	maxDiffTokens = 200
	// maxChangedPercent: above this share of changed words the two lines are
	// different lines, and highlighting nearly all of both is only noise.
	maxChangedPercent = 60
)

// span is a half-open byte range of a line.
type span struct{ start, end int }

type token struct {
	span
	space bool
}

// tokenize splits s into words, runs of spaces and single punctuation runes.
// ok is false when there are more than maxDiffTokens of them.
func tokenize(s string) (toks []token, ok bool) {
	for i := 0; i < len(s); {
		if len(toks) == maxDiffTokens {
			return nil, false
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		j := i + n
		class := runeClass(r)
		if class != classPunct {
			for j < len(s) {
				r2, n2 := utf8.DecodeRuneInString(s[j:])
				if runeClass(r2) != class {
					break
				}
				j += n2
			}
		}
		toks = append(toks, token{span{i, j}, class == classSpace})
		i = j
	}
	return toks, true
}

const (
	classPunct = iota
	classWord
	classSpace
)

func runeClass(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return classSpace
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
		return classWord
	}
	return classPunct
}

// wordDiff returns the changed ranges of an old and a new line, by the longest
// common subsequence of their tokens. Both are nil when highlighting would not
// help: a line too long, or too much of either line changed.
func wordDiff(a, b string) (aSpans, bSpans []span) {
	at, aok := tokenize(a)
	bt, bok := tokenize(b)
	if !aok || !bok {
		return nil, nil
	}
	same := func(i, j int) bool { return a[at[i].start:at[i].end] == b[bt[j].start:bt[j].end] }

	// Most edits are small: only the middle needs the table.
	lo := 0
	for lo < len(at) && lo < len(bt) && same(lo, lo) {
		lo++
	}
	ae, be := len(at), len(bt)
	for ae > lo && be > lo && same(ae-1, be-1) {
		ae--
		be--
	}
	n, m := ae-lo, be-lo
	// lcs[i*w+j] is the LCS length of at[lo+i:ae] and bt[lo+j:be].
	w := m + 1
	lcs := make([]uint16, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if same(lo+i, lo+j) {
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			} else {
				lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
			}
		}
	}
	aKept, bKept := make([]bool, len(at)), make([]bool, len(bt))
	for i := range lo {
		aKept[i], bKept[i] = true, true
	}
	for i := range len(at) - ae {
		aKept[ae+i], bKept[be+i] = true, true
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case same(lo+i, lo+j):
			aKept[lo+i], bKept[lo+j] = true, true
			i++
			j++
		case lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
			i++
		default:
			j++
		}
	}
	if tooDifferent(at, aKept) || tooDifferent(bt, bKept) {
		return nil, nil
	}
	return changedSpans(at, aKept), changedSpans(bt, bKept)
}

// tooDifferent reports whether more than maxChangedPercent of the words and
// punctuation changed. Spaces don't count: any two lines share them.
func tooDifferent(toks []token, kept []bool) bool {
	total, changed := 0, 0
	for i, t := range toks {
		if t.space {
			continue
		}
		total++
		if !kept[i] {
			changed++
		}
	}
	return changed*100 > total*maxChangedPercent
}

// changedSpans joins neighbouring changed tokens into ranges.
func changedSpans(toks []token, kept []bool) []span {
	var out []span
	for i, t := range toks {
		if kept[i] {
			continue
		}
		if n := len(out); n > 0 && out[n-1].end == t.start {
			out[n-1].end = t.end
			continue
		}
		out = append(out, t.span)
	}
	return out
}

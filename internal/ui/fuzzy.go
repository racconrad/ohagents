package ui

import (
	"strings"
	"unicode"
)

const (
	fuzzyMaxRunes = 96 // longer text is matched on its head only; labels are short by nature
	scoreChar     = 16
	scoreStart    = 24
	scoreBoundary = 16
	scoreRun      = 18
	maxGapPenalty = 8
)

func lowerRunes(s string) []rune {
	r := []rune(s)
	for i, c := range r {
		r[i] = unicode.ToLower(c)
	}
	return r
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// fuzzyMatch reports whether query is a case-insensitive subsequence of text. A higher score is a
// better match: prefixes, word starts and contiguous runs win. pos holds the matched rune indexes.
func fuzzyMatch(query, text string) (score int, pos []int, ok bool) {
	q := lowerRunes(query)
	if len(q) == 0 {
		return 0, nil, true
	}
	t := []rune(text)
	if len(t) > fuzzyMaxRunes {
		t = t[:fuzzyMaxRunes]
	}
	tl := make([]rune, len(t))
	for i, c := range t {
		tl[i] = unicode.ToLower(c)
	}
	next := 0
	for _, c := range tl {
		if next < len(q) && c == q[next] {
			next++
		}
	}
	if next < len(q) {
		return 0, nil, false
	}
	lead := 0 // leading punctuation such as "/" or "@" is not part of the word
	for lead < len(t) && !isWordRune(t[lead]) {
		lead++
	}
	charScore := func(j int) int {
		s := scoreChar
		switch {
		case j == lead:
			s += scoreStart + scoreBoundary
		case j == 0 || !isWordRune(t[j-1]) || (unicode.IsLower(t[j-1]) && unicode.IsUpper(t[j])):
			s += scoreBoundary
		}
		return s
	}
	const none = -1 << 30
	n := len(t)
	dp := make([][]int, len(q))
	from := make([][]int, len(q))
	for i := range q {
		dp[i], from[i] = make([]int, n), make([]int, n)
		for j := range n {
			dp[i][j], from[i][j] = none, -1
			if tl[j] != q[i] {
				continue
			}
			if i == 0 {
				dp[i][j] = charScore(j) - min(j, 12)
				continue
			}
			for k := 0; k < j; k++ {
				if dp[i-1][k] == none {
					continue
				}
				bonus := scoreRun
				if j != k+1 {
					bonus = -min(j-k-1, maxGapPenalty)
				}
				if s := dp[i-1][k] + bonus + charScore(j); s > dp[i][j] {
					dp[i][j], from[i][j] = s, k
				}
			}
		}
	}
	last, best := -1, none
	for j := range n {
		if dp[len(q)-1][j] > best {
			best, last = dp[len(q)-1][j], j
		}
	}
	if last < 0 {
		return 0, nil, false
	}
	pos = make([]int, len(q))
	for i, j := len(q)-1, last; i >= 0; i-- {
		pos[i], j = j, from[i][j]
	}
	return best - n/4, pos, true
}

// substringPos finds word in text, case-insensitively, as rune indexes.
func substringPos(word, text string) []int {
	w, t := lowerRunes(word), lowerRunes(text)
	for i := 0; i+len(w) <= len(t); i++ {
		k := 0
		for k < len(w) && t[i+k] == w[k] {
			k++
		}
		if k == len(w) {
			pos := make([]int, len(w))
			for k := range w {
				pos[k] = i + k
			}
			return pos
		}
	}
	return nil
}

// matchItem scores an item against every word of query. The label is matched fuzzily; the
// description and, when withValue is set, the hidden value only by substring, so long text
// cannot match by accident.
func matchItem(query string, item pickItem, withValue bool) (score int, label, detail []int, ok bool) {
	for _, word := range strings.Fields(query) {
		if s, pos, found := fuzzyMatch(word, item.label); found {
			score, label = score+s, mergePos(label, pos)
		} else if pos := substringPos(word, item.detail); pos != nil {
			score, detail = score+4, mergePos(detail, pos)
		} else if withValue && substringPos(word, item.value) != nil {
			score++
		} else {
			return 0, nil, nil, false
		}
	}
	return score, label, detail, true
}

func mergePos(a, b []int) []int {
	seen := make(map[int]bool, len(a)+len(b))
	var out []int
	for _, p := range append(append([]int{}, a...), b...) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

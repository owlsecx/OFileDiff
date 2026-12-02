package main

import (
	"fmt"
	"strings"
	"unicode"
)

// ====================================================================
//  PATIENCE DIFF (unique-line anchors, Myers between them)
// ====================================================================

// diffPatience anchors on lines that occur exactly once on both sides, keeps
// the longest increasing run of them, and diffs the gaps with Myers. Code
// diffs line up on function signatures instead of on stray "}" lines.
func diffPatience(a, b []int) ([]bool, []bool) {
	ra, rb := make([]bool, len(a)), make([]bool, len(b))
	var rec func(aLo, aHi, bLo, bHi, depth int)
	rec = func(aLo, aHi, bLo, bHi, depth int) {
		for aLo < aHi && bLo < bHi && a[aLo] == b[bLo] {
			aLo++
			bLo++
		}
		for aHi > aLo && bHi > bLo && a[aHi-1] == b[bHi-1] {
			aHi--
			bHi--
		}
		if aLo == aHi || bLo == bHi || depth > 64 {
			myersInto(a, b, ra, rb, aLo, aHi, bLo, bHi)
			return
		}
		ca, cb := map[int]int{}, map[int]int{}
		pa, pb := map[int]int{}, map[int]int{}
		for i := aLo; i < aHi; i++ {
			ca[a[i]]++
			pa[a[i]] = i
		}
		for j := bLo; j < bHi; j++ {
			cb[b[j]]++
			pb[b[j]] = j
		}
		// unique-in-both lines in A order, with their B position
		type pr struct{ i, j int }
		var cand []pr
		for i := aLo; i < aHi; i++ {
			if ca[a[i]] == 1 && cb[a[i]] == 1 {
				cand = append(cand, pr{i, pb[a[i]]})
			}
		}
		if len(cand) == 0 {
			myersInto(a, b, ra, rb, aLo, aHi, bLo, bHi)
			return
		}
		// longest increasing subsequence on j (patience sorting)
		tails, prev := []int{}, make([]int, len(cand))
		for k, c := range cand {
			lo, hi := 0, len(tails)
			for lo < hi {
				m := (lo + hi) / 2
				if cand[tails[m]].j < c.j {
					lo = m + 1
				} else {
					hi = m
				}
			}
			if lo > 0 {
				prev[k] = tails[lo-1]
			} else {
				prev[k] = -1
			}
			if lo == len(tails) {
				tails = append(tails, k)
			} else {
				tails[lo] = k
			}
		}
		var anchors []pr
		for k := tails[len(tails)-1]; k >= 0; k = prev[k] {
			anchors = append([]pr{cand[k]}, anchors...)
		}
		i, j := aLo, bLo
		for _, an := range anchors {
			rec(i, an.i, j, an.j, depth+1)
			i, j = an.i+1, an.j+1
		}
		rec(i, aHi, j, bHi, depth+1)
	}
	rec(0, len(a), 0, len(b), 0)
	return ra, rb
}

// myersInto runs the Myers engine on a sub-range and copies its marks.
func myersInto(a, b []int, ra, rb []bool, aLo, aHi, bLo, bHi int) {
	if aLo == aHi && bLo == bHi {
		return
	}
	xa, xb := diffInts(a[aLo:aHi], b[bLo:bHi])
	copy(ra[aLo:aHi], xa)
	copy(rb[bLo:bHi], xb)
}

// ====================================================================
//  MOVED-LINE DETECTION (like git --color-moved)
// ====================================================================

// moved holds "a:N" / "b:N" line numbers (1-based) that belong to a block
// deleted in one place and inserted unchanged in another.
var moved = map[string]bool{}

var movedBlocks, movedLines int

const movedMinLines, movedMinChars = 3, 20

// detectMoves finds maximal runs of consecutive removed lines whose text
// reappears as consecutive added lines elsewhere. A run counts when it has
// ≥ 3 lines or ≥ 20 alphanumeric characters, so stray "}" lines do not.
func detectMoves(hs []hunk) {
	moved, movedBlocks, movedLines = map[string]bool{}, 0, 0
	if !opt.colorMoved {
		return
	}
	key := func(s string) string { return opt.normalize(strings.TrimSpace(s)) }
	delText, insText := map[int]string{}, map[int]string{}
	var dels []int
	insAt := map[string][]int{}
	for _, h := range hs {
		for _, l := range h.Lines {
			switch l.Op {
			case opDel:
				delText[l.ANo] = key(l.Text)
				dels = append(dels, l.ANo)
			case opIns:
				insText[l.BNo] = key(l.Text)
				if k := key(l.Text); k != "" {
					insAt[k] = append(insAt[k], l.BNo)
				}
			}
		}
	}
	usedB := map[int]bool{}
	for p := 0; p < len(dels); {
		i := dels[p]
		best, bestJ := 0, -1
		for _, j := range insAt[delText[i]] {
			n := 0
			for {
				dt, okD := delText[i+n]
				it, okI := insText[j+n]
				if !okD || !okI || usedB[j+n] || dt != it || dt == "" {
					break
				}
				n++
			}
			if n > best {
				best, bestJ = n, j
			}
		}
		chars := 0
		for x := 0; x < best; x++ {
			for _, r := range delText[i+x] {
				if unicode.IsLetter(r) || unicode.IsDigit(r) {
					chars++
				}
			}
		}
		if best > 0 && (best >= movedMinLines || chars >= movedMinChars) {
			for x := 0; x < best; x++ {
				moved[fmt.Sprintf("a:%d", i+x)] = true
				moved[fmt.Sprintf("b:%d", bestJ+x)] = true
				usedB[bestJ+x] = true
			}
			movedBlocks++
			movedLines += best
			p += best
			continue
		}
		p++
	}
}

func isMoved(l *hline) bool {
	if l == nil {
		return false
	}
	switch l.Op {
	case opDel:
		return moved[fmt.Sprintf("a:%d", l.ANo)]
	case opIns:
		return moved[fmt.Sprintf("b:%d", l.BNo)]
	}
	return false
}

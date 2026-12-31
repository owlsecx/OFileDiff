package main

import (
	"fmt"
	"strings"
)

// ====================================================================
//  3-WAY MERGE (diff3)
// ====================================================================

type mergeResult struct {
	lines     []string
	noEOL     bool
	conflicts int
	clean     int // chunks merged automatically
}

// matchMap returns, for each base line, the index of the equal line in x
// (-1 when the line was changed or deleted).
func matchMap(base, x textFile) []int {
	m := make([]int, len(base.lines))
	for i := range m {
		m[i] = -1
	}
	for _, e := range diffLines(base, x) {
		if e.Kind == opEq {
			m[e.ai] = e.bi
		}
	}
	return m
}

// merge3 walks the base: lines kept by both sides are stable; between them
// a chunk changed on one side takes that side, identical changes merge, and
// different changes become a conflict with diff3-style markers.
func merge3(base, a, b textFile, la, lb string, showBase bool) mergeResult {
	ma, mb := matchMap(base, a), matchMap(base, b)
	var r mergeResult
	i, j, k := 0, 0, 0
	lastFrom := "a"
	eq := func(x, y []string) bool {
		if len(x) != len(y) {
			return false
		}
		for n := range x {
			if x[n] != y[n] {
				return false
			}
		}
		return true
	}
	for {
		// next base line that both sides kept, in order
		x := i
		for x < len(base.lines) && !(ma[x] >= j && mb[x] >= k) {
			x++
		}
		if x == i && x < len(base.lines) && ma[x] == j && mb[x] == k {
			r.lines = append(r.lines, base.lines[x])
			i, j, k = x+1, j+1, k+1
			lastFrom = "base"
			continue
		}
		ae, be := len(a.lines), len(b.lines)
		if x < len(base.lines) {
			ae, be = ma[x], mb[x]
		}
		bs, as, bbs := base.lines[i:x], a.lines[j:ae], b.lines[k:be]
		switch {
		case len(bs) == 0 && len(as) == 0 && len(bbs) == 0:
		case eq(as, bs):
			r.lines = append(r.lines, bbs...)
			r.clean++
			lastFrom = "b"
		case eq(bbs, bs) || eq(as, bbs):
			r.lines = append(r.lines, as...)
			r.clean++
			lastFrom = "a"
		default:
			r.conflicts++
			r.lines = append(r.lines, "<<<<<<< "+la)
			r.lines = append(r.lines, as...)
			if showBase {
				r.lines = append(r.lines, "||||||| base")
				r.lines = append(r.lines, bs...)
			}
			r.lines = append(r.lines, "=======")
			r.lines = append(r.lines, bbs...)
			r.lines = append(r.lines, ">>>>>>> "+lb)
			lastFrom = "conflict"
		}
		if x >= len(base.lines) {
			break
		}
		i, j, k = x, ae, be
	}
	switch lastFrom {
	case "b":
		r.noEOL = b.noEOL
	case "a", "base":
		r.noEOL = a.noEOL && b.noEOL || lastFrom == "a" && a.noEOL
	}
	return r
}

func (r mergeResult) bytes() []byte {
	if len(r.lines) == 0 {
		return nil
	}
	s := strings.Join(r.lines, "\n")
	if !r.noEOL {
		s += "\n"
	}
	return []byte(s)
}

func printMerge(r mergeResult, limit int) {
	n := 0
	for _, l := range r.lines {
		if limit > 0 && n >= limit {
			warnMsg(fmt.Sprintf("… %d more lines (use --output)", len(r.lines)-n))
			break
		}
		n++
		switch {
		case strings.HasPrefix(l, "<<<<<<< ") || strings.HasPrefix(l, ">>>>>>> ") || l == "=======" || strings.HasPrefix(l, "||||||| "):
			fmt.Println("  " + col(l, R+B))
		default:
			fmt.Println("  " + col(l, W))
		}
	}
}

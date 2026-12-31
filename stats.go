package main

import (
	"fmt"
	"strings"
)

// ====================================================================
//  STATS
// ====================================================================

type diffStats struct {
	ALines     int     `json:"a_lines"`
	BLines     int     `json:"b_lines"`
	Unchanged  int     `json:"unchanged"`
	Removed    int     `json:"removed"`
	Added      int     `json:"added"`
	Hunks      int     `json:"hunks"`
	Similarity float64 `json:"similarity"`
}

func statsOf(a, b textFile, ed []edit, hs []hunk) diffStats {
	st := diffStats{ALines: len(a.lines), BLines: len(b.lines), Hunks: len(hs)}
	for _, h := range hs {
		for _, l := range h.Lines {
			switch l.Op {
			case opDel:
				st.Removed++
			case opIns:
				st.Added++
			}
		}
	}
	for _, e := range ed {
		if e.Kind == opEq {
			st.Unchanged++
		}
	}
	st.Similarity = 100
	if n := len(a.lines) + len(b.lines); n > 0 {
		st.Similarity = float64(2*st.Unchanged) / float64(n) * 100
	}
	return st
}

// statLine renders one diffstat row: "name | 12 +++++-----".
func statLine(name string, add, del, width int, colour bool) string {
	n := add + del
	bar := n
	if n > width {
		bar = width
	}
	pa := 0
	if n > 0 {
		pa = (add*bar + n/2) / n
	}
	if add > 0 && pa == 0 {
		pa = 1
	}
	if pa > bar {
		pa = bar
	}
	plus, minus := strings.Repeat("+", pa), strings.Repeat("-", bar-pa)
	if colour {
		plus, minus = col(plus, GRN), col(minus, R)
	}
	return fmt.Sprintf(" %s | %5d %s%s", name, n, plus, minus)
}

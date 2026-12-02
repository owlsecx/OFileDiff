package main

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// pairs walks a hunk and pairs each removed line with the added line at the
// same offset of the following + block (for word diff and side-by-side).
type sbsRow struct {
	left, right  *hline
	lsegs, rsegs []seg
}

func sideRows(h hunk) []sbsRow {
	var rows []sbsRow
	ls := h.Lines
	for i := 0; i < len(ls); {
		if ls[i].Op == opEq {
			l := ls[i]
			rows = append(rows, sbsRow{left: &l, right: &l})
			i++
			continue
		}
		var dels, ins []hline
		for i < len(ls) && ls[i].Op == opDel {
			dels = append(dels, ls[i])
			i++
		}
		for i < len(ls) && ls[i].Op == opIns {
			ins = append(ins, ls[i])
			i++
		}
		for _, p := range alignBlock(dels, ins) {
			var r sbsRow
			if p[0] >= 0 {
				d := dels[p[0]]
				r.left = &d
			}
			if p[1] >= 0 {
				n := ins[p[1]]
				r.right = &n
			}
			if r.left != nil && r.right != nil {
				r.lsegs, r.rsegs = wordDiff(r.left.Text, r.right.Text)
			}
			rows = append(rows, r)
		}
	}
	return rows
}

// lineSim: share of tokens two lines have in common (0..1).
func lineSim(x, y string) float64 {
	ls, rs := wordDiff(x, y)
	same, total := 0, 0
	for _, s := range ls {
		n := utf8.RuneCountInString(s.text)
		total += n
		if !s.changed {
			same += n
		}
	}
	for _, s := range rs {
		n := utf8.RuneCountInString(s.text)
		total += n
		if !s.changed {
			same += n
		}
	}
	if total == 0 {
		return 1
	}
	return float64(same) / float64(total)
}

// alignBlock pairs the removed and added lines of one change block by
// similarity (order-preserving DP), so an inserted line does not shift
// every pairing after it. Unpaired lines get -1 on the other side. Large
// blocks fall back to positional pairing.
func alignBlock(dels, ins []hline) [][2]int {
	n, m := len(dels), len(ins)
	var out [][2]int
	if n == 0 || m == 0 || n*m > 4000 {
		for k := 0; k < max(n, m); k++ {
			p := [2]int{-1, -1}
			if k < n {
				p[0] = k
			}
			if k < m {
				p[1] = k
			}
			out = append(out, p)
		}
		return out
	}
	const minSim = 0.4
	sim := make([][]float64, n)
	for i := range sim {
		sim[i] = make([]float64, m)
		for j := range sim[i] {
			if v := lineSim(dels[i].Text, ins[j].Text); v >= minSim {
				sim[i][j] = v
			}
		}
	}
	best := make([][]float64, n+1)
	for i := range best {
		best[i] = make([]float64, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			v := math.Max(best[i+1][j], best[i][j+1])
			if sim[i][j] > 0 {
				v = math.Max(v, sim[i][j]+best[i+1][j+1])
			}
			best[i][j] = v
		}
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && sim[i][j] > 0 && best[i][j] == sim[i][j]+best[i+1][j+1]:
			out = append(out, [2]int{i, j})
			i++
			j++
		case j >= m || i < n && best[i][j] == best[i+1][j]:
			out = append(out, [2]int{i, -1})
			i++
		default:
			out = append(out, [2]int{-1, j})
			j++
		}
	}
	return out
}

func renderSegs(ss []seg, base, hl string) string {
	if len(ss) == 0 {
		return ""
	}
	var b strings.Builder
	for _, s := range ss {
		if s.changed {
			b.WriteString(col(s.text, hl))
		} else {
			b.WriteString(col(s.text, base))
		}
	}
	return b.String()
}

// printUnifiedOrdered prints hunks in true patch order (all - then all + of
// each block) with word highlights from the pairing.
func printUnifiedOrdered(a, b textFile, hs []hunk, limit int) {
	detectMoves(hs)
	fmt.Println("  " + col(fileHeader("---", a, ""), W+B))
	fmt.Println("  " + col(fileHeader("+++", b, ""), W+B))
	if movedBlocks > 0 {
		fmt.Println("  " + col(fmt.Sprintf("%d line(s) moved in %d block(s): ", movedLines, movedBlocks), DIM) +
			col("-moved from", MG) + col(" / ", DIM) + col("+moved to", CY))
	}
	shown := 0
	for _, h := range hs {
		fmt.Println("  " + col(h.header(), CY))
		rows := sideRows(h)
		emit := func(s string, noEOL bool) bool {
			if limit > 0 && shown >= limit {
				return false
			}
			fmt.Println("  " + s)
			if noEOL {
				fmt.Println("  " + col("\\ No newline at end of file", DIM))
			}
			shown++
			return true
		}
		for i := 0; i < len(rows); {
			r := rows[i]
			if r.left != nil && r.left.Op == opEq {
				if !emit(col(" "+r.left.Text, GY), r.left.NoEOL) {
					goto cut
				}
				i++
				continue
			}
			j := i
			for j < len(rows) && !(rows[j].left != nil && rows[j].left.Op == opEq) {
				j++
			}
			for _, x := range rows[i:j] {
				if x.left == nil {
					continue
				}
				s := col("-"+x.left.Text, R)
				switch {
				case isMoved(x.left):
					s = col("-"+x.left.Text, MG)
				case x.lsegs != nil:
					s = col("-", R) + renderSegs(x.lsegs, R, DELHL)
				}
				if !emit(s, x.left.NoEOL) {
					goto cut
				}
			}
			for _, x := range rows[i:j] {
				if x.right == nil {
					continue
				}
				s := col("+"+x.right.Text, GRN)
				switch {
				case isMoved(x.right):
					s = col("+"+x.right.Text, CY)
				case x.rsegs != nil:
					s = col("+", GRN) + renderSegs(x.rsegs, GRN, INSHL)
				}
				if !emit(s, x.right.NoEOL) {
					goto cut
				}
			}
			i = j
		}
	}
	return
cut:
	warnMsg(fmt.Sprintf("output truncated after %d lines — use --output or the patch writer for the rest", limit))
}

func termWidth() int {
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n >= 60 {
		return n
	}
	return 160
}

// printSideBySide shows A and B in two columns with line numbers.
func printSideBySide(a, b textFile, hs []hunk, width int) {
	half := (width - 17) / 2
	if half < 20 {
		half = 20
	}
	cell := func(l *hline, segs []seg, base, hl string, no int) string {
		if l == nil {
			return strings.Repeat(" ", 6+half)
		}
		txt := strings.ReplaceAll(l.Text, "\t", "    ")
		body := col(trunc(txt, half), base)
		if segs != nil && vlen(txt) <= half {
			body = renderSegs(segs, base, hl)
		}
		return col(fmt.Sprintf("%5d ", no), DIM) + pad(body, half)
	}
	detectMoves(hs)
	fmt.Println("  " + col(pad(trunc(a.name, half+6), half+6), W+B) + col("   │ ", CY) + col(trunc(b.name, half+6), W+B))
	for _, h := range hs {
		fmt.Println("  " + col(h.header(), CY))
		for _, r := range sideRows(h) {
			mark := col(" │ ", CY)
			var lt, rt string
			switch {
			case r.left != nil && r.left.Op == opEq:
				lt = cell(r.left, nil, GY, "", r.left.ANo)
				rt = cell(r.right, nil, GY, "", r.right.BNo)
			default:
				ln, rn := 0, 0
				if r.left != nil {
					ln = r.left.ANo
				}
				if r.right != nil {
					rn = r.right.BNo
				}
				lc, rcl := R, GRN
				if isMoved(r.left) {
					lc = MG
				}
				if isMoved(r.right) {
					rcl = CY
				}
				lt = cell(r.left, r.lsegs, lc, DELHL, ln)
				rt = cell(r.right, r.rsegs, rcl, INSHL, rn)
				switch {
				case r.left != nil && r.right != nil:
					mark = col(" ~ ", YLW+B)
				case r.left != nil:
					mark = col(" < ", R+B)
				default:
					mark = col(" > ", GRN+B)
				}
			}
			fmt.Println("  " + lt + mark + rt)
		}
	}
}

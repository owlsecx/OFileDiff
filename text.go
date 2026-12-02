package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"time"
	"unicode"
)

// ====================================================================
//  INPUT
// ====================================================================

type textFile struct {
	name   string
	data   []byte
	lines  []string
	noEOL  bool // last line has no trailing newline
	binary bool
	mtime  time.Time
}

// isBinary follows git: a NUL in the first 8000 bytes.
func isBinary(b []byte) bool {
	n := len(b)
	if n > 8000 {
		n = 8000
	}
	return bytes.IndexByte(b[:n], 0) >= 0
}

func splitLines(data []byte) ([]string, bool) {
	if len(data) == 0 {
		return []string{}, false
	}
	s := string(data)
	noEOL := !strings.HasSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n"), noEOL
}

func newText(name string, data []byte) textFile {
	t := textFile{name: name, data: data, binary: isBinary(data)}
	if !t.binary {
		t.lines, t.noEOL = splitLines(data)
	}
	return t
}

func loadFile(path string) (textFile, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return textFile{}, err
	}
	t := newText(path, data)
	if fi, err := os.Stat(path); err == nil {
		t.mtime = fi.ModTime()
	}
	return t, nil
}

// ====================================================================
//  DIFF ENGINE — linear-space Myers (middle snake)
// ====================================================================

type opKind byte

const (
	opEq  opKind = ' '
	opDel opKind = '-'
	opIns opKind = '+'
)

// edit: one line of the script. ai / bi are the indices consumed so far, so
// an insertion's ai is the position in A where it lands.
type edit struct {
	Kind   opKind
	ai, bi int
}

type differ struct {
	a, b   []int
	ra, rb []bool // changed marks
	vf, vb []int
}

// diffInts returns the change marks of a minimal edit script.
func diffInts(a, b []int) ([]bool, []bool) {
	d := &differ{a: a, b: b, ra: make([]bool, len(a)), rb: make([]bool, len(b))}
	n := len(a) + len(b) + 3
	d.vf, d.vb = make([]int, 2*n+2), make([]int, 2*n+2)
	d.compare(0, len(a), 0, len(b))
	return d.ra, d.rb
}

func (d *differ) compare(aLo, aHi, bLo, bHi int) {
	for aLo < aHi && bLo < bHi && d.a[aLo] == d.b[bLo] {
		aLo++
		bLo++
	}
	for aHi > aLo && bHi > bLo && d.a[aHi-1] == d.b[bHi-1] {
		aHi--
		bHi--
	}
	switch {
	case aLo == aHi:
		for i := bLo; i < bHi; i++ {
			d.rb[i] = true
		}
		return
	case bLo == bHi:
		for i := aLo; i < aHi; i++ {
			d.ra[i] = true
		}
		return
	}
	x, y := d.midSnake(aLo, aHi, bLo, bHi)
	if x == aLo && y == bLo || x == aHi && y == bHi {
		// cannot split further (never expected): mark the block changed
		for i := aLo; i < aHi; i++ {
			d.ra[i] = true
		}
		for i := bLo; i < bHi; i++ {
			d.rb[i] = true
		}
		return
	}
	d.compare(aLo, x, bLo, y)
	d.compare(x, aHi, y, bHi)
}

// midSnake runs the forward and reverse searches until they overlap and
// returns a point on an optimal path. Space is O(N+M).
func (d *differ) midSnake(aLo, aHi, bLo, bHi int) (int, int) {
	N, M := aHi-aLo, bHi-bLo
	delta := N - M
	odd := delta&1 != 0
	max := (N + M + 1) / 2
	off := max + 1
	vf, vb := d.vf[:2*max+3], d.vb[:2*max+3]
	vf[off+1], vb[off+1] = 0, 0
	for D := 0; D <= max; D++ {
		for k := -D; k <= D; k += 2 {
			var x int
			if k == -D || k != D && vf[off+k-1] < vf[off+k+1] {
				x = vf[off+k+1]
			} else {
				x = vf[off+k-1] + 1
			}
			y := x - k
			for x < N && y < M && d.a[aLo+x] == d.b[bLo+y] {
				x++
				y++
			}
			vf[off+k] = x
			if odd {
				if kb := delta - k; kb >= -(D-1) && kb <= D-1 && x+vb[off+kb] >= N {
					return aLo + x, bLo + y
				}
			}
		}
		for k := -D; k <= D; k += 2 {
			var x int
			if k == -D || k != D && vb[off+k-1] < vb[off+k+1] {
				x = vb[off+k+1]
			} else {
				x = vb[off+k-1] + 1
			}
			y := x - k
			for x < N && y < M && d.a[aHi-1-x] == d.b[bHi-1-y] {
				x++
				y++
			}
			vb[off+k] = x
			if !odd {
				if kf := delta - k; kf >= -D && kf <= D && x+vf[off+kf] >= N {
					return aHi - x, bHi - y
				}
			}
		}
	}
	return aLo, bLo
}

// diffLines interns normalized lines and returns the edit script. The last
// line of a file without a trailing newline never equals one with it.
func diffLines(a, b textFile) []edit {
	ids := map[string]int{}
	conv := func(t textFile) []int {
		out := make([]int, len(t.lines))
		for i, l := range t.lines {
			k := opt.normalize(l)
			if t.noEOL && i == len(t.lines)-1 {
				k += "\x00no-eol"
			}
			id, ok := ids[k]
			if !ok {
				id = len(ids)
				ids[k] = id
			}
			out[i] = id
		}
		return out
	}
	xa, xb := conv(a), conv(b)
	if opt.patience {
		return script(diffPatience(xa, xb))
	}
	return script(diffInts(xa, xb))
}

// script turns change marks into an ordered edit list (deletions first in
// each change block, like diff).
func script(ra, rb []bool) []edit {
	var out []edit
	i, j := 0, 0
	for i < len(ra) || j < len(rb) {
		switch {
		case i < len(ra) && ra[i]:
			out = append(out, edit{opDel, i, j})
			i++
		case j < len(rb) && rb[j]:
			out = append(out, edit{opIns, i, j})
			j++
		default:
			out = append(out, edit{opEq, i, j})
			i++
			j++
		}
	}
	return out
}

// ====================================================================
//  WORD-LEVEL HIGHLIGHT
// ====================================================================

// tokens splits a line into words, whitespace runs and single symbols.
func tokens(s string) []string {
	var out []string
	rs := []rune(s)
	for i := 0; i < len(rs); {
		j := i + 1
		cls := func(r rune) int {
			switch {
			case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
				return 1
			case unicode.IsSpace(r):
				return 2
			}
			return 3
		}
		c := cls(rs[i])
		if c != 3 {
			for j < len(rs) && cls(rs[j]) == c {
				j++
			}
		}
		out = append(out, string(rs[i:j]))
		i = j
	}
	return out
}

type seg struct {
	text    string
	changed bool
}

// wordDiff marks the tokens that differ between a removed and an added line.
func wordDiff(x, y string) ([]seg, []seg) {
	tx, ty := tokens(x), tokens(y)
	ids := map[string]int{}
	conv := func(ts []string) []int {
		out := make([]int, len(ts))
		for i, t := range ts {
			id, ok := ids[t]
			if !ok {
				id = len(ids)
				ids[t] = id
			}
			out[i] = id
		}
		return out
	}
	ra, rb := diffInts(conv(tx), conv(ty))
	mk := func(ts []string, ch []bool) []seg {
		var out []seg
		for i, t := range ts {
			if n := len(out); n > 0 && out[n-1].changed == ch[i] {
				out[n-1].text += t
			} else {
				out = append(out, seg{t, ch[i]})
			}
		}
		return out
	}
	return mk(tx, ra), mk(ty, rb)
}

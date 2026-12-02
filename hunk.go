package main

import (
	"fmt"
	"strconv"
	"strings"
)

// ====================================================================
//  HUNKS + UNIFIED OUTPUT
// ====================================================================

type hline struct {
	Op    opKind `json:"op"`
	Text  string `json:"text"`
	NoEOL bool   `json:"no_eol,omitempty"`
	ANo   int    `json:"a_line,omitempty"`
	BNo   int    `json:"b_line,omitempty"`
}

type hunk struct {
	AStart int     `json:"a_start"`
	ALen   int     `json:"a_len"`
	BStart int     `json:"b_start"`
	BLen   int     `json:"b_len"`
	Lines  []hline `json:"lines"`
}

func (h hunk) header() string {
	return fmt.Sprintf("@@ -%s +%s @@", rangeStr(h.AStart, h.ALen), rangeStr(h.BStart, h.BLen))
}

func rangeStr(start, n int) string {
	if n == 1 {
		return strconv.Itoa(start)
	}
	return fmt.Sprintf("%d,%d", start, n)
}

// buildHunks groups changes with ctx lines of context. With -B, change
// blocks made only of blank lines do not open a hunk of their own.
func buildHunks(a, b textFile, ed []edit, ctx int) []hunk {
	type block struct{ s, e int }
	var blocks []block
	for i := 0; i < len(ed); {
		if ed[i].Kind == opEq {
			i++
			continue
		}
		s := i
		for i < len(ed) && ed[i].Kind != opEq {
			i++
		}
		if opt.ignoreBlank {
			blank := true
			for _, e := range ed[s:i] {
				t := ""
				if e.Kind == opDel {
					t = a.lines[e.ai]
				} else {
					t = b.lines[e.bi]
				}
				if strings.TrimSpace(t) != "" {
					blank = false
					break
				}
			}
			if blank {
				continue
			}
		}
		blocks = append(blocks, block{s, i})
	}
	var hs []hunk
	for bi := 0; bi < len(blocks); {
		s := max(0, blocks[bi].s-ctx)
		e := blocks[bi].e
		for bi+1 < len(blocks) && blocks[bi+1].s-e <= 2*ctx {
			bi++
			e = blocks[bi].e
		}
		e = min(len(ed), e+ctx)
		bi++
		h := hunk{AStart: ed[s].ai, BStart: ed[s].bi}
		for _, x := range ed[s:e] {
			l := hline{Op: x.Kind}
			switch x.Kind {
			case opEq:
				l.Text, l.ANo, l.BNo = a.lines[x.ai], x.ai+1, x.bi+1
				l.NoEOL = a.noEOL && x.ai == len(a.lines)-1
				h.ALen++
				h.BLen++
			case opDel:
				l.Text, l.ANo = a.lines[x.ai], x.ai+1
				l.NoEOL = a.noEOL && x.ai == len(a.lines)-1
				h.ALen++
			case opIns:
				l.Text, l.BNo = b.lines[x.bi], x.bi+1
				l.NoEOL = b.noEOL && x.bi == len(b.lines)-1
				h.BLen++
			}
			h.Lines = append(h.Lines, l)
		}
		// GNU convention: an empty range names the line before it
		if h.ALen > 0 {
			h.AStart++
		}
		if h.BLen > 0 {
			h.BStart++
		}
		hs = append(hs, h)
	}
	return hs
}

func fileHeader(prefix string, t textFile, label string) string {
	if label == "" {
		label = t.name
	}
	if t.mtime.IsZero() {
		return prefix + " " + label
	}
	return prefix + " " + label + "\t" + t.mtime.Format("2006-01-02 15:04:05.000000000 -0700")
}

// unifiedText renders hunks as a patch body (no colour).
func unifiedText(a, b textFile, la, lb string, hs []hunk) string {
	if len(hs) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(fileHeader("---", a, la) + "\n" + fileHeader("+++", b, lb) + "\n")
	for _, h := range hs {
		sb.WriteString(h.header() + "\n")
		for _, l := range h.Lines {
			sb.WriteByte(byte(l.Op))
			sb.WriteString(l.Text + "\n")
			if l.NoEOL {
				sb.WriteString("\\ No newline at end of file\n")
			}
		}
	}
	return sb.String()
}

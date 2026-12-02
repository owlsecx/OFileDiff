package main

import (
	"fmt"
	"strings"
	"unicode"
)

// ====================================================================
//  OPTIONS
// ====================================================================

type options struct {
	ctx         int
	ignoreAllWS bool // -w
	ignoreWSAmt bool // -b
	ignoreCase  bool // -i
	ignoreBlank bool // -B
	stripCR     bool
	patience    bool // anchor on unique lines (better code diffs)
	colorMoved  bool // highlight blocks that moved
}

var opt = options{ctx: 3, colorMoved: true}

// normalize maps a line to the key used for comparison under the options.
func (o options) normalize(s string) string {
	if o.stripCR {
		s = strings.TrimSuffix(s, "\r")
	}
	switch {
	case o.ignoreAllWS:
		s = strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, s)
	case o.ignoreWSAmt:
		s = strings.Join(strings.Fields(s), " ")
	}
	if o.ignoreCase {
		s = strings.ToLower(s)
	}
	return s
}

func (o options) String() string {
	var p []string
	p = append(p, fmt.Sprintf("context %d", o.ctx))
	for _, x := range []struct {
		on bool
		n  string
	}{{o.ignoreAllWS, "ignore all space"}, {o.ignoreWSAmt, "ignore space change"}, {o.ignoreCase, "ignore case"},
		{o.ignoreBlank, "ignore blank lines"}, {o.stripCR, "strip CR"}, {o.patience, "patience"}} {
		if x.on {
			p = append(p, x.n)
		}
	}
	return strings.Join(p, " · ")
}

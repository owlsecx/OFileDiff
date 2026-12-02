package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ====================================================================
//  PATCH APPLIER
// ====================================================================

type pline struct {
	op    opKind
	text  string
	noEOL bool
}

type phunk struct {
	aStart, aLen, bStart, bLen int
	lines                      []pline
}

type filePatch struct {
	oldName, newName string
	hunks            []phunk
}

func parseRange(s string) (int, int, error) {
	st, n, ok := strings.Cut(s, ",")
	a, err := strconv.Atoi(st)
	if err != nil {
		return 0, 0, err
	}
	if !ok {
		return a, 1, nil
	}
	b, err := strconv.Atoi(n)
	return a, b, err
}

func headerName(l string) string {
	n := strings.TrimSpace(l[4:])
	if i := strings.IndexByte(n, '\t'); i >= 0 {
		n = n[:i]
	}
	return n
}

// parsePatch reads one or more unified diffs (git / diff -ruN output).
func parsePatch(text string) ([]filePatch, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []filePatch
	var cur *filePatch
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		switch {
		case strings.HasPrefix(l, "--- ") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ "):
			out = append(out, filePatch{oldName: headerName(l), newName: headerName(lines[i+1])})
			cur = &out[len(out)-1]
			i++
		case strings.HasPrefix(l, "@@ "):
			if cur == nil {
				return nil, fmt.Errorf("line %d: hunk before any file header", i+1)
			}
			f := strings.Fields(l)
			if len(f) < 3 || !strings.HasPrefix(f[1], "-") || !strings.HasPrefix(f[2], "+") {
				return nil, fmt.Errorf("line %d: bad hunk header %q", i+1, l)
			}
			var h phunk
			var e1, e2 error
			h.aStart, h.aLen, e1 = parseRange(f[1][1:])
			h.bStart, h.bLen, e2 = parseRange(f[2][1:])
			if e1 != nil || e2 != nil {
				return nil, fmt.Errorf("line %d: bad hunk header %q", i+1, l)
			}
			na, nb := 0, 0
			for na < h.aLen || nb < h.bLen {
				i++
				if i >= len(lines) {
					return nil, fmt.Errorf("hunk %s truncated", f[1]+" "+f[2])
				}
				hl := lines[i]
				if strings.HasPrefix(hl, "\\") {
					if n := len(h.lines); n > 0 {
						h.lines[n-1].noEOL = true
					}
					continue
				}
				op := opEq
				if hl != "" {
					op = opKind(hl[0])
					hl = hl[1:]
				}
				switch op {
				case opEq:
					na++
					nb++
				case opDel:
					na++
				case opIns:
					nb++
				default:
					return nil, fmt.Errorf("line %d: unexpected %q inside a hunk", i+1, lines[i])
				}
				h.lines = append(h.lines, pline{op, hl, false})
			}
			if i+1 < len(lines) && strings.HasPrefix(lines[i+1], "\\") {
				i++
				h.lines[len(h.lines)-1].noEOL = true
			}
			cur.hunks = append(cur.hunks, h)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no unified diff found")
	}
	return out, nil
}

func (h phunk) reversed() phunk {
	r := phunk{aStart: h.bStart, aLen: h.bLen, bStart: h.aStart, bLen: h.aLen}
	for _, l := range h.lines {
		switch l.op {
		case opDel:
			l.op = opIns
		case opIns:
			l.op = opDel
		}
		r.lines = append(r.lines, l)
	}
	return r
}

type applyResult struct {
	lines   []string
	noEOL   bool
	offsets []int // per hunk: how far it moved from the stated position
}

// applyHunks applies hunks in order. Each hunk must match exactly; if not at
// its stated line it is searched outward (like patch's offset, no fuzz).
func applyHunks(orig textFile, hs []phunk) (applyResult, error) {
	var res applyResult
	cursor, shift := 0, 0
	tailNoEOL := false
	for hi, h := range hs {
		var old, nw []pline
		for _, l := range h.lines {
			if l.op != opIns {
				old = append(old, l)
			}
			if l.op != opDel {
				nw = append(nw, l)
			}
		}
		want := h.aStart - 1
		if h.aLen == 0 {
			want = h.aStart
		}
		want += shift
		matches := func(p int) bool {
			if p < cursor || p+len(old) > len(orig.lines) {
				return false
			}
			for k, l := range old {
				if orig.lines[p+k] != l.text {
					return false
				}
				last := p+k == len(orig.lines)-1
				if l.noEOL != (last && orig.noEOL) {
					return false
				}
			}
			return true
		}
		pos := -1
		for d := 0; d <= len(orig.lines); d++ {
			if matches(want - d) {
				pos = want - d
				break
			}
			if d > 0 && matches(want+d) {
				pos = want + d
				break
			}
		}
		if pos < 0 {
			return res, fmt.Errorf("hunk #%d (%s) does not apply", hi+1, fmt.Sprintf("@@ -%d,%d +%d,%d @@", h.aStart, h.aLen, h.bStart, h.bLen))
		}
		res.offsets = append(res.offsets, pos-want)
		shift += pos - want
		res.lines = append(res.lines, orig.lines[cursor:pos]...)
		for _, l := range nw {
			res.lines = append(res.lines, l.text)
		}
		cursor = pos + len(old)
		tailNoEOL = len(nw) > 0 && nw[len(nw)-1].noEOL
	}
	if cursor < len(orig.lines) {
		res.lines = append(res.lines, orig.lines[cursor:]...)
		res.noEOL = orig.noEOL
	} else if len(hs) > 0 {
		res.noEOL = tailNoEOL
	} else {
		res.noEOL = orig.noEOL
	}
	return res, nil
}

func (r applyResult) bytes() []byte {
	if len(r.lines) == 0 {
		return nil
	}
	s := strings.Join(r.lines, "\n")
	if !r.noEOL {
		s += "\n"
	}
	return []byte(s)
}

func stripPath(p string, n int) string {
	p = filepath.ToSlash(p)
	for i := 0; i < n; i++ {
		j := strings.IndexByte(p, '/')
		if j < 0 {
			break
		}
		p = p[j+1:]
	}
	return p
}

type applyReport struct {
	file, action string
	hunks        int
	offsets      []int
	err          error
}

// applyPatch applies every file of a patch under dir. Paths that escape dir
// (absolute or ..) are refused — a malicious patch cannot write elsewhere.
func applyPatch(text, dir string, strip int, reverse, dry bool) ([]applyReport, error) {
	fps, err := parsePatch(text)
	if err != nil {
		return nil, err
	}
	var out []applyReport
	for _, fp := range fps {
		oldN, newN := fp.oldName, fp.newName
		hs := fp.hunks
		if reverse {
			oldN, newN = newN, oldN
			for i := range hs {
				hs[i] = hs[i].reversed()
			}
		}
		create, del := oldN == "/dev/null", newN == "/dev/null"
		target := newN
		if del {
			target = oldN
		}
		rel := stripPath(target, strip)
		rep := applyReport{file: rel, hunks: len(hs)}
		clean := filepath.Clean(filepath.FromSlash(rel))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			rep.err = errors.New("refused: path escapes the target directory")
			out = append(out, rep)
			continue
		}
		path := filepath.Join(dir, clean)
		var orig textFile
		if !create {
			orig, err = loadFile(path)
			if err != nil {
				rep.err = err
				out = append(out, rep)
				continue
			}
		} else if _, err := os.Stat(path); err == nil {
			rep.err = errors.New("refused: file to create already exists")
			out = append(out, rep)
			continue
		}
		res, err := applyHunks(orig, hs)
		rep.offsets = res.offsets
		if err != nil {
			rep.err = err
			out = append(out, rep)
			continue
		}
		switch {
		case del:
			rep.action = "delete"
			if len(res.lines) > 0 {
				rep.err = errors.New("deletion patch leaves content behind")
			}
		case create:
			rep.action = "create"
		default:
			rep.action = "patch"
		}
		if rep.err == nil && !dry {
			switch {
			case del:
				rep.err = os.Remove(path)
				// like patch: drop parent directories the deletion left empty
				root, _ := filepath.Abs(dir)
				for d := filepath.Dir(path); rep.err == nil; d = filepath.Dir(d) {
					if ad, _ := filepath.Abs(d); ad == root || len(ad) <= len(root) || os.Remove(d) != nil {
						break
					}
				}
			default:
				mode := os.FileMode(0o644)
				if fi, err := os.Stat(path); err == nil {
					mode = fi.Mode().Perm()
				}
				if create {
					rep.err = os.MkdirAll(filepath.Dir(path), 0o755)
				}
				if rep.err == nil {
					rep.err = os.WriteFile(path, res.bytes(), mode)
				}
			}
		}
		out = append(out, rep)
	}
	return out, nil
}

func printApply(reps []applyReport, dry bool) int {
	failed := 0
	for _, r := range reps {
		switch {
		case r.err != nil:
			failed++
			errMsg(fmt.Sprintf("%s: %v", r.file, r.err))
		default:
			var off []string
			for i, o := range r.offsets {
				if o != 0 {
					off = append(off, fmt.Sprintf("#%d %+d", i+1, o))
				}
			}
			msg := fmt.Sprintf("%s: %s, %d hunk(s)", r.file, r.action, r.hunks)
			if len(off) > 0 {
				msg += " — offsets " + strings.Join(off, ", ")
			}
			if dry {
				msg += " (dry run)"
			}
			okMsg(msg)
		}
	}
	return failed
}

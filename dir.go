package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ====================================================================
//  DIRECTORY COMPARE
// ====================================================================

type dirEntry struct {
	kind string // file | dir | link | other
	size int64
	path string
	link string
}

type dirResult struct {
	Path   string `json:"path"`
	Status string `json:"status"` // same | changed | only-a | only-b | type | error
	SizeA  int64  `json:"size_a,omitempty"`
	SizeB  int64  `json:"size_b,omitempty"`
	Note   string `json:"note,omitempty"`
}

var excludes []string

func excluded(rel string) bool {
	base := filepath.Base(rel)
	for _, g := range excludes {
		if ok, _ := filepath.Match(g, base); ok {
			return true
		}
		if ok, _ := filepath.Match(g, filepath.ToSlash(rel)); ok {
			return true
		}
	}
	return false
}

func listTree(root string) (map[string]dirEntry, []string) {
	m := map[string]dirEntry{}
	var warns []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			warns = append(warns, err.Error())
			return nil
		}
		if p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if excluded(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		e := dirEntry{path: p}
		switch t := d.Type(); {
		case d.IsDir():
			e.kind = "dir"
		case t&fs.ModeSymlink != 0:
			e.kind = "link"
			e.link, _ = os.Readlink(p)
		case t.IsRegular():
			e.kind = "file"
			if fi, err := d.Info(); err == nil {
				e.size = fi.Size()
			}
		default:
			e.kind = "other"
		}
		m[filepath.ToSlash(rel)] = e
		return nil
	})
	return m, warns
}

// sameContent streams both files (sizes already equal) block by block.
func sameContent(pa, pb string) (bool, error) {
	fa, err := os.Open(pa)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(pb)
	if err != nil {
		return false, err
	}
	defer fb.Close()
	ba, bb := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		na, ea := io.ReadFull(fa, ba)
		nb, eb := io.ReadFull(fb, bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return false, nil
		}
		if ea == io.EOF || ea == io.ErrUnexpectedEOF {
			return eb == io.EOF || eb == io.ErrUnexpectedEOF, nil
		}
		if ea != nil {
			return false, ea
		}
		if eb != nil {
			return false, eb
		}
	}
}

func compareDirs(ra, rb string) ([]dirResult, []string) {
	ma, wa := listTree(ra)
	mb, wb := listTree(rb)
	keys := map[string]bool{}
	for k := range ma {
		keys[k] = true
	}
	for k := range mb {
		keys[k] = true
	}
	var ks []string
	for k := range keys {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	var out []dirResult
	for _, k := range ks {
		ea, inA := ma[k]
		eb, inB := mb[k]
		r := dirResult{Path: k, SizeA: ea.size, SizeB: eb.size}
		switch {
		case !inB:
			r.Status = "only-a"
		case !inA:
			r.Status = "only-b"
		case ea.kind != eb.kind:
			r.Status, r.Note = "type", ea.kind+" → "+eb.kind
		case ea.kind == "dir":
			continue
		case ea.kind == "link":
			r.Status = "same"
			if ea.link != eb.link {
				r.Status, r.Note = "changed", ea.link+" → "+eb.link
			}
		case ea.kind == "file":
			if ea.size != eb.size {
				r.Status = "changed"
				break
			}
			same, err := sameContent(ea.path, eb.path)
			switch {
			case err != nil:
				r.Status, r.Note = "error", err.Error()
			case same:
				r.Status = "same"
			default:
				r.Status = "changed"
			}
		default:
			r.Status = "same"
		}
		if (r.Status == "only-a" && ea.kind == "dir") || (r.Status == "only-b" && eb.kind == "dir") {
			r.Note = "dir"
		}
		out = append(out, r)
	}
	return out, append(wa, wb...)
}

// visibleDiffs drops "same" rows and the children of a directory that
// exists on one side only (it is listed once, like diff -rq).
func visibleDiffs(rs []dirResult) []dirResult {
	var out []dirResult
	collapsed := ""
	for _, r := range rs {
		if r.Status == "same" || collapsed != "" && strings.HasPrefix(r.Path, collapsed) {
			continue
		}
		collapsed = ""
		if r.Note == "dir" {
			collapsed = r.Path + "/"
		}
		out = append(out, r)
	}
	return out
}

var statusColor = map[string]string{"same": GY, "changed": YLW, "only-a": R, "only-b": GRN, "type": OR, "error": R + B}

// dirCounts counts files (directories present on one side only are
// represented by the files inside them).
func dirCounts(rs []dirResult) map[string]int {
	c := map[string]int{}
	for _, r := range rs {
		if r.Note != "dir" {
			c[r.Status]++
		}
	}
	return c
}

// dirPatch builds a `diff -ruN` style patch (a/ b/ prefixes, -p1).
func dirPatch(ra, rb string, rs []dirResult) string {
	var sb strings.Builder
	empty := textFile{name: "/dev/null"}
	for _, r := range rs {
		var a, b textFile
		la, lb := "a/"+r.Path, "b/"+r.Path
		switch {
		case r.Status == "changed" && r.Note == "":
			a, _ = loadFile(filepath.Join(ra, r.Path))
			b, _ = loadFile(filepath.Join(rb, r.Path))
		case r.Status == "only-a" && r.Note != "dir":
			a, _ = loadFile(filepath.Join(ra, r.Path))
			b, lb = empty, "/dev/null"
		case r.Status == "only-b" && r.Note != "dir":
			a, la = empty, "/dev/null"
			b, _ = loadFile(filepath.Join(rb, r.Path))
		default:
			continue
		}
		if a.binary || b.binary {
			fmt.Fprintf(&sb, "Binary files %s and %s differ\n", la, lb)
			continue
		}
		hs := buildHunks(a, b, diffLines(a, b), opt.ctx)
		if len(hs) > 0 {
			fmt.Fprintf(&sb, "diff -ruN %s %s\n", la, lb)
			sb.WriteString(unifiedText(a, b, la, lb, hs))
		}
	}
	return sb.String()
}

func printDir(ra, rb string, rs []dirResult, warns []string, limit int) {
	c := dirCounts(rs)
	kv("A", ra)
	kv("B", rb)
	var cs []string
	for _, k := range []string{"changed", "only-a", "only-b", "type", "error", "same"} {
		cs = append(cs, col(fmt.Sprintf("%s %d", k, c[k]), statusColor[k]))
	}
	kv("Result", strings.Join(cs, col(" · ", DIM)))
	for _, w := range warns {
		warnMsg(w)
	}
	fmt.Println()
	var tr [][]string
	for _, r := range visibleDiffs(rs) {
		size := ""
		switch r.Status {
		case "changed":
			if r.SizeA != r.SizeB {
				size = fmt.Sprintf("%d → %d B", r.SizeA, r.SizeB)
			} else {
				size = fmt.Sprintf("%d B", r.SizeA)
			}
		case "only-a":
			size = fmt.Sprintf("%d B", r.SizeA)
		case "only-b":
			size = fmt.Sprintf("%d B", r.SizeB)
		}
		if r.Note == "dir" {
			size = "directory"
		} else if r.Note != "" {
			size = r.Note
		}
		tr = append(tr, []string{col(strings.ToUpper(r.Status), statusColor[r.Status]), trunc(r.Path, 60), trunc(size, 30)})
	}
	if len(tr) == 0 {
		okMsg("Directories are identical")
		return
	}
	if limit > 0 && len(tr) > limit {
		tr = tr[:limit]
		defer info(fmt.Sprintf("showing the first %d differences (export for all)", limit))
	}
	table([]string{"STATUS", "PATH", "DETAIL"}, tr)
}

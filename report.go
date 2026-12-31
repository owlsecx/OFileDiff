package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ====================================================================
//  REPORTS: JSON + HTML
// ====================================================================

type fileReport struct {
	A         string     `json:"a"`
	B         string     `json:"b"`
	ShaA      string     `json:"sha256_a"`
	ShaB      string     `json:"sha256_b"`
	Binary    bool       `json:"binary"`
	Identical bool       `json:"identical"`
	Options   string     `json:"options"`
	Stats     *diffStats `json:"stats,omitempty"`
	Hunks     []hunk     `json:"hunks,omitempty"`
	BinNote   string     `json:"binary_change,omitempty"`
}

type report struct {
	Tool      string         `json:"tool"`
	Version   string         `json:"version"`
	Generated string         `json:"generated"`
	Files     []fileReport   `json:"files,omitempty"`
	Dir       []dirResult    `json:"directory,omitempty"`
	DirCounts map[string]int `json:"directory_counts,omitempty"`
}

func sha(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func fileReportOf(a, b textFile) fileReport {
	fr := fileReport{A: a.name, B: b.name, ShaA: sha(a.data), ShaB: sha(b.data), Options: opt.String()}
	if a.binary || b.binary {
		fr.Binary = true
		fr.Identical = fr.ShaA == fr.ShaB
		fr.BinNote = diffBinary(a.data, b.data).describe()
		return fr
	}
	ed := diffLines(a, b)
	hs := buildHunks(a, b, ed, opt.ctx)
	st := statsOf(a, b, ed, hs)
	fr.Stats, fr.Hunks, fr.Identical = &st, hs, len(hs) == 0
	if fr.Hunks == nil {
		fr.Hunks = []hunk{}
	}
	return fr
}

func newReport() report {
	return report{Tool: APPNAME, Version: VERSION, Generated: time.Now().UTC().Format(time.RFC3339)}
}

func (r report) json() string {
	b, _ := json.MarshalIndent(r, "", "  ")
	return string(b) + "\n"
}

// htmlReport: one self-contained side-by-side page (no external resources).
func (r report) html() string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>OFileDiff Report</title><style>
:root{--mv:#ece4fa;--bg:#f4f4f2;--surface:#fcfcfb;--ink:#0b0b0b;--ink2:#52514e;--line:#e2e1dc;--brand:#0e7c86;--del:#fde8e8;--delhl:#f5b5b5;--ins:#e3f6e3;--inshl:#a8e2a8;--hunk:#eef4fb}
@media (prefers-color-scheme:dark){:root{--mv:#2c2340;--bg:#111110;--surface:#1a1a19;--ink:#f0efec;--ink2:#c3c2b7;--line:#2e2e2b;--brand:#3fc1cc;--del:#3a1d1d;--delhl:#7a2c2c;--ins:#16301a;--inshl:#2c6a35;--hunk:#1d2733}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--ink);font:14px/1.45 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:1400px;margin:0 auto;padding:24px 16px 48px}h1{margin:0;font-size:22px}h1 span{color:var(--brand)}
.meta{color:var(--ink2);font-size:13px;margin:6px 0 18px}.card{background:var(--surface);border:1px solid var(--line);border-radius:10px;margin-bottom:16px;overflow:hidden}
.card h2{font-size:14px;margin:0;padding:10px 14px;border-bottom:1px solid var(--line);display:flex;gap:12px;flex-wrap:wrap;align-items:baseline}
.card h2 small{color:var(--ink2);font-weight:400}.add{color:#1b8a1b}.rem{color:#c43131}
.wrap{overflow-x:auto}table{border-collapse:collapse;width:100%;font:12.5px/1.5 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
td{padding:0 8px;vertical-align:top;white-space:pre-wrap;word-break:break-all}td.n{width:1%;color:var(--ink2);text-align:right;user-select:none;white-space:nowrap}
td.d{background:var(--del)}td.i{background:var(--ins)}td.mv{background:var(--mv)}td.d .w{background:var(--delhl)}td.i .w{background:var(--inshl)}
tr.h td{background:var(--hunk);color:var(--ink2);padding:2px 8px}td.sep{border-left:1px solid var(--line)}
.dir td:first-child{width:1%}.dir td{white-space:nowrap;font-family:system-ui,sans-serif;padding:4px 10px;border-bottom:1px solid var(--line)}
footer{color:var(--ink2);font-size:12px;margin-top:20px}
</style></head><body><main>`)
	fmt.Fprintf(&b, `<h1><span>OFileDiff</span> — diff report</h1><div class="meta">generated %s · %s</div>`, e(r.Generated), e(opt.String()))
	if len(r.Dir) > 0 {
		var cs []string
		for _, k := range []string{"changed", "only-a", "only-b", "type", "error", "same"} {
			cs = append(cs, fmt.Sprintf("%s %d", k, r.DirCounts[k]))
		}
		b.WriteString(`<div class="card"><h2>Directory compare<small>` + strings.Join(cs, " · ") + `</small></h2><div class="wrap"><table class="dir">`)
		for _, d := range visibleDiffs(r.Dir) {
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td></tr>`, e(d.Status), e(d.Path), e(d.Note))
		}
		b.WriteString(`</table></div></div>`)
	}
	segHTML := func(ss []seg, raw string) string {
		if ss == nil {
			return e(raw)
		}
		var sb strings.Builder
		for _, s := range ss {
			if s.changed {
				sb.WriteString(`<span class="w">` + e(s.text) + `</span>`)
			} else {
				sb.WriteString(e(s.text))
			}
		}
		return sb.String()
	}
	for _, f := range r.Files {
		fmt.Fprintf(&b, `<div class="card"><h2>%s → %s`, e(f.A), e(f.B))
		switch {
		case f.Identical:
			b.WriteString(`<small>identical</small>`)
		case f.Binary:
			fmt.Fprintf(&b, `<small>binary: %s</small>`, e(f.BinNote))
		default:
			fmt.Fprintf(&b, `<small><span class="add">+%d</span> <span class="rem">−%d</span> · %d hunk(s) · %.1f%% similar</small>`,
				f.Stats.Added, f.Stats.Removed, f.Stats.Hunks, f.Stats.Similarity)
		}
		b.WriteString(`</h2>`)
		if len(f.Hunks) > 0 {
			b.WriteString(`<div class="wrap"><table>`)
			detectMoves(f.Hunks)
			for _, h := range f.Hunks {
				fmt.Fprintf(&b, `<tr class="h"><td colspan="4">%s</td></tr>`, e(h.header()))
				for _, row := range sideRows(h) {
					l, rr := "", ""
					if row.left != nil && row.left.Op == opEq {
						fmt.Fprintf(&b, `<tr><td class="n">%d</td><td>%s</td><td class="n sep">%d</td><td>%s</td></tr>`,
							row.left.ANo, e(row.left.Text), row.right.BNo, e(row.right.Text))
						continue
					}
					ln, rn := "", ""
					lc, rc := "", ""
					if row.left != nil {
						ln, l, lc = strconv.Itoa(row.left.ANo), segHTML(row.lsegs, row.left.Text), ` class="d"`
						if isMoved(row.left) {
							l, lc = e(row.left.Text), ` class="mv" title="moved"`
						}
					}
					if row.right != nil {
						rn, rr, rc = strconv.Itoa(row.right.BNo), segHTML(row.rsegs, row.right.Text), ` class="i"`
						if isMoved(row.right) {
							rr, rc = e(row.right.Text), ` class="mv" title="moved"`
						}
					}
					fmt.Fprintf(&b, `<tr><td class="n">%s</td><td%s>%s</td><td class="n sep">%s</td><td%s>%s</td></tr>`, ln, lc, l, rn, rc, rr)
				}
			}
			b.WriteString(`</table></div>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`<footer>OFileDiff v` + VERSION + ` · Owl Core Suite · owlsec.org</footer></main></body></html>` + "\n")
	return b.String()
}

func writeOut(content, path string) error {
	if path == "" || path == "-" {
		fmt.Print(content)
		return nil
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// buildReportFor diffs two files or two directories into a report.
func buildReportFor(pa, pb string) (report, error) {
	r := newReport()
	fa, err := os.Stat(pa)
	if err != nil {
		return r, err
	}
	fb, err := os.Stat(pb)
	if err != nil {
		return r, err
	}
	if fa.IsDir() != fb.IsDir() {
		return r, errors.New("compare a file with a file, or a directory with a directory")
	}
	if fa.IsDir() {
		rs, _ := compareDirs(pa, pb)
		r.Dir, r.DirCounts = rs, dirCounts(rs)
		for _, d := range rs {
			if d.Status == "changed" && d.Note == "" {
				a, e1 := loadFile(filepath.Join(pa, d.Path))
				b, e2 := loadFile(filepath.Join(pb, d.Path))
				if e1 == nil && e2 == nil {
					fr := fileReportOf(a, b)
					fr.A, fr.B = "a/"+d.Path, "b/"+d.Path
					r.Files = append(r.Files, fr)
				}
			}
		}
		return r, nil
	}
	a, err := loadFile(pa)
	if err != nil {
		return r, err
	}
	b, err := loadFile(pb)
	if err != nil {
		return r, err
	}
	r.Files = []fileReport{fileReportOf(a, b)}
	return r, nil
}

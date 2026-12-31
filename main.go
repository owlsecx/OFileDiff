// ============================================================
//
//	OFileDiff — Text · Binary · Directory Diff & Unified Patch
//	Author  : khaled.s.haddad
//	Website : owlsec.org
//	Language: Go (stdlib only) — OWL suite
//
//	Linear-space Myers diff with GNU-compatible unified output (including
//	"\ No newline at end of file"), whitespace / case / blank-line
//	options, word-level highlighting, side-by-side view, diffstat,
//	JSON and self-contained HTML reports, binary diff (prefix/suffix
//	alignment + patched byte ranges), recursive directory compare with a
//	-ruN style patch, and a built-in patch applier (offset search,
//	-p N, reverse, dry run, path-traversal guard).
//
// ============================================================
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const APPNAME = "OFileDiff"

const SUITE = "Owl Core Suite"

const TAGLINE = "Text · Binary · Directory Diff & Unified Patch"

const SUBLINE = "Myers/Patience · Moved · Semantic · 3-Way Merge · Patch · Snapshot · HTML"

const VERSION = "2.0.0"

const AUTHOR = "khaled.s.haddad"

const WEBSITE = "owlsec.org"

// ====================================================================
//  CLI
// ====================================================================

func usage() {
	banner()
	fmt.Print(`USAGE:
  OFileDiff [flags] A B            compare two files or two directories
  OFileDiff --apply PATCH [flags]  apply a unified patch
  With no arguments the interactive TUI starts. "-" reads A or B from stdin.

COMPARE:
  -u, --context N        Lines of context (default 3)
  -w, --ignore-all-space Ignore all whitespace
  -b, --ignore-space-change  Ignore changes in the amount of whitespace
  -i, --ignore-case      Ignore case
  -B, --ignore-blank-lines   Ignore changes that only add / remove blank lines
  --strip-trailing-cr    Treat CRLF and LF line endings as equal
  --patience             Patience algorithm: anchors on unique lines (cleaner code diffs)
  --no-moved             Do not colour moved blocks (default: moved lines are magenta / cyan)
  --semantic             Compare JSON / YAML as data: key paths, order-insensitive,
                         list items matched by name / id
  -q, --brief            Only report whether the inputs differ
  --exclude GLOB         Directory mode: skip names / paths matching GLOB (repeatable)

OUTPUT (default: coloured diff on a terminal, plain unified patch when piped):
  -y, --side-by-side     Two-column view (--width N, default $COLUMNS or 160)
  --stat                 diffstat summary
  --format FMT           unified | json | html
  --output FILE          Write the result to FILE

PATCH:
  --apply FILE           Apply a unified / -ruN patch (refuses paths outside --dir)
  -p N                   Strip N leading path components (like patch -pN)
  -R, --reverse          Undo the patch
  --dry-run              Check that every hunk applies, change nothing
  --dir DIR              Directory to apply in (default .)

MERGE:
  --merge BASE A B       3-way merge; conflicts get <<<<<<< ======= >>>>>>> markers
  --diff3                Also show the base text inside conflicts (||||||| base)

INTEGRITY:
  --snapshot DIR         Write a SHA-256 manifest of DIR (to --output or stdout)
  --verify MANIFEST [DIR]  Report files modified / added / removed / re-permissioned since

OTHER:
  --demo                 sshd_config hardening example
  --selftest             Minimality, round-trip and GNU-patch compatibility tests
  --no-color             Disable colours
  --version              Print version

EXIT CODES (like diff):
  0 identical / patch applied · 1 differences found · 2 trouble

EXAMPLES:
  OFileDiff old.conf new.conf
  OFileDiff -w -y app_v1.py app_v2.py
  OFileDiff -r src-1.0 src-1.1 > upgrade.patch        # directories → -ruN patch
  OFileDiff --apply upgrade.patch -p 1 --dir src-1.0 --dry-run
  OFileDiff --format html --output diff.html release-a release-b
  OFileDiff --semantic deploy-old.yaml deploy-new.yaml
  OFileDiff --merge base.conf mine.conf theirs.conf --output merged.conf
  OFileDiff --snapshot /etc --output etc.manifest.json   # later: OFileDiff --verify etc.manifest.json
`)
}

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }

func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// parseInterleaved lets flags appear before or after positional paths.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func main() {
	os.Exit(run())
}

func run() int {
	fs := flag.NewFlagSet(APPNAME, flag.ContinueOnError)
	fs.Usage = usage
	var ex multiFlag
	fs.IntVar(&opt.ctx, "u", 3, "")
	fs.IntVar(&opt.ctx, "context", 3, "")
	fs.BoolVar(&opt.ignoreAllWS, "w", false, "")
	fs.BoolVar(&opt.ignoreAllWS, "ignore-all-space", false, "")
	fs.BoolVar(&opt.ignoreWSAmt, "b", false, "")
	fs.BoolVar(&opt.ignoreWSAmt, "ignore-space-change", false, "")
	fs.BoolVar(&opt.ignoreCase, "i", false, "")
	fs.BoolVar(&opt.ignoreCase, "ignore-case", false, "")
	fs.BoolVar(&opt.ignoreBlank, "B", false, "")
	fs.BoolVar(&opt.ignoreBlank, "ignore-blank-lines", false, "")
	fs.BoolVar(&opt.stripCR, "strip-trailing-cr", false, "")
	var brief, sbs, stat, rev, dry, demo, self, nocol, ver, recursive bool
	fs.BoolVar(&brief, "q", false, "")
	fs.BoolVar(&brief, "brief", false, "")
	fs.BoolVar(&sbs, "y", false, "")
	fs.BoolVar(&sbs, "side-by-side", false, "")
	fs.BoolVar(&stat, "stat", false, "")
	fs.BoolVar(&rev, "R", false, "")
	fs.BoolVar(&rev, "reverse", false, "")
	fs.BoolVar(&dry, "dry-run", false, "")
	fs.BoolVar(&demo, "demo", false, "")
	fs.BoolVar(&self, "selftest", false, "")
	fs.BoolVar(&nocol, "no-color", false, "")
	fs.BoolVar(&ver, "version", false, "")
	fs.BoolVar(&recursive, "r", false, "") // accepted for diff muscle memory; directories are always recursive
	width := fs.Int("width", termWidth(), "")
	format := fs.String("format", "", "")
	output := fs.String("output", "", "")
	apply := fs.String("apply", "", "")
	strip := fs.Int("p", 0, "")
	dir := fs.String("dir", ".", "")
	fs.Var(&ex, "exclude", "")
	fs.BoolVar(&opt.patience, "patience", false, "")
	noMoved := fs.Bool("no-moved", false, "")
	mergeBase := fs.String("merge", "", "")
	diff3 := fs.Bool("diff3", false, "")
	snap := fs.String("snapshot", "", "")
	verify := fs.String("verify", "", "")
	semantic := fs.Bool("semantic", false, "")
	args, err := parseInterleaved(fs, os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	excludes = ex
	opt.colorMoved = !*noMoved
	if nocol || *output != "" {
		noColor = noColor || nocol
	}
	switch {
	case ver:
		fmt.Printf("%s v%s — %s\n", APPNAME, VERSION, TAGLINE)
		return 0
	case self:
		if runSelfTest() != 0 {
			return 2
		}
		return 0
	case demo:
		banner()
		runDemo()
		return 0
	case *apply != "":
		data, err := os.ReadFile(*apply)
		if err != nil {
			errMsg(err.Error())
			return 2
		}
		reps, err := applyPatch(string(data), *dir, *strip, rev, dry)
		if err != nil {
			errMsg(err.Error())
			return 2
		}
		if printApply(reps, dry) > 0 {
			return 1
		}
		return 0
	case *snap != "":
		m, warns, err := snapshot(*snap)
		if err != nil {
			errMsg(err.Error())
			return 2
		}
		b, _ := json.MarshalIndent(m, "", "  ")
		if err := writeOut(string(b)+"\n", *output); err != nil {
			errMsg(err.Error())
			return 2
		}
		for _, w := range warns {
			fmt.Fprintln(os.Stderr, "warning: "+w)
		}
		fmt.Fprintf(os.Stderr, "# snapshot of %s: %d entries\n", m.Root, len(m.Files))
		return 0
	case *verify != "":
		m, err := loadManifest(*verify)
		if err != nil {
			errMsg(err.Error())
			return 2
		}
		root := m.Root
		if len(args) > 0 {
			root = args[0]
		}
		rows, same, err := verifyManifest(m, root)
		if err != nil {
			errMsg(err.Error())
			return 2
		}
		if *format == "json" {
			if rows == nil {
				rows = []verifyRow{}
			}
			b, _ := json.MarshalIndent(map[string]any{"manifest": *verify, "root": root, "unchanged": same, "changes": rows}, "", "  ")
			writeOut(string(b)+"\n", *output)
		} else {
			banner()
			sectionHeader("Integrity Verify")
			printVerify(m, root, rows, same)
		}
		if len(rows) > 0 {
			return 1
		}
		return 0
	case *mergeBase != "":
		if len(args) != 2 {
			errMsg("--merge BASE needs the two edited versions: A B")
			return 2
		}
		files := make([]textFile, 3)
		for i, p := range []string{*mergeBase, args[0], args[1]} {
			t, err := loadFile(p)
			if err != nil {
				errMsg(err.Error())
				return 2
			}
			if t.binary {
				errMsg(p + ": binary files cannot be merged line by line")
				return 2
			}
			files[i] = t
		}
		r := merge3(files[0], files[1], files[2], args[0], args[1], *diff3)
		if *output != "" || noColor {
			if err := writeOut(string(r.bytes()), *output); err != nil {
				errMsg(err.Error())
				return 2
			}
		} else {
			banner()
			sectionHeader(fmt.Sprintf("3-Way Merge — %d auto-merged chunk(s), %d conflict(s)", r.clean, r.conflicts))
			printMerge(r, 0)
		}
		if r.conflicts > 0 {
			fmt.Fprintf(os.Stderr, "# %d conflict(s) — resolve the <<<<<<< ======= >>>>>>> blocks\n", r.conflicts)
			return 1
		}
		return 0
	case len(args) == 0:
		mainMenu()
		return 0
	case len(args) != 2:
		errMsg("need exactly two paths (A B) — see --help")
		return 2
	}
	if *format != "" && *format != "unified" && *format != "json" && *format != "html" {
		errMsg("unknown --format " + *format + " (unified|json|html)")
		return 2
	}
	pa, pb := args[0], args[1]
	isDir := func(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }
	// diff convention: a file against a directory means the same name inside it
	if !isDir(pa) && isDir(pb) {
		pb = filepath.Join(pb, filepath.Base(pa))
	} else if isDir(pa) && !isDir(pb) && pb != "-" {
		pa = filepath.Join(pa, filepath.Base(pb))
	}
	tty := !noColor && *output == ""
	if *semantic {
		cs, err := semanticFiles(pa, pb)
		if err != nil {
			errMsg(err.Error())
			return 2
		}
		if *format == "json" {
			b, _ := json.MarshalIndent(map[string]any{"a": pa, "b": pb, "changes": cs}, "", "  ")
			writeOut(string(b)+"\n", *output)
		} else if tty {
			banner()
			sectionHeader("Semantic Diff")
			printSemantic(pa, pb, cs)
		} else {
			var sb strings.Builder
			for _, c := range cs {
				switch c.Kind {
				case "added":
					fmt.Fprintf(&sb, "added    %s: %s\n", c.Path, compact(c.New))
				case "removed":
					fmt.Fprintf(&sb, "removed  %s: %s\n", c.Path, compact(c.Old))
				default:
					fmt.Fprintf(&sb, "%-8s %s: %s -> %s\n", c.Kind, c.Path, compact(c.Old), compact(c.New))
				}
			}
			writeOut(sb.String(), *output)
		}
		if len(cs) > 0 {
			return 1
		}
		return 0
	}

	if *format == "json" || *format == "html" {
		r, err := buildReportFor(pa, pb)
		if err != nil {
			errMsg(err.Error())
			return 2
		}
		out := r.json()
		if *format == "html" {
			out = r.html()
		}
		if err := writeOut(out, *output); err != nil {
			errMsg(err.Error())
			return 2
		}
		for _, f := range r.Files {
			if !f.Identical {
				return 1
			}
		}
		for _, d := range r.Dir {
			if d.Status != "same" {
				return 1
			}
		}
		return 0
	}

	if isDir(pa) && isDir(pb) {
		rs, warns := compareDirs(pa, pb)
		differs := false
		for _, r := range rs {
			if r.Status != "same" {
				differs = true
			}
		}
		switch {
		case brief:
			for _, r := range visibleDiffs(rs) {
				fmt.Printf("%-8s %s\n", r.Status, r.Path)
			}
		case stat:
			total := 0
			for _, r := range rs {
				if r.Status != "changed" || r.Note != "" {
					continue
				}
				a, e1 := loadFile(filepath.Join(pa, r.Path))
				b, e2 := loadFile(filepath.Join(pb, r.Path))
				if e1 != nil || e2 != nil || a.binary || b.binary {
					fmt.Printf(" %s | Bin\n", r.Path)
					continue
				}
				ed := diffLines(a, b)
				st := statsOf(a, b, ed, buildHunks(a, b, ed, opt.ctx))
				total++
				fmt.Println(statLine(r.Path, st.Added, st.Removed, 40, tty))
			}
			c := dirCounts(rs)
			fmt.Printf(" %d file(s) changed, %d only in A, %d only in B\n", total, c["only-a"], c["only-b"])
		case tty && !sbs:
			banner()
			sectionHeader("Directory Compare")
			printDir(pa, pb, rs, warns, 0)
		default:
			if err := writeOut(dirPatch(pa, pb, rs), *output); err != nil {
				errMsg(err.Error())
				return 2
			}
			for _, w := range warns {
				fmt.Fprintln(os.Stderr, "warning: "+w)
			}
		}
		if differs {
			return 1
		}
		return 0
	}

	a, err := loadFile(pa)
	if err != nil {
		errMsg(err.Error())
		return 2
	}
	b, err := loadFile(pb)
	if err != nil {
		errMsg(err.Error())
		return 2
	}
	if a.binary || b.binary {
		same := bytes.Equal(a.data, b.data)
		switch {
		case same && !tty:
		case !tty || brief:
			if !same {
				fmt.Printf("Binary files %s and %s differ\n", pa, pb)
			}
		default:
			banner()
			sectionHeader("Binary Diff")
			printBinary(a, b, 8)
		}
		if same {
			return 0
		}
		return 1
	}
	ed := diffLines(a, b)
	hs := buildHunks(a, b, ed, opt.ctx)
	if len(hs) == 0 {
		return 0
	}
	switch {
	case brief:
		fmt.Printf("Files %s and %s differ\n", pa, pb)
	case stat:
		st := statsOf(a, b, ed, hs)
		fmt.Println(statLine(filepath.Base(pb), st.Added, st.Removed, 40, tty))
		fmt.Printf(" 1 file changed, %d insertion(s)(+), %d deletion(s)(-) · %.1f%% similar\n", st.Added, st.Removed, st.Similarity)
	case sbs:
		printSideBySide(a, b, hs, *width)
	case tty:
		printUnifiedOrdered(a, b, hs, 0)
	default:
		if err := writeOut(unifiedText(a, b, "", "", hs), *output); err != nil {
			errMsg(err.Error())
			return 2
		}
	}
	return 1
}

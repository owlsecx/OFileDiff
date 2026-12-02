package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ====================================================================
//  INTERACTIVE TUI
// ====================================================================

type tuiAction struct {
	name, desc string
	fn         func()
}

var tuiActions []tuiAction

func init() {
	tuiActions = []tuiAction{
		{"Text diff", "coloured unified view + word highlight", uiTextDiff},
		{"Side-by-side view", "two columns with line numbers", uiSideBySide},
		{"Write unified patch", "file or directory → .patch", uiWritePatch},
		{"Apply a patch", "dry run · apply · reverse · -p N", uiApply},
		{"Diff statistics", "diffstat · similarity · hunks", uiStats},
		{"Binary diff", "alignment · ranges · hex view", uiBinary},
		{"Directory compare", "changed · only-A/B · type changes", uiDirCompare},
		{"Semantic diff", "JSON / YAML compared as data", uiSemantic},
		{"3-way merge", "base + two edits → merged + conflicts", uiMerge},
		{"Snapshot a directory", "SHA-256 integrity manifest", uiSnapshot},
		{"Verify a snapshot", "what changed since the manifest", uiVerify},
		{"HTML report", "self-contained side-by-side page", uiHTML},
		{"Options", "context · whitespace · case · blank lines", uiOptions},
		{"Run demo", "sshd_config hardening diff", runDemo},
		{"Self-test", "minimality · round-trip · GNU patch", func() { sectionHeader("Self-Test"); runSelfTest() }},
	}
}

func mainMenu() {
	for {
		clear()
		banner()
		fmt.Println("  " + col("⬡  Main Menu", B+CY) + col("     "+opt.String(), DIM))
		fmt.Println()
		for i, a := range tuiActions {
			fmt.Println("  " + col(pad(fmt.Sprintf("[%d]", i+1), 4), CY+B) + "  " +
				col(pad(a.name, 26), W) + col("─ "+a.desc, DIM))
		}
		fmt.Println()
		fmt.Println("  " + col(pad("[H]", 4), YLW+B) + "  " + col(pad("Help & Usage", 26), W) + col("─ How to use, every option, CLI flags & examples", DIM))
		fmt.Println("  " + col(pad("[0]", 4), R+B) + "  " + col(pad("Exit", 26), W) + col("─ Quit "+APPNAME, DIM))
		fmt.Println()
		rule()
		c := strings.TrimLeft(prompt("Select option"), "0")
		if c == "" {
			clear()
			okMsg("Goodbye.")
			return
		}
		if strings.EqualFold(c, "h") || strings.EqualFold(c, "help") || c == "?" {
			tuiHelp()
			continue
		}
		n, err := strconv.Atoi(c)
		if err != nil || n < 1 || n > len(tuiActions) {
			errMsg("Unknown option")
			pause()
			continue
		}
		clear()
		banner()
		tuiActions[n-1].fn()
		pause()
	}
}

func askPair() (textFile, textFile, bool) {
	pa := prompt("file A (original)")
	a, err := loadFile(pa)
	if err != nil {
		errMsg(err.Error())
		return textFile{}, textFile{}, false
	}
	pb := prompt("file B (modified)")
	b, err := loadFile(pb)
	if err != nil {
		errMsg(err.Error())
		return textFile{}, textFile{}, false
	}
	return a, b, true
}

func uiTextDiff() {
	sectionHeader("Text Diff")
	a, b, ok := askPair()
	if !ok {
		return
	}
	fmt.Println()
	if a.binary || b.binary {
		warnMsg("binary content — showing the binary diff")
		printBinary(a, b, 4)
		return
	}
	hs := buildHunks(a, b, diffLines(a, b), opt.ctx)
	if len(hs) == 0 {
		okMsg("Files are identical (" + opt.String() + ")")
		return
	}
	printUnifiedOrdered(a, b, hs, 400)
}

func uiSideBySide() {
	sectionHeader("Side-by-Side View")
	a, b, ok := askPair()
	if !ok {
		return
	}
	if a.binary || b.binary {
		warnMsg("binary content — use the binary diff")
		return
	}
	hs := buildHunks(a, b, diffLines(a, b), opt.ctx)
	if len(hs) == 0 {
		okMsg("Files are identical")
		return
	}
	fmt.Println()
	printSideBySide(a, b, hs, termWidth())
}

func uiWritePatch() {
	sectionHeader("Write Unified Patch")
	pa, pb := prompt("A (file or directory)"), prompt("B (file or directory)")
	out := prompt("output patch file (blank = out.patch)")
	if out == "" {
		out = "out.patch"
	}
	text, err := patchFor(pa, pb)
	if err != nil {
		errMsg(err.Error())
		return
	}
	if text == "" {
		okMsg("No differences — no patch written")
		return
	}
	if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
		errMsg(err.Error())
		return
	}
	okMsg(fmt.Sprintf("wrote %s (%d lines)", out, strings.Count(text, "\n")))
	if fi, err := os.Stat(pa); err == nil && fi.IsDir() {
		info("apply inside a copy of A with: OFileDiff --apply " + out + " -p 1   (or: patch -p1 < " + out + ")")
	} else {
		info("apply with: OFileDiff --apply " + out + "   (or: patch -p0 < " + out + ")")
	}
}

// patchFor builds a unified patch for two files or two directories.
func patchFor(pa, pb string) (string, error) {
	fa, errA := os.Stat(pa)
	fb, errB := os.Stat(pb)
	if errA != nil {
		return "", errA
	}
	if errB != nil {
		return "", errB
	}
	if fa.IsDir() && fb.IsDir() {
		rs, _ := compareDirs(pa, pb)
		return dirPatch(pa, pb, rs), nil
	}
	a, err := loadFile(pa)
	if err != nil {
		return "", err
	}
	b, err := loadFile(pb)
	if err != nil {
		return "", err
	}
	if a.binary || b.binary {
		if bytes.Equal(a.data, b.data) {
			return "", nil
		}
		return fmt.Sprintf("Binary files %s and %s differ\n", pa, pb), nil
	}
	return unifiedText(a, b, "", "", buildHunks(a, b, diffLines(a, b), opt.ctx)), nil
}

func uiApply() {
	sectionHeader("Apply a Patch")
	p := prompt("patch file")
	data, err := os.ReadFile(p)
	if err != nil {
		errMsg(err.Error())
		return
	}
	dir := prompt("apply inside directory (blank = .)")
	if dir == "" {
		dir = "."
	}
	strip, _ := strconv.Atoi(prompt("strip leading path components -p (blank = 0)"))
	rev := strings.HasPrefix(strings.ToLower(prompt("reverse (undo) the patch? [y/N]")), "y")
	reps, err := applyPatch(string(data), dir, strip, rev, true)
	if err != nil {
		errMsg(err.Error())
		return
	}
	fmt.Println()
	if printApply(reps, true) > 0 {
		warnMsg("dry run failed — nothing changed")
		return
	}
	if !strings.HasPrefix(strings.ToLower(prompt("dry run clean — apply for real? [y/N]")), "y") {
		info("nothing changed")
		return
	}
	reps, _ = applyPatch(string(data), dir, strip, rev, false)
	printApply(reps, false)
}

func uiStats() {
	sectionHeader("Diff Statistics")
	a, b, ok := askPair()
	if !ok {
		return
	}
	if a.binary || b.binary {
		printBinary(a, b, 2)
		return
	}
	ed := diffLines(a, b)
	hs := buildHunks(a, b, ed, opt.ctx)
	st := statsOf(a, b, ed, hs)
	fmt.Println()
	table([]string{"METRIC", "VALUE"}, [][]string{
		{"lines in A", strconv.Itoa(st.ALines)},
		{"lines in B", strconv.Itoa(st.BLines)},
		{"unchanged", strconv.Itoa(st.Unchanged)},
		{"removed (-)", col(strconv.Itoa(st.Removed), R)},
		{"added (+)", col(strconv.Itoa(st.Added), GRN)},
		{"hunks", strconv.Itoa(st.Hunks)},
		{"edit distance", strconv.Itoa(st.Added + st.Removed)},
		{"similarity", fmt.Sprintf("%.2f%%", st.Similarity)},
	})
	fmt.Println()
	fmt.Println("  " + statLine(filepath.Base(b.name), st.Added, st.Removed, 40, true))
}

func uiBinary() {
	sectionHeader("Binary Diff")
	a, b, ok := askPair()
	if !ok {
		return
	}
	fmt.Println()
	printBinary(a, b, 8)
}

func uiDirCompare() {
	sectionHeader("Directory Compare")
	ra, rb := prompt("directory A"), prompt("directory B")
	if g := prompt("exclude globs, space separated (blank = none)"); g != "" {
		excludes = strings.Fields(g)
	}
	t := time.Now()
	rs, warns := compareDirs(ra, rb)
	fmt.Println()
	printDir(ra, rb, rs, warns, 80)
	info(fmt.Sprintf("compared in %s (size check first, then streamed byte compare)", time.Since(t).Round(time.Millisecond)))
}

func uiSemantic() {
	sectionHeader("Semantic Diff")
	pa, pb := prompt("A (.json / .yaml)"), prompt("B (.json / .yaml)")
	cs, err := semanticFiles(pa, pb)
	if err != nil {
		errMsg(err.Error())
		return
	}
	fmt.Println()
	printSemantic(pa, pb, cs)
}

func uiMerge() {
	sectionHeader("3-Way Merge")
	ps := []string{prompt("base (common ancestor)"), prompt("A (yours)"), prompt("B (theirs)")}
	var fs []textFile
	for _, p := range ps {
		t, err := loadFile(p)
		if err != nil {
			errMsg(err.Error())
			return
		}
		fs = append(fs, t)
	}
	r := merge3(fs[0], fs[1], fs[2], ps[1], ps[2], strings.HasPrefix(strings.ToLower(prompt("show base in conflicts (diff3 style)? [y/N]")), "y"))
	fmt.Println()
	kv("Auto-merged", strconv.Itoa(r.clean)+" chunk(s)")
	kv("Conflicts", strconv.Itoa(r.conflicts))
	fmt.Println()
	printMerge(r, 300)
	if out := prompt("save merged result to (blank = don't)"); out != "" {
		if err := os.WriteFile(out, r.bytes(), 0o644); err != nil {
			errMsg(err.Error())
		} else {
			okMsg("wrote " + out)
		}
	}
}

func uiSnapshot() {
	sectionHeader("Snapshot a Directory")
	d := prompt("directory")
	out := prompt("manifest file (blank = ofilediff-manifest.json)")
	if out == "" {
		out = "ofilediff-manifest.json"
	}
	t := time.Now()
	m, warns, err := snapshot(d)
	if err != nil {
		errMsg(err.Error())
		return
	}
	for _, w := range warns {
		warnMsg(w)
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(out, append(b, '\n'), 0o644); err != nil {
		errMsg(err.Error())
		return
	}
	okMsg(fmt.Sprintf("%d entries hashed in %s → %s", len(m.Files), time.Since(t).Round(time.Millisecond), out))
	info("keep the manifest somewhere the monitored system cannot write to")
}

func uiVerify() {
	sectionHeader("Verify a Snapshot")
	m, err := loadManifest(prompt("manifest file"))
	if err != nil {
		errMsg(err.Error())
		return
	}
	root := prompt("directory (blank = " + m.Root + ")")
	if root == "" {
		root = m.Root
	}
	rows, same, err := verifyManifest(m, root)
	if err != nil {
		errMsg(err.Error())
		return
	}
	fmt.Println()
	printVerify(m, root, rows, same)
}

func uiHTML() {
	sectionHeader("HTML Report")
	pa, pb := prompt("A (file or directory)"), prompt("B (file or directory)")
	out := prompt("output (blank = ofilediff-report.html)")
	if out == "" {
		out = "ofilediff-report.html"
	}
	r, err := buildReportFor(pa, pb)
	if err != nil {
		errMsg(err.Error())
		return
	}
	if err := writeOut(r.html(), out); err != nil {
		errMsg(err.Error())
		return
	}
	okMsg("wrote " + out)
}

func uiOptions() {
	sectionHeader("Options")
	kv("Current", opt.String())
	fmt.Println()
	if v := prompt(fmt.Sprintf("context lines (blank = %d)", opt.ctx)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			opt.ctx = n
		}
	}
	yes := func(q string, cur bool) bool {
		v := strings.ToLower(prompt(fmt.Sprintf("%s [y/n] (blank = %v)", q, map[bool]string{true: "y", false: "n"}[cur])))
		switch v {
		case "y", "yes":
			return true
		case "n", "no":
			return false
		}
		return cur
	}
	opt.ignoreAllWS = yes("ignore all whitespace (-w)", opt.ignoreAllWS)
	if !opt.ignoreAllWS {
		opt.ignoreWSAmt = yes("ignore changes in amount of whitespace (-b)", opt.ignoreWSAmt)
	}
	opt.ignoreCase = yes("ignore case (-i)", opt.ignoreCase)
	opt.ignoreBlank = yes("ignore blank-line-only changes (-B)", opt.ignoreBlank)
	opt.stripCR = yes("strip trailing CR (CRLF vs LF)", opt.stripCR)
	opt.patience = yes("patience algorithm (cleaner code diffs)", opt.patience)
	opt.colorMoved = yes("colour moved blocks", opt.colorMoved)
	okMsg(opt.String())
}

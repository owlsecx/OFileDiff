package main

import (
	"fmt"
	"strings"
)

// ---------------------------------------------------------------------------
// Help & Usage  (interactive menu [H])
// Page 1: in-app guide (what the tool does, every menu option, tips).
// Page 2: the full command-line reference (same text as --help).
// ---------------------------------------------------------------------------

type owlHelpItem struct{ key, text string }

func owlHelpWrap(s string, width int) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := ""
		for _, w := range words {
			if cur != "" && len([]rune(cur))+1+len([]rune(w)) > width {
				out = append(out, cur)
				cur = w
			} else if cur == "" {
				cur = w
			} else {
				cur += " " + w
			}
		}
		out = append(out, cur)
	}
	return out
}

func owlHelpTitle(t string) {
	fmt.Println()
	fmt.Println("  " + col("▸ "+t, B+CY))
}

func owlHelpPara(lines []string) {
	for _, l := range lines {
		for _, w := range owlHelpWrap(l, 60) {
			fmt.Println("    " + col(w, W))
		}
	}
}

func owlHelpRows(items []owlHelpItem) {
	kw := 0
	for _, it := range items {
		if n := len([]rune(it.key)); n > kw {
			kw = n
		}
	}
	for _, it := range items {
		k := "[" + it.key + "]" + strings.Repeat(" ", kw-len([]rune(it.key)))
		for i, w := range owlHelpWrap(it.text, 56-kw) {
			if i == 0 {
				fmt.Println("    " + col(k, YLW+B) + "  " + col(w, W))
			} else {
				fmt.Println("    " + strings.Repeat(" ", kw+2) + "  " + col(w, W))
			}
		}
	}
}

func owlHelpRule() { fmt.Println(col(strings.Repeat("─", 66), CY)) }

func tuiHelp() {
	clear()
	banner()
	owlHelpRule()
	fmt.Println("  " + col("⬡  Help & Usage — "+APPNAME, B+CY))
	owlHelpRule()
	owlHelpTitle("WHAT IT DOES")
	owlHelpPara(owlHelpAbout)
	owlHelpTitle("HOW TO USE THE MENU")
	owlHelpPara(owlHelpFlow)
	owlHelpTitle("MENU OPTIONS")
	owlHelpRows(owlHelpMenu)
	owlHelpTitle("TIPS")
	owlHelpRows(owlHelpTips)
	fmt.Println()
	owlHelpRule()
	fmt.Println("  " + col("Next page: command-line flags & copy-paste examples", DIM))
	pause()
	clear()
	owlHelpCLI()
	fmt.Println()
	fmt.Println("  " + col("Tip: the same reference is printed by  "+APPNAME+" --help", DIM))
	pause()
}

var owlHelpAbout = []string{
	"OFileDiff compares files and folders. It produces GNU-compatible unified diffs and patches with colour, word-level highlighting and moved-block detection. It also applies patches (dry-run, reverse, -p N), compares binary files byte by byte, compares whole directory trees, and compares JSON / YAML as data (key order and formatting are ignored). It can do a 3-way merge with conflict markers like git, take a SHA-256 snapshot of a folder to detect later tampering, and write a self-contained HTML report.",
}

var owlHelpFlow = []string{
	"Type the number of an option and press Enter. Most options ask for A (the original) and B (the modified version). The menu header shows the current diff options; change them with [13]. They apply to every later diff. [H] opens this help, [0] or a blank line quits.",
}

var owlHelpMenu = []owlHelpItem{
	{"1", "Text diff: enter file A and file B. Shows a coloured unified diff with the changed words highlighted."},
	{"2", "Side-by-side view: A and B in two columns with line numbers."},
	{"3", "Write unified patch: enter A and B (files or directories) and the patch file name (blank = out.patch). The result works with GNU patch and git apply."},
	{"4", "Apply a patch: enter the patch file, the folder to apply it in (blank = .), the -p strip level (blank = 0) and whether to reverse (undo) it. It always does a dry run first and asks y/N before changing files."},
	{"5", "Diff statistics: diffstat (+/- per file), similarity percentage and number of hunks."},
	{"6", "Binary diff: enter two binary files. Shows the changed byte ranges and a side-by-side hex view."},
	{"7", "Directory compare: enter directory A and B and optional names to skip (e.g. .git node_modules). Lists changed files, files only in A or only in B, and type changes."},
	{"8", "Semantic diff: enter two .json or .yaml files. Compares them as data and lists changed keys and values."},
	{"9", "3-way merge: enter base (common ancestor), A (yours) and B (theirs). Choose y to show the base in conflicts (diff3 style) and, optionally, a file to save the merged result."},
	{"10", "Snapshot a directory: enter a folder and a manifest file (blank = ofilediff-manifest.json). Stores the SHA-256 of every file."},
	{"11", "Verify a snapshot: enter the manifest (and the folder if it moved). Shows files added, removed or modified since the snapshot."},
	{"12", "HTML report: enter A and B and an output file (blank = ofilediff-report.html) to get a single page you can open in any browser."},
	{"13", "Options: context lines, ignore whitespace (-w / -b), ignore case (-i), ignore blank lines (-B), strip CR (Windows line endings), patience algorithm and moved-block colouring."},
	{"14", "Run demo: an sshd_config hardening diff."},
	{"15", "Self-test: minimality, round-trip and GNU patch compatibility checks."},
}

var owlHelpTips = []owlHelpItem{
	{"*", "Files with Windows line endings look completely changed. Turn on strip CR in [13] (or use --strip-trailing-cr)."},
	{"*", "For code, the patience algorithm in [13] usually gives cleaner, easier-to-read diffs."},
	{"*", "Snapshot /etc or a web root after a clean install, then verify later to spot tampering."},
}

func owlHelpCLI() { usage() }

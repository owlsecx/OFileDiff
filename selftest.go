package main

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ====================================================================
//  DEMO + SELF-TEST
// ====================================================================

func demoPair() (textFile, textFile) {
	a := "# sshd_config (before)\nPort 22\nPermitRootLogin yes\nPasswordAuthentication yes\nX11Forwarding yes\n" +
		"MaxAuthTries 6\nClientAliveInterval 0\nSubsystem sftp /usr/lib/openssh/sftp-server\nUsePAM yes"
	b := "# sshd_config (hardened)\nPort 2222\nPermitRootLogin no\nPasswordAuthentication no\nPubkeyAuthentication yes\nX11Forwarding no\n" +
		"MaxAuthTries 3\nClientAliveInterval 300\nSubsystem sftp /usr/lib/openssh/sftp-server\nUsePAM yes\n"
	return newText("sshd_config.orig", []byte(a)), newText("sshd_config", []byte(b))
}

func runDemo() {
	sectionHeader("Demo — sshd_config hardening")
	a, b := demoPair()
	ed := diffLines(a, b)
	hs := buildHunks(a, b, ed, opt.ctx)
	printUnifiedOrdered(a, b, hs, 0)
	fmt.Println()
	st := statsOf(a, b, ed, hs)
	fmt.Println("  " + col(statLine("sshd_config", st.Added, st.Removed, 40, true), W))
	kv("Similarity", fmt.Sprintf("%.1f%%", st.Similarity))
	info("note the \"\\ No newline at end of file\" marker: the original lacked a final newline")
	fmt.Println()
	sectionHeader("Demo — side by side")
	printSideBySide(a, b, hs, min(termWidth(), 140))
}

// lcsLen is the O(nm) reference used to check that the diff is minimal.
func lcsLen(a, b []int) int {
	prev, cur := make([]int, len(b)+1), make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				cur[j] = prev[j-1] + 1
			} else {
				cur[j] = max(prev[j], cur[j-1])
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func runSelfTest() int {
	var rows [][]string
	fail, total := 0, 0
	check := func(name, expect, got string, ok bool) {
		total++
		res := col("PASS", GRN+B)
		if !ok {
			res = col("FAIL", R+B)
			fail++
		}
		rows = append(rows, []string{trunc(name, 38), trunc(expect, 24), trunc(got, 26), res})
	}
	saved := opt
	defer func() { opt = saved }()
	opt = options{ctx: 3}

	// Myers paper example: ABCABBA → CBABAC has D = 5
	toInts := func(s string) []int {
		var o []int
		for _, c := range s {
			o = append(o, int(c))
		}
		return o
	}
	ra, rb := diffInts(toInts("ABCABBA"), toInts("CBABAC"))
	d := 0
	for _, x := range ra {
		if x {
			d++
		}
	}
	for _, x := range rb {
		if x {
			d++
		}
	}
	check("Myers paper example (D=5)", "5", strconv.Itoa(d), d == 5)

	// random: minimal (vs LCS) and round-trip through our patch applier
	rng := rand.New(rand.NewSource(7))
	minimal, roundtrip := 0, 0
	const cases = 400
	for c := 0; c < cases; c++ {
		gen := func() textFile {
			n := rng.Intn(30)
			var ls []string
			for i := 0; i < n; i++ {
				ls = append(ls, string(rune('a'+rng.Intn(5))))
			}
			s := strings.Join(ls, "\n")
			if n > 0 && rng.Intn(3) > 0 {
				s += "\n"
			}
			return newText("x", []byte(s))
		}
		a, b := gen(), gen()
		ids := map[string]int{}
		conv := func(t textFile) []int {
			var o []int
			for i, l := range t.lines {
				if t.noEOL && i == len(t.lines)-1 {
					l += "\x00"
				}
				if _, ok := ids[l]; !ok {
					ids[l] = len(ids)
				}
				o = append(o, ids[l])
			}
			return o
		}
		ia, ib := conv(a), conv(b)
		xa, xb := diffInts(ia, ib)
		dd := 0
		for _, x := range xa {
			if x {
				dd++
			}
		}
		for _, x := range xb {
			if x {
				dd++
			}
		}
		if dd == len(ia)+len(ib)-2*lcsLen(ia, ib) {
			minimal++
		}
		opt.ctx = rng.Intn(4)
		hs := buildHunks(a, b, diffLines(a, b), opt.ctx)
		p := unifiedText(a, b, "a", "b", hs)
		got := a.data
		if p != "" {
			fps, err := parsePatch(p)
			if err == nil {
				if res, err := applyHunks(a, fps[0].hunks); err == nil {
					got = res.bytes()
				}
			}
		}
		if bytes.Equal(got, b.data) {
			roundtrip++
		}
	}
	opt.ctx = 3
	check("random diffs are minimal (vs LCS)", fmt.Sprintf("%d/%d", cases, cases), fmt.Sprintf("%d/%d", minimal, cases), minimal == cases)
	check("random patch round-trip (own applier)", fmt.Sprintf("%d/%d", cases, cases), fmt.Sprintf("%d/%d", roundtrip, cases), roundtrip == cases)

	// GNU conventions
	a := newText("a", []byte("x\ny\n"))
	b := newText("b", []byte("n1\nn2\nx\ny\n"))
	hs := buildHunks(a, b, diffLines(a, b), 0)
	check("insert at top header", "@@ -0,0 +1,2 @@", hs[0].header(), len(hs) == 1 && hs[0].header() == "@@ -0,0 +1,2 @@")
	a, b = newText("a", []byte("same\nlast")), newText("b", []byte("same\nlast\n"))
	p := unifiedText(a, b, "a", "b", buildHunks(a, b, diffLines(a, b), 3))
	check("missing final newline is a change", "-last \\ No newline / +last",
		strconv.Itoa(strings.Count(p, "No newline")), strings.Contains(p, "-last\n\\ No newline at end of file\n+last\n"))

	// options
	opt.ignoreAllWS = true
	a, b = newText("a", []byte("if (x==1) {\n")), newText("b", []byte("if ( x == 1 )  {\n"))
	hw := len(buildHunks(a, b, diffLines(a, b), 3))
	opt.ignoreAllWS, opt.ignoreCase = false, true
	a2, b2 := newText("a", []byte("Hello World\n")), newText("b", []byte("hello world\n"))
	hc := len(buildHunks(a2, b2, diffLines(a2, b2), 3))
	opt.ignoreCase, opt.ignoreBlank = false, true
	a3, b3 := newText("a", []byte("a\nb\n")), newText("b", []byte("a\n\n\nb\n"))
	hb := len(buildHunks(a3, b3, diffLines(a3, b3), 3))
	opt.ignoreBlank = false
	check("-w / -i / -B suppress hunks", "0 0 0", fmt.Sprint(hw, hc, hb), hw == 0 && hc == 0 && hb == 0)

	// word diff
	ls, rs := wordDiff("PermitRootLogin yes", "PermitRootLogin no")
	al := alignBlock([]hline{{Text: "X11Forwarding yes"}, {Text: "MaxAuthTries 6"}},
		[]hline{{Text: "PubkeyAuthentication yes"}, {Text: "X11Forwarding no"}, {Text: "MaxAuthTries 3"}})
	check("line alignment survives an inserted line", "[-1 0][0 1][1 2]", fmt.Sprint(al),
		fmt.Sprint(al) == "[[-1 0] [0 1] [1 2]]")
	check("word diff isolates the changed word", "yes → no", fmt.Sprint(ls, rs),
		len(ls) == 2 && ls[1].text == "yes" && ls[1].changed && !ls[0].changed && rs[1].text == "no")

	// applier: offsets, mismatch, traversal
	base := newText("t", []byte("1\n2\n3\n4\n5\n6\n7\n8\n9\n"))
	mod := newText("t", []byte("1\n2\n3\n4\nFIVE\n6\n7\n8\n9\n"))
	pp := unifiedText(base, mod, "t", "t", buildHunks(base, mod, diffLines(base, mod), 1))
	shifted := newText("t", []byte("0a\n0b\n1\n2\n3\n4\n5\n6\n7\n8\n9\n"))
	fps, _ := parsePatch(pp)
	res, err := applyHunks(shifted, fps[0].hunks)
	check("applier finds hunk at offset +2", "offset 2", fmt.Sprint(res.offsets, err), err == nil && len(res.offsets) == 1 && res.offsets[0] == 2 &&
		strings.Contains(string(res.bytes()), "4\nFIVE\n6"))
	_, err = applyHunks(newText("t", []byte("x\ny\n")), fps[0].hunks)
	check("applier rejects a non-matching hunk", "error", fmt.Sprint(err != nil), err != nil)
	dir, _ := os.MkdirTemp("", "ofilediff-")
	defer os.RemoveAll(dir)
	evil := "--- a/../../etc/passwd\n+++ b/../../etc/passwd\n@@ -1 +1 @@\n-root\n+owned\n"
	reps, _ := applyPatch(evil, dir, 1, false, true)
	check("path traversal in a patch is refused", "refused", fmt.Sprint(reps[0].err), len(reps) == 1 && reps[0].err != nil &&
		strings.Contains(reps[0].err.Error(), "escapes"))

	// binary
	bd := diffBinary([]byte("HEADERpayloadTRAILER"), []byte("HEADERpay1oadTRAILER"))
	bi := diffBinary([]byte("abcdef"), []byte("abcXYZdef"))
	check("binary: in-place patch vs insertion", "1 byte / 3 inserted", bd.describe()+" | "+bi.describe(),
		bd.DiffBytes == 1 && strings.HasPrefix(bi.describe(), "3 byte(s) inserted at 0x3"))
	check("binary detection (NUL)", "true false", fmt.Sprint(isBinary([]byte("ab\x00c")), isBinary([]byte("abc"))),
		isBinary([]byte("ab\x00c")) && !isBinary([]byte("abc")))

	// directory compare + -ruN patch round trip
	da, db := filepath.Join(dir, "A"), filepath.Join(dir, "B")
	for _, p := range []string{"A/sub", "B/sub", "A/gone"} {
		os.MkdirAll(filepath.Join(dir, p), 0o755)
	}
	os.WriteFile(filepath.Join(da, "same.txt"), []byte("same\n"), 0o644)
	os.WriteFile(filepath.Join(db, "same.txt"), []byte("same\n"), 0o644)
	os.WriteFile(filepath.Join(da, "sub/conf"), []byte("k=1\nx=2\n"), 0o644)
	os.WriteFile(filepath.Join(db, "sub/conf"), []byte("k=1\nx=3\n"), 0o644)
	os.WriteFile(filepath.Join(da, "gone/old.txt"), []byte("bye\n"), 0o644)
	os.WriteFile(filepath.Join(db, "new.txt"), []byte("hi\n"), 0o644)
	os.WriteFile(filepath.Join(da, "kind"), []byte("file\n"), 0o644)
	os.MkdirAll(filepath.Join(db, "kind"), 0o755)
	drs, _ := compareDirs(da, db)
	c := dirCounts(drs)
	check("dir compare statuses", "chg1 A1 B1 type1 same1", fmt.Sprint(c), c["changed"] == 1 && c["only-a"] == 1 &&
		c["only-b"] == 1 && c["type"] == 1 && c["same"] == 1)
	dp := dirPatch(da, db, drs)
	work := filepath.Join(dir, "W")
	cp := exec.Command("cp", "-r", da, work)
	if cp.Run() == nil {
		os.Remove(filepath.Join(work, "kind"))
		reps, err := applyPatch(dp, work, 1, false, false)
		ok := err == nil
		for _, r := range reps {
			if r.err != nil {
				ok = false
			}
		}
		got, _ := os.ReadFile(filepath.Join(work, "sub/conf"))
		_, gone := os.Stat(filepath.Join(work, "gone/old.txt"))
		nw, _ := os.ReadFile(filepath.Join(work, "new.txt"))
		check("dir -ruN patch applies with -p1", "conf, new, deleted", fmt.Sprint(ok, len(reps)),
			ok && string(got) == "k=1\nx=3\n" && os.IsNotExist(gone) && string(nw) == "hi\n")
	}

	// GNU patch accepts our output (including no-newline markers)
	if bin, err := exec.LookPath("patch"); err == nil {
		agree, n := 0, 0
		for c := 0; c < 60; c++ {
			gen := func() []byte {
				var ls []string
				for i := rng.Intn(20) + 1; i > 0; i-- {
					ls = append(ls, string(rune('a'+rng.Intn(4)))+strings.Repeat("x", rng.Intn(3)))
				}
				s := strings.Join(ls, "\n")
				if rng.Intn(2) == 0 {
					s += "\n"
				}
				return []byte(s)
			}
			x, y := gen(), gen()
			ta, tb := newText("f", x), newText("f", y)
			hs := buildHunks(ta, tb, diffLines(ta, tb), 3)
			if len(hs) == 0 {
				continue
			}
			n++
			f := filepath.Join(dir, "gnu.txt")
			os.WriteFile(f, x, 0o644)
			pt := unifiedText(ta, tb, "gnu.txt", "gnu.txt", hs)
			cmd := exec.Command(bin, "-s", "-N", f)
			cmd.Stdin = strings.NewReader(pt)
			if cmd.Run() == nil {
				if out, _ := os.ReadFile(f); bytes.Equal(out, y) {
					agree++
				}
			}
		}
		check("GNU patch applies our output", fmt.Sprintf("%d/%d", n, n), fmt.Sprintf("%d/%d", agree, n), agree == n)
	}

	// big input stays fast and small (linear space)
	var bigA, bigB strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&bigA, "line %d\n", i)
		if i%7 == 0 {
			fmt.Fprintf(&bigB, "changed %d\n", i)
		} else {
			fmt.Fprintf(&bigB, "line %d\n", i)
		}
	}
	t0 := time.Now()
	ta, tb := newText("a", []byte(bigA.String())), newText("b", []byte(bigB.String()))
	hs = buildHunks(ta, tb, diffLines(ta, tb), 3)
	el := time.Since(t0)
	check("20k lines, 2858 changes", "< 5s", el.Round(time.Millisecond).String(), el < 5*time.Second && statsOf(ta, tb, diffLines(ta, tb), hs).Added == 2858)

	selfTestExtras(check, rng)
	table([]string{"CASE", "EXPECT", "GOT", "RESULT"}, rows)
	fmt.Println()
	if fail == 0 {
		okMsg(fmt.Sprintf("self-test: %d/%d passed", total, total))
	} else {
		errMsg(fmt.Sprintf("self-test: %d/%d FAILED", fail, total))
	}
	return fail
}

// selfTestExtras covers patience, moved blocks, 3-way merge, snapshots and
// the semantic JSON / YAML diff.
func selfTestExtras(check func(name, expect, got string, ok bool), rng *rand.Rand) {
	saved := opt
	defer func() { opt = saved }()

	// patience: round-trip on random input + groups a new function cleanly
	opt = options{ctx: 3, patience: true, colorMoved: true}
	rt := 0
	for c := 0; c < 300; c++ {
		gen := func() textFile {
			var ls []string
			for i := rng.Intn(25); i > 0; i-- {
				ls = append(ls, string(rune('a'+rng.Intn(6))))
			}
			return newText("x", []byte(strings.Join(ls, "\n")+"\n"))
		}
		a, b := gen(), gen()
		p := unifiedText(a, b, "a", "b", buildHunks(a, b, diffLines(a, b), 2))
		got := a.data
		if fps, err := parsePatch(p); p != "" && err == nil {
			if res, err := applyHunks(a, fps[0].hunks); err == nil {
				got = res.bytes()
			}
		}
		if bytes.Equal(got, b.data) || len(a.lines) == 0 && len(b.lines) == 0 {
			rt++
		}
	}
	check("patience diffs round-trip", "300/300", fmt.Sprintf("%d/300", rt), rt == 300)
	src := "func a() {\n\tx()\n}\n\nfunc b() {\n\ty()\n}\n"
	dst := "func a() {\n\tx()\n}\n\nfunc c() {\n\tz()\n}\n\nfunc b() {\n\ty()\n}\n"
	ta, tb := newText("a", []byte(src)), newText("b", []byte(dst))
	first := ""
	for _, l := range buildHunks(ta, tb, diffLines(ta, tb), 0)[0].Lines {
		if l.Op == opIns {
			first = l.Text
			break
		}
	}
	check("patience: inserted function starts at its header", "func c() {", first, first == "func c() {")

	// moved block
	opt = options{ctx: 3, colorMoved: true}
	mainFn := "def main():\n    args = parse()\n    cfg = load(args)\n    run(cfg)\n    report()\n    return 0\n"
	helper := "def helper(x):\n    return x * 2\n    # doubled\n"
	ma := newText("a", []byte("import os\n\n"+helper+"\n"+mainFn))
	mb := newText("b", []byte("import os\n\n"+mainFn+"\n"+helper))
	detectMoves(buildHunks(ma, mb, diffLines(ma, mb), 3))
	check("moved block detected", "≥1 block, ≥3 lines", fmt.Sprintf("%d blocks, %d lines", movedBlocks, movedLines), movedBlocks >= 1 && movedLines >= 3)

	// 3-way merge
	base := newText("base", []byte("host=a\nport=1\nuser=x\nmode=r\n"))
	mine := newText("A", []byte("host=b\nport=1\nuser=x\nmode=r\n"))
	theirs := newText("B", []byte("host=a\nport=1\nuser=x\nmode=rw\n"))
	r := merge3(base, mine, theirs, "A", "B", false)
	check("merge: edits in different places", "host=b … mode=rw, 0 conflicts", fmt.Sprint(r.conflicts),
		r.conflicts == 0 && string(r.bytes()) == "host=b\nport=1\nuser=x\nmode=rw\n")
	theirs2 := newText("B", []byte("host=c\nport=1\nuser=x\nmode=r\n"))
	r = merge3(base, mine, theirs2, "A", "B", true)
	check("merge: same line changed differently", "1 conflict + markers", fmt.Sprint(r.conflicts),
		r.conflicts == 1 && strings.Contains(string(r.bytes()), "<<<<<<< A\nhost=b\n||||||| base\nhost=a\n=======\nhost=c\n>>>>>>> B\n"))
	r = merge3(base, mine, mine, "A", "B", false)
	check("merge: identical edits on both sides", "clean", fmt.Sprint(r.conflicts), r.conflicts == 0 && string(r.bytes()) == string(mine.data))
	prop := 0
	for c := 0; c < 200; c++ {
		gen := func() textFile {
			var ls []string
			for i := rng.Intn(15); i > 0; i-- {
				ls = append(ls, string(rune('a'+rng.Intn(5))))
			}
			if len(ls) == 0 {
				return newText("x", nil)
			}
			return newText("x", []byte(strings.Join(ls, "\n")+"\n"))
		}
		b0, a1 := gen(), gen()
		r1 := merge3(b0, a1, b0, "A", "B", false)
		r2 := merge3(b0, b0, a1, "A", "B", false)
		if bytes.Equal(r1.bytes(), a1.data) && bytes.Equal(r2.bytes(), a1.data) && r1.conflicts+r2.conflicts == 0 {
			prop++
		}
	}
	check("merge(base, X, base) == X (random)", "200/200", fmt.Sprintf("%d/200", prop), prop == 200)

	// snapshot / verify
	dir, _ := os.MkdirTemp("", "ofd-snap-")
	defer os.RemoveAll(dir)
	os.WriteFile(filepath.Join(dir, "keep"), []byte("same"), 0o644)
	os.WriteFile(filepath.Join(dir, "edit"), []byte("v1"), 0o644)
	os.WriteFile(filepath.Join(dir, "gone"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "perm"), []byte("x"), 0o644)
	m, _, err := snapshot(dir)
	os.WriteFile(filepath.Join(dir, "edit"), []byte("v2"), 0o644)
	os.Remove(filepath.Join(dir, "gone"))
	os.WriteFile(filepath.Join(dir, "new"), []byte("n"), 0o644)
	os.Chmod(filepath.Join(dir, "perm"), 0o755)
	os.Chtimes(filepath.Join(dir, "keep"), time.Now(), time.Now().Add(time.Hour)) // touched only
	rows, same, err2 := verifyManifest(m, dir)
	st := map[string]string{}
	for _, x := range rows {
		st[x.Path] = x.Status
	}
	check("snapshot → verify", "edit/new/gone/perm, keep same", fmt.Sprint(st, same, err, err2),
		err == nil && err2 == nil && st["edit"] == "modified" && st["new"] == "added" && st["gone"] == "removed" && st["perm"] == "mode" && same == 1)

	// semantic
	js := []byte(`{"spec":{"replicas":2,"containers":[{"name":"web","image":"nginx:1.25","ports":[80]},{"name":"log","image":"fluent:2"}]},"kind":"Deployment"}`)
	ym := []byte("# same deployment, other order, as YAML\nkind: Deployment\nspec:\n  containers:\n    - name: log\n      image: \"fluent:2\"\n    - image: nginx:1.25\n      name: web\n      ports: [80]\n  replicas: 2\n")
	va, e1 := parseData("a.json", js)
	vb, e2 := parseData("b.yaml", ym)
	var cs []semChange
	semDiff("", va, vb, &cs)
	check("JSON ≡ reordered YAML", "0 changes", fmt.Sprint(len(cs), e1, e2), e1 == nil && e2 == nil && len(cs) == 0)
	ym2 := strings.Replace(string(ym), "nginx:1.25", "nginx:1.27", 1)
	ym2 = strings.Replace(ym2, "replicas: 2", "replicas: 3", 1)
	vb, _ = parseData("b.yaml", []byte(ym2))
	cs = nil
	semDiff("", va, vb, &cs)
	var paths []string
	for _, c := range cs {
		paths = append(paths, c.Path)
	}
	check("list items matched by name", "image + replicas", strings.Join(paths, " "), len(cs) == 2 &&
		paths[0] == "spec.containers[name=web].image" && paths[1] == "spec.replicas")
	yv, err := parseYAML("a: |\n  line1\n  line2\nb: {x: 1, y: [true, 'q']}\nc: \"x # not a comment\" # comment\nd: ~\n")
	mm, _ := yv.(map[string]any)
	ok := err == nil && mm["a"] == "line1\nline2\n" && mm["c"] == "x # not a comment" && mm["d"] == nil
	if bm, _ := mm["b"].(map[string]any); bm == nil || fmt.Sprint(bm["y"]) != "[true q]" {
		ok = false
	}
	check("YAML: block scalar, flow, comments, null", "parsed", fmt.Sprint(err), ok)
}

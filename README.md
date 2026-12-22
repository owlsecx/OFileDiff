<h1 align="center">🦉 OFileDiff</h1>

<p align="center"><b>Text · Binary · Directory Diff &amp; Unified Patch</b><br/>
Unified · Side-by-Side · Patch/Apply · 3-Way Merge · Semantic · Integrity</p>

<p align="center">
  <img src="https://img.shields.io/badge/Platform-Linux-0a0a0a?style=flat-square&labelColor=b30000" alt="Platform Linux"/>
  <img src="https://img.shields.io/badge/Category-OCore-0a0a0a?style=flat-square&labelColor=b30000" alt="Category OCore"/>
  <img src="https://img.shields.io/badge/License-GPL--3.0--only-0a0a0a?style=flat-square&labelColor=b30000" alt="License GPL-3.0-only"/>
  <img src="https://img.shields.io/badge/Go-1.22%2B-0a0a0a?style=flat-square&labelColor=b30000" alt="Go 1.22+"/>
  <img src="https://img.shields.io/badge/OwlSec-Toolkit-0a0a0a?style=flat-square&labelColor=b30000" alt="OwlSec Toolkit"/>
  <img src="https://img.shields.io/badge/Version-1.0-0a0a0a?style=flat-square&labelColor=b30000" alt="Version 1.0"/>
</p>

<p align="center">
  <a href="https://github.com/owlsecx/OFileDiff/releases/tag/v1.0"><b>⬇️ Download v1.0</b></a> ·
  <a href="https://owlsec.org"><b>owlsec.org</b></a>
</p>

---

> ⚠️ **AUTHORISED USE ONLY** — Work only on files you own or are authorised to modify.
> Unauthorised use is illegal.

---

## 📌 Overview

> 🔓 **OFileDiff is fully open source.** The complete source code is published in
> this repository under the GNU GPL-3.0. Nothing is hidden: read it, build it, audit it.

OFileDiff is an offline diff, patch and merge tool written in Go. It compares two
files or two directory trees — text (Myers or patience, with word-level highlights
and moved-block detection), binary (byte ranges and a hex view), or structured data
(JSON / YAML compared as data, order-insensitive, with list items matched by id). It
prints a coloured diff, a side-by-side view, a diffstat or a plain unified patch;
applies and reverses unified patches safely (refusing paths outside the target dir);
performs a 3-way merge with conflict markers; and writes and verifies SHA-256
integrity manifests of a directory. Output is `unified`, `json` or `html`, and
everything runs from an interactive menu or the command line.

---

## 💭 Why I built this

`diff` and `patch` are brilliant but scattered across a dozen tools, and none of them
quite does what I keep needing in one place: a word-level colour diff that also tells
me a block *moved* rather than changed, a JSON/YAML diff that compares *meaning* and
not byte order, a patch applier that refuses to escape the target directory, and a
quick SHA-256 manifest to prove a tree didn't change. I wanted one static binary that
does all of it offline, the same way everywhere. That is OFileDiff.

— Khaled.s.Haddad

---

## ✨ Features

- **Text diff** — Myers and patience algorithms, word-level highlighting, moved-block
  detection, and the usual whitespace / case / blank-line / CRLF options
- **Views** — coloured unified diff, two-column side-by-side, diffstat, or a plain
  unified patch when piped
- **Binary diff** — changed byte ranges with a hex view
- **Semantic diff** — compare JSON / YAML as data: key paths, order-insensitive, list
  items matched by name / id
- **Directory compare** — recurse two trees with exclude globs, and emit a directory patch
- **Patch / apply** — apply or reverse unified / `-ruN` patches, with `-pN` strip,
  `--dry-run`, and a refusal to touch paths outside the target directory
- **3-way merge** — conflict markers (`<<<<<<<` / `=======` / `>>>>>>>`), optional
  `diff3` base
- **Integrity** — write and verify SHA-256 manifests of a directory
- **Output** as `unified`, `json` or `html`
- **Interactive menu** with an in-app help page, a demo and a self-test
- Standard library only — no third-party modules, a single static binary

---

## ⚙️ Requirements

- **Linux**
- From source: Go 1.22 or newer (standard library only)

---

## 📥 Install / Download

**Prebuilt Linux x86-64 binary** — download `OFileDiff` from the
[v1.0 release](https://github.com/owlsecx/OFileDiff/releases/tag/v1.0):

```bash
chmod +x OFileDiff
./OFileDiff
```

**From source:**

```bash
git clone https://github.com/owlsecx/OFileDiff.git
cd OFileDiff
go build -o OFileDiff .
./OFileDiff
# or install it into your Go bin directory:
go install github.com/owlsecx/OFileDiff@latest
```

---

## 🚀 Usage

Run `OFileDiff` with no arguments for the interactive menu, or give it two inputs:

```bash
# coloured unified diff of two files
OFileDiff a.go b.go

# side-by-side view with patience and 5 lines of context
OFileDiff old.py new.py --patience -u 5 --side-by-side

# compare two directories, skipping build output
OFileDiff ./v1 ./v2 --exclude 'node_modules' --exclude '*.min.js'

# compare JSON as data (order-insensitive)
OFileDiff old.json new.json --semantic

# write a unified patch, then apply it elsewhere
OFileDiff a.c b.c --output fix.patch
OFileDiff --apply fix.patch --dir ./src --dry-run

# 3-way merge
OFileDiff --merge base.txt mine.txt theirs.txt

# write and verify a SHA-256 manifest of a tree
OFileDiff --snapshot ./release --output release.manifest

# see it work on a synthetic pair
OFileDiff --demo
```

Run `OFileDiff --help` for every flag.

---

## 🗂️ Project layout

```
main.go        command-line entry point, flag handling and the run pipeline
ui.go          terminal colours, banner, prompts and tables
options.go     diff options and normalisation
text.go        text loading, the Myers differ and word diff
hunk.go        unified-diff hunk building and formatting
sidebyside.go  side-by-side rendering and ordered unified output
stats.go       diffstat summaries
binary.go      binary diff and hex view
dir.go         directory comparison, exclusion and directory patches
patch.go       unified-patch parsing, application and reversal
patience.go    patience diff and moved-block detection
merge.go       3-way merge and conflict markers
manifest.go    SHA-256 directory manifests and verification
semantic.go    JSON / YAML parsing and data-aware semantic diff
report.go      report assembly and unified/json/html export
tui.go         interactive menu and screens
help.go        in-app help pages
selftest.go    demo pair and built-in self-tests
```

---

## 🔍 Transparency

OFileDiff is fully open source: the complete code is in this repository, so you can
read exactly what it does. **No telemetry, no analytics, no licence check-in.**
It never contacts the network and uses only the Go standard library; it reads the
files you give it and writes output (a patch, a merged file, a manifest, a report)
only when you ask. Patch application refuses to touch paths outside the target
directory. Verify it yourself — read `patch.go` and `text.go`.

Release signing, GPL compliance and vulnerability reporting:
[**TRUST.md**](https://github.com/owlsecx/owl-os/blob/main/TRUST.md)

---

## 🤝 Feedback and security

Report suspected vulnerabilities privately to **team@owlsec.org**. See the [security policy](https://github.com/owlsecx/owl-os/blob/main/SECURITY.md).

For non-security bugs and suggestions, [open an issue](https://github.com/owlsecx/OFileDiff/issues). Pull requests are welcome.

---

## 📦 Part of OwlSec Toolkit

This tool is part of the [OwlSec collection](https://github.com/owlsecx/owl-os#tools) of 313 open-source tools. [Owl OS 1.0 Security Core](https://owlsec.org) includes 275+ original tools and 100+ industry-standard tools.

🔗 [owlsec.org](https://owlsec.org)

---

## ©️ License

© 2026 Khaled.s.Haddad / Owlsec LLC

Released under the [GNU General Public License v3.0 only](LICENSE) (SPDX: `GPL-3.0-only`).

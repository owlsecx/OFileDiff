package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ====================================================================
//  SNAPSHOT / MANIFEST (integrity baseline)
// ====================================================================

type manifestEntry struct {
	Kind   string `json:"kind"` // file | link | dir
	Size   int64  `json:"size,omitempty"`
	Mode   string `json:"mode"`
	MTime  string `json:"mtime,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Link   string `json:"link,omitempty"`
}

type manifest struct {
	Tool    string                   `json:"tool"`
	Version string                   `json:"version"`
	Root    string                   `json:"root"`
	Created string                   `json:"created"`
	Files   map[string]manifestEntry `json:"files"`
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func snapshot(root string) (manifest, []string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return manifest{}, nil, err
	}
	m := manifest{Tool: APPNAME, Version: VERSION, Root: abs, Created: time.Now().UTC().Format(time.RFC3339), Files: map[string]manifestEntry{}}
	tree, warns := listTree(root)
	for rel, e := range tree {
		me := manifestEntry{Kind: e.kind}
		if fi, err := os.Lstat(e.path); err == nil {
			me.Mode = fmt.Sprintf("%04o", fi.Mode().Perm())
			if e.kind == "file" {
				me.MTime = fi.ModTime().UTC().Format(time.RFC3339)
			}
		}
		switch e.kind {
		case "file":
			me.Size = e.size
			h, err := hashFile(e.path)
			if err != nil {
				warns = append(warns, err.Error())
				me.SHA256 = "unreadable"
			} else {
				me.SHA256 = h
			}
		case "link":
			me.Link = e.link
		}
		m.Files[rel] = me
	}
	return m, warns, nil
}

type verifyRow struct {
	Path   string `json:"path"`
	Status string `json:"status"` // modified | added | removed | mode | type | link | unreadable
	Detail string `json:"detail,omitempty"`
}

func loadManifest(p string) (manifest, error) {
	var m manifest
	data, err := os.ReadFile(p)
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil || m.Tool != APPNAME || m.Files == nil {
		return m, fmt.Errorf("%s is not an %s manifest", p, APPNAME)
	}
	return m, nil
}

// verifyManifest compares a directory against a snapshot. Content is judged
// by SHA-256 only; a touched-but-identical file is not a change.
func verifyManifest(m manifest, root string) ([]verifyRow, int, error) {
	cur, _, err := snapshot(root)
	if err != nil {
		return nil, 0, err
	}
	var out []verifyRow
	keys := map[string]bool{}
	for k := range m.Files {
		keys[k] = true
	}
	for k := range cur.Files {
		keys[k] = true
	}
	var ks []string
	for k := range keys {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	same := 0
	for _, k := range ks {
		o, inO := m.Files[k]
		n, inN := cur.Files[k]
		switch {
		case !inN:
			out = append(out, verifyRow{k, "removed", o.Kind})
		case !inO:
			out = append(out, verifyRow{k, "added", fmt.Sprintf("%s %d B", n.Kind, n.Size)})
		case o.Kind != n.Kind:
			out = append(out, verifyRow{k, "type", o.Kind + " → " + n.Kind})
		case n.SHA256 == "unreadable":
			out = append(out, verifyRow{k, "unreadable", "cannot hash now"})
		case o.SHA256 != n.SHA256:
			out = append(out, verifyRow{k, "modified", fmt.Sprintf("%d → %d B · %s → %s", o.Size, n.Size, short(o.SHA256), short(n.SHA256))})
		case o.Link != n.Link:
			out = append(out, verifyRow{k, "link", o.Link + " → " + n.Link})
		case o.Mode != n.Mode:
			out = append(out, verifyRow{k, "mode", o.Mode + " → " + n.Mode})
		default:
			if o.Kind != "dir" {
				same++
			}
		}
	}
	return out, same, nil
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

var verifyColor = map[string]string{"modified": YLW, "added": GRN, "removed": R, "mode": OR, "type": OR, "link": OR, "unreadable": R + B}

func printVerify(m manifest, root string, rows []verifyRow, same int) {
	kv("Manifest", fmt.Sprintf("%s · %d entries · created %s", m.Root, len(m.Files), m.Created))
	kv("Checked", root)
	c := map[string]int{}
	for _, r := range rows {
		c[r.Status]++
	}
	var cs []string
	for _, s := range []string{"modified", "added", "removed", "mode", "type", "link", "unreadable"} {
		if c[s] > 0 {
			cs = append(cs, col(fmt.Sprintf("%s %d", s, c[s]), verifyColor[s]))
		}
	}
	cs = append(cs, col(fmt.Sprintf("unchanged %d", same), GY))
	kv("Result", strings.Join(cs, col(" · ", DIM)))
	fmt.Println()
	if len(rows) == 0 {
		okMsg("Integrity verified — everything matches the snapshot.")
		return
	}
	var tr [][]string
	for _, r := range rows {
		tr = append(tr, []string{col(strings.ToUpper(r.Status), verifyColor[r.Status]), trunc(r.Path, 56), trunc(r.Detail, 50)})
	}
	table([]string{"STATUS", "PATH", "DETAIL"}, tr)
}

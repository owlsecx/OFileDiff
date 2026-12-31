package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// ====================================================================
//  BINARY DIFF
// ====================================================================

type byteRange struct{ S, E int }

type binDiff struct {
	SizeA, SizeB   int
	ShaA, ShaB     string
	Prefix, Suffix int         // equal leading / trailing bytes
	Ranges         []byteRange // differing ranges at the same offset (overlap only)
	DiffBytes      int
}

func diffBinary(a, b []byte) binDiff {
	ha, hb := sha256.Sum256(a), sha256.Sum256(b)
	d := binDiff{SizeA: len(a), SizeB: len(b), ShaA: hex.EncodeToString(ha[:]), ShaB: hex.EncodeToString(hb[:])}
	n := min(len(a), len(b))
	for d.Prefix < n && a[d.Prefix] == b[d.Prefix] {
		d.Prefix++
	}
	for d.Suffix < n-d.Prefix && a[len(a)-1-d.Suffix] == b[len(b)-1-d.Suffix] {
		d.Suffix++
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			d.DiffBytes++
			if k := len(d.Ranges); k > 0 && d.Ranges[k-1].E == i {
				d.Ranges[k-1].E = i + 1
			} else {
				d.Ranges = append(d.Ranges, byteRange{i, i + 1})
			}
		}
	}
	return d
}

// describe explains the change in one sentence (patched in place, insert,
// delete, replace) using the prefix / suffix alignment.
func (d binDiff) describe() string {
	switch {
	case d.ShaA == d.ShaB:
		return "byte-identical"
	case d.SizeA == d.SizeB:
		return fmt.Sprintf("same size; %d byte(s) patched in place across %d range(s)", d.DiffBytes, len(d.Ranges))
	}
	ca, cb := d.SizeA-d.Prefix-d.Suffix, d.SizeB-d.Prefix-d.Suffix
	switch {
	case ca == 0:
		return fmt.Sprintf("%d byte(s) inserted at 0x%X", cb, d.Prefix)
	case cb == 0:
		return fmt.Sprintf("%d byte(s) deleted at 0x%X", ca, d.Prefix)
	}
	return fmt.Sprintf("%d byte(s) at 0x%X replaced by %d byte(s)", ca, d.Prefix, cb)
}

func hexRow(data []byte, off int, other []byte, base, hl string) string {
	var hx, as strings.Builder
	for i := 0; i < 16; i++ {
		p := off + i
		if p >= len(data) {
			hx.WriteString("   ")
			continue
		}
		c := base
		if p >= len(other) || other[p] != data[p] {
			c = hl
		}
		hx.WriteString(col(fmt.Sprintf("%02x", data[p]), c) + " ")
		ch := data[p]
		if ch < 32 || ch > 126 {
			ch = '.'
		}
		as.WriteString(col(string(ch), c))
	}
	return hx.String() + " " + as.String()
}

func printBinary(a, b textFile, rows int) binDiff {
	d := diffBinary(a.data, b.data)
	kv("A", fmt.Sprintf("%s  (%d bytes)", a.name, d.SizeA))
	kv("B", fmt.Sprintf("%s  (%d bytes)", b.name, d.SizeB))
	kv("SHA-256 A", d.ShaA)
	kv("SHA-256 B", d.ShaB)
	kv("Verdict", d.describe())
	if d.ShaA == d.ShaB {
		return d
	}
	kv("Alignment", fmt.Sprintf("equal prefix %d B · equal suffix %d B", d.Prefix, d.Suffix))
	fmt.Println()
	var tr [][]string
	for i, r := range d.Ranges {
		if i >= 20 {
			break
		}
		show := min(8, r.E-r.S)
		tr = append(tr, []string{fmt.Sprintf("0x%08X", r.S), strconv.Itoa(r.E - r.S),
			col(hex.EncodeToString(a.data[r.S:r.S+show]), R), col(hex.EncodeToString(b.data[r.S:r.S+show]), GRN)})
	}
	if len(tr) > 0 {
		table([]string{"OFFSET", "LEN", "A BYTES", "B BYTES"}, tr)
		if len(d.Ranges) > 20 {
			info(fmt.Sprintf("… %d more ranges", len(d.Ranges)-20))
		}
	}
	// hexdump around the first difference
	start := d.Prefix &^ 15
	fmt.Println()
	fmt.Println("  " + col("Hex view from the first difference (A above B)", CY+B))
	for i := 0; i < rows; i++ {
		off := start + i*16
		if off >= len(a.data) && off >= len(b.data) {
			break
		}
		fmt.Println("  " + col(fmt.Sprintf("%08x  A ", off), DIM) + hexRow(a.data, off, b.data, GY, R+B))
		fmt.Println("  " + col(fmt.Sprintf("%08x  B ", off), DIM) + hexRow(b.data, off, a.data, GY, GRN+B))
	}
	return d
}

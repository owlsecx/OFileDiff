package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ====================================================================
//  SEMANTIC DIFF — JSON / YAML compared as data, not text
// ====================================================================

// parseData reads JSON, or a YAML subset (block mappings / sequences,
// scalars, quotes, comments, flow [..] {..}, | and > blocks, documents
// separated by ---) — enough for config files, manifests and CI files.
func parseData(name string, data []byte) (any, error) {
	t := bytes.TrimSpace(data)
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".json" || len(t) > 0 && (t[0] == '{' || t[0] == '[') && ext != ".yaml" && ext != ".yml" {
		dec := json.NewDecoder(bytes.NewReader(t))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("%s: JSON: %v", name, err)
		}
		return v, nil
	}
	v, err := parseYAML(string(data))
	if err != nil {
		return nil, fmt.Errorf("%s: YAML: %v", name, err)
	}
	return v, nil
}

type yline struct {
	indent int
	text   string
	no     int
}

func parseYAML(src string) (any, error) {
	var docs []any
	var cur []yline
	flush := func() error {
		if len(cur) == 0 {
			return nil
		}
		p := &yparser{lines: cur}
		v, err := p.block(cur[0].indent)
		if err != nil {
			return err
		}
		if p.i < len(p.lines) {
			return fmt.Errorf("line %d: unexpected indentation", p.lines[p.i].no)
		}
		docs = append(docs, v)
		cur = nil
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	for n := 0; n < len(lines); n++ {
		raw := lines[n]
		if strings.HasPrefix(raw, "---") || strings.HasPrefix(raw, "...") {
			if err := flush(); err != nil {
				return nil, err
			}
			continue
		}
		if lead := raw[:len(raw)-len(strings.TrimLeft(raw, " \t"))]; strings.Contains(lead, "\t") && strings.TrimSpace(raw) != "" {
			return nil, fmt.Errorf("line %d: tabs are not allowed for indentation", n+1)
		}
		s := stripComment(raw)
		if strings.TrimSpace(s) == "" {
			continue
		}
		ind := len(s) - len(strings.TrimLeft(s, " "))
		body := strings.TrimSpace(s)
		// literal / folded block scalars keep their raw lines
		if strings.HasSuffix(body, "|") || strings.HasSuffix(body, "|-") || strings.HasSuffix(body, ">") || strings.HasSuffix(body, ">-") {
			marker := body[strings.LastIndexAny(body, "|>"):]
			var blk []string
			bi := -1
			for n+1 < len(lines) {
				nx := lines[n+1]
				if strings.TrimSpace(nx) == "" {
					blk = append(blk, "")
					n++
					continue
				}
				ni := len(nx) - len(strings.TrimLeft(nx, " "))
				if ni <= ind {
					break
				}
				if bi < 0 {
					bi = ni
				}
				blk = append(blk, nx[min(bi, ni):])
				n++
			}
			for len(blk) > 0 && blk[len(blk)-1] == "" {
				blk = blk[:len(blk)-1]
			}
			val := strings.Join(blk, "\n")
			if marker[0] == '>' { // folded: lines join with spaces, blank lines become newlines
				var fb strings.Builder
				prevText := false
				for _, l := range blk {
					switch {
					case l == "":
						fb.WriteByte('\n')
						prevText = false
					case prevText:
						fb.WriteString(" " + l)
					default:
						fb.WriteString(l)
						prevText = true
					}
				}
				val = fb.String()
			}
			if !strings.HasSuffix(marker, "-") {
				val += "\n"
			}
			body = strings.TrimSpace(body[:len(body)-len(marker)]) + " " + strconv.Quote(val)
		}
		cur = append(cur, yline{ind, body, n + 1})
	}
	if err := flush(); err != nil {
		return nil, err
	}
	switch len(docs) {
	case 0:
		return nil, nil
	case 1:
		return docs[0], nil
	}
	out := make([]any, len(docs))
	copy(out, docs)
	return map[string]any{"(documents)": out}, nil
}

// stripComment drops " # …" outside quotes.
func stripComment(s string) string {
	q := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '#' && (i == 0 || s[i-1] == ' '):
			return s[:i]
		}
	}
	return s
}

type yparser struct {
	lines []yline
	i     int
}

func (p *yparser) block(ind int) (any, error) {
	if p.i >= len(p.lines) {
		return nil, nil
	}
	t := p.lines[p.i].text
	switch {
	case strings.HasPrefix(t, "- ") || t == "-":
		return p.seq(ind)
	case !isMapStart(t):
		// a multi-line plain scalar under "key:" ("host:443" is not a key)
		var parts []string
		for p.i < len(p.lines) && p.lines[p.i].indent >= ind {
			parts = append(parts, p.lines[p.i].text)
			p.i++
		}
		return scalar(strings.Join(parts, " "))
	}
	return p.mapping(ind)
}

// continuation folds lines indented deeper than ind into an inline value
// (plain or quoted scalars may wrap; nothing can nest under them).
func (p *yparser) continuation(v string, ind int) string {
	for p.i < len(p.lines) && p.lines[p.i].indent > ind {
		v += " " + p.lines[p.i].text
		p.i++
	}
	return v
}

func (p *yparser) seq(ind int) (any, error) {
	out := []any{}
	for p.i < len(p.lines) && p.lines[p.i].indent == ind && (strings.HasPrefix(p.lines[p.i].text, "- ") || p.lines[p.i].text == "-") {
		l := p.lines[p.i]
		rest := strings.TrimSpace(strings.TrimPrefix(l.text, "-"))
		p.i++
		switch {
		case rest == "":
			if p.i < len(p.lines) && p.lines[p.i].indent > ind {
				v, err := p.block(p.lines[p.i].indent)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			} else {
				out = append(out, nil)
			}
		case isMapStart(rest):
			// "- key: value" starts a mapping whose keys align after "- "
			inner := ind + len(l.text) - len(rest) // keys align after "- "
			p.i--
			p.lines[p.i] = yline{inner, rest, l.no}
			v, err := p.mapping(inner)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		default:
			v, err := scalar(p.continuation(rest, ind))
			if err != nil {
				return nil, fmt.Errorf("line %d: %v", l.no, err)
			}
			out = append(out, v)
		}
	}
	return out, nil
}

func isMapStart(s string) bool {
	if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") || strings.HasPrefix(s, `"`) && !strings.Contains(s, `":`) {
		return false
	}
	_, _, ok := splitKey(s)
	return ok
}

// splitKey splits "key: value" (the colon must be followed by space / EOL).
func splitKey(s string) (string, string, bool) {
	q := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			if i == 0 {
				q = c
			}
		case c == ':' && (i+1 == len(s) || s[i+1] == ' '):
			k := strings.TrimSpace(s[:i])
			if len(k) >= 2 && (k[0] == '"' || k[0] == '\'') && k[len(k)-1] == k[0] {
				k = k[1 : len(k)-1]
			}
			return k, strings.TrimSpace(s[i+1:]), true
		}
	}
	return "", "", false
}

func (p *yparser) mapping(ind int) (any, error) {
	out := map[string]any{}
	for p.i < len(p.lines) && p.lines[p.i].indent == ind {
		l := p.lines[p.i]
		if strings.HasPrefix(l.text, "- ") {
			break
		}
		k, v, ok := splitKey(l.text)
		if !ok {
			return nil, fmt.Errorf("line %d: expected \"key: value\"", l.no)
		}
		p.i++
		if v == "" {
			if p.i < len(p.lines) && (p.lines[p.i].indent > ind || p.lines[p.i].indent == ind && strings.HasPrefix(p.lines[p.i].text, "- ")) {
				x, err := p.block(p.lines[p.i].indent)
				if err != nil {
					return nil, err
				}
				out[k] = x
			} else {
				out[k] = nil
			}
			continue
		}
		x, err := scalar(p.continuation(v, ind))
		if err != nil {
			return nil, fmt.Errorf("line %d: %v", l.no, err)
		}
		out[k] = x
	}
	return out, nil
}

// scalar interprets a YAML scalar or a flow collection.
func scalar(s string) (any, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "" || s == "~" || s == "null" || s == "Null" || s == "NULL":
		return nil, nil
	case strings.HasPrefix(s, "&") || strings.HasPrefix(s, "*"):
		return s, nil // anchors / aliases are compared as written
	case s[0] == '"':
		v, err := strconv.Unquote(s)
		if err != nil {
			return strings.Trim(s, `"`), nil
		}
		return v, nil
	case s[0] == '\'':
		return strings.ReplaceAll(strings.Trim(s, "'"), "''", "'"), nil
	case s[0] == '[' || s[0] == '{':
		return flow(s)
	}
	// YAML 1.2 core schema: only true / false are booleans ("on", "yes" stay
	// strings — GitHub's `on:` key), 0x / 0o integers are numbers
	switch s {
	case "true", "True", "TRUE":
		return true, nil
	case "false", "False", "FALSE":
		return false, nil
	}
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0o") {
		base, digits := 16, s[2:]
		if s[1] == 'o' {
			base = 8
		}
		if n, err := strconv.ParseUint(digits, base, 64); err == nil {
			return json.Number(strconv.FormatUint(n, 10)), nil
		}
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil {
		return json.Number(s), nil
	}
	return s, nil
}

// flow parses [a, b] and {k: v} (nested) by converting to JSON-ish tokens.
func flow(s string) (any, error) {
	var parse func() (any, error)
	i := 0
	skip := func() {
		for i < len(s) && s[i] == ' ' {
			i++
		}
	}
	item := func(stop string) string {
		start := i
		q := byte(0)
		for i < len(s) {
			c := s[i]
			if q != 0 {
				if c == q {
					q = 0
				}
			} else if c == '"' || c == '\'' {
				q = c
			} else if strings.IndexByte(stop, c) >= 0 {
				break
			}
			i++
		}
		return strings.TrimSpace(s[start:i])
	}
	parse = func() (any, error) {
		skip()
		if i >= len(s) {
			return nil, errors.New("unterminated flow collection")
		}
		switch s[i] {
		case '[':
			i++
			out := []any{}
			for {
				skip()
				if i < len(s) && s[i] == ']' {
					i++
					return out, nil
				}
				var v any
				var err error
				if i < len(s) && (s[i] == '[' || s[i] == '{') {
					v, err = parse()
				} else {
					v, err = scalar(item(",]"))
				}
				if err != nil {
					return nil, err
				}
				out = append(out, v)
				skip()
				if i < len(s) && s[i] == ',' {
					i++
				}
			}
		case '{':
			i++
			out := map[string]any{}
			for {
				skip()
				if i < len(s) && s[i] == '}' {
					i++
					return out, nil
				}
				k := strings.Trim(item(":,}"), `"'`)
				if i >= len(s) || s[i] != ':' {
					return nil, errors.New("flow mapping needs key: value")
				}
				i++
				skip()
				var v any
				var err error
				if i < len(s) && (s[i] == '[' || s[i] == '{') {
					v, err = parse()
				} else {
					v, err = scalar(item(",}"))
				}
				if err != nil {
					return nil, err
				}
				out[k] = v
				skip()
				if i < len(s) && s[i] == ',' {
					i++
				}
			}
		}
		return scalar(item(",]}"))
	}
	return parse()
}

type semChange struct {
	Path string `json:"path"`
	Kind string `json:"kind"` // added | removed | changed | type
	Old  any    `json:"old,omitempty"`
	New  any    `json:"new,omitempty"`
}

// identity keys used to match list items (k8s containers, env vars, ports …)
var idKeys = []string{"name", "id", "key", "uid", "metadata.name"}

func itemID(v any) (string, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return "", false
	}
	for _, k := range idKeys {
		if k == "metadata.name" {
			if md, ok := m["metadata"].(map[string]any); ok {
				if s, ok := md["name"].(string); ok {
					return s, true
				}
			}
			continue
		}
		if x, ok := m[k]; ok {
			if s := fmt.Sprint(x); s != "" {
				return k + "=" + s, true
			}
		}
	}
	return "", false
}

func joinPath(p, k string) string {
	if p == "" {
		return k
	}
	if strings.HasPrefix(k, "[") {
		return p + k
	}
	return p + "." + k
}

func kindOf(v any) string {
	switch v.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case json.Number:
		return "number"
	case bool:
		return "bool"
	case nil:
		return "null"
	}
	return fmt.Sprintf("%T", v)
}

// semDiff compares two decoded documents. Object keys are matched by name
// (order is irrelevant); arrays of objects with an identity key (name, id …)
// are matched by that key, other arrays by position.
func semDiff(path string, a, b any, out *[]semChange) {
	if kindOf(a) != kindOf(b) {
		if a == nil {
			*out = append(*out, semChange{path, "added", nil, b})
		} else if b == nil {
			*out = append(*out, semChange{path, "removed", a, nil})
		} else {
			*out = append(*out, semChange{path, "type", a, b})
		}
		return
	}
	switch x := a.(type) {
	case map[string]any:
		y := b.(map[string]any)
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		var ks []string
		for k := range keys {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for _, k := range ks {
			va, ina := x[k]
			vb, inb := y[k]
			p := joinPath(path, k)
			switch {
			case !inb:
				*out = append(*out, semChange{p, "removed", va, nil})
			case !ina:
				*out = append(*out, semChange{p, "added", nil, vb})
			default:
				semDiff(p, va, vb, out)
			}
		}
	case []any:
		y := b.([]any)
		ida, idb := map[string]int{}, map[string]int{}
		keyed := len(x)+len(y) > 0
		for i, v := range x {
			id, ok := itemID(v)
			if !ok || ida[id] > 0 {
				keyed = false
				break
			}
			ida[id] = i + 1
		}
		for i, v := range y {
			id, ok := itemID(v)
			if !ok || idb[id] > 0 {
				keyed = false
				break
			}
			idb[id] = i + 1
		}
		if keyed {
			var ids []string
			for id := range ida {
				ids = append(ids, id)
			}
			for id := range idb {
				if ida[id] == 0 {
					ids = append(ids, id)
				}
			}
			sort.Strings(ids)
			for _, id := range ids {
				p := path + "[" + id + "]"
				switch {
				case idb[id] == 0:
					*out = append(*out, semChange{p, "removed", x[ida[id]-1], nil})
				case ida[id] == 0:
					*out = append(*out, semChange{p, "added", nil, y[idb[id]-1]})
				default:
					semDiff(p, x[ida[id]-1], y[idb[id]-1], out)
				}
			}
			return
		}
		for i := 0; i < max(len(x), len(y)); i++ {
			p := fmt.Sprintf("%s[%d]", path, i)
			switch {
			case i >= len(y):
				*out = append(*out, semChange{p, "removed", x[i], nil})
			case i >= len(x):
				*out = append(*out, semChange{p, "added", nil, y[i]})
			default:
				semDiff(p, x[i], y[i], out)
			}
		}
	default:
		if fmt.Sprint(a) != fmt.Sprint(b) {
			*out = append(*out, semChange{path, "changed", a, b})
		}
	}
}

func compact(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func printSemantic(pa, pb string, cs []semChange) {
	kv("A", pa)
	kv("B", pb)
	c := map[string]int{}
	for _, x := range cs {
		c[x.Kind]++
	}
	kv("Changes", fmt.Sprintf("%s · %s · %s · %s", col(fmt.Sprintf("changed %d", c["changed"]), YLW),
		col(fmt.Sprintf("added %d", c["added"]), GRN), col(fmt.Sprintf("removed %d", c["removed"]), R), col(fmt.Sprintf("type %d", c["type"]), OR)))
	fmt.Println()
	if len(cs) == 0 {
		okMsg("Semantically identical (key order, formatting and comments ignored).")
		return
	}
	for _, x := range cs {
		p := col(x.Path, W+B)
		switch x.Kind {
		case "changed":
			fmt.Println("  " + col("~ ", YLW+B) + p + col(": ", DIM) + col(trunc(compact(x.Old), 50), R) + col(" → ", DIM) + col(trunc(compact(x.New), 50), GRN))
		case "type":
			fmt.Println("  " + col("! ", OR+B) + p + col(": ", DIM) + col(trunc(compact(x.Old), 40), R) + col(" → ", DIM) + col(trunc(compact(x.New), 40), GRN) +
				col(fmt.Sprintf("  (%s → %s)", kindOf(x.Old), kindOf(x.New)), DIM))
		case "added":
			fmt.Println("  " + col("+ ", GRN+B) + p + col(": ", DIM) + col(trunc(compact(x.New), 90), GRN))
		case "removed":
			fmt.Println("  " + col("- ", R+B) + p + col(": ", DIM) + col(trunc(compact(x.Old), 90), R))
		}
	}
}

func semanticFiles(pa, pb string) ([]semChange, error) {
	a, err := loadFile(pa)
	if err != nil {
		return nil, err
	}
	b, err := loadFile(pb)
	if err != nil {
		return nil, err
	}
	va, err := parseData(pa, a.data)
	if err != nil {
		return nil, err
	}
	vb, err := parseData(pb, b.data)
	if err != nil {
		return nil, err
	}
	cs := []semChange{}
	semDiff("", va, vb, &cs)
	return cs, nil
}

func isDataFile(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".json", ".yaml", ".yml":
		return true
	}
	return false
}

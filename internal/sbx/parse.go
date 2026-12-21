package sbx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// The JSON shape of `sbx ls --format json` is not documented, so parsing is
// deliberately lenient: it accepts a top-level array, an object wrapping an
// array (e.g. {"sandboxes": [...]}), or newline-delimited objects, and matches
// field names case-insensitively against a set of aliases.

var (
	nameKeys      = []string{"name", "sandbox", "sandbox_name", "sandboxname", "id"}
	agentKeys     = []string{"agent", "agent_name", "agentname", "kit", "type"}
	statusKeys    = []string{"status", "state"}
	portKeys      = []string{"ports", "published_ports", "publishedports", "port"}
	workspaceKeys = []string{"workspace", "workspaces", "path", "paths", "workdir", "mounts"}
	createdKeys   = []string{"created", "created_at", "createdat", "creation_time", "age"}
	wrapperKeys   = []string{"sandboxes", "items", "data", "results"}
)

// now is overridable in tests.
var now = time.Now

// ParseListJSON parses `sbx ls --format json` output.
func ParseListJSON(data []byte) ([]Sandbox, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return []Sandbox{}, nil
	}
	objs, err := decodeObjects(data)
	if err != nil {
		return nil, err
	}
	out := make([]Sandbox, 0, len(objs))
	for _, o := range objs {
		sb := sandboxFromMap(o)
		if sb.Name == "" {
			continue
		}
		out = append(out, sb)
	}
	return out, nil
}

func decodeObjects(data []byte) ([]map[string]any, error) {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		// Maybe NDJSON.
		var objs []map[string]any
		dec := json.NewDecoder(bytes.NewReader(data))
		for dec.More() {
			var o map[string]any
			if derr := dec.Decode(&o); derr != nil {
				return nil, err
			}
			objs = append(objs, o)
		}
		return objs, nil
	}
	switch t := v.(type) {
	case []any:
		return mapsOf(t), nil
	case map[string]any:
		// A single sandbox object.
		if _, ok := lookup(t, nameKeys).(string); ok {
			return []map[string]any{t}, nil
		}
		// Wrapper object: prefer a well-known key, then the first array that
		// actually holds objects (so e.g. an empty "errors" list is skipped).
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, want := range wrapperKeys {
			for _, k := range keys {
				if normKey(k) != want {
					continue
				}
				if arr, ok := t[k].([]any); ok {
					return mapsOf(arr), nil
				}
			}
		}
		for _, k := range keys {
			if arr, ok := t[k].([]any); ok {
				if objs := mapsOf(arr); len(objs) > 0 {
					return objs, nil
				}
			}
		}
		// Or a map of name -> object.
		var objs []map[string]any
		for _, k := range keys {
			if m, ok := t[k].(map[string]any); ok {
				if lookup(m, nameKeys) == nil {
					m["name"] = k
				}
				objs = append(objs, m)
			}
		}
		if len(objs) > 0 {
			return objs, nil
		}
		return []map[string]any{}, nil
	}
	return nil, errors.New("unexpected JSON shape")
}

func mapsOf(arr []any) []map[string]any {
	out := make([]map[string]any, 0, len(arr))
	for _, e := range arr {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func normKey(k string) string {
	return strings.ToLower(strings.NewReplacer("-", "_", " ", "_").Replace(k))
}

func lookup(m map[string]any, keys []string) any {
	for _, want := range keys {
		for k, v := range m {
			nk := normKey(k)
			if nk == want || strings.ReplaceAll(nk, "_", "") == strings.ReplaceAll(want, "_", "") {
				return v
			}
		}
	}
	return nil
}

func sandboxFromMap(m map[string]any) Sandbox {
	return Sandbox{
		Name:      asString(lookup(m, nameKeys)),
		Agent:     asString(lookup(m, agentKeys)),
		Status:    asString(lookup(m, statusKeys)),
		Ports:     asPorts(lookup(m, portKeys)),
		Workspace: asWorkspace(lookup(m, workspaceKeys)),
		Created:   asCreated(lookup(m, createdKeys)),
	}
}

func asString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%g", t)
	case bool:
		return fmt.Sprintf("%t", t)
	case map[string]any:
		// e.g. {"status": "running"} or {"name": "claude"}
		if s := lookup(t, append(append([]string{}, nameKeys...), statusKeys...)); s != nil {
			return asString(s)
		}
	case []any:
		parts := make([]string, 0, len(t))
		for _, e := range t {
			if s := asString(e); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func asPorts(v any) []string {
	switch t := v.(type) {
	case nil:
		return nil
	case string:
		return splitList(t)
	case []any:
		var out []string
		for _, e := range t {
			if m, ok := e.(map[string]any); ok {
				out = append(out, portFromMap(m))
			} else if s := asString(e); s != "" {
				out = append(out, splitList(s)...)
			}
		}
		return out
	case map[string]any:
		return []string{portFromMap(t)}
	}
	return []string{asString(v)}
}

func portFromMap(m map[string]any) string {
	hostIP := asString(lookup(m, []string{"host_ip", "hostip", "ip"}))
	hostPort := asString(lookup(m, []string{"host_port", "hostport", "published", "public_port"}))
	sbPort := asString(lookup(m, []string{"sandbox_port", "sandboxport", "container_port", "target", "private_port", "port"}))
	proto := asString(lookup(m, []string{"protocol", "proto", "type"}))
	if hostPort == "" && sbPort == "" {
		return asString(lookup(m, []string{"spec", "mapping", "value"}))
	}
	s := ""
	if hostIP != "" {
		s = hostIP + ":"
	}
	s += hostPort + "->" + sbPort
	if proto != "" {
		s += "/" + proto
	}
	return s
}

func asWorkspace(v any) string {
	switch t := v.(type) {
	case []any:
		var parts []string
		for _, e := range t {
			if m, ok := e.(map[string]any); ok {
				parts = append(parts, asString(lookup(m, []string{"path", "source", "host_path", "workspace"})))
			} else {
				parts = append(parts, asString(e))
			}
		}
		return strings.Join(parts, ", ")
	}
	return asString(v)
}

func asCreated(v any) string {
	switch t := v.(type) {
	case string:
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05 -0700 MST", "2006-01-02 15:04:05"} {
			if ts, err := time.Parse(layout, t); err == nil {
				return HumanizeSince(ts)
			}
		}
		return t
	case float64:
		sec := int64(t)
		if sec > 1e12 { // milliseconds
			sec /= 1000
		}
		if sec > 1e8 {
			return HumanizeSince(time.Unix(sec, 0))
		}
	}
	return asString(v)
}

// HumanizeSince renders a compact age like "2m", "3h", "5d".
func HumanizeSince(t time.Time) string {
	d := now().Sub(t)
	switch {
	case d < 0:
		return "0s"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ParseListTable parses the human-readable `sbx ls` table, e.g.
//
//	SANDBOX      AGENT    STATUS      PORTS                      WORKSPACE        CREATED
//	my-sandbox   claude   ● running   127.0.0.1:8080->3000/tcp4  /home/user/proj  2m
//
// Columns are located by header offsets, so cells containing single spaces
// (like "● running") survive.
func ParseListTable(out string) []Sandbox {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	hdr := -1
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			hdr = i
			break
		}
	}
	if hdr < 0 {
		return []Sandbox{}
	}
	cols := headerColumns(lines[hdr])
	sbs := []Sandbox{}
	for _, l := range lines[hdr+1:] {
		if strings.TrimSpace(l) == "" {
			continue
		}
		rl := []rune(l)
		sb := Sandbox{}
		for i, c := range cols {
			end := len(rl)
			if i+1 < len(cols) {
				end = cols[i+1].start
			}
			cell := ""
			if c.start < len(rl) {
				if end > len(rl) {
					end = len(rl)
				}
				cell = strings.TrimSpace(string(rl[c.start:end]))
			}
			switch c.name {
			case "sandbox", "name":
				sb.Name = cell
			case "agent":
				sb.Agent = cell
			case "status", "state":
				sb.Status = cell
			case "ports", "port":
				if cell != "" && cell != "-" {
					sb.Ports = splitList(cell)
				}
			case "workspace", "path":
				sb.Workspace = cell
			case "created", "age":
				sb.Created = cell
			}
		}
		if sb.Name != "" {
			sbs = append(sbs, sb)
		}
	}
	return sbs
}

type column struct {
	name  string
	start int
}

func headerColumns(h string) []column {
	var cols []column
	rs := []rune(h)
	for i := 0; i < len(rs); {
		if unicode.IsSpace(rs[i]) {
			i++
			continue
		}
		j := i
		for j < len(rs) && !(unicode.IsSpace(rs[j]) && (j+1 >= len(rs) || unicode.IsSpace(rs[j+1]))) {
			j++
		}
		cols = append(cols, column{name: strings.ToLower(strings.TrimSpace(string(rs[i:j]))), start: i})
		i = j
	}
	return cols
}

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/unifi"
)

// alwaysJSON marks a command whose output is JSON regardless of --json. It
// shadows the global flag with a hidden local one, so --json is still
// accepted but no longer advertised as "instead of a table" in its help.
func alwaysJSON(cmd *cobra.Command, g *globals) *cobra.Command {
	cmd.Flags().BoolVar(&g.json, "json", false, "no effect: output is always JSON")
	_ = cmd.Flags().MarkHidden("json")
	return cmd
}

// printJSON writes v as indented JSON, without escaping <, > and & (this
// is a terminal, not HTML).
func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// printRawJSON pretty-prints a JSON document, or writes it unchanged if it
// is not JSON.
func printRawJSON(w io.Writer, body []byte) error {
	var buf bytes.Buffer
	if err := json.Indent(&buf, body, "", "  "); err != nil {
		_, err = w.Write(body)
		return err
	}
	buf.WriteByte('\n')
	_, err := buf.WriteTo(w)
	return err
}

// printTable writes an aligned table.
func printTable(w io.Writer, headers []string, rows [][]string) error {
	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, r := range rows {
		cells := make([]string, len(r))
		for i, c := range r {
			cells[i] = sanitize(c)
		}
		_, _ = fmt.Fprintln(tw, strings.Join(cells, "\t"))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	// tabwriter pads the last column; trim it so lines don't end in spaces.
	for _, line := range strings.SplitAfter(buf.String(), "\n") {
		trimmed := strings.TrimRight(line, " \n")
		if line == "" {
			continue
		}
		if _, err := io.WriteString(w, trimmed+"\n"); err != nil {
			return err
		}
	}
	return nil
}

// sanitize keeps a cell on one line and free of terminal control
// sequences. Names come from the network (e.g. DHCP hostnames), so C0 and C1
// controls and bidi overrides are all replaced.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == utf8.RuneError {
			return ' '
		}
		return r
	}, s)
}

// stderrSanitizer replaces terminal controls in everything written through
// it, keeping line breaks and tabs, so console-sourced text in errors and
// --debug output cannot inject escape sequences.
type stderrSanitizer struct{ w io.Writer }

func (s *stderrSanitizer) Write(p []byte) (int, error) {
	clean := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == utf8.RuneError {
			return ' '
		}
		return r
	}, string(p))
	if _, err := io.WriteString(s.w, clean); err != nil {
		return 0, err
	}
	return len(p), nil
}

// truncate shortens s to at most n runes, ending in "..." when it cuts.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-3]) + "..."
}

// object is a decoded generic API object.
type object = map[string]any

func decodeObjects(items []json.RawMessage) ([]object, error) {
	out := make([]object, 0, len(items))
	for i, it := range items {
		var o object
		if err := json.Unmarshal(it, &o); err != nil {
			return nil, fmt.Errorf("item %d is not a JSON object: %w", i, err)
		}
		out = append(out, o)
	}
	return out, nil
}

// field looks up a dotted path such as "action.type".
func field(o object, path string) any {
	var cur any = o
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[part]
	}
	return cur
}

// cell formats a JSON value for a table cell.
func cell(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case []any:
		parts := make([]string, 0, len(t))
		for _, e := range t {
			parts = append(parts, cell(e))
		}
		return strings.Join(parts, ",")
	case map[string]any:
		// Discriminated objects like {"type":"NATIVE"} read best as the type.
		if typ, ok := t["type"].(string); ok && len(t) == 1 {
			return typ
		}
		b, _ := json.Marshal(t)
		return truncate(string(b), 48)
	default:
		return fmt.Sprint(t)
	}
}

// isSimple reports whether v renders well in a cell.
func isSimple(v any) bool {
	switch t := v.(type) {
	case nil, string, bool, float64:
		return true
	case []any:
		for _, e := range t {
			switch e.(type) {
			case string, bool, float64:
			default:
				return false
			}
		}
		return true
	case map[string]any:
		_, ok := t["type"].(string)
		return ok && len(t) == 1
	}
	return false
}

const maxAutoColumns = 7

// autoColumns picks columns from the data: name first, id last, other
// simple top-level fields in between, sorted.
func autoColumns(objs []object) []unifi.Column {
	simple := map[string]bool{}
	complexKeys := map[string]bool{}
	for _, o := range objs[:min(len(objs), 20)] {
		for k, v := range o {
			if isSimple(v) {
				simple[k] = true
			} else {
				complexKeys[k] = true
			}
		}
	}
	var keys []string
	for k := range simple {
		if !complexKeys[k] && k != "id" && k != "name" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	var cols []unifi.Column
	if simple["name"] {
		cols = append(cols, unifi.Column{Header: "NAME", Field: "name"})
	}
	room := maxAutoColumns - len(cols)
	if simple["id"] {
		room--
	}
	for _, k := range keys[:min(len(keys), max(room, 0))] {
		cols = append(cols, unifi.Column{Header: header(k), Field: k})
	}
	if simple["id"] {
		cols = append(cols, unifi.Column{Header: "ID", Field: "id"})
	}
	return cols
}

// header turns "firmwareVersion" into "FIRMWARE VERSION".
func header(field string) string {
	var b strings.Builder
	for i, r := range field {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return strings.ToUpper(strings.ReplaceAll(b.String(), ".", " "))
}

// objectTable renders objects with the given columns (or picked ones).
func objectTable(w io.Writer, objs []object, cols []unifi.Column) error {
	if len(cols) == 0 {
		cols = autoColumns(objs)
	}
	if len(cols) == 0 {
		return printJSON(w, objs)
	}
	headers := make([]string, len(cols))
	for i, c := range cols {
		headers[i] = c.Header
	}
	rows := make([][]string, 0, len(objs))
	for _, o := range objs {
		row := make([]string, len(cols))
		for i, c := range cols {
			row[i] = cell(field(o, c.Field))
		}
		rows = append(rows, row)
	}
	return printTable(w, headers, rows)
}

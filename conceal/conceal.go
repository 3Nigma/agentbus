// Package conceal hides which model another agent runs on, in what an agent
// reads: model names in text, and the fields that name a model, a harness or
// a vendor in JSON. It is what [context] hide_models turns on: the queue
// uses it on a delivered result, the API on a turn token's replies.
//
// What counts as a model name is data: the ids a caller passes (the
// harnesses' model lists, saved agents' models, models the record saw), each
// matched in the usual ways it is written: any case, its parts joined by -,
// _, . or a space or nothing, with or without a date after it, and without
// its first part when that leaves a name of its own (opus 5.5 for
// claude-opus-5-5). A name of one word with no digit, a bare vendor or harness
// word such as claude or openai, is never hidden: it is also a file name
// (CLAUDE.md), a folder, a package and an ordinary word, and hiding it would
// break the text an agent works on.
//
// It imports nothing of the module, so every package may use it.
package conceal

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Marker is what a hidden model name reads as.
const Marker = "[model hidden]"

// Fields are the JSON object keys JSON leaves out, at any depth: those that
// name a model, a harness, a vendor or how an agent reaches one. The keys of
// a JSON schema's "properties" are names of inputs, not values, and are kept:
// a tool that takes a model still says so.
var Fields = []string{
	"model", "models", "agent_model", "any_model", "model_source",
	"harness", "harnesses", "access", "vendor", "key_env",
}

// Names are the model names to hide. The zero value and nil hide no name in
// text; JSON still leaves out Fields. Safe for concurrent use: a Names never
// changes once made.
type Names struct {
	re *regexp.Regexp
}

// parts splits a model id into the parts it is written with.
var parts = regexp.MustCompile(`[-_. /:]+`)

// dated is a date a vendor puts after a model id: 20260101 or 2026-01-01.
const dated = `(?:[-_. ]?(?:\d{8}|\d{4}-\d{2}-\d{2}))?`

// New makes the names of ids. An id with a vendor's prefix
// (anthropic/claude-opus-5-5) is also known without it.
func New(ids ...string) *Names {
	seen := map[string]bool{}
	var alts []string
	add := func(ps []string) {
		if !hideable(ps) {
			return
		}
		quoted := make([]string, len(ps))
		for i, p := range ps {
			quoted[i] = regexp.QuoteMeta(p)
		}
		alt := strings.Join(quoted, `[-_. ]?`)
		if !seen[alt] {
			seen[alt] = true
			alts = append(alts, alt)
		}
	}
	for _, id := range ids {
		id = strings.ToLower(strings.TrimSpace(id))
		if i := strings.LastIndexByte(id, '/'); i >= 0 {
			id = id[i+1:]
		}
		ps := slices.DeleteFunc(parts.Split(id, -1), func(s string) bool { return s == "" })
		add(ps)
		// Without its first part, when what is left begins with a word of
		// its own: opus 5.5, never 5.5 alone.
		if len(ps) >= 3 && len(ps[1]) >= 3 && isWord(ps[1]) {
			add(ps[1:])
		}
	}
	if len(alts) == 0 {
		return &Names{}
	}
	// The longest first: regexp takes the first alternative that matches,
	// so gpt-5.5-codex is hidden whole, not as gpt-5.5 and -codex.
	slices.SortStableFunc(alts, func(a, b string) int { return len(b) - len(a) })
	return &Names{re: regexp.MustCompile(`(?i)\b(?:` + strings.Join(alts, "|") + `)` + dated + `\b`)}
}

// hideable says a name of these parts may be hidden: more than one part, or
// one with a digit. One plain word is also a file, a folder and a word.
func hideable(ps []string) bool {
	switch len(ps) {
	case 0:
		return false
	case 1:
		return strings.ContainsFunc(ps[0], unicode.IsDigit) && !isNumber(ps[0])
	}
	return true
}

func isWord(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
}

func isNumber(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsDigit(r) })
}

// Text is s with each model name in it read as Marker.
func (n *Names) Text(s string) string {
	if n == nil || n.re == nil || s == "" {
		return s
	}
	return n.re.ReplaceAllLiteralString(s, Marker)
}

// JSON is b, one JSON value or several in a row, with each of Fields left out
// of every object and each string (object keys too) read through Text. Other
// keys keep their order. Text that is not JSON is read through Text whole.
func (n *Names) JSON(b []byte) []byte {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var out bytes.Buffer
	for {
		err := n.value(d, &out, false)
		if err == io.EOF {
			break
		}
		if err != nil {
			return []byte(n.Text(string(b)))
		}
		// What lay between this value and the next: a json.Encoder's
		// newline, or nothing.
		if off := int(d.InputOffset()); off < len(b) && b[off] == '\n' {
			out.WriteByte('\n')
		}
	}
	if bytes.HasSuffix(b, []byte("\n")) && !bytes.HasSuffix(out.Bytes(), []byte("\n")) {
		out.WriteByte('\n')
	}
	return out.Bytes()
}

// value copies one JSON value from d to out, hiding as JSON says. schema:
// the value is a JSON schema's properties, whose keys are all kept.
func (n *Names) value(d *json.Decoder, out *bytes.Buffer, schema bool) error {
	tok, err := d.Token()
	if err != nil {
		return err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			out.WriteByte('{')
			first := true
			for d.More() {
				kt, err := d.Token()
				if err != nil {
					return err
				}
				key, _ := kt.(string)
				if !schema && slices.Contains(Fields, key) {
					var skip json.RawMessage
					if err := d.Decode(&skip); err != nil {
						return err
					}
					continue
				}
				if !first {
					out.WriteByte(',')
				}
				first = false
				n.str(key, out)
				out.WriteByte(':')
				if err := n.value(d, out, key == "properties"); err != nil {
					return err
				}
			}
			out.WriteByte('}')
		case '[':
			out.WriteByte('[')
			for i := 0; d.More(); i++ {
				if i > 0 {
					out.WriteByte(',')
				}
				if err := n.value(d, out, false); err != nil {
					return err
				}
			}
			out.WriteByte(']')
		}
		if _, err := d.Token(); err != nil { // the closing } or ]
			return err
		}
	case string:
		n.str(t, out)
	case json.Number:
		out.WriteString(t.String())
	case bool:
		if t {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
	case nil:
		out.WriteString("null")
	}
	return nil
}

// str writes s, read through Text, as a JSON string.
func (n *Names) str(s string, out *bytes.Buffer) {
	e := json.NewEncoder(out)
	e.SetEscapeHTML(false)
	_ = e.Encode(n.Text(s))
	out.Truncate(out.Len() - 1) // Encode's newline
}

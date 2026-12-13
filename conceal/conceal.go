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
// name a model, a harness, a vendor or how an agent reaches one. client is
// the harness's User-Agent (claude-cli/2.1.318). An agent key is left out
// too when its value is a harness's name (WithHarnesses): the record's
// turns, events and sessions name their harness there, where a saved
// agent's id is kept. The keys of
// a JSON schema's "properties" are names of inputs, not values, and are kept:
// a tool that takes a model still says so.
var Fields = []string{
	"model", "models", "agent_model", "any_model", "model_source",
	"harness", "harnesses", "access", "vendor", "key_env", "client",
}

// agentKey is the key JSON leaves out when its value is a harness's name.
const agentKey = "agent"

// Names are the model names to hide. The zero value and nil hide no name in
// text; JSON still leaves out Fields. Safe for concurrent use: a Names never
// changes once made.
type Names struct {
	re *regexp.Regexp
	// vendors are the words Reply hides beside the names: each id's vendor
	// prefix and family word, and any WithVendors adds. vre matches them.
	vendors []string
	vre     *regexp.Regexp
	// harnesses are the names an agent key's value is left out for.
	harnesses []string
}

// VendorMarker is what a hidden vendor or harness word reads as in Reply.
const VendorMarker = "[vendor hidden]"

// parts splits a model id into the parts it is written with.
var parts = regexp.MustCompile(`[-_. /:]+`)

// dated is a date a vendor puts after a model id: 20260101 or 2026-01-01.
const dated = `(?:[-_. ]?(?:\d{8}|\d{4}-\d{2}-\d{2}))?`

// New makes the names of ids. An id with a vendor's prefix
// (anthropic/claude-opus-5-5) is also known without it, and with it is
// hidden whole, prefix and all.
func New(ids ...string) *Names {
	seen := map[string]bool{}
	var alts, prefixes, vendors []string
	vendor := func(w string) {
		if w != "" && !slices.Contains(vendors, w) {
			vendors = append(vendors, w)
		}
	}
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
			if p := id[:i]; p != "" && !slices.Contains(prefixes, p) {
				prefixes = append(prefixes, p)
				vendor(p)
			}
			id = id[i+1:]
		}
		ps := slices.DeleteFunc(parts.Split(id, -1), func(s string) bool { return s == "" })
		add(ps)
		// The id as it is written, too: an id may hold a character the
		// spellings above split on and never join with, such as the : of
		// acme/custom7:free (run.ModelShape allows it).
		if hideable(ps) {
			if lit := regexp.QuoteMeta(id); !seen[lit] {
				seen[lit] = true
				alts = append(alts, lit)
			}
		}
		// The family word an id starts with (claude, gpt, gemini) says
		// whose model it is: Reply hides it on its own.
		if len(ps) >= 2 && len(ps[0]) >= 3 && isWord(ps[0]) {
			vendor(ps[0])
		}
		// Without its first part, when what is left begins with a word of
		// its own: opus 5.5, never 5.5 alone.
		if len(ps) >= 3 && len(ps[1]) >= 3 && isWord(ps[1]) {
			add(ps[1:])
		}
	}
	n := &Names{}
	if len(alts) > 0 {
		// The longest first: regexp takes the first alternative that
		// matches, so gpt-5.5-codex is hidden whole, not as gpt-5.5 and
		// -codex.
		longestFirst(alts)
		prefix := ""
		if len(prefixes) > 0 {
			quoted := make([]string, len(prefixes))
			for i, p := range prefixes {
				quoted[i] = regexp.QuoteMeta(p)
			}
			longestFirst(quoted)
			prefix = `(?:(?:` + strings.Join(quoted, "|") + `)/)?`
		}
		n.re = regexp.MustCompile(`(?i)\b` + prefix + `(?:` + strings.Join(alts, "|") + `)` + dated + `\b`)
	}
	return n.WithVendors(vendors...)
}

// WithHarnesses is n that also leaves out, in JSON, an agent key whose value
// is one of names: a harness's name, such as claude or codex. A saved
// agent's id there is kept, unless it is a harness's name too, as the
// default agents' are.
func (n *Names) WithHarnesses(names ...string) *Names {
	out := &Names{}
	if n != nil {
		*out = *n
		out.harnesses = slices.Clone(n.harnesses)
	}
	for _, h := range names {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" && !slices.Contains(out.harnesses, h) {
			out.harnesses = append(out.harnesses, h)
		}
	}
	return out
}

func longestFirst(alts []string) {
	slices.SortStableFunc(alts, func(a, b string) int { return len(b) - len(a) })
}

// WithVendors is n that also hides, in Reply, each of words: a vendor's or a
// harness's name, such as OpenAI or Claude Code. Text and JSON are as n's.
func (n *Names) WithVendors(words ...string) *Names {
	out := &Names{}
	if n != nil {
		out.re = n.re
		out.vendors = slices.Clone(n.vendors)
		out.harnesses = n.harnesses
	}
	for _, w := range words {
		w = strings.ToLower(strings.TrimSpace(w))
		if w != "" && !slices.Contains(out.vendors, w) {
			out.vendors = append(out.vendors, w)
		}
	}
	if len(out.vendors) == 0 {
		return out
	}
	alts := make([]string, len(out.vendors))
	for i, w := range out.vendors {
		alts[i] = strings.Join(strings.Fields(regexp.QuoteMeta(w)), `\s+`)
	}
	longestFirst(alts)
	out.vre = regexp.MustCompile(`(?i)\b(?:` + strings.Join(alts, "|") + `)\b`)
	return out
}

// pathy are the characters that, next to a vendor word, make it part of a
// file, a folder, an import or a name in code (CLAUDE.md, .claude/,
// github.com/openai/openai-go, claude-code): Reply leaves those alone.
const pathy = "./\\_-@:~"

// Reply is s, another agent's words (its reply or its error), with each
// model name read as Marker, as Prose does, and each vendor or harness word
// standing on its own read as VendorMarker. A vendor word that is part of a
// path, a file name or code (a fenced block or a `span`) is kept: package
// openai and codex --version are code, not who wrote it. A model name in code
// is still hidden: `claude-opus-5-5` names the model all the same.
func (n *Names) Reply(s string) string {
	s = n.Prose(s)
	if n == nil || n.vre == nil || s == "" {
		return s
	}
	code := codeRanges(s)
	return replaceKept(s, n.vre, VendorMarker, func(m []int) bool {
		return inRanges(code, m[0]) ||
			(m[0] > 0 && strings.ContainsRune(pathy, rune(s[m[0]-1]))) ||
			(m[1] < len(s) && strings.ContainsRune(pathy, rune(s[m[1]])) && !endsSentence(s, m[1]))
	})
}

// Prose is s with each model name read as Marker, as Text does, but a name
// that is part of a path or a file name is kept: src/claude-haiku.go and
// claude-opus-5-5/ name a file the next agent may have to open, not the model
// an agent runs on. A name followed by / or \, or by a dot and a letter that
// does not end a sentence, is such a part.
func (n *Names) Prose(s string) string {
	if n == nil || n.re == nil || s == "" {
		return s
	}
	return replaceKept(s, n.re, Marker, func(m []int) bool {
		return m[1] < len(s) && inPath(s, m[1])
	})
}

// inPath says the character at i, just after a name, makes the name part of
// a path or a file name.
func inPath(s string, i int) bool {
	switch s[i] {
	case '/', '\\':
		return true
	case '.':
		return !endsSentence(s, i) && i+1 < len(s) && unicode.IsLetter(rune(s[i+1]))
	}
	return false
}

// replaceKept is s with each match of re read as marker, but those keep says
// to keep.
func replaceKept(s string, re *regexp.Regexp, marker string, keep func(m []int) bool) string {
	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringIndex(s, -1) {
		if keep(m) {
			continue
		}
		b.WriteString(s[last:m[0]])
		b.WriteString(marker)
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// codeRanges are the byte ranges of s that are code in Markdown: fenced
// blocks (``` or ~~~ at a line's start, to the same fence or the end) and
// inline spans (a run of backticks to the next run of the same length).
func codeRanges(s string) [][2]int {
	var out [][2]int
	fence, fenceStart := "", 0
	textStart := 0 // where the text outside fences, not yet read for spans, starts
	for i := 0; i < len(s); {
		end := strings.IndexByte(s[i:], '\n')
		if end < 0 {
			end = len(s)
		} else {
			end += i + 1
		}
		line := strings.TrimLeft(s[i:end], " ")
		switch {
		case fence == "" && (strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~")):
			out = append(out, inlineSpans(s, textStart, i)...)
			fence, fenceStart = line[:3], i
		case fence != "" && strings.HasPrefix(line, fence):
			out = append(out, [2]int{fenceStart, end})
			fence, textStart = "", end
		}
		i = end
	}
	if fence != "" {
		return append(out, [2]int{fenceStart, len(s)})
	}
	return append(out, inlineSpans(s, textStart, len(s))...)
}

// inlineSpans are the `code` spans of s[from:to].
func inlineSpans(s string, from, to int) [][2]int {
	var out [][2]int
	for i := from; i < to; {
		if s[i] != '`' {
			i++
			continue
		}
		run := i
		for run < to && s[run] == '`' {
			run++
		}
		ticks := s[i:run]
		closing := -1
		for j := run; j < to; {
			k := strings.Index(s[j:to], ticks)
			if k < 0 {
				break
			}
			k += j
			if k+len(ticks) < to && s[k+len(ticks)] == '`' { // a longer run
				for k < to && s[k] == '`' {
					k++
				}
				j = k
				continue
			}
			closing = k + len(ticks)
			break
		}
		if closing < 0 {
			i = run
			continue
		}
		out = append(out, [2]int{i, closing})
		i = closing
	}
	return out
}

func inRanges(rs [][2]int, i int) bool {
	for _, r := range rs {
		if i >= r[0] && i < r[1] {
			return true
		}
	}
	return false
}

// endsSentence says the character at i, next to a word, ends a sentence or
// a clause: a full stop or a colon followed by a space or the end.
func endsSentence(s string, i int) bool {
	return (s[i] == '.' || s[i] == ':') && (i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\n')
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
				if !schema && key == agentKey && n != nil && len(n.harnesses) > 0 {
					// Read the value whole to see whether it names a harness.
					var raw json.RawMessage
					if err := d.Decode(&raw); err != nil {
						return err
					}
					var name string
					if json.Unmarshal(raw, &name) == nil && slices.Contains(n.harnesses, strings.ToLower(name)) {
						continue
					}
					if !first {
						out.WriteByte(',')
					}
					first = false
					n.str(key, out)
					out.WriteByte(':')
					sub := json.NewDecoder(bytes.NewReader(raw))
					sub.UseNumber()
					if err := n.value(sub, out, false); err != nil {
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

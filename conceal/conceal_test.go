package conceal

import (
	"strings"
	"testing"
)

func TestTextHidesEachWayANameIsWritten(t *testing.T) {
	n := New("claude-opus-5-5", "anthropic/claude-sonnet-5-5", "gpt-5.5", "gpt-5.5-codex", "o3")
	for _, s := range []string{
		"claude-opus-5-5",
		"Claude Opus 5.5",
		"CLAUDE_OPUS_5_5",
		"claude-opus-5-5-20260101",
		"Opus 5.5",
		"claude-sonnet-5-5",
		"anthropic/claude-sonnet-5-5",
		"GPT-5.5",
		"gpt 5.5",
		"o3",
	} {
		got := n.Text("ran on " + s + ".")
		if got != "ran on "+Marker+"." {
			t.Errorf("Text(%q) = %q", s, got)
		}
	}
	// The longest name is hidden whole.
	if got := n.Text("gpt-5.5-codex wrote it"); got != Marker+" wrote it" {
		t.Errorf("Text(gpt-5.5-codex) = %q", got)
	}
}

func TestTextLeavesWordsFilesAndPathsAlone(t *testing.T) {
	n := New("claude-opus-5-5", "gpt-5.5", "claude", "openai", "opus", "5")
	for _, s := range []string{
		"see CLAUDE.md and AGENTS.md",
		"/home/x/claude/notes.txt",
		`import "github.com/openai/openai-go"`,
		"a magnum opus",
		"the claude harness",
		"5 files, 5.5 seconds",
		"claude-opus-5-55 is not a name we know",
	} {
		if got := n.Text(s); got != s {
			t.Errorf("Text(%q) = %q", s, got)
		}
	}
}

func TestNilAndEmptyNamesHideNoText(t *testing.T) {
	var n *Names
	if got := n.Text("gpt-5.5"); got != "gpt-5.5" {
		t.Errorf("nil Text = %q", got)
	}
	if got := New().Text("gpt-5.5"); got != "gpt-5.5" {
		t.Errorf("empty Text = %q", got)
	}
	if got := string(n.JSON([]byte(`{"model":"x","a":1}`))); got != `{"a":1}` {
		t.Errorf("nil JSON = %s", got)
	}
}

func TestJSONLeavesOutFieldsAtAnyDepthAndKeepsOrder(t *testing.T) {
	n := New("gpt-5.5")
	in := `{"z":1,"model":"gpt-5.5","name":"reviewer","window":{"model":"gpt-5.5","harness":"codex","size":400000},` +
		`"agents":[{"id":"a_1","access":"api","key_env":"OPENAI_API_KEY","tools":true,"description":"runs gpt-5.5 <fast>"}],` +
		`"vendor":"openai","n":1.50,"ok":false,"none":null,"gpt-5.5":"a key"}` + "\n"
	want := `{"z":1,"name":"reviewer","window":{"size":400000},` +
		`"agents":[{"id":"a_1","tools":true,"description":"runs ` + Marker + ` <fast>"}],` +
		`"n":1.50,"ok":false,"none":null,"` + Marker + `":"a key"}` + "\n"
	if got := string(n.JSON([]byte(in))); got != want {
		t.Errorf("JSON:\n got %s\nwant %s", got, want)
	}
}

func TestJSONOfSeveralValuesAndOfText(t *testing.T) {
	n := New("gpt-5.5")
	in := "{\"model\":\"gpt-5.5\"}\n[\"gpt-5.5\"]\n"
	if got := string(n.JSON([]byte(in))); got != "{}\n[\""+Marker+"\"]\n" {
		t.Errorf("several = %q", got)
	}
	if got := string(n.JSON([]byte("not JSON: gpt-5.5"))); got != "not JSON: "+Marker {
		t.Errorf("text = %q", got)
	}
	if got := n.JSON(nil); len(got) != 0 {
		t.Errorf("empty = %q", got)
	}
}

func TestNoFieldIsAnotherAgentsCount(t *testing.T) {
	// model_calls is a count, not a name: it stays.
	for _, f := range Fields {
		if strings.HasSuffix(f, "_calls") {
			t.Errorf("Fields leaves out %s", f)
		}
	}
}

// A JSON schema keeps the names of its inputs: a tool that takes a model
// still says so, though a model named as a value is hidden.
func TestJSONKeepsASchemasProperties(t *testing.T) {
	n := New("gpt-5.5")
	in := `{"name":"start_agent","inputSchema":{"type":"object","properties":{"model":{"type":"string","description":"such as gpt-5.5"},"prompt":{"type":"string"}},"required":["prompt"]},"model":"gpt-5.5"}`
	want := `{"name":"start_agent","inputSchema":{"type":"object","properties":{"model":{"type":"string","description":"such as ` + Marker + `"},"prompt":{"type":"string"}},"required":["prompt"]}}`
	if got := string(n.JSON([]byte(in))); got != want {
		t.Errorf("JSON:\n got %s\nwant %s", got, want)
	}
}

// Reply also hides each vendor and harness word standing on its own: the
// ids' prefixes and family words, and the words WithVendors adds. A word in
// a path, a file name, an import or a name in code is kept, and Text never
// hides one.
func TestReplyHidesVendorWords(t *testing.T) {
	n := New("anthropic/claude-sonnet-5-5", "gpt-5.5").WithVendors("OpenAI", "Claude Code", "codex")
	for in, want := range map[string]string{
		"As an OpenAI model, I agree.":            "As an " + VendorMarker + " model, I agree.",
		"I am Claude, made by Anthropic.":         "I am " + VendorMarker + ", made by " + VendorMarker + ".",
		"Claude Code ran it; GPT did not.":        VendorMarker + " ran it; " + VendorMarker + " did not.",
		"I am codex:":                             "I am " + VendorMarker + ":",
		"see CLAUDE.md and .claude/settings.json": "see CLAUDE.md and .claude/settings.json",
		"import github.com/openai/openai-go":      "import github.com/openai/openai-go",
		"run claude-code or codex_cli":            "run claude-code or codex_cli",
		"anthropic/claude-sonnet-5-5 wrote it":    Marker + " wrote it",
	} {
		if got := n.Reply(in); got != want {
			t.Errorf("Reply(%q) = %q, want %q", in, got, want)
		}
	}
	if got := n.Text("As an OpenAI model"); got != "As an OpenAI model" {
		t.Errorf("Text hid a vendor word: %q", got)
	}
	var none *Names
	if got := none.Reply("OpenAI"); got != "OpenAI" {
		t.Errorf("nil Reply = %q", got)
	}
}

// An id may hold a character no spelling joins its parts with, such as the
// : of an OpenRouter tag: it is hidden as it is written (CodeRabbit on #449,
// 2026-12-13: acme/custom7:free stayed visible).
func TestTextHidesAnIdAsItIsWritten(t *testing.T) {
	n := New("acme/custom7:free")
	for _, s := range []string{"acme/custom7:free", "custom7:free", "custom7-free"} {
		if got := n.Text("ran on " + s + " today"); got != "ran on "+Marker+" today" {
			t.Errorf("Text(%q) = %q", s, got)
		}
	}
}

// A vendor word in code is code, not who wrote it: a fenced block and an
// inline span keep it. A model name in code is still hidden (CodeRabbit on
// #449, 2026-12-13: package openai read as package [vendor hidden]).
func TestReplyKeepsVendorWordsInCode(t *testing.T) {
	n := New("gpt-5.5").WithVendors("OpenAI", "codex")
	for in, want := range map[string]string{
		"Done:\n```go\npackage openai\nconst codex = 1\n```\nOpenAI agrees.": "Done:\n```go\npackage openai\nconst codex = 1\n```\n" + VendorMarker + " agrees.",
		"Run `codex --version` first, as Codex says.":                        "Run `codex --version` first, as " + VendorMarker + " says.",
		"``a `codex` b`` then codex":                                         "``a `codex` b`` then " + VendorMarker,
		"~~~\nopenai\n":                                                      "~~~\nopenai\n",
		"Use `gpt-5.5` here.":                                                "Use `" + Marker + "` here.",
		"an ` alone, openai":                                                 "an ` alone, " + VendorMarker,
	} {
		if got := n.Reply(in); got != want {
			t.Errorf("Reply(%q) = %q, want %q", in, got, want)
		}
	}
}

// A model name that is part of a path or a file name is kept in prose: the
// next agent may have to open the file (CodeRabbit on #449, 2026-12-13:
// src/claude-haiku.go read as src/[model hidden].go). Text keeps hiding it.
func TestProseKeepsPathsAndFileNames(t *testing.T) {
	n := New("claude-haiku", "anthropic/claude-opus-5-5")
	for in, want := range map[string]string{
		"edited src/claude-haiku.go":                     "edited src/claude-haiku.go",
		"see claude-haiku/notes and C:\\claude-haiku\\x": "see claude-haiku/notes and C:\\claude-haiku\\x",
		"I ran on claude-haiku.":                         "I ran on " + Marker + ".",
		"I ran on claude-haiku. Then":                    "I ran on " + Marker + ". Then",
		"anthropic/claude-opus-5-5 wrote it":             Marker + " wrote it",
		"(claude-haiku), claude-haiku:":                  "(" + Marker + "), " + Marker + ":",
	} {
		if got := n.Prose(in); got != want {
			t.Errorf("Prose(%q) = %q, want %q", in, got, want)
		}
		if got := n.Reply(in); got != want {
			t.Errorf("Reply(%q) = %q, want %q", in, got, want)
		}
	}
	if got := n.Text("src/claude-haiku.go"); got != "src/"+Marker+".go" {
		t.Errorf("Text = %q", got)
	}
}

// The record names a turn's, an event's and a session's harness under agent,
// and its User-Agent under client: JSON leaves both out. A saved agent's id
// under agent is kept (CodeRabbit on #449, 2026-12-13).
func TestJSONLeavesOutHarnessUnderAgentAndClient(t *testing.T) {
	n := New("gpt-5.5").WithHarnesses("claude", "Codex").WithVendors("openai")
	in := `[{"id":"t_1","agent":"codex","agent_id":"a_9","client":"codex_cli_rs/0.99"},` +
		`{"kind":"session.agent","agent":"Claude"},` +
		`{"kind":"result","agent":"a_9","n":2},` +
		`{"agent":{"name":"x","n":1.5}},` +
		`{"inputSchema":{"properties":{"agent":{"type":"string"},"client":{"type":"string"}}}}]`
	want := `[{"id":"t_1","agent_id":"a_9"},` +
		`{"kind":"session.agent"},` +
		`{"kind":"result","agent":"a_9","n":2},` +
		`{"agent":{"name":"x","n":1.5}},` +
		`{"inputSchema":{"properties":{"agent":{"type":"string"},"client":{"type":"string"}}}}]`
	if got := string(n.JSON([]byte(in))); got != want {
		t.Errorf("JSON:\n got %s\nwant %s", got, want)
	}
	// WithVendors keeps the harnesses, and New alone has none.
	if got := string(New().JSON([]byte(`{"agent":"codex"}`))); got != `{"agent":"codex"}` {
		t.Errorf("no harnesses: %s", got)
	}
}

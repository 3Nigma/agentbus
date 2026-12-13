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

package run

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/staysup/agentbus/event"
	"github.com/staysup/agentbus/ids"
	"github.com/staysup/agentbus/store"
)

func transcriptEngine(t *testing.T, names map[string]string) (*Engine, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e, err := New(Config{Store: st, AgentName: func(id string) string { return names[id] }})
	if err != nil {
		t.Fatal(err)
	}
	return e, st
}

func turnWith(t *testing.T, st *store.Store, n int, agentID, agent, model, prompt, reply string) {
	t.Helper()
	id := "t" + string(rune('0'+n))
	evs := []event.Event{{ID: id + "a", Kind: event.TurnStarted, Session: "s", Turn: id, Text: prompt, Harness: agent, AgentID: ids.AgentID(agentID)}}
	if model != "" {
		evs = append(evs, event.Event{ID: id + "b", Kind: event.ModelRequested, Session: "s", Turn: id, Exchange: "x-" + id, Model: model},
			event.Event{ID: id + "c", Kind: event.ModelResponded, Session: "s", Turn: id, Exchange: "x-" + id, Status: 200, Text: reply})
	}
	for _, e := range evs {
		if _, _, err := st.Append(e); err != nil {
			t.Fatal(err)
		}
	}
}

// The transcript names each turn's agent by its saved name and model, or by
// its harness, gives the person's words and the final reply, oldest first,
// says when a turn had no reply, and sits between a head and a foot that
// say what it is: a switch of agent, or a history that cannot be rebuilt.
func TestTranscript(t *testing.T) {
	e, st := transcriptEngine(t, map[string]string{"a_1": "Claude Code · haiku"})
	turnWith(t, st, 1, "a_1", "claude", "claude-haiku", "remember OSPREY-9", "OK")
	turnWith(t, st, 2, "", "codex", "gpt-x", "which word?", "OSPREY-9")
	turnWith(t, st, 3, "a_gone", "claude", "", "stopped early", "")
	for _, head := range []string{transcriptHead, transcriptLostHead} {
		got, err := e.transcript("s", 10, head, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := head +
			"--- Turn 1, the person to Claude Code · haiku (model claude-haiku) ---\nremember OSPREY-9\n\n" +
			"--- Turn 1, Claude Code · haiku (model claude-haiku) replied ---\nOK\n\n" +
			"--- Turn 2, the person to Codex (model gpt-x) ---\nwhich word?\n\n" +
			"--- Turn 2, Codex (model gpt-x) replied ---\nOSPREY-9\n\n" +
			"--- Turn 3, the person to Claude Code ---\nstopped early\n\n" +
			"--- Turn 3, Claude Code replied ---\n(no reply: the turn ended without one)\n\n" +
			transcriptFoot
		if got != want {
			t.Errorf("transcript\n got %q\nwant %q", got, want)
		}
	}
}

// Past its budget the transcript keeps the newest turns and says how many
// it left out; a long reply is cut and marked; and a prompt near MaxPrompt
// leaves no room, so there is no transcript.
func TestTranscriptBudget(t *testing.T) {
	e, st := transcriptEngine(t, nil)
	big := strings.Repeat("r", transcriptReplyMax+100)
	for i := 1; i <= 9; i++ {
		turnWith(t, st, i, "", "claude", "m", "q"+string(rune('0'+i)), big)
	}
	for _, head := range []string{transcriptHead, transcriptLostHead} {
		got, err := e.transcript("s", 10, head, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) > TranscriptMax {
			t.Errorf("%d bytes, over %d", len(got), TranscriptMax)
		}
		if !strings.Contains(got, "--- Turn 9, the person") || strings.Contains(got, "--- Turn 1, the person") ||
			!strings.Contains(got, " earlier turns are left out: they do not fit.]") || !strings.Contains(got, " [… cut]") {
			t.Errorf("transcript kept the wrong turns or marks:\n%.600s", got)
		}
		if got, _ := e.transcript("s", MaxPrompt-100, head, nil); got != "" {
			t.Errorf("a prompt near MaxPrompt still got %d bytes of transcript", len(got))
		}
	}
}

// With models hidden the transcript names each earlier agent by its saved
// name alone, or as "an agent", never by harness or model, and hides the
// models' names in what was asked and replied. A saved name is the person's
// own words and is kept.
func TestTranscriptHidesModels(t *testing.T) {
	e, st := transcriptEngine(t, map[string]string{"a_1": "reviewer"})
	turnWith(t, st, 1, "a_1", "claude", "m-secret-1", "are you m-secret-1?", "yes, M-Secret-1 here")
	turnWith(t, st, 2, "", "codex", "gpt-x-9", "which model?", "gpt-x-9, run by Codex; see codex/notes.md")
	got, err := e.transcript("s", 10, transcriptHead, &modelHiding{})
	if err != nil {
		t.Fatal(err)
	}
	want := transcriptHead +
		"--- Turn 1, the person to reviewer ---\nare you [model hidden]?\n\n" +
		"--- Turn 1, reviewer replied ---\nyes, [model hidden] here\n\n" +
		"--- Turn 2, the person to an agent ---\nwhich model?\n\n" +
		"--- Turn 2, an agent replied ---\n[model hidden], run by [vendor hidden]; see codex/notes.md\n\n" +
		transcriptFoot
	if got != want {
		t.Errorf("transcript\n got %q\nwant %q", got, want)
	}
}

// Control's models are hidden too: a saved agent's that this session never
// ran (CodeRabbit on #449, 2026-12-13: "the alternative model is
// m-secret-1" stayed). A name in a path or a file name is kept, as is a
// vendor word in code, so the next agent reads files and code as they are.
func TestTranscriptHidesControlsModelsAndKeepsPaths(t *testing.T) {
	e, st := transcriptEngine(t, nil)
	turnWith(t, st, 1, "", "claude", "m-worker-2", "edit src/m-secret-1.go",
		"The alternative model is m-secret-1. I edited src/m-secret-1.go:\n```go\nconst codex = 1\n```")
	got, err := e.transcript("s", 10, transcriptHead, &modelHiding{more: []string{"m-secret-1"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"edit src/m-secret-1.go\n", "The alternative model is [model hidden]. I edited src/m-secret-1.go:", "const codex = 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("transcript lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "m-worker-2") {
		t.Errorf("transcript names the session's model:\n%s", got)
	}
}

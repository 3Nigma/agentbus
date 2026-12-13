package main

import (
	"path/filepath"
	"testing"

	"github.com/staysup/agentbus/agents"
	"github.com/staysup/agentbus/conceal"
	"github.com/staysup/agentbus/event"
	"github.com/staysup/agentbus/settings"
)

// Control hides nothing until the person turns [context] hide_models on;
// then it hides every model it knows: a saved agent's, the price table's,
// and the turn's own, read again on each call, so a change holds at once.
func TestModelNamesFollowThePolicy(t *testing.T) {
	db, err := settings.OpenDB(filepath.Join(t.TempDir(), settings.DBFile), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	saved, err := agents.Open(db, event.Owner{Kind: event.OwnerPerson, ID: "o_1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := saved.Create(agents.Fields{Name: "Reviewer", Harness: "codex", Access: agents.API, Model: "m-saved-7", Mode: settings.ModeCopy}); err != nil {
		t.Fatal(err)
	}
	m := newModelNames(db, saved, nil)
	if got := m.hidden("m-turn-3"); got != nil {
		t.Fatalf("off by default, yet %v", got)
	}
	on := true
	if _, _, err := settings.ChangePolicy(db, settings.Policy{Context: settings.Context{HideModels: &on}}, settings.Any); err != nil {
		t.Fatal(err)
	}
	n := m.hidden("m-turn-3")
	if n == nil {
		t.Fatal("on, yet nothing is hidden")
	}
	text := "m-saved-7, m-turn-3 and claude-opus-5-5 wrote CLAUDE.md"
	if got := n.Text(text); got != conceal.Marker+", "+conceal.Marker+" and "+conceal.Marker+" wrote CLAUDE.md" {
		t.Errorf("Text = %q", got)
	}
	if m.hidden("m-turn-3") != n {
		t.Error("the same names were compiled again")
	}
}

// An agent edited to another model still hides the one its earlier turns
// ran on: the record names it (CodeRabbit on #449, 2026-12-13: an old
// turn's reply named m-old-7 once the agent ran m-new-8).
func TestModelNamesKeepTheRecordsModels(t *testing.T) {
	db, err := settings.OpenDB(filepath.Join(t.TempDir(), settings.DBFile), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	saved, err := agents.Open(db, event.Owner{Kind: event.OwnerPerson, ID: "o_1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := agents.Fields{Name: "Reviewer", Harness: "codex", Access: agents.API, Model: "m-old-7", Mode: settings.ModeCopy}
	ag, err := saved.Create(f)
	if err != nil {
		t.Fatal(err)
	}
	f.Model = "m-new-8"
	if _, err := saved.Update(ag.ID, f); err != nil {
		t.Fatal(err)
	}
	m := newModelNames(db, saved, func() ([]string, error) { return []string{"m-old-7"}, nil })
	if got := m.names().Text("ran m-old-7, now m-new-8"); got != "ran "+conceal.Marker+", now "+conceal.Marker {
		t.Errorf("Text = %q", got)
	}
}

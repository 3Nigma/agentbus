package store

import (
	"slices"
	"testing"
	"time"

	"github.com/staysup/agentbus/event"
)

// Models names each model the record saw once: the model a turn started
// with and each a call asked for, and those written since the last read.
func TestModelsReadsTheRecordsModels(t *testing.T) {
	s := newStore(t)
	at := time.Now().UTC()
	add := func(e event.Event) {
		t.Helper()
		e.Time = at
		if _, _, err := s.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	add(event.Event{ID: "ts-1", Kind: event.TurnStarted, Session: "s1", Turn: "t_1", Model: "m-old-7"})
	add(event.Event{ID: "rq-1", Kind: event.ModelRequested, Session: "s1", Turn: "t_1", Exchange: "x-1", Model: "m-old-7-20260101"})
	add(event.Event{ID: "ts-2", Kind: event.TurnStarted, Session: "s1", Turn: "t_2"})
	got, err := s.Models()
	if err != nil || !slices.Equal(got, []string{"m-old-7", "m-old-7-20260101"}) {
		t.Fatalf("Models = %v, %v", got, err)
	}
	add(event.Event{ID: "ts-3", Kind: event.TurnStarted, Session: "s2", Turn: "t_3", Model: "m-new-8"})
	add(event.Event{ID: "ts-4", Kind: event.TurnStarted, Session: "s2", Turn: "t_4", Model: "m-old-7"})
	got, err = s.Models()
	if err != nil || !slices.Equal(got, []string{"m-old-7", "m-old-7-20260101", "m-new-8"}) {
		t.Fatalf("Models after more = %v, %v", got, err)
	}
}

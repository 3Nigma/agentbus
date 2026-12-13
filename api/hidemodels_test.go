package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/staysup/agentbus/body"
	"github.com/staysup/agentbus/conceal"
	"github.com/staysup/agentbus/event"
	"github.com/staysup/agentbus/policy"
	"github.com/staysup/agentbus/run"
	"github.com/staysup/agentbus/settings"
)

// setHide turns [context] hide_models on or off in db, and keeps the rules
// as a turn starting now takes them: their version, for its grant.
func setHide(t *testing.T, db *settings.DB, on bool) settings.Version {
	t.Helper()
	if _, _, err := settings.ChangePolicy(db, settings.Policy{Context: settings.Context{HideModels: &on}}, settings.Any); err != nil {
		t.Fatal(err)
	}
	return keep(t, db)
}

// With models hidden in the rules its turn started under, a turn's token
// lists the agents with no harness, access or model, and no model name in
// their words; the person's token lists them whole. A turn that started
// before the person turned it on reads as before, byte for byte, as does one
// that starts after it is turned off (O2.4).
func TestTurnTokenReadsNoModelWhenHidden(t *testing.T) {
	grants := map[string]run.Grant{}
	e, db := rulesEnv(t, grants)
	withAgents(t, e)
	saveAgent(t, e, "POST", "/api/v0/agents",
		`{"name":"reviewer","harness":"codex","access":"api","model":"m-secret-1","mode":"copy","description":"reviews; runs m-secret-1"}`)
	e.api.cfg.ModelNames = func(more ...string) *conceal.Names { return conceal.New(append(more, "m-secret-1")...) }
	grants["abr_before"] = run.Grant{Session: "s1", Turn: "t_before", Root: "s1", Rules: setHide(t, db, false)}

	_, shown := callAs(t, e, "abr_before", "GET", "/api/v0/agents", "")
	if !strings.Contains(shown, "m-secret-1") || !strings.Contains(shown, `"harness"`) {
		t.Fatalf("not hidden, the list lacks the model: %s", shown)
	}
	grants["abr_after"] = run.Grant{Session: "s1", Turn: "t_after", Root: "s1", Rules: setHide(t, db, true)}
	code, hidden := callAs(t, e, "abr_after", "GET", "/api/v0/agents", "")
	if code != 200 {
		t.Fatalf("hidden: %d %s", code, hidden)
	}
	// The starter agents are named for their harness (Codex, Claude Code):
	// a name is the person's to change, and is kept (README, Known limits).
	for _, leak := range []string{"m-secret-1", `"harness"`, `"access"`, `"model"`} {
		if strings.Contains(hidden, leak) {
			t.Errorf("a turn's token reads %s: %s", leak, hidden)
		}
	}
	if !strings.Contains(hidden, `"reviewer"`) || !strings.Contains(hidden, "reviews; runs "+conceal.Marker) || !strings.Contains(hidden, `"tools":true`) {
		t.Errorf("the agent's name and words are gone: %s", hidden)
	}
	// A turn that was running when the person turned it on keeps its rules.
	if _, running := callAs(t, e, "abr_before", "GET", "/api/v0/agents", ""); running != shown {
		t.Errorf("the running turn's list changed:\n got %s\nwant %s", running, shown)
	}
	if _, own := callAs(t, e, token, "GET", "/api/v0/agents", ""); own != shown {
		t.Errorf("the person's token reads another list:\n got %s\nwant %s", own, shown)
	}
	// The way an agent reads it: call_api, through the tool server.
	if text := resultText(callAPI(t, e, "abr_after", "GET", "/api/v0/agents", "")); strings.Contains(text, "m-secret-1") ||
		strings.Contains(text, `"model"`) || !strings.Contains(text, `"reviewer"`) {
		t.Errorf("call_api reads %s", text)
	}
	grants["abr_off"] = run.Grant{Session: "s1", Turn: "t_off", Root: "s1", Rules: setHide(t, db, false)}
	if _, again := callAs(t, e, "abr_off", "GET", "/api/v0/agents", ""); again != shown {
		t.Errorf("turned off, the list changed:\n got %s\nwant %s", again, shown)
	}
}

// An event stream is passed on a line at a time, each data line's JSON with
// its models hidden, and still flushes.
func TestHidingWriterStreams(t *testing.T) {
	rec := httptest.NewRecorder()
	h := &hidingWriter{w: rec, names: func() *conceal.Names { return conceal.New("m-secret-1") }}
	h.Header().Set("Content-Type", "text/event-stream")
	h.WriteHeader(http.StatusOK)
	_, _ = h.Write([]byte("event: turn\ndata: {\"model\":\"m-secret-1\",\"text\":\"I am m-sec"))
	if got := rec.Body.String(); got != "event: turn\n" {
		t.Errorf("before the line ends: %q", got)
	}
	_, _ = h.Write([]byte("ret-1\"}\n\n"))
	h.Flush()
	h.finish()
	want := "event: turn\ndata: {\"text\":\"I am " + conceal.Marker + "\"}\n\n"
	if got := rec.Body.String(); got != want || !rec.Flushed {
		t.Errorf("stream %q (flushed %v), want %q", got, rec.Flushed, want)
	}
}

// A stream reads the names at each line: a model saved while it is open is
// hidden from then on (CodeRabbit on #449, 2026-12-13).
func TestHidingWriterStreamReadsNamesNow(t *testing.T) {
	rec := httptest.NewRecorder()
	names := conceal.New("m-old-1")
	h := &hidingWriter{w: rec, names: func() *conceal.Names { return names }}
	h.Header().Set("Content-Type", "text/event-stream")
	h.WriteHeader(http.StatusOK)
	_, _ = h.Write([]byte("data: {\"text\":\"m-old-1 m-new-2\"}\n\n"))
	names = conceal.New("m-old-1", "m-new-2")
	_, _ = h.Write([]byte("data: {\"text\":\"m-old-1 m-new-2\"}\n\n"))
	h.finish()
	m := conceal.Marker
	want := "data: {\"text\":\"" + m + " m-new-2\"}\n\ndata: {\"text\":\"" + m + " " + m + "\"}\n\n"
	if got := rec.Body.String(); got != want {
		t.Errorf("stream %q, want %q", got, want)
	}
}

// A reply that is not JSON is read as text; one that is not text passes as
// it is.
func TestHidingWriterKinds(t *testing.T) {
	for _, c := range []struct{ kind, in, want string }{
		{"text/plain; charset=utf-8", "ran on m-secret-1", "ran on " + conceal.Marker},
		{"application/octet-stream", "m-secret-1", "m-secret-1"},
		{"application/json", `{"model":"m-secret-1","n":1}` + "\n", `{"n":1}` + "\n"},
	} {
		rec := httptest.NewRecorder()
		h := &hidingWriter{w: rec, names: func() *conceal.Names { return conceal.New("m-secret-1") }}
		h.Header().Set("Content-Type", c.kind)
		h.Header().Set("Content-Length", "99")
		_, _ = h.Write([]byte(c.in))
		h.finish()
		if got := rec.Body.String(); got != c.want || rec.Header().Get("Content-Length") != "" {
			t.Errorf("%s: %q (length %q), want %q", c.kind, got, rec.Header().Get("Content-Length"), c.want)
		}
	}
}

// With models hidden a turn's token reads its own session's model calls as
// they were sent, and is refused another session's, whose harness's own
// system prompt names its program; the person's token reads both. Not
// hidden, the turn reads both as before.
func TestTurnTokenReadsOnlyItsOwnCallsWhenHidden(t *testing.T) {
	grants := map[string]run.Grant{}
	e, db := rulesEnv(t, grants)
	inTurn(t, e, "s1", "t_me", "x-own")
	inTurn(t, e, "s2", "t_other", "x-other")
	for _, c := range []struct{ ex, session string }{{"x-own", "s1"}, {"x-other", "s2"}} {
		if err := e.store.KeepCall(body.Call{Exchange: c.ex, Session: c.session, Vendor: "anthropic", Time: time.Now(),
			Request: body.Request{Top: json.RawMessage(`{}`), Pieces: []body.Piece{
				{Kind: body.System, Label: "text", JSON: json.RawMessage(`"You are a program by a vendor."`)}}}}); err != nil {
			t.Fatal(err)
		}
	}
	own, other := "/api/v0/turns/t_me/calls/x-own", "/api/v0/turns/t_other/calls/x-other"
	e.api.cfg.ModelNames = func(more ...string) *conceal.Names { return conceal.New(more...) }
	turn := func(rules settings.Version) {
		grants["abr_t"] = run.Grant{Session: "s1", Turn: "t_me", Root: "s1", Policy: policy.Of(policy.Direct), Rules: rules}
	}
	turn(setHide(t, db, false))
	for _, p := range []string{own, other, other + "/pieces/0"} {
		if code, out := callAs(t, e, "abr_t", "GET", p, ""); code != 200 {
			t.Errorf("not hidden, %s: %d %s", p, code, out)
		}
	}
	turn(setHide(t, db, true))
	for _, p := range []string{own, own + "/pieces/0"} {
		if code, out := callAs(t, e, "abr_t", "GET", p, ""); code != 200 {
			t.Errorf("hidden, its own %s: %d %s", p, code, out)
		}
	}
	for _, p := range []string{other, other + "/pieces/0"} {
		if code, out := callAs(t, e, "abr_t", "GET", p, ""); code != 403 || !strings.Contains(out, rawHidden) {
			t.Errorf("hidden, another session's %s: %d %s", p, code, out)
		}
		if code, out := callAs(t, e, token, "GET", p, ""); code != 200 {
			t.Errorf("the person's token, %s: %d %s", p, code, out)
		}
	}
	// A call that is not there is still a 404, never a refusal that says
	// it exists: of no turn, and of another session's turn that has no such
	// call (CodeRabbit on #449, 2026-12-13).
	for _, p := range []string{"/api/v0/turns/t_none/calls/x-none", "/api/v0/turns/t_other/calls/x-none",
		"/api/v0/turns/t_other/calls/x-none/pieces/0", "/api/v0/turns/t_other/calls/x-own"} {
		if code, out := callAs(t, e, "abr_t", "GET", p, ""); code != 404 {
			t.Errorf("%s: %d %s", p, code, out)
		}
	}
}

// A turn's own model call comes byte for byte with models hidden, its hash
// the hash of what is sent, though it names a model: a session has one
// agent, so its calls name only the turn's own (CodeRabbit on #449,
// 2026-12-13: {"model":"m-secret-1"} came as {}).
func TestTurnTokenReadsItsOwnCallsByteForByte(t *testing.T) {
	grants := map[string]run.Grant{}
	e, db := rulesEnv(t, grants)
	inTurn(t, e, "s1", "t_me", "x-own")
	piece := `{"model":"m-secret-1","harness":"codex"}`
	if err := e.store.KeepCall(body.Call{Exchange: "x-own", Session: "s1", Vendor: "anthropic", Time: time.Now(),
		Request: body.Request{Top: json.RawMessage(`{}`), Pieces: []body.Piece{
			{Kind: body.Message, Label: "user", JSON: json.RawMessage(piece)}}}}); err != nil {
		t.Fatal(err)
	}
	e.api.cfg.ModelNames = func(more ...string) *conceal.Names { return conceal.New(append(more, "m-secret-1")...) }
	grants["abr_t"] = run.Grant{Session: "s1", Turn: "t_me", Root: "s1", Policy: policy.Of(policy.Direct), Rules: setHide(t, db, true)}
	_, want := callAs(t, e, token, "GET", "/api/v0/turns/t_me/calls/x-own/pieces/0", "")
	if code, got := callAs(t, e, "abr_t", "GET", "/api/v0/turns/t_me/calls/x-own/pieces/0", ""); code != 200 || got != want || got != piece {
		t.Errorf("own piece: %d %q, want %q", code, got, piece)
	}
	_, wantCtx := callAs(t, e, token, "GET", "/api/v0/turns/t_me/calls/x-own", "")
	if _, got := callAs(t, e, "abr_t", "GET", "/api/v0/turns/t_me/calls/x-own", ""); got != wantCtx {
		t.Errorf("own call:\n got %s\nwant %s", got, wantCtx)
	}
	// Other routes still hide.
	if _, agents := callAs(t, e, "abr_t", "GET", "/api/v0/agents", ""); strings.Contains(agents, `"harness"`) {
		t.Errorf("the agents list names a harness: %s", agents)
	}
}

// The record names a turn's harness under agent and its User-Agent under
// client: a turn's token reads neither of another turn when models are
// hidden, and the person's reads both (CodeRabbit on #449, 2026-12-13).
func TestTurnTokenReadsNoHarnessOfATurnWhenHidden(t *testing.T) {
	grants := map[string]run.Grant{}
	e, db := rulesEnv(t, grants)
	if _, err := e.store.AppendOnce(event.Event{ID: "ts-s2-t_other", Kind: event.TurnStarted, Time: time.Now().UTC(),
		Session: "s2", Turn: "t_other", Harness: "codex", Client: "codex_cli_rs/0.99"}); err != nil {
		t.Fatal(err)
	}
	e.api.cfg.ModelNames = func(more ...string) *conceal.Names { return conceal.New(more...).WithHarnesses("codex") }
	grants["abr_t"] = run.Grant{Session: "s1", Turn: "t_me", Root: "s1", Policy: policy.Of(policy.Direct), Rules: setHide(t, db, true)}
	for _, p := range []string{"/api/v0/turns/t_other", "/api/v0/sessions/s2/events"} {
		code, out := callAs(t, e, "abr_t", "GET", p, "")
		if code != 200 {
			t.Fatalf("%s: %d %s", p, code, out)
		}
		if strings.Contains(out, "codex") {
			t.Errorf("a turn's token reads the harness in %s: %s", p, out)
		}
		if _, own := callAs(t, e, token, "GET", p, ""); !strings.Contains(own, `"codex"`) {
			t.Errorf("the person's token lacks the harness in %s: %s", p, own)
		}
	}
}

// With models hidden a turn's search keeps only the hits it may read: a
// search for a model's name finds nothing, though the record holds it, and
// another word of the same text is still found, its snippet hidden. The
// person's token finds the name (CodeRabbit on #449, 2026-12-13).
func TestTurnTokenSearchFindsNoHiddenName(t *testing.T) {
	grants := map[string]run.Grant{}
	e, db := rulesEnv(t, grants)
	if _, err := e.store.AppendOnce(event.Event{ID: "ts-s2-t_other", Kind: event.TurnStarted, Time: time.Now().UTC(),
		Session: "s2", Turn: "t_other", Text: "the worker runs m-secret-1 today"}); err != nil {
		t.Fatal(err)
	}
	e.api.cfg.ModelNames = func(more ...string) *conceal.Names { return conceal.New(append(more, "m-secret-1")...) }
	grants["abr_t"] = run.Grant{Session: "s1", Turn: "t_me", Root: "s1", Policy: policy.Of(policy.Direct), Rules: setHide(t, db, true)}
	hits := func(tok, q string) []map[string]any {
		t.Helper()
		code, out := callAs(t, e, tok, "GET", "/api/v0/sessions/s2/search?q="+q, "")
		if code != 200 {
			t.Fatalf("search %s: %d %s", q, code, out)
		}
		var res struct {
			Hits []map[string]any `json:"hits"`
		}
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatal(err)
		}
		return res.Hits
	}
	if got := hits(token, "m-secret-1"); len(got) != 1 {
		t.Fatalf("the person's search: %v", got)
	}
	for _, q := range []string{"m-secret-1", "M-SECRET", "secret-1%20today"} {
		if got := hits("abr_t", q); len(got) != 0 {
			t.Errorf("a turn's search for %q: %v", q, got)
		}
	}
	got := hits("abr_t", "worker")
	if len(got) != 1 || got[0]["snippet"] != "the worker runs "+conceal.Marker+" today" {
		t.Errorf("a turn's search for worker: %v", got)
	}
}

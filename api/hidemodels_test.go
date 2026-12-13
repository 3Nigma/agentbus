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
	"github.com/staysup/agentbus/policy"
	"github.com/staysup/agentbus/run"
)

// With models hidden a turn's token lists the agents with no harness,
// access or model, and no model name in their words; the person's token
// lists them whole. With them not hidden, a turn's token lists them as
// before, byte for byte.
func TestTurnTokenReadsNoModelWhenHidden(t *testing.T) {
	grants := map[string]run.Grant{"abr_t": {Session: "s1", Turn: "t_1", Root: "s1"}}
	e, _ := rulesEnv(t, grants)
	withAgents(t, e)
	saveAgent(t, e, "POST", "/api/v0/agents",
		`{"name":"reviewer","harness":"codex","access":"api","model":"m-secret-1","mode":"copy","description":"reviews; runs m-secret-1"}`)
	hide := false
	e.api.cfg.HideModels = func(more ...string) *conceal.Names {
		if !hide {
			return nil
		}
		return conceal.New(append(more, "m-secret-1")...)
	}

	_, shown := callAs(t, e, "abr_t", "GET", "/api/v0/agents", "")
	if !strings.Contains(shown, "m-secret-1") || !strings.Contains(shown, `"harness"`) {
		t.Fatalf("not hidden, the list lacks the model: %s", shown)
	}
	hide = true
	code, hidden := callAs(t, e, "abr_t", "GET", "/api/v0/agents", "")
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
	if _, own := callAs(t, e, token, "GET", "/api/v0/agents", ""); own != shown {
		t.Errorf("the person's token reads another list:\n got %s\nwant %s", own, shown)
	}
	// The way an agent reads it: call_api, through the tool server.
	if text := resultText(callAPI(t, e, "abr_t", "GET", "/api/v0/agents", "")); strings.Contains(text, "m-secret-1") ||
		strings.Contains(text, `"model"`) || !strings.Contains(text, `"reviewer"`) {
		t.Errorf("call_api reads %s", text)
	}
	hide = false
	if _, again := callAs(t, e, "abr_t", "GET", "/api/v0/agents", ""); again != shown {
		t.Errorf("turned off, the list changed:\n got %s\nwant %s", again, shown)
	}
}

// An event stream is passed on a line at a time, each data line's JSON with
// its models hidden, and still flushes.
func TestHidingWriterStreams(t *testing.T) {
	rec := httptest.NewRecorder()
	h := &hidingWriter{w: rec, names: conceal.New("m-secret-1")}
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

// A reply that is not JSON is read as text; one that is not text passes as
// it is.
func TestHidingWriterKinds(t *testing.T) {
	for _, c := range []struct{ kind, in, want string }{
		{"text/plain; charset=utf-8", "ran on m-secret-1", "ran on " + conceal.Marker},
		{"application/octet-stream", "m-secret-1", "m-secret-1"},
		{"application/json", `{"model":"m-secret-1","n":1}` + "\n", `{"n":1}` + "\n"},
	} {
		rec := httptest.NewRecorder()
		h := &hidingWriter{w: rec, names: conceal.New("m-secret-1")}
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
	grants := map[string]run.Grant{"abr_t": {Session: "s1", Turn: "t_me", Root: "s1", Policy: policy.Of(policy.Direct)}}
	e, _ := rulesEnv(t, grants)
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
	hide := false
	e.api.cfg.HideModels = func(more ...string) *conceal.Names {
		if !hide {
			return nil
		}
		return conceal.New(more...)
	}
	for _, p := range []string{own, other, other + "/pieces/0"} {
		if code, out := callAs(t, e, "abr_t", "GET", p, ""); code != 200 {
			t.Errorf("not hidden, %s: %d %s", p, code, out)
		}
	}
	hide = true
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
	// it exists.
	if code, _ := callAs(t, e, "abr_t", "GET", "/api/v0/turns/t_none/calls/x-none", ""); code != 404 {
		t.Errorf("no such turn: %d", code)
	}
}

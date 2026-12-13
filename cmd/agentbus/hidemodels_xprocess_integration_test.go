//go:build integration

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secretReply is a vendor's streamed reply from model m-secret-1 that names
// itself.
var secretReply = strings.NewReplacer("claude-x", "m-secret-1", "Noted: kiwi.", "As M-Secret-1, an Anthropic model, the work is done.").Replace(streamedReply)

// askHidden runs, across processes (control and a separate runner), a turn
// that asks another agent to work on model m-secret-1, whose vendor's reply
// names the model, with [context] hide_models on or off. It returns the
// prompt of the turn that delivers the result to the asking session, what
// the asking turn's own POST /api/v0/turns answered, and the asked turn.
func askHidden(t *testing.T, hide bool) (prompt, asking, work string) {
	t.Helper()
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, secretReply)
	}))
	t.Cleanup(vendor.Close)
	folder := t.TempDir()
	asked := filepath.Join(t.TempDir(), "asked")
	x := startServerUpstream(t, vendor.URL, "claude")
	if hide {
		req, _ := http.NewRequest("PATCH", x.base+"/api/v0/settings/permissions", strings.NewReader(`{"context":{"hide_models":true}}`))
		req.Header.Set("Authorization", "Bearer "+x.tok)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("If-Match", "*")
		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("turn hide_models on: %v %v", err, resp)
		}
		resp.Body.Close()
	}
	// Only the asked turn calls the model; the asking turn makes no call.
	bodies, _ := json.Marshal(map[string][]string{"do the work": {strings.ReplaceAll(xFresh(), "claude-x", "m-secret-1")}})
	x.setAgentEnv(
		"ABTEST_FAKE_BODIES="+string(bodies),
		`ABTEST_FAKE_ASK={"agent":"claude","model":"m-secret-1","prompt":"do the work"}`,
		"ABTEST_FAKE_ASK_BARE=1",
		"ABTEST_FAKE_ASKED="+asked,
	)
	asker := startAsker(t, x, folder)
	waitFor(t, "the ask", func() bool { _, err := os.Stat(asked); return err == nil })
	b, _ := os.ReadFile(asked)
	_, work = askedSession(t, asked)
	var result string
	waitFor(t, "the asked turn's result in the asking session", func() bool {
		if h := x.heard(asker, work); len(h) == 1 {
			result = h[0].ID
			return true
		}
		return false
	})
	return x.turnPrompt(result), string(b), work
}

// Not hidden, the delivered result names the asked agent's model and quotes
// its reply as it was: the test's model and reply reach the result.
func TestXProcShownModelReachesTheAsker(t *testing.T) {
	prompt, _, _ := askHidden(t, false)
	if !strings.Contains(prompt, "model m-secret-1") || !strings.Contains(prompt, "As M-Secret-1, an Anthropic model, the work is done.") {
		t.Fatalf("the delivered result:\n%s", prompt)
	}
}

// Hidden, the result names the agent and quotes its reply, and the model
// is nowhere in it, nor in what the asking turn's token read.
func TestXProcHiddenModelNeverReachesTheAsker(t *testing.T) {
	prompt, asking, _ := askHidden(t, true)
	if !strings.Contains(prompt, "[AgentBus] This message is from AgentBus") || !strings.Contains(prompt, "As [model hidden], an [vendor hidden] model, the work is done.") {
		t.Fatalf("the delivered result:\n%s", prompt)
	}
	for what, s := range map[string]string{"the delivered result": prompt, "the asking turn's POST /api/v0/turns": asking} {
		if strings.Contains(strings.ToLower(s), "m-secret-1") {
			t.Errorf("%s names the model:\n%s", what, s)
		}
	}
}

// Hidden, a turn shown the earlier turns as text, on a runner in its own
// process, hides a saved agent's model the session never ran: control sends
// the runner its models with the turn's start (jobs.AttemptStarted
// .HiddenModels), as the runner holds no saved agent (CodeRabbit on #449,
// 2026-12-13: "the other agent runs m-saved-5" reached the next agent).
func TestXProcHiddenTranscriptHidesASavedAgentsModel(t *testing.T) {
	reply := strings.NewReplacer("Noted: kiwi.", "The other agent runs m-saved-5.").Replace(streamedReply)
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, reply)
	}))
	t.Cleanup(vendor.Close)
	folder := t.TempDir()
	report := filepath.Join(t.TempDir(), "report")
	x := startServerUpstream(t, vendor.URL, "claude")
	req, _ := http.NewRequest("PATCH", x.base+"/api/v0/settings/permissions", strings.NewReader(`{"context":{"hide_models":true}}`))
	req.Header.Set("Authorization", "Bearer "+x.tok)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("If-Match", "*")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("turn hide_models on: %v %v", err, resp)
	}
	resp.Body.Close()
	// A saved agent on m-saved-5 that never runs in the session.
	if code, b := x.post("/api/v0/agents", map[string]any{"name": "Other", "harness": "claude", "access": "subscription",
		"model": "m-saved-5", "mode": "direct"}); code != http.StatusCreated {
		t.Fatalf("create the other agent: %d %s", code, b)
	}
	code, b := x.post("/api/v0/agents", map[string]any{"name": "Worker", "harness": "claude", "access": "subscription", "mode": "direct"})
	if code != http.StatusCreated {
		t.Fatalf("create the worker: %d %s", code, b)
	}
	var worker struct {
		ID string `json:"id"`
	}
	json.Unmarshal(b, &worker)
	bodies, _ := json.Marshal(map[string][]string{"first": {xFresh()}})
	x.setAgentEnv("ABTEST_FAKE_BODIES="+string(bodies), "ABTEST_FAKE_OUT="+report)
	x.addRunner("far", folder)
	fs := x.folders()
	run := func(body map[string]any) string {
		t.Helper()
		code, st := x.startTurnX(body)
		if code/100 != 2 || st.Turn == "" {
			t.Fatalf("turn %v: %d %+v", body["prompt"], code, st)
		}
		x.waitTurnEnd(st.Turn, "completed")
		return st.Session
	}
	session := run(map[string]any{"agent": worker.ID, "prompt": "first", "folder_ref": fs[0].Ref, "machine": fs[0].Machine, "isolate": false})
	// Another harness: the next turn starts fresh, the earlier turn as text.
	if code, b := x.do("PUT", "/api/v0/agents/"+worker.ID, map[string]any{"name": "Worker", "harness": "codex", "access": "subscription", "mode": "direct"}); code != http.StatusOK {
		t.Fatalf("edit the worker: %d %s", code, b)
	}
	os.Remove(report)
	run(map[string]any{"session": session, "prompt": "second"})
	r := readReport(t, report)
	last := r.Args[len(r.Args)-1]
	if !strings.Contains(last, "this conversation started before you joined it") || !strings.Contains(last, "The other agent runs [model hidden].") {
		t.Errorf("the second turn's prompt:\n%s", last)
	}
	if strings.Contains(last, "m-saved-5") {
		t.Errorf("the second turn's prompt names the saved agent's model:\n%s", last)
	}
}

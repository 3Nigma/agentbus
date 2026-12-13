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

package api

// [context] hide_models: what a turn's token reads names no model, harness,
// vendor or access of any agent (conceal). The person's own tokens, the
// cockpit's among them, read everything. Every way an agent reaches the API
// (call_api, the apps' steps, the tool server) is a request with its turn's
// token, so the one writer here covers them all: a JSON reply is read through
// conceal.JSON whole, an event stream line by line, other text through
// conceal.Text. Other bytes, such as a file's, pass as they are.

import (
	"bytes"
	"errors"
	"net/http"
	"strings"

	"github.com/staysup/agentbus/conceal"
	"github.com/staysup/agentbus/queue"
	"github.com/staysup/agentbus/run"
)

// rawHidden is the refusal of a turn's token that asks for another session's
// model call while models are hidden. Fixed wording.
const rawHidden = "the person's settings hide models: this route shows another agent's requests as they were sent, " +
	"so a turn reads it only for its own session"

// rawHiddenDoc says, in a rawBodies route's doc, what a turn's token reads
// there with models hidden.
const rawHiddenDoc = "With [context] hide_models on, a turn's token reads only the calls of its own session, and those as stored, " +
	"byte for byte, models and all: they name only its own agent. Another session's call is refused with 403; " +
	"a call the turn does not have is 404, as for any token."

// rawRefused is that refusal in a route's replies.
var rawRefused = fail(403, "With [context] hide_models on, a turn token asked for a call of a session other than its own.")

// anotherSessionsCalls says turn id, of g's request r on a rawBodies route,
// is not in g's own session while the policy hides models: r is refused. A
// turn that cannot be found, or that has no such call, is not refused here;
// the handler says 404, so a refusal never says a call exists that does not
// (CodeRabbit on #449, 2026-12-13).
func (a *API) anotherSessionsCalls(r *http.Request, id string, g run.Grant) (bool, error) {
	if !a.hidesModels(g) {
		return false, nil
	}
	session, err := a.sessionOfTurn(id, r.URL.Query().Get("session"))
	if errors.Is(err, queue.ErrNotFound) || (err == nil && session == "") {
		return false, nil
	}
	if err != nil || session == g.Session {
		return false, err
	}
	return a.cfg.Store.InTurn(r.PathValue("call"), session, id)
}

// rawOwnCalls lets a turn's own model calls, which a rawBodies route serves
// byte for byte, pass w's hiding writer as they are: a session has one agent,
// so they name only the turn's own, and the piece's X-Piece-Hash stays the
// hash of the bytes sent (CodeRabbit on #449, 2026-12-13). Call it once
// anotherSessionsCalls has let the request through.
func rawOwnCalls(w http.ResponseWriter) {
	if h, ok := w.(*hidingWriter); ok {
		h.pass = true
	}
}

// hidesModels says the rules g's turn started under hide models: those its
// calls to the API are all decided by (rulesOf, O2.4), so turning the
// setting on or off reaches the next turn, never a running one. Rules that
// cannot be used hide: the door refuses the request anyway.
func (a *API) hidesModels(g run.Grant) bool {
	if a.cfg.ModelNames == nil {
		return false
	}
	p, err := a.rulesOf(g)
	return err != nil || p.HideModels()
}

// hidingModels is a writer that hides models in what it is given for w, when
// g's rules hide them; else nil. The caller calls finish once the route has
// answered.
func (a *API) hidingModels(w http.ResponseWriter, g run.Grant) *hidingWriter {
	if !a.hidesModels(g) {
		return nil
	}
	return &hidingWriter{w: w, names: func() *conceal.Names { return a.cfg.ModelNames() }}
}

// hidingWriter holds a reply until it is whole, then writes it with its
// models hidden; an event stream it passes on a line at a time, so it still
// streams.
type hidingWriter struct {
	w http.ResponseWriter
	// names are the names to hide, read at each event of a stream and once
	// for a whole reply: a stream open when an agent is saved with a new
	// model hides it from then on (CodeRabbit on #449, 2026-12-13).
	names func() *conceal.Names
	code  int
	kind  string // the reply's Content-Type, without parameters
	body  bytes.Buffer
	line  []byte // an event stream's line not yet ended
	// pass sends the reply on as it is (rawOwnCalls). Set before anything
	// is written.
	pass bool
}

func (h *hidingWriter) Header() http.Header { return h.w.Header() }

// Unwrap lets http.ResponseController reach the connection's own writer.
func (h *hidingWriter) Unwrap() http.ResponseWriter { return h.w }

func (h *hidingWriter) WriteHeader(code int) {
	if h.pass {
		h.w.WriteHeader(code)
		return
	}
	if h.code != 0 {
		return
	}
	h.code = code
	kind, _, _ := strings.Cut(h.w.Header().Get("Content-Type"), ";")
	h.kind = strings.ToLower(strings.TrimSpace(kind))
	if h.streams() {
		h.w.Header().Del("Content-Length")
		h.w.WriteHeader(code)
	}
}

func (h *hidingWriter) Write(b []byte) (int, error) {
	if h.pass {
		return h.w.Write(b)
	}
	if h.code == 0 {
		h.WriteHeader(http.StatusOK)
	}
	if !h.streams() {
		return h.body.Write(b)
	}
	h.line = append(h.line, b...)
	for {
		i := bytes.IndexByte(h.line, '\n')
		if i < 0 {
			break
		}
		if _, err := h.w.Write(h.eventLine(h.line[:i+1])); err != nil {
			return len(b), err
		}
		h.line = h.line[i+1:]
	}
	return len(b), nil
}

// Flush passes an event stream's lines on as they are written.
func (h *hidingWriter) Flush() {
	if f, ok := h.w.(http.Flusher); ok && (h.pass || h.streams()) {
		f.Flush()
	}
}

func (h *hidingWriter) streams() bool { return h.kind == "text/event-stream" }

// eventLine is one line of an event stream with its models hidden: a data
// line's JSON as JSON, any other line as text.
func (h *hidingWriter) eventLine(l []byte) []byte {
	names := h.names()
	if rest, ok := bytes.CutPrefix(l, []byte("data:")); ok {
		end := bytes.TrimRight(rest, "\r\n")
		lead := len(end) - len(bytes.TrimLeft(end, " "))
		out := append([]byte("data:"), end[:lead]...)
		out = append(out, bytes.TrimRight(names.JSON(end[lead:]), "\n")...)
		return append(out, rest[len(end):]...)
	}
	return []byte(names.Text(string(l)))
}

// finish writes the held reply, with its models hidden.
func (h *hidingWriter) finish() {
	if h.pass {
		return
	}
	if h.code == 0 {
		// The route wrote nothing: a 200 with no body, as net/http says.
		h.WriteHeader(http.StatusOK)
	}
	if h.streams() {
		if len(h.line) > 0 {
			_, _ = h.w.Write(h.eventLine(h.line))
		}
		return
	}
	body := h.body.Bytes()
	switch {
	case len(body) == 0:
	case h.kind == "application/json" || strings.HasSuffix(h.kind, "+json") || h.kind == "application/x-ndjson":
		body = h.names().JSON(body)
	case strings.HasPrefix(h.kind, "text/"):
		body = []byte(h.names().Text(string(body)))
	}
	h.w.Header().Del("Content-Length")
	h.w.WriteHeader(h.code)
	_, _ = h.w.Write(body)
}

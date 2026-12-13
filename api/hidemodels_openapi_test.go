package api

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/staysup/agentbus/conceal"
)

// What a turn's token reads with models hidden leaves out the fields of
// conceal.Fields, and agent where it names a harness: the description says
// so, by requiring none of them, so a client that checks a reply against its
// schema takes the hidden reply too (CodeRabbit on #449, 2026-12-13).
func TestOpenAPIRequiresNoFieldHidingLeavesOut(t *testing.T) {
	doc := loadSpec(t)
	bodies := map[string]bool{}
	for _, item := range doc.Paths.Map() {
		for _, op := range item.Operations() {
			if op.RequestBody != nil {
				if c := op.RequestBody.Value.Content.Get("application/json"); c != nil && c.Schema != nil {
					bodies[strings.TrimPrefix(c.Schema.Ref, "#/components/schemas/")] = true
				}
			}
		}
	}
	var bad []string
	for name, s := range doc.Components.Schemas {
		if bodies[name] {
			continue
		}
		for _, f := range s.Value.Required {
			if slices.Contains(conceal.Fields, f) || f == "agent" {
				bad = append(bad, name+"."+f)
			}
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Errorf("required, though hiding models leaves them out: %v", bad)
	}
}

// A request body still requires what it requires: hiding is of replies.
func TestOpenAPIRequestBodiesKeepTheirRequiredFields(t *testing.T) {
	doc := loadSpec(t)
	if s := doc.Components.Schemas["NewAgent"]; s == nil || !slices.Contains(s.Value.Required, "harness") {
		t.Errorf("NewAgent no longer requires harness")
	}
}

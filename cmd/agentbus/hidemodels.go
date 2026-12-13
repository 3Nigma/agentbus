package main

import (
	"strings"
	"sync"

	"github.com/staysup/agentbus/agents"
	"github.com/staysup/agentbus/conceal"
	"github.com/staysup/agentbus/cost"
	"github.com/staysup/agentbus/harness"
	"github.com/staysup/agentbus/settings"
)

// modelNames is the model names an agent is kept from learning about
// another agent ([context] hide_models): every model AgentBus knows of, each
// harness's lists, each saved agent's model, the price table's, and more
// (the model of the turn at hand), with the harnesses' and vendors' words
// for another agent's own words (conceal.Names.Reply). The last set made is
// kept while the names stay the same, so a run of requests compiles them
// once. Whether to hide is the caller's: the API asks the rules a turn
// started under, a delivered result the policy now (hidden).
type modelNames struct {
	set    settings.Store
	saved  *agents.Store
	prices *cost.Table

	mu   sync.Mutex
	key  string
	last *conceal.Names
}

func newModelNames(set settings.Store, saved *agents.Store) *modelNames {
	return &modelNames{set: set, saved: saved, prices: cost.Default()}
}

// hidden is the names a result delivered now hides, or nil when the policy
// does not hide models. A delivered result is the prompt of a turn made now,
// so the policy as it is now decides, as it does every rule of a turn made
// now. A policy that cannot be read hides: what it would have said is not
// known.
func (m *modelNames) hidden(more ...string) *conceal.Names {
	if m == nil || m.set == nil {
		return nil
	}
	if p, _, err := m.set.Policy(); err == nil && !p.HideModels() {
		return nil
	}
	return m.names(more...)
}

// names is every name to hide, whatever the policy says.
func (m *modelNames) names(more ...string) *conceal.Names {
	ids := harness.KnownModels()
	if m.saved != nil {
		for _, a := range m.saved.List() {
			ids = append(ids, a.Model)
		}
	}
	ids = append(ids, m.prices.Models()...)
	ids = append(ids, more...)
	key := strings.Join(ids, "\x00")
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.last == nil || m.key != key {
		m.key, m.last = key, conceal.New(ids...).WithVendors(harness.KnownVendors()...).WithHarnesses(harness.Names()...)
	}
	return m.last
}

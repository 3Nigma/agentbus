package queue

import "github.com/staysup/agentbus/conceal"

// HideModelsWith sets how the queue reads the model names a delivered result
// is kept from naming: the policy's [context] hide_models, read when a result
// is delivered, so a change holds from the next delivery. hide gets the
// models of the turn that did the work, and returns nil when models are not
// hidden. Without it a result names its agent's model, as before. Call it
// before use.
func (q *Queue) HideModelsWith(hide func(more ...string) *conceal.Names) { q.hide = hide }

// hiddenModels is the names a delivered result of job j is kept from
// naming, or nil: j's own model, and the model its session's agent gave it
// when the turn named none (Spec.AgentModel), which the saved agent may no
// longer have (CodeRabbit on #449, 2026-12-13).
func (q *Queue) hiddenModels(j Job) *conceal.Names {
	if q.hide == nil {
		return nil
	}
	var more []string
	for _, m := range []string{j.Spec.Model, j.Spec.AgentModel} {
		if m != "" {
			more = append(more, m)
		}
	}
	return q.hide(more...)
}

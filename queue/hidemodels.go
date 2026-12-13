package queue

import "github.com/staysup/agentbus/conceal"

// HideModelsWith sets how the queue reads the model names a delivered result
// is kept from naming: the policy's [context] hide_models, read when a result
// is delivered, so a change holds from the next delivery. hide gets the
// model of the turn that did the work, and returns nil when models are not
// hidden. Without it a result names its agent's model, as before. Call it
// before use.
func (q *Queue) HideModelsWith(hide func(more ...string) *conceal.Names) { q.hide = hide }

// hiddenModels is the names a delivered result of a turn on model is kept
// from naming, or nil.
func (q *Queue) hiddenModels(model string) *conceal.Names {
	if q.hide == nil {
		return nil
	}
	return q.hide(model)
}

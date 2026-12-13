package store

import (
	"fmt"
	"slices"
	"sync"

	"github.com/staysup/agentbus/event"
)

// recordModels are the models the record saw, read up to seq (Models).
type recordModels struct {
	mu   sync.Mutex
	seq  int64
	seen []string
}

// modelsSQL reads the models of the events after one seq up to another: a
// run's turn.started names the model it was started with, and each
// model.requested the model asked for, the harness's default and a dated
// id included. events_kind (kind, seq) serves it.
const modelsSQL = `SELECT json_extract(data, '$.model') AS model FROM events
	WHERE kind IN ('` + string(event.TurnStarted) + `', '` + string(event.ModelRequested) + `') AND seq > ? AND seq <= ?
	AND model <> '' GROUP BY model ORDER BY MIN(seq)`

// Models is every model the record names a turn ran on or a call asked for,
// each once, in the order first read: [context] hide_models hides them, so an
// agent saved with another model since still hides the one its earlier turns
// ran on. The first call reads the whole record; each later one reads only
// the events committed since.
func (s *Store) Models() ([]string, error) {
	m := &s.models
	m.mu.Lock()
	defer m.mu.Unlock()
	upto := s.Last()
	if upto > m.seq {
		rows, err := s.r.Query(modelsSQL, m.seq, upto)
		if err != nil {
			return nil, fmt.Errorf("store: read models: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var model string
			if err := rows.Scan(&model); err != nil {
				return nil, fmt.Errorf("store: read models: %w", err)
			}
			if !slices.Contains(m.seen, model) {
				m.seen = append(m.seen, model)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("store: read models: %w", err)
		}
		m.seq = upto
	}
	return slices.Clone(m.seen), nil
}

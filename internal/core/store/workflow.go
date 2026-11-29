package store

import "fmt"

// Workflow is a saved convert/scripting graph.
type Workflow struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Graph   string `json:"graph"`
	Enabled bool   `json:"enabled"`
	Passive bool   `json:"passive"`
}

// CreateWorkflow inserts a workflow.
func (s *Store) CreateWorkflow(w Workflow) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO workflows (name, graph, enabled, passive) VALUES (?, ?, ?, ?)`,
		w.Name, w.Graph, b2i(w.Enabled), b2i(w.Passive),
	)
	if err != nil {
		return 0, fmt.Errorf("create workflow: %w", err)
	}
	return res.LastInsertId()
}

// ListWorkflows returns all workflows.
func (s *Store) ListWorkflows() ([]Workflow, error) {
	rows, err := s.db.Query(`SELECT id, name, graph, enabled, passive FROM workflows ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Workflow
	for rows.Next() {
		var w Workflow
		var enabled, passive int
		if err := rows.Scan(&w.ID, &w.Name, &w.Graph, &enabled, &passive); err != nil {
			return nil, err
		}
		w.Enabled = enabled != 0
		w.Passive = passive != 0
		out = append(out, w)
	}
	return out, rows.Err()
}

// UpdateWorkflow replaces a workflow's editable fields.
func (s *Store) UpdateWorkflow(w Workflow) error {
	_, err := s.db.Exec(
		`UPDATE workflows SET name = ?, graph = ?, enabled = ?, passive = ? WHERE id = ?`,
		w.Name, w.Graph, b2i(w.Enabled), b2i(w.Passive), w.ID,
	)
	if err != nil {
		return fmt.Errorf("update workflow: %w", err)
	}
	return nil
}

// DeleteWorkflow removes a workflow.
func (s *Store) DeleteWorkflow(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM workflows WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete workflow: %w", err)
	}
	return nil
}
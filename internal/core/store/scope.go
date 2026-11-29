package store

import "fmt"

// ScopeRule is an allow/deny host glob.
type ScopeRule struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"` // "allow" | "deny"
	Pattern string `json:"pattern"`
}

// ListScope returns all scope rules ordered by id.
func (s *Store) ListScope() ([]ScopeRule, error) {
	rows, err := s.db.Query(`SELECT id, kind, pattern FROM scope_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScopeRule
	for rows.Next() {
		var r ScopeRule
		if err := rows.Scan(&r.ID, &r.Kind, &r.Pattern); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateScope inserts a scope rule and returns its id.
func (s *Store) CreateScope(kind, pattern string) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO scope_rules (kind, pattern) VALUES (?, ?)`, kind, pattern,
	)
	if err != nil {
		return 0, fmt.Errorf("create scope rule: %w", err)
	}
	return res.LastInsertId()
}

// DeleteScope removes a scope rule.
func (s *Store) DeleteScope(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM scope_rules WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete scope rule: %w", err)
	}
	return nil
}
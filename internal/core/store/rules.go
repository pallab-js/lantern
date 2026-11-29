package store

import "fmt"

// Rule targets a section of an exchange for match & replace.
const (
	TargetReqLine    = "req_line"
	TargetReqHeader  = "req_header"
	TargetReqBody    = "req_body"
	TargetRespStatus = "resp_status"
	TargetRespHeader = "resp_header"
	TargetRespBody   = "resp_body"
)

// Rule is one ordered match & replace rule.
type Rule struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	Target      string `json:"target"`
	Matcher     string `json:"matcher"`
	IsRegex     bool   `json:"isRegex"`
	Replacement string `json:"replacement"`
	ScopeOnly   bool   `json:"scopeOnly"`
	Ord         int    `json:"ord"`
}

// ListRules returns all rules ordered by their ordinal.
func (s *Store) ListRules() ([]Rule, error) {
	rows, err := s.db.Query(
		`SELECT id, name, enabled, target, matcher, is_regex, replacement, scope_only, ord
     FROM match_rules ORDER BY ord, id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Rule
	for rows.Next() {
		var r Rule
		var enabled, isRegex, scopeOnly int
		if err := rows.Scan(&r.ID, &r.Name, &enabled, &r.Target, &r.Matcher, &isRegex, &r.Replacement, &scopeOnly, &r.Ord); err != nil {
			return nil, err
		}
		r.Enabled = enabled != 0
		r.IsRegex = isRegex != 0
		r.ScopeOnly = scopeOnly != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateRule inserts a rule and returns its id.
func (s *Store) CreateRule(r Rule) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO match_rules (name, enabled, target, matcher, is_regex, replacement, scope_only, ord)
     VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Name, b2i(r.Enabled), r.Target, r.Matcher, b2i(r.IsRegex), r.Replacement, b2i(r.ScopeOnly), r.Ord,
	)
	if err != nil {
		return 0, fmt.Errorf("create rule: %w", err)
	}
	return res.LastInsertId()
}

// UpdateRule replaces all editable fields of a rule.
func (s *Store) UpdateRule(r Rule) error {
	_, err := s.db.Exec(
		`UPDATE match_rules
     SET name = ?, enabled = ?, target = ?, matcher = ?, is_regex = ?,
         replacement = ?, scope_only = ?, ord = ?
     WHERE id = ?`,
		r.Name, b2i(r.Enabled), r.Target, r.Matcher, b2i(r.IsRegex), r.Replacement, b2i(r.ScopeOnly), r.Ord, r.ID,
	)
	if err != nil {
		return fmt.Errorf("update rule: %w", err)
	}
	return nil
}

// DeleteRule removes a rule.
func (s *Store) DeleteRule(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM match_rules WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete rule: %w", err)
	}
	return nil
}
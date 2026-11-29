package store

import "fmt"

// Finding is a flagged issue attached to an exchange.
type Finding struct {
	ID          int64  `json:"id"`
	RequestID   int64  `json:"requestId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Severity    string `json:"severity"`
	Reporter    string `json:"reporter"`
	CreatedMs   int64  `json:"createdMs"`
}

// ListFindings returns all findings, newest first.
func (s *Store) ListFindings() ([]Finding, error) {
	rows, err := s.db.Query(
		`SELECT id, request_id, title, description, severity, reporter, created_ms
     FROM findings ORDER BY id DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Finding
	for rows.Next() {
		var f Finding
		if err := rows.Scan(&f.ID, &f.RequestID, &f.Title, &f.Description, &f.Severity, &f.Reporter, &f.CreatedMs); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// CreateFinding inserts a finding and returns its id.
func (s *Store) CreateFinding(f Finding) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO findings (request_id, title, description, severity, reporter, created_ms)
     VALUES (?, ?, ?, ?, ?, ?)`,
		f.RequestID, f.Title, f.Description, f.Severity, f.Reporter, f.CreatedMs,
	)
	if err != nil {
		return 0, fmt.Errorf("create finding: %w", err)
	}
	return res.LastInsertId()
}

// UpdateFinding replaces the editable fields of a finding.
func (s *Store) UpdateFinding(f Finding) error {
	_, err := s.db.Exec(
		`UPDATE findings
     SET request_id = ?, title = ?, description = ?, severity = ?, reporter = ?
     WHERE id = ?`,
		f.RequestID, f.Title, f.Description, f.Severity, f.Reporter, f.ID,
	)
	if err != nil {
		return fmt.Errorf("update finding: %w", err)
	}
	return nil
}

// DeleteFinding removes a finding.
func (s *Store) DeleteFinding(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM findings WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete finding: %w", err)
	}
	return nil
}

// SitemapNode is one host+path aggregate in the derived sitemap.
type SitemapNode struct {
	Host    string `json:"host"`
	Path    string `json:"path"`
	Count   int    `json:"count"`
	Methods string `json:"methods"`
}

// Sitemap aggregates stored requests by host and path.
func (s *Store) Sitemap() ([]SitemapNode, error) {
	rows, err := s.db.Query(
		`SELECT host, path, COUNT(*), GROUP_CONCAT(DISTINCT method)
     FROM requests GROUP BY host, path ORDER BY host, path`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SitemapNode
	for rows.Next() {
		var n SitemapNode
		if err := rows.Scan(&n.Host, &n.Path, &n.Count, &n.Methods); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
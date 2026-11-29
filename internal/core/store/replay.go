package store

import "fmt"

// Collection is a named group of replay sessions.
type Collection struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Session is a replay session (a tab) with a target and draft.
type Session struct {
	ID         int64  `json:"id"`
	Collection int64  `json:"collection"`
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	TLS        bool   `json:"tls"`
	Draft      []byte `json:"draft"`
}

// CreateCollection inserts a collection.
func (s *Store) CreateCollection(name string) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO replay_collections (name) VALUES (?)`, name)
	if err != nil {
		return 0, fmt.Errorf("create collection: %w", err)
	}
	return res.LastInsertId()
}

// ListCollections returns all collections.
func (s *Store) ListCollections() ([]Collection, error) {
	rows, err := s.db.Query(`SELECT id, name FROM replay_collections ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Collection
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateSession inserts a session.
func (s *Store) CreateSession(se Session) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO replay_sessions (collection_id, name, host, port, tls, draft)
     VALUES (?, ?, ?, ?, ?, ?)`,
		nullInt(se.Collection), se.Name, se.Host, se.Port, b2i(se.TLS), se.Draft,
	)
	if err != nil {
		return 0, fmt.Errorf("create session: %w", err)
	}
	return res.LastInsertId()
}

// ListSessions returns all sessions.
func (s *Store) ListSessions() ([]Session, error) {
	rows, err := s.db.Query(`SELECT id, COALESCE(collection_id,0), name, host, port, tls, COALESCE(draft,'' ) FROM replay_sessions ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var se Session
		var tls int
		if err := rows.Scan(&se.ID, &se.Collection, &se.Name, &se.Host, &se.Port, &tls, &se.Draft); err != nil {
			return nil, err
		}
		se.TLS = tls != 0
		out = append(out, se)
	}
	return out, rows.Err()
}

// SaveDraft updates a session's draft bytes.
func (s *Store) SaveDraft(id int64, draft []byte) error {
	if _, err := s.db.Exec(`UPDATE replay_sessions SET draft = ? WHERE id = ?`, draft, id); err != nil {
		return fmt.Errorf("save draft: %w", err)
	}
	return nil
}

// AddEntry links a stored exchange to a session's history.
func (s *Store) AddEntry(sessionID, requestID int64) error {
	if _, err := s.db.Exec(
		`INSERT INTO replay_entries (session_id, request_id) VALUES (?, ?)`,
		sessionID, requestID,
	); err != nil {
		return fmt.Errorf("add entry: %w", err)
	}
	return nil
}

// ListEntries returns the request ids in a session's history (newest first).
func (s *Store) ListEntries(sessionID int64) ([]int64, error) {
	rows, err := s.db.Query(
		`SELECT request_id FROM replay_entries WHERE session_id = ? ORDER BY id DESC`, sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
package store

import "fmt"

// WSMessage is one captured WebSocket frame.
type WSMessage struct {
	ID        int64  `json:"id"`
	RequestID int64  `json:"requestId"`
	Dir       string `json:"dir"` // "c2s" | "s2c"
	Opcode    int    `json:"opcode"`
	Data      []byte `json:"data"`
	CreatedMs int64  `json:"createdMs"`
}

// InsertWSMessage stores a captured frame.
func (s *Store) InsertWSMessage(m WSMessage) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO ws_messages (request_id, dir, opcode, data, created_ms)
     VALUES (?, ?, ?, ?, ?)`,
		m.RequestID, m.Dir, m.Opcode, m.Data, m.CreatedMs,
	)
	if err != nil {
		return 0, fmt.Errorf("insert ws message: %w", err)
	}
	return res.LastInsertId()
}

// ListWSMessages returns a request's frames in capture order.
func (s *Store) ListWSMessages(requestID int64) ([]WSMessage, error) {
	rows, err := s.db.Query(
		`SELECT id, request_id, dir, opcode, data, created_ms
     FROM ws_messages WHERE request_id = ? ORDER BY id`,
		requestID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WSMessage
	for rows.Next() {
		var m WSMessage
		if err := rows.Scan(&m.ID, &m.RequestID, &m.Dir, &m.Opcode, &m.Data, &m.CreatedMs); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
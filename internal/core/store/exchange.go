package store

import (
	"fmt"
)

// ExchangeMeta is the list-view projection of one request/response pair (no raw
// bodies). The History table renders these; raw bytes are fetched on demand via
// GetExchange.
type ExchangeMeta struct {
	ID          int64  `json:"id"`
	Source      string `json:"source"`
	TLS         bool   `json:"tls"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Ext         string `json:"ext"`
	HTTPVer     string `json:"httpVer"`
	RawLen      int    `json:"rawLen"`
	CreatedMs   int64  `json:"createdMs"`
	InScope     bool   `json:"inScope"`
	Code        int    `json:"code"`
	RespLen     int    `json:"respLen"`
	RoundtripMs int    `json:"roundtripMs"`
}

// Exchange is a full request/response pair including raw bytes.
type Exchange struct {
	Meta    ExchangeMeta `json:"meta"`
	ReqRaw  []byte       `json:"reqRaw"`
	RespRaw []byte       `json:"respRaw"`
}

// NewRequest is the input to InsertRequest.
type NewRequest struct {
	Source    string
	TLS       bool
	Host      string
	Port      int
	Method    string
	Path      string
	Ext       string
	HTTPVer   string
	Raw       []byte
	InScope   bool
	Modified  bool
	OriginID  int64
	CreatedMs int64
}

// InsertRequest stores a request and returns its new id.
func (s *Store) InsertRequest(r NewRequest) (int64, error) {
	ext := r.Ext
	res, err := s.db.Exec(
		`INSERT INTO requests
       (source, tls, host, port, method, path, ext, http_ver, raw, raw_len,
        created_ms, in_scope, modified, origin_id)
      VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Source, b2i(r.TLS), r.Host, r.Port, r.Method, r.Path, ext, r.HTTPVer,
		r.Raw, len(r.Raw), r.CreatedMs, b2i(r.InScope), b2i(r.Modified), nullInt(r.OriginID),
	)
	if err != nil {
		return 0, fmt.Errorf("insert request: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	// Populate the contentless FTS index with the request text.
	if _, err := s.db.Exec(
		`INSERT INTO search_idx(rowid, req_text, resp_text) VALUES (?, ?, '')`,
		id, extractText(r.Raw),
	); err != nil {
		return 0, fmt.Errorf("index request: %w", err)
	}
	return id, nil
}

// NewResponse is the input to InsertResponse.
type NewResponse struct {
	RequestID   int64
	Code        int
	Raw         []byte
	RoundtripMs int
	CreatedMs   int64
}

// InsertResponse stores a response for an existing request.
func (s *Store) InsertResponse(r NewResponse) error {
	_, err := s.db.Exec(
		`INSERT INTO responses (request_id, code, raw, raw_len, roundtrip_ms, created_ms)
     VALUES (?, ?, ?, ?, ?, ?)`,
		r.RequestID, r.Code, r.Raw, len(r.Raw), r.RoundtripMs, r.CreatedMs,
	)
	if err != nil {
		return fmt.Errorf("insert response: %w", err)
	}
	// Update the FTS row with the response text.
	if _, err := s.db.Exec(
		`UPDATE search_idx SET resp_text = ? WHERE rowid = ?`,
		extractText(r.Raw), r.RequestID,
	); err != nil {
		return fmt.Errorf("reindex response: %w", err)
	}
	return nil
}

// HistoryQuery describes a cursor-paginated history page.
type HistoryQuery struct {
	Cursor int64  // 0 = newest page; otherwise return rows with id < Cursor
	Limit  int    // page size (<= 200 recommended)
	Host   string // optional exact-host filter
	Filter string // optional compiled HTTPQL WHERE fragment (parameterized)
	Args   []any  // bound arguments for Filter, in order
}

// QueryHistory returns one page of exchange metadata, newest first.
func (s *Store) QueryHistory(q HistoryQuery) ([]ExchangeMeta, error) {
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	const cols = `SELECT r.id, r.source, r.tls, r.host, r.port, r.method, r.path,
       COALESCE(r.ext,''), COALESCE(r.http_ver,''), r.raw_len, r.created_ms, r.in_scope,
       COALESCE(p.code,0), COALESCE(p.raw_len,0), COALESCE(p.roundtrip_ms,0) `
	const from = `FROM requests r LEFT JOIN responses p ON p.request_id = r.id`

	var conds []string
	var args []any
	if q.Filter != "" {
		conds = append(conds, "("+q.Filter+")")
		args = append(args, q.Args...)
	}
	if q.Host != "" {
		conds = append(conds, "r.host = ?")
		args = append(args, q.Host)
	}
	if q.Cursor > 0 {
		conds = append(conds, "r.id < ?")
		args = append(args, q.Cursor)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + joinAnd(conds)
	}
	args = append(args, limit)
	query := cols + from + where + ` ORDER BY r.id DESC LIMIT ?`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query history: %w", err)
	}
	defer rows.Close()

	var out []ExchangeMeta
	for rows.Next() {
		var m ExchangeMeta
		var tls, inScope int
		if err := rows.Scan(&m.ID, &m.Source, &tls, &m.Host, &m.Port, &m.Method, &m.Path,
			&m.Ext, &m.HTTPVer, &m.RawLen, &m.CreatedMs, &inScope,
			&m.Code, &m.RespLen, &m.RoundtripMs); err != nil {
			return nil, fmt.Errorf("scan history row: %w", err)
		}
		m.TLS = tls != 0
		m.InScope = inScope != 0
		out = append(out, m)
	}
	return out, rows.Err()
}

func joinAnd(conds []string) string {
	out := conds[0]
	for _, c := range conds[1:] {
		out += " AND " + c
	}
	return out
}

// GetExchange returns a single exchange with raw request/response bytes.
func (s *Store) GetExchange(id int64) (*Exchange, error) {
	var (
		m       ExchangeMeta
		tls     int
		scope   int
		reqRaw  []byte
		respRaw []byte
	)
	err := s.db.QueryRow(
		`SELECT r.id, r.source, r.tls, r.host, r.port, r.method, r.path,
          COALESCE(r.ext,''), COALESCE(r.http_ver,''), r.raw_len, r.created_ms, r.in_scope,
          COALESCE(p.code,0), COALESCE(p.raw_len,0), COALESCE(p.roundtrip_ms,0),
          r.raw, p.raw
     FROM requests r LEFT JOIN responses p ON p.request_id = r.id
     WHERE r.id = ?`, id,
	).Scan(&m.ID, &m.Source, &tls, &m.Host, &m.Port, &m.Method, &m.Path,
		&m.Ext, &m.HTTPVer, &m.RawLen, &m.CreatedMs, &scope,
		&m.Code, &m.RespLen, &m.RoundtripMs, &reqRaw, &respRaw)
	if err != nil {
		return nil, fmt.Errorf("get exchange %d: %w", id, err)
	}
	m.TLS = tls != 0
	m.InScope = scope != 0
	return &Exchange{Meta: m, ReqRaw: reqRaw, RespRaw: respRaw}, nil
}

// Count returns the total number of stored requests.
func (s *Store) Count() (int, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM requests`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count requests: %w", err)
	}
	return n, nil
}

// --- helpers ---

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullInt(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}
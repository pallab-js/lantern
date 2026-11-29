package store

import (
	"fmt"
	"time"
)

func nowMs() int64 { return time.Now().UnixMilli() }

// AutomateSession is a saved fuzzer configuration.
type AutomateSession struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Template    []byte `json:"template"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	TLS         bool   `json:"tls"`
	Strategy    string `json:"strategy"`
	PayloadCfg  string `json:"payloadCfg"`
	Concurrency int    `json:"concurrency"`
	DelayMs     int    `json:"delayMs"`
}

// AutomateResult is one stored fuzz result.
type AutomateResult struct {
	ID          int64  `json:"id"`
	TaskID      int64  `json:"taskId"`
	RequestID   int64  `json:"requestId"`
	Payloads    string `json:"payloads"`
	Code        int    `json:"code"`
	Length      int    `json:"length"`
	RoundtripMs int    `json:"roundtripMs"`
	Matched     bool   `json:"matched"`
}

// CreateAutomateSession inserts a fuzzer session.
func (s *Store) CreateAutomateSession(a AutomateSession) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO automate_sessions
     (name, template, host, port, tls, strategy, payload_cfg, concurrency, delay_ms)
     VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.Name, a.Template, a.Host, a.Port, b2i(a.TLS), a.Strategy, a.PayloadCfg,
		a.Concurrency, a.DelayMs,
	)
	if err != nil {
		return 0, fmt.Errorf("create automate session: %w", err)
	}
	return res.LastInsertId()
}

// ListAutomateSessions returns all fuzzer sessions.
func (s *Store) ListAutomateSessions() ([]AutomateSession, error) {
	rows, err := s.db.Query(
		`SELECT id, name, COALESCE(template,''), host, port, tls, strategy,
        COALESCE(payload_cfg,''), concurrency, delay_ms
     FROM automate_sessions ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AutomateSession
	for rows.Next() {
		var a AutomateSession
		var tls int
		if err := rows.Scan(&a.ID, &a.Name, &a.Template, &a.Host, &a.Port, &tls,
			&a.Strategy, &a.PayloadCfg, &a.Concurrency, &a.DelayMs); err != nil {
			return nil, err
		}
		a.TLS = tls != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// CreateAutomateTask starts a task for a session and returns its id.
func (s *Store) CreateAutomateTask(sessionID int64) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO automate_tasks (session_id, state, started_ms) VALUES (?, 'running', ?)`,
		sessionID, nowMs(),
	)
	if err != nil {
		return 0, fmt.Errorf("create automate task: %w", err)
	}
	return res.LastInsertId()
}

// FinishAutomateTask marks a task finished with a final state.
func (s *Store) FinishAutomateTask(taskID int64, state string) error {
	if _, err := s.db.Exec(
		`UPDATE automate_tasks SET state = ?, finished_ms = ? WHERE id = ?`,
		state, nowMs(), taskID,
	); err != nil {
		return fmt.Errorf("finish automate task: %w", err)
	}
	return nil
}

// InsertAutomateResult stores one fuzz result.
func (s *Store) InsertAutomateResult(r AutomateResult) error {
	if _, err := s.db.Exec(
		`INSERT INTO automate_results
     (task_id, request_id, payloads, code, length, roundtrip_ms, matched)
     VALUES (?, ?, ?, ?, ?, ?, ?)`,
		r.TaskID, r.RequestID, r.Payloads, r.Code, r.Length, r.RoundtripMs, b2i(r.Matched),
	); err != nil {
		return fmt.Errorf("insert automate result: %w", err)
	}
	return nil
}

// ListAutomateResults returns a task's results, newest first.
func (s *Store) ListAutomateResults(taskID int64) ([]AutomateResult, error) {
	rows, err := s.db.Query(
		`SELECT id, task_id, request_id, payloads, code, length, roundtrip_ms, matched
     FROM automate_results WHERE task_id = ? ORDER BY id DESC`,
		taskID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AutomateResult
	for rows.Next() {
		var r AutomateResult
		var matched int
		if err := rows.Scan(&r.ID, &r.TaskID, &r.RequestID, &r.Payloads, &r.Code,
			&r.Length, &r.RoundtripMs, &matched); err != nil {
			return nil, err
		}
		r.Matched = matched != 0
		out = append(out, r)
	}
	return out, rows.Err()
}
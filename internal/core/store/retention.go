package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// StorageInfo describes the on-disk project database for the Settings view.
type StorageInfo struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"sizeBytes"`
	Requests  int    `json:"requests"`
}

// StorageInfo reports the database path, its allocated size and request count.
func (s *Store) StorageInfo() (StorageInfo, error) {
	var pages, pageSize int64
	if err := s.db.QueryRow(`PRAGMA page_count`).Scan(&pages); err != nil {
		return StorageInfo{}, fmt.Errorf("page count: %w", err)
	}
	if err := s.db.QueryRow(`PRAGMA page_size`).Scan(&pageSize); err != nil {
		return StorageInfo{}, fmt.Errorf("page size: %w", err)
	}
	count, err := s.Count()
	if err != nil {
		return StorageInfo{}, err
	}
	return StorageInfo{Path: s.path, SizeBytes: pages * pageSize, Requests: count}, nil
}

// PruneHistory deletes exchanges older than maxAge and keeps at most maxRows
// newest exchanges. A non-positive limit disables that rule. Deletions are
// batched so pruning a large project never loads all ids into memory, and the
// FTS index is cleaned alongside the requests table.
func (s *Store) PruneHistory(maxAge time.Duration, maxRows int64) (int64, error) {
	if maxAge <= 0 && maxRows <= 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin prune: %w", err)
	}
	defer tx.Rollback()

	var removed int64
	if maxAge > 0 {
		cutoff := time.Now().Add(-maxAge).UnixMilli()
		for {
			ids, err := queryIDs(tx, `SELECT id FROM requests WHERE created_ms < ? ORDER BY id LIMIT ?`, cutoff, 500)
			if err != nil {
				return 0, err
			}
			if len(ids) == 0 {
				break
			}
			n, err := deleteIDs(tx, ids)
			if err != nil {
				return 0, err
			}
			removed += n
		}
	}
	if maxRows > 0 {
		var count int64
		if err := tx.QueryRow(`SELECT COUNT(*) FROM requests`).Scan(&count); err != nil {
			return 0, fmt.Errorf("count requests: %w", err)
		}
		excess := count - maxRows
		for excess > 0 {
			limit := excess
			if limit > 500 {
				limit = 500
			}
			ids, err := queryIDs(tx, `SELECT id FROM requests ORDER BY id LIMIT ?`, limit)
			if err != nil {
				return 0, err
			}
			if len(ids) == 0 {
				break
			}
			n, err := deleteIDs(tx, ids)
			if err != nil {
				return 0, err
			}
			removed += n
			excess -= n
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit prune: %w", err)
	}
	return removed, nil
}

func queryIDs(tx *sql.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("select prune ids: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan prune id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func deleteIDs(tx *sql.Tx, ids []int64) (int64, error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	// search_idx is a plain FTS5 table here, so stale rows must be removed
	// explicitly; responses and WS messages are removed by ON DELETE CASCADE.
	if _, err := tx.Exec(`DELETE FROM search_idx WHERE rowid IN (`+placeholders+`)`, args...); err != nil {
		return 0, fmt.Errorf("prune search index: %w", err)
	}
	res, err := tx.Exec(`DELETE FROM requests WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return 0, fmt.Errorf("prune requests: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, nil
}

// Vacuum compacts the database file after pruning.
func (s *Store) Vacuum() error {
	if _, err := s.db.Exec(`VACUUM`); err != nil {
		return fmt.Errorf("vacuum: %w", err)
	}
	return nil
}

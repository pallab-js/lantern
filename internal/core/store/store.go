// Package store owns the per-project SQLite database: numbered migrations, DAOs,
// the FTS search index and retention.
//
// The database is opened with WAL + NORMAL synchronous mode for a good
// read/write balance on a local proxy workload. All SQL is parameterized; user
// values are never concatenated into statements.
package store

import (
	"database/sql"
	"database/sql/driver"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	sqlite "modernc.org/sqlite"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func init() {
	// Register a REGEXP(pattern, text) scalar function used by HTTPQL regex
	// operators. Must be registered before the first connection is opened.
	_ = sqlite.RegisterScalarFunction("regexp", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("regexp expects 2 arguments")
		}
		pattern := valueToString(args[0])
		text := valueToString(args[1])
		if pattern == "" {
			return 0, nil
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, err
		}
		if re.MatchString(text) {
			return 1, nil
		}
		return 0, nil
	})
}

func valueToString(v driver.Value) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", t)
	}
}

// Store is a handle to a single project database.
type Store struct {
	db   *sql.DB
	path string
}

// Open opens (creating if needed) the project database at path and applies any
// pending migrations. The parent directory is created if missing.
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite is single-writer; allow one connection to avoid SQLITE_BUSY churn.
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("pragma %q: %w", pragma, err)
		}
	}
	s := &Store{db: db, path: path}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database.
func (s *Store) Close() error { return s.db.Close() }

// Path returns the database file path.
func (s *Store) Path() string { return s.path }

func (s *Store) migrate() error {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names) // numbered files sort lexically = numerically (zero-padded)
	// Track applied migrations so non-idempotent statements (e.g. ALTER TABLE)
	// run exactly once.
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT)`); err != nil {
		return fmt.Errorf("migration ledger: %w", err)
	}
	for _, name := range names {
		var one string
		err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, "migration:"+name).Scan(&one)
		if err == nil {
			continue // already applied
		}
		body, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		if _, err := dbExec(s.db, string(body)); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := s.db.Exec(`INSERT OR REPLACE INTO meta (key, value) VALUES (?, ?)`, "migration:"+name, "1"); err != nil {
			return fmt.Errorf("record migration %s: %w", name, err)
		}
	}
	return nil
}

// dbExec runs a multi-statement script.
func dbExec(db *sql.DB, script string) (sql.Result, error) {
	return db.Exec(script)
}
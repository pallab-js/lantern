package store

import "fmt"

// Preset is a saved HTTPQL filter (name + unique alias + expression).
type Preset struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Alias string `json:"alias"`
	Expr  string `json:"expr"`
}

// InsertPreset creates a filter preset.
func (s *Store) InsertPreset(name, alias, expr string) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO filter_presets (name, alias, expr) VALUES (?, ?, ?)`,
		name, alias, expr,
	)
	if err != nil {
		return 0, fmt.Errorf("insert preset: %w", err)
	}
	return res.LastInsertId()
}

// ListPresets returns all presets ordered by name.
func (s *Store) ListPresets() ([]Preset, error) {
	rows, err := s.db.Query(`SELECT id, name, alias, expr FROM filter_presets ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list presets: %w", err)
	}
	defer rows.Close()
	var out []Preset
	for rows.Next() {
		var p Preset
		if err := rows.Scan(&p.ID, &p.Name, &p.Alias, &p.Expr); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPresetExpr resolves a preset by name or alias to its expression.
func (s *Store) GetPresetExpr(nameOrAlias string) (string, error) {
	var expr string
	err := s.db.QueryRow(
		`SELECT expr FROM filter_presets WHERE name = ? OR alias = ? LIMIT 1`,
		nameOrAlias, nameOrAlias,
	).Scan(&expr)
	if err != nil {
		return "", fmt.Errorf("preset %q not found", nameOrAlias)
	}
	return expr, nil
}

// DeletePreset removes a preset by id.
func (s *Store) DeletePreset(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM filter_presets WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete preset: %w", err)
	}
	return nil
}
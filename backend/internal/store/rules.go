package store

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"quality-inspect/internal/models"
)

// ----- Seed builtin rules -----

// SeedBuiltinRules inserts or updates builtin rules.
// Uses UPSERT: on conflict it updates definition fields but preserves the
// existing enabled state so user toggle settings survive restarts.
func (s *Store) SeedBuiltinRules(rules []models.CheckRule) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT INTO rules
		(id, name, category, severity, description, files, pattern, message,
		 suggestion, bad_example, good_example, enabled, source, source_doc, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			name        = excluded.name,
			category    = excluded.category,
			severity    = excluded.severity,
			description = excluded.description,
			files       = excluded.files,
			pattern     = excluded.pattern,
			message     = excluded.message,
			suggestion  = excluded.suggestion,
			bad_example = excluded.bad_example,
			good_example= excluded.good_example,
			source      = excluded.source,
			source_doc  = excluded.source_doc,
			updated_at  = excluded.updated_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().Format(time.RFC3339)
	for _, r := range rules {
		filesJSON, _ := json.Marshal(r.Files)
		enabled := 0
		if r.Enabled {
			enabled = 1
		}
		createdAt := r.CreatedAt
		if createdAt == "" {
			createdAt = now
		}
		_, err := stmt.Exec(
			r.ID, r.Name, string(r.Category), string(r.Severity),
			r.Description, string(filesJSON), r.Pattern, r.Message,
			r.Suggestion, r.BadExample, r.GoodExample,
			enabled, string(r.Source), r.SourceDoc,
			createdAt, now,
		)
		if err != nil {
			return fmt.Errorf("seed rule %s: %w", r.ID, err)
		}
	}
	return tx.Commit()
}

// UpdateRule updates specific fields on a rule (whitelist: enabled, severity, category).
func (s *Store) UpdateRule(id string, updates map[string]interface{}) error {
	allowed := map[string]bool{
		"enabled":  true,
		"severity": true,
		"category": true,
	}

	setClauses := make([]string, 0, len(updates)+1)
	args := make([]interface{}, 0, len(updates)+2)

	for key, val := range updates {
		if !allowed[key] {
			continue
		}
		setClauses = append(setClauses, key+" = ?")
		if key == "enabled" {
			if b, ok := val.(bool); ok && b {
				args = append(args, 1)
			} else {
				args = append(args, 0)
			}
		} else {
			args = append(args, val)
		}
	}

	if len(setClauses) == 0 {
		return fmt.Errorf("no valid fields to update for rule %s", id)
	}

	setClauses = append(setClauses, "updated_at = ?")
	args = append(args, time.Now().Format(time.RFC3339))
	args = append(args, id)

	query := fmt.Sprintf("UPDATE rules SET %s WHERE id = ?", strings.Join(setClauses, ", "))

	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(query, args...)
	return err
}

// ResetAllRulesEnabled updates all rules to the given enabled state.
// When called with false, all rules (builtin + custom) are set to disabled,
// enforcing a "default off" policy so users must explicitly opt in.
func (s *Store) ResetAllRulesEnabled(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	val := 0
	if enabled {
		val = 1
	}
	_, err := s.db.Exec("UPDATE rules SET enabled = ?", val)
	return err
}

// ----- Rule queries -----

// GetBuiltinRules returns all rules with source='builtin'.
func (s *Store) GetBuiltinRules() ([]models.CheckRule, error) {
	return s.queryRules(`SELECT * FROM rules WHERE source='builtin' ORDER BY id`)
}

// GetCustomRules returns all rules with source != 'builtin'.
func (s *Store) GetCustomRules() ([]models.CheckRule, error) {
	return s.queryRules(`SELECT * FROM rules WHERE source != 'builtin' ORDER BY id`)
}

// GetCustomRuleByID returns a single custom rule.
func (s *Store) GetCustomRuleByID(id string) (*models.CheckRule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(`SELECT * FROM rules WHERE id=? AND source != 'builtin'`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := scanRules(rows)
	if len(rules) == 0 {
		return nil, nil
	}
	return &rules[0], nil
}

// GetAllRules returns all rules (builtin + custom).
func (s *Store) GetAllRules() ([]models.CheckRule, error) {
	return s.queryRules(`SELECT * FROM rules ORDER BY source, id`)
}

// GetEnabledRules returns all enabled rules.
func (s *Store) GetEnabledRules() ([]models.CheckRule, error) {
	return s.queryRules(`SELECT * FROM rules WHERE enabled=1 ORDER BY source, id`)
}

// SaveCustomRules saves multiple custom rules (batch insert/replace).
func (s *Store) SaveCustomRules(rules []models.CheckRule) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`INSERT OR REPLACE INTO rules
		(id, name, category, severity, description, files, pattern, message,
		 suggestion, bad_example, good_example, enabled, source, source_doc, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().Format(time.RFC3339)
	for _, r := range rules {
		filesJSON, _ := json.Marshal(r.Files)
		enabled := 0
		if r.Enabled {
			enabled = 1
		}
		source := string(r.Source)
		if source == "" {
			source = string(models.SourceCustomMd)
		}
		createdAt := r.CreatedAt
		if createdAt == "" {
			createdAt = now
		}
		_, err := stmt.Exec(
			r.ID, r.Name, string(r.Category), string(r.Severity),
			r.Description, string(filesJSON), r.Pattern, r.Message,
			r.Suggestion, r.BadExample, r.GoodExample,
			enabled, source, r.SourceDoc,
			createdAt, now,
		)
		if err != nil {
			return fmt.Errorf("save rule %s: %w", r.ID, err)
		}
	}
	return tx.Commit()
}

// DeleteCustomRule deletes a single custom rule by ID.
func (s *Store) DeleteCustomRule(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM rules WHERE id=? AND source != 'builtin'`, id)
	return err
}

// DeleteAllCustomRules deletes all non-builtin rules.
func (s *Store) DeleteAllCustomRules() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM rules WHERE source != 'builtin'`)
	return err
}

// DeleteCustomRulesByDoc deletes all custom rules from a specific source document.
// Used when re-uploading an MD document to replace its old rules.
func (s *Store) DeleteCustomRulesByDoc(sourceDoc string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM rules WHERE source != 'builtin' AND source_doc = ?`, sourceDoc)
	return err
}

// RenameDoc updates all custom rules whose source_doc matches oldName to newName.
func (s *Store) RenameDoc(oldName, newName string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`UPDATE rules SET source_doc = ? WHERE source != 'builtin' AND source_doc = ?`, newName, oldName)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Reset drops and recreates all tables, restoring the database to the template state.
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 删除所有用户生成的数据表
	_, _ = s.db.Exec(`DELETE FROM rules WHERE source != 'builtin'`)
	_, _ = s.db.Exec(`DELETE FROM scan_records`)
	_, _ = s.db.Exec(`DELETE FROM ai_config`)
	_, _ = s.db.Exec(`DELETE FROM ai_provider_configs`)
	// 重置所有内置规则为 enabled=1（默认启用状态）
	_, _ = s.db.Exec(`UPDATE rules SET enabled = 1 WHERE source = 'builtin'`)
	return nil
}

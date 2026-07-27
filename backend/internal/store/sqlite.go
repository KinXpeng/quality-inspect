package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"quality-inspect/internal/models"

	_ "modernc.org/sqlite"
)

// Store provides SQLite-backed persistent storage for rules and configuration.
type Store struct {
	db *sql.DB
	mu sync.RWMutex
}

// NewStore opens or creates the SQLite database at the given path.
// If the DB file does not exist and a template file (qcheck.db.template) exists
// in the same directory, the template is copied as the starting point so users
// cloning the repo get a pre-initialized database schema.
func NewStore(dbPath string) (*Store, error) {
	if err := ensureDBFromTemplate(dbPath); err != nil {
		return nil, fmt.Errorf("prepare db: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath+"?_journal=WAL&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	db.SetMaxOpenConns(1) // SQLite works best with single writer
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// ensureDBFromTemplate copies qcheck.db.template → qcheck.db if the latter
// doesn't exist. This allows shipping an empty schema in git so first-time
// users don't have to run any setup.
func ensureDBFromTemplate(dbPath string) error {
	if _, err := os.Stat(dbPath); err == nil {
		return nil // already exists, nothing to do
	} else if !os.IsNotExist(err) {
		return err
	}

	dir := filepath.Dir(dbPath)
	templatePath := filepath.Join(dir, "quality-inspect.db.template")
	if _, err := os.Stat(templatePath); err != nil {
		// No template available — sql.Open will create an empty db and migrate() adds schema.
		return nil
	}

	src, err := os.Open(templatePath)
	if err != nil {
		return fmt.Errorf("open template: %w", err)
	}
	defer src.Close()

	dst, err := os.OpenFile(dbPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("create db: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("copy template: %w", err)
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// ----- Schema migration -----

func (s *Store) migrate() error {
	migrations := []string{
		`CREATE TABLE IF NOT EXISTS rules (
			id          TEXT PRIMARY KEY,
			name        TEXT NOT NULL,
			category    TEXT NOT NULL DEFAULT '',
			severity    TEXT NOT NULL DEFAULT 'warning',
			description TEXT NOT NULL DEFAULT '',
			files       TEXT NOT NULL DEFAULT '[]',
			pattern     TEXT NOT NULL DEFAULT '',
			message     TEXT NOT NULL DEFAULT '',
			suggestion  TEXT NOT NULL DEFAULT '',
			bad_example TEXT NOT NULL DEFAULT '',
			good_example TEXT NOT NULL DEFAULT '',
			enabled     INTEGER NOT NULL DEFAULT 0,
			source      TEXT NOT NULL DEFAULT 'custom-md',
			source_doc  TEXT NOT NULL DEFAULT '',
			created_at  TEXT NOT NULL DEFAULT '',
			updated_at  TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rules_source ON rules(source)`,
		`CREATE INDEX IF NOT EXISTS idx_rules_category ON rules(category)`,
		`CREATE INDEX IF NOT EXISTS idx_rules_enabled ON rules(enabled)`,

		`CREATE TABLE IF NOT EXISTS ai_config (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT ''
		)`,

		// 按供应商独立存储 AI 配置（每个供应商一份）
		`CREATE TABLE IF NOT EXISTS ai_provider_configs (
			provider      TEXT NOT NULL PRIMARY KEY,
			endpoint      TEXT NOT NULL DEFAULT '',
			api_key       TEXT NOT NULL DEFAULT '',
			model         TEXT NOT NULL DEFAULT '',
			use_full_path INTEGER NOT NULL DEFAULT 0,
			enabled       INTEGER NOT NULL DEFAULT 0,
			max_deep_files INTEGER NOT NULL DEFAULT 40
		)`,

		// 扫描记录持久化（每次扫描的结果完整保存）
		`CREATE TABLE IF NOT EXISTS scan_records (
			id            TEXT PRIMARY KEY,
			project_path  TEXT NOT NULL DEFAULT '',
			project_name  TEXT NOT NULL DEFAULT '',
			timestamp     TEXT NOT NULL DEFAULT '',
			duration      INTEGER NOT NULL DEFAULT 0,
			total_files   INTEGER NOT NULL DEFAULT 0,
			scanned_files INTEGER NOT NULL DEFAULT 0,
			applied_rules INTEGER NOT NULL DEFAULT 0,
			total_issues  INTEGER NOT NULL DEFAULT 0,
			overall_score REAL NOT NULL DEFAULT 0,
			grade         TEXT NOT NULL DEFAULT '',
			ai_status     TEXT NOT NULL DEFAULT '',
			ai_files      INTEGER NOT NULL DEFAULT 0,
			result_json   TEXT NOT NULL DEFAULT '{}',
			created_at    TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_scan_records_project ON scan_records(project_path)`,
		`CREATE INDEX IF NOT EXISTS idx_scan_records_time ON scan_records(created_at DESC)`,
	}
	for _, q := range migrations {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("migration %q: %w", q, err)
		}
	}

	// 追加迁移：为已有的 ai_provider_configs 表补充 max_deep_files 列
	if err := s.migrateProviderConfigSchema(); err != nil {
		return fmt.Errorf("migrate provider_config schema: %w", err)
	}

	// Keep default disabled: for existing DBs that already have DEFAULT 1,
	// this ensures all newly inserted rules also default to disabled.
	// (SQLite doesn't support ALTER TABLE ... ALTER COLUMN SET DEFAULT)
	return nil
}

// ----- Internal helpers -----

func (s *Store) queryRules(query string, args ...interface{}) ([]models.CheckRule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRules(rows), nil
}

// scanRules scans rows into a slice of CheckRule.
// Caller must close rows.
func scanRules(rows *sql.Rows) []models.CheckRule {
	rules := make([]models.CheckRule, 0)
	for rows.Next() {
		var r models.CheckRule
		var filesJSON string
		var enabled int
		var createdAt, updatedAt string
		err := rows.Scan(
			&r.ID, &r.Name, &r.Category, &r.Severity,
			&r.Description, &filesJSON, &r.Pattern, &r.Message,
			&r.Suggestion, &r.BadExample, &r.GoodExample,
			&enabled, &r.Source, &r.SourceDoc,
			&createdAt, &updatedAt,
		)
		if err != nil {
			continue
		}
		r.Enabled = enabled != 0
		r.CreatedAt = createdAt
		r.UpdatedAt = updatedAt
		if filesJSON != "" && filesJSON != "null" {
			json.Unmarshal([]byte(filesJSON), &r.Files)
		}
		rules = append(rules, r)
	}
	return rules
}

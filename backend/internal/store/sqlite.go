package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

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
	templatePath := filepath.Join(dir, "qcheck.db.template")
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

// ----- Seed builtin rules -----

// SeedBuiltinRules inserts builtin rules. Uses INSERT OR REPLACE so
// re-running is safe and updates any rule that changed in code.
func (s *Store) SeedBuiltinRules(rules []models.CheckRule) error {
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

// ----- AI Config -----

// GetAIConfig retrieves AI config from the key-value store.
func (s *Store) GetAIConfig() (*models.AIConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT key, value FROM ai_config`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cfg := &models.AIConfig{}
	hasKeys := false
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		hasKeys = true
		switch k {
		case "provider":
			cfg.Provider = v
		case "api_key":
			cfg.APIKey = v
		case "endpoint":
			cfg.Endpoint = v
		case "model":
			cfg.Model = v
		case "use_full_path":
			cfg.UseFullPath = strings.ToLower(v) == "true"
		case "enabled":
			cfg.Enabled = strings.ToLower(v) == "true"
		case "max_deep_files":
			fmt.Sscanf(v, "%d", &cfg.MaxDeepFiles)
		}
	}
	if !hasKeys {
		return nil, nil
	}
	return cfg, nil
}

// SaveAIConfig persists AI config to the key-value store.
func (s *Store) SaveAIConfig(cfg models.AIConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Simple upsert: delete all then insert
	if _, err := tx.Exec(`DELETE FROM ai_config`); err != nil {
		return err
	}

	stmt, err := tx.Prepare(`INSERT INTO ai_config (key, value) VALUES (?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	pairs := map[string]string{
		"provider":       cfg.Provider,
		"api_key":        cfg.APIKey,
		"endpoint":       cfg.Endpoint,
		"model":          cfg.Model,
		"use_full_path":  fmt.Sprintf("%t", cfg.UseFullPath),
		"enabled":        fmt.Sprintf("%t", cfg.Enabled),
		"max_deep_files": fmt.Sprintf("%d", cfg.MaxDeepFiles),
	}
	for k, v := range pairs {
		if _, err := stmt.Exec(k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ----- Per-Provider AI Config -----

// migrateProviderConfigSchema adds the max_deep_files column if it doesn't exist
// (safe idempotent migration for databases created before this column was added).
func (s *Store) migrateProviderConfigSchema() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if column already exists
	rows, err := s.db.Query(`PRAGMA table_info(ai_provider_configs)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			continue
		}
		if name == "max_deep_files" {
			return nil // already exists
		}
	}

	// Add column with default 40
	_, err = s.db.Exec(`ALTER TABLE ai_provider_configs ADD COLUMN max_deep_files INTEGER NOT NULL DEFAULT 40`)
	return err
}

// MigrateLegacyAIConfig copies data from the old ai_config key-value table
// into ai_provider_configs (one-off, idempotent). Only runs when
// ai_provider_configs is empty AND ai_config has a non-empty provider.
func (s *Store) MigrateLegacyAIConfig() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if ai_provider_configs already has data
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM ai_provider_configs`).Scan(&count); err != nil {
		return fmt.Errorf("migrate: count provider_configs: %w", err)
	}
	if count > 0 {
		return nil // already migrated
	}

	// Read legacy config
	cfg, err := s.getAIConfigLocked()
	if err != nil || cfg == nil {
		return err
	}
	if cfg.Provider == "" {
		return nil // nothing to migrate
	}

	// Copy to per-provider table
	useFullPath := 0
	if cfg.UseFullPath {
		useFullPath = 1
	}
	enabled := 0
	if cfg.Enabled {
		enabled = 1
	}
	_, err = s.db.Exec(`INSERT OR REPLACE INTO ai_provider_configs
		(provider, endpoint, api_key, model, use_full_path, enabled, max_deep_files)
		VALUES (?,?,?,?,?,?,?)`,
		cfg.Provider, cfg.Endpoint, cfg.APIKey, cfg.Model, useFullPath, enabled, 40)
	return err
}

// getAIConfigLocked is like GetAIConfig but assumes caller holds s.mu.
func (s *Store) getAIConfigLocked() (*models.AIConfig, error) {
	rows, err := s.db.Query(`SELECT key, value FROM ai_config`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cfg := &models.AIConfig{}
	hasKeys := false
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		hasKeys = true
		switch k {
		case "provider":
			cfg.Provider = v
		case "api_key":
			cfg.APIKey = v
		case "endpoint":
			cfg.Endpoint = v
		case "model":
			cfg.Model = v
		case "use_full_path":
			cfg.UseFullPath = strings.ToLower(v) == "true"
		case "enabled":
			cfg.Enabled = strings.ToLower(v) == "true"
		case "max_deep_files":
			fmt.Sscanf(v, "%d", &cfg.MaxDeepFiles)
		}
	}
	if !hasKeys {
		return nil, nil
	}
	return cfg, nil
}

// GetProviderConfig retrieves AI config for a specific provider.
// Returns nil, nil if the provider has never been saved.
func (s *Store) GetProviderConfig(provider string) (*models.AIConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRow(`SELECT endpoint, api_key, model, use_full_path, enabled, max_deep_files
		FROM ai_provider_configs WHERE provider=?`, provider)

	cfg := &models.AIConfig{Provider: provider}
	var useFullPath, enabled int
	err := row.Scan(&cfg.Endpoint, &cfg.APIKey, &cfg.Model, &useFullPath, &enabled, &cfg.MaxDeepFiles)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cfg.UseFullPath = useFullPath != 0
	cfg.Enabled = enabled != 0
	return cfg, nil
}

// SaveProviderConfig persists AI config for a specific provider.
func (s *Store) SaveProviderConfig(provider string, cfg models.AIConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	useFullPath := 0
	if cfg.UseFullPath {
		useFullPath = 1
	}
	enabled := 0
	if cfg.Enabled {
		enabled = 1
	}

	_, err := s.db.Exec(`INSERT OR REPLACE INTO ai_provider_configs
		(provider, endpoint, api_key, model, use_full_path, enabled, max_deep_files)
		VALUES (?,?,?,?,?,?,?)`,
		provider, cfg.Endpoint, cfg.APIKey, cfg.Model, useFullPath, enabled, cfg.MaxDeepFiles)
	return err
}

// DeleteProviderConfig removes a saved provider config by name.
// Returns the number of rows deleted (0 if provider didn't exist, 1 if removed).
func (s *Store) DeleteProviderConfig(provider string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`DELETE FROM ai_provider_configs WHERE provider = ?`, provider)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// GetAllProviderConfigs returns all saved provider configs (keys masked).
func (s *Store) GetAllProviderConfigs() (map[string]*models.AIConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT provider, endpoint, api_key, model, use_full_path, enabled, max_deep_files
		FROM ai_provider_configs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]*models.AIConfig)
	for rows.Next() {
		cfg := &models.AIConfig{}
		var useFullPath, enabled int
		if err := rows.Scan(&cfg.Provider, &cfg.Endpoint, &cfg.APIKey, &cfg.Model,
			&useFullPath, &enabled, &cfg.MaxDeepFiles); err != nil {
			continue
		}
		cfg.UseFullPath = useFullPath != 0
		cfg.Enabled = enabled != 0
		// Mask API key
		if len(cfg.APIKey) > 8 {
			cfg.APIKey = cfg.APIKey[:4] + "****" + cfg.APIKey[len(cfg.APIKey)-4:]
		} else if cfg.APIKey != "" {
			cfg.APIKey = "****"
		}
		result[cfg.Provider] = cfg
	}
	return result, nil
}

// GetAnyValidProviderConfig returns the first saved provider config that has
// both a non-empty API key and endpoint. Prioritizes enabled providers
// so user-selected ones are picked over stale/test data. Unlike
// GetAllProviderConfigs, the returned key is NOT masked.
// Returns nil, nil if no valid config exists.
func (s *Store) GetAnyValidProviderConfig() (*models.AIConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// enabled DESC 让 enabled=1 的供应商排在最前，再按 provider 名字典序
	rows, err := s.db.Query(`SELECT provider, endpoint, api_key, model, use_full_path, enabled, max_deep_files
		FROM ai_provider_configs
		WHERE api_key != '' AND endpoint != ''
		ORDER BY enabled DESC, provider LIMIT 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if !rows.Next() {
		return nil, nil
	}

	cfg := &models.AIConfig{}
	var useFullPath, enabled int
	if err := rows.Scan(&cfg.Provider, &cfg.Endpoint, &cfg.APIKey, &cfg.Model,
		&useFullPath, &enabled, &cfg.MaxDeepFiles); err != nil {
		return nil, err
	}
	cfg.UseFullPath = useFullPath != 0
	cfg.Enabled = enabled != 0
	return cfg, nil
}

// ----- Scan Records (持久化扫描结果) -----

// SaveScanRecord persists a scan result to SQLite.
func (s *Store) SaveScanRecord(record models.ScanRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`INSERT OR REPLACE INTO scan_records
		(id, project_path, project_name, timestamp, duration, total_files, scanned_files,
		 applied_rules, total_issues, overall_score, grade, ai_status, ai_files, result_json, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		record.ID, record.ProjectPath, record.ProjectName, record.Timestamp, record.Duration,
		record.TotalFiles, record.ScannedFiles, record.AppliedRules, record.TotalIssues,
		record.OverallScore, record.Grade, record.AIStatus, record.AIFiles,
		record.ResultJSON, record.CreatedAt)
	return err
}

// GetScanRecords returns all scan history for a given project, newest first.
func (s *Store) GetScanRecords(projectPath string) ([]models.ScanHistory, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT id, project_path, project_name, timestamp, duration,
		total_issues, overall_score, grade, ai_status, applied_rules
		FROM scan_records WHERE project_path=? ORDER BY created_at DESC`, projectPath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []models.ScanHistory
	for rows.Next() {
		var h models.ScanHistory
		if err := rows.Scan(&h.ID, &h.ProjectPath, &h.ProjectName, &h.Timestamp, &h.Duration,
			&h.TotalIssues, &h.OverallScore, &h.Grade, &h.AIStatus, &h.AppliedRules); err != nil {
			continue
		}
		history = append(history, h)
	}
	return history, nil
}

// GetScanRecord returns the full scan record by ID.
func (s *Store) GetScanRecord(id string) (*models.ScanRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRow(`SELECT id, project_path, project_name, timestamp, duration,
		total_files, scanned_files, applied_rules, total_issues, overall_score, grade,
		ai_status, ai_files, result_json, created_at
		FROM scan_records WHERE id=?`, id)

	var rec models.ScanRecord
	err := row.Scan(&rec.ID, &rec.ProjectPath, &rec.ProjectName, &rec.Timestamp, &rec.Duration,
		&rec.TotalFiles, &rec.ScannedFiles, &rec.AppliedRules, &rec.TotalIssues,
		&rec.OverallScore, &rec.Grade, &rec.AIStatus, &rec.AIFiles,
		&rec.ResultJSON, &rec.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// GetAllScanRecords returns all scan history across all projects, newest first.
func (s *Store) GetAllScanRecords() ([]models.ScanHistory, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT id, project_path, project_name, timestamp, duration,
		total_issues, overall_score, grade, ai_status, applied_rules
		FROM scan_records ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []models.ScanHistory
	for rows.Next() {
		var h models.ScanHistory
		if err := rows.Scan(&h.ID, &h.ProjectPath, &h.ProjectName, &h.Timestamp, &h.Duration,
			&h.TotalIssues, &h.OverallScore, &h.Grade, &h.AIStatus, &h.AppliedRules); err != nil {
			continue
		}
		history = append(history, h)
	}
	return history, nil
}

// DeleteScanRecord deletes a scan record by ID.
func (s *Store) DeleteScanRecord(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`DELETE FROM scan_records WHERE id=?`, id)
	return err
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

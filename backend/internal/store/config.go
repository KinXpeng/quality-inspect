package store

import (
	"database/sql"
	"fmt"
	"strings"

	"quality-inspect/internal/models"
)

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

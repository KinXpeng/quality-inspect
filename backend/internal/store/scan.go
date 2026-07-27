package store

import (
	"database/sql"

	"quality-inspect/internal/models"
)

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

package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"quality-inspect/internal/models"
	"quality-inspect/internal/quality"
	"quality-inspect/internal/report"
	"quality-inspect/internal/scanner"
)

// ---- Project / Quality / History / Export ----

func (r *Router) handleDetectProject(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	projectPath := req.URL.Query().Get("path")
	if projectPath == "" { writeError(w, http.StatusBadRequest, "path required"); return }
	projectInfo, err := scanner.DetectProject(projectPath)
	if err != nil { writeError(w, http.StatusInternalServerError, "Failed: "+err.Error()); return }
	writeJSON(w, http.StatusOK, projectInfo)
}

func (r *Router) handleQualityReport(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	scanID := req.URL.Query().Get("scanId")
	if scanID == "" { writeError(w, http.StatusBadRequest, "scanId required"); return }
	result, err := r.loadScanResult(scanID)
	if err != nil || result == nil { writeError(w, http.StatusNotFound, "Not found"); return }
	scorer := quality.NewScorer()
	writeJSON(w, http.StatusOK, scorer.GenerateReport(result.Issues, result.TotalFiles))
}

func (r *Router) handleImprovements(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	scanID := req.URL.Query().Get("scanId")
	if scanID == "" { writeError(w, http.StatusBadRequest, "scanId required"); return }
	result, err := r.loadScanResult(scanID)
	if err != nil || result == nil { writeError(w, http.StatusNotFound, "Not found"); return }
	writeJSON(w, http.StatusOK, quality.NewScorer().GetImprovements(result.Issues))
}

func (r *Router) loadScanResult(scanID string) (*models.ScanResult, error) {
	r.mu.RLock(); result, exists := r.scanStore[scanID]; r.mu.RUnlock()
	if exists { return result, nil }
	record, err := r.store.GetScanRecord(scanID)
	if err != nil || record == nil { return nil, err }
	var sr models.ScanResult
	if err := json.Unmarshal([]byte(record.ResultJSON), &sr); err != nil { return nil, err }
	r.mu.Lock(); r.scanStore[scanID] = &sr; r.mu.Unlock()
	return &sr, nil
}

func (r *Router) handleHistory(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	projectPath := req.URL.Query().Get("projectPath")
	if projectPath == "" { writeError(w, http.StatusBadRequest, "projectPath required"); return }
	history, err := r.store.GetScanRecords(projectPath)
	if err != nil { log.Printf("[Router] WARN: scan history: %v", err); writeJSON(w, http.StatusOK, []models.ScanHistory{}); return }
	if history == nil { history = []models.ScanHistory{} }
	r.mu.RLock()
	for _, result := range r.scanStore {
		if result.ProjectPath == projectPath {
			found := false
			for _, h := range history { if h.ID == result.ID { found = true; break } }
			if !found {
				scorer := quality.NewScorer()
				score, grade := scorer.CalculateScore(result.Issues, result.TotalFiles)
				history = append([]models.ScanHistory{{
					ID: result.ID, ProjectPath: result.ProjectPath, ProjectName: filepath.Base(result.ProjectPath),
					Timestamp: result.Timestamp, Duration: result.Duration, TotalIssues: result.Summary.Total,
					OverallScore: score, Grade: grade, AIStatus: result.AIStatus, AppliedRules: result.AppliedRules,
				}}, history...)
			}
		}
	}
	r.mu.RUnlock()
	writeJSON(w, http.StatusOK, history)
}

func (r *Router) handleExportReport(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	scanID := req.URL.Query().Get("scanId"); format := req.URL.Query().Get("format")
	if scanID == "" { writeError(w, http.StatusBadRequest, "scanId required"); return }
	if format == "" { format = "html" }
	result, err := r.loadScanResult(scanID)
	if err != nil || result == nil { writeError(w, http.StatusNotFound, "Not found"); return }
	scorer := quality.NewScorer()
	qualityReport := scorer.GenerateReport(result.Issues, result.TotalFiles)
	gen := report.NewGenerator()
	data, contentType, err := gen.Generate(result, qualityReport, format)
	if err != nil { writeError(w, http.StatusBadRequest, "Failed: "+err.Error()); return }
	ext := report.FileExtension(format)
	filename := fmt.Sprintf("qcheck-report-%s-%s%s", sanitizeFilename(scanID), time.Now().Format("20060102-150405"), ext)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
	w.WriteHeader(http.StatusOK); w.Write(data)
}

// ---- Profiles ----

func (r *Router) handleProfiles(w http.ResponseWriter, req *http.Request) {
	switch req.Method {
	case "GET": r.handleGetProfiles(w, req)
	case "POST": r.handleSaveProfile(w, req)
	default: writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (r *Router) handleGetProfiles(w http.ResponseWriter, req *http.Request) {
	r.mu.RLock(); defer r.mu.RUnlock()
	profiles := make([]models.CheckProfile, 0, len(r.profileStore))
	for _, p := range r.profileStore { profiles = append(profiles, *p) }
	writeJSON(w, http.StatusOK, profiles)
}

func (r *Router) handleSaveProfile(w http.ResponseWriter, req *http.Request) {
	var profile models.CheckProfile
	if err := readJSON(req, &profile); err != nil { writeError(w, http.StatusBadRequest, "Invalid: "+err.Error()); return }
	if profile.ID == "" { profile.ID = generateID() }
	if profile.CreatedAt == "" { profile.CreatedAt = models.NowTimestamp() }
	r.mu.Lock(); r.profileStore[profile.ID] = &profile; r.mu.Unlock()
	writeJSON(w, http.StatusOK, profile)
}

func (r *Router) handleProfileByID(w http.ResponseWriter, req *http.Request) {
	id := strings.TrimPrefix(req.URL.Path, "/api/profiles/")
	if id == "" { writeError(w, http.StatusNotFound, "Not found"); return }
	if req.Method == "DELETE" { r.mu.Lock(); delete(r.profileStore, id); r.mu.Unlock(); writeJSON(w, http.StatusOK, map[string]interface{}{"success": true}) } else { writeError(w, http.StatusMethodNotAllowed, "Method not allowed") }
}

// ---- File System ----

type FsEntry struct {
	Name string `json:"name"`; Path string `json:"path"`; IsDir bool `json:"isDir"`
	Size int64 `json:"size,omitempty"`; ModTime string `json:"modTime,omitempty"`
}

type FsListResponse struct {
	Path string `json:"path"`; Parent string `json:"parent"`; Entries []FsEntry `json:"entries"`
}

func (r *Router) handleFsRead(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	q := req.URL.Query(); projectPath := q.Get("project"); filePath := q.Get("file")
	if projectPath == "" || filePath == "" { writeError(w, http.StatusBadRequest, "project and file required"); return }
	line, _ := strconv.Atoi(q.Get("line"))
	ctx := 5; if v, err := strconv.Atoi(q.Get("context")); err == nil && v >= 1 && v <= 50 { ctx = v }
	absProject, _ := filepath.Abs(projectPath); cleanFile := filepath.Clean(filePath)
	if strings.HasPrefix(cleanFile, "..") || filepath.IsAbs(cleanFile) { writeError(w, http.StatusBadRequest, "非法文件路径"); return }
	absPath := filepath.Join(absProject, cleanFile)
	content, err := os.ReadFile(absPath)
	if err != nil { writeError(w, http.StatusNotFound, "无法读取文件: "+err.Error()); return }
	lines := strings.Split(string(content), "\n")
	if line <= 0 { line = 1 }
	start := line - ctx; if start < 0 { start = 0 }
	end := line + ctx + 1; if end > len(lines) { end = len(lines) }
	type LineEntry struct { Num int `json:"num"`; Text string `json:"text"`; Focus bool `json:"focus"` }
	entries := make([]LineEntry, 0, end-start)
	for i := start; i < end; i++ { entries = append(entries, LineEntry{Num: i + 1, Text: lines[i], Focus: i+1 == line}) }
	writeJSON(w, http.StatusOK, map[string]any{"project": absProject, "file": filePath, "line": line, "entries": entries})
}

func (r *Router) handleFsList(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	requestedPath := req.URL.Query().Get("path")
	if requestedPath == "" { writeError(w, http.StatusBadRequest, "path required"); return }
	absPath, _ := filepath.Abs(requestedPath)
	info, err := os.Stat(absPath)
	if err != nil { writeError(w, http.StatusNotFound, "目录不存在"); return }
	if !info.IsDir() { writeError(w, http.StatusBadRequest, "不是目录"); return }
	entries, err := os.ReadDir(absPath)
	if err != nil { writeError(w, http.StatusInternalServerError, "无法读取目录"); return }
	items := make([]FsEntry, 0, len(entries))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") { continue }
		lower := strings.ToLower(e.Name())
		if lower == "node_modules" || lower == "dist" || lower == "build" || lower == ".next" || lower == "coverage" || lower == "vendor" || lower == "__pycache__" || lower == "target" { continue }
		entryPath := filepath.Join(absPath, e.Name())
		entry := FsEntry{Name: e.Name(), Path: entryPath, IsDir: e.IsDir()}
		if !e.IsDir() { if fi, err := os.Stat(entryPath); err == nil { entry.Size = fi.Size(); entry.ModTime = fi.ModTime().Format(time.RFC3339) } }
		items = append(items, entry)
	}
	sort.Slice(items, func(i, j int) bool { if items[i].IsDir != items[j].IsDir { return items[i].IsDir }; return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name) })
	parent := filepath.Dir(absPath); if parent == absPath { parent = "" }
	writeJSON(w, http.StatusOK, FsListResponse{Path: absPath, Parent: parent, Entries: items})
}

func (r *Router) handleFsCwd(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	cwd, err := os.Getwd(); if err != nil { writeError(w, http.StatusInternalServerError, "无法获取当前目录"); return }
	writeJSON(w, http.StatusOK, map[string]string{"cwd": cwd})
}

func (r *Router) handleFsRoots(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	roots := make([]FsEntry, 0)
	if runtime.GOOS == "windows" {
		for _, drive := range "CDEFGHIJKLMNOPQRSTUVWXYZ" {
			dp := string(drive) + ":\\"
			if _, err := os.Stat(dp); err == nil {
				roots = append(roots, FsEntry{Name: string(drive) + ":", Path: dp, IsDir: true})
			}
		}
	} else {
		// Linux/macOS: show root and common mount points
		roots = append(roots, FsEntry{Name: "/", Path: "/", IsDir: true})
		if home, err := os.UserHomeDir(); err == nil {
			roots = append(roots, FsEntry{Name: "Home", Path: home, IsDir: true})
		}
		for _, mp := range []string{"/home", "/Volumes", "/mnt", "/media"} {
			if info, err := os.Stat(mp); err == nil && info.IsDir() {
				roots = append(roots, FsEntry{Name: mp, Path: mp, IsDir: true})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"roots": roots})
}

func (r *Router) handleFsCommonPaths(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	common := make([]FsEntry, 0)
	if cwd, err := os.Getwd(); err == nil { common = append(common, FsEntry{Name: "当前工作目录", Path: cwd, IsDir: true}) }
	if home, err := os.UserHomeDir(); err == nil {
		common = append(common, FsEntry{Name: "用户目录", Path: home, IsDir: true})
		for _, sub := range []string{"Downloads", "Desktop", "Documents"} {
			sp := filepath.Join(home, sub); if info, err := os.Stat(sp); err == nil && info.IsDir() { common = append(common, FsEntry{Name: sub, Path: sp, IsDir: true}) }
		}
	}
	// Platform-specific common paths
	if runtime.GOOS == "windows" {
		for _, dir := range []string{"D:\\Projects", "D:\\Code", "D:\\Workspace", "D:\\Downloads"} {
			if info, err := os.Stat(dir); err == nil && info.IsDir() { common = append(common, FsEntry{Name: filepath.Base(dir), Path: dir, IsDir: true}) }
		}
	} else {
		for _, dir := range []string{"/opt", "/var/www", "/srv"} {
			if info, err := os.Stat(dir); err == nil && info.IsDir() { common = append(common, FsEntry{Name: filepath.Base(dir), Path: dir, IsDir: true}) }
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"common": common})
}

func (r *Router) handleFsLocate(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	name := req.URL.Query().Get("name"); if name == "" { writeError(w, http.StatusBadRequest, "name required"); return }
	candidates := make([]string, 0)
	if cwd, err := os.Getwd(); err == nil { candidates = append(candidates, cwd) }
	if home, err := os.UserHomeDir(); err == nil {
		for _, sub := range []string{"Downloads", "Desktop", "Documents", "projects", "Projects", "code"} { candidates = append(candidates, filepath.Join(home, sub)) }
	}
	if runtime.GOOS == "windows" {
		for _, drive := range []string{"C:", "D:", "E:"} {
			for _, sub := range []string{"Downloads", "Projects", "Code", "Workspace"} { candidates = append(candidates, drive+"\\"+sub) }
		}
	} else {
		for _, dir := range []string{"/opt", "/var/www", "/srv"} {
			candidates = append(candidates, dir)
		}
	}
	for _, candidate := range candidates {
		entries, err := os.ReadDir(candidate); if err != nil { continue }
		for _, e := range entries {
			if e.IsDir() && e.Name() == name && isProjectDir(filepath.Join(candidate, name)) {
				writeJSON(w, http.StatusOK, map[string]string{"path": filepath.Join(candidate, name)}); return
			}
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "未找到匹配的项目目录: " + name})
}

func isProjectDir(dir string) bool {
	for _, f := range []string{"package.json", "go.mod", "pom.xml", "Cargo.toml", "src", "app", "pages"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil { return true }
	}
	return false
}

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"quality-inspect/internal/models"
	"quality-inspect/internal/rules"
	"quality-inspect/internal/store"
)

// scanHandle 记录一次正在运行的扫描任务的句柄，用于外部触发取消
type scanHandle struct {
	scanID    string
	cancel    context.CancelFunc
	startedAt time.Time
}

// Router handles HTTP API routing
type Router struct {
	mux          *http.ServeMux
	scanStore    map[string]*models.ScanResult
	profileStore map[string]*models.CheckProfile
	store        *store.Store
	mu           sync.RWMutex
	progressBus *ProgressBus
	activeScans map[string]*scanHandle
	scansMu     sync.Mutex
	production  bool // true when serving frontend (same-origin, no open CORS needed)
}

// NewRouter creates a new API router backed by SQLite store.
func NewRouter(s *store.Store) *Router {
	r := &Router{
		mux:          http.NewServeMux(),
		scanStore:    make(map[string]*models.ScanResult),
		profileStore: make(map[string]*models.CheckProfile),
		store:        s,
		progressBus:  NewProgressBus(),
		activeScans:  make(map[string]*scanHandle),
	}

	if err := s.SeedBuiltinRules(rules.GetBuiltinRules()); err != nil {
		log.Println("[Router] WARN: seed builtin rules:", err)
	}
	// SeedBuiltinRules now uses UPSERT that preserves existing enabled state,
	// so we no longer reset all rules to disabled on each startup.

	r.setupRoutes()
	return r
}

// ============================================================
// ProgressBus
// ============================================================

type ProgressBus struct {
	mu          sync.RWMutex
	subscribers map[chan models.ProgressEvent]bool
}

func NewProgressBus() *ProgressBus {
	return &ProgressBus{subscribers: make(map[chan models.ProgressEvent]bool)}
}

func (pb *ProgressBus) Subscribe() chan models.ProgressEvent {
	ch := make(chan models.ProgressEvent, 200)
	pb.mu.Lock()
	pb.subscribers[ch] = true
	pb.mu.Unlock()
	return ch
}

func (pb *ProgressBus) Unsubscribe(ch chan models.ProgressEvent) {
	pb.mu.Lock()
	if _, ok := pb.subscribers[ch]; ok { delete(pb.subscribers, ch); close(ch) }
	pb.mu.Unlock()
}

func (pb *ProgressBus) Publish(ev models.ProgressEvent) {
	pb.mu.RLock()
	defer pb.mu.RUnlock()
	for ch := range pb.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
}

// ---- Routes ----

func (r *Router) setupRoutes() {
	r.mux.HandleFunc("/api/rules/builtin", r.handleBuiltinRules)
	r.mux.HandleFunc("/api/rules/parse-md", r.handleParseMdRules)
	r.mux.HandleFunc("/api/rules/optimize-md", r.handleOptimizeMdRules)
	r.mux.HandleFunc("/api/rules/custom", r.handleCustomRules)
	r.mux.HandleFunc("/api/rules/custom/", r.handleCustomRuleByID)
	r.mux.HandleFunc("/api/rules/update", r.handleUpdateRule)
	r.mux.HandleFunc("/api/rules/rename-doc", r.handleRenameDoc)
	r.mux.HandleFunc("/api/rules/regenerate-patterns", r.handleRegeneratePatterns)
	r.mux.HandleFunc("/api/config/ai", r.handleAIConfig)
	r.mux.HandleFunc("/api/config/ai/test", r.handleAIConfigTest)
	r.mux.HandleFunc("/api/config/ai/models", r.handleAIConfigModels)
	r.mux.HandleFunc("/api/config/ai/providers", r.handleAIConfigProviders)
	r.mux.HandleFunc("/api/config/ai/provider/", r.handleAIConfigProviderByID)
	r.mux.HandleFunc("/api/scan", r.handleScan)
	r.mux.HandleFunc("/api/scan/ai", r.handleAIScan)
	r.mux.HandleFunc("/api/scan/progress", r.handleScanProgress)
	r.mux.HandleFunc("/api/scan/cancel", r.handleScanCancel)
	r.mux.HandleFunc("/api/scan/record", r.handleScanRecord)
	r.mux.HandleFunc("/api/scan/records", r.handleAllScanRecords)
	r.mux.HandleFunc("/api/project/detect", r.handleDetectProject)
	r.mux.HandleFunc("/api/quality/report", r.handleQualityReport)
	r.mux.HandleFunc("/api/quality/improvements", r.handleImprovements)
	r.mux.HandleFunc("/api/history", r.handleHistory)
	r.mux.HandleFunc("/api/report/export", r.handleExportReport)
	r.mux.HandleFunc("/api/profiles", r.handleProfiles)
	r.mux.HandleFunc("/api/profiles/", r.handleProfileByID)
	r.mux.HandleFunc("/api/fs/list", r.handleFsList)
	r.mux.HandleFunc("/api/fs/read", r.handleFsRead)
	r.mux.HandleFunc("/api/fs/cwd", r.handleFsCwd)
	r.mux.HandleFunc("/api/fs/roots", r.handleFsRoots)
	r.mux.HandleFunc("/api/fs/locate", r.handleFsLocate)
	r.mux.HandleFunc("/api/fs/common", r.handleFsCommonPaths)
	r.mux.HandleFunc("/api/db/reset", r.handleDBReset)
}

// SetProduction configures the router for production (same-origin) mode.
// In production, CORS is restricted to localhost only; in dev mode, it allows all origins.
func (r *Router) SetProduction(v bool) { r.production = v }

// ServeHTTP with panic recovery and CORS
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[PANIC] %s %s: %v", req.Method, req.URL.Path, rec)
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("服务器内部错误: %v", rec))
		}
	}()

	// CORS: in production (serve mode) restrict to localhost; in dev allow all for convenience.
	if r.production {
		origin := req.Header.Get("Origin")
		if origin == "" ||
			strings.HasPrefix(origin, "http://127.0.0.1") ||
			strings.HasPrefix(origin, "http://localhost") ||
			strings.HasPrefix(origin, "tauri://localhost") ||
			strings.HasPrefix(origin, "http://tauri.localhost") {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}
	} else {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
	w.Header().Set("Access-Control-Max-Age", "86400")

	if req.Method == "OPTIONS" { w.WriteHeader(http.StatusNoContent); return }
	r.mux.ServeHTTP(w, req)
}

// ---- Helpers ----

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if data != nil { json.NewEncoder(w).Encode(data) }
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func readJSON(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

// ---- Utilities ----

var idMu sync.Mutex
var idCounter int

func generateID() string {
	idMu.Lock(); defer idMu.Unlock()
	idCounter++
	return fmt.Sprintf("scan-%d-%d", time.Now().UnixMilli(), idCounter)
}

func sanitizeFilename(name string) string {
	safeName := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' { return r }
		return '-'
	}, name)
	safeName = regexp.MustCompile(`-+`).ReplaceAllString(safeName, "-")
	safeName = strings.Trim(safeName, "-")
	if safeName == "" { safeName = "report" }
	return safeName
}

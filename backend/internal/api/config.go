package api

import (
	"log"
	"net/http"
	"strings"

	"quality-inspect/internal/ai"
	"quality-inspect/internal/models"
)

// ---- AI Config ----

func (r *Router) handleAIConfig(w http.ResponseWriter, req *http.Request) {
	switch req.Method {
	case "GET":
		cfg, err := r.store.GetAIConfig()
		if err != nil { writeError(w, http.StatusInternalServerError, "Failed to load config: "+err.Error()); return }
		if cfg == nil { writeJSON(w, http.StatusOK, models.AIConfig{}); return }
		safe := *cfg
		if len(safe.APIKey) > 8 { safe.APIKey = safe.APIKey[:4] + "****" + safe.APIKey[len(safe.APIKey)-4:] } else if safe.APIKey != "" { safe.APIKey = "****" }
		writeJSON(w, http.StatusOK, safe)
	case "POST":
		var config models.AIConfig
		if err := readJSON(req, &config); err != nil { writeError(w, http.StatusBadRequest, "Invalid config: "+err.Error()); return }
		if strings.Contains(config.APIKey, "****") {
			saved, _ := r.store.GetProviderConfig(config.Provider)
			if saved == nil { saved, _ = r.store.GetAIConfig() }
			if saved != nil && saved.APIKey != "" { config.APIKey = saved.APIKey }
		}
		if config.Provider == "" { config.Provider = "custom" }
		if err := r.store.SaveProviderConfig(config.Provider, config); err != nil { writeError(w, http.StatusInternalServerError, "Failed: "+err.Error()); return }
		_ = r.store.SaveAIConfig(config)
		safe := config
		if len(safe.APIKey) > 8 { safe.APIKey = safe.APIKey[:4] + "****" + safe.APIKey[len(safe.APIKey)-4:] }
		writeJSON(w, http.StatusOK, safe)
	default: writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (r *Router) handleAIConfigProviders(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	if err := r.store.MigrateLegacyAIConfig(); err != nil { log.Println("[AIConfig] migrate legacy:", err) }
	configs, err := r.store.GetAllProviderConfigs()
	if err != nil { writeError(w, http.StatusInternalServerError, "Failed: "+err.Error()); return }
	if configs == nil { configs = make(map[string]*models.AIConfig) }
	writeJSON(w, http.StatusOK, map[string]any{"providers": configs})
}

func (r *Router) handleAIConfigProviderByID(w http.ResponseWriter, req *http.Request) {
	if req.Method != "DELETE" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	name := strings.TrimSpace(strings.TrimPrefix(req.URL.Path, "/api/config/ai/provider/"))
	if name == "" { writeError(w, http.StatusBadRequest, "Provider name required"); return }
	rows, err := r.store.DeleteProviderConfig(name)
	if err != nil { writeError(w, http.StatusInternalServerError, "Failed: "+err.Error()); return }
	if rows == 0 { writeError(w, http.StatusNotFound, "Provider not found: "+name); return }
	writeJSON(w, http.StatusOK, map[string]any{"message": "Provider deleted: " + name, "provider": name})
}

func (r *Router) handleAIConfigTest(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	var config models.AIConfig
	if err := readJSON(req, &config); err != nil { writeError(w, http.StatusBadRequest, "Invalid: "+err.Error()); return }
	if strings.Contains(config.APIKey, "****") {
		saved, _ := r.store.GetProviderConfig(config.Provider)
		if saved == nil { saved, _ = r.store.GetAIConfig() }
		if saved != nil && saved.APIKey != "" { config.APIKey = saved.APIKey } else { writeError(w, http.StatusBadRequest, "API Key 未保存，请重新输入"); return }
	}
	if config.Provider == "" { config.Provider = "custom" }
	if msg := detectAnthropicEndpoint(config.Endpoint); msg != "" { writeError(w, http.StatusBadRequest, msg); return }
	svc := ai.NewService(config)
	if err := svc.TestConnection(); err != nil { writeError(w, http.StatusBadGateway, "连接失败: "+err.Error()); return }
	writeJSON(w, http.StatusOK, map[string]string{"message": "连接成功", "model": config.Model})
}

func (r *Router) handleAIConfigModels(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" && req.Method != "POST" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	var config models.AIConfig
	if err := readJSON(req, &config); err != nil { writeError(w, http.StatusBadRequest, "Invalid: "+err.Error()); return }
	if strings.Contains(config.APIKey, "****") {
		saved, _ := r.store.GetProviderConfig(config.Provider)
		if saved == nil { saved, _ = r.store.GetAIConfig() }
		if saved != nil && saved.APIKey != "" { config.APIKey = saved.APIKey } else { writeError(w, http.StatusBadRequest, "API Key 未保存，请先保存"); return }
	}
	if msg := detectAnthropicEndpoint(config.Endpoint); msg != "" { writeError(w, http.StatusBadRequest, msg); return }
	svc := ai.NewService(config)
	models, err := svc.ListModels()
	if err != nil { writeError(w, http.StatusBadGateway, "拉取失败: "+err.Error()); return }
	writeJSON(w, http.StatusOK, map[string]any{"models": models, "endpoint": config.Endpoint})
}

func detectAnthropicEndpoint(endpoint string) string {
	lower := strings.ToLower(endpoint)
	if strings.Contains(lower, "/anthropic") { return "该 endpoint 看起来是 Anthropic 协议，请改用基础端点，例如 https://api.deepseek.com" }
	if strings.Contains(lower, "/v1/messages") { return "该 endpoint 路径 /v1/messages 是 Anthropic 协议，请改用供应商的 OpenAI 兼容端点" }
	return ""
}

// ---- DB ----

func (r *Router) handleRenameDoc(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	var body struct { OldName string `json:"oldName"`; NewName string `json:"newName"` }
	if err := readJSON(req, &body); err != nil { writeError(w, http.StatusBadRequest, "Invalid: "+err.Error()); return }
	if body.OldName == "" || body.NewName == "" { writeError(w, http.StatusBadRequest, "oldName and newName required"); return }
	updated, err := r.store.RenameDoc(body.OldName, body.NewName)
	if err != nil { writeError(w, http.StatusInternalServerError, "Failed: "+err.Error()); return }
	writeJSON(w, http.StatusOK, map[string]any{"message": "ok", "updated": updated})
}

func (r *Router) handleDBReset(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	if err := r.store.Reset(); err != nil { writeError(w, http.StatusInternalServerError, "Failed: "+err.Error()); return }
	writeJSON(w, http.StatusOK, map[string]string{"message": "数据库已重置为初始状态"})
}

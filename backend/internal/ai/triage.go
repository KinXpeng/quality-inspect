package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"

	"quality-inspect/internal/models"
)

// ListModels fetches the list of available models from the AI provider (OpenAI /v1/models).
func (s *Service) ListModels() ([]string, error) {
	modelsURL := buildModelsURL(s.config.Endpoint, s.config.UseFullPath)
	if modelsURL == "" {
		return nil, fmt.Errorf("endpoint 未配置")
	}

	httpReq, err := http.NewRequest("GET", modelsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+s.config.APIKey)
	httpReq.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("拉取模型列表失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 300 {
			snippet = snippet[:300] + "..."
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return nil, fmt.Errorf("API 鉴权失败（HTTP 401）：API Key 无效或已过期")
		case http.StatusNotFound:
			return nil, fmt.Errorf("API 路径无效（HTTP 404）：当前 endpoint 不支持 /models 列表接口，请手动输入模型名")
		default:
			return nil, fmt.Errorf("API 错误（HTTP %d）：%s", resp.StatusCode, snippet)
		}
	}

	var listResp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Object string `json:"object"`
	}
	if err := json.Unmarshal(body, &listResp); err != nil {
		return nil, fmt.Errorf("解析模型列表失败: %w", err)
	}

	ids := make([]string, 0, len(listResp.Data))
	for _, m := range listResp.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// ============================================================
// Triage
// ============================================================

// BatchTriage sends file summaries to AI in ONE call and returns which files
// are most likely to have REAL issues.
func (s *Service) BatchTriage(ctx context.Context, summaries []FileSummaryInput, maxFiles int) ([]TriageFileResult, error) {
	if len(summaries) == 0 {
		return nil, nil
	}

	prompt := buildTriagePrompt(summaries, maxFiles)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: "You are a code quality triage expert. Output ONLY valid JSON, no markdown wrapping."},
			{Role: "user", Content: prompt},
		},
		MaxTokens: 0,
	}

	raw, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		return nil, err
	}

	var resp triageResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		cleaned := extractJSONFromMarkdown(raw)
		if err2 := json.Unmarshal([]byte(cleaned), &resp); err2 != nil {
			log.Printf("[AI TRIAGE] parse failed, raw(len=%d): %s", len(raw), truncate(raw, 300))
			return nil, fmt.Errorf("parse triage response: %w", err)
		}
	}

	sort.Slice(resp.Files, func(i, j int) bool {
		return resp.Files[i].Priority < resp.Files[j].Priority
	})

	log.Printf("[AI TRIAGE] AI recommended %d files for deep analysis (from %d candidates)", len(resp.Files), len(summaries))
	return resp.Files, nil
}

// TriageWithRules sends ALL file paths + ALL rule definitions to AI in ONE call
// and returns which files are worth deep analysis.
func (s *Service) TriageWithRules(
	ctx context.Context,
	filePaths []string,
	rules []models.CheckRule,
	maxFiles int,
) ([]TriageFileResult, error) {
	if len(filePaths) == 0 || len(rules) == 0 {
		return nil, nil
	}

	prompt := buildTriageWithRulesPrompt(filePaths, rules, maxFiles)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: "你是代码质量审查调度专家。根据规则描述智能判断哪些文件需要深度分析。只输出 JSON，不要 markdown 包裹。"},
			{Role: "user", Content: prompt},
		},
		MaxTokens: 0,
	}

	raw, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		return nil, err
	}

	var resp triageResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		cleaned := extractJSONFromMarkdown(raw)
		if err2 := json.Unmarshal([]byte(cleaned), &resp); err2 != nil {
			log.Printf("[AI TRIAGE] parse failed, raw(len=%d): %s", len(raw), truncate(raw, 300))
			return nil, fmt.Errorf("parse triage response: %w", err)
		}
	}

	sort.Slice(resp.Files, func(i, j int) bool {
		return resp.Files[i].Priority < resp.Files[j].Priority
	})

	log.Printf("[AI TRIAGE] AI recommended %d files for deep analysis (from %d candidates, %d rules)",
		len(resp.Files), len(filePaths), len(rules))
	return resp.Files, nil
}

// ============================================================
// Section-based analysis
// ============================================================

// AnalyzeSections sends code + rules to AI for focused violation analysis.
func (s *Service) AnalyzeSections(
	ctx context.Context,
	systemPrompt string,
	filePath string,
	language string,
	sections []CodeSection,
	matchedRules []models.CheckRule,
) ([]AIViolation, error) {
	if len(sections) == 0 {
		return nil, nil
	}

	focusedSystem := buildFocusedSystemPrompt(matchedRules)
	userPrompt := buildSectionsPrompt(filePath, language, sections)

	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: focusedSystem},
			{Role: "user", Content: userPrompt},
		},
		MaxTokens: 0,
	}

	body, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		return nil, err
	}
	return parseAIResponse(body)
}

package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"quality-inspect/internal/models"
)

// ServiceVersion is bumped on every behavior change to the AI service.
const ServiceVersion = "v8-2026-07-23"

// NewService creates a new AI service with the given config.
func NewService(config models.AIConfig) *Service {
	log.Printf("[AI] Service %s initialized: model=%s endpoint=%s http_client_timeout=0s (context-driven)",
		ServiceVersion, config.Model, config.Endpoint)
	return &Service{
		config: config,
		client: &http.Client{
			Transport: &http.Transport{
				DialContext: (&net.Dialer{
					Timeout:   10 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: 180 * time.Second,
				IdleConnTimeout:       90 * time.Second,
			},
		},
	}
}

// ============================================================
// Circuit breaker
// ============================================================

// CircuitOpen returns true if the circuit breaker is tripped.
func (s *Service) CircuitOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.circuitOpen {
		return false
	}
	if time.Since(s.circuitOpenedAt) > 30*time.Second {
		s.circuitOpen = false
		s.consecutiveFailures = 0
		return false
	}
	return true
}

func (s *Service) recordSuccess() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.consecutiveFailures = 0
	s.circuitOpen = false
}

func (s *Service) recordFailure() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.consecutiveFailures++
	if s.consecutiveFailures >= 3 {
		s.circuitOpen = true
		s.circuitOpenedAt = time.Now()
	}
}

// ============================================================
// Public API — basic operations
// ============================================================

// TestConnection validates the AI config by sending a simple request.
func (s *Service) TestConnection() error {
	req := chatRequest{
		Model:     s.config.Model,
		Messages:  []chatMessage{{Role: "user", Content: "Hi"}},
		MaxTokens: 5,
	}
	_, err := s.callAPI(req)
	return err
}

// GetConfig returns the current config.
func (s *Service) GetConfig() models.AIConfig {
	return s.config
}

// CallAPI is a public wrapper for the internal callAPI method.
func (s *Service) CallAPI(req chatRequest) (string, error) {
	return s.callAPI(req)
}

// ============================================================
// Public API — code analysis
// ============================================================

// AnalyzeWithRules sends code + rules to AI and returns structured violations.
func (s *Service) AnalyzeWithRules(
	filePath string, language string, code string, rules []models.CheckRule, maxLines int,
) ([]AIViolation, error) {
	if len(code) > maxLines*200 {
		code = code[:maxLines*200]
	}

	prompt := buildAnalysisPrompt(filePath, language, code, rules)

	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{
				Role: "system",
				Content: `You are a professional code quality reviewer. Analyze code against specific rules.
For each violation, return precise, actionable feedback.
IMPORTANT: Only report REAL violations — do NOT guess or invent issues.
If the code follows a rule correctly, do not report it.`,
			},
			{Role: "user", Content: prompt},
		},
		MaxTokens: 0,
	}

	body, err := s.callAPI(req)
	if err != nil {
		return nil, err
	}

	return parseAIResponse(body)
}

// AnalyzeWithSystemPrompt uses a pre-built system prompt to analyze a file.
func (s *Service) AnalyzeWithSystemPrompt(
	ctx context.Context,
	systemPrompt string, filePath string, language string, code string,
	resultCh chan<- []AIViolation,
) {
	userPrompt := BuildUserPrompt(filePath, language, code)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		MaxTokens: 0,
	}
	body, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		log.Printf("[AI FAST] AI call failed for %s: %v", filePath, err)
		resultCh <- nil
		return
	}
	violations, err := parseAIResponse(body)
	if err != nil {
		log.Printf("[AI FAST] parse failed for %s: %v", filePath, err)
		resultCh <- nil
		return
	}
	resultCh <- violations
}

// AnalyzeFast is the synchronous version of AnalyzeWithSystemPrompt.
func (s *Service) AnalyzeFast(
	ctx context.Context,
	systemPrompt string, filePath string, language string, code string,
) ([]AIViolation, error) {
	userPrompt := BuildUserPrompt(filePath, language, code)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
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

// AnalyzeWithRulesCtx is AnalyzeWithRules with context support for timeout/cancellation.
func (s *Service) AnalyzeWithRulesCtx(
	ctx context.Context,
	filePath string, language string, code string, rules []models.CheckRule, maxLines int,
) ([]AIViolation, error) {
	type result struct {
		violations []AIViolation
		err        error
	}
	resCh := make(chan result, 1)
	go func() {
		v, err := s.AnalyzeWithRules(filePath, language, code, rules, maxLines)
		resCh <- result{v, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-resCh:
		return r.violations, r.err
	}
}

// ============================================================
// Core HTTP calling
// ============================================================

func (s *Service) callAPI(req chatRequest) (string, error) {
	return s.callAPIWithContext(context.Background(), req)
}

// callAPIWithContext performs the HTTP request with retry, circuit breaker, and diagnostics.
func (s *Service) callAPIWithContext(ctx context.Context, req chatRequest) (string, error) {
	if s.CircuitOpen() {
		return "", fmt.Errorf("AI 服务已熔断（连续 3 次调用失败），30 秒内跳过所有 AI 请求")
	}

	data, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	endpoint := buildChatURL(s.config.Endpoint, s.config.UseFullPath)
	if endpoint == "" {
		return "", fmt.Errorf("endpoint 未配置")
	}

	maxRetries := 2
	backoffs := []time.Duration{2 * time.Second, 4 * time.Second}
	consecutiveReadErrors := 0
	var lastErr error

	for attempt := 0; attempt <= maxRetries; attempt++ {
		attemptStart := time.Now()

		httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(data))
		if err != nil {
			return "", fmt.Errorf("create request: %w", err)
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+s.config.APIKey)

		log.Printf("[AI] attempt %d/%d start: model=%s endpoint=%s", attempt+1, maxRetries+1, s.config.Model, endpoint)
		resp, err := s.client.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("API request failed: %w", err)
			s.recordFailure()
			if attempt < maxRetries {
				wait := backoffs[attempt]
				log.Printf("[AI] request error (attempt %d/%d, took %v), retrying in %v: %v",
					attempt+1, maxRetries+1, time.Since(attemptStart), wait, err)
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(wait):
				}
				continue
			}
			return "", lastErr
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		readDur := time.Since(attemptStart)
		if err != nil {
			lastErr = fmt.Errorf("read response: %w", err)
			s.recordFailure()
			consecutiveReadErrors++
			if attempt < maxRetries {
				wait := backoffs[attempt]
				log.Printf("[AI] read error (attempt %d/%d, read took %v), retrying in %v: %v",
					attempt+1, maxRetries+1, readDur, wait, err)
				if readDur > 25*time.Second && readDur < 35*time.Second {
					log.Printf("[AI] 提示：每次 read 都恰好 ~30s 失败，说明你跑的是旧二进制。请 `go build` 重新编译后端。")
				}
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(wait):
				}
				continue
			}
			if consecutiveReadErrors >= 3 {
				return "", fmt.Errorf("read response: %w（连续 %d 次读取响应都失败，AI provider 响应过慢；建议：1) 换用更快的模型 2) 换用其他 AI 提供商 3) 减少 MD 文档大小）",
					err, consecutiveReadErrors)
			}
			return "", lastErr
		}
		consecutiveReadErrors = 0

		// Success
		if resp.StatusCode == http.StatusOK {
			s.recordSuccess()
			var chatResp chatResponse
			if err := json.Unmarshal(body, &chatResp); err != nil {
				return extractStreamContent(body), nil
			}
			if len(chatResp.Choices) == 0 {
				log.Printf("[AI] empty choices in response, returning empty")
				return "", nil
			}
			content := chatResp.Choices[0].Message.Content
			if strings.TrimSpace(content) == "" && strings.TrimSpace(chatResp.Choices[0].Message.ReasoningContent) != "" {
				log.Printf("[AI] content empty; falling back to reasoning_content (len=%d)", len(chatResp.Choices[0].Message.ReasoningContent))
				content = chatResp.Choices[0].Message.ReasoningContent
			}
			return content, nil
		}

		// Retryable status codes: 429 / 502 / 503 / 504
		if isRetryableStatus(resp.StatusCode) {
			s.recordFailure()
			snippet := strings.TrimSpace(string(body))
			if len(snippet) > 200 {
				snippet = snippet[:200] + "..."
			}
			lastErr = fmt.Errorf("API 服务暂时不可用（HTTP %d）：%s", resp.StatusCode, snippet)

			if attempt < maxRetries {
				wait := backoffs[attempt]
				if ra := resp.Header.Get("Retry-After"); ra != "" {
					if secs, err := strconv.Atoi(ra); err == nil && secs > 0 && secs < 60 {
						wait = time.Duration(secs) * time.Second
					}
				}
				log.Printf("[AI] HTTP %d (retryable, attempt %d/%d), retrying in %v: %s",
					resp.StatusCode, attempt+1, maxRetries+1, wait, snippet)
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(wait):
				}
				continue
			}
			log.Printf("[AI] HTTP %d retries exhausted after %d attempts", resp.StatusCode, maxRetries+1)
			return "", lastErr
		}

		// Non-retryable status codes
		s.recordFailure()
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 300 {
			snippet = snippet[:300] + "..."
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return "", fmt.Errorf("API 鉴权失败（HTTP 401）：API Key 无效或已过期。请到供应商平台确认 Key 状态")
		case http.StatusForbidden:
			return "", fmt.Errorf("API 拒绝访问（HTTP 403）：可能是余额不足或权限受限")
		case http.StatusNotFound:
			return "", fmt.Errorf("API 地址无效（HTTP 404）：请检查 endpoint 路径。请求地址：%s", endpoint)
		case http.StatusInternalServerError:
			return "", fmt.Errorf("AI 服务内部错误（HTTP 500）：模型服务异常，已跳过。响应片段：%s", snippet)
		default:
			return "", fmt.Errorf("API 错误（HTTP %d）：%s", resp.StatusCode, snippet)
		}
	}

	return "", lastErr
}

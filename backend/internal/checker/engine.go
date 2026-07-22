package checker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"quality-inspect/internal/models"
)

// ProgressEvent 描述扫描过程中的一个进度点
type ProgressEvent struct {
	Type           string `json:"type"`           // phase | file | rule | issue | done
	Phase          string `json:"phase,omitempty"`
	File           string `json:"file,omitempty"`
	Current        int    `json:"current"`
	Total          int    `json:"total"`
	RuleID         string `json:"ruleId,omitempty"`
	IssuesFound    int    `json:"issuesFound,omitempty"`
	RulesApplied   int    `json:"rulesApplied,omitempty"`
	SkippedReason  string `json:"skippedReason,omitempty"`
	Message        string `json:"message,omitempty"`
	Timestamp      int64  `json:"timestamp"`
}

// Engine is the core checking engine
type Engine struct {
	rules      []models.CheckRule
	OnProgress func(ProgressEvent) // optional callback for streaming progress
}

// NewEngine creates a new checking engine with the given rules
func NewEngine(rules []models.CheckRule) *Engine {
	return &Engine{
		rules: rules,
	}
}

// GetRules returns the engine's rules
func (e *Engine) GetRules() []models.CheckRule {
	return e.rules
}

// emitProgress invokes the progress callback if set (non-blocking)
func (e *Engine) emitProgress(ev ProgressEvent) {
	if e.OnProgress == nil {
		return
	}
	if ev.Timestamp == 0 {
		ev.Timestamp = time.Now().UnixMilli()
	}
	defer func() { _ = recover() }()
	e.OnProgress(ev)
}

// CheckFileResult holds the result of checking a single file
type CheckFileResult struct {
	Issues       []models.ScanIssue
	RulesApplied int
	RulesSkipped int
	FileReport   models.FileReport
}

// Safety limits to prevent catastrophic over-matching from broad patterns
const (
	// MaxMatchesPerRulePerFile: if a single rule matches more than this many lines
	// in a single file, it is considered too broad and skipped for that file.
	MaxMatchesPerRulePerFile = 50
	// MaxIssuesPerFile: total issues cap for a single file. Stops scanning if exceeded.
	MaxIssuesPerFile = 200
	// MaxTotalIssues: global cap across all files to prevent runaway scans.
	MaxTotalIssues = 10000
)

// CheckFile runs all applicable rules against a single file.
// issueOffset is the global issue counter to ensure unique IDs across files.
func (e *Engine) CheckFile(basePath, filePath string, rules []models.CheckRule, issueOffset int) CheckFileResult {
	result := CheckFileResult{
		Issues: make([]models.ScanIssue, 0),
		FileReport: models.FileReport{
			Path:       filePath,
			BySeverity: map[models.Severity]int{},
		},
	}

	fullPath := filepath.Join(basePath, filePath)
	content, err := os.ReadFile(fullPath)
	if err != nil {
		result.FileReport.Error = err.Error()
		return result
	}

	lines := strings.Split(string(content), "\n")
	ext := filepath.Ext(filePath)
	issueCounter := issueOffset

	for _, rule := range rules {
		// 注：rule.Enabled 的检查已由调用方（handleScan）做完了
		// 这里不再二次过滤 — 调用方传进来的 rules 就是该跑的规则

		// Check if rule applies to this file's extension
		if !matchesFilePattern(ext, rule.Files) {
			result.RulesSkipped++
			continue
		}

		result.RulesApplied++

		// Reject empty patterns immediately — an empty regex matches every position
		// in every string, which would cause catastrophic false positives.
		if rule.Pattern == "" {
			result.FileReport.SkippedRules = append(result.FileReport.SkippedRules,
				fmt.Sprintf("%s (正则表达式为空 — MD 文档未正确解析出匹配模式，请检查 MD 格式)", rule.ID))
			result.RulesSkipped++
			result.RulesApplied--
			continue
		}

		// Compile the rule's regex pattern
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			result.FileReport.SkippedRules = append(result.FileReport.SkippedRules,
				fmt.Sprintf("%s (正则编译失败: %s)", rule.ID, rule.Pattern))
			result.RulesSkipped++
			result.RulesApplied--
			continue
		}

		// Count matches for this rule to detect over-broad patterns
		ruleMatchCount := 0

		for lineNum, line := range lines {
			loc := re.FindStringIndex(line)
			if loc == nil {
				continue
			}

			ruleMatchCount++
			if ruleMatchCount > MaxMatchesPerRulePerFile {
				// Rule matches too broadly in this file — abort scanning with this rule
				// for this file, and remove its already-counted issues to keep results clean.
				result.RulesSkipped++
				result.RulesApplied--
				// Remove the issues already added for this rule (keep only the first
				// MaxMatchesPerRulePerFile as a sample, drop the rest).
				excessStart := len(result.Issues) - MaxMatchesPerRulePerFile
				if excessStart > 0 {
					result.Issues = result.Issues[:excessStart]
				}
				// Adjust file-level stats
				result.FileReport.IssuesFound = len(result.Issues)
				for _, s := range []models.Severity{models.SeverityError, models.SeverityWarning, models.SeverityInfo, models.SeverityHint} {
					result.FileReport.BySeverity[s] = 0
				}
				for _, iss := range result.Issues {
					result.FileReport.BySeverity[iss.Severity]++
				}
				result.FileReport.SkippedRules = append(result.FileReport.SkippedRules,
					fmt.Sprintf("%s (匹配过多: 超过 %d 处匹配，疑似正则过于宽泛，pattern=%s)",
						rule.ID, MaxMatchesPerRulePerFile, rule.Pattern))
				break
			}

			issueCounter++

			// Build the snippet (trimmed)
			snippet := strings.TrimSpace(line)
			if len(snippet) > 200 {
				snippet = snippet[:200] + "..."
			}

			// Build the message
			msg := rule.Message

			issue := models.ScanIssue{
				ID:         fmt.Sprintf("ISSUE-%d", issueCounter),
				RuleID:     rule.ID,
				RuleName:   rule.Name,
				Category:   rule.Category,
				Severity:   rule.Severity,
				File:       filePath,
				Line:       lineNum + 1,
				Column:     loc[0] + 1,
				Message:    msg,
				Snippet:    snippet,
				Suggestion: rule.Suggestion,
			}

			result.Issues = append(result.Issues, issue)
			result.FileReport.IssuesFound++
			result.FileReport.BySeverity[rule.Severity]++

			// Stop scanning file if total issues cap is reached
			if len(result.Issues) >= MaxIssuesPerFile {
				break
			}
		}

		// If file cap reached, stop processing remaining rules
		if len(result.Issues) >= MaxIssuesPerFile {
			result.FileReport.SkippedRules = append(result.FileReport.SkippedRules,
				fmt.Sprintf("文件问题数已达上限 %d，停止扫描后续规则", MaxIssuesPerFile))
			break
		}
	}

	return result
}

// RunChecks runs all rules against all files and returns issues plus file-level reports
func (e *Engine) RunChecks(basePath string, files []string, rules []models.CheckRule) ([]models.ScanIssue, []models.FileReport) {
	allIssues := make([]models.ScanIssue, 0)
	fileReports := make([]models.FileReport, 0, len(files))

	issueOffset := 0
	total := len(files)

	e.emitProgress(ProgressEvent{Type: "phase", Phase: "regex", Message: fmt.Sprintf("开始正则扫描 %d 个文件", total), Current: 0, Total: total})

	for idx, file := range files {
		result := e.CheckFile(basePath, file, rules, issueOffset)
		allIssues = append(allIssues, result.Issues...)
		issueOffset += len(result.Issues)

		fileReports = append(fileReports, result.FileReport)

		e.emitProgress(ProgressEvent{
			Type:        "file",
			File:        file,
			Current:     idx + 1,
			Total:       total,
			IssuesFound: result.FileReport.IssuesFound,
		})

		// Global cap to prevent runaway scans
		if len(allIssues) >= MaxTotalIssues {
			e.emitProgress(ProgressEvent{Type: "done", Phase: "regex", Message: "达到全局问题上限 10000，停止扫描", Current: total, Total: total})
			break
		}
	}

	e.emitProgress(ProgressEvent{Type: "done", Phase: "regex", Message: fmt.Sprintf("正则扫描完成，发现 %d 个问题", len(allIssues)), Current: total, Total: total})
	return allIssues, fileReports
}

// matchesFilePattern checks if a file extension matches any of the rule's file patterns
func matchesFilePattern(ext string, patterns []string) bool {
	if len(patterns) == 0 {
		return true // If no patterns specified, apply to all files
	}

	extLower := strings.ToLower(ext)

	for _, pattern := range patterns {
		patternLower := strings.ToLower(strings.TrimSpace(pattern))

		// Handle glob patterns like "*.tsx" or "*.js"
		if strings.HasPrefix(patternLower, "*.") {
			patExt := patternLower[1:] // ".tsx"
			if extLower == patExt {
				return true
			}
		} else if strings.HasPrefix(patternLower, "*") {
			// General wildcard
			return true
		} else {
			// Exact match
			matched, err := filepath.Match(patternLower, extLower)
			if err == nil && matched {
				return true
			}
		}
	}

	return false
}

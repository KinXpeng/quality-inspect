package checker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"quality-inspect/internal/models"
)

// Engine is the core checking engine
type Engine struct {
	rules []models.CheckRule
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

// CheckFileResult holds the result of checking a single file
type CheckFileResult struct {
	Issues       []models.ScanIssue
	RulesApplied int
	RulesSkipped int
	FileReport   models.FileReport
}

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
		if !rule.Enabled {
			result.RulesSkipped++
			continue
		}

		// Check if rule applies to this file's extension
		if !matchesFilePattern(ext, rule.Files) {
			result.RulesSkipped++
			continue
		}

		result.RulesApplied++

		// Compile the rule's regex pattern
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			result.FileReport.SkippedRules = append(result.FileReport.SkippedRules,
				fmt.Sprintf("%s (正则编译失败: %s)", rule.ID, rule.Pattern))
			continue
		}

		for lineNum, line := range lines {
			loc := re.FindStringIndex(line)
			if loc == nil {
				continue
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
		}
	}

	return result
}

// RunChecks runs all rules against all files and returns issues plus file-level reports
func (e *Engine) RunChecks(basePath string, files []string, rules []models.CheckRule) ([]models.ScanIssue, []models.FileReport) {
	allIssues := make([]models.ScanIssue, 0)
	fileReports := make([]models.FileReport, 0, len(files))

	issueOffset := 0

	for _, file := range files {
		result := e.CheckFile(basePath, file, rules, issueOffset)
		allIssues = append(allIssues, result.Issues...)
		issueOffset += len(result.Issues)

		fileReports = append(fileReports, result.FileReport)
	}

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

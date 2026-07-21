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

// CheckFile runs all applicable rules against a single file
func (e *Engine) CheckFile(basePath, filePath string, rules []models.CheckRule) []models.ScanIssue {
	issues := make([]models.ScanIssue, 0)

	fullPath := filepath.Join(basePath, filePath)
	content, err := os.ReadFile(fullPath)
	if err != nil {
		return issues
	}

	lines := strings.Split(string(content), "\n")
	ext := filepath.Ext(filePath)

	issueCounter := 0

	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}

		// Check if rule applies to this file's extension
		if !matchesFilePattern(ext, rule.Files) {
			continue
		}

		// Compile the rule's regex pattern
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			continue // Skip invalid patterns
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

			// Build the message with template substitution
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

			issues = append(issues, issue)
		}
	}

	return issues
}

// RunChecks runs all rules against all files and returns all issues
func (e *Engine) RunChecks(basePath string, files []string, rules []models.CheckRule) []models.ScanIssue {
	allIssues := make([]models.ScanIssue, 0)

	for _, file := range files {
		fileIssues := e.CheckFile(basePath, file, rules)
		allIssues = append(allIssues, fileIssues...)
	}

	return allIssues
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

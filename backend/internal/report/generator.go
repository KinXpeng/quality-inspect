package report

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"

	"quality-inspect/internal/models"
)

// Generator creates reports in various formats
type Generator struct{}

// NewGenerator creates a new report Generator
func NewGenerator() *Generator {
	return &Generator{}
}

// Generate creates a report in the specified format
func (g *Generator) Generate(scanResult *models.ScanResult, qualityReport *models.QualityReport, format string) ([]byte, string, error) {
	switch strings.ToLower(format) {
	case "html":
		data := g.generateHTML(scanResult, qualityReport)
		return data, "text/html; charset=utf-8", nil
	case "json":
		data, err := g.generateJSON(scanResult, qualityReport)
		return data, "application/json; charset=utf-8", err
	case "markdown", "md":
		data := g.generateMarkdown(scanResult, qualityReport)
		return data, "text/markdown; charset=utf-8", nil
	case "sarif":
		data, err := g.generateSARIF(scanResult)
		return data, "application/json; charset=utf-8", err
	default:
		return nil, "", fmt.Errorf("unsupported format: %s", format)
	}
}

// FileExtension returns the file extension for a format
func FileExtension(format string) string {
	switch strings.ToLower(format) {
	case "html":
		return ".html"
	case "json":
		return ".json"
	case "markdown", "md":
		return ".md"
	case "sarif":
		return ".sarif.json"
	default:
		return ".txt"
	}
}

func (g *Generator) generateHTML(scanResult *models.ScanResult, qualityReport *models.QualityReport) []byte {
	var sb strings.Builder

	sb.WriteString(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>代码质量检查报告</title>
<style>
  * { margin: 0; padding: 0; box-sizing: border-box; }
  body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #f5f5f5; color: #333; padding: 20px; }
  .container { max-width: 1200px; margin: 0 auto; }
  .header { background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); color: white; padding: 30px; border-radius: 12px; margin-bottom: 20px; }
  .header h1 { font-size: 28px; margin-bottom: 10px; }
  .header .meta { opacity: 0.9; font-size: 14px; }
  .score-card { background: white; border-radius: 12px; padding: 24px; margin-bottom: 20px; box-shadow: 0 2px 8px rgba(0,0,0,0.08); }
  .score-row { display: flex; align-items: center; gap: 20px; margin-bottom: 16px; }
  .big-score { font-size: 48px; font-weight: bold; color: #667eea; }
  .grade-badge { display: inline-block; padding: 8px 20px; border-radius: 8px; font-size: 24px; font-weight: bold; color: white; }
  .grade-S { background: #52c41a; }
  .grade-A { background: #1890ff; }
  .grade-B { background: #faad14; }
  .grade-C { background: #fa8c16; }
  .grade-D { background: #f5222d; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); gap: 16px; margin-bottom: 20px; }
  .dim-card { background: white; border-radius: 10px; padding: 20px; box-shadow: 0 2px 8px rgba(0,0,0,0.08); }
  .dim-card h3 { font-size: 16px; margin-bottom: 8px; }
  .dim-score { font-size: 32px; font-weight: bold; color: #667eea; }
  .dim-bar { background: #f0f0f0; border-radius: 4px; height: 8px; margin-top: 8px; }
  .dim-bar-fill { border-radius: 4px; height: 100%; transition: width 0.3s; }
  .summary-row { display: flex; gap: 16px; flex-wrap: wrap; margin-bottom: 20px; }
  .stat-item { background: white; border-radius: 10px; padding: 16px 24px; box-shadow: 0 2px 8px rgba(0,0,0,0.08); flex: 1; min-width: 140px; text-align: center; }
  .stat-value { font-size: 28px; font-weight: bold; color: #667eea; }
  .stat-label { font-size: 13px; color: #888; margin-top: 4px; }
  .issue-table { width: 100%; background: white; border-radius: 10px; overflow: hidden; box-shadow: 0 2px 8px rgba(0,0,0,0.08); }
  .issue-table th { background: #fafafa; padding: 12px 16px; text-align: left; font-size: 13px; color: #888; border-bottom: 2px solid #f0f0f0; }
  .issue-table td { padding: 10px 16px; border-bottom: 1px solid #f5f5f5; font-size: 14px; }
  .sev-tag { display: inline-block; padding: 2px 8px; border-radius: 4px; font-size: 12px; font-weight: 500; }
  .sev-error { background: #fff1f0; color: #f5222d; border: 1px solid #ffa39e; }
  .sev-warning { background: #fff7e6; color: #fa8c16; border: 1px solid #ffd591; }
  .sev-info { background: #e6f7ff; color: #1890ff; border: 1px solid #91d5ff; }
  .sev-hint { background: #f6ffed; color: #52c41a; border: 1px solid #b7eb8f; }
  .file-path { color: #888; font-size: 12px; font-family: monospace; }
  .snippet { background: #f8f8f8; padding: 4px 8px; border-radius: 4px; font-family: monospace; font-size: 12px; max-width: 400px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tech-debt { color: #fa8c16; font-size: 14px; }
  .footer { text-align: center; color: #bbb; font-size: 12px; margin-top: 30px; padding: 20px; }
</style>
</head>
<body>
<div class="container">
`)

	// Header
	sb.WriteString(`<div class="header">`)
	sb.WriteString(fmt.Sprintf(`<h1>代码质量检查报告</h1>`, ))
	sb.WriteString(fmt.Sprintf(`<div class="meta">项目: %s | 扫描时间: %s | 耗时: %dms</div>`,
		html.EscapeString(scanResult.ProjectPath), scanResult.Timestamp, scanResult.Duration))
	sb.WriteString(`</div>`)

	// Score card
	gradeClass := "grade-" + string(qualityReport.Grade)
	sb.WriteString(`<div class="score-card">`)
	sb.WriteString(fmt.Sprintf(`<div class="score-row"><span class="big-score">%.1f</span><span class="grade-badge %s">%s</span></div>`,
		qualityReport.OverallScore, gradeClass, qualityReport.Grade))
	sb.WriteString(fmt.Sprintf(`<div class="tech-debt">技术债务: %.1f 小时</div>`, qualityReport.TechDebtHours))
	sb.WriteString(`</div>`)

	// Summary stats
	sb.WriteString(`<div class="summary-row">`)
	summary := scanResult.Summary
	for _, sev := range []models.Severity{models.SeverityError, models.SeverityWarning, models.SeverityInfo, models.SeverityHint} {
		count := summary.BySeverity[sev]
		if count > 0 {
			sb.WriteString(fmt.Sprintf(`<div class="stat-item"><div class="stat-value">%d</div><div class="stat-label">%s</div></div>`,
				count, severityLabel(sev)))
		}
	}
	sb.WriteString(fmt.Sprintf(`<div class="stat-item"><div class="stat-value">%d</div><div class="stat-label">总问题数</div></div>`, summary.Total))
	sb.WriteString(`</div>`)

	// Dimensions
	sb.WriteString(`<div class="grid">`)
	for _, dim := range qualityReport.Dimensions {
		barColor := "#52c41a"
		if dim.Score < 60 {
			barColor = "#f5222d"
		} else if dim.Score < 80 {
			barColor = "#faad14"
		} else if dim.Score < 90 {
			barColor = "#1890ff"
		}
		sb.WriteString(fmt.Sprintf(`<div class="dim-card"><h3>%s</h3><div class="dim-score">%.1f</div><div class="dim-bar"><div class="dim-bar-fill" style="width:%.1f%%;background:%s"></div></div><div style="margin-top:8px;font-size:12px;color:#888">%s</div></div>`,
			html.EscapeString(dim.Name), dim.Score, dim.Score, barColor, html.EscapeString(dim.Details)))
	}
	sb.WriteString(`</div>`)

	// Issues table (limit to top 50)
	sb.WriteString(`<div class="issue-table"><table width="100%">`)
	sb.WriteString(`<tr><th>级别</th><th>规则</th><th>文件</th><th>行</th><th>说明</th></tr>`)
	maxIssues := 50
	for i, issue := range scanResult.Issues {
		if i >= maxIssues {
			break
		}
		sevClass := severityClass(issue.Severity)
		sb.WriteString(fmt.Sprintf(`<tr><td><span class="sev-tag %s">%s</span></td><td>%s</td><td class="file-path">%s</td><td>%d</td><td><div class="snippet" title="%s">%s</div></td></tr>`,
			sevClass, string(issue.Severity),
			html.EscapeString(issue.RuleName),
			html.EscapeString(issue.File), issue.Line,
			html.EscapeString(issue.Snippet), html.EscapeString(issue.Snippet)))
	}
	if len(scanResult.Issues) > maxIssues {
		sb.WriteString(fmt.Sprintf(`<tr><td colspan="5" style="text-align:center;color:#888">... 还有 %d 条问题未显示</td></tr>`, len(scanResult.Issues)-maxIssues))
	}
	sb.WriteString(`</table></div>`)

	sb.WriteString(`<div class="footer">由 QCheck 代码质量检查工具生成</div>`)
	sb.WriteString(`</div></body></html>`)

	return []byte(sb.String())
}

func (g *Generator) generateJSON(scanResult *models.ScanResult, qualityReport *models.QualityReport) ([]byte, error) {
	report := map[string]interface{}{
		"scanResult":    scanResult,
		"qualityReport": qualityReport,
	}
	return json.MarshalIndent(report, "", "  ")
}

func (g *Generator) generateMarkdown(scanResult *models.ScanResult, qualityReport *models.QualityReport) []byte {
	var sb strings.Builder

	sb.WriteString("# 代码质量检查报告\n\n")

	// Project info
	sb.WriteString(fmt.Sprintf("**项目路径**: %s\n\n", scanResult.ProjectPath))
	sb.WriteString(fmt.Sprintf("**扫描时间**: %s\n\n", scanResult.Timestamp))
	sb.WriteString(fmt.Sprintf("**扫描耗时**: %dms\n\n", scanResult.Duration))
	sb.WriteString(fmt.Sprintf("**扫描文件数**: %d / %d\n\n", scanResult.ScannedFiles, scanResult.TotalFiles))

	sb.WriteString("---\n\n")

	// Score
	sb.WriteString(fmt.Sprintf("## 总体评分: %.1f (%s)\n\n", qualityReport.OverallScore, qualityReport.Grade))
	sb.WriteString(fmt.Sprintf("**技术债务**: %.1f 小时\n\n", qualityReport.TechDebtHours))

	// Summary
	sb.WriteString("## 问题汇总\n\n")
	sb.WriteString("| 级别 | 数量 |\n")
	sb.WriteString("|------|------|\n")
	for _, sev := range []models.Severity{models.SeverityError, models.SeverityWarning, models.SeverityInfo, models.SeverityHint} {
		count := scanResult.Summary.BySeverity[sev]
		sb.WriteString(fmt.Sprintf("| %s | %d |\n", severityLabel(sev), count))
	}
	sb.WriteString(fmt.Sprintf("| **合计** | **%d** |\n\n", scanResult.Summary.Total))

	// Dimensions
	sb.WriteString("## 质量维度\n\n")
	sb.WriteString("| 维度 | 评分 | 权重 | 说明 |\n")
	sb.WriteString("|------|------|------|------|\n")
	for _, dim := range qualityReport.Dimensions {
		sb.WriteString(fmt.Sprintf("| %s | %.1f | %.0f%% | %s |\n",
			dim.Name, dim.Score, dim.Weight*100, dim.Details))
	}

	// Issues
	sb.WriteString("\n## 问题列表\n\n")
	sb.WriteString("| 级别 | 规则 | 文件 | 行 | 说明 |\n")
	sb.WriteString("|------|------|------|-----|------|\n")
	for _, issue := range scanResult.Issues {
		sev := fmt.Sprintf("`%s`", issue.Severity)
		snippet := issue.Snippet
		if len(snippet) > 60 {
			snippet = snippet[:60] + "..."
		}
		// Escape pipe characters for markdown table
		snippet = strings.ReplaceAll(snippet, "|", "\\|")
		sb.WriteString(fmt.Sprintf("| %s | %s | %s | %d | %s |\n",
			sev, issue.RuleName, issue.File, issue.Line, snippet))
	}

	sb.WriteString("\n---\n")
	sb.WriteString("*由 QCheck 代码质量检查工具生成*\n")

	return []byte(sb.String())
}

func (g *Generator) generateSARIF(scanResult *models.ScanResult) ([]byte, error) {
	type sarifResult struct {
		RuleID    string `json:"ruleId"`
		Level     string `json:"level"`
		Message   map[string]string `json:"message"`
		Locations []map[string]interface{} `json:"locations"`
	}

	results := make([]sarifResult, 0, len(scanResult.Issues))
	for _, issue := range scanResult.Issues {
		level := "warning"
		switch issue.Severity {
		case models.SeverityError:
			level = "error"
		case models.SeverityWarning:
			level = "warning"
		case models.SeverityInfo:
			level = "note"
		case models.SeverityHint:
			level = "none"
		}

		results = append(results, sarifResult{
			RuleID: issue.RuleID,
			Level:  level,
			Message: map[string]string{
				"text": issue.Message,
			},
			Locations: []map[string]interface{}{
				{
					"physicalLocation": map[string]interface{}{
						"artifactLocation": map[string]string{
							"uri": issue.File,
						},
						"region": map[string]int{
							"startLine":   issue.Line,
							"startColumn": issue.Column,
						},
					},
				},
			},
		})
	}

	sarif := map[string]interface{}{
		"$schema":  "https://raw.githubusercontent.com/oasis-tcs/sarif-spec/master/Schemata/sarif-schema-2.1.0.json",
		"version":  "2.1.0",
		"runs": []map[string]interface{}{
			{
				"tool": map[string]interface{}{
					"driver": map[string]string{
						"name":    "QCheck",
						"version": "1.0.0",
					},
				},
				"results": results,
			},
		},
	}

	return json.MarshalIndent(sarif, "", "  ")
}

func severityLabel(sev models.Severity) string {
	switch sev {
	case models.SeverityError:
		return "错误"
	case models.SeverityWarning:
		return "警告"
	case models.SeverityInfo:
		return "信息"
	case models.SeverityHint:
		return "提示"
	default:
		return string(sev)
	}
}

func severityClass(sev models.Severity) string {
	switch sev {
	case models.SeverityError:
		return "sev-error"
	case models.SeverityWarning:
		return "sev-warning"
	case models.SeverityInfo:
		return "sev-info"
	case models.SeverityHint:
		return "sev-hint"
	default:
		return ""
	}
}

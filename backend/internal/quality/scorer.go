package quality

import (
	"fmt"
	"math"

	"quality-inspect/internal/models"
)

// Dimension categories mapping
var categoryToDimension = map[models.RuleCategory]string{
	models.CategoryHtmlSemantic:   "代码规范",
	models.CategoryHtmlA11y:       "可维护性",
	models.CategoryHtmlSeo:        "工程化",
	models.CategoryCssStyle:       "代码规范",
	models.CategoryCssPerformance: "性能",
	models.CategoryCssResponsive:  "可维护性",
	models.CategoryJsTs:           "代码规范",
	models.CategoryReact:          "代码规范",
	models.CategoryVue:            "代码规范",
	models.CategoryEngineering:    "工程化",
	models.CategorySecurity:       "安全",
	models.CategoryQuality:        "可维护性",
}

// Severity deductions
var severityDeductions = map[models.Severity]float64{
	models.SeverityError:   5.0,
	models.SeverityWarning: 2.0,
	models.SeverityInfo:    0.5,
	models.SeverityHint:    0.1,
}

// Severity fix time in minutes
var severityFixTime = map[models.Severity]float64{
	models.SeverityError:   30.0,
	models.SeverityWarning: 15.0,
	models.SeverityInfo:    5.0,
	models.SeverityHint:    2.0,
}

// Scorer calculates quality scores
type Scorer struct{}

// NewScorer creates a new Scorer
func NewScorer() *Scorer {
	return &Scorer{}
}

// CalculateScore computes the overall quality score from issues
func (s *Scorer) CalculateScore(issues []models.ScanIssue, totalFiles int) (float64, models.QualityGrade) {
	if totalFiles == 0 {
		return 100, models.GradeS
	}

	deduction := 0.0
	for _, issue := range issues {
		deduction += severityDeductions[issue.Severity]
	}

	// Normalize by file count: more files = larger codebase, so reduce impact
	normalizer := math.Max(1.0, float64(totalFiles)/10.0)
	score := 100.0 - (deduction / normalizer)

	// Clamp to 0-100
	score = math.Max(0, math.Min(100, score))

	grade := calculateGrade(score)
	return score, grade
}

// CalculateDimensions computes quality scores for each dimension
func (s *Scorer) CalculateDimensions(issues []models.ScanIssue, totalFiles int) []models.QualityDimension {
	dimensions := []struct {
		name    string
		weight  float64
		details string
	}{
		{name: "代码规范", weight: 0.25, details: "代码风格、命名规范、格式一致性"},
		{name: "潜在缺陷", weight: 0.20, details: "可能导致 bug 的代码模式"},
		{name: "性能", weight: 0.15, details: "性能优化相关检查"},
		{name: "安全", weight: 0.20, details: "安全漏洞和风险检查"},
		{name: "可维护性", weight: 0.10, details: "代码可读性和维护成本"},
		{name: "工程化", weight: 0.10, details: "工程规范、构建配置"},
	}

	// Count issues per dimension
	dimIssues := make(map[string]int)
	dimDeductions := make(map[string]float64)
	for _, issue := range issues {
		dim := categoryToDimension[issue.Category]
		if dim == "" {
			dim = "代码规范"
		}
		dimIssues[dim]++
		dimDeductions[dim] += severityDeductions[issue.Severity]
	}

	normalizer := math.Max(1.0, float64(totalFiles)/10.0)

	result := make([]models.QualityDimension, 0, len(dimensions))
	for _, d := range dimensions {
		deduction := dimDeductions[d.name]
		score := 100.0 - (deduction / normalizer)
		score = math.Max(0, math.Min(100, score))

		// Add issue count to details
		details := d.details
		if count, ok := dimIssues[d.name]; ok && count > 0 {
			details = fmt.Sprintf("%s（%d 个问题）", details, count)
		} else {
			details = fmt.Sprintf("%s（无问题）", details)
		}

		result = append(result, models.QualityDimension{
			Name:    d.name,
			Score:   math.Round(score*10) / 10,
			Weight:  d.weight,
			Details: details,
		})
	}

	return result
}

// CalculateTechDebt calculates estimated tech debt hours
func (s *Scorer) CalculateTechDebt(issues []models.ScanIssue) float64 {
	totalMinutes := 0.0
	for _, issue := range issues {
		totalMinutes += severityFixTime[issue.Severity]
	}

	hours := totalMinutes / 60.0
	return math.Round(hours*10) / 10
}

// GenerateReport creates a full QualityReport
func (s *Scorer) GenerateReport(issues []models.ScanIssue, totalFiles int) *models.QualityReport {
	score, grade := s.CalculateScore(issues, totalFiles)
	dimensions := s.CalculateDimensions(issues, totalFiles)
	techDebt := s.CalculateTechDebt(issues)

	return &models.QualityReport{
		OverallScore:  math.Round(score*10) / 10,
		Grade:         grade,
		Dimensions:    dimensions,
		TechDebtHours: techDebt,
	}
}

// GetImprovements generates prioritized improvement suggestions
func (s *Scorer) GetImprovements(issues []models.ScanIssue) []models.ImprovementItem {
	improvements := make([]models.ImprovementItem, 0)

	// Group issues by rule
	ruleGroups := make(map[string]*ruleGroup)
	for _, issue := range issues {
		key := issue.RuleID
		if _, ok := ruleGroups[key]; !ok {
			ruleGroups[key] = &ruleGroup{
				ruleID:   issue.RuleID,
				ruleName: issue.RuleName,
				severity: issue.Severity,
				category: issue.Category,
				files:    make(map[string]bool),
			}
		}
		ruleGroups[key].files[issue.File] = true
		ruleGroups[key].count++
	}

	itemID := 0
	for _, group := range ruleGroups {
		itemID++

		priority := determinePriority(group.severity, group.count)
		effort := determineEffort(group.severity)
		impact := determineImpact(group.severity, group.count, len(group.files))
		quickWin := group.count <= 5 && group.severity != models.SeverityError

		title := fmt.Sprintf("修复 %s 问题", group.ruleName)
		description := fmt.Sprintf("检测到 %d 处 %s 问题，影响 %d 个文件", group.count, group.ruleName, len(group.files))

		improvements = append(improvements, models.ImprovementItem{
			ID:            fmt.Sprintf("IMP-%d", itemID),
			Priority:      priority,
			Title:         title,
			Description:   description,
			Effort:        effort,
			Impact:        impact,
			AffectedFiles: len(group.files),
			QuickWin:      quickWin,
		})
	}

	return improvements
}

// ruleGroup groups issues by rule for improvement generation
type ruleGroup struct {
	ruleID   string
	ruleName string
	severity models.Severity
	category models.RuleCategory
	files    map[string]bool
	count    int
}

func calculateGrade(score float64) models.QualityGrade {
	switch {
	case score >= 90:
		return models.GradeS
	case score >= 80:
		return models.GradeA
	case score >= 70:
		return models.GradeB
	case score >= 60:
		return models.GradeC
	default:
		return models.GradeD
	}
}

func determinePriority(severity models.Severity, count int) models.Priority {
	switch severity {
	case models.SeverityError:
		return models.PriorityImmediate
	case models.SeverityWarning:
		if count > 10 {
			return models.PriorityImmediate
		}
		return models.PriorityThisWeek
	default:
		return models.PriorityThisIteration
	}
}

func determineEffort(severity models.Severity) models.Effort {
	switch severity {
	case models.SeverityError:
		return models.EffortHigh
	case models.SeverityWarning:
		return models.EffortMedium
	default:
		return models.EffortLow
	}
}

func determineImpact(severity models.Severity, count int, fileCount int) models.Impact {
	if count > 20 || fileCount > 10 {
		return models.ImpactHigh
	}
	if severity == models.SeverityError {
		return models.ImpactHigh
	}
	if severity == models.SeverityWarning && count > 5 {
		return models.ImpactMedium
	}
	return models.ImpactLow
}

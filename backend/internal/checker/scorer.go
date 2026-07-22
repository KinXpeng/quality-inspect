package checker

import (
	"sort"

	"quality-inspect/internal/models"
)

// FileScore represents a scored file ready for AI triage.
type FileScore struct {
	Report       models.FileReport
	Score        float64 // 0.0–1.0 composite score
	Density      float64 // issues per line of code
	SeverityWt   float64 // weighted severity score
	Diversity    float64 // unique rules matched ratio
	MatchedRules []string
}

// ScoreFileReports computes quality scores for each file report.
// It requires the raw regex issues to calculate rule diversity per file.
func ScoreFileReports(reports []models.FileReport, issues []models.ScanIssue, totalFiles int) []FileScore {
	// Group issues by file to determine which rules matched in each file
	fileRules := make(map[string]map[string]bool)
	for _, iss := range issues {
		if fileRules[iss.File] == nil {
			fileRules[iss.File] = make(map[string]bool)
		}
		fileRules[iss.File][iss.RuleID] = true
	}

	// Count total lines per file (approximate via issuesFound*10 as a rough proxy)
	// We don't have actual file sizes from the regex pass, but can estimate from
	// the IssuesFound: a file with 50 regex issues is likely 200-500 lines.
	// Using IssuesFound*10 gives reasonable density normalization.
	result := make([]FileScore, 0, len(reports))
	for _, fr := range reports {
		if fr.Error != "" {
			continue
		}

		// Estimate file size in lines (very rough: avg issue spacing is ~10 lines)
		estLines := max(fr.IssuesFound*10, 20)

		// 1. Density: issues per estimated line (0–1, capped)
		density := float64(fr.IssuesFound) / float64(estLines)
		if density > 1.0 {
			density = 1.0
		}

		// 2. Severity weight: error=5, warning=3, info=1, hint=0.5
		totalIssues := fr.IssuesFound
		if totalIssues == 0 {
			continue
		}
		weightedSum := float64(fr.BySeverity[models.SeverityError])*5 +
			float64(fr.BySeverity[models.SeverityWarning])*3 +
			float64(fr.BySeverity[models.SeverityInfo])*1 +
			float64(fr.BySeverity[models.SeverityHint])*0.5
		maxPossible := float64(totalIssues) * 5
		severityWt := weightedSum / max(maxPossible, 1)

		// 3. Rule diversity: unique rules matched / total rules applied
		uniqueRules := 0
		matchedRules := make([]string, 0)
		if rules, ok := fileRules[fr.Path]; ok {
			uniqueRules = len(rules)
			for r := range rules {
				matchedRules = append(matchedRules, r)
			}
		}
		diversity := float64(uniqueRules) / max(float64(fr.RulesApplied), 1)
		if diversity > 1.0 {
			diversity = 1.0
		}

		// Composite score: density 20% + severity 45% + diversity 35%
		// Severity matters most because errors/warnings need real attention
		// Diversity matters next because multiple rule types suggest real problems
		score := density*0.20 + severityWt*0.45 + diversity*0.35

		result = append(result, FileScore{
			Report:       fr,
			Score:        score,
			Density:      density,
			SeverityWt:   severityWt,
			Diversity:    diversity,
			MatchedRules: matchedRules,
		})
	}

	// Sort by score descending
	sort.Slice(result, func(i, j int) bool {
		return result[i].Score > result[j].Score
	})

	return result
}

// TopScoredFiles returns the top N files by score.
func TopScoredFiles(scored []FileScore, n int) []FileScore {
	if len(scored) <= n {
		return scored
	}
	return scored[:n]
}

// FileSummariesForTriage builds lightweight summaries for AI batch triage.
// Each summary contains: path, top matched rules, severity breakdown, issue count.
func FileSummariesForTriage(scored []FileScore, topN int) []FileSummary {
	items := scored
	if len(items) > topN {
		items = items[:topN]
	}
	summaries := make([]FileSummary, len(items))
	for i, fs := range items {
		topRules := fs.MatchedRules
		if len(topRules) > 5 {
			topRules = topRules[:5]
		}
		summaries[i] = FileSummary{
			Path:         fs.Report.Path,
			Score:        fs.Score,
			IssuesFound:  fs.Report.IssuesFound,
			TopRules:     topRules,
			Errors:       fs.Report.BySeverity[models.SeverityError],
			Warnings:     fs.Report.BySeverity[models.SeverityWarning],
			Info:         fs.Report.BySeverity[models.SeverityInfo],
		}
	}
	return summaries
}

// FileSummary is a lightweight file summary for AI triage.
type FileSummary struct {
	Path        string   `json:"path"`
	Score       float64  `json:"score"`
	IssuesFound int      `json:"issuesFound"`
	TopRules    []string `json:"topRules"`
	Errors      int      `json:"errors"`
	Warnings    int      `json:"warnings"`
	Info        int      `json:"info"`
}

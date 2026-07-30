package scanner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"quality-inspect/internal/models"
)

// SkipDirs are directory names to skip during scanning
var SkipDirs = map[string]bool{
	"node_modules": true,
	".git":         true,
	"dist":         true,
	"build":        true,
	".next":        true,
	"coverage":     true,
	".nyc_output":  true,
	".cache":       true,
	"__pycache__":  true,
	"vendor":       true,
	".idea":        true,
	".vscode":      true,
}

// KnownExtensions maps file extensions to language/framework
// 同时覆盖前端（tsx/jsx/ts/js/vue/css/scss/less/html/json）和主流后端语言
// （go/python/java/kotlin/rust/ruby/php/c#/scala/swift），否则后端项目扫描永远 0 文件。
var KnownExtensions = map[string]bool{
	// Frontend
	".tsx": true, ".jsx": true, ".ts": true, ".js": true,
	".vue": true, ".css": true, ".scss": true, ".less": true,
	".html": true, ".htm": true, ".json": true,
	// Backend
	".go": true, ".py": true, ".java": true, ".kt": true, ".kts": true,
	".rs": true, ".rb": true, ".php": true, ".cs": true,
	".scala": true, ".swift": true,
}

// FileList holds files found during scanning
type FileList struct {
	Files      []string
	TotalFiles int
}

// ScanFiles walks a directory and returns a list of scannable files
func ScanFiles(rootPath string, fileFilter []string) (*FileList, error) {
	result := &FileList{
		Files: make([]string, 0),
	}

	// Normalize file filter
	filterMap := make(map[string]bool)
	for _, f := range fileFilter {
		f = strings.TrimSpace(f)
		if f != "" {
			if !strings.HasPrefix(f, ".") {
				f = "." + f
			}
			filterMap[strings.ToLower(f)] = true
		}
	}
	useFilter := len(filterMap) > 0

	err := filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip files with access errors
		}

		// Skip directories in skip list
		if info.IsDir() {
			name := strings.ToLower(info.Name())
			if SkipDirs[name] {
				return filepath.SkipDir
			}
			// Skip hidden directories
			if strings.HasPrefix(info.Name(), ".") && info.Name() != "." {
				return filepath.SkipDir
			}
			return nil
		}

		result.TotalFiles++

		// Check extension
		ext := strings.ToLower(filepath.Ext(info.Name()))

		if useFilter {
			if !filterMap[ext] {
				return nil
			}
		} else if !KnownExtensions[ext] {
			return nil
		}

		// Convert to relative path for display
		relPath, err := filepath.Rel(rootPath, path)
		if err != nil {
			relPath = path
		}
		// Use forward slashes for consistency
		relPath = filepath.ToSlash(relPath)

		result.Files = append(result.Files, relPath)
		return nil
	})

	return result, err
}

// PackageJSON represents the structure of package.json
type PackageJSON struct {
	Name            string            `json:"name"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
	Scripts         map[string]string `json:"scripts"`
}

// DetectProject analyzes a project directory and returns ProjectInfo
func DetectProject(projectPath string) (*models.ProjectInfo, error) {
	// Validate path exists and is a directory
	info, err := os.Stat(projectPath)
	if err != nil {
		return nil, fmt.Errorf("项目路径不存在: %s", projectPath)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("路径不是一个目录: %s", projectPath)
	}

	// Convert to absolute path so the result is always usable
	absPath, err := filepath.Abs(projectPath)
	if err != nil {
		absPath = projectPath
	}

	project := &models.ProjectInfo{
		Path:        absPath,
		Framework:   models.FrameworkUnknown,
		ProjectType: models.ProjectUnknown,
		Languages:   make([]string, 0),
	}

	// Detect project name from directory name (fallback)
	project.Name = filepath.Base(absPath)

	// Detect project type (frontend/backend/fullstack)
	isFrontend := false
	isBackend := detectBackendMarkers(absPath)

	// Read package.json if exists
	pkgPath := filepath.Join(absPath, "package.json")
	data, err := os.ReadFile(pkgPath)
	if err == nil {
		var pkg PackageJSON
		if json.Unmarshal(data, &pkg) == nil {
			if pkg.Name != "" {
				project.Name = pkg.Name
			}

			// Detect framework from dependencies
			if _, ok := pkg.Dependencies["react"]; ok {
				project.Framework = models.FrameworkReact
				isFrontend = true
			}
			if _, ok := pkg.Dependencies["vue"]; ok {
				project.Framework = models.FrameworkVue
				isFrontend = true
			}
			if _, ok := pkg.Dependencies["@angular/core"]; ok {
				project.Framework = models.FrameworkAngular
				isFrontend = true
			}
			if _, ok := pkg.Dependencies["svelte"]; ok {
				project.Framework = models.FrameworkSvelte
				isFrontend = true
			}

			// Also check devDependencies if framework not yet found
			if project.Framework == models.FrameworkUnknown {
				if _, ok := pkg.DevDependencies["react"]; ok {
					project.Framework = models.FrameworkReact
					isFrontend = true
				}
				if _, ok := pkg.DevDependencies["vue"]; ok {
					project.Framework = models.FrameworkVue
					isFrontend = true
				}
			}

			// A project with package.json is always at least frontend
			if project.Framework != models.FrameworkUnknown {
				isFrontend = true
			}
			// Even with framework=unknown, package.json presence suggests frontend
			isFrontend = true

			// Detect build tool
			if _, ok := pkg.DevDependencies["vite"]; ok {
				project.BuildTool = "Vite"
			} else if _, ok := pkg.DevDependencies["webpack"]; ok {
				project.BuildTool = "Webpack"
			} else if _, ok := pkg.DevDependencies["@rspack/core"]; ok {
				project.BuildTool = "Rspack"
			} else if _, ok := pkg.DevDependencies["rollup"]; ok {
				project.BuildTool = "Rollup"
			} else if _, ok := pkg.DevDependencies["esbuild"]; ok {
				project.BuildTool = "esbuild"
			} else if _, ok := pkg.DevDependencies["turbo"]; ok {
				project.BuildTool = "Turbopack"
			} else {
				// Check scripts for build commands
				for scriptName := range pkg.Scripts {
					if strings.Contains(scriptName, "vite") {
						project.BuildTool = "Vite"
						break
					}
					if strings.Contains(scriptName, "webpack") {
						project.BuildTool = "Webpack"
						break
					}
				}
			}
		}
	}

	// Detect file types by walking top-level directories
	languageSet := make(map[string]bool)
	extCount := make(map[string]int)

	topEntries, err := os.ReadDir(absPath)
	if err != nil {
		return project, nil
	}

	var countFiles func(string, int)
	countFiles = func(dir string, depth int) {
		if depth > 3 {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() {
				lower := strings.ToLower(name)
				if SkipDirs[lower] || strings.HasPrefix(name, ".") {
					continue
				}
				countFiles(filepath.Join(dir, name), depth+1)
			} else {
				ext := strings.ToLower(filepath.Ext(name))
				extCount[ext]++
				switch ext {
				case ".ts", ".tsx":
					languageSet["TypeScript"] = true
				case ".js", ".jsx":
					languageSet["JavaScript"] = true
				case ".vue":
					languageSet["Vue"] = true
				case ".css", ".scss", ".less":
					languageSet["CSS"] = true
				case ".html", ".htm":
					languageSet["HTML"] = true
				case ".json":
					languageSet["JSON"] = true
				}
			}
		}
	}

	for _, entry := range topEntries {
		if entry.IsDir() {
			lower := strings.ToLower(entry.Name())
			if SkipDirs[lower] || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			countFiles(filepath.Join(absPath, entry.Name()), 1)
		}
	}

	for lang := range languageSet {
		project.Languages = append(project.Languages, lang)
	}

	// Count total files from extension map
	totalFiles := 0
	for _, count := range extCount {
		totalFiles += count
	}
	project.TotalFiles = totalFiles

	// Count scannable files
	scannedFiles := 0
	for ext, count := range extCount {
		if KnownExtensions[ext] {
			scannedFiles += count
		}
	}
	project.ScannedFiles = scannedFiles

	// Determine project type
	if isFrontend && isBackend {
		project.ProjectType = models.ProjectFullstack
	} else if isBackend {
		project.ProjectType = models.ProjectBackend
	} else if isFrontend {
		project.ProjectType = models.ProjectFrontend
	} else {
		// Default to frontend for unknown (the tool is primarily frontend-focused)
		project.ProjectType = models.ProjectFrontend
	}

	return project, nil
}

// detectBackendMarkers checks for backend project indicator files
func detectBackendMarkers(projectPath string) bool {
	backendFiles := []string{
		"go.mod",             // Go
		"go.sum",
		"requirements.txt",   // Python
		"pyproject.toml",
		"Pipfile",
		"setup.py",
		"pom.xml",            // Java / Maven
		"build.gradle",       // Java / Gradle
		"build.gradle.kts",
		"Cargo.toml",         // Rust
		"composer.json",      // PHP
		"Gemfile",            // Ruby
		"*.csproj",           // .NET
		"*.sln",
	}
	for _, marker := range backendFiles {
		if strings.Contains(marker, "*") {
			// Glob pattern: check if any matching file exists
			matches, _ := filepath.Glob(filepath.Join(projectPath, marker))
			if len(matches) > 0 {
				return true
			}
		} else {
			if _, err := os.Stat(filepath.Join(projectPath, marker)); err == nil {
				return true
			}
		}
	}
	// Also check for Go/Python/Java files in top-level directories
	entries, err := os.ReadDir(projectPath)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			ext := strings.ToLower(filepath.Ext(name))
			if ext == ".go" || ext == ".py" || ext == ".java" || ext == ".rs" || ext == ".rb" {
				return true
			}
		}
	}
	return false
}

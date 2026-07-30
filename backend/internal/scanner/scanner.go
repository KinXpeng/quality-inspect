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

// DetectProject analyzes a project directory and returns ProjectInfo.
// 同时支持前端（package.json 里的 React/Vue/Angular/Svelte/小程序）和后端
// （go.mod / pom.xml / build.gradle / Cargo.toml / composer.json / Gemfile /
//   requirements.txt / pyproject.toml / *.csproj / Makefile）。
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

	isFrontend := false
	isBackend := false

	// ---- 后端 manifest 检测：go.mod / pom.xml / build.gradle(.kts) / Cargo.toml /
	//      composer.json / Gemfile / requirements.txt / pyproject.toml / *.csproj / Makefile
	detectBackendManifest(absPath, project, &isBackend)

	// ---- 前端 manifest 检测：package.json ----
	pkgPath := filepath.Join(absPath, "package.json")
	data, err := os.ReadFile(pkgPath)
	hasPackageJSON := err == nil
	if hasPackageJSON {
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
			if _, ok := pkg.Dependencies["taro"]; ok {
				project.Framework = models.FrameworkMiniprogram
				isFrontend = true
			}
			if _, ok := pkg.Dependencies["@tarojs/taro"]; ok {
				project.Framework = models.FrameworkMiniprogram
				isFrontend = true
			}
			if _, ok := pkg.Dependencies["remax"]; ok {
				project.Framework = models.FrameworkMiniprogram
				isFrontend = true
			}
			if _, ok := pkg.Dependencies["uni-app"]; ok {
				project.Framework = models.FrameworkMiniprogram
				isFrontend = true
			}
			if _, ok := pkg.Dependencies["@dcloudio/uni-app"]; ok {
				project.Framework = models.FrameworkMiniprogram
				isFrontend = true
			}

			// 兼容 devDependencies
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

			// Node.js 后端框架检测（Express/Koa/NestJS 等）
			// 如果已经识别到具体后端框架（go.mod/pom.xml 等），这里仅作为补充
			if project.Framework == models.FrameworkUnknown || !isBackend {
				for dep, fw := range map[string]models.Framework{
					"express": models.FrameworkExpress,
					"@nestjs/core": models.FrameworkNestjs,
					"koa":       models.FrameworkExpress, // 近似归类
					"fastify":   models.FrameworkExpress,
					"egg":       models.FrameworkExpress,
				} {
					if _, ok := pkg.Dependencies[dep]; ok {
						project.Framework = fw
						project.BuildTool = "npm"
						isBackend = true
						break
					}
				}
			}

			// Detect build tool from devDependencies
			if project.BuildTool == "" {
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
	}

	// ---- 检测文件类型：扫描顶层目录的扩展名，得出语言 ----
	languageSet, extCount := walkForLanguages(absPath)
	for lang := range languageSet {
		project.Languages = append(project.Languages, lang)
	}

	// ---- 计算 TotalFiles / ScannedFiles ----
	totalFiles := 0
	for _, count := range extCount {
		totalFiles += count
	}
	project.TotalFiles = totalFiles
	scannedFiles := 0
	for ext, count := range extCount {
		if KnownExtensions[ext] {
			scannedFiles += count
		}
	}
	project.ScannedFiles = scannedFiles

	// ---- 分类 ProjectType ----
	// 注意：不再无条件把 package.json 项目判为前端，避免 Node.js backend 被误判。
	if isFrontend && isBackend {
		project.ProjectType = models.ProjectFullstack
	} else if isBackend {
		project.ProjectType = models.ProjectBackend
	} else if isFrontend {
		project.ProjectType = models.ProjectFrontend
	} else {
		// 既没 manifest 也没明示语言或框架：通过语言特征猜测
		if len(project.Languages) > 0 {
			// 出现任何后端语言 → 认作 backend
			for _, lang := range project.Languages {
				switch lang {
				case "Go", "Python", "Java", "Kotlin", "Rust", "Ruby", "PHP", "C#":
					project.ProjectType = models.ProjectBackend
					if project.Framework == models.FrameworkUnknown {
						switch lang {
						case "Go":
							project.Framework = models.FrameworkGo
						case "Python":
							project.Framework = models.FrameworkPython
						case "Java":
							project.Framework = models.FrameworkJava
						case "Kotlin":
							project.Framework = models.FrameworkKotlin
						case "Rust":
							project.Framework = models.FrameworkRust
						case "Ruby":
							project.Framework = models.FrameworkRuby
						case "PHP":
							project.Framework = models.FrameworkPhp
						case "C#":
							project.Framework = models.FrameworkDotNet
						}
					}
				}
				if project.ProjectType != models.ProjectUnknown {
					break
				}
			}
		}
		if project.ProjectType == models.ProjectUnknown {
			// Default to frontend for unknown (the tool is primarily frontend-focused)
			project.ProjectType = models.ProjectFrontend
		}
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

// detectBackendManifest 检查后端 manifest 文件并填充 project.Framework 和 project.BuildTool。
// 按优先级匹配（Go > Maven > Gradle > Cargo > Composer > Gemfile > Python > .NET > Makefile）。
// 只要发现一个 manifest 就设 isBackend=true，让 ProjectType 分类正确。
func detectBackendManifest(absPath string, project *models.ProjectInfo, isBackend *bool) {
	// 1) Go
	if data, err := os.ReadFile(filepath.Join(absPath, "go.mod")); err == nil {
		*isBackend = true
		project.BuildTool = "Go Modules"
		content := string(data)
		switch {
		case strings.Contains(content, "gin-gonic/gin"):
			project.Framework = models.FrameworkGin
		case strings.Contains(content, "labstack/echo"):
			project.Framework = models.FrameworkGin // Echo 别名归类
		case strings.Contains(content, "gofiber/fiber"):
			project.Framework = models.FrameworkGin
		default:
			project.Framework = models.FrameworkGo
		}
		return
	}

	// 2) Maven (Java/Kotlin via pom.xml)
	if data, err := os.ReadFile(filepath.Join(absPath, "pom.xml")); err == nil {
		*isBackend = true
		project.BuildTool = "Maven"
		content := string(data)
		switch {
		case strings.Contains(content, "spring-boot-starter"):
			project.Framework = models.FrameworkSpringBoot
		case strings.Contains(content, "<groupId>org.springframework</groupId>"):
			project.Framework = models.FrameworkSpringBoot
		case strings.Contains(content, "kotlin"):
			project.Framework = models.FrameworkKotlin
		default:
			project.Framework = models.FrameworkJava
		}
		return
	}

	// 3) Gradle Kotlin DSL
	if data, err := os.ReadFile(filepath.Join(absPath, "build.gradle.kts")); err == nil {
		*isBackend = true
		project.BuildTool = "Gradle"
		content := string(data)
		switch {
		case strings.Contains(content, "spring-boot"):
			project.Framework = models.FrameworkSpringBoot
		default:
			project.Framework = models.FrameworkKotlin
		}
		return
	}
	// 4) Gradle Groovy
	if data, err := os.ReadFile(filepath.Join(absPath, "build.gradle")); err == nil {
		*isBackend = true
		project.BuildTool = "Gradle"
		content := string(data)
		switch {
		case strings.Contains(content, "spring-boot"):
			project.Framework = models.FrameworkSpringBoot
		case strings.Contains(content, "kotlin"):
			project.Framework = models.FrameworkKotlin
		default:
			project.Framework = models.FrameworkJava
		}
		return
	}

	// 5) Cargo (Rust)
	if data, err := os.ReadFile(filepath.Join(absPath, "Cargo.toml")); err == nil {
		*isBackend = true
		project.BuildTool = "Cargo"
		content := strings.ToLower(string(data))
		switch {
		case strings.Contains(content, "actix-web"):
			project.Framework = models.FrameworkExpress // 复用常量（actix 无独立常量）
		case strings.Contains(content, "axum"):
			project.Framework = models.FrameworkExpress
		case strings.Contains(content, "rocket"):
			project.Framework = models.FrameworkExpress
		default:
			project.Framework = models.FrameworkRust
		}
		return
	}

	// 6) Composer (PHP)
	if data, err := os.ReadFile(filepath.Join(absPath, "composer.json")); err == nil {
		*isBackend = true
		project.BuildTool = "Composer"
		content := string(data)
		switch {
		case strings.Contains(content, "laravel/framework"):
			project.Framework = models.FrameworkLaravel
		case strings.Contains(content, "symfony/symfony"):
			project.Framework = models.FrameworkLaravel // symfony 归类
		default:
			project.Framework = models.FrameworkPhp
		}
		return
	}

	// 7) Gemfile (Ruby)
	if data, err := os.ReadFile(filepath.Join(absPath, "Gemfile")); err == nil {
		*isBackend = true
		project.BuildTool = "Bundler"
		content := strings.ToLower(string(data))
		switch {
		case strings.Contains(content, "rails"):
			project.Framework = models.FrameworkRails
		case strings.Contains(content, "sinatra"):
			project.Framework = models.FrameworkRails
		default:
			project.Framework = models.FrameworkRuby
		}
		return
	}

	// 8) Python requirements.txt
	if data, err := os.ReadFile(filepath.Join(absPath, "requirements.txt")); err == nil {
		*isBackend = true
		project.BuildTool = "pip"
		content := strings.ToLower(string(data))
		switch {
		case strings.Contains(content, "django"):
			project.Framework = models.FrameworkDjango
		case strings.Contains(content, "flask"):
			project.Framework = models.FrameworkFlask
		case strings.Contains(content, "fastapi"):
			project.Framework = models.FrameworkFastapi
		default:
			project.Framework = models.FrameworkPython
		}
		return
	}

	// 9) Python pyproject.toml
	if data, err := os.ReadFile(filepath.Join(absPath, "pyproject.toml")); err == nil {
		*isBackend = true
		content := strings.ToLower(string(data))
		// 检测构建工具
		switch {
		case strings.Contains(content, "[tool.poetry]"):
			project.BuildTool = "Poetry"
		case strings.Contains(content, "[tool.pdm"):
			project.BuildTool = "PDM"
		case strings.Contains(content, "[tool.uv"):
			project.BuildTool = "uv"
		default:
			if project.BuildTool == "" {
				project.BuildTool = "pyproject"
			}
		}
		// 检测框架
		switch {
		case strings.Contains(content, "django"):
			project.Framework = models.FrameworkDjango
		case strings.Contains(content, "flask"):
			project.Framework = models.FrameworkFlask
		case strings.Contains(content, "fastapi"):
			project.Framework = models.FrameworkFastapi
		default:
			project.Framework = models.FrameworkPython
		}
		return
	}

	// 10) .NET
	if matches, _ := filepath.Glob(filepath.Join(absPath, "*.csproj")); len(matches) > 0 {
		*isBackend = true
		project.BuildTool = "dotnet"
		project.Framework = models.FrameworkDotNet
		// 进一步识别 ASP.NET Core
		for _, m := range matches {
			if data, err := os.ReadFile(m); err == nil {
				if strings.Contains(string(data), "Microsoft.AspNetCore") {
					project.Framework = models.FrameworkExpress // 复用近似值
					break
				}
			}
		}
		return
	}

	// 11) Makefile（补充 build tool，不强制设 Framework）
	if _, err := os.Stat(filepath.Join(absPath, "Makefile")); err == nil {
		if project.BuildTool == "" {
			project.BuildTool = "Make"
		}
	}
}

// walkForLanguages 扫描顶层和子目录的文件，统计每种扩展名的文件数，
// 并把扩展名转换为人类可读的语言名。
// 同时覆盖前端（ts/js/vue/css/html/json）和后端（go/py/java/kt/rs/rb/php/cs/sql/sql 等）。
func walkForLanguages(absPath string) (map[string]bool, map[string]int) {
	languageSet := make(map[string]bool)
	extCount := make(map[string]int)

	topEntries, err := os.ReadDir(absPath)
	if err != nil {
		return languageSet, extCount
	}

	var walk func(string, int)
	walk = func(dir string, depth int) {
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
				walk(filepath.Join(dir, name), depth+1)
			} else {
				ext := strings.ToLower(filepath.Ext(name))
				if ext == "" {
					continue
				}
				extCount[ext]++
				switch ext {
				// Frontend
				case ".ts", ".tsx":
					languageSet["TypeScript"] = true
				case ".js", ".jsx", ".mjs", ".cjs":
					languageSet["JavaScript"] = true
				case ".vue":
					languageSet["Vue"] = true
				case ".css", ".scss", ".less", ".sass":
					languageSet["CSS"] = true
				case ".html", ".htm":
					languageSet["HTML"] = true
				case ".json":
					languageSet["JSON"] = true
				// Backend
				case ".go":
					languageSet["Go"] = true
				case ".py":
					languageSet["Python"] = true
				case ".java":
					languageSet["Java"] = true
				case ".kt", ".kts":
					languageSet["Kotlin"] = true
				case ".rs":
					languageSet["Rust"] = true
				case ".rb":
					languageSet["Ruby"] = true
				case ".php":
					languageSet["PHP"] = true
				case ".cs":
					languageSet["C#"] = true
				case ".scala":
					languageSet["Scala"] = true
				case ".swift":
					languageSet["Swift"] = true
				case ".c", ".cpp", ".cc", ".cxx", ".h", ".hpp":
					languageSet["C/C++"] = true
				case ".sh", ".bash":
					languageSet["Shell"] = true
				case ".sql":
					languageSet["SQL"] = true
				case ".dart":
					languageSet["Dart"] = true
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
			walk(filepath.Join(absPath, entry.Name()), 1)
		} else {
			// 也统计顶层散落的文件
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			if ext == "" {
				continue
			}
			extCount[ext]++
		}
	}
	return languageSet, extCount
}

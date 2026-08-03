package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"quality-inspect/internal/api"
	"quality-inspect/internal/store"
)

const (
	defaultPort     = 9527
	portProbeRange  = 20 // 端口被占用时，自动尝试后续最多 20 个端口
)

// findAvailablePort 尝试从 startPort 开始找一个可用的端口，最多尝试 portProbeRange 次。
// 返回可用端口号；若都不可用则返回错误。
func findAvailablePort(startPort int) (int, error) {
	for i := 0; i < portProbeRange; i++ {
		port := startPort + i
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		listener, err := net.Listen("tcp", addr)
		if err == nil {
			// 拿到可用端口后立即关闭，让真正的 server 重新监听
			_ = listener.Close()
			return port, nil
		}
		var sysErr *net.OpError
		if errors.As(err, &sysErr) {
			// 端口被占用是预期错误，继续尝试下一个
			fmt.Printf("  ⚠️  端口 %d 被占用，尝试下一个...\n", port)
			continue
		}
		// 其他错误也继续尝试
		fmt.Printf("  ⚠️  端口 %d 探测失败: %v\n", port, err)
	}
	return 0, fmt.Errorf("在 %d-%d 范围内未找到可用端口", startPort, startPort+portProbeRange-1)
}

// writePortFile 把实际使用的端口号写入 .backend-port 文件，供 electron 主进程读取。
// 写入优先级：
//   1. 用户数据目录（生产模式，Program Files 无写权限时可用）
//   2. exe 同目录
//   3. 当前工作目录
// 用户数据目录优先，确保 Electron 能稳定读到端口。
func writePortFile(port int) {
	candidates := []string{}
	if dataDir, err := userDataDir(); err == nil {
		candidates = append(candidates, filepath.Join(dataDir, ".backend-port"))
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), ".backend-port"))
	}
	candidates = append(candidates, filepath.Join(".", ".backend-port"))

	for _, p := range candidates {
		dir := filepath.Dir(p)
		if dir != "." {
			_ = os.MkdirAll(dir, 0o755)
		}
		if err := os.WriteFile(p, []byte(fmt.Sprintf("%d", port)), 0644); err == nil {
			fmt.Printf("  📝 端口文件: %s\n", p)
			return
		}
	}
	fmt.Println("  ⚠️  写入端口文件失败（不影响服务运行）")
}

func main() {
	port := defaultPort
	serveFrontend := false
	frontendDir := ""

	// 命令行参数
	flag.IntVar(&port, "port", defaultPort, "HTTP server port (auto-fallback if occupied)")
	flag.BoolVar(&serveFrontend, "serve", false, "Serve built frontend (dist) from disk")
	flag.StringVar(&frontendDir, "frontend-dir", "", "Frontend dist directory (default: auto-detect)")
	flag.Parse()

	// 环境变量覆盖
	if envPort := os.Getenv("PORT"); envPort != "" {
		fmt.Sscanf(envPort, "%d", &port)
	}
	if os.Getenv("QUALITY_INSPECT_SERVE") == "true" {
		serveFrontend = true
	}

	// 自动检测 frontend/dist 目录
	if serveFrontend && frontendDir == "" {
		candidates := []string{
			filepath.Join("frontend", "dist"),
			filepath.Join("..", "frontend", "dist"),
			filepath.Join("resources", "app", "frontend", "dist"), // Electron packaged
		}
		for _, dir := range candidates {
			if info, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !info.IsDir() {
				frontendDir = dir
				break
			}
		}
	}

	if serveFrontend && frontendDir == "" {
		log.Fatal("--serve 已启用但未找到 frontend/dist 目录，请先运行 npm run build:frontend")
	}

	dbPath := filepath.Join(".", "quality-inspect.db")
	if serveFrontend {
		// 生产模式：数据库必须放在用户可写目录，而非 exe 旁。
		// 原因：安装到 Program Files 后 exe 目录无写权限，SQLite 建库/WAL 会失败导致后端崩溃、Electron 白屏。
		// 优先用用户数据目录（每个平台通用、天然可写）。
		if dataDir, err := userDataDir(); err == nil {
			dbPath = filepath.Join(dataDir, "quality-inspect.db")
			if err := os.MkdirAll(dataDir, 0o755); err == nil {
				// 建好目录后，把模板库复制过来（如果模板在 exe 旁）
				maybeSeedTemplateDB(filepath.Dir(dbPath))
			}
		}
	}
	s, err := store.NewStore(dbPath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer s.Close()
	fmt.Printf("  🗄️  SQLite: %s\n", dbPath)

	router := api.NewRouter(s)

	// 生产模式：serve 前端静态文件
	var handler http.Handler = router
	if serveFrontend {
		absDir, _ := filepath.Abs(frontendDir)
		fmt.Printf("  📦 Serving frontend from: %s\n", absDir)
		handler = withStaticServing(router, absDir)
	}

	// 自动寻找可用端口：先尝试用户指定的端口，被占用就 +1 继续
	actualPort, err := findAvailablePort(port)
	if err != nil {
		log.Fatalf("❌ %v", err)
	}
	if actualPort != port {
		fmt.Printf("  ✅ 已自动切换到可用端口: %d (原 %d 被占用)\n", actualPort, port)
	}

	// 把实际端口写入文件，供 electron / 前端发现
	writePortFile(actualPort)

	server := &http.Server{
		Addr:        fmt.Sprintf(":%d", actualPort),
		Handler:     handler,
		ReadTimeout: 30 * time.Second,
		// WriteTimeout must accommodate the longest scan: AI triage (60s) +
		// deep analysis (up to 3 rounds × 90s with fast-fail). 10 minutes
		// gives ample headroom while preventing truly hung connections.
		WriteTimeout: 10 * time.Minute,
		IdleTimeout:  120 * time.Second,
	}

	// Start server in a goroutine
	go func() {
		fmt.Printf("\n")
		fmt.Printf("  ╔══════════════════════════════════════════╗\n")
		fmt.Printf("  ║          QI 代码质量检查工具              ║\n")
		fmt.Printf("  ║        Code Quality Inspector            ║\n")
		fmt.Printf("  ╠══════════════════════════════════════════╣\n")
		fmt.Printf("  ║  Server:  http://localhost:%-14d║\n", actualPort)
		fmt.Printf("  ║  API:     http://localhost:%-5d/api      ║\n", actualPort)
		if serveFrontend {
			fmt.Printf("  ║  Frontend in same origin (no CORS)       ║\n")
		}
		fmt.Printf("  ╠══════════════════════════════════════════╣\n")
		fmt.Printf("  ║  Endpoints:                              ║\n")
		fmt.Printf("  ║    GET  /api/rules/builtin               ║\n")
		fmt.Printf("  ║    POST /api/rules/parse-md              ║\n")
		fmt.Printf("  ║    POST /api/scan                        ║\n")
		fmt.Printf("  ║    POST /api/scan/ai                     ║\n")
		fmt.Printf("  ║    GET  /api/scan/progress (SSE)         ║\n")
		fmt.Printf("  ║    GET  /api/project/detect              ║\n")
		fmt.Printf("  ║    GET  /api/quality/report              ║\n")
		fmt.Printf("  ║    POST /api/report/export               ║\n")
		fmt.Printf("  ║    POST /api/config/ai                   ║\n")
		fmt.Printf("  ╚══════════════════════════════════════════╝\n")
		fmt.Printf("\n")

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("\nShutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	fmt.Println("Server stopped gracefully")
}

// userDataDir 返回适合存放用户数据的目录：
//   - Windows: %APPDATA%/QualityInspect  （如 C:\Users\<user>\AppData\Roaming\QualityInspect）
//   - macOS:   ~/Library/Application Support/QualityInspect
//   - Linux:   ~/.config/QualityInspect
// 与 Electron app.getPath('userData') 语义一致，保证生产模式下数据库可写。
func userDataDir() (string, error) {
	if p := os.Getenv("QUALITY_INSPECT_DATA_DIR"); p != "" {
		return p, nil
	}

	var base string
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("APPDATA")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, "AppData", "Roaming")
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "Library", "Application Support")
	default: // linux
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "QualityInspect"), nil
}

// maybeSeedTemplateDB 若用户数据目录还没有数据库，且存在模板库，则复制一份作为初始库。
func maybeSeedTemplateDB(dataDir string) {
	templatePath := filepath.Join(dataDir, "quality-inspect.db.template")
	// 模板库候选路径依次尝试：
	//   1. exe 同目录（开发/构建后 dist-backend 场景）
	//   2. resources/backend/（electron-builder extraResources 打包目标，exe 通常在 resources 的兄弟目录，故上两级）
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates := []string{
			filepath.Join(exeDir, "quality-inspect.db.template"),
			filepath.Join(exeDir, "..", "resources", "backend", "quality-inspect.db.template"),
		}
		for _, tpl := range candidates {
			if _, err := os.Stat(tpl); err == nil {
				templatePath = tpl
				break
			}
		}
	}

	dbPath := filepath.Join(dataDir, "quality-inspect.db")
	if _, err := os.Stat(dbPath); err == nil {
		return // 数据库已存在
	}
	if _, err := os.Stat(templatePath); err != nil {
		return // 无模板，由 NewStore 自行创建空库
	}

	in, err := os.Open(templatePath)
	if err != nil {
		return
	}
	defer in.Close()
	out, err := os.OpenFile(dbPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		// 复制失败不致命，NewStore 仍会创建空库
		_ = os.Remove(dbPath)
	}
}

// withStaticServing wraps the API router with static file serving.
// Non-API paths go to the frontend dist directory; unmatched paths fallback to index.html (SPA).
func withStaticServing(apiHandler http.Handler, distDir string) http.Handler {
	fs := http.FileServer(http.Dir(distDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// API 路径全部交给后端路由
		if strings.HasPrefix(r.URL.Path, "/api/") {
			apiHandler.ServeHTTP(w, r)
			return
		}

		// SSE 端点
		if r.URL.Path == "/api/scan/progress" {
			apiHandler.ServeHTTP(w, r)
			return
		}

		// 尝试匹配文件系统中的文件
		target := filepath.Join(distDir, r.URL.Path)
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			// 设置 MIME type（尤其 .js/.css/.svg）
			switch {
			case strings.HasSuffix(target, ".js"):
				w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			case strings.HasSuffix(target, ".css"):
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
			case strings.HasSuffix(target, ".svg"):
				w.Header().Set("Content-Type", "image/svg+xml")
			}
			fs.ServeHTTP(w, r)
			return
		}

		// SPA 回退：所有非文件请求返回 index.html
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeFile(w, r, filepath.Join(distDir, "index.html"))
	})
}

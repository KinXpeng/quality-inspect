package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"quality-inspect/internal/api"
	"quality-inspect/internal/store"
)

const (
	defaultPort = 9527
)

func main() {
	port := defaultPort
	serveFrontend := false
	frontendDir := ""

	// 命令行参数
	flag.IntVar(&port, "port", defaultPort, "HTTP server port")
	flag.BoolVar(&serveFrontend, "serve", false, "Serve built frontend (dist) from disk")
	flag.StringVar(&frontendDir, "frontend-dir", "", "Frontend dist directory (default: auto-detect)")
	flag.Parse()

	// 环境变量覆盖
	if envPort := os.Getenv("PORT"); envPort != "" {
		fmt.Sscanf(envPort, "%d", &port)
	}
	if os.Getenv("QCHECK_SERVE") == "true" {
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

	dbPath := filepath.Join(".", "qcheck.db")
	if serveFrontend {
		// In bundled mode, put db next to the executable
		if exe, err := os.Executable(); err == nil {
			dbPath = filepath.Join(filepath.Dir(exe), "qcheck.db")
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

	server := &http.Server{
		Addr:        fmt.Sprintf(":%d", port),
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
		fmt.Printf("  ║  Server:  http://localhost:%-14d║\n", port)
		fmt.Printf("  ║  API:     http://localhost:%-5d/api      ║\n", port)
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

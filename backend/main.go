package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"quality-inspect/internal/api"
)

const (
	defaultPort = 9527
)

func main() {
	port := defaultPort

	// Check for PORT environment variable
	if envPort := os.Getenv("PORT"); envPort != "" {
		fmt.Sscanf(envPort, "%d", &port)
	}

	router := api.NewRouter()

	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", port),
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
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
		fmt.Printf("  ╠══════════════════════════════════════════╣\n")
		fmt.Printf("  ║  Endpoints:                              ║\n")
		fmt.Printf("  ║    GET  /api/rules/builtin               ║\n")
		fmt.Printf("  ║    POST /api/rules/parse-md              ║\n")
		fmt.Printf("  ║    PUT  /api/rules/update                ║\n")
		fmt.Printf("  ║    POST /api/scan                        ║\n")
		fmt.Printf("  ║    GET  /api/project/detect              ║\n")
		fmt.Printf("  ║    GET  /api/quality/report              ║\n")
		fmt.Printf("  ║    GET  /api/quality/improvements        ║\n")
		fmt.Printf("  ║    GET  /api/history                     ║\n")
		fmt.Printf("  ║    POST /api/report/export               ║\n")
		fmt.Printf("  ║    GET  /api/profiles                    ║\n")
		fmt.Printf("  ║    POST /api/profiles                    ║\n")
		fmt.Printf("  ║    DELETE /api/profiles/:id              ║\n")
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

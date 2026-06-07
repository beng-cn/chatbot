package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"

	"chatbot/config"
	"chatbot/handler"
	"chatbot/service"
	"chatbot/session"
)

//go:embed static/*
var staticFiles embed.FS

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize services
	sessionStore := session.NewStore()
	aiSvc := service.NewAIService(cfg.APIKey, cfg.APIBaseURL, cfg.APIProvider, cfg.Model, cfg.SystemPrompt)

	// Initialize handlers
	chatHandler := handler.NewChatHandler(sessionStore, aiSvc)

	// Set up routes
	mux := http.NewServeMux()

	// API routes
	mux.HandleFunc("/api/chat", chatHandler.HandleChat)
	mux.HandleFunc("/api/health", chatHandler.HandleHealth)

	// Serve static files (embedded)
	staticFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatalf("Failed to create static sub-filesystem: %v", err)
	}
	mux.Handle("/", http.FileServer(http.FS(staticFS)))

	// Apply middleware
	var h http.Handler = mux
	h = handler.LoggingMiddleware(h)
	h = handler.CORSMiddleware(h)

	// Start server
	addr := ":" + cfg.Port
	log.Printf("🚀 Chatbot server starting on http://localhost%s", addr)
	log.Printf("   Provider: %s | Model: %s", cfg.APIProvider, cfg.Model)
	log.Printf("   Press Ctrl+C to stop")

	if err := http.ListenAndServe(addr, h); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

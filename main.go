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
	// 加载配置
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// 初始化服务
	sessionStore := session.NewStore()
	aiSvc := service.NewAIService(cfg.APIKey, cfg.APIBaseURL, cfg.APIProvider, cfg.Model, cfg.SystemPrompt)

	// 初始化 handler
	chatHandler := handler.NewChatHandler(sessionStore, aiSvc)

	// 注册路由
	mux := http.NewServeMux()

	// API 路由
	mux.HandleFunc("/api/chat", chatHandler.HandleChat)
	mux.HandleFunc("/api/health", chatHandler.HandleHealth)

	// 提供嵌入的静态文件服务
	staticFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatalf("创建静态文件子系统失败: %v", err)
	}
	mux.Handle("/", http.FileServer(http.FS(staticFS)))

	// 应用中间件
	var h http.Handler = mux
	h = handler.LoggingMiddleware(h)
	h = handler.CORSMiddleware(h)

	// 启动服务器
	addr := ":" + cfg.Port
	log.Printf("🚀 聊天机器人服务器启动于 http://localhost%s", addr)
	log.Printf("   Provider: %s | Model: %s", cfg.APIProvider, cfg.Model)
	log.Printf("   按 Ctrl+C 停止")

	if err := http.ListenAndServe(addr, h); err != nil {
		log.Fatalf("服务器启动失败: %v", err)
	}
}

package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"inkwell/config"
	"inkwell/db"
	"inkwell/handlers"
)

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	cfg := config.Load()

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		slog.Error("数据库初始化失败", "err", err)
		os.Exit(1)
	}
	defer database.Close()

	handlers.InitProviders(cfg.GroqAPIKey)

	renderer := handlers.NewRenderer()
	wordHandler := handlers.NewWordHandler(database, renderer)

	mux := http.NewServeMux()

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	mux.HandleFunc("GET /", wordHandler.List)

	// 已永久下线的页面（复习 / 生词库 / 已掌握 / 高级添加）显式 404，
	// 否则会被 "GET /" 这个兜底路由当成首页渲染
	for _, gone := range []string{"/unmastered", "/mastered", "/review", "/review/next", "/words/add"} {
		mux.HandleFunc("GET "+gone, http.NotFound)
	}
	mux.HandleFunc("POST /words", wordHandler.Create)
	mux.HandleFunc("POST /api/words/with-ai", wordHandler.CreateWithAI)
	mux.HandleFunc("GET /words/{id}", wordHandler.Detail)
	mux.HandleFunc("POST /words/{id}/star", wordHandler.Star)
	mux.HandleFunc("DELETE /words/{id}", wordHandler.Delete)
	mux.HandleFunc("GET /words/{id}/ai", wordHandler.GetAI)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      corsMiddleware(handlers.CacheControl(handlers.Gzip(mux))),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 45 * time.Second,
	}

	go func() {
		slog.Info("启动服务", "addr", "http://localhost:"+cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("服务器错误", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("正在关闭服务...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}

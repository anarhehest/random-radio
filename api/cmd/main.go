package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anarhehest/random-radio/internal/fetcher"
	"github.com/anarhehest/random-radio/internal/handler"
	"github.com/anarhehest/random-radio/internal/radio"
)

func main() {
	port := getEnv("PORT", "8000")
	fetcherDir := getEnv("FETCHER_DIR", "../fetcher")
	webDir := getEnv("WEB_DIR", "../web")
	socketPath := getEnv("FETCHER_SOCKET", "/tmp/random-radio-fetcher.sock")

	appCtx, stopApp := context.WithCancel(context.Background())
	defer stopApp()

	fetcherClient := fetcher.NewClient(socketPath)
	radioState := radio.NewState(fetcherClient)
	reactionHub := radio.NewReactionHub()
	go radioState.RunLoop(appCtx)

	radioHandler := handler.NewRadioHandler(radioState, reactionHub)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/stream", radioHandler.Stream)
	mux.HandleFunc("GET /api/events", radioHandler.Events)
	mux.HandleFunc("GET /api/now-playing", radioHandler.GetNowPlaying)
	mux.HandleFunc("POST /api/react", radioHandler.React)

	fileServer := http.FileServer(http.Dir(webDir))
	mux.Handle("/", fileServer)

	srv := &http.Server{
		Addr:        ":" + port,
		Handler:     mux,
		ReadTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("starting http api server", "port", port, "fetcher_dir", fetcherDir, "web_dir", webDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down the server")
	stopApp()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("forced shutdown", "error", err)
	}
	slog.Info("server stopped")
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

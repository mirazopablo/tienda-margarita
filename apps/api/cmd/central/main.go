package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tiendas-multiples/api/internal/central"
	"tiendas-multiples/api/internal/middleware"
)

var (
	AppVersion = "dev"
	GitCommit  = "local"
	BuildTime  = "unknown"
)

func main() {
	port := getEnvOrDefault("CENTRAL_PORT", "8081")
	dataDir := getEnvOrDefault("CENTRAL_DATA_DIR", "./central-data")
	publicBaseURL := os.Getenv("PUBLIC_BASE_URL")
	corsOrigin := getEnvOrDefault("CORS_ORIGIN", "http://localhost:3000")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	h := central.NewHandler(dataDir, publicBaseURL)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":   "ok",
			"service":  "central",
			"version":  AppVersion,
			"commit":   GitCommit,
			"built_at": BuildTime,
		})
	})

	mux.HandleFunc("POST /api/v1/mobile/resolve-store", h.ResolveStore)
	mux.HandleFunc("GET /ota/manifest", h.GetOTAManifest)
	mux.HandleFunc("GET /ota/assets/", h.ServeOTAAsset)
	mux.HandleFunc("GET /app/version", h.GetAppVersion)
	mux.HandleFunc("GET /app/apk/{file}", h.ServeAPK)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           middleware.CORS(corsOrigin, mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Central mobile service listening on :%s (data_dir=%s)", port, dataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("central server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}

func getEnvOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}


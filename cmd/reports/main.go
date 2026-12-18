package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/KoIvRo/backend/internal/database"
	"github.com/KoIvRo/backend/internal/handler"
	"github.com/KoIvRo/backend/internal/logging"
	"github.com/KoIvRo/backend/internal/repository"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := logging.New(os.Stdout)
	cfg, err := database.PoolConfigFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	stats := repository.NewPostgresClassRepository(pool)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		data, err := stats.MostAttended(r.Context())
		if err != nil {
			http.Error(w, "reports unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(data)
	})
	logger.Info("reports_started", "event", "reports_started")
	log.Fatal(http.ListenAndServe(":8001", handler.LoggingMiddleware(logger, mux)))
}

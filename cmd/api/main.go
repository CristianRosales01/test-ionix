package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"time"

	"gov.cl/task-service/internal/adapters/db/postgres"
	httpadapter "gov.cl/task-service/internal/adapters/http"
	"gov.cl/task-service/internal/usecase"

	"github.com/jackc/pgx/v4/pgxpool"
)

func mustEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("missing environment variable: %s", name)
	}
	return value
}

func main() {
	ctx := context.Background()

	db, err := pgxpool.Connect(ctx, mustEnv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	conn, err := db.Acquire(ctx)
	if err != nil {
		log.Fatal(err)
	}
	conn.Release()

	ttlMinutes := 60
	if value := os.Getenv("JWT_TTL_MINUTES"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			log.Fatalf("invalid JWT_TTL_MINUTES: %v", err)
		}
		ttlMinutes = parsed
	}

	repo := postgres.NewPostgresRepository(db)
	uc := usecase.New(repo, repo, repo, mustEnv("JWT_SECRET"), time.Duration(ttlMinutes)*time.Minute)

	handler := httpadapter.NewHandler(uc)
	router := handler.Router()

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}

	if err := router.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}

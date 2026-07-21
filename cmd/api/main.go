package main

import (
	"log"
	"os"
	"strconv"
	"time"

	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gov.cl/task-service/internal/adapters/db/postgres"
	httpadapter "gov.cl/task-service/internal/adapters/http"
	"gov.cl/task-service/internal/usecase"
)

func mustEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("missing environment variable: %s", name)
	}
	return value
}

func main() {
	dsn := mustEnv("DATABASE_URL")
	gormDB, err := gorm.Open(pgdriver.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal(err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer sqlDB.Close()

	ttlMinutes := 60
	if value := os.Getenv("JWT_TTL_MINUTES"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			log.Fatalf("invalid JWT_TTL_MINUTES: %v", err)
		}
		ttlMinutes = parsed
	}

	repo := postgres.NewPostgresRepository(gormDB)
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

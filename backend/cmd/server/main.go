package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // embed timezone data: the alpine image has none

	"seatbooking/internal/api"
	"seatbooking/internal/booking"
	"seatbooking/internal/catalog"
	"seatbooking/internal/config"
	"seatbooking/internal/db"
	"seatbooking/internal/seed"
)

func main() {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	if cfg.SeedData {
		loc, err := time.LoadLocation(cfg.Timezone)
		if err != nil {
			log.Fatalf("timezone %q: %v", cfg.Timezone, err)
		}
		if err := seed.Run(ctx, pool, loc); err != nil {
			log.Fatalf("seed: %v", err)
		}
	}

	bookingSvc := booking.NewService(pool, cfg.HoldDuration)
	catalogSvc := catalog.NewService(pool)
	go bookingSvc.RunExpirySweeper(ctx, 15*time.Second)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.NewRouter(catalogSvc, bookingSvc, cfg.AllowedOrigin),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	log.Printf("API listening on :%s (hold duration %s)", cfg.Port, cfg.HoldDuration)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server: %v", err)
	}
}

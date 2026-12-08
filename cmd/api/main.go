package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"movie-booking-system/internal/config"
	"movie-booking-system/internal/database"
	"movie-booking-system/internal/handler"
	"movie-booking-system/internal/middleware"
	"movie-booking-system/internal/repository"
	"movie-booking-system/internal/service"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	pool, err := database.ConnectDB(cfg)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer pool.Close()

	userRepo := repository.NewUserRepo(pool)
	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	authHandler := handler.NewAuthHandler(authService)

	movieRepo := repository.NewMovieRepo(pool)
	theatreRepo := repository.NewTheatreRepo(pool)
	screenRepo := repository.NewScreenRepo(pool)
	showRepo := repository.NewShowRepo(pool)
	bookingRepo := repository.NewBookingRepo(pool)
	bookingService := service.NewBookingService(bookingRepo)
	adminCatalogueHandler := handler.NewAdminCatalogueHandler(movieRepo, theatreRepo, screenRepo, showRepo)
	browseHandler := handler.NewBrowseHandler(movieRepo, showRepo)
	bookingHandler := handler.NewBookingHandler(bookingService)

	requireAuth := middleware.RequireAuth(authService)
	adminOnly := func(h http.HandlerFunc) http.Handler {
		return requireAuth(middleware.RequireAdmin(h))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/register", authHandler.Register)
	mux.HandleFunc("POST /auth/login", authHandler.Login)
	mux.HandleFunc("GET /movies", browseHandler.ListMovies)
	mux.HandleFunc("GET /movies/{id}/shows", browseHandler.ListMovieShows)
	mux.HandleFunc("GET /shows/{id}/seats", browseHandler.ListShowSeats)
	mux.Handle("POST /bookings", requireAuth(http.HandlerFunc(bookingHandler.CreateBooking)))
	mux.Handle("GET /bookings/{id}", requireAuth(http.HandlerFunc(bookingHandler.GetBookingByID)))
	mux.Handle("POST /bookings/{id}/confirm", requireAuth(http.HandlerFunc(bookingHandler.ConfirmBooking)))
	mux.Handle("DELETE /bookings/{id}", requireAuth(http.HandlerFunc(bookingHandler.CancelBooking)))
	mux.Handle("POST /admin/movies", adminOnly(adminCatalogueHandler.CreateMovie))
	mux.Handle("POST /admin/theatres", adminOnly(adminCatalogueHandler.CreateTheatre))
	mux.Handle("POST /admin/screens", adminOnly(adminCatalogueHandler.CreateScreen))
	mux.Handle("POST /admin/shows", adminOnly(adminCatalogueHandler.CreateShow))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		if err := pool.Ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"status": "unhealthy",
				"error":  "database unreachable",
			})
			return
		}

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status": "ok",
		})
	})

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("server listening on :%s", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	log.Println("server stopped")
}

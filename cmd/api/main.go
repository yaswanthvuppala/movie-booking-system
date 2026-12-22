package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"movie-booking-system/internal/config"
	"movie-booking-system/internal/database"
	"movie-booking-system/internal/domain"
	"movie-booking-system/internal/handler"
	"movie-booking-system/internal/lock"
	"movie-booking-system/internal/middleware"
	"movie-booking-system/internal/notification"
	"movie-booking-system/internal/payment"
	"movie-booking-system/internal/repository"
	"movie-booking-system/internal/service"
	"movie-booking-system/internal/worker"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	initLogger(cfg.LogLevel)

	pool, err := database.ConnectDB(cfg)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer pool.Close()
	log.Printf("connected to PostgreSQL (%s:%s/%s)", cfg.DBHost, cfg.DBPort, cfg.DBName)

	rdb, err := database.ConnectRedis(cfg)
	if err != nil {
		log.Printf("warning: failed to connect to redis (%v); continuing without seatmap cache", err)
	} else {
		defer rdb.Close()
		log.Printf("connected to Redis (%s)", cfg.RedisAddr)
	}

	userRepo := repository.NewUserRepo(pool)
	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	authService.ConfigureGoogleAuth(cfg.GoogleClientID, service.NewGoogleTokenVerifier())

	var emailSender notification.EmailSender
	switch {
	case cfg.SMTPHost != "" && cfg.SMTPUser != "" && cfg.SMTPPass != "":
		emailSender = notification.NewSMTPEmailSender(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass, cfg.EmailFrom)
		slog.Info("email sender: SMTP", "host", cfg.SMTPHost, "port", cfg.SMTPPort)
	case cfg.ResendAPIKey != "":
		if cfg.SMTPHost != "" || cfg.SMTPUser != "" || cfg.SMTPPass != "" {
			slog.Warn("incomplete SMTP configuration; falling back to Resend")
		}
		emailSender = notification.NewResendEmailSender(cfg.ResendAPIKey, cfg.EmailFrom)
		log.Println("email sender: Resend")
	default:
		if cfg.SMTPHost != "" || cfg.SMTPUser != "" || cfg.SMTPPass != "" {
			slog.Warn("incomplete SMTP configuration; falling back to LogEmailSender")
		}
		emailSender = notification.NewLogEmailSender()
		log.Println("email sender: LogEmailSender (local dev fallback)")
	}
	if err := authService.ConfigureOTP(rdb, cfg.OTPSecret, emailSender); err != nil {
		log.Fatalf("invalid OTP configuration: %v", err)
	}

	seedCtx, seedCancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := authService.EnsureAdminSeed(seedCtx, cfg.AdminName, cfg.AdminEmail, cfg.AdminPassword); err != nil {
		log.Printf("warning: failed to seed platform admin account: %v", err)
	}
	seedCancel()
	authHandler := handler.NewAuthHandler(authService)

	movieRepo := repository.NewMovieRepo(pool)
	theatreRepo := repository.NewTheatreRepo(pool)
	screenRepo := repository.NewScreenRepo(pool)
	showRepo := repository.NewShowRepo(pool)
	bookingRepo := repository.NewBookingRepo(pool)
	paymentRepo := repository.NewPaymentRepo(pool)
	cityRepo := repository.NewCityRepo(pool)

	var seatLockProvider domain.SeatLockProvider
	if rdb != nil {
		seatLockProvider = lock.NewRedisSeatLockProvider(rdb)
	}

	var paymentGateway domain.PaymentGateway
	webhookSecret := cfg.WebhookSecret
	if strings.TrimSpace(cfg.RazorpayKeyID) != "" {
		paymentGateway = payment.NewRazorpayGateway(cfg.RazorpayKeyID, cfg.RazorpayKeySecret, cfg.RazorpayWebhookSecret)
		if strings.TrimSpace(cfg.RazorpayWebhookSecret) != "" {
			webhookSecret = cfg.RazorpayWebhookSecret
		}
		log.Println("payment gateway: Razorpay")
	} else {
		paymentGateway = payment.NewMockPaymentGateway()
		log.Println("payment gateway: Mock")
	}

	seatEventPublisher := service.NewRedisSeatEventPublisher(rdb)
	partnerService := service.NewPartnerService(theatreRepo, screenRepo, showRepo)
	bookingService := service.NewBookingService(bookingRepo, seatLockProvider, rdb)
	bookingService.SetSeatEventPublisher(seatEventPublisher)
	paymentService := service.NewPaymentService(paymentRepo, paymentGateway, seatLockProvider, rdb, webhookSecret)
	paymentService.SetSeatEventPublisher(seatEventPublisher)
	showService := service.NewShowService(showRepo, rdb)

	adminCatalogueHandler := handler.NewAdminCatalogueHandler(movieRepo, theatreRepo, cityRepo)
	partnerHandler := handler.NewPartnerHandler(partnerService)
	browseHandler := handler.NewBrowseHandler(movieRepo, showService, cityRepo)
	showHandler := handler.NewShowHandler(rdb)
	bookingHandler := handler.NewBookingHandler(bookingService)
	paymentHandler := handler.NewPaymentHandler(paymentService)

	requireAuth := middleware.RequireAuth(authService)
	withRole := func(role domain.Role, h http.HandlerFunc) http.Handler {
		return requireAuth(middleware.RequireRoles(role)(h))
	}
	bookingsRateLimit := middleware.RateLimit(rdb, "bookings", cfg.RateLimitBookings, time.Minute)
	seatsRateLimit := middleware.RateLimit(rdb, "shows_seats", cfg.RateLimitShowsSeats, time.Minute)

	mux := http.NewServeMux()

	// Health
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

		redisStatus := "unavailable"
		if rdb != nil {
			if err := rdb.Ping(ctx).Err(); err == nil {
				redisStatus = "ok"
			}
		}

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status": "ok",
			"redis":  redisStatus,
		})
	})

	// Public auth & browsing routes (/api/v1/...)
	mux.HandleFunc("POST /api/v1/auth/register", authHandler.Register)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/v1/auth/google", authHandler.GoogleLogin)
	mux.HandleFunc("POST /api/v1/auth/otp/send", authHandler.SendOTP)
	mux.HandleFunc("POST /api/v1/auth/otp/verify", authHandler.VerifyOTP)
	mux.HandleFunc("GET /api/v1/cities", browseHandler.ListCities)
	mux.HandleFunc("GET /api/v1/movies", browseHandler.ListMovies)
	mux.HandleFunc("GET /api/v1/movies/{id}/shows", browseHandler.ListMovieShows)
	mux.Handle("GET /api/v1/shows/{id}/seats", seatsRateLimit(http.HandlerFunc(browseHandler.ListShowSeats)))
	mux.HandleFunc("GET /api/v1/shows/{id}/seats/stream", showHandler.StreamShowSeats)

	// Authenticated profile routes (all roles)
	mux.Handle("GET /api/v1/profile", requireAuth(http.HandlerFunc(authHandler.GetProfile)))
	mux.Handle("PATCH /api/v1/profile", requireAuth(http.HandlerFunc(authHandler.UpdateProfile)))

	// Customer booking routes (/api/v1/...)
	mux.Handle("GET /api/v1/bookings", withRole(domain.RoleCustomer, bookingHandler.ListBookings))
	mux.Handle("POST /api/v1/bookings", requireAuth(middleware.RequireRoles(domain.RoleCustomer)(bookingsRateLimit(http.HandlerFunc(bookingHandler.CreateBooking)))))
	mux.Handle("GET /api/v1/bookings/{id}", withRole(domain.RoleCustomer, bookingHandler.GetBookingByID))
	mux.Handle("POST /api/v1/bookings/{id}/confirm", withRole(domain.RoleCustomer, bookingHandler.ConfirmBooking))
	mux.Handle("POST /api/v1/bookings/{id}/payment", withRole(domain.RoleCustomer, paymentHandler.InitiatePayment))
	mux.Handle("POST /api/v1/payments/verify", withRole(domain.RoleCustomer, paymentHandler.VerifyPaymentCallback))
	mux.Handle("DELETE /api/v1/bookings/{id}", withRole(domain.RoleCustomer, bookingHandler.CancelBooking))

	// Payment gateway webhook routes (HMAC-SHA256 authenticated)
	mux.HandleFunc("POST /api/v1/webhooks/payment", paymentHandler.HandleWebhook)
	mux.HandleFunc("POST /api/v1/webhooks/razorpay", paymentHandler.HandleRazorpayWebhook)

	// Partner theatre, screen, and show routes (/api/v1/partner/...)
	mux.Handle("GET /api/v1/partner/theatres", withRole(domain.RolePartner, partnerHandler.ListTheatres))
	mux.Handle("POST /api/v1/partner/theatres", withRole(domain.RolePartner, partnerHandler.CreateTheatre))
	mux.Handle("POST /api/v1/partner/screens", withRole(domain.RolePartner, partnerHandler.CreateScreen))
	mux.Handle("POST /api/v1/partner/shows", withRole(domain.RolePartner, partnerHandler.CreateShow))

	// Platform admin routes (/api/v1/admin/...)
	mux.Handle("POST /api/v1/admin/cities", withRole(domain.RolePlatformAdmin, adminCatalogueHandler.CreateCity))
	mux.Handle("POST /api/v1/admin/movies", withRole(domain.RolePlatformAdmin, adminCatalogueHandler.CreateMovie))
	mux.Handle("POST /api/v1/admin/movies/{id}/poster", withRole(domain.RolePlatformAdmin, adminCatalogueHandler.UploadMoviePoster))
	mux.Handle("GET /api/v1/admin/theatres", withRole(domain.RolePlatformAdmin, adminCatalogueHandler.ListTheatres))
	mux.Handle("PATCH /api/v1/admin/theatres/{id}/status", withRole(domain.RolePlatformAdmin, adminCatalogueHandler.UpdateTheatreStatus))

	// Local uploaded poster static serving
	mux.Handle("GET /uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("uploads"))))

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           middleware.RequestLogger(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	notificationHandler := worker.NewNotificationHandlerWithGateway(paymentGateway)
	outboxRelay := worker.NewOutboxRelay(pool, notificationHandler, 4)
	holdExpirySweeper := worker.NewHoldExpirySweeper(pool, rdb, seatEventPublisher, 5*time.Second)

	var relayWg sync.WaitGroup
	relayWg.Add(2)
	go func() {
		defer relayWg.Done()
		outboxRelay.Start(ctx)
	}()
	go func() {
		defer relayWg.Done()
		holdExpirySweeper.Start(ctx)
	}()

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
	relayWg.Wait()
	paymentService.WaitPendingRefunds()
	log.Println("server stopped")
}

func initLogger(levelStr string) {
	var lvl slog.Level
	switch strings.ToUpper(strings.TrimSpace(levelStr)) {
	case "DEBUG":
		lvl = slog.LevelDebug
	case "WARN", "WARNING":
		lvl = slog.LevelWarn
	case "ERROR":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl})))
}

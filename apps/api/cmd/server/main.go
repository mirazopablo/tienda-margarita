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

	"github.com/jackc/pgx/v5/pgxpool"

	"tiendas-multiples/api/internal/auth"
	"tiendas-multiples/api/internal/config"
	"tiendas-multiples/api/internal/handler"
	"tiendas-multiples/api/internal/middleware"
	"tiendas-multiples/api/internal/notify"
	"tiendas-multiples/api/internal/repository"
	"tiendas-multiples/api/internal/storage"
)

var (
	AppVersion = "dev"
	GitCommit  = "local"
	BuildTime  = "unknown"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database pool error: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("database ping error: %v", err)
	}

	store, err := storage.NewLocalStorage(cfg.UploadDir)
	if err != nil {
		log.Fatalf("storage init error: %v", err)
	}

	catalogRepo := repository.NewCatalogRepository(pool)
	catalogAdminRepo := repository.NewCatalogAdminRepository(pool)
	orderRepo := repository.NewOrderRepository(pool)
	authRepo := repository.NewAuthRepository(pool)
	pushRepo := repository.NewPushTokenRepository(pool)
	reviewRepo := repository.NewReviewRepository(pool)
	currentAccountRepo := repository.NewCurrentAccountRepository(pool)
	promotionRepo := repository.NewPromotionRepository(pool)

	tgNotifier := notify.NewTelegramNotifier(cfg.TelegramBotToken, cfg.TelegramChatID)
	if tgNotifier.Enabled() {
		log.Println("Telegram bot notifications enabled")
	}
	fcmNotifier := notify.NewFCMNotifier(cfg.FCMProjectID, cfg.FCMClientEmail, cfg.FCMPrivateKey, pushRepo)
	if fcmNotifier.Enabled() {
		log.Println("FCM push notifications enabled")
	}
	dispatcher := notify.NewChannelDispatcher(tgNotifier, fcmNotifier, catalogRepo.GetNotificationChannel)

	catalogHandler := handler.NewCatalogHandler(catalogRepo, handler.BrandingDefaults{
		StorefrontURL: cfg.StorefrontURL,
		LogoURL:       cfg.DefaultLogoURL,
		Primary:       cfg.ThemePrimary,
		Secondary:     cfg.ThemeSecondary,
		Accent:        cfg.ThemeAccent,
		Background:    cfg.ThemeBackground,
	})
	catalogAdminHandler := handler.NewCatalogAdminHandler(catalogAdminRepo, store)
	orderHandler := handler.NewOrderHandler(orderRepo, store, dispatcher)
	reviewHandler := handler.NewReviewHandler(reviewRepo, dispatcher, cfg.StorefrontURL)
	currentAccountHandler := handler.NewCurrentAccountHandler(currentAccountRepo, catalogRepo)
	promotionHandler := handler.NewPromotionHandler(promotionRepo)
	notify.StartCurrentAccountReminderWorker(ctx, currentAccountRepo.TryClaimDailyReminderRun, dispatcher, 9, 15*time.Minute)
	adminHandler := handler.NewAdminHandler(
		orderRepo,
		authRepo,
		pushRepo,
		store,
		cfg.JWTSecret,
		cfg.CookieSecure,
		cfg.AccessTokenTTL,
		cfg.RefreshTokenTTL,
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.Ping(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status":  "unhealthy",
				"version": AppVersion,
				"commit":  GitCommit,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status":   "ok",
			"version":  AppVersion,
			"commit":   GitCommit,
			"built_at": BuildTime,
		})
	})

	// Public catalog & store endpoints
	mux.HandleFunc("GET /api/v1/store/settings", catalogHandler.GetStoreSettings)
	mux.HandleFunc("GET /api/v1/store/bootstrap", catalogHandler.GetStoreBootstrap)
	mux.HandleFunc("GET /api/v1/categories", catalogHandler.ListCategories)
	mux.HandleFunc("GET /api/v1/products", catalogHandler.ListProducts)
	mux.HandleFunc("GET /api/v1/products/{slug}", catalogHandler.GetProductBySlug)
	mux.HandleFunc("GET /api/v1/promotions/active", promotionHandler.ListActivePublic)
	mux.HandleFunc("GET /api/v1/promotions/coupon", promotionHandler.LookupCoupon)
	mux.HandleFunc("POST /api/v1/promotions/preview", promotionHandler.PreviewCart)

	// Public checkout & receipt upload endpoints
	mux.HandleFunc("POST /api/v1/orders", orderHandler.CreateOrder)
	mux.HandleFunc("GET /api/v1/orders/{orderNumber}", orderHandler.GetPublicOrder)
	mux.HandleFunc("POST /api/v1/orders/{orderNumber}/receipt", orderHandler.UploadReceipt)

	// Public verified review endpoints (passwordless)
	mux.HandleFunc("GET /api/v1/reviews", reviewHandler.ListPublicReviews)
	mux.HandleFunc("GET /api/v1/reviews/invite/{token}", reviewHandler.GetInvite)
	mux.HandleFunc("POST /api/v1/reviews/invite/{token}", reviewHandler.SubmitInviteReviews)
	mux.HandleFunc("POST /api/v1/reviews/verify-order", reviewHandler.VerifyOrder)

	// Admin auth (public login/refresh/logout)
	mux.HandleFunc("POST /api/v1/admin/auth/login", adminHandler.Login)
	mux.HandleFunc("POST /api/v1/admin/auth/refresh", adminHandler.Refresh)
	mux.HandleFunc("POST /api/v1/admin/auth/logout", adminHandler.Logout)

	// Admin/Staff protected routes
	adminMux := http.NewServeMux()
	adminMux.HandleFunc("GET /api/v1/admin/auth/me", adminHandler.Me)
	adminMux.HandleFunc("GET /api/v1/admin/orders", adminHandler.ListOrders)
	adminMux.HandleFunc("POST /api/v1/admin/orders/express", adminHandler.CreateExpressOrder)
	adminMux.HandleFunc("PATCH /api/v1/admin/orders/{id}/status", adminHandler.UpdateOrderStatus)
	adminMux.HandleFunc("POST /api/v1/admin/orders/{id}/review-invite", reviewHandler.CreateOrderReviewInvite)
	adminMux.HandleFunc("GET /api/v1/admin/reviews", reviewHandler.ListAdminReviews)
	adminMux.HandleFunc("PATCH /api/v1/admin/reviews/{id}/reply", reviewHandler.ReplyToReview)
	adminMux.HandleFunc("PATCH /api/v1/admin/reviews/{id}/visibility", auth.RequireAdminOnly(reviewHandler.UpdateReviewVisibility))
	adminMux.HandleFunc("GET /api/v1/admin/current-accounts", currentAccountHandler.ListAccounts)
	adminMux.HandleFunc("POST /api/v1/admin/current-accounts", currentAccountHandler.CreateAccount)
	adminMux.HandleFunc("GET /api/v1/admin/current-accounts/reminders/upcoming", currentAccountHandler.GetUpcomingReminders)
	adminMux.HandleFunc("GET /api/v1/admin/current-accounts/{id}", currentAccountHandler.GetAccountDetail)
	adminMux.HandleFunc("PATCH /api/v1/admin/current-accounts/{id}", currentAccountHandler.UpdateAccount)
	adminMux.HandleFunc("POST /api/v1/admin/current-accounts/{id}/sales", currentAccountHandler.CreateSale)
	adminMux.HandleFunc("POST /api/v1/admin/current-accounts/{id}/payments", currentAccountHandler.RecordPayment)
	adminMux.HandleFunc("POST /api/v1/admin/current-accounts/entries/{entryId}/cancel", auth.RequireAdminOnly(currentAccountHandler.CancelEntry))
	adminMux.HandleFunc("GET /api/v1/admin/promotions", promotionHandler.ListAdmin)
	adminMux.HandleFunc("POST /api/v1/admin/promotions", auth.RequireAdminOnly(promotionHandler.Create))
	adminMux.HandleFunc("PUT /api/v1/admin/promotions/{id}", auth.RequireAdminOnly(promotionHandler.Update))
	adminMux.HandleFunc("PATCH /api/v1/admin/promotions/{id}", auth.RequireAdminOnly(promotionHandler.Update))
	adminMux.HandleFunc("DELETE /api/v1/admin/promotions/{id}", auth.RequireAdminOnly(promotionHandler.Delete))
	adminMux.HandleFunc("GET /api/v1/admin/dashboard/today", adminHandler.GetTodayDashboard)
	adminMux.HandleFunc("PUT /api/v1/admin/store/settings", auth.RequireAdminOnly(adminHandler.UpdateStoreSettings))
	adminMux.HandleFunc("PUT /api/v1/admin/store/branding", auth.RequireAdminOnly(adminHandler.UpdateStoreBranding))
	adminMux.HandleFunc("PUT /api/v1/admin/store/bootstrap-config", auth.RequireAdminOnly(adminHandler.UpdateBootstrapConfig))
	adminMux.HandleFunc("PATCH /api/v1/admin/store/fair-mode", adminHandler.UpdateFairMode)
	adminMux.HandleFunc("POST /api/v1/admin/devices/push-token", adminHandler.RegisterPushToken)
	adminMux.HandleFunc("DELETE /api/v1/admin/devices/push-token", adminHandler.DeletePushToken)
	adminMux.HandleFunc("POST /api/v1/admin/pricing/bulk", auth.RequireAdminOnly(catalogAdminHandler.BulkUpdatePrices))
	adminMux.HandleFunc("GET /api/v1/admin/users", auth.RequireAdminOnly(adminHandler.ListUsers))
	adminMux.HandleFunc("POST /api/v1/admin/users", auth.RequireAdminOnly(adminHandler.CreateUser))
	adminMux.HandleFunc("PATCH /api/v1/admin/users/{id}/status", auth.RequireAdminOnly(adminHandler.UpdateUserStatus))
	adminMux.HandleFunc("GET /api/v1/admin/categories", catalogAdminHandler.ListCategories)
	adminMux.HandleFunc("POST /api/v1/admin/categories", catalogAdminHandler.CreateCategory)
	adminMux.HandleFunc("PUT /api/v1/admin/categories/{id}", catalogAdminHandler.UpdateCategory)
	adminMux.HandleFunc("PATCH /api/v1/admin/categories/{id}", catalogAdminHandler.UpdateCategory)
	adminMux.HandleFunc("DELETE /api/v1/admin/categories/{id}", auth.RequireAdminOnly(catalogAdminHandler.DeleteCategory))
	adminMux.HandleFunc("GET /api/v1/admin/products", catalogAdminHandler.ListProducts)
	adminMux.HandleFunc("GET /api/v1/admin/catalog/sync", catalogAdminHandler.SyncCatalog)
	adminMux.HandleFunc("POST /api/v1/admin/products", catalogAdminHandler.CreateProduct)
	adminMux.HandleFunc("PUT /api/v1/admin/products/{id}", catalogAdminHandler.UpdateProduct)
	adminMux.HandleFunc("DELETE /api/v1/admin/products/{id}", auth.RequireAdminOnly(catalogAdminHandler.DeleteProduct))
	adminMux.HandleFunc("POST /api/v1/admin/products/{id}/variants", catalogAdminHandler.AddVariant)
	adminMux.HandleFunc("GET /api/v1/admin/variants/by-code/{code}", catalogAdminHandler.GetVariantByCode)
	adminMux.HandleFunc("PATCH /api/v1/admin/variants/{id}", catalogAdminHandler.UpdateVariant)
	adminMux.HandleFunc("DELETE /api/v1/admin/variants/{id}", auth.RequireAdminOnly(catalogAdminHandler.DeleteVariant))
	adminMux.HandleFunc("POST /api/v1/admin/uploads", catalogAdminHandler.UploadImage)
	adminMux.HandleFunc("POST /api/v1/admin/products/{id}/images", catalogAdminHandler.AttachProductImage)
	adminMux.HandleFunc("PATCH /api/v1/admin/products/{id}/images/{imageId}", catalogAdminHandler.UpdateProductImage)
	adminMux.HandleFunc("DELETE /api/v1/admin/products/{id}/images/{imageId}", catalogAdminHandler.DeleteProductImage)
	mux.Handle("/api/v1/admin/", auth.RequireBackoffice(cfg.JWTSecret, adminMux))

	fileServer := http.FileServer(http.Dir(cfg.UploadDir))
	mux.Handle("GET /uploads/", http.StripPrefix("/uploads/", fileServer))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           middleware.CORS(cfg.CORSOrigin, mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("API listening on :%s (version=%s commit=%s built_at=%s)", cfg.Port, AppVersion, GitCommit, BuildTime)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

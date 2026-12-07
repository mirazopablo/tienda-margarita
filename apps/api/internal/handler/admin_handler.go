package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"tiendas-multiples/api/internal/auth"
	"tiendas-multiples/api/internal/domain"
	"tiendas-multiples/api/internal/repository"
	"tiendas-multiples/api/internal/storage"
)

// AdminHandler serves authenticated backoffice endpoints.
type AdminHandler struct {
	repo         *repository.OrderRepository
	authRepo     *repository.AuthRepository
	pushRepo     *repository.PushTokenRepository
	storage      storage.StorageProvider
	jwtSecret    string
	cookieSecure bool
	accessTTL    time.Duration
	refreshTTL   time.Duration
}

func NewAdminHandler(
	repo *repository.OrderRepository,
	authRepo *repository.AuthRepository,
	pushRepo *repository.PushTokenRepository,
	storage storage.StorageProvider,
	jwtSecret string,
	cookieSecure bool,
	accessTTL time.Duration,
	refreshTTL time.Duration,
) *AdminHandler {
	return &AdminHandler{
		repo:         repo,
		authRepo:     authRepo,
		pushRepo:     pushRepo,
		storage:      storage,
		jwtSecret:    jwtSecret,
		cookieSecure: cookieSecure,
		accessTTL:    accessTTL,
		refreshTTL:   refreshTTL,
	}
}

type loginRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	DeviceInfo string `json:"device_info"`
}

func (h *AdminHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	user, err := h.authRepo.FindBackofficeUserByEmail(r.Context(), req.Email)
	if err != nil || user.PasswordHash == nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(req.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	accessToken, err := auth.IssueAccessToken(h.jwtSecret, user.ID, user.Email, user.Name, user.Role, h.accessTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue token")
		return
	}

	rawRefresh, refreshHash, err := auth.GenerateRefreshToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue refresh token")
		return
	}

	deviceInfo := strings.TrimSpace(req.DeviceInfo)
	if deviceInfo == "" {
		deviceInfo = r.UserAgent()
	}
	if _, err := h.authRepo.CreateRefreshToken(
		r.Context(),
		user.ID,
		refreshHash,
		deviceInfo,
		time.Now().Add(h.refreshTTL),
	); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist session")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     auth.AdminCookieName,
		Value:    accessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(h.accessTTL),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessToken,
		"refresh_token": rawRefresh,
		"expires_in":    int64(h.accessTTL.Seconds()),
		"token":         accessToken,
		"user":          user,
	})
}

func (h *AdminHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.RefreshToken) == "" {
		writeError(w, http.StatusBadRequest, "refresh_token is required")
		return
	}

	currentHash := auth.HashRefreshToken(req.RefreshToken)
	newRaw, newHash, err := auth.GenerateRefreshToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to rotate refresh token")
		return
	}

	user, _, err := h.authRepo.RotateRefreshToken(
		r.Context(),
		currentHash,
		newHash,
		time.Now().Add(h.refreshTTL),
	)
	if err != nil {
		if errors.Is(err, repository.ErrInvalidRefreshToken) {
			writeError(w, http.StatusUnauthorized, "invalid or expired refresh token")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to refresh session")
		return
	}

	accessToken, err := auth.IssueAccessToken(h.jwtSecret, user.ID, user.Email, user.Name, user.Role, h.accessTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue access token")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessToken,
		"refresh_token": newRaw,
		"expires_in":    int64(h.accessTTL.Seconds()),
		"user":          user,
	})
}

func (h *AdminHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Body != nil {
		var req struct {
			RefreshToken string `json:"refresh_token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil && strings.TrimSpace(req.RefreshToken) != "" {
			_ = h.authRepo.RevokeRefreshToken(r.Context(), auth.HashRefreshToken(req.RefreshToken))
		}
	}

	http.SetCookie(w, &http.Cookie{
		Name:     auth.AdminCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *AdminHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"id":    claims.UserID,
		"email": claims.Email,
		"name":  claims.Name,
		"role":  claims.Role,
	})
}

func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.authRepo.ListBackofficeUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load users")
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (h *AdminHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Email) == "" || !strings.Contains(req.Email, "@") {
		writeError(w, http.StatusBadRequest, "valid email is required")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	role := strings.TrimSpace(req.Role)
	if role == "" {
		role = domain.RoleStaff
	}
	if role != domain.RoleAdmin && role != domain.RoleStaff {
		writeError(w, http.StatusBadRequest, "role must be admin or staff")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	user, err := h.authRepo.CreateBackofficeUser(r.Context(), req.Email, req.Name, role, string(hash))
	if err != nil {
		if errors.Is(err, repository.ErrDuplicateEmail) {
			writeError(w, http.StatusConflict, "email already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create user")
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (h *AdminHandler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	if targetID == "" {
		writeError(w, http.StatusBadRequest, "missing user id")
		return
	}

	claims, ok := auth.ClaimsFromContext(r.Context())
	if ok && claims.UserID == targetID {
		writeError(w, http.StatusBadRequest, "cannot change status of your own account")
		return
	}

	var req struct {
		IsActive bool `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	user, err := h.authRepo.UpdateBackofficeUserStatus(r.Context(), targetID, req.IsActive)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update user status")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *AdminHandler) ListOrders(w http.ResponseWriter, r *http.Request) {
	page, limit, offset := ParsePagination(r)
	q := r.URL.Query()

	orders, total, err := h.repo.ListOrdersPaginated(r.Context(), repository.AdminOrderFilter{
		Status: q.Get("status"),
		Query:  q.Get("q"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load orders")
		return
	}
	writeJSON(w, http.StatusOK, NewPaginatedResponse(orders, total, page, limit))
}

type updateOrderStatusRequest struct {
	Status     domain.OrderStatus `json:"status"`
	AdminNotes string             `json:"admin_notes"`
}

var validAdminStatuses = map[domain.OrderStatus]bool{
	domain.OrderStatusPendingTransfer:   true,
	domain.OrderStatusReceiptUploaded:   true,
	domain.OrderStatusFairPendingReview: true,
	domain.OrderStatusPaid:              true,
	domain.OrderStatusPreparing:         true,
	domain.OrderStatusShipped:           true,
	domain.OrderStatusReadyForPickup:    true,
	domain.OrderStatusCancelled:         true,
}

func (h *AdminHandler) UpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	orderID := r.PathValue("id")
	if orderID == "" {
		writeError(w, http.StatusBadRequest, "missing order id")
		return
	}

	var req updateOrderStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if !validAdminStatuses[req.Status] {
		writeError(w, http.StatusBadRequest, "invalid order status")
		return
	}

	order, err := h.repo.UpdateOrderStatus(r.Context(), orderID, req.Status, req.AdminNotes)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeError(w, http.StatusNotFound, "order not found")
		case errors.Is(err, repository.ErrInvalidTransition), errors.Is(err, repository.ErrInsufficientStock):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to update order status")
		}
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *AdminHandler) UpdateStoreSettings(w http.ResponseWriter, r *http.Request) {
	var input domain.StoreSettings
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	updated, err := h.repo.UpdateStoreSettings(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update store settings")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *AdminHandler) UpdateFairMode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FairModeActive  bool   `json:"fair_mode_active"`
		FairModeMessage string `json:"fair_mode_message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	updated, err := h.repo.UpdateFairMode(r.Context(), req.FairModeActive, req.FairModeMessage)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update fair mode")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *AdminHandler) UpdateStoreBranding(w http.ResponseWriter, r *http.Request) {
	var input domain.StoreBranding
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if !IsValidLogoURL(input.LogoURL) {
		writeError(w, http.StatusBadRequest, "logo_url must be empty, /uploads/..., or https://...")
		return
	}
	if !IsValidHTTPURL(input.StorefrontURL) {
		writeError(w, http.StatusBadRequest, "storefront_url must be empty or https://...")
		return
	}
	for name, color := range map[string]string{
		"primary":    input.Primary,
		"secondary":  input.Secondary,
		"accent":     input.Accent,
		"background": input.Background,
	} {
		if !IsValidHexColor(color) {
			writeError(w, http.StatusBadRequest, name+" must be a valid #RRGGBB hex color")
			return
		}
	}
	if !HasLightBackgroundContrast(input.Background) {
		writeError(w, http.StatusBadRequest, "background color must be light enough to keep #333333 text readable")
		return
	}

	prevLogo, updated, err := h.repo.UpdateStoreBranding(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update store branding")
		return
	}

	if prevLogo != "" && prevLogo != updated.Branding.LogoURL && strings.HasPrefix(prevLogo, "/uploads/") && h.storage != nil {
		_ = h.storage.Delete(r.Context(), prevLogo)
	}

	writeJSON(w, http.StatusOK, updated)
}

func (h *AdminHandler) UpdateBootstrapConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Modules             domain.StoreModules  `json:"modules"`
		CatalogSchema       domain.CatalogSchema `json:"catalog_schema"`
		NotificationChannel string               `json:"notification_channel"`
		Timezone            string               `json:"timezone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	channel := strings.TrimSpace(req.NotificationChannel)
	if channel == "" {
		channel = "telegram"
	}
	if channel != "telegram" && channel != "push" && channel != "both" {
		writeError(w, http.StatusBadRequest, "notification_channel must be telegram, push, or both")
		return
	}

	tz := strings.TrimSpace(req.Timezone)
	if tz == "" {
		tz = "America/Argentina/Buenos_Aires"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		writeError(w, http.StatusBadRequest, "invalid IANA timezone")
		return
	}

	if strings.TrimSpace(req.CatalogSchema.BusinessType) == "" {
		req.CatalogSchema.BusinessType = "general"
	}

	updated, err := h.repo.UpdateBootstrapConfig(r.Context(), req.Modules, req.CatalogSchema, channel, tz)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update bootstrap config")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

var validExpressChannels = map[string]bool{
	domain.OrderChannelPOS:         true,
	domain.OrderChannelFairOffline: true,
	domain.OrderChannelDM:          true,
}

var validExpressPayments = map[string]bool{
	domain.PaymentCash:     true,
	domain.PaymentTransfer: true,
	domain.PaymentMP:       true,
	domain.PaymentCard:     true,
}

func (h *AdminHandler) CreateExpressOrder(w http.ResponseWriter, r *http.Request) {
	var input repository.CreateExpressOrderInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(input.IdempotencyKey) == "" {
		writeError(w, http.StatusBadRequest, "idempotency_key is required")
		return
	}
	if input.Channel == "" {
		input.Channel = domain.OrderChannelPOS
	}
	if !validExpressChannels[input.Channel] {
		writeError(w, http.StatusBadRequest, "channel must be pos, fair_offline, or dm")
		return
	}
	if !validExpressPayments[input.PaymentMethod] {
		writeError(w, http.StatusBadRequest, "payment_method must be cash, transfer, mp, or card")
		return
	}
	if len(input.Items) == 0 {
		writeError(w, http.StatusBadRequest, "items must not be empty")
		return
	}

	order, created, err := h.repo.CreateExpressOrder(r.Context(), input)
	if err != nil {
		if errors.Is(err, repository.ErrInvalidVariant) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create express order")
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, order)
}

func (h *AdminHandler) GetTodayDashboard(w http.ResponseWriter, r *http.Request) {
	dash, err := h.repo.GetTodayDashboard(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load today dashboard")
		return
	}
	writeJSON(w, http.StatusOK, dash)
}

func (h *AdminHandler) RegisterPushToken(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Token) == "" {
		writeError(w, http.StatusBadRequest, "token is required")
		return
	}
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	if platform != "android" && platform != "ios" {
		writeError(w, http.StatusBadRequest, "platform must be android or ios")
		return
	}

	saved, err := h.pushRepo.UpsertToken(r.Context(), claims.UserID, req.Token, platform)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to register push token")
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (h *AdminHandler) DeletePushToken(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		writeError(w, http.StatusBadRequest, "token is required")
		return
	}

	if err := h.pushRepo.DeleteToken(r.Context(), claims.UserID, req.Token); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete push token")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}


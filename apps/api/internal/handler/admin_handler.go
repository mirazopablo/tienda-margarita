package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"

	"tiendas-multiples/api/internal/auth"
	"tiendas-multiples/api/internal/domain"
	"tiendas-multiples/api/internal/repository"
)

// AdminHandler serves authenticated backoffice endpoints.
type AdminHandler struct {
	repo         *repository.OrderRepository
	jwtSecret    string
	cookieSecure bool
}

func NewAdminHandler(repo *repository.OrderRepository, jwtSecret string, cookieSecure bool) *AdminHandler {
	return &AdminHandler{repo: repo, jwtSecret: jwtSecret, cookieSecure: cookieSecure}
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AdminHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	user, err := h.repo.FindAdminByEmail(r.Context(), req.Email)
	if err != nil || user.PasswordHash == nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(req.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, err := auth.IssueAdminToken(h.jwtSecret, user.ID, user.Email, user.Role)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue token")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     auth.AdminCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(24 * time.Hour),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  user,
	})
}

func (h *AdminHandler) Logout(w http.ResponseWriter, _ *http.Request) {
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
		"role":  claims.Role,
	})
}

func (h *AdminHandler) ListOrders(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	orders, err := h.repo.ListOrders(r.Context(), status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load orders")
		return
	}
	writeJSON(w, http.StatusOK, orders)
}

type updateOrderStatusRequest struct {
	Status     domain.OrderStatus `json:"status"`
	AdminNotes string             `json:"admin_notes"`
}

var validAdminStatuses = map[domain.OrderStatus]bool{
	domain.OrderStatusPendingTransfer: true,
	domain.OrderStatusReceiptUploaded: true,
	domain.OrderStatusPaid:            true,
	domain.OrderStatusPreparing:       true,
	domain.OrderStatusShipped:         true,
	domain.OrderStatusReadyForPickup:  true,
	domain.OrderStatusCancelled:       true,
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
		case errors.Is(err, repository.ErrInvalidTransition):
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


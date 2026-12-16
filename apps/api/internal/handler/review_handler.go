package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"tiendas-multiples/api/internal/auth"
	"tiendas-multiples/api/internal/domain"
	"tiendas-multiples/api/internal/notify"
	"tiendas-multiples/api/internal/repository"
)

const (
	reviewInviteTTL        = 45 * 24 * time.Hour
	maxReviewCommentRunes  = 1000
	maxDisplayNameRunes    = 80
	minDisplayNameRunes    = 2
	maxStoreReplyRunes     = 1000
	verifyRateLimitMax     = 10
	verifyRateLimitWindow  = 10 * time.Minute
)

// ReviewHandler serves public storefront review flows and backoffice review management.
type ReviewHandler struct {
	repo                 *repository.ReviewRepository
	notifier             notify.ReviewNotifier
	defaultStorefrontURL string
	verifyLimiter        *ipRateLimiter
}

// NewReviewHandler creates a ReviewHandler.
func NewReviewHandler(
	repo *repository.ReviewRepository,
	notifier notify.ReviewNotifier,
	defaultStorefrontURL string,
) *ReviewHandler {
	return &ReviewHandler{
		repo:                 repo,
		notifier:             notifier,
		defaultStorefrontURL: strings.TrimSpace(defaultStorefrontURL),
		verifyLimiter:        newIPRateLimiter(verifyRateLimitMax, verifyRateLimitWindow),
	}
}

type publicReviewsResponse struct {
	Items   []domain.Review      `json:"items"`
	Total   int                  `json:"total"`
	Page    int                  `json:"page"`
	Limit   int                  `json:"limit"`
	HasMore bool                 `json:"has_more"`
	Summary domain.ReviewSummary `json:"summary"`
}

// ListPublicReviews returns visible verified reviews and summary stats for store or product scope.
func (h *ReviewHandler) ListPublicReviews(w http.ResponseWriter, r *http.Request) {
	scope := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("scope")))
	if scope == "" {
		scope = "store"
	}
	if scope != "store" && scope != "product" {
		writeError(w, http.StatusBadRequest, "scope must be store or product")
		return
	}

	productID := strings.TrimSpace(r.URL.Query().Get("product_id"))
	if scope == "product" && productID == "" {
		writeError(w, http.StatusBadRequest, "product_id is required when scope=product")
		return
	}

	page, limit, offset := ParsePagination(r)
	items, summary, total, err := h.repo.ListPublicReviews(r.Context(), repository.PublicReviewFilter{
		Scope:     scope,
		ProductID: productID,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list reviews")
		return
	}
	if items == nil {
		items = []domain.Review{}
	}

	writeJSON(w, http.StatusOK, publicReviewsResponse{
		Items:   items,
		Total:   total,
		Page:    page,
		Limit:   limit,
		HasMore: (page * limit) < total,
		Summary: summary,
	})
}

// GetInvite validates a magic-link token and returns public-safe order review context.
func (h *ReviewHandler) GetInvite(w http.ResponseWriter, r *http.Request) {
	rawToken := strings.TrimSpace(r.PathValue("token"))
	if rawToken == "" {
		writeError(w, http.StatusBadRequest, "missing invite token")
		return
	}

	ctxData, err := h.repo.GetInviteContext(r.Context(), auth.HashRefreshToken(rawToken))
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrReviewInviteNotFound):
			writeError(w, http.StatusNotFound, "review invite not found")
		case errors.Is(err, repository.ErrReviewInviteExpired):
			writeError(w, http.StatusGone, "review invite has expired")
		case errors.Is(err, repository.ErrOrderNotEligibleForReview):
			writeError(w, http.StatusConflict, "order is not eligible for reviews")
		default:
			writeError(w, http.StatusInternalServerError, "failed to load review invite")
		}
		return
	}

	writeJSON(w, http.StatusOK, ctxData)
}

// SubmitInviteReviews publishes verified store and/or product reviews for a valid invite token.
func (h *ReviewHandler) SubmitInviteReviews(w http.ResponseWriter, r *http.Request) {
	rawToken := strings.TrimSpace(r.PathValue("token"))
	if rawToken == "" {
		writeError(w, http.StatusBadRequest, "missing invite token")
		return
	}

	var input repository.SubmitReviewsInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	if errMsg := validateSubmitReviewsInput(input); errMsg != "" {
		writeError(w, http.StatusBadRequest, errMsg)
		return
	}

	result, err := h.repo.SubmitInviteReviews(r.Context(), auth.HashRefreshToken(rawToken), input)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrReviewInviteNotFound):
			writeError(w, http.StatusNotFound, "review invite not found")
		case errors.Is(err, repository.ErrReviewInviteExpired):
			writeError(w, http.StatusGone, "review invite has expired")
		case errors.Is(err, repository.ErrOrderNotEligibleForReview):
			writeError(w, http.StatusConflict, "order is not eligible for reviews")
		case errors.Is(err, repository.ErrReviewAlreadyExists):
			writeError(w, http.StatusConflict, "review already submitted for this order or product")
		case errors.Is(err, repository.ErrReviewProductNotInOrder):
			writeError(w, http.StatusBadRequest, "one or more products do not belong to this order")
		default:
			writeError(w, http.StatusInternalServerError, "failed to submit reviews")
		}
		return
	}

	if h.notifier != nil {
		h.notifier.NotifyNewReviews(result.OrderNumber, result.AuthorDisplayName, result.Reviews)
	}

	writeJSON(w, http.StatusCreated, result)
}

type verifyOrderRequest struct {
	OrderNumber  string `json:"order_number"`
	Verification string `json:"verification"`
}

// VerifyOrder lets a customer self-verify a paid order using order number + DNI or phone last-4 digits.
func (h *ReviewHandler) VerifyOrder(w http.ResponseWriter, r *http.Request) {
	clientIP := extractClientIP(r)
	if !h.verifyLimiter.Allow(clientIP, time.Now()) {
		writeError(w, http.StatusTooManyRequests, "too many verification attempts, please try again later")
		return
	}

	var req verifyOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	req.OrderNumber = strings.TrimSpace(req.OrderNumber)
	req.Verification = strings.TrimSpace(req.Verification)
	if req.OrderNumber == "" || req.Verification == "" {
		writeError(w, http.StatusBadRequest, "order_number and verification are required")
		return
	}

	rawToken, tokenHash, err := auth.GenerateRefreshToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate review token")
		return
	}
	expiresAt := time.Now().UTC().Add(reviewInviteTTL)

	info, err := h.repo.VerifyOrderAndCreateInvite(r.Context(), req.OrderNumber, req.Verification, tokenHash, expiresAt)
	if err != nil {
		if errors.Is(err, repository.ErrOrderVerificationFailed) {
			writeError(w, http.StatusNotFound, "could not verify order with provided details")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to verify order")
		return
	}

	reviewURL := buildReviewURL(info.StorefrontURL, h.defaultStorefrontURL, rawToken)
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      rawToken,
		"review_url": reviewURL,
		"expires_at": info.ExpiresAt,
	})
}

// CreateOrderReviewInvite generates or rotates a review magic link for an eligible order (backoffice).
func (h *ReviewHandler) CreateOrderReviewInvite(w http.ResponseWriter, r *http.Request) {
	orderID := strings.TrimSpace(r.PathValue("id"))
	if orderID == "" {
		writeError(w, http.StatusBadRequest, "missing order id")
		return
	}

	rawToken, tokenHash, err := auth.GenerateRefreshToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate review token")
		return
	}
	expiresAt := time.Now().UTC().Add(reviewInviteTTL)

	info, err := h.repo.CreateOrRotateInvite(r.Context(), orderID, tokenHash, expiresAt)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeError(w, http.StatusNotFound, "order not found")
		case errors.Is(err, repository.ErrOrderNotEligibleForReview):
			writeError(w, http.StatusConflict, "only paid or fulfilled orders can receive review invites")
		default:
			writeError(w, http.StatusInternalServerError, "failed to create review invite")
		}
		return
	}

	reviewURL := buildReviewURL(info.StorefrontURL, h.defaultStorefrontURL, rawToken)
	whatsappURL := buildWhatsAppReviewURL(info.CustomerPhone, info.CustomerName, info.StoreName, reviewURL)

	writeJSON(w, http.StatusOK, map[string]any{
		"token":        rawToken,
		"review_url":   reviewURL,
		"whatsapp_url": whatsappURL,
		"expires_at":   info.ExpiresAt,
	})
}

// ListAdminReviews returns paginated reviews for backoffice moderation and replies.
func (h *ReviewHandler) ListAdminReviews(w http.ResponseWriter, r *http.Request) {
	scope := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("scope")))
	if scope == "" {
		scope = "all"
	}
	if scope != "all" && scope != "store" && scope != "product" {
		writeError(w, http.StatusBadRequest, "scope must be all, store, or product")
		return
	}

	var rating int
	if rawRating := strings.TrimSpace(r.URL.Query().Get("rating")); rawRating != "" {
		parsed, err := strconv.Atoi(rawRating)
		if err != nil || parsed < 1 || parsed > 5 {
			writeError(w, http.StatusBadRequest, "rating must be between 1 and 5")
			return
		}
		rating = parsed
	}

	unrepliedOnly := r.URL.Query().Get("unreplied") == "true"
	includeHidden := r.URL.Query().Get("include_hidden") == "true"
	page, limit, offset := ParsePagination(r)

	items, total, err := h.repo.ListAdminReviews(r.Context(), repository.AdminReviewFilter{
		Scope:         scope,
		Rating:        rating,
		UnrepliedOnly: unrepliedOnly,
		IncludeHidden: includeHidden,
		Limit:         limit,
		Offset:        offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list reviews")
		return
	}

	writeJSON(w, http.StatusOK, NewPaginatedResponse(items, total, page, limit))
}

type replyReviewRequest struct {
	StoreReply string `json:"store_reply"`
}

// ReplyToReview sets or clears the official store reply on a review.
func (h *ReviewHandler) ReplyToReview(w http.ResponseWriter, r *http.Request) {
	reviewID := strings.TrimSpace(r.PathValue("id"))
	if reviewID == "" {
		writeError(w, http.StatusBadRequest, "missing review id")
		return
	}

	var req replyReviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.StoreReply)) > maxStoreReplyRunes {
		writeError(w, http.StatusBadRequest, "store_reply must be at most 1000 characters")
		return
	}

	updated, err := h.repo.ReplyToReview(r.Context(), reviewID, req.StoreReply)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "review not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update review reply")
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

type reviewVisibilityRequest struct {
	IsHidden *bool `json:"is_hidden"`
}

// UpdateReviewVisibility toggles emergency visibility (admin-only).
func (h *ReviewHandler) UpdateReviewVisibility(w http.ResponseWriter, r *http.Request) {
	reviewID := strings.TrimSpace(r.PathValue("id"))
	if reviewID == "" {
		writeError(w, http.StatusBadRequest, "missing review id")
		return
	}

	var req reviewVisibilityRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.IsHidden == nil {
		writeError(w, http.StatusBadRequest, "is_hidden is required")
		return
	}

	updated, err := h.repo.UpdateReviewVisibility(r.Context(), reviewID, *req.IsHidden)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "review not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update review visibility")
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

func validateSubmitReviewsInput(input repository.SubmitReviewsInput) string {
	if input.StoreReview == nil && len(input.ProductReviews) == 0 {
		return "at least one store_review or product_reviews entry is required"
	}

	if name := strings.TrimSpace(input.AuthorDisplayName); name != "" {
		nameLen := utf8.RuneCountInString(name)
		if nameLen < minDisplayNameRunes || nameLen > maxDisplayNameRunes {
			return "author_display_name must be between 2 and 80 characters"
		}
	}

	if input.StoreReview != nil {
		if input.StoreReview.Rating < 1 || input.StoreReview.Rating > 5 {
			return "store_review.rating must be between 1 and 5"
		}
		if utf8.RuneCountInString(strings.TrimSpace(input.StoreReview.Comment)) > maxReviewCommentRunes {
			return "store_review.comment must be at most 1000 characters"
		}
	}

	for _, pr := range input.ProductReviews {
		if strings.TrimSpace(pr.ProductID) == "" {
			return "each product review must include product_id"
		}
		if pr.Rating < 1 || pr.Rating > 5 {
			return "product review rating must be between 1 and 5"
		}
		if utf8.RuneCountInString(strings.TrimSpace(pr.Comment)) > maxReviewCommentRunes {
			return "product review comment must be at most 1000 characters"
		}
	}

	return ""
}

func buildReviewURL(storefrontURL, fallbackURL, rawToken string) string {
	base := strings.TrimSpace(storefrontURL)
	if base == "" {
		base = strings.TrimSpace(fallbackURL)
	}
	base = strings.TrimRight(base, "/")
	if base == "" {
		return "/resena/" + url.PathEscape(rawToken)
	}
	return base + "/resena/" + url.PathEscape(rawToken)
}

func buildWhatsAppReviewURL(phone, customerName, storeName, reviewURL string) string {
	digits := repository.DigitsOnly(phone)
	if digits == "" {
		return ""
	}
	firstName := strings.TrimSpace(customerName)
	if fields := strings.Fields(firstName); len(fields) > 0 {
		firstName = fields[0]
	}
	greeting := "¡Hola!"
	if firstName != "" {
		greeting = fmt.Sprintf("¡Hola %s!", firstName)
	}
	storeLabel := strings.TrimSpace(storeName)
	if storeLabel == "" {
		storeLabel = "nuestra tienda"
	}
	msg := fmt.Sprintf(
		"%s ¿Cómo te fue con tu compra en %s? Si querés dejarnos tu reseña (sin registrarte), podés hacerlo acá: %s",
		greeting,
		storeLabel,
		reviewURL,
	)
	return fmt.Sprintf("https://wa.me/%s?text=%s", digits, url.QueryEscape(msg))
}

func extractClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if first := strings.TrimSpace(parts[0]); first != "" {
			return first
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

// ipRateLimiter is a lightweight in-memory sliding-window limiter for public verification endpoints.
type ipRateLimiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	entries map[string][]time.Time
}

func newIPRateLimiter(max int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		max:     max,
		window:  window,
		entries: make(map[string][]time.Time),
	}
}

func (l *ipRateLimiter) Allow(ip string, now time.Time) bool {
	if ip == "" {
		ip = "unknown"
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	cutoff := now.Add(-l.window)
	prev := l.entries[ip]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= l.max {
		l.entries[ip] = kept
		return false
	}
	l.entries[ip] = append(kept, now)

	// Opportunistic cleanup to keep memory bounded.
	if len(l.entries) > 512 {
		for k, times := range l.entries {
			if len(times) == 0 || !times[len(times)-1].After(cutoff) {
				delete(l.entries, k)
			}
		}
	}
	return true
}


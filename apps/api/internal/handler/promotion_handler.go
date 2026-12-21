package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"tiendas-multiples/api/internal/domain"
	"tiendas-multiples/api/internal/repository"
)

// PromotionHandler serves public active promotions/preview and admin promotion CRUD endpoints.
type PromotionHandler struct {
	repo *repository.PromotionRepository
}

func NewPromotionHandler(repo *repository.PromotionRepository) *PromotionHandler {
	return &PromotionHandler{repo: repo}
}

func (h *PromotionHandler) ListActivePublic(w http.ResponseWriter, r *http.Request) {
	promos, err := h.repo.ListActivePublicWebPromotions(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load active promotions")
		return
	}
	writeJSON(w, http.StatusOK, promos)
}

func (h *PromotionHandler) LookupCoupon(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	res, err := h.repo.LookupPublicCoupon(r.Context(), code)
	if err != nil {
		if errors.Is(err, repository.ErrInvalidCoupon) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to look up coupon")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *PromotionHandler) PreviewCart(w http.ResponseWriter, r *http.Request) {
	var input repository.PreviewPromotionInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	// Public preview always evaluates against the web channel.
	input.Channel = domain.OrderChannelWeb

	res, err := h.repo.PreviewCart(r.Context(), input)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrInvalidVariant):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, repository.ErrInvalidCoupon):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, repository.ErrCouponMinOrder), errors.Is(err, repository.ErrCouponNotApplicable):
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to evaluate promotions")
		}
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *PromotionHandler) ListAdmin(w http.ResponseWriter, r *http.Request) {
	promos, err := h.repo.ListAdminPromotions(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load promotions")
		return
	}
	writeJSON(w, http.StatusOK, promos)
}

func (h *PromotionHandler) Create(w http.ResponseWriter, r *http.Request) {
	var input repository.UpsertPromotionInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if msg := validatePromotionInput(&input); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	promo, err := h.repo.CreatePromotion(r.Context(), input)
	if err != nil {
		if errors.Is(err, repository.ErrDuplicatePromoCode) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create promotion")
		return
	}
	writeJSON(w, http.StatusCreated, promo)
}

func (h *PromotionHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing promotion id")
		return
	}

	var input repository.UpsertPromotionInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if msg := validatePromotionInput(&input); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	promo, err := h.repo.UpdatePromotion(r.Context(), id, input)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeError(w, http.StatusNotFound, "promotion not found")
		case errors.Is(err, repository.ErrDuplicatePromoCode):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to update promotion")
		}
		return
	}
	writeJSON(w, http.StatusOK, promo)
}

func (h *PromotionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing promotion id")
		return
	}

	if err := h.repo.DeletePromotion(r.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "promotion not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete promotion")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validatePromotionInput(in *repository.UpsertPromotionInput) string {
	if strings.TrimSpace(in.Name) == "" {
		return "name is required"
	}
	if in.ScopeType == "" {
		in.ScopeType = domain.PromoScopeStore
	}
	if in.ChannelScope == "" {
		in.ChannelScope = domain.PromoChannelAll
	}
	switch in.ScopeType {
	case domain.PromoScopeStore:
		in.TargetID = nil
		in.TargetIDs = nil
	case domain.PromoScopeProduct:
		cleanIDs := make([]string, 0, len(in.TargetIDs))
		seen := make(map[string]struct{}, len(in.TargetIDs))
		for _, raw := range in.TargetIDs {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; ok {
				continue
			}
			seen[trimmed] = struct{}{}
			cleanIDs = append(cleanIDs, trimmed)
		}
		if len(cleanIDs) > 0 {
			in.TargetIDs = cleanIDs
			first := cleanIDs[0]
			in.TargetID = &first
		} else if in.TargetID != nil && strings.TrimSpace(*in.TargetID) != "" {
			trimmed := strings.TrimSpace(*in.TargetID)
			in.TargetID = &trimmed
			in.TargetIDs = []string{trimmed}
		} else {
			return "target_id or target_ids is required for product promotion scope"
		}
	case domain.PromoScopeCategory, domain.PromoScopeVariant:
		in.TargetIDs = nil
		if in.TargetID == nil || strings.TrimSpace(*in.TargetID) == "" {
			return "target_id is required for non-store promotion scopes"
		}
	default:
		return "scope_type must be store, category, product, or variant"
	}

	switch in.ChannelScope {
	case domain.PromoChannelAll, domain.PromoChannelWebOnly, domain.PromoChannelPOSOnly:
	default:
		return "channel_scope must be all, web_only, or pos_only"
	}

	switch in.PromoType {
	case domain.PromoTypePercentage:
		if in.DiscountPercent == nil || *in.DiscountPercent <= 0 || *in.DiscountPercent > 100 {
			return "discount_percent must be between 0.01 and 100"
		}
		in.DiscountCents = nil
		in.BuyQty = nil
		in.PayQty = nil
	case domain.PromoTypeFixedAmount:
		if in.DiscountCents == nil || *in.DiscountCents <= 0 {
			return "discount_cents must be positive"
		}
		in.DiscountPercent = nil
		in.BuyQty = nil
		in.PayQty = nil
	case domain.PromoTypeBuyXGetY:
		if in.BuyQty == nil || in.PayQty == nil || *in.BuyQty < 2 || *in.PayQty < 1 || *in.PayQty >= *in.BuyQty {
			return "buy_qty must be >= 2 and pay_qty must be between 1 and buy_qty-1"
		}
		in.DiscountPercent = nil
		in.DiscountCents = nil
	default:
		return "promo_type must be percentage, fixed_amount, or buy_x_get_y"
	}

	if in.MinOrderCents < 0 {
		return "min_order_cents must be non-negative"
	}
	if in.MaxUses != nil && *in.MaxUses <= 0 {
		return "max_uses must be positive"
	}
	if in.StartsAt != nil && in.EndsAt != nil && in.EndsAt.Before(*in.StartsAt) {
		return "ends_at must be after starts_at"
	}
	return ""
}


package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"tiendas-multiples/api/internal/auth"
	"tiendas-multiples/api/internal/domain"
	"tiendas-multiples/api/internal/repository"
)

// CurrentAccountHandler serves backoffice endpoints for internal store current accounts (cuotas & cobros).
type CurrentAccountHandler struct {
	repo        *repository.CurrentAccountRepository
	catalogRepo *repository.CatalogRepository
}

func NewCurrentAccountHandler(
	repo *repository.CurrentAccountRepository,
	catalogRepo *repository.CatalogRepository,
) *CurrentAccountHandler {
	return &CurrentAccountHandler{
		repo:        repo,
		catalogRepo: catalogRepo,
	}
}

var validAccountFilters = map[string]bool{
	"":          true,
	"all":       true,
	"with_debt": true,
	"overdue":   true,
	"due_today": true,
}

var validPricingTiers = map[string]bool{
	"":                       true,
	domain.PricingTierList:   true,
	domain.PricingTierCash:   true,
	domain.PricingTierCustom: true,
}

var validCurrentAccountPaymentMethods = map[string]bool{
	domain.PaymentCash:     true,
	domain.PaymentTransfer: true,
	domain.PaymentMP:       true,
	domain.PaymentCard:     true,
}

func (h *CurrentAccountHandler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	page, limit, offset := ParsePagination(r)
	q := r.URL.Query()
	filterVal := strings.TrimSpace(q.Get("filter"))
	if !validAccountFilters[filterVal] {
		writeError(w, http.StatusBadRequest, "filter must be all, with_debt, overdue, or due_today")
		return
	}

	includeInactive := false
	if raw := strings.TrimSpace(q.Get("include_inactive")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid include_inactive boolean")
			return
		}
		includeInactive = parsed
	}

	accounts, total, err := h.repo.ListAccounts(r.Context(), repository.CurrentAccountFilter{
		Query:           q.Get("q"),
		Filter:          filterVal,
		IncludeInactive: includeInactive,
		Limit:           limit,
		Offset:          offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load current accounts")
		return
	}
	writeJSON(w, http.StatusOK, NewPaginatedResponse(accounts, total, page, limit))
}

func (h *CurrentAccountHandler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	var input repository.CreateCurrentAccountInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(input.FullName) == "" {
		writeError(w, http.StatusBadRequest, "full_name is required")
		return
	}

	account, err := h.repo.CreateAccount(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create current account")
		return
	}
	writeJSON(w, http.StatusCreated, account)
}

func (h *CurrentAccountHandler) UpdateAccount(w http.ResponseWriter, r *http.Request) {
	accountID := r.PathValue("id")
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "missing account id")
		return
	}

	var input repository.UpdateCurrentAccountInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if input.FullName != nil && strings.TrimSpace(*input.FullName) == "" {
		writeError(w, http.StatusBadRequest, "full_name cannot be empty")
		return
	}

	account, err := h.repo.UpdateAccount(r.Context(), accountID, input)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "current account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update current account")
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (h *CurrentAccountHandler) GetAccountDetail(w http.ResponseWriter, r *http.Request) {
	accountID := r.PathValue("id")
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "missing account id")
		return
	}

	detail, err := h.repo.GetAccountDetail(r.Context(), accountID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "current account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load current account detail")
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (h *CurrentAccountHandler) CreateSale(w http.ResponseWriter, r *http.Request) {
	accountID := r.PathValue("id")
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "missing account id")
		return
	}

	var input repository.CreateCurrentAccountSaleInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if len(input.Items) == 0 {
		writeError(w, http.StatusBadRequest, "items must not be empty")
		return
	}
	if !validPricingTiers[strings.TrimSpace(input.PricingTier)] {
		writeError(w, http.StatusBadRequest, "pricing_tier must be list, cash, or custom")
		return
	}
	if input.Channel != "" && !validExpressChannels[input.Channel] {
		writeError(w, http.StatusBadRequest, "channel must be pos, fair_offline, or dm")
		return
	}
	if input.InstallmentsCount < 0 || input.InstallmentsCount > 36 {
		writeError(w, http.StatusBadRequest, "installments_count must be between 1 and 36")
		return
	}
	if input.DownPaymentCents < 0 {
		writeError(w, http.StatusBadRequest, "down_payment_cents must be non-negative")
		return
	}
	if input.DownPaymentCents > 0 {
		if !validCurrentAccountPaymentMethods[strings.TrimSpace(input.DownPaymentMethod)] {
			writeError(w, http.StatusBadRequest, "down_payment_method must be cash, transfer, mp, or card")
			return
		}
		if !IsValidLogoURL(input.DownPaymentReceiptURL) {
			writeError(w, http.StatusBadRequest, "down_payment_receipt_url must be empty, /uploads/..., or https://...")
			return
		}
	}
	for _, it := range input.Items {
		if strings.TrimSpace(it.VariantID) == "" || it.Quantity <= 0 {
			writeError(w, http.StatusBadRequest, "each item requires variant_id and positive quantity")
			return
		}
		if it.UnitPriceCents != nil && *it.UnitPriceCents < 0 {
			writeError(w, http.StatusBadRequest, "unit_price_cents must be non-negative")
			return
		}
		if len([]rune(strings.TrimSpace(it.DiscountReason))) > 200 {
			writeError(w, http.StatusBadRequest, "discount_reason must be at most 200 characters")
			return
		}
	}

	var userID string
	if claims, ok := auth.ClaimsFromContext(r.Context()); ok {
		userID = claims.UserID
	}

	entry, created, err := h.repo.CreateAccountSale(r.Context(), accountID, userID, input)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeError(w, http.StatusNotFound, "current account not found")
		case errors.Is(err, repository.ErrInvalidVariant),
			errors.Is(err, repository.ErrInvalidInstallments),
			errors.Is(err, repository.ErrInvalidDownPayment),
			errors.Is(err, repository.ErrDownPaymentExceedsTotal),
			errors.Is(err, repository.ErrInvalidDownPaymentMethod):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, repository.ErrInsufficientStock), errors.Is(err, repository.ErrAccountInactive):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to create current account sale")
		}
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, entry)
}

func (h *CurrentAccountHandler) RecordPayment(w http.ResponseWriter, r *http.Request) {
	accountID := r.PathValue("id")
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "missing account id")
		return
	}

	var input repository.RecordCurrentAccountPaymentInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(input.EntryID) == "" {
		writeError(w, http.StatusBadRequest, "entry_id is required")
		return
	}
	if input.AmountCents <= 0 {
		writeError(w, http.StatusBadRequest, "amount_cents must be positive")
		return
	}
	if !validCurrentAccountPaymentMethods[strings.TrimSpace(input.PaymentMethod)] {
		writeError(w, http.StatusBadRequest, "payment_method must be cash, transfer, mp, or card")
		return
	}
	if !IsValidLogoURL(input.ReceiptURL) {
		writeError(w, http.StatusBadRequest, "receipt_url must be empty, /uploads/..., or https://...")
		return
	}

	var userID string
	if claims, ok := auth.ClaimsFromContext(r.Context()); ok {
		userID = claims.UserID
	}

	payment, entry, err := h.repo.RecordPayment(r.Context(), accountID, userID, input)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeError(w, http.StatusNotFound, "current account entry not found")
		case errors.Is(err, repository.ErrInvalidPaymentAmount):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, repository.ErrPaymentExceedsBalance),
			errors.Is(err, repository.ErrEntryNotOpen),
			errors.Is(err, repository.ErrInstallmentNotFound):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to record payment")
		}
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"payment": payment,
		"entry":   entry,
	})
}

func (h *CurrentAccountHandler) CancelEntry(w http.ResponseWriter, r *http.Request) {
	entryID := r.PathValue("entryId")
	if entryID == "" {
		writeError(w, http.StatusBadRequest, "missing entry id")
		return
	}

	entry, err := h.repo.CancelEntry(r.Context(), entryID)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeError(w, http.StatusNotFound, "current account entry not found")
		case errors.Is(err, repository.ErrEntryNotOpen), errors.Is(err, repository.ErrEntryHasPayments):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to cancel current account entry")
		}
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (h *CurrentAccountHandler) GetUpcomingReminders(w http.ResponseWriter, r *http.Request) {
	days := 7
	if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > 90 {
			writeError(w, http.StatusBadRequest, "days must be an integer between 0 and 90")
			return
		}
		days = parsed
	}

	summary, err := h.repo.GetUpcomingReminders(r.Context(), days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load upcoming reminders")
		return
	}

	var storeSettings domain.StoreSettings
	if h.catalogRepo != nil {
		if s, err := h.catalogRepo.GetStoreSettings(r.Context()); err == nil {
			storeSettings = s
		}
	}

	for i := range summary.Items {
		summary.Items[i].WhatsAppURL = BuildCurrentAccountReminderWhatsAppURL(summary.Items[i], storeSettings)
	}

	writeJSON(w, http.StatusOK, summary)
}

// BuildCurrentAccountReminderWhatsAppURL constructs a ready-to-send wa.me reminder link for a customer installment.
func BuildCurrentAccountReminderWhatsAppURL(item domain.CurrentAccountReminderItem, settings domain.StoreSettings) string {
	digits := normalizeWhatsAppDigits(item.AccountPhone)
	if digits == "" {
		return ""
	}
	storeName := strings.TrimSpace(settings.StoreName)
	if storeName == "" {
		storeName = "nuestra tienda"
	}
	firstName := strings.Fields(strings.TrimSpace(item.AccountName))
	greeting := "Hola"
	if len(firstName) > 0 {
		greeting = "Hola " + firstName[0]
	}

	amountText := fmt.Sprintf("$%.2f", float64(item.RemainingCents)/100.0)
	cuotaInfo := ""
	if item.InstallmentsCount > 1 {
		cuotaInfo = fmt.Sprintf(" (cuota %d/%d)", item.InstallmentNumber, item.InstallmentsCount)
	}

	var timing string
	switch item.Bucket {
	case "overdue":
		timing = fmt.Sprintf("tu saldo de %s%s del pedido %s venció el %s", amountText, cuotaInfo, item.OrderNumber, item.DueDate)
	case "due_today":
		timing = fmt.Sprintf("hoy vence tu saldo de %s%s del pedido %s", amountText, cuotaInfo, item.OrderNumber)
	default:
		timing = fmt.Sprintf("el %s vence tu saldo de %s%s del pedido %s", item.DueDate, amountText, cuotaInfo, item.OrderNumber)
	}

	msg := fmt.Sprintf("¡%s! Te escribimos de %s para recordarte que %s.", greeting, storeName, timing)
	if alias := strings.TrimSpace(settings.BankAlias); alias != "" {
		msg += fmt.Sprintf(" Podés abonar en efectivo o por transferencia al alias %s. ¡Muchas gracias!", alias)
	} else {
		msg += " ¡Cuando puedas avisanos por acá para registrarlo! Muchas gracias."
	}

	return fmt.Sprintf("https://wa.me/%s?text=%s", digits, url.QueryEscape(msg))
}

func normalizeWhatsAppDigits(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	digits := b.String()
	if digits == "" {
		return ""
	}
	digits = strings.TrimPrefix(digits, "0")
	if len(digits) == 10 && !strings.HasPrefix(digits, "54") {
		digits = "549" + digits
	}
	return digits
}


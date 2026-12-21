package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"tiendas-multiples/api/internal/domain"
	"tiendas-multiples/api/internal/notify"
	"tiendas-multiples/api/internal/repository"
	"tiendas-multiples/api/internal/storage"
)

const maxReceiptBytes = 10 << 20 // 10 MB

// OrderHandler serves public checkout, receipt upload, and order lookup endpoints.
type OrderHandler struct {
	repo     *repository.OrderRepository
	storage  storage.StorageProvider
	notifier notify.OrderNotifier
}

func NewOrderHandler(
	repo *repository.OrderRepository,
	storage storage.StorageProvider,
	notifier notify.OrderNotifier,
) *OrderHandler {
	return &OrderHandler{
		repo:     repo,
		storage:  storage,
		notifier: notifier,
	}
}

func (h *OrderHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var input repository.CreateOrderInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	if strings.TrimSpace(input.CustomerName) == "" || strings.TrimSpace(input.CustomerPhone) == "" {
		writeError(w, http.StatusBadRequest, "customer_name and customer_phone are required")
		return
	}
	if len(input.Items) == 0 {
		writeError(w, http.StatusBadRequest, "order must contain at least one item")
		return
	}
	if input.DeliveryType != domain.DeliveryPickup && input.DeliveryType != domain.DeliveryShipping {
		writeError(w, http.StatusBadRequest, "delivery_type must be pickup or shipping")
		return
	}
	if input.DeliveryType == domain.DeliveryShipping && strings.TrimSpace(input.ShippingAddress) == "" {
		writeError(w, http.StatusBadRequest, "shipping_address is required for shipping orders")
		return
	}

	order, err := h.repo.CreateOrder(r.Context(), input)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrInvalidVariant):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, repository.ErrInvalidCoupon):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, repository.ErrCouponMinOrder),
			errors.Is(err, repository.ErrCouponNotApplicable),
			errors.Is(err, repository.ErrCouponAlreadyUsedByCustomer):
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		case errors.Is(err, repository.ErrInsufficientStock):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to create order")
		}
		return
	}

	h.notifier.NotifyNewOrder(order)
	writeJSON(w, http.StatusCreated, sanitizePublicOrder(order))
}

func (h *OrderHandler) UploadReceipt(w http.ResponseWriter, r *http.Request) {
	orderNumber := r.PathValue("orderNumber")
	if orderNumber == "" {
		writeError(w, http.StatusBadRequest, "missing orderNumber")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxReceiptBytes)
	if err := r.ParseMultipartForm(maxReceiptBytes); err != nil {
		writeError(w, http.StatusBadRequest, "receipt file too large or invalid multipart form")
		return
	}

	file, header, err := r.FormFile("receipt")
	if err != nil {
		writeError(w, http.StatusBadRequest, "receipt file is required")
		return
	}
	defer file.Close()

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "image/jpeg"
	}

	receiptURL, err := h.storage.Save(r.Context(), header.Filename, contentType, file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	senderName := r.FormValue("transfer_sender_name")
	order, err := h.repo.AttachReceipt(r.Context(), orderNumber, senderName, receiptURL)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "order not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to attach receipt")
		return
	}

	h.notifier.NotifyReceiptUploaded(order)
	writeJSON(w, http.StatusOK, sanitizePublicOrder(order))
}

func (h *OrderHandler) GetPublicOrder(w http.ResponseWriter, r *http.Request) {
	orderNumber := r.PathValue("orderNumber")
	if orderNumber == "" {
		writeError(w, http.StatusBadRequest, "missing orderNumber")
		return
	}

	order, err := h.repo.GetOrderByNumber(r.Context(), orderNumber)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "order not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load order")
		return
	}
	writeJSON(w, http.StatusOK, sanitizePublicOrder(order))
}

// sanitizePublicOrder strips internal cost snapshots before returning orders on public endpoints.
func sanitizePublicOrder(order domain.Order) domain.Order {
	if len(order.Items) == 0 {
		return order
	}
	cleanItems := make([]domain.OrderItem, len(order.Items))
	copy(cleanItems, order.Items)
	for i := range cleanItems {
		cleanItems[i].UnitCostCentsSnapshot = nil
	}
	order.Items = cleanItems
	return order
}


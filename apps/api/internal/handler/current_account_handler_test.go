package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tiendas-multiples/api/internal/domain"
)

func TestCurrentAccountHandler_CreateAccountValidation(t *testing.T) {
	h := NewCurrentAccountHandler(nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/current-accounts", bytes.NewBufferString(`{"full_name":"   "}`))
	rec := httptest.NewRecorder()
	h.CreateAccount(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty full_name, got %d", rec.Code)
	}
}

func TestCurrentAccountHandler_RecordPaymentValidation(t *testing.T) {
	h := NewCurrentAccountHandler(nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/current-accounts/acc-1/payments", bytes.NewBufferString(`{
		"entry_id": "entry-1",
		"amount_cents": 5000,
		"payment_method": "crypto"
	}`))
	req.SetPathValue("id", "acc-1")
	rec := httptest.NewRecorder()
	h.RecordPayment(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid payment_method, got %d", rec.Code)
	}
}

func TestBuildCurrentAccountReminderWhatsAppURL(t *testing.T) {
	urlStr := BuildCurrentAccountReminderWhatsAppURL(domain.CurrentAccountReminderItem{
		AccountName:       "Juan Pérez",
		AccountPhone:      "11 5555-1234",
		OrderNumber:       "ORD-2026-0099",
		InstallmentNumber: 1,
		InstallmentsCount: 3,
		RemainingCents:    1500000,
		DueDate:           "2026-12-20",
		Bucket:            "due_today",
	}, domain.StoreSettings{
		StoreName: "Margarita",
		BankAlias: "margarita.tienda",
	})

	if !strings.HasPrefix(urlStr, "https://wa.me/5491155551234?text=") {
		t.Fatalf("unexpected whatsapp URL prefix: %s", urlStr)
	}
	if !strings.Contains(urlStr, "margarita.tienda") {
		t.Fatalf("expected alias in whatsapp URL: %s", urlStr)
	}
}


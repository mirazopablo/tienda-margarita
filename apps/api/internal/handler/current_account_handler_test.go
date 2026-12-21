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

func TestCurrentAccountHandler_CreateSaleDownPaymentValidation(t *testing.T) {
	h := NewCurrentAccountHandler(nil, nil)

	cases := []struct {
		name string
		body string
	}{
		{
			name: "negative down payment",
			body: `{"items":[{"variant_id":"v1","quantity":1}],"down_payment_cents":-500}`,
		},
		{
			name: "missing down payment method",
			body: `{"items":[{"variant_id":"v1","quantity":1}],"down_payment_cents":50000}`,
		},
		{
			name: "invalid down payment method",
			body: `{"items":[{"variant_id":"v1","quantity":1}],"down_payment_cents":50000,"down_payment_method":"btc"}`,
		},
		{
			name: "invalid down payment receipt url",
			body: `{"items":[{"variant_id":"v1","quantity":1}],"down_payment_cents":50000,"down_payment_method":"cash","down_payment_receipt_url":"javascript:alert(1)"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/current-accounts/acc-1/sales", bytes.NewBufferString(tc.body))
			req.SetPathValue("id", "acc-1")
			rec := httptest.NewRecorder()
			h.CreateSale(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for %s, got %d (%s)", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
}


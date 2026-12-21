package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"tiendas-multiples/api/internal/repository"
)

func TestPromotionHandler_CreateValidation(t *testing.T) {
	h := NewPromotionHandler(nil)

	cases := []struct {
		name string
		body string
	}{
		{"missing name", `{"promo_type":"percentage","discount_percent":15}`},
		{"invalid percent", `{"name":"Test","promo_type":"percentage","discount_percent":120}`},
		{"missing target for category", `{"name":"Cat","promo_type":"percentage","scope_type":"category","discount_percent":10}`},
		{"missing target for product", `{"name":"Prod","promo_type":"percentage","scope_type":"product","discount_percent":10}`},
		{"invalid buy_x_get_y", `{"name":"3x2","promo_type":"buy_x_get_y","buy_qty":2,"pay_qty":2}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/promotions", bytes.NewBufferString(tc.body))
			rec := httptest.NewRecorder()
			h.Create(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for %s, got %d (%s)", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestValidatePromotionInput_MultiProductTargetNormalization(t *testing.T) {
	pct := 15.0
	in := repository.UpsertPromotionInput{
		Name:            "Promo Multi",
		PromoType:       "percentage",
		ScopeType:       "product",
		TargetIDs:       []string{" p-1 ", "p-2", "p-1", ""},
		DiscountPercent: &pct,
	}
	if msg := validatePromotionInput(&in); msg != "" {
		t.Fatalf("unexpected validation error: %s", msg)
	}
	if in.TargetID == nil || *in.TargetID != "p-1" {
		t.Fatalf("expected TargetID to be normalized to p-1, got %v", in.TargetID)
	}
	if len(in.TargetIDs) != 2 || in.TargetIDs[0] != "p-1" || in.TargetIDs[1] != "p-2" {
		t.Fatalf("expected deduplicated TargetIDs [p-1 p-2], got %v", in.TargetIDs)
	}
}


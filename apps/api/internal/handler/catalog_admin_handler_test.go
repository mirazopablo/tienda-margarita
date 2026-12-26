package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tiendas-multiples/api/internal/domain"
)

func TestCatalogAdminHandler_CostCentsValidation(t *testing.T) {
	h := NewCatalogAdminHandler(nil, nil)

	t.Run("create product rejects negative cost_cents", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/admin/products",
			strings.NewReader(`{"name":"Vela","price_cents":100000,"cost_cents":-500,"stock":5}`),
		)
		rec := httptest.NewRecorder()

		h.CreateProduct(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("add variant rejects negative cost_cents", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/admin/products/prod-1/variants",
			strings.NewReader(`{"price_cents":100000,"cost_cents":-1,"stock":5}`),
		)
		req.SetPathValue("id", "prod-1")
		rec := httptest.NewRecorder()

		h.AddVariant(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("update variant rejects negative cost_cents", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodPatch,
			"/api/v1/admin/variants/var-1",
			strings.NewReader(`{"price_cents":100000,"cost_cents":-100,"stock":5,"is_active":true}`),
		)
		req.SetPathValue("id", "var-1")
		rec := httptest.NewRecorder()

		h.UpdateVariant(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("update variant rejects non-integer cost_cents", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodPatch,
			"/api/v1/admin/variants/var-1",
			strings.NewReader(`{"price_cents":100000,"cost_cents":"abc","stock":5,"is_active":true}`),
		)
		req.SetPathValue("id", "var-1")
		rec := httptest.NewRecorder()

		h.UpdateVariant(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
		}
	})
}

func TestProductVariantJSON_OmitsNilCostCents(t *testing.T) {
	v := domain.ProductVariant{
		ID:         "v1",
		ProductID:  "p1",
		SKU:        "SKU-1",
		PriceCents: 150000,
		Stock:      10,
		IsActive:   true,
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if strings.Contains(string(raw), "cost_cents") {
		t.Fatalf("expected cost_cents to be omitted when nil, got %s", string(raw))
	}

	cost := int64(100000)
	v.CostCents = &cost
	raw, err = json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if !strings.Contains(string(raw), `"cost_cents":100000`) {
		t.Fatalf("expected cost_cents in JSON when set, got %s", string(raw))
	}
}

func TestSanitizePublicOrder_StripsUnitCostSnapshot(t *testing.T) {
	cost := int64(42000)
	order := domain.Order{
		ID:          "ord-1",
		OrderNumber: "ORD-2026-0001",
		Items: []domain.OrderItem{
			{
				ID:                     "item-1",
				OrderID:                "ord-1",
				ProductNameSnapshot:    "Vela",
				UnitPriceCentsSnapshot: 85000,
				UnitCostCentsSnapshot:  &cost,
				Quantity:               1,
				SubtotalCents:          85000,
			},
		},
	}

	sanitized := sanitizePublicOrder(order)
	if sanitized.Items[0].UnitCostCentsSnapshot != nil {
		t.Fatalf("expected sanitized item cost snapshot to be nil")
	}
	if order.Items[0].UnitCostCentsSnapshot == nil {
		t.Fatalf("expected original order slice not to be mutated")
	}

	raw, err := json.Marshal(sanitized)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if strings.Contains(string(raw), "unit_cost_cents_snapshot") {
		t.Fatalf("expected unit_cost_cents_snapshot to be omitted from public order JSON, got %s", string(raw))
	}
}

func TestCatalogAdminHandler_SyncCatalogValidation(t *testing.T) {
	h := NewCatalogAdminHandler(nil, nil)

	t.Run("rejects invalid updated_since timestamp", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/api/v1/admin/catalog/sync?updated_since=not-a-timestamp",
			nil,
		)
		rec := httptest.NewRecorder()

		h.SyncCatalog(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "RFC3339") {
			t.Fatalf("expected RFC3339 error message, got %s", rec.Body.String())
		}
	})
}

func TestCatalogAdminHandler_UpdateVariantAttributesValidation(t *testing.T) {
	h := NewCatalogAdminHandler(nil, nil)

	req := httptest.NewRequest(
		http.MethodPatch,
		"/api/v1/admin/variants/var-1",
		strings.NewReader(`{"price_cents":100000,"stock":5,"is_active":true,"attributes":"invalid"}`),
	)
	req.SetPathValue("id", "var-1")
	rec := httptest.NewRecorder()

	h.UpdateVariant(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	reqBlankSKU := httptest.NewRequest(
		http.MethodPatch,
		"/api/v1/admin/variants/var-1",
		strings.NewReader(`{"sku":"   ","price_cents":100000,"stock":5,"is_active":true}`),
	)
	reqBlankSKU.SetPathValue("id", "var-1")
	recBlankSKU := httptest.NewRecorder()

	h.UpdateVariant(recBlankSKU, reqBlankSKU)

	if recBlankSKU.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for blank sku, got %d (%s)", recBlankSKU.Code, recBlankSKU.Body.String())
	}
}


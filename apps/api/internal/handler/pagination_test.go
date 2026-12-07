package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParsePagination(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/products", nil)
	page, limit, offset := ParsePagination(req)
	if page != 1 || limit != 20 || offset != 0 {
		t.Fatalf("expected defaults (1, 20, 0), got (%d, %d, %d)", page, limit, offset)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/products?page=3&limit=250", nil)
	page, limit, offset = ParsePagination(req)
	if page != 3 || limit != 100 || offset != 200 {
		t.Fatalf("expected clamped (3, 100, 200), got (%d, %d, %d)", page, limit, offset)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/products?page=-2&limit=0", nil)
	page, limit, offset = ParsePagination(req)
	if page != 1 || limit != 20 || offset != 0 {
		t.Fatalf("expected sanitized (1, 20, 0), got (%d, %d, %d)", page, limit, offset)
	}
}

func TestNewPaginatedResponse(t *testing.T) {
	res := NewPaginatedResponse([]string{"a", "b"}, 5, 1, 2)
	if !res.HasMore || res.Total != 5 || len(res.Items) != 2 {
		t.Fatalf("unexpected paginated response: %+v", res)
	}

	last := NewPaginatedResponse([]string{"e"}, 5, 3, 2)
	if last.HasMore {
		t.Fatalf("expected HasMore=false on last page, got %+v", last)
	}
}


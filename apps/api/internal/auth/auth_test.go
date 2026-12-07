package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tiendas-multiples/api/internal/domain"
)

const testJWTSecret = "test-secret-key-for-unit-tests"

func TestIssueAndParseBackofficeToken(t *testing.T) {
	for _, role := range []string{domain.RoleAdmin, domain.RoleStaff} {
		tok, err := IssueAccessToken(testJWTSecret, "user-1", "op@example.com", "Operador", role, time.Hour)
		if err != nil {
			t.Fatalf("IssueAccessToken(%s) error = %v", role, err)
		}

		claims, err := ParseBackofficeToken(testJWTSecret, tok)
		if err != nil {
			t.Fatalf("ParseBackofficeToken(%s) error = %v", role, err)
		}
		if claims.UserID != "user-1" || claims.Email != "op@example.com" || claims.Name != "Operador" || claims.Role != role {
			t.Fatalf("unexpected claims: %+v", claims)
		}
	}

	clientTok, err := IssueAccessToken(testJWTSecret, "client-1", "c@example.com", "Cliente", domain.RoleClient, time.Hour)
	if err != nil {
		t.Fatalf("IssueAccessToken(client) error = %v", err)
	}
	if _, err := ParseBackofficeToken(testJWTSecret, clientTok); err == nil {
		t.Fatal("expected client role token to be rejected")
	}

	expiredTok, err := IssueAccessToken(testJWTSecret, "user-1", "op@example.com", "Operador", domain.RoleAdmin, -time.Minute)
	if err != nil {
		t.Fatalf("IssueAccessToken(expired) error = %v", err)
	}
	if _, err := ParseBackofficeToken(testJWTSecret, expiredTok); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}

func TestRequireBackofficeAndAdminOnlyRBAC(t *testing.T) {
	adminTok, _ := IssueAccessToken(testJWTSecret, "u-admin", "admin@example.com", "Admin", domain.RoleAdmin, time.Hour)
	staffTok, _ := IssueAccessToken(testJWTSecret, "u-staff", "staff@example.com", "Staff", domain.RoleStaff, time.Hour)

	adminOnlyHandler := RequireBackoffice(testJWTSecret, RequireAdminOnly(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Missing token -> 401
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/products/123", nil)
	rec := httptest.NewRecorder()
	adminOnlyHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// 2. Staff token on admin-only route -> 403
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/products/123", nil)
	req.Header.Set("Authorization", "Bearer "+staffTok)
	rec = httptest.NewRecorder()
	adminOnlyHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for staff on admin-only route, got %d", rec.Code)
	}

	// 3. Admin token on admin-only route -> 200
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/products/123", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec = httptest.NewRecorder()
	adminOnlyHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin, got %d", rec.Code)
	}
}

func TestGenerateAndHashRefreshToken(t *testing.T) {
	raw1, hash1, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken() error = %v", err)
	}
	raw2, hash2, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken() error = %v", err)
	}
	if raw1 == "" || raw1 == raw2 {
		t.Fatal("expected unique non-empty refresh tokens")
	}
	if len(hash1) != 64 || hash1 == hash2 {
		t.Fatal("expected unique 64-char SHA-256 hex hashes")
	}
	if HashRefreshToken("  "+raw1+"  ") != hash1 {
		t.Fatal("HashRefreshToken should be deterministic and trim whitespace")
	}
}


package central

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveStore(t *testing.T) {
	dir := t.TempDir()
	tenantsJSON := `{
		"tenants": [
			{
				"store_code": "margarita",
				"store_slug": "tienda-margarita",
				"store_name": "Tienda Margarita",
				"api_base_url": "https://api.example.com/tienda-margarita/",
				"emails": ["admin@example.com"],
				"is_active": true
			},
			{
				"store_code": "inactiva",
				"store_slug": "tienda-inactiva",
				"store_name": "Inactiva",
				"api_base_url": "https://api.example.com/inactiva",
				"is_active": false
			}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, "tenants.json"), []byte(tenantsJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(dir, "https://central.example.com")

	// 1. Resolve by store_code
	req := httptest.NewRequest(http.MethodPost, "/api/v1/mobile/resolve-store", strings.NewReader(`{"store_code":"MARGARITA"}`))
	rec := httptest.NewRecorder()
	h.ResolveStore(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var out map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out["store_slug"] != "tienda-margarita" || out["api_base_url"] != "https://api.example.com/tienda-margarita" {
		t.Fatalf("unexpected resolve payload: %+v", out)
	}

	// 2. Resolve by email
	req = httptest.NewRequest(http.MethodPost, "/api/v1/mobile/resolve-store", strings.NewReader(`{"email":"ADMIN@EXAMPLE.COM"}`))
	rec = httptest.NewRecorder()
	h.ResolveStore(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 by email, got %d", rec.Code)
	}

	// 3. Inactive store -> 404
	req = httptest.NewRequest(http.MethodPost, "/api/v1/mobile/resolve-store", strings.NewReader(`{"store_code":"inactiva"}`))
	rec = httptest.NewRecorder()
	h.ResolveStore(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for inactive store, got %d", rec.Code)
	}
}

func TestGetOTAManifestAndAppVersion(t *testing.T) {
	dir := t.TempDir()
	otaDir := filepath.Join(dir, "ota", "production", "1.0.0")
	if err := os.MkdirAll(otaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "upd-123",
		"createdAt": "2026-12-07T13:00:00Z",
		"runtimeVersion": "1.0.0",
		"launchAsset": {
			"hash": "abc",
			"key": "bundle",
			"contentType": "application/javascript",
			"url": "/ota/assets/production/1.0.0/index.bundle"
		},
		"assets": []
	}`
	if err := os.WriteFile(filepath.Join(otaDir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}

	appVersion := `{
		"latest_version_code": 2,
		"latest_version_name": "1.1.0",
		"min_required_version_code": 1,
		"force_update": false,
		"apk_url": "/app/apk/app-v1.1.0.apk",
		"sha256": "deadbeef",
		"release_notes": "Mejoras"
	}`
	if err := os.WriteFile(filepath.Join(dir, "app-version.json"), []byte(appVersion), 0o600); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(dir, "https://central.example.com")

	// OTA available -> 200
	req := httptest.NewRequest(http.MethodGet, "/ota/manifest", nil)
	req.Header.Set("expo-runtime-version", "1.0.0")
	req.Header.Set("expo-channel-name", "production")
	rec := httptest.NewRecorder()
	h.GetOTAManifest(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("expo-protocol-version") != "1" {
		t.Fatalf("missing expo-protocol-version header")
	}

	// Same update id -> 204
	req.Header.Set("expo-current-update-id", "upd-123")
	rec = httptest.NewRecorder()
	h.GetOTAManifest(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 when update matches, got %d", rec.Code)
	}

	// App version -> 200 with absolutized APK URL
	req = httptest.NewRequest(http.MethodGet, "/app/version", nil)
	rec = httptest.NewRecorder()
	h.GetAppVersion(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /app/version, got %d", rec.Code)
	}
	var vInfo AppVersionInfo
	if err := json.NewDecoder(rec.Body).Decode(&vInfo); err != nil {
		t.Fatal(err)
	}
	if vInfo.APKURL != "https://central.example.com/app/apk/app-v1.1.0.apk" {
		t.Fatalf("unexpected apk_url: %s", vInfo.APKURL)
	}
}


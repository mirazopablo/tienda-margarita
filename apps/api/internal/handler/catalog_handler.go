package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"tiendas-multiples/api/internal/domain"
	"tiendas-multiples/api/internal/repository"
)

// BrandingDefaults provides env-var fallbacks when store_settings fields are empty.
type BrandingDefaults struct {
	StorefrontURL string
	LogoURL       string
	Primary       string
	Secondary     string
	Accent        string
	Background    string
}

// CatalogHandler serves public storefront endpoints.
type CatalogHandler struct {
	repo     *repository.CatalogRepository
	defaults BrandingDefaults
}

// NewCatalogHandler creates a CatalogHandler.
func NewCatalogHandler(repo *repository.CatalogRepository, defaults BrandingDefaults) *CatalogHandler {
	return &CatalogHandler{repo: repo, defaults: defaults}
}

func (h *CatalogHandler) GetStoreSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.repo.GetStoreSettings(r.Context())
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "store settings not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load store settings")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (h *CatalogHandler) GetStoreBootstrap(w http.ResponseWriter, r *http.Request) {
	bootstrap, err := h.repo.GetStoreBootstrap(r.Context())
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "store settings not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load store bootstrap")
		return
	}
	bootstrap.Branding = applyBrandingDefaults(bootstrap.Branding, h.defaults)
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, bootstrap)
}

func applyBrandingDefaults(b domain.StoreBranding, d BrandingDefaults) domain.StoreBranding {
	if b.LogoURL == "" {
		b.LogoURL = d.LogoURL
	}
	if b.StorefrontURL == "" {
		b.StorefrontURL = d.StorefrontURL
	}
	if b.Primary == "" {
		b.Primary = firstNonEmpty(d.Primary, "#111827")
	}
	if b.Secondary == "" {
		b.Secondary = firstNonEmpty(d.Secondary, "#4B5563")
	}
	if b.Accent == "" {
		b.Accent = firstNonEmpty(d.Accent, "#2563EB")
	}
	if b.Background == "" {
		b.Background = firstNonEmpty(d.Background, "#FFFFFF")
	}
	return b
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (h *CatalogHandler) ListCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := h.repo.ListCategories(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load categories")
		return
	}
	writeJSON(w, http.StatusOK, categories)
}

func (h *CatalogHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	categoryID := r.URL.Query().Get("category")
	searchQuery := r.URL.Query().Get("q")

	products, err := h.repo.ListProducts(r.Context(), categoryID, searchQuery)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load products")
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (h *CatalogHandler) GetProductBySlug(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		writeError(w, http.StatusBadRequest, "missing product slug")
		return
	}

	product, err := h.repo.GetProductBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load product")
		return
	}
	writeJSON(w, http.StatusOK, product)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}


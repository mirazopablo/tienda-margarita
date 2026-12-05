package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"tiendas-multiples/api/internal/repository"
	"tiendas-multiples/api/internal/storage"
)

const maxUploadImageBytes = 10 << 20 // 10 MB

// CatalogAdminHandler serves protected backoffice endpoints for catalog management.
type CatalogAdminHandler struct {
	repo    *repository.CatalogAdminRepository
	storage storage.StorageProvider
}

func NewCatalogAdminHandler(
	repo *repository.CatalogAdminRepository,
	storage storage.StorageProvider,
) *CatalogAdminHandler {
	return &CatalogAdminHandler{repo: repo, storage: storage}
}

func (h *CatalogAdminHandler) ListCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := h.repo.ListAllCategories(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load categories")
		return
	}
	writeJSON(w, http.StatusOK, categories)
}

func (h *CatalogAdminHandler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		SortOrder int    `json:"sort_order"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	category, err := h.repo.CreateCategory(r.Context(), req.Name, req.SortOrder)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create category")
		return
	}
	writeJSON(w, http.StatusCreated, category)
}

func (h *CatalogAdminHandler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.repo.DeleteCategory(r.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "category not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete category")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *CatalogAdminHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	products, err := h.repo.ListAllProducts(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load products")
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (h *CatalogAdminHandler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	var input repository.AdminCreateProductInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if input.PriceCents < 0 || input.Stock < 0 {
		writeError(w, http.StatusBadRequest, "price_cents and stock must be non-negative")
		return
	}

	product, err := h.repo.CreateProduct(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create product")
		return
	}
	writeJSON(w, http.StatusCreated, product)
}

func (h *CatalogAdminHandler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var input repository.AdminUpdateProductInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(input.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	product, err := h.repo.UpdateProduct(r.Context(), id, input)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update product")
		return
	}
	writeJSON(w, http.StatusOK, product)
}

func (h *CatalogAdminHandler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.repo.DeleteProduct(r.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete product")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *CatalogAdminHandler) AddVariant(w http.ResponseWriter, r *http.Request) {
	productID := r.PathValue("id")
	var input repository.AdminVariantInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if input.PriceCents < 0 || input.Stock < 0 {
		writeError(w, http.StatusBadRequest, "price_cents and stock must be non-negative")
		return
	}

	variant, err := h.repo.AddVariant(r.Context(), productID, input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to add variant")
		return
	}
	writeJSON(w, http.StatusCreated, variant)
}

func (h *CatalogAdminHandler) UpdateVariant(w http.ResponseWriter, r *http.Request) {
	variantID := r.PathValue("id")
	var req struct {
		PriceCents int64 `json:"price_cents"`
		Stock      int   `json:"stock"`
		IsActive   bool  `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.PriceCents < 0 || req.Stock < 0 {
		writeError(w, http.StatusBadRequest, "price_cents and stock must be non-negative")
		return
	}

	variant, err := h.repo.UpdateVariant(r.Context(), variantID, req.PriceCents, req.Stock, req.IsActive)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "variant not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update variant")
		return
	}
	writeJSON(w, http.StatusOK, variant)
}

func (h *CatalogAdminHandler) UploadImage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadImageBytes)
	if err := r.ParseMultipartForm(maxUploadImageBytes); err != nil {
		writeError(w, http.StatusBadRequest, "file too large or invalid multipart form")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "image/jpeg"
	}

	url, err := h.storage.Save(r.Context(), header.Filename, contentType, file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"url": url})
}

func (h *CatalogAdminHandler) AttachProductImage(w http.ResponseWriter, r *http.Request) {
	productID := r.PathValue("id")
	var req struct {
		URL     string `json:"url"`
		AltText string `json:"alt_text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.URL) == "" {
		writeError(w, http.StatusBadRequest, "url is required")
		return
	}

	img, err := h.repo.AddProductImage(r.Context(), productID, req.URL, req.AltText)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to attach product image")
		return
	}
	writeJSON(w, http.StatusCreated, img)
}


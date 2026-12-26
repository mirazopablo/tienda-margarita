package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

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

func (h *CatalogAdminHandler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Name      string `json:"name"`
		SortOrder int    `json:"sort_order"`
		IsActive  *bool  `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	category, err := h.repo.UpdateCategory(r.Context(), id, req.Name, req.SortOrder, req.IsActive)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "category not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update category")
		return
	}
	writeJSON(w, http.StatusOK, category)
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
	page, limit, offset := ParsePagination(r)
	q := r.URL.Query()

	filter := repository.AdminProductFilter{
		Query:      q.Get("q"),
		CategoryID: q.Get("category_id"),
		Limit:      limit,
		Offset:     offset,
	}

	if rawActive := strings.TrimSpace(q.Get("is_active")); rawActive != "" {
		parsed, err := strconv.ParseBool(rawActive)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid is_active boolean")
			return
		}
		filter.IsActive = &parsed
	}

	if rawLowStock := strings.TrimSpace(q.Get("low_stock")); rawLowStock != "" {
		parsed, err := strconv.ParseBool(rawLowStock)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid low_stock boolean")
			return
		}
		filter.LowStock = &parsed
	}

	if rawSince := strings.TrimSpace(q.Get("updated_since")); rawSince != "" {
		parsed, err := time.Parse(time.RFC3339, rawSince)
		if err != nil {
			writeError(w, http.StatusBadRequest, "updated_since must be RFC3339 timestamp")
			return
		}
		filter.UpdatedSince = &parsed
	}

	products, total, err := h.repo.ListProductsPaginated(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load products")
		return
	}
	res := NewPaginatedResponse(products, total, page, limit)
	if filter.UpdatedSince != nil {
		deletedIDs, err := h.repo.ListDeletedProductIDsSince(r.Context(), *filter.UpdatedSince)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load deleted product ids")
			return
		}
		res.DeletedIDs = deletedIDs
		res.ServerTime = time.Now().UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, res)
}

// SyncCatalog serves a lightweight pricing/stock snapshot (or incremental delta with ?updated_since=RFC3339).
func (h *CatalogAdminHandler) SyncCatalog(w http.ResponseWriter, r *http.Request) {
	var updatedSince *time.Time
	if rawSince := strings.TrimSpace(r.URL.Query().Get("updated_since")); rawSince != "" {
		parsed, err := time.Parse(time.RFC3339, rawSince)
		if err != nil {
			writeError(w, http.StatusBadRequest, "updated_since must be RFC3339 timestamp")
			return
		}
		updatedSince = &parsed
	}

	result, err := h.repo.SyncCatalog(r.Context(), updatedSince)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to sync catalog")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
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
	if input.PriceCents < 0 || input.Stock < 0 || input.MinStock < 0 {
		writeError(w, http.StatusBadRequest, "price_cents, stock and min_stock must be non-negative")
		return
	}
	if input.CostCents != nil && *input.CostCents < 0 {
		writeError(w, http.StatusBadRequest, "cost_cents must be non-negative")
		return
	}
	if input.ListPriceCents != nil && *input.ListPriceCents < 0 {
		writeError(w, http.StatusBadRequest, "list_price_cents must be non-negative")
		return
	}

	product, err := h.repo.CreateProduct(r.Context(), input)
	if err != nil {
		if errors.Is(err, repository.ErrDuplicateBarcode) || errors.Is(err, repository.ErrDuplicateSKU) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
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
	if input.PriceCents < 0 || input.Stock < 0 || input.MinStock < 0 {
		writeError(w, http.StatusBadRequest, "price_cents, stock and min_stock must be non-negative")
		return
	}
	if input.CostCents != nil && *input.CostCents < 0 {
		writeError(w, http.StatusBadRequest, "cost_cents must be non-negative")
		return
	}
	if input.ListPriceCents != nil && *input.ListPriceCents < 0 {
		writeError(w, http.StatusBadRequest, "list_price_cents must be non-negative")
		return
	}

	variant, err := h.repo.AddVariant(r.Context(), productID, input)
	if err != nil {
		if errors.Is(err, repository.ErrDuplicateBarcode) || errors.Is(err, repository.ErrDuplicateSKU) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to add variant")
		return
	}
	writeJSON(w, http.StatusCreated, variant)
}

func (h *CatalogAdminHandler) UpdateVariant(w http.ResponseWriter, r *http.Request) {
	variantID := r.PathValue("id")
	var req struct {
		SKU            *string         `json:"sku"`
		PriceCents     int64           `json:"price_cents"`
		ListPriceCents json.RawMessage `json:"list_price_cents"`
		CostCents      json.RawMessage `json:"cost_cents"`
		Stock          int             `json:"stock"`
		IsActive       bool            `json:"is_active"`
		Barcode        json.RawMessage `json:"barcode"`
		MinStock       *int            `json:"min_stock"`
		Attributes     json.RawMessage `json:"attributes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.PriceCents < 0 || req.Stock < 0 {
		writeError(w, http.StatusBadRequest, "price_cents and stock must be non-negative")
		return
	}
	if req.MinStock != nil && *req.MinStock < 0 {
		writeError(w, http.StatusBadRequest, "min_stock must be non-negative")
		return
	}

	input := repository.AdminUpdateVariantInput{
		PriceCents: req.PriceCents,
		Stock:      req.Stock,
		IsActive:   req.IsActive,
		MinStock:   req.MinStock,
	}
	if req.SKU != nil {
		trimmedSKU := strings.TrimSpace(*req.SKU)
		if trimmedSKU == "" {
			writeError(w, http.StatusBadRequest, "sku must not be empty")
			return
		}
		input.HasSKU = true
		input.SKU = &trimmedSKU
	}
	if len(req.ListPriceCents) > 0 {
		input.HasListPriceCents = true
		if string(req.ListPriceCents) != "null" {
			var lp int64
			if err := json.Unmarshal(req.ListPriceCents, &lp); err != nil {
				writeError(w, http.StatusBadRequest, "list_price_cents must be an integer or null")
				return
			}
			if lp < 0 {
				writeError(w, http.StatusBadRequest, "list_price_cents must be non-negative")
				return
			}
			input.ListPriceCents = &lp
		}
	}
	if len(req.CostCents) > 0 {
		input.HasCostCents = true
		if string(req.CostCents) != "null" {
			var c int64
			if err := json.Unmarshal(req.CostCents, &c); err != nil {
				writeError(w, http.StatusBadRequest, "cost_cents must be an integer or null")
				return
			}
			if c < 0 {
				writeError(w, http.StatusBadRequest, "cost_cents must be non-negative")
				return
			}
			input.CostCents = &c
		}
	}
	if len(req.Barcode) > 0 {
		input.HasBarcode = true
		if string(req.Barcode) != "null" {
			var b string
			if err := json.Unmarshal(req.Barcode, &b); err != nil {
				writeError(w, http.StatusBadRequest, "barcode must be a string or null")
				return
			}
			input.Barcode = &b
		}
	}
	if len(req.Attributes) > 0 {
		var attrsMap map[string]string
		if err := json.Unmarshal(req.Attributes, &attrsMap); err != nil {
			writeError(w, http.StatusBadRequest, "attributes must be a JSON object of string values")
			return
		}
		input.HasAttributes = true
		input.Attributes = req.Attributes
	}

	variant, err := h.repo.UpdateVariant(r.Context(), variantID, input)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			writeError(w, http.StatusNotFound, "variant not found")
		case errors.Is(err, repository.ErrDuplicateBarcode), errors.Is(err, repository.ErrDuplicateSKU):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to update variant")
		}
		return
	}
	writeJSON(w, http.StatusOK, variant)
}

func (h *CatalogAdminHandler) DeleteVariant(w http.ResponseWriter, r *http.Request) {
	variantID := r.PathValue("id")
	if err := h.repo.DeleteVariant(r.Context(), variantID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "variant not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete variant")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *CatalogAdminHandler) GetVariantByCode(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	res, err := h.repo.FindVariantByCode(r.Context(), code)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "variant not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to lookup variant")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *CatalogAdminHandler) BulkUpdatePrices(w http.ResponseWriter, r *http.Request) {
	var input repository.BulkPricingInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if input.PercentDelta < -90 || input.PercentDelta > 500 {
		writeError(w, http.StatusBadRequest, "percent_delta must be between -90 and 500")
		return
	}
	if input.RoundingStepCents < 0 {
		writeError(w, http.StatusBadRequest, "rounding_step_cents must be non-negative")
		return
	}

	res, err := h.repo.BulkUpdatePrices(r.Context(), input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to process bulk pricing")
		return
	}
	writeJSON(w, http.StatusOK, res)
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
		URL       string                         `json:"url"`
		AltText   string                         `json:"alt_text"`
		SortOrder int                            `json:"sort_order"`
		IsPrimary bool                           `json:"is_primary"`
		VariantID *string                        `json:"variant_id"`
		Images    []repository.AdminAddImageInput `json:"images"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	isBatch := len(req.Images) > 0
	inputs := req.Images
	if !isBatch {
		if strings.TrimSpace(req.URL) == "" {
			writeError(w, http.StatusBadRequest, "url or images[] is required")
			return
		}
		inputs = []repository.AdminAddImageInput{{
			VariantID: req.VariantID,
			URL:       req.URL,
			AltText:   req.AltText,
			SortOrder: req.SortOrder,
			IsPrimary: req.IsPrimary,
		}}
	} else {
		for _, item := range inputs {
			if strings.TrimSpace(item.URL) == "" {
				writeError(w, http.StatusBadRequest, "each image requires a url")
				return
			}
		}
	}

	created, err := h.repo.AddProductImages(r.Context(), productID, inputs)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to attach product image")
		return
	}

	if !isBatch {
		writeJSON(w, http.StatusCreated, created[0])
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *CatalogAdminHandler) UpdateProductImage(w http.ResponseWriter, r *http.Request) {
	productID := r.PathValue("id")
	imageID := r.PathValue("imageId")

	var req struct {
		VariantID json.RawMessage `json:"variant_id"`
		AltText   *string         `json:"alt_text"`
		SortOrder *int            `json:"sort_order"`
		IsPrimary *bool           `json:"is_primary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	input := repository.AdminUpdateImageInput{
		AltText:   req.AltText,
		SortOrder: req.SortOrder,
		IsPrimary: req.IsPrimary,
	}
	if len(req.VariantID) > 0 {
		input.UpdateVariant = true
		if string(req.VariantID) != "null" {
			var vID string
			if err := json.Unmarshal(req.VariantID, &vID); err != nil {
				writeError(w, http.StatusBadRequest, "variant_id must be a string or null")
				return
			}
			input.VariantID = &vID
		}
	}

	img, err := h.repo.UpdateProductImage(r.Context(), productID, imageID, input)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product image not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update product image")
		return
	}
	writeJSON(w, http.StatusOK, img)
}

func (h *CatalogAdminHandler) DeleteProductImage(w http.ResponseWriter, r *http.Request) {
	productID := r.PathValue("id")
	imageID := r.PathValue("imageId")

	deletedURL, shouldDeleteFile, err := h.repo.DeleteProductImage(r.Context(), productID, imageID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "product image not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete product image")
		return
	}

	if shouldDeleteFile {
		_ = h.storage.Delete(r.Context(), deletedURL)
	}
	w.WriteHeader(http.StatusNoContent)
}

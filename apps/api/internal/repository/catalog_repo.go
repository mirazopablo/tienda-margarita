package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiendas-multiples/api/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// CatalogRepository handles read queries for public storefront endpoints.
type CatalogRepository struct {
	pool *pgxpool.Pool
}

// NewCatalogRepository creates a CatalogRepository backed by pgxpool.
func NewCatalogRepository(pool *pgxpool.Pool) *CatalogRepository {
	return &CatalogRepository{pool: pool}
}

func (r *CatalogRepository) GetStoreSettings(ctx context.Context) (domain.StoreSettings, error) {
	var s domain.StoreSettings
	err := r.pool.QueryRow(ctx, `
		SELECT store_name, whatsapp_number, bank_name, bank_account_holder,
		       bank_cbu_cvu, bank_alias, transfer_instructions,
		       fair_mode_active, fair_mode_message, fair_mode_updated_at, updated_at
		FROM store_settings
		WHERE id = 1
	`).Scan(
		&s.StoreName,
		&s.WhatsAppNumber,
		&s.BankName,
		&s.BankAccountHolder,
		&s.BankCBUCVU,
		&s.BankAlias,
		&s.TransferInstructions,
		&s.FairModeActive,
		&s.FairModeMessage,
		&s.FairModeUpdatedAt,
		&s.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.StoreSettings{}, ErrNotFound
	}
	return s, err
}

func (r *CatalogRepository) GetNotificationChannel(ctx context.Context) (string, error) {
	var ch string
	err := r.pool.QueryRow(ctx, `SELECT notification_channel FROM store_settings WHERE id = 1`).Scan(&ch)
	return ch, err
}

func (r *CatalogRepository) GetStoreBootstrap(ctx context.Context) (domain.StoreBootstrap, error) {
	var (
		storeName           string
		logoURL             string
		storefrontURL       string
		brandingRaw         []byte
		modulesRaw          []byte
		catalogSchemaRaw    []byte
		notificationChannel string
		timezone            string
		fairModeActive      bool
		fairModeMessage     string
	)
	err := r.pool.QueryRow(ctx, `
		SELECT store_name, logo_url, storefront_url, branding, modules, catalog_schema,
		       notification_channel, timezone, fair_mode_active, fair_mode_message
		FROM store_settings
		WHERE id = 1
	`).Scan(
		&storeName,
		&logoURL,
		&storefrontURL,
		&brandingRaw,
		&modulesRaw,
		&catalogSchemaRaw,
		&notificationChannel,
		&timezone,
		&fairModeActive,
		&fairModeMessage,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.StoreBootstrap{}, ErrNotFound
	}
	if err != nil {
		return domain.StoreBootstrap{}, err
	}

	var branding domain.StoreBranding
	if len(brandingRaw) > 0 {
		if err := json.Unmarshal(brandingRaw, &branding); err != nil {
			return domain.StoreBootstrap{}, err
		}
	}
	branding.StoreName = storeName
	branding.LogoURL = logoURL
	branding.StorefrontURL = storefrontURL

	var modules domain.StoreModules
	if len(modulesRaw) > 0 {
		if err := json.Unmarshal(modulesRaw, &modules); err != nil {
			return domain.StoreBootstrap{}, err
		}
	}

	var schema domain.CatalogSchema
	if len(catalogSchemaRaw) > 0 {
		if err := json.Unmarshal(catalogSchemaRaw, &schema); err != nil {
			return domain.StoreBootstrap{}, err
		}
	}
	if schema.Attributes == nil {
		schema.Attributes = []domain.CatalogAttributeSchema{}
	}

	return domain.StoreBootstrap{
		Branding:            branding,
		Modules:             modules,
		CatalogSchema:       schema,
		NotificationChannel: notificationChannel,
		Timezone:            timezone,
		FairModeActive:      fairModeActive,
		FairModeMessage:     fairModeMessage,
	}, nil
}

func (r *CatalogRepository) ListCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, slug, parent_id, sort_order, is_active, created_at
		FROM categories
		WHERE is_active = TRUE AND deleted_at IS NULL
		ORDER BY sort_order ASC, name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categories := make([]domain.Category, 0)
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.ParentID, &c.SortOrder, &c.IsActive, &c.CreatedAt); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, rows.Err()
}

func (r *CatalogRepository) ListProducts(ctx context.Context, categoryID string, searchQuery string) ([]domain.Product, error) {
	var args []any
	var conditions []string
	conditions = append(conditions, "is_active = TRUE", "deleted_at IS NULL")

	if categoryID != "" {
		args = append(args, categoryID)
		conditions = append(conditions, fmt.Sprintf("category_id = $%d", len(args)))
	}
	if q := strings.TrimSpace(searchQuery); q != "" {
		args = append(args, "%"+q+"%")
		conditions = append(conditions, fmt.Sprintf("(unaccent(name) ILIKE unaccent($%d) OR unaccent(description) ILIKE unaccent($%d))", len(args), len(args)))
	}

	query := fmt.Sprintf(`
		SELECT id, category_id, name, slug, description, is_active, created_at, updated_at
		FROM products
		WHERE %s
		ORDER BY created_at DESC, name ASC
	`, strings.Join(conditions, " AND "))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]domain.Product, 0)
	productIDs := make([]string, 0)
	indexByID := make(map[string]int)

	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.Variants = []domain.ProductVariant{}
		p.Images = []domain.ProductImage{}
		indexByID[p.ID] = len(products)
		productIDs = append(productIDs, p.ID)
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(productIDs) == 0 {
		return products, nil
	}

	if err := r.attachVariants(ctx, productIDs, products, indexByID); err != nil {
		return nil, err
	}
	if err := r.attachImages(ctx, productIDs, products, indexByID); err != nil {
		return nil, err
	}

	return products, nil
}

func (r *CatalogRepository) GetProductBySlug(ctx context.Context, slug string) (domain.Product, error) {
	var p domain.Product
	err := r.pool.QueryRow(ctx, `
		SELECT id, category_id, name, slug, description, is_active, created_at, updated_at
		FROM products
		WHERE slug = $1 AND is_active = TRUE AND deleted_at IS NULL
	`, slug).Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Product{}, ErrNotFound
	}
	if err != nil {
		return domain.Product{}, err
	}

	p.Variants = []domain.ProductVariant{}
	p.Images = []domain.ProductImage{}
	products := []domain.Product{p}
	indexByID := map[string]int{p.ID: 0}

	if err := r.attachVariants(ctx, []string{p.ID}, products, indexByID); err != nil {
		return domain.Product{}, err
	}
	if err := r.attachImages(ctx, []string{p.ID}, products, indexByID); err != nil {
		return domain.Product{}, err
	}

	return products[0], nil
}

func (r *CatalogRepository) attachVariants(
	ctx context.Context,
	productIDs []string,
	products []domain.Product,
	indexByID map[string]int,
) error {
	rows, err := r.pool.Query(ctx, `
		SELECT id, product_id, sku, barcode, price_cents, list_price_cents, stock, min_stock, attributes, is_active, created_at, updated_at
		FROM product_variants
		WHERE product_id = ANY($1) AND is_active = TRUE AND deleted_at IS NULL
		ORDER BY price_cents ASC, sku ASC
	`, productIDs)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var v domain.ProductVariant
		if err := rows.Scan(
			&v.ID, &v.ProductID, &v.SKU, &v.Barcode, &v.PriceCents, &v.ListPriceCents, &v.Stock, &v.MinStock,
			&v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
		); err != nil {
			return err
		}
		if idx, ok := indexByID[v.ProductID]; ok {
			products[idx].Variants = append(products[idx].Variants, v)
		}
	}
	return rows.Err()
}

func (r *CatalogRepository) attachImages(
	ctx context.Context,
	productIDs []string,
	products []domain.Product,
	indexByID map[string]int,
) error {
	rows, err := r.pool.Query(ctx, `
		SELECT id, product_id, variant_id, url, alt_text, sort_order, is_primary
		FROM product_images
		WHERE product_id = ANY($1)
		ORDER BY is_primary DESC, sort_order ASC
	`, productIDs)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var img domain.ProductImage
		if err := rows.Scan(&img.ID, &img.ProductID, &img.VariantID, &img.URL, &img.AltText, &img.SortOrder, &img.IsPrimary); err != nil {
			return err
		}
		if idx, ok := indexByID[img.ProductID]; ok {
			products[idx].Images = append(products[idx].Images, img)
		}
	}
	return rows.Err()
}


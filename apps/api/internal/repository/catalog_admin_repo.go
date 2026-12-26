package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"tiendas-multiples/api/internal/domain"
)

var slugNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

var (
	ErrDuplicateBarcode = errors.New("barcode already exists")
	ErrDuplicateSKU     = errors.New("sku already exists")
)

type AdminCreateProductInput struct {
	CategoryID  *string         `json:"category_id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	SKU            string          `json:"sku"`
	Barcode        *string         `json:"barcode"`
	PriceCents     int64           `json:"price_cents"`
	ListPriceCents *int64          `json:"list_price_cents"`
	CostCents      *int64          `json:"cost_cents"`
	Stock       int             `json:"stock"`
	MinStock    int             `json:"min_stock"`
	Attributes  json.RawMessage `json:"attributes"`
	ImageURL    string          `json:"image_url"`
}

type AdminUpdateProductInput struct {
	CategoryID  *string `json:"category_id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	IsActive    bool    `json:"is_active"`
}

type AdminVariantInput struct {
	SKU            string          `json:"sku"`
	Barcode        *string         `json:"barcode"`
	PriceCents     int64           `json:"price_cents"`
	ListPriceCents *int64          `json:"list_price_cents"`
	CostCents      *int64          `json:"cost_cents"`
	Stock          int             `json:"stock"`
	MinStock       int             `json:"min_stock"`
	Attributes     json.RawMessage `json:"attributes"`
	IsActive       bool            `json:"is_active"`
	ImageURL       string          `json:"image_url"`
}

type AdminUpdateVariantInput struct {
	SKU               *string
	HasSKU            bool
	PriceCents        int64
	ListPriceCents    *int64
	HasListPriceCents bool
	CostCents         *int64
	HasCostCents      bool
	Stock             int
	IsActive          bool
	Barcode           *string
	HasBarcode        bool
	MinStock          *int
	Attributes        json.RawMessage
	HasAttributes     bool
}

type AdminAddImageInput struct {
	VariantID *string `json:"variant_id"`
	URL       string  `json:"url"`
	AltText   string  `json:"alt_text"`
	SortOrder int     `json:"sort_order"`
	IsPrimary bool    `json:"is_primary"`
}

type AdminUpdateImageInput struct {
	VariantID     *string
	UpdateVariant bool
	AltText       *string
	SortOrder     *int
	IsPrimary     *bool
}

type VariantLookupResult struct {
	Product         domain.Product        `json:"product"`
	Variant         domain.ProductVariant `json:"variant"`
	PrimaryImageURL string                `json:"primary_image_url"`
}

type AdminProductFilter struct {
	Query        string
	CategoryID   string
	IsActive     *bool
	LowStock     *bool
	UpdatedSince *time.Time
	Limit        int
	Offset       int
}

// CatalogSyncItem contains only the critical pricing, stock, and availability fields for fast POS/mobile sync.
type CatalogSyncItem struct {
	ProductID       string          `json:"product_id"`
	ProductName     string          `json:"product_name"`
	ProductIsActive bool            `json:"product_is_active"`
	VariantID       string          `json:"variant_id"`
	SKU             string          `json:"sku"`
	Barcode         *string         `json:"barcode,omitempty"`
	PriceCents      int64           `json:"price_cents"`
	ListPriceCents  *int64          `json:"list_price_cents,omitempty"`
	Stock           int             `json:"stock"`
	MinStock        int             `json:"min_stock"`
	Attributes      json.RawMessage `json:"attributes"`
	ImageURL        *string         `json:"image_url,omitempty"`
	IsActive        bool            `json:"is_active"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// CatalogSyncResult is the lightweight payload returned by GET /api/v1/admin/catalog/sync.
type CatalogSyncResult struct {
	Items             []CatalogSyncItem `json:"items"`
	DeletedVariantIDs []string          `json:"deleted_variant_ids,omitempty"`
	DeletedProductIDs []string          `json:"deleted_product_ids,omitempty"`
	Incremental       bool              `json:"incremental"`
	ServerTime        string            `json:"server_time"`
}

type BulkPricingInput struct {
	CategoryID        *string `json:"category_id"`
	PercentDelta      float64 `json:"percent_delta"`
	RoundingStepCents int64   `json:"rounding_step_cents"`
	Preview           bool    `json:"preview"`
}

type BulkPricingSampleItem struct {
	VariantID     string `json:"variant_id"`
	ProductName   string `json:"product_name"`
	SKU           string `json:"sku"`
	OldPriceCents int64  `json:"old_price_cents"`
	NewPriceCents int64  `json:"new_price_cents"`
}

type BulkPricingResult struct {
	Preview               bool                    `json:"preview"`
	AffectedVariantsCount int                     `json:"affected_variants_count"`
	Sample                []BulkPricingSampleItem `json:"sample"`
}

// CatalogAdminRepository handles admin CRUD for categories, products, variants, and images.
type CatalogAdminRepository struct {
	pool *pgxpool.Pool
}

func NewCatalogAdminRepository(pool *pgxpool.Pool) *CatalogAdminRepository {
	return &CatalogAdminRepository{pool: pool}
}

func (r *CatalogAdminRepository) ListAllCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, slug, parent_id, sort_order, is_active, created_at
		FROM categories
		WHERE deleted_at IS NULL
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

func (r *CatalogAdminRepository) CreateCategory(ctx context.Context, name string, sortOrder int) (domain.Category, error) {
	cleanName := strings.TrimSpace(name)
	slug := fmt.Sprintf("%s-%d", slugifyText(cleanName), time.Now().Unix()%10000)

	var c domain.Category
	err := r.pool.QueryRow(ctx, `
		INSERT INTO categories (name, slug, sort_order, is_active)
		VALUES ($1, $2, $3, TRUE)
		RETURNING id, name, slug, parent_id, sort_order, is_active, created_at
	`, cleanName, slug, sortOrder).Scan(
		&c.ID, &c.Name, &c.Slug, &c.ParentID, &c.SortOrder, &c.IsActive, &c.CreatedAt,
	)
	return c, err
}

func (r *CatalogAdminRepository) UpdateCategory(
	ctx context.Context,
	id, name string,
	sortOrder int,
	isActive *bool,
) (domain.Category, error) {
	var c domain.Category
	err := r.pool.QueryRow(ctx, `
		UPDATE categories
		SET name = $1,
		    sort_order = $2,
		    is_active = COALESCE($3, is_active),
		    updated_at = NOW()
		WHERE id = $4 AND deleted_at IS NULL
		RETURNING id, name, slug, parent_id, sort_order, is_active, created_at
	`, strings.TrimSpace(name), sortOrder, isActive, id).Scan(
		&c.ID, &c.Name, &c.Slug, &c.ParentID, &c.SortOrder, &c.IsActive, &c.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Category{}, ErrNotFound
	}
	return c, err
}

func (r *CatalogAdminRepository) DeleteCategory(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE categories
		SET deleted_at = NOW(), is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *CatalogAdminRepository) ListAllProducts(ctx context.Context) ([]domain.Product, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, category_id, name, slug, description, is_active, created_at, updated_at
		FROM products
		WHERE deleted_at IS NULL
		ORDER BY created_at DESC, name ASC
	`)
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

	vRows, err := r.pool.Query(ctx, `
		SELECT id, product_id, sku, barcode, price_cents, list_price_cents, cost_cents, stock, min_stock, attributes, is_active, created_at, updated_at
		FROM product_variants
		WHERE product_id = ANY($1) AND deleted_at IS NULL
		ORDER BY price_cents ASC, sku ASC
	`, productIDs)
	if err != nil {
		return nil, err
	}
	for vRows.Next() {
		var v domain.ProductVariant
		if err := vRows.Scan(
			&v.ID, &v.ProductID, &v.SKU, &v.Barcode, &v.PriceCents, &v.ListPriceCents, &v.CostCents, &v.Stock, &v.MinStock,
			&v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
		); err != nil {
			vRows.Close()
			return nil, err
		}
		if idx, ok := indexByID[v.ProductID]; ok {
			products[idx].Variants = append(products[idx].Variants, v)
		}
	}
	vRows.Close()

	iRows, err := r.pool.Query(ctx, `
		SELECT id, product_id, variant_id, url, alt_text, sort_order, is_primary
		FROM product_images
		WHERE product_id = ANY($1)
		ORDER BY is_primary DESC, sort_order ASC
	`, productIDs)
	if err != nil {
		return nil, err
	}
	for iRows.Next() {
		var img domain.ProductImage
		if err := iRows.Scan(&img.ID, &img.ProductID, &img.VariantID, &img.URL, &img.AltText, &img.SortOrder, &img.IsPrimary); err != nil {
			iRows.Close()
			return nil, err
		}
		if idx, ok := indexByID[img.ProductID]; ok {
			products[idx].Images = append(products[idx].Images, img)
		}
	}
	iRows.Close()

	return products, nil
}

func (r *CatalogAdminRepository) ListProductsPaginated(
	ctx context.Context,
	filter AdminProductFilter,
) ([]domain.Product, int, error) {
	conditions := []string{"p.deleted_at IS NULL"}
	var args []any

	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, "%"+q+"%")
		idx := len(args)
		conditions = append(conditions, fmt.Sprintf(`(
			unaccent(p.name) ILIKE unaccent($%d)
			OR EXISTS (
				SELECT 1 FROM product_variants pv
				WHERE pv.product_id = p.id
				  AND pv.deleted_at IS NULL
				  AND (pv.sku ILIKE $%d OR COALESCE(pv.barcode, '') ILIKE $%d)
			)
		)`, idx, idx, idx))
	}
	if catID := strings.TrimSpace(filter.CategoryID); catID != "" {
		args = append(args, catID)
		conditions = append(conditions, fmt.Sprintf("p.category_id = $%d", len(args)))
	}
	if filter.IsActive != nil {
		args = append(args, *filter.IsActive)
		conditions = append(conditions, fmt.Sprintf("p.is_active = $%d", len(args)))
	}
	if filter.LowStock != nil && *filter.LowStock {
		conditions = append(conditions, `EXISTS (
			SELECT 1 FROM product_variants pv
			WHERE pv.product_id = p.id
			  AND pv.deleted_at IS NULL
			  AND pv.is_active = TRUE
			  AND pv.stock <= pv.min_stock
		)`)
	}
	if filter.UpdatedSince != nil {
		args = append(args, *filter.UpdatedSince)
		idx := len(args)
		conditions = append(conditions, fmt.Sprintf(`(
			p.updated_at >= $%d
			OR EXISTS (
				SELECT 1 FROM product_variants pv
				WHERE pv.product_id = p.id AND pv.updated_at >= $%d
			)
		)`, idx, idx))
	}

	whereClause := strings.Join(conditions, " AND ")

	var total int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM products p WHERE %s", whereClause)
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []domain.Product{}, 0, nil
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	pageArgs := append(append([]any{}, args...), limit, offset)
	listQuery := fmt.Sprintf(`
		SELECT p.id, p.category_id, p.name, p.slug, p.description, p.is_active, p.created_at, p.updated_at
		FROM products p
		WHERE %s
		ORDER BY p.created_at DESC, p.name ASC
		LIMIT $%d OFFSET $%d
	`, whereClause, len(args)+1, len(args)+2)

	rows, err := r.pool.Query(ctx, listQuery, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	products := make([]domain.Product, 0)
	productIDs := make([]string, 0)
	indexByID := make(map[string]int)

	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, err
		}
		p.Variants = []domain.ProductVariant{}
		p.Images = []domain.ProductImage{}
		indexByID[p.ID] = len(products)
		productIDs = append(productIDs, p.ID)
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(productIDs) == 0 {
		return products, total, nil
	}

	vRows, err := r.pool.Query(ctx, `
		SELECT id, product_id, sku, barcode, price_cents, list_price_cents, cost_cents, stock, min_stock, attributes, is_active, created_at, updated_at
		FROM product_variants
		WHERE product_id = ANY($1) AND deleted_at IS NULL
		ORDER BY price_cents ASC, sku ASC
	`, productIDs)
	if err != nil {
		return nil, 0, err
	}
	for vRows.Next() {
		var v domain.ProductVariant
		if err := vRows.Scan(
			&v.ID, &v.ProductID, &v.SKU, &v.Barcode, &v.PriceCents, &v.ListPriceCents, &v.CostCents, &v.Stock, &v.MinStock,
			&v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
		); err != nil {
			vRows.Close()
			return nil, 0, err
		}
		if idx, ok := indexByID[v.ProductID]; ok {
			products[idx].Variants = append(products[idx].Variants, v)
		}
	}
	vRows.Close()

	iRows, err := r.pool.Query(ctx, `
		SELECT id, product_id, variant_id, url, alt_text, sort_order, is_primary
		FROM product_images
		WHERE product_id = ANY($1)
		ORDER BY is_primary DESC, sort_order ASC
	`, productIDs)
	if err != nil {
		return nil, 0, err
	}
	for iRows.Next() {
		var img domain.ProductImage
		if err := iRows.Scan(&img.ID, &img.ProductID, &img.VariantID, &img.URL, &img.AltText, &img.SortOrder, &img.IsPrimary); err != nil {
			iRows.Close()
			return nil, 0, err
		}
		if idx, ok := indexByID[img.ProductID]; ok {
			products[idx].Images = append(products[idx].Images, img)
		}
	}
	iRows.Close()

	return products, total, nil
}

func (r *CatalogAdminRepository) ListDeletedProductIDsSince(ctx context.Context, since time.Time) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id
		FROM products
		WHERE deleted_at >= $1
		   OR (is_active = FALSE AND updated_at >= $1)
		ORDER BY updated_at DESC
	`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SyncCatalog returns a lightweight snapshot (or incremental delta when updatedSince is set)
// containing only pricing, stock, and availability fields for Quick Sales / POS clients.
func (r *CatalogAdminRepository) SyncCatalog(ctx context.Context, updatedSince *time.Time) (CatalogSyncResult, error) {
	// Capture serverTime before querying so concurrent updates are not skipped on the next cursor.
	serverTime := time.Now().UTC().Format(time.RFC3339)

	query := `
		SELECT
			p.id,
			p.name,
			p.is_active,
			pv.id,
			pv.sku,
			pv.barcode,
			pv.price_cents,
			pv.list_price_cents,
			pv.stock,
			pv.min_stock,
			pv.attributes,
			img.url AS image_url,
			pv.is_active,
			GREATEST(p.updated_at, pv.updated_at) AS updated_at
		FROM product_variants pv
		INNER JOIN products p ON p.id = pv.product_id
		LEFT JOIN LATERAL (
			SELECT pi.url
			FROM product_images pi
			WHERE pi.product_id = p.id
			  AND (pi.variant_id = pv.id OR pi.variant_id IS NULL)
			ORDER BY (pi.variant_id = pv.id) DESC, pi.is_primary DESC, pi.sort_order ASC
			LIMIT 1
		) img ON TRUE
		WHERE p.deleted_at IS NULL
		  AND pv.deleted_at IS NULL
	`
	var args []any
	if updatedSince != nil {
		args = append(args, *updatedSince)
		query += " AND (p.updated_at >= $1 OR pv.updated_at >= $1)"
	}
	query += " ORDER BY p.name ASC, pv.sku ASC"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return CatalogSyncResult{}, err
	}
	defer rows.Close()

	items := make([]CatalogSyncItem, 0)
	for rows.Next() {
		var item CatalogSyncItem
		if err := rows.Scan(
			&item.ProductID,
			&item.ProductName,
			&item.ProductIsActive,
			&item.VariantID,
			&item.SKU,
			&item.Barcode,
			&item.PriceCents,
			&item.ListPriceCents,
			&item.Stock,
			&item.MinStock,
			&item.Attributes,
			&item.ImageURL,
			&item.IsActive,
			&item.UpdatedAt,
		); err != nil {
			return CatalogSyncResult{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return CatalogSyncResult{}, err
	}

	result := CatalogSyncResult{
		Items:       items,
		Incremental: updatedSince != nil,
		ServerTime:  serverTime,
	}

	if updatedSince != nil {
		deletedProductIDs, err := r.ListDeletedProductIDsSince(ctx, *updatedSince)
		if err != nil {
			return CatalogSyncResult{}, err
		}
		result.DeletedProductIDs = deletedProductIDs

		vRows, err := r.pool.Query(ctx, `
			SELECT pv.id
			FROM product_variants pv
			INNER JOIN products p ON p.id = pv.product_id
			WHERE pv.deleted_at >= $1
			   OR (pv.is_active = FALSE AND pv.updated_at >= $1)
			   OR p.deleted_at >= $1
			   OR (p.is_active = FALSE AND p.updated_at >= $1)
			ORDER BY pv.updated_at DESC
		`, *updatedSince)
		if err != nil {
			return CatalogSyncResult{}, err
		}
		defer vRows.Close()

		deletedVariantIDs := make([]string, 0)
		for vRows.Next() {
			var id string
			if err := vRows.Scan(&id); err != nil {
				return CatalogSyncResult{}, err
			}
			deletedVariantIDs = append(deletedVariantIDs, id)
		}
		if err := vRows.Err(); err != nil {
			return CatalogSyncResult{}, err
		}
		result.DeletedVariantIDs = deletedVariantIDs
	}

	return result, nil
}

func (r *CatalogAdminRepository) CreateProduct(ctx context.Context, input AdminCreateProductInput) (domain.Product, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Product{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cleanName := strings.TrimSpace(input.Name)
	suffix := time.Now().UnixNano() % 100000
	slug := fmt.Sprintf("%s-%d", slugifyText(cleanName), suffix)

	var p domain.Product
	err = tx.QueryRow(ctx, `
		INSERT INTO products (category_id, name, slug, description, is_active)
		VALUES ($1, $2, $3, $4, TRUE)
		RETURNING id, category_id, name, slug, description, is_active, created_at, updated_at
	`, input.CategoryID, cleanName, slug, strings.TrimSpace(input.Description)).Scan(
		&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return domain.Product{}, err
	}

	sku := strings.TrimSpace(input.SKU)
	if sku == "" {
		sku = fmt.Sprintf("SKU-%d", suffix)
	}
	attrs := input.Attributes
	if len(attrs) == 0 {
		attrs = json.RawMessage(`{"presentacion":"Estándar"}`)
	}
	barcode := normalizeOptionalText(input.Barcode)

	var v domain.ProductVariant
	err = tx.QueryRow(ctx, `
		INSERT INTO product_variants (product_id, sku, barcode, price_cents, list_price_cents, cost_cents, stock, min_stock, attributes, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, TRUE)
		RETURNING id, product_id, sku, barcode, price_cents, list_price_cents, cost_cents, stock, min_stock, attributes, is_active, created_at, updated_at
	`, p.ID, sku, barcode, input.PriceCents, input.ListPriceCents, input.CostCents, input.Stock, input.MinStock, attrs).Scan(
		&v.ID, &v.ProductID, &v.SKU, &v.Barcode, &v.PriceCents, &v.ListPriceCents, &v.CostCents, &v.Stock, &v.MinStock,
		&v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return domain.Product{}, mapVariantConstraintError(err)
	}
	p.Variants = []domain.ProductVariant{v}

	if imgURL := strings.TrimSpace(input.ImageURL); imgURL != "" {
		var img domain.ProductImage
		err = tx.QueryRow(ctx, `
			INSERT INTO product_images (product_id, url, alt_text, sort_order, is_primary)
			VALUES ($1, $2, $3, 0, TRUE)
			RETURNING id, product_id, variant_id, url, alt_text, sort_order, is_primary
		`, p.ID, imgURL, cleanName).Scan(
			&img.ID, &img.ProductID, &img.VariantID, &img.URL, &img.AltText, &img.SortOrder, &img.IsPrimary,
		)
		if err != nil {
			return domain.Product{}, err
		}
		p.Images = []domain.ProductImage{img}
	} else {
		p.Images = []domain.ProductImage{}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Product{}, err
	}
	return p, nil
}

func (r *CatalogAdminRepository) UpdateProduct(ctx context.Context, productID string, input AdminUpdateProductInput) (domain.Product, error) {
	var p domain.Product
	err := r.pool.QueryRow(ctx, `
		UPDATE products
		SET category_id = $1,
		    name = $2,
		    description = $3,
		    is_active = $4,
		    updated_at = NOW()
		WHERE id = $5 AND deleted_at IS NULL
		RETURNING id, category_id, name, slug, description, is_active, created_at, updated_at
	`, input.CategoryID, strings.TrimSpace(input.Name), strings.TrimSpace(input.Description), input.IsActive, productID).Scan(
		&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Product{}, ErrNotFound
	}
	return p, err
}

func (r *CatalogAdminRepository) DeleteProduct(ctx context.Context, productID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE products
		SET deleted_at = NOW(), is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`, productID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if _, err := tx.Exec(ctx, `
		UPDATE product_variants
		SET deleted_at = NOW(), is_active = FALSE, updated_at = NOW()
		WHERE product_id = $1 AND deleted_at IS NULL
	`, productID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *CatalogAdminRepository) AddVariant(ctx context.Context, productID string, input AdminVariantInput) (domain.ProductVariant, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.ProductVariant{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	sku := strings.TrimSpace(input.SKU)
	if sku == "" {
		sku = fmt.Sprintf("SKU-%d", time.Now().UnixNano()%100000)
	}
	attrs := input.Attributes
	if len(attrs) == 0 {
		attrs = json.RawMessage(`{"presentacion":"Variante"}`)
	}
	barcode := normalizeOptionalText(input.Barcode)

	var v domain.ProductVariant
	err = tx.QueryRow(ctx, `
		INSERT INTO product_variants (product_id, sku, barcode, price_cents, list_price_cents, cost_cents, stock, min_stock, attributes, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, TRUE)
		RETURNING id, product_id, sku, barcode, price_cents, list_price_cents, cost_cents, stock, min_stock, attributes, is_active, created_at, updated_at
	`, productID, sku, barcode, input.PriceCents, input.ListPriceCents, input.CostCents, input.Stock, input.MinStock, attrs).Scan(
		&v.ID, &v.ProductID, &v.SKU, &v.Barcode, &v.PriceCents, &v.ListPriceCents, &v.CostCents, &v.Stock, &v.MinStock,
		&v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return domain.ProductVariant{}, mapVariantConstraintError(err)
	}

	if imgURL := strings.TrimSpace(input.ImageURL); imgURL != "" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO product_images (product_id, variant_id, url, alt_text, sort_order, is_primary)
			VALUES ($1, $2, $3, $4, 0, FALSE)
		`, productID, v.ID, imgURL, sku); err != nil {
			return domain.ProductVariant{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.ProductVariant{}, err
	}
	return v, nil
}

func (r *CatalogAdminRepository) UpdateVariant(ctx context.Context, variantID string, input AdminUpdateVariantInput) (domain.ProductVariant, error) {
	var cleanSKU string
	if input.HasSKU && input.SKU != nil {
		cleanSKU = strings.TrimSpace(*input.SKU)
	}
	var v domain.ProductVariant
	err := r.pool.QueryRow(ctx, `
		UPDATE product_variants
		SET sku = CASE WHEN $1 THEN $2 ELSE sku END,
		    price_cents = $3,
		    list_price_cents = CASE WHEN $4 THEN $5 ELSE list_price_cents END,
		    cost_cents = CASE WHEN $6 THEN $7 ELSE cost_cents END,
		    stock = $8,
		    is_active = $9,
		    barcode = CASE WHEN $10 THEN $11 ELSE barcode END,
		    min_stock = COALESCE($12, min_stock),
		    attributes = CASE WHEN $13 THEN $14 ELSE attributes END,
		    updated_at = NOW()
		WHERE id = $15 AND deleted_at IS NULL
		RETURNING id, product_id, sku, barcode, price_cents, list_price_cents, cost_cents, stock, min_stock, attributes, is_active, created_at, updated_at
	`, input.HasSKU, cleanSKU, input.PriceCents, input.HasListPriceCents, input.ListPriceCents, input.HasCostCents, input.CostCents, input.Stock, input.IsActive, input.HasBarcode, normalizeOptionalText(input.Barcode), input.MinStock, input.HasAttributes, input.Attributes, variantID).Scan(
		&v.ID, &v.ProductID, &v.SKU, &v.Barcode, &v.PriceCents, &v.ListPriceCents, &v.CostCents, &v.Stock, &v.MinStock,
		&v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ProductVariant{}, ErrNotFound
	}
	if err != nil {
		return domain.ProductVariant{}, mapVariantConstraintError(err)
	}
	return v, nil
}

func (r *CatalogAdminRepository) DeleteVariant(ctx context.Context, variantID string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE product_variants
		SET deleted_at = NOW(), is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`, variantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *CatalogAdminRepository) AddProductImages(
	ctx context.Context,
	productID string,
	inputs []AdminAddImageInput,
) ([]domain.ProductImage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM products WHERE id = $1 AND deleted_at IS NULL)
	`, productID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNotFound
	}

	var hasPrimary bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM product_images WHERE product_id = $1 AND is_primary = TRUE)
	`, productID).Scan(&hasPrimary); err != nil {
		return nil, err
	}

	// Ensure at most one incoming image is marked primary; if none and product has no primary, promote the first.
	primaryIdx := -1
	for i := range inputs {
		if inputs[i].IsPrimary {
			primaryIdx = i
		}
	}
	if primaryIdx == -1 && !hasPrimary && len(inputs) > 0 {
		primaryIdx = 0
	}

	if primaryIdx != -1 && hasPrimary {
		if _, err := tx.Exec(ctx, `
			UPDATE product_images
			SET is_primary = FALSE
			WHERE product_id = $1 AND is_primary = TRUE
		`, productID); err != nil {
			return nil, err
		}
	}

	created := make([]domain.ProductImage, 0, len(inputs))
	for i, item := range inputs {
		isPrimary := i == primaryIdx
		var img domain.ProductImage
		err := tx.QueryRow(ctx, `
			INSERT INTO product_images (product_id, variant_id, url, alt_text, sort_order, is_primary)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, product_id, variant_id, url, alt_text, sort_order, is_primary
		`, productID, normalizeOptionalText(item.VariantID), strings.TrimSpace(item.URL), strings.TrimSpace(item.AltText), item.SortOrder, isPrimary).Scan(
			&img.ID, &img.ProductID, &img.VariantID, &img.URL, &img.AltText, &img.SortOrder, &img.IsPrimary,
		)
		if err != nil {
			return nil, err
		}
		created = append(created, img)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return created, nil
}

func (r *CatalogAdminRepository) UpdateProductImage(
	ctx context.Context,
	productID, imageID string,
	input AdminUpdateImageInput,
) (domain.ProductImage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.ProductImage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if input.IsPrimary != nil && *input.IsPrimary {
		if _, err := tx.Exec(ctx, `
			UPDATE product_images
			SET is_primary = FALSE
			WHERE product_id = $1 AND id <> $2 AND is_primary = TRUE
		`, productID, imageID); err != nil {
			return domain.ProductImage{}, err
		}
	}

	var altText *string
	if input.AltText != nil {
		trimmed := strings.TrimSpace(*input.AltText)
		altText = &trimmed
	}

	var img domain.ProductImage
	err = tx.QueryRow(ctx, `
		UPDATE product_images
		SET variant_id = CASE WHEN $1 THEN $2 ELSE variant_id END,
		    alt_text = COALESCE($3, alt_text),
		    sort_order = COALESCE($4, sort_order),
		    is_primary = COALESCE($5, is_primary)
		WHERE id = $6 AND product_id = $7
		RETURNING id, product_id, variant_id, url, alt_text, sort_order, is_primary
	`, input.UpdateVariant, normalizeOptionalText(input.VariantID), altText, input.SortOrder, input.IsPrimary, imageID, productID).Scan(
		&img.ID, &img.ProductID, &img.VariantID, &img.URL, &img.AltText, &img.SortOrder, &img.IsPrimary,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ProductImage{}, ErrNotFound
	}
	if err != nil {
		return domain.ProductImage{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.ProductImage{}, err
	}
	return img, nil
}

func (r *CatalogAdminRepository) DeleteProductImage(
	ctx context.Context,
	productID, imageID string,
) (deletedURL string, shouldDeleteFile bool, err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var wasPrimary bool
	err = tx.QueryRow(ctx, `
		DELETE FROM product_images
		WHERE id = $1 AND product_id = $2
		RETURNING url, is_primary
	`, imageID, productID).Scan(&deletedURL, &wasPrimary)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, ErrNotFound
	}
	if err != nil {
		return "", false, err
	}

	if wasPrimary {
		if _, err := tx.Exec(ctx, `
			UPDATE product_images
			SET is_primary = TRUE
			WHERE id = (
				SELECT id
				FROM product_images
				WHERE product_id = $1
				ORDER BY sort_order ASC, id ASC
				LIMIT 1
			)
		`, productID); err != nil {
			return "", false, err
		}
	}

	var refCount int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM product_images WHERE url = $1
	`, deletedURL).Scan(&refCount); err != nil {
		return "", false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", false, err
	}

	return deletedURL, refCount == 0, nil
}

func (r *CatalogAdminRepository) FindVariantByCode(ctx context.Context, code string) (VariantLookupResult, error) {
	cleanCode := strings.TrimSpace(code)
	if cleanCode == "" {
		return VariantLookupResult{}, ErrNotFound
	}

	var res VariantLookupResult
	var primaryImg *string
	err := r.pool.QueryRow(ctx, `
		SELECT
			p.id, p.category_id, p.name, p.slug, p.description, p.is_active, p.created_at, p.updated_at,
			pv.id, pv.product_id, pv.sku, pv.barcode, pv.price_cents, pv.list_price_cents, pv.cost_cents, pv.stock, pv.min_stock, pv.attributes, pv.is_active, pv.created_at, pv.updated_at,
			img.url
		FROM product_variants pv
		JOIN products p ON p.id = pv.product_id
		LEFT JOIN LATERAL (
			SELECT pi.url
			FROM product_images pi
			WHERE pi.product_id = p.id
			ORDER BY (pi.variant_id = pv.id) DESC, pi.is_primary DESC, pi.sort_order ASC
			LIMIT 1
		) img ON TRUE
		WHERE (pv.barcode = $1 OR LOWER(pv.sku) = LOWER($1))
		  AND pv.deleted_at IS NULL
		  AND p.deleted_at IS NULL
		LIMIT 1
	`, cleanCode).Scan(
		&res.Product.ID, &res.Product.CategoryID, &res.Product.Name, &res.Product.Slug,
		&res.Product.Description, &res.Product.IsActive, &res.Product.CreatedAt, &res.Product.UpdatedAt,
		&res.Variant.ID, &res.Variant.ProductID, &res.Variant.SKU, &res.Variant.Barcode,
		&res.Variant.PriceCents, &res.Variant.ListPriceCents, &res.Variant.CostCents, &res.Variant.Stock, &res.Variant.MinStock, &res.Variant.Attributes,
		&res.Variant.IsActive, &res.Variant.CreatedAt, &res.Variant.UpdatedAt,
		&primaryImg,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return VariantLookupResult{}, ErrNotFound
	}
	if err != nil {
		return VariantLookupResult{}, err
	}
	if primaryImg != nil {
		res.PrimaryImageURL = *primaryImg
	}
	return res, nil
}

// ComputeBulkPrice calculates a new price in cents with optional rounding step.
func ComputeBulkPrice(oldPriceCents int64, percentDelta float64, roundingStepCents int64) int64 {
	raw := math.Round(float64(oldPriceCents) * (1.0 + percentDelta/100.0))
	if roundingStepCents > 1 {
		step := float64(roundingStepCents)
		raw = math.Round(raw/step) * step
	}
	if raw < 0 {
		return 0
	}
	return int64(raw)
}

func (r *CatalogAdminRepository) BulkUpdatePrices(
	ctx context.Context,
	input BulkPricingInput,
) (BulkPricingResult, error) {
	conditions := []string{
		"pv.deleted_at IS NULL",
		"p.deleted_at IS NULL",
		"pv.is_active = TRUE",
		"p.is_active = TRUE",
	}
	var args []any
	if input.CategoryID != nil && strings.TrimSpace(*input.CategoryID) != "" {
		args = append(args, strings.TrimSpace(*input.CategoryID))
		conditions = append(conditions, fmt.Sprintf("p.category_id = $%d", len(args)))
	}

	query := fmt.Sprintf(`
		SELECT pv.id, pv.product_id, p.name, pv.sku, pv.price_cents
		FROM product_variants pv
		JOIN products p ON p.id = pv.product_id
		WHERE %s
		ORDER BY p.name ASC, pv.sku ASC
	`, strings.Join(conditions, " AND "))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return BulkPricingResult{}, err
	}
	defer rows.Close()

	type variantRow struct {
		id        string
		productID string
		name      string
		sku       string
		oldPrice  int64
		newPrice  int64
	}
	var targets []variantRow
	for rows.Next() {
		var vr variantRow
		if err := rows.Scan(&vr.id, &vr.productID, &vr.name, &vr.sku, &vr.oldPrice); err != nil {
			return BulkPricingResult{}, err
		}
		vr.newPrice = ComputeBulkPrice(vr.oldPrice, input.PercentDelta, input.RoundingStepCents)
		targets = append(targets, vr)
	}
	if err := rows.Err(); err != nil {
		return BulkPricingResult{}, err
	}

	sampleLimit := 20
	if len(targets) < sampleLimit {
		sampleLimit = len(targets)
	}
	sample := make([]BulkPricingSampleItem, 0, sampleLimit)
	for i := 0; i < sampleLimit; i++ {
		sample = append(sample, BulkPricingSampleItem{
			VariantID:     targets[i].id,
			ProductName:   targets[i].name,
			SKU:           targets[i].sku,
			OldPriceCents: targets[i].oldPrice,
			NewPriceCents: targets[i].newPrice,
		})
	}

	res := BulkPricingResult{
		Preview:               input.Preview,
		AffectedVariantsCount: len(targets),
		Sample:                sample,
	}
	if input.Preview || len(targets) == 0 {
		return res, nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return BulkPricingResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	productIDSet := make(map[string]struct{})
	for _, t := range targets {
		if _, err := tx.Exec(ctx, `
			UPDATE product_variants
			SET price_cents = $1, updated_at = NOW()
			WHERE id = $2
		`, t.newPrice, t.id); err != nil {
			return BulkPricingResult{}, err
		}
		productIDSet[t.productID] = struct{}{}
	}

	productIDs := make([]string, 0, len(productIDSet))
	for pid := range productIDSet {
		productIDs = append(productIDs, pid)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE products SET updated_at = NOW() WHERE id = ANY($1)
	`, productIDs); err != nil {
		return BulkPricingResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return BulkPricingResult{}, err
	}
	return res, nil
}

func normalizeOptionalText(val *string) *string {
	if val == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*val)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func mapVariantConstraintError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if strings.Contains(pgErr.ConstraintName, "barcode") {
			return ErrDuplicateBarcode
		}
		if strings.Contains(pgErr.ConstraintName, "sku") {
			return ErrDuplicateSKU
		}
	}
	return err
}

func slugifyText(input string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	normalized, _, err := transform.String(t, strings.ToLower(strings.TrimSpace(input)))
	if err != nil {
		normalized = strings.ToLower(strings.TrimSpace(input))
	}
	slug := slugNonAlnum.ReplaceAllString(normalized, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "item"
	}
	return slug
}

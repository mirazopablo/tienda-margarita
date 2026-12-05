package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"tiendas-multiples/api/internal/domain"
)

var slugNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

type AdminCreateProductInput struct {
	CategoryID  *string         `json:"category_id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	SKU         string          `json:"sku"`
	PriceCents  int64           `json:"price_cents"`
	Stock       int             `json:"stock"`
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
	SKU        string          `json:"sku"`
	PriceCents int64           `json:"price_cents"`
	Stock      int             `json:"stock"`
	Attributes json.RawMessage `json:"attributes"`
	IsActive   bool            `json:"is_active"`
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

func (r *CatalogAdminRepository) DeleteCategory(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM categories WHERE id = $1`, id)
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
		SELECT id, product_id, sku, price_cents, stock, attributes, is_active, created_at, updated_at
		FROM product_variants
		WHERE product_id = ANY($1)
		ORDER BY price_cents ASC, sku ASC
	`, productIDs)
	if err != nil {
		return nil, err
	}
	for vRows.Next() {
		var v domain.ProductVariant
		if err := vRows.Scan(&v.ID, &v.ProductID, &v.SKU, &v.PriceCents, &v.Stock, &v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt); err != nil {
			vRows.Close()
			return nil, err
		}
		if idx, ok := indexByID[v.ProductID]; ok {
			products[idx].Variants = append(products[idx].Variants, v)
		}
	}
	vRows.Close()

	iRows, err := r.pool.Query(ctx, `
		SELECT id, product_id, variant_id, url, alt_text, sort_order
		FROM product_images
		WHERE product_id = ANY($1)
		ORDER BY sort_order ASC
	`, productIDs)
	if err != nil {
		return nil, err
	}
	for iRows.Next() {
		var img domain.ProductImage
		if err := iRows.Scan(&img.ID, &img.ProductID, &img.VariantID, &img.URL, &img.AltText, &img.SortOrder); err != nil {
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

	var v domain.ProductVariant
	err = tx.QueryRow(ctx, `
		INSERT INTO product_variants (product_id, sku, price_cents, stock, attributes, is_active)
		VALUES ($1, $2, $3, $4, $5, TRUE)
		RETURNING id, product_id, sku, price_cents, stock, attributes, is_active, created_at, updated_at
	`, p.ID, sku, input.PriceCents, input.Stock, attrs).Scan(
		&v.ID, &v.ProductID, &v.SKU, &v.PriceCents, &v.Stock, &v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return domain.Product{}, err
	}
	p.Variants = []domain.ProductVariant{v}

	if imgURL := strings.TrimSpace(input.ImageURL); imgURL != "" {
		var img domain.ProductImage
		err = tx.QueryRow(ctx, `
			INSERT INTO product_images (product_id, url, alt_text, sort_order)
			VALUES ($1, $2, $3, 0)
			RETURNING id, product_id, variant_id, url, alt_text, sort_order
		`, p.ID, imgURL, cleanName).Scan(
			&img.ID, &img.ProductID, &img.VariantID, &img.URL, &img.AltText, &img.SortOrder,
		)
		if err != nil {
			return domain.Product{}, err
		}
		p.Images = []domain.ProductImage{img}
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
		WHERE id = $5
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
	tag, err := r.pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, productID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *CatalogAdminRepository) AddVariant(ctx context.Context, productID string, input AdminVariantInput) (domain.ProductVariant, error) {
	sku := strings.TrimSpace(input.SKU)
	if sku == "" {
		sku = fmt.Sprintf("SKU-%d", time.Now().UnixNano()%100000)
	}
	attrs := input.Attributes
	if len(attrs) == 0 {
		attrs = json.RawMessage(`{"presentacion":"Variante"}`)
	}

	var v domain.ProductVariant
	err := r.pool.QueryRow(ctx, `
		INSERT INTO product_variants (product_id, sku, price_cents, stock, attributes, is_active)
		VALUES ($1, $2, $3, $4, $5, TRUE)
		RETURNING id, product_id, sku, price_cents, stock, attributes, is_active, created_at, updated_at
	`, productID, sku, input.PriceCents, input.Stock, attrs).Scan(
		&v.ID, &v.ProductID, &v.SKU, &v.PriceCents, &v.Stock, &v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
	)
	return v, err
}

func (r *CatalogAdminRepository) UpdateVariant(ctx context.Context, variantID string, priceCents int64, stock int, isActive bool) (domain.ProductVariant, error) {
	var v domain.ProductVariant
	err := r.pool.QueryRow(ctx, `
		UPDATE product_variants
		SET price_cents = $1,
		    stock = $2,
		    is_active = $3,
		    updated_at = NOW()
		WHERE id = $4
		RETURNING id, product_id, sku, price_cents, stock, attributes, is_active, created_at, updated_at
	`, priceCents, stock, isActive, variantID).Scan(
		&v.ID, &v.ProductID, &v.SKU, &v.PriceCents, &v.Stock, &v.Attributes, &v.IsActive, &v.CreatedAt, &v.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ProductVariant{}, ErrNotFound
	}
	return v, err
}

func (r *CatalogAdminRepository) AddProductImage(ctx context.Context, productID, url, altText string) (domain.ProductImage, error) {
	var img domain.ProductImage
	err := r.pool.QueryRow(ctx, `
		INSERT INTO product_images (product_id, url, alt_text, sort_order)
		VALUES ($1, $2, $3, 0)
		RETURNING id, product_id, variant_id, url, alt_text, sort_order
	`, productID, url, strings.TrimSpace(altText)).Scan(
		&img.ID, &img.ProductID, &img.VariantID, &img.URL, &img.AltText, &img.SortOrder,
	)
	return img, err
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


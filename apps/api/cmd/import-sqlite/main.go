package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
	_ "modernc.org/sqlite"

	"tiendas-multiples/api/internal/storage"
)

var nonAlnumRegex = regexp.MustCompile(`[^a-z0-9]+`)

type legacyProduct struct {
	ID       int64
	Name     string
	Publico  int64
	ImageURI sql.NullString
}

func main() {
	sqlitePath := flag.String("sqlite", "../../productos.db", "Path to source SQLite database")
	categoryName := flag.String("category", "Bazar y Hogar", "Default category name for imported products")
	defaultStock := flag.Int("stock", 10, "Default stock assigned to each imported variant")
	priceMultiplier := flag.Int64("price-multiplier", 1, "Multiplier to convert source price to cents (use 1 if already in cents, 100 if in whole units)")
	flag.Parse()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "./uploads"
	}

	ctx := context.Background()

	pgPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pgPool.Close()

	sqliteDB, err := sql.Open("sqlite", *sqlitePath)
	if err != nil {
		log.Fatalf("open sqlite: %v", err)
	}
	defer sqliteDB.Close()

	store, err := storage.NewLocalStorage(uploadDir)
	if err != nil {
		log.Fatalf("init local storage: %v", err)
	}

	categoryID, err := ensureCategory(ctx, pgPool, *categoryName)
	if err != nil {
		log.Fatalf("ensure category: %v", err)
	}

	rows, err := sqliteDB.Query(`SELECT id, nombre, publico, image_uri FROM productos ORDER BY id ASC`)
	if err != nil {
		log.Fatalf("query sqlite productos: %v", err)
	}
	defer rows.Close()

	imported := 0
	skipped := 0
	imagesSaved := 0

	for rows.Next() {
		var p legacyProduct
		if err := rows.Scan(&p.ID, &p.Name, &p.Publico, &p.ImageURI); err != nil {
			log.Fatalf("scan sqlite row: %v", err)
		}

		name := strings.TrimSpace(p.Name)
		if name == "" || p.Publico < 0 {
			skipped++
			continue
		}

		slug := fmt.Sprintf("%s-%d", slugify(name), p.ID)
		sku := fmt.Sprintf("IMP-%d", p.ID)
		priceCents := p.Publico * (*priceMultiplier)

		var productID string
		err := pgPool.QueryRow(ctx, `
			INSERT INTO products (category_id, name, slug, description, is_active)
			VALUES ($1, $2, $3, $4, TRUE)
			ON CONFLICT (slug) DO NOTHING
			RETURNING id
		`, categoryID, name, slug, "").Scan(&productID)
		if err != nil {
			// Already imported on a previous run.
			skipped++
			continue
		}

		_, err = pgPool.Exec(ctx, `
			INSERT INTO product_variants (product_id, sku, price_cents, stock, attributes, is_active)
			VALUES ($1, $2, $3, $4, '{"presentacion":"Estándar"}'::jsonb, TRUE)
			ON CONFLICT (sku) DO NOTHING
		`, productID, sku, priceCents, *defaultStock)
		if err != nil {
			log.Fatalf("insert variant for product %d: %v", p.ID, err)
		}

		if p.ImageURI.Valid && strings.HasPrefix(p.ImageURI.String, "data:image/") {
			if imageURL, err := decodeAndSaveBase64(ctx, store, p.ImageURI.String); err == nil {
				_, imgErr := pgPool.Exec(ctx, `
					INSERT INTO product_images (product_id, url, alt_text, sort_order)
					VALUES ($1, $2, $3, 0)
				`, productID, imageURL, name)
				if imgErr == nil {
					imagesSaved++
				}
			}
		}

		imported++
	}

	if err := rows.Err(); err != nil {
		log.Fatalf("iterate sqlite rows: %v", err)
	}

	log.Printf("Import finished: %d imported, %d skipped, %d images saved", imported, skipped, imagesSaved)
}

func ensureCategory(ctx context.Context, pool *pgxpool.Pool, name string) (string, error) {
	slug := slugify(name)
	var id string
	err := pool.QueryRow(ctx, `
		INSERT INTO categories (name, slug, sort_order, is_active)
		VALUES ($1, $2, 1, TRUE)
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, name, slug).Scan(&id)
	return id, err
}

func decodeAndSaveBase64(ctx context.Context, store storage.StorageProvider, dataURI string) (string, error) {
	parts := strings.SplitN(dataURI, ",", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid data URI")
	}

	header := strings.ToLower(parts[0])
	contentType := ""
	switch {
	case strings.Contains(header, "image/jpeg"), strings.Contains(header, "image/jpg"):
		contentType = "image/jpeg"
	case strings.Contains(header, "image/png"):
		contentType = "image/png"
	case strings.Contains(header, "image/webp"):
		contentType = "image/webp"
	default:
		return "", fmt.Errorf("unsupported data URI type: %s", header)
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(parts[1]))
	if err != nil {
		return "", fmt.Errorf("decode base64: %w", err)
	}

	return store.Save(ctx, "import", contentType, bytes.NewReader(raw))
}

func slugify(input string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	normalized, _, err := transform.String(t, strings.ToLower(strings.TrimSpace(input)))
	if err != nil {
		normalized = strings.ToLower(strings.TrimSpace(input))
	}
	slug := nonAlnumRegex.ReplaceAllString(normalized, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "producto"
	}
	return slug
}


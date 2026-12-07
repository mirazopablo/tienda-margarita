package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

type bootstrapSeedPayload struct {
	StoreName           string          `json:"store_name"`
	LogoURL             string          `json:"logo_url"`
	StorefrontURL       string          `json:"storefront_url"`
	Branding            json.RawMessage `json:"branding"`
	Modules             json.RawMessage `json:"modules"`
	CatalogSchema       json.RawMessage `json:"catalog_schema"`
	NotificationChannel string          `json:"notification_channel"`
	Timezone            string          `json:"timezone"`
}

func main() {
	bootstrapFile := flag.String("bootstrap-file", "", "Optional JSON file path to seed store_settings bootstrap config")
	flag.Parse()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	if *bootstrapFile != "" {
		seedBootstrap(ctx, pool, *bootstrapFile)
		return
	}

	reader := bufio.NewReader(os.Stdin)

	fmt.Print("Admin name: ")
	name, _ := reader.ReadString('\n')
	name = strings.TrimSpace(name)

	fmt.Print("Admin email: ")
	email, _ := reader.ReadString('\n')
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		log.Fatal("email cannot be empty")
	}

	fmt.Print("Admin password: ")
	rawPass, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		log.Fatalf("read password: %v", err)
	}
	password := strings.TrimSpace(string(rawPass))
	if len(password) < 8 {
		log.Fatal("password must be at least 8 characters")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO users (email, name, password_hash, role, is_active)
		VALUES ($1, $2, $3, 'admin', TRUE)
		ON CONFLICT (email) DO UPDATE SET
			name = EXCLUDED.name,
			password_hash = EXCLUDED.password_hash,
			role = 'admin',
			is_active = TRUE,
			deleted_at = NULL
	`, email, name, string(hash))
	if err != nil {
		log.Fatalf("seed admin: %v", err)
	}

	log.Printf("Admin user %s ready.", email)
}

func seedBootstrap(ctx context.Context, pool *pgxpool.Pool, filePath string) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		log.Fatalf("read bootstrap file: %v", err)
	}

	var payload bootstrapSeedPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		log.Fatalf("parse bootstrap file: %v", err)
	}

	if payload.NotificationChannel == "" {
		payload.NotificationChannel = "telegram"
	}
	if payload.Timezone == "" {
		payload.Timezone = "America/Argentina/Buenos_Aires"
	}
	if len(payload.Branding) == 0 {
		payload.Branding = json.RawMessage(`{}`)
	}
	if len(payload.Modules) == 0 {
		payload.Modules = json.RawMessage(`{}`)
	}
	if len(payload.CatalogSchema) == 0 {
		payload.CatalogSchema = json.RawMessage(`{"business_type":"general","attributes":[]}`)
	}

	_, err = pool.Exec(ctx, `
		UPDATE store_settings
		SET store_name = CASE WHEN $1 <> '' THEN $1 ELSE store_name END,
		    logo_url = $2,
		    storefront_url = $3,
		    branding = $4,
		    modules = $5,
		    catalog_schema = $6,
		    notification_channel = $7,
		    timezone = $8,
		    updated_at = NOW()
		WHERE id = 1
	`,
		strings.TrimSpace(payload.StoreName),
		strings.TrimSpace(payload.LogoURL),
		strings.TrimSpace(payload.StorefrontURL),
		payload.Branding,
		payload.Modules,
		payload.CatalogSchema,
		payload.NotificationChannel,
		payload.Timezone,
	)
	if err != nil {
		log.Fatalf("update bootstrap settings: %v", err)
	}

	log.Println("Store bootstrap settings updated.")
}

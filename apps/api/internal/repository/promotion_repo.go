package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiendas-multiples/api/internal/domain"
)

type UpsertPromotionInput struct {
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	PromoType       string     `json:"promo_type"`
	ScopeType       string     `json:"scope_type"`
	TargetID        *string    `json:"target_id"`
	TargetIDs       []string   `json:"target_ids"`
	ChannelScope    string     `json:"channel_scope"`
	Code            *string    `json:"code"`
	DiscountPercent *float64   `json:"discount_percent"`
	DiscountCents   *int64     `json:"discount_cents"`
	BuyQty          *int       `json:"buy_qty"`
	PayQty          *int       `json:"pay_qty"`
	MinOrderCents   int64      `json:"min_order_cents"`
	MaxUses         *int       `json:"max_uses"`
	OnePerCustomer  bool       `json:"one_per_customer"`
	StartsAt        *time.Time `json:"starts_at"`
	EndsAt          *time.Time `json:"ends_at"`
	IsActive        bool       `json:"is_active"`
}

type PreviewPromotionInput struct {
	Items      []CreateOrderItemInput `json:"items"`
	CouponCode string                 `json:"coupon_code"`
	Channel    string                 `json:"channel"`
}

// PromotionRepository handles CRUD and server-side evaluation of store promotions and coupons.
type PromotionRepository struct {
	pool *pgxpool.Pool
}

func NewPromotionRepository(pool *pgxpool.Pool) *PromotionRepository {
	return &PromotionRepository{pool: pool}
}

func (r *PromotionRepository) ListAdminPromotions(ctx context.Context) ([]domain.Promotion, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, description, promo_type, scope_type, target_id, target_ids, channel_scope, code,
		       discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		       max_uses, uses_count, one_per_customer, starts_at, ends_at, is_active, created_at, updated_at
		FROM promotions
		WHERE deleted_at IS NULL
		ORDER BY is_active DESC, created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list, err := scanPromotions(rows)
	if err != nil {
		return nil, err
	}
	if err := populatePromotionTargetNames(ctx, r.pool, list); err != nil {
		return nil, err
	}
	return list, nil
}

// ListActivePublicWebPromotions returns currently active automatic promotions visible on the storefront.
func (r *PromotionRepository) ListActivePublicWebPromotions(ctx context.Context) ([]domain.Promotion, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, description, promo_type, scope_type, target_id, target_ids, channel_scope, code,
		       discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		       max_uses, uses_count, one_per_customer, starts_at, ends_at, is_active, created_at, updated_at
		FROM promotions
		WHERE deleted_at IS NULL
		  AND is_active = TRUE
		  AND (code IS NULL OR code = '')
		  AND channel_scope IN ('all', 'web_only')
		  AND (starts_at IS NULL OR starts_at <= NOW())
		  AND (ends_at IS NULL OR ends_at >= NOW())
		  AND (max_uses IS NULL OR uses_count < max_uses)
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list, err := scanPromotions(rows)
	if err != nil {
		return nil, err
	}
	if err := populatePromotionTargetNames(ctx, r.pool, list); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *PromotionRepository) CreatePromotion(ctx context.Context, input UpsertPromotionInput) (domain.Promotion, error) {
	code := normalizePromoCode(input.Code)
	targetID, targetIDs := normalizePromotionTargets(input.ScopeType, input.TargetID, input.TargetIDs)

	var p domain.Promotion
	err := r.pool.QueryRow(ctx, `
		INSERT INTO promotions (
			name, description, promo_type, scope_type, target_id, target_ids, channel_scope, code,
			discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
			max_uses, one_per_customer, starts_at, ends_at, is_active
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		RETURNING id, name, description, promo_type, scope_type, target_id, target_ids, channel_scope, code,
		          discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		          max_uses, uses_count, one_per_customer, starts_at, ends_at, is_active, created_at, updated_at
	`,
		strings.TrimSpace(input.Name),
		strings.TrimSpace(input.Description),
		input.PromoType,
		input.ScopeType,
		targetID,
		targetIDs,
		input.ChannelScope,
		code,
		input.DiscountPercent,
		input.DiscountCents,
		input.BuyQty,
		input.PayQty,
		input.MinOrderCents,
		input.MaxUses,
		input.OnePerCustomer,
		input.StartsAt,
		input.EndsAt,
		input.IsActive,
	).Scan(
		&p.ID, &p.Name, &p.Description, &p.PromoType, &p.ScopeType, &p.TargetID, &p.TargetIDs, &p.ChannelScope, &p.Code,
		&p.DiscountPercent, &p.DiscountCents, &p.BuyQty, &p.PayQty, &p.MinOrderCents,
		&p.MaxUses, &p.UsesCount, &p.OnePerCustomer, &p.StartsAt, &p.EndsAt, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return domain.Promotion{}, mapPromotionConstraintError(err)
	}
	normalizePromotionSlices(&p)
	promos := []domain.Promotion{p}
	if err := populatePromotionTargetNames(ctx, r.pool, promos); err != nil {
		return domain.Promotion{}, err
	}
	return promos[0], nil
}

func (r *PromotionRepository) UpdatePromotion(
	ctx context.Context,
	id string,
	input UpsertPromotionInput,
) (domain.Promotion, error) {
	code := normalizePromoCode(input.Code)
	targetID, targetIDs := normalizePromotionTargets(input.ScopeType, input.TargetID, input.TargetIDs)

	var p domain.Promotion
	err := r.pool.QueryRow(ctx, `
		UPDATE promotions
		SET name = $1,
		    description = $2,
		    promo_type = $3,
		    scope_type = $4,
		    target_id = $5,
		    target_ids = $6,
		    channel_scope = $7,
		    code = $8,
		    discount_percent = $9,
		    discount_cents = $10,
		    buy_qty = $11,
		    pay_qty = $12,
		    min_order_cents = $13,
		    max_uses = $14,
		    one_per_customer = $15,
		    starts_at = $16,
		    ends_at = $17,
		    is_active = $18,
		    updated_at = NOW()
		WHERE id = $19 AND deleted_at IS NULL
		RETURNING id, name, description, promo_type, scope_type, target_id, target_ids, channel_scope, code,
		          discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		          max_uses, uses_count, one_per_customer, starts_at, ends_at, is_active, created_at, updated_at
	`,
		strings.TrimSpace(input.Name),
		strings.TrimSpace(input.Description),
		input.PromoType,
		input.ScopeType,
		targetID,
		targetIDs,
		input.ChannelScope,
		code,
		input.DiscountPercent,
		input.DiscountCents,
		input.BuyQty,
		input.PayQty,
		input.MinOrderCents,
		input.MaxUses,
		input.OnePerCustomer,
		input.StartsAt,
		input.EndsAt,
		input.IsActive,
		id,
	).Scan(
		&p.ID, &p.Name, &p.Description, &p.PromoType, &p.ScopeType, &p.TargetID, &p.TargetIDs, &p.ChannelScope, &p.Code,
		&p.DiscountPercent, &p.DiscountCents, &p.BuyQty, &p.PayQty, &p.MinOrderCents,
		&p.MaxUses, &p.UsesCount, &p.OnePerCustomer, &p.StartsAt, &p.EndsAt, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Promotion{}, ErrNotFound
	}
	if err != nil {
		return domain.Promotion{}, mapPromotionConstraintError(err)
	}
	normalizePromotionSlices(&p)
	promos := []domain.Promotion{p}
	if err := populatePromotionTargetNames(ctx, r.pool, promos); err != nil {
		return domain.Promotion{}, err
	}
	return promos[0], nil
}

func (r *PromotionRepository) DeletePromotion(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE promotions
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

// PreviewCart resolves variant prices from PostgreSQL and evaluates active promotions + optional coupon.
func (r *PromotionRepository) PreviewCart(
	ctx context.Context,
	input PreviewPromotionInput,
) (domain.PromotionPreviewResult, error) {
	if len(input.Items) == 0 {
		return domain.PromotionPreviewResult{}, nil
	}

	channel := strings.TrimSpace(input.Channel)
	if channel == "" {
		channel = domain.OrderChannelWeb
	}

	lines := make([]PromoCartLine, 0, len(input.Items))
	for _, item := range input.Items {
		if item.Quantity <= 0 {
			return domain.PromotionPreviewResult{}, ErrInvalidVariant
		}
		var variantID, productID string
		var categoryID *string
		var priceCents int64
		var vActive, pActive bool
		err := r.pool.QueryRow(ctx, `
			SELECT pv.id, p.id, p.category_id, pv.price_cents, pv.is_active, p.is_active
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id
			WHERE pv.id = $1 AND pv.deleted_at IS NULL AND p.deleted_at IS NULL
		`, item.VariantID).Scan(&variantID, &productID, &categoryID, &priceCents, &vActive, &pActive)
		if errors.Is(err, pgx.ErrNoRows) || !vActive || !pActive {
			return domain.PromotionPreviewResult{}, ErrInvalidVariant
		}
		if err != nil {
			return domain.PromotionPreviewResult{}, err
		}
		lines = append(lines, PromoCartLine{
			VariantID:      variantID,
			ProductID:      productID,
			CategoryID:     categoryID,
			UnitPriceCents: priceCents,
			Quantity:       item.Quantity,
		})
	}

	promos, err := loadActivePromotions(ctx, r.pool)
	if err != nil {
		return domain.PromotionPreviewResult{}, err
	}

	res, err := EvaluatePromotions(lines, channel, input.CouponCode, promos, time.Now())
	if err != nil {
		return domain.PromotionPreviewResult{}, err
	}
	if res.AppliedPromotion != nil {
		applied := []domain.Promotion{*res.AppliedPromotion}
		if err := populatePromotionTargetNames(ctx, r.pool, applied); err != nil {
			return domain.PromotionPreviewResult{}, err
		}
		res.AppliedPromotion = &applied[0]
		eligible, err := loadEligibleProductsForPromotion(ctx, r.pool, applied[0])
		if err != nil {
			return domain.PromotionPreviewResult{}, err
		}
		res.EligibleProducts = eligible
	}
	return res, nil
}

// LookupPublicCoupon validates a public web coupon code and returns its details and eligible products.
func (r *PromotionRepository) LookupPublicCoupon(
	ctx context.Context,
	rawCode string,
) (domain.PublicCouponLookupResult, error) {
	cleanCode := strings.ToUpper(strings.TrimSpace(rawCode))
	if cleanCode == "" {
		return domain.PublicCouponLookupResult{}, ErrInvalidCoupon
	}

	promos, err := loadActivePromotions(ctx, r.pool)
	if err != nil {
		return domain.PublicCouponLookupResult{}, err
	}

	now := time.Now()
	var matched *domain.Promotion
	for i := range promos {
		p := promos[i]
		if !isPromotionCurrentlyValid(p, domain.OrderChannelWeb, now) {
			continue
		}
		if p.Code != nil && strings.ToUpper(strings.TrimSpace(*p.Code)) == cleanCode {
			cp := p
			matched = &cp
			break
		}
	}
	if matched == nil {
		return domain.PublicCouponLookupResult{}, ErrInvalidCoupon
	}

	applied := []domain.Promotion{*matched}
	if err := populatePromotionTargetNames(ctx, r.pool, applied); err != nil {
		return domain.PublicCouponLookupResult{}, err
	}
	eligible, err := loadEligibleProductsForPromotion(ctx, r.pool, applied[0])
	if err != nil {
		return domain.PublicCouponLookupResult{}, err
	}

	return domain.PublicCouponLookupResult{
		Promotion:        applied[0],
		CouponCode:       cleanCode,
		EligibleProducts: eligible,
	}, nil
}

type promotionQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadActivePromotions(ctx context.Context, q promotionQuerier) ([]domain.Promotion, error) {
	rows, err := q.Query(ctx, `
		SELECT id, name, description, promo_type, scope_type, target_id, target_ids, channel_scope, code,
		       discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		       max_uses, uses_count, one_per_customer, starts_at, ends_at, is_active, created_at, updated_at
		FROM promotions
		WHERE deleted_at IS NULL
		  AND is_active = TRUE
		  AND (starts_at IS NULL OR starts_at <= NOW())
		  AND (ends_at IS NULL OR ends_at >= NOW())
		  AND (max_uses IS NULL OR uses_count < max_uses)
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPromotions(rows)
}

func scanPromotions(rows pgx.Rows) ([]domain.Promotion, error) {
	list := make([]domain.Promotion, 0)
	for rows.Next() {
		var p domain.Promotion
		if err := rows.Scan(
			&p.ID, &p.Name, &p.Description, &p.PromoType, &p.ScopeType, &p.TargetID, &p.TargetIDs, &p.ChannelScope, &p.Code,
			&p.DiscountPercent, &p.DiscountCents, &p.BuyQty, &p.PayQty, &p.MinOrderCents,
			&p.MaxUses, &p.UsesCount, &p.OnePerCustomer, &p.StartsAt, &p.EndsAt, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		normalizePromotionSlices(&p)
		list = append(list, p)
	}
	return list, rows.Err()
}

func normalizePromotionSlices(p *domain.Promotion) {
	if p.TargetIDs == nil {
		p.TargetIDs = []string{}
	}
	if p.TargetNames == nil {
		p.TargetNames = []string{}
	}
}

func normalizePromotionTargets(scopeType string, targetID *string, targetIDs []string) (*string, []string) {
	if scopeType == domain.PromoScopeStore {
		return nil, []string{}
	}
	if scopeType == domain.PromoScopeProduct {
		seen := make(map[string]struct{}, len(targetIDs))
		clean := make([]string, 0, len(targetIDs))
		for _, raw := range targetIDs {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; ok {
				continue
			}
			seen[trimmed] = struct{}{}
			clean = append(clean, trimmed)
		}
		if len(clean) > 0 {
			first := clean[0]
			return &first, clean
		}
		if tid := normalizeOptionalText(targetID); tid != nil {
			return tid, []string{*tid}
		}
		return nil, []string{}
	}
	return normalizeOptionalText(targetID), []string{}
}

func populatePromotionTargetNames(ctx context.Context, q promotionQuerier, promos []domain.Promotion) error {
	if len(promos) == 0 {
		return nil
	}
	productIDs := make([]string, 0)
	categoryIDs := make([]string, 0)
	variantIDs := make([]string, 0)

	for i := range promos {
		normalizePromotionSlices(&promos[i])
		p := promos[i]
		switch p.ScopeType {
		case domain.PromoScopeProduct:
			if len(p.TargetIDs) > 0 {
				productIDs = append(productIDs, p.TargetIDs...)
			} else if p.TargetID != nil && *p.TargetID != "" {
				productIDs = append(productIDs, *p.TargetID)
			}
		case domain.PromoScopeCategory:
			if p.TargetID != nil && *p.TargetID != "" {
				categoryIDs = append(categoryIDs, *p.TargetID)
			}
		case domain.PromoScopeVariant:
			if p.TargetID != nil && *p.TargetID != "" {
				variantIDs = append(variantIDs, *p.TargetID)
			}
		}
	}

	productNames := make(map[string]string)
	if len(productIDs) > 0 {
		rows, err := q.Query(ctx, `
			SELECT id::text, name FROM products WHERE id = ANY($1::uuid[]) AND deleted_at IS NULL
		`, productIDs)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			productNames[id] = name
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}

	categoryNames := make(map[string]string)
	if len(categoryIDs) > 0 {
		rows, err := q.Query(ctx, `
			SELECT id::text, name FROM categories WHERE id = ANY($1::uuid[])
		`, categoryIDs)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			categoryNames[id] = name
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}

	variantNames := make(map[string]string)
	if len(variantIDs) > 0 {
		rows, err := q.Query(ctx, `
			SELECT pv.id::text, p.name || CASE WHEN COALESCE(pv.sku, '') <> '' THEN ' (' || pv.sku || ')' ELSE '' END
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id
			WHERE pv.id = ANY($1::uuid[]) AND pv.deleted_at IS NULL AND p.deleted_at IS NULL
		`, variantIDs)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			variantNames[id] = name
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}

	for i := range promos {
		p := &promos[i]
		names := make([]string, 0)
		switch p.ScopeType {
		case domain.PromoScopeProduct:
			ids := p.TargetIDs
			if len(ids) == 0 && p.TargetID != nil && *p.TargetID != "" {
				ids = []string{*p.TargetID}
			}
			for _, id := range ids {
				if name, ok := productNames[id]; ok {
					names = append(names, name)
				}
			}
		case domain.PromoScopeCategory:
			if p.TargetID != nil {
				if name, ok := categoryNames[*p.TargetID]; ok {
					names = append(names, name)
				}
			}
		case domain.PromoScopeVariant:
			if p.TargetID != nil {
				if name, ok := variantNames[*p.TargetID]; ok {
					names = append(names, name)
				}
			}
		}
		p.TargetNames = names
	}
	return nil
}

func loadEligibleProductsForPromotion(
	ctx context.Context,
	q promotionQuerier,
	p domain.Promotion,
) ([]domain.PromotionTargetProduct, error) {
	var rows pgx.Rows
	var err error

	switch p.ScopeType {
	case domain.PromoScopeStore:
		rows, err = q.Query(ctx, `
			SELECT id::text, name, slug
			FROM products
			WHERE is_active = TRUE AND deleted_at IS NULL
			ORDER BY name ASC
			LIMIT 50
		`)
	case domain.PromoScopeCategory:
		if p.TargetID == nil || *p.TargetID == "" {
			return []domain.PromotionTargetProduct{}, nil
		}
		rows, err = q.Query(ctx, `
			SELECT id::text, name, slug
			FROM products
			WHERE category_id = $1 AND is_active = TRUE AND deleted_at IS NULL
			ORDER BY name ASC
		`, *p.TargetID)
	case domain.PromoScopeProduct:
		ids := p.TargetIDs
		if len(ids) == 0 && p.TargetID != nil && *p.TargetID != "" {
			ids = []string{*p.TargetID}
		}
		if len(ids) == 0 {
			return []domain.PromotionTargetProduct{}, nil
		}
		rows, err = q.Query(ctx, `
			SELECT id::text, name, slug
			FROM products
			WHERE id = ANY($1::uuid[]) AND is_active = TRUE AND deleted_at IS NULL
			ORDER BY name ASC
		`, ids)
	case domain.PromoScopeVariant:
		if p.TargetID == nil || *p.TargetID == "" {
			return []domain.PromotionTargetProduct{}, nil
		}
		rows, err = q.Query(ctx, `
			SELECT DISTINCT p.id::text, p.name, p.slug
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id
			WHERE pv.id = $1 AND pv.is_active = TRUE AND pv.deleted_at IS NULL
			  AND p.is_active = TRUE AND p.deleted_at IS NULL
			ORDER BY p.name ASC
		`, *p.TargetID)
	default:
		return []domain.PromotionTargetProduct{}, nil
	}

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]domain.PromotionTargetProduct, 0)
	for rows.Next() {
		var prod domain.PromotionTargetProduct
		if err := rows.Scan(&prod.ID, &prod.Name, &prod.Slug); err != nil {
			return nil, err
		}
		products = append(products, prod)
	}
	return products, rows.Err()
}

func normalizePromoCode(raw *string) *string {
	if raw == nil {
		return nil
	}
	clean := strings.ToUpper(strings.TrimSpace(*raw))
	if clean == "" {
		return nil
	}
	return &clean
}

func mapPromotionConstraintError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && strings.Contains(pgErr.ConstraintName, "promotions_code") {
		return ErrDuplicatePromoCode
	}
	return err
}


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
	ChannelScope    string     `json:"channel_scope"`
	Code            *string    `json:"code"`
	DiscountPercent *float64   `json:"discount_percent"`
	DiscountCents   *int64     `json:"discount_cents"`
	BuyQty          *int       `json:"buy_qty"`
	PayQty          *int       `json:"pay_qty"`
	MinOrderCents   int64      `json:"min_order_cents"`
	MaxUses         *int       `json:"max_uses"`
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
		SELECT id, name, description, promo_type, scope_type, target_id, channel_scope, code,
		       discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		       max_uses, uses_count, starts_at, ends_at, is_active, created_at, updated_at
		FROM promotions
		WHERE deleted_at IS NULL
		ORDER BY is_active DESC, created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanPromotions(rows)
}

// ListActivePublicWebPromotions returns currently active automatic promotions visible on the storefront.
func (r *PromotionRepository) ListActivePublicWebPromotions(ctx context.Context) ([]domain.Promotion, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, description, promo_type, scope_type, target_id, channel_scope, code,
		       discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		       max_uses, uses_count, starts_at, ends_at, is_active, created_at, updated_at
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

	return scanPromotions(rows)
}

func (r *PromotionRepository) CreatePromotion(ctx context.Context, input UpsertPromotionInput) (domain.Promotion, error) {
	code := normalizePromoCode(input.Code)
	targetID := normalizeOptionalText(input.TargetID)
	if input.ScopeType == domain.PromoScopeStore {
		targetID = nil
	}

	var p domain.Promotion
	err := r.pool.QueryRow(ctx, `
		INSERT INTO promotions (
			name, description, promo_type, scope_type, target_id, channel_scope, code,
			discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
			max_uses, starts_at, ends_at, is_active
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING id, name, description, promo_type, scope_type, target_id, channel_scope, code,
		          discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		          max_uses, uses_count, starts_at, ends_at, is_active, created_at, updated_at
	`,
		strings.TrimSpace(input.Name),
		strings.TrimSpace(input.Description),
		input.PromoType,
		input.ScopeType,
		targetID,
		input.ChannelScope,
		code,
		input.DiscountPercent,
		input.DiscountCents,
		input.BuyQty,
		input.PayQty,
		input.MinOrderCents,
		input.MaxUses,
		input.StartsAt,
		input.EndsAt,
		input.IsActive,
	).Scan(
		&p.ID, &p.Name, &p.Description, &p.PromoType, &p.ScopeType, &p.TargetID, &p.ChannelScope, &p.Code,
		&p.DiscountPercent, &p.DiscountCents, &p.BuyQty, &p.PayQty, &p.MinOrderCents,
		&p.MaxUses, &p.UsesCount, &p.StartsAt, &p.EndsAt, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return domain.Promotion{}, mapPromotionConstraintError(err)
	}
	return p, nil
}

func (r *PromotionRepository) UpdatePromotion(
	ctx context.Context,
	id string,
	input UpsertPromotionInput,
) (domain.Promotion, error) {
	code := normalizePromoCode(input.Code)
	targetID := normalizeOptionalText(input.TargetID)
	if input.ScopeType == domain.PromoScopeStore {
		targetID = nil
	}

	var p domain.Promotion
	err := r.pool.QueryRow(ctx, `
		UPDATE promotions
		SET name = $1,
		    description = $2,
		    promo_type = $3,
		    scope_type = $4,
		    target_id = $5,
		    channel_scope = $6,
		    code = $7,
		    discount_percent = $8,
		    discount_cents = $9,
		    buy_qty = $10,
		    pay_qty = $11,
		    min_order_cents = $12,
		    max_uses = $13,
		    starts_at = $14,
		    ends_at = $15,
		    is_active = $16,
		    updated_at = NOW()
		WHERE id = $17 AND deleted_at IS NULL
		RETURNING id, name, description, promo_type, scope_type, target_id, channel_scope, code,
		          discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		          max_uses, uses_count, starts_at, ends_at, is_active, created_at, updated_at
	`,
		strings.TrimSpace(input.Name),
		strings.TrimSpace(input.Description),
		input.PromoType,
		input.ScopeType,
		targetID,
		input.ChannelScope,
		code,
		input.DiscountPercent,
		input.DiscountCents,
		input.BuyQty,
		input.PayQty,
		input.MinOrderCents,
		input.MaxUses,
		input.StartsAt,
		input.EndsAt,
		input.IsActive,
		id,
	).Scan(
		&p.ID, &p.Name, &p.Description, &p.PromoType, &p.ScopeType, &p.TargetID, &p.ChannelScope, &p.Code,
		&p.DiscountPercent, &p.DiscountCents, &p.BuyQty, &p.PayQty, &p.MinOrderCents,
		&p.MaxUses, &p.UsesCount, &p.StartsAt, &p.EndsAt, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Promotion{}, ErrNotFound
	}
	if err != nil {
		return domain.Promotion{}, mapPromotionConstraintError(err)
	}
	return p, nil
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

	return EvaluatePromotions(lines, channel, input.CouponCode, promos, time.Now())
}

type promotionQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func loadActivePromotions(ctx context.Context, q promotionQuerier) ([]domain.Promotion, error) {
	rows, err := q.Query(ctx, `
		SELECT id, name, description, promo_type, scope_type, target_id, channel_scope, code,
		       discount_percent, discount_cents, buy_qty, pay_qty, min_order_cents,
		       max_uses, uses_count, starts_at, ends_at, is_active, created_at, updated_at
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
			&p.ID, &p.Name, &p.Description, &p.PromoType, &p.ScopeType, &p.TargetID, &p.ChannelScope, &p.Code,
			&p.DiscountPercent, &p.DiscountCents, &p.BuyQty, &p.PayQty, &p.MinOrderCents,
			&p.MaxUses, &p.UsesCount, &p.StartsAt, &p.EndsAt, &p.IsActive, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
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


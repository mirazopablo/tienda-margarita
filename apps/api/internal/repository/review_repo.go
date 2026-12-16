package repository

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiendas-multiples/api/internal/domain"
)

var (
	ErrReviewInviteNotFound      = errors.New("review invite not found")
	ErrReviewInviteExpired       = errors.New("review invite has expired")
	ErrOrderNotEligibleForReview = errors.New("order is not eligible for reviews")
	ErrReviewAlreadyExists       = errors.New("review already submitted for this order or product")
	ErrReviewProductNotInOrder   = errors.New("product does not belong to this order")
	ErrOrderVerificationFailed   = errors.New("order number or verification data does not match")
)

// ReviewRepository manages passwordless verified review invites and reviews.
type ReviewRepository struct {
	pool *pgxpool.Pool
}

// NewReviewRepository creates a ReviewRepository backed by pgxpool.
func NewReviewRepository(pool *pgxpool.Pool) *ReviewRepository {
	return &ReviewRepository{pool: pool}
}

// InviteOrderInfo contains metadata needed to build review and WhatsApp share URLs.
type InviteOrderInfo struct {
	OrderID       string
	OrderNumber   string
	CustomerName  string
	CustomerPhone string
	StoreName     string
	StorefrontURL string
	ExpiresAt     time.Time
}

// StoreReviewInput is the store-level rating/comment submitted by a customer.
type StoreReviewInput struct {
	Rating  int    `json:"rating"`
	Comment string `json:"comment"`
}

// ProductReviewInput is a single product rating/comment submitted by a customer.
type ProductReviewInput struct {
	ProductID string `json:"product_id"`
	Rating    int    `json:"rating"`
	Comment   string `json:"comment"`
}

// SubmitReviewsInput aggregates store and/or product reviews for one order invite.
type SubmitReviewsInput struct {
	AuthorDisplayName string               `json:"author_display_name"`
	StoreReview       *StoreReviewInput    `json:"store_review,omitempty"`
	ProductReviews    []ProductReviewInput `json:"product_reviews,omitempty"`
}

// SubmitReviewsResult holds the created reviews and metadata for notifications.
type SubmitReviewsResult struct {
	OrderNumber       string          `json:"order_number"`
	AuthorDisplayName string          `json:"author_display_name"`
	Reviews           []domain.Review `json:"reviews"`
}

// PublicReviewFilter configures public storefront review queries.
type PublicReviewFilter struct {
	Scope     string // "store" or "product"
	ProductID string
	Limit     int
	Offset    int
}

// AdminReviewFilter configures backoffice review moderation queries.
type AdminReviewFilter struct {
	Scope         string // "all", "store", "product"
	Rating        int    // 0 = all, 1..5
	UnrepliedOnly bool
	IncludeHidden bool
	Limit         int
	Offset        int
}

// FormatPublicDisplayName shortens a full name to "First L." for public privacy.
func FormatPublicDisplayName(fullName string) string {
	fields := strings.Fields(strings.TrimSpace(fullName))
	if len(fields) == 0 {
		return "Cliente"
	}
	if len(fields) == 1 {
		return fields[0]
	}
	lastRunes := []rune(fields[1])
	if len(lastRunes) == 0 {
		return fields[0]
	}
	return fmt.Sprintf("%s %c.", fields[0], unicode.ToUpper(lastRunes[0]))
}

// DigitsOnly strips non-ASCII digits from a string (useful for DNI and phone comparison).
func DigitsOnly(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// MatchesOrderVerification checks if the provided verification string matches
// the order's DNI (exact digits, >=6) or the phone's last 4 digits (or full phone).
func MatchesOrderVerification(input, customerDNI, customerPhone string) bool {
	cleanInput := DigitsOnly(input)
	if len(cleanInput) < 4 {
		return false
	}

	if cleanDNI := DigitsOnly(customerDNI); len(cleanDNI) >= 6 && len(cleanInput) == len(cleanDNI) {
		if subtle.ConstantTimeCompare([]byte(cleanInput), []byte(cleanDNI)) == 1 {
			return true
		}
	}

	if cleanPhone := DigitsOnly(customerPhone); len(cleanPhone) >= 4 {
		if len(cleanInput) == 4 {
			tail := cleanPhone[len(cleanPhone)-4:]
			if subtle.ConstantTimeCompare([]byte(cleanInput), []byte(tail)) == 1 {
				return true
			}
		}
		if len(cleanPhone) >= 6 && len(cleanInput) == len(cleanPhone) {
			if subtle.ConstantTimeCompare([]byte(cleanInput), []byte(cleanPhone)) == 1 {
				return true
			}
		}
	}

	return false
}

// CreateOrRotateInvite creates or rotates a magic-link review token for an eligible order.
func (r *ReviewRepository) CreateOrRotateInvite(
	ctx context.Context,
	orderID string,
	tokenHash string,
	expiresAt time.Time,
) (InviteOrderInfo, error) {
	var (
		info   InviteOrderInfo
		status domain.OrderStatus
	)

	err := r.pool.QueryRow(ctx, `
		SELECT o.id, o.order_number, o.status, o.customer_name, o.customer_phone,
		       COALESCE(s.store_name, ''), COALESCE(s.storefront_url, '')
		FROM orders o
		LEFT JOIN store_settings s ON s.id = 1
		WHERE o.id = $1
	`, orderID).Scan(
		&info.OrderID,
		&info.OrderNumber,
		&status,
		&info.CustomerName,
		&info.CustomerPhone,
		&info.StoreName,
		&info.StorefrontURL,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return InviteOrderInfo{}, ErrNotFound
	}
	if err != nil {
		return InviteOrderInfo{}, err
	}

	if !status.IsEligibleForReview() {
		return InviteOrderInfo{}, ErrOrderNotEligibleForReview
	}

	if err := r.upsertInvite(ctx, info.OrderID, tokenHash, expiresAt); err != nil {
		return InviteOrderInfo{}, err
	}
	info.ExpiresAt = expiresAt
	return info, nil
}

// VerifyOrderAndCreateInvite validates an order number plus DNI or phone last-4 digits,
// then issues or rotates a review invite token.
func (r *ReviewRepository) VerifyOrderAndCreateInvite(
	ctx context.Context,
	orderNumber string,
	verificationValue string,
	tokenHash string,
	expiresAt time.Time,
) (InviteOrderInfo, error) {
	var (
		info        InviteOrderInfo
		status      domain.OrderStatus
		customerDNI string
	)

	err := r.pool.QueryRow(ctx, `
		SELECT o.id, o.order_number, o.status, o.customer_name, o.customer_dni, o.customer_phone,
		       COALESCE(s.store_name, ''), COALESCE(s.storefront_url, '')
		FROM orders o
		LEFT JOIN store_settings s ON s.id = 1
		WHERE UPPER(o.order_number) = UPPER($1)
	`, strings.TrimSpace(orderNumber)).Scan(
		&info.OrderID,
		&info.OrderNumber,
		&status,
		&info.CustomerName,
		&customerDNI,
		&info.CustomerPhone,
		&info.StoreName,
		&info.StorefrontURL,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return InviteOrderInfo{}, ErrOrderVerificationFailed
	}
	if err != nil {
		return InviteOrderInfo{}, err
	}

	if !status.IsEligibleForReview() || !MatchesOrderVerification(verificationValue, customerDNI, info.CustomerPhone) {
		return InviteOrderInfo{}, ErrOrderVerificationFailed
	}

	if err := r.upsertInvite(ctx, info.OrderID, tokenHash, expiresAt); err != nil {
		return InviteOrderInfo{}, err
	}
	info.ExpiresAt = expiresAt
	return info, nil
}

func (r *ReviewRepository) upsertInvite(ctx context.Context, orderID, tokenHash string, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO review_invites (order_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (order_id) DO UPDATE
		SET token_hash = EXCLUDED.token_hash,
		    expires_at = EXCLUDED.expires_at,
		    created_at = NOW()
	`, orderID, tokenHash, expiresAt)
	return err
}

// GetInviteContext loads public-safe metadata for a review magic link.
func (r *ReviewRepository) GetInviteContext(ctx context.Context, tokenHash string) (domain.ReviewInviteContext, error) {
	var (
		orderID      string
		orderNumber  string
		status       domain.OrderStatus
		customerName string
		storeName    string
		expiresAt    time.Time
	)

	err := r.pool.QueryRow(ctx, `
		SELECT ri.order_id, o.order_number, o.status, o.customer_name,
		       COALESCE(s.store_name, ''), ri.expires_at
		FROM review_invites ri
		JOIN orders o ON o.id = ri.order_id
		LEFT JOIN store_settings s ON s.id = 1
		WHERE ri.token_hash = $1
	`, tokenHash).Scan(
		&orderID,
		&orderNumber,
		&status,
		&customerName,
		&storeName,
		&expiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ReviewInviteContext{}, ErrReviewInviteNotFound
	}
	if err != nil {
		return domain.ReviewInviteContext{}, err
	}

	if time.Now().After(expiresAt) {
		return domain.ReviewInviteContext{}, ErrReviewInviteExpired
	}
	if !status.IsEligibleForReview() {
		return domain.ReviewInviteContext{}, ErrOrderNotEligibleForReview
	}

	var storeSubmitted bool
	if err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM reviews
			WHERE order_id = $1 AND product_id IS NULL
		)
	`, orderID).Scan(&storeSubmitted); err != nil {
		return domain.ReviewInviteContext{}, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (p.id)
		       p.id,
		       p.name,
		       COALESCE(img.url, ''),
		       EXISTS (
		           SELECT 1 FROM reviews r
		           WHERE r.order_id = $1 AND r.product_id = p.id
		       ) AS already_reviewed
		FROM order_items oi
		JOIN product_variants pv ON pv.id = oi.variant_id
		JOIN products p ON p.id = pv.product_id
		LEFT JOIN LATERAL (
			SELECT pi.url
			FROM product_images pi
			WHERE pi.product_id = p.id
			ORDER BY pi.is_primary DESC, pi.sort_order ASC
			LIMIT 1
		) img ON TRUE
		WHERE oi.order_id = $1
		ORDER BY p.id
	`, orderID)
	if err != nil {
		return domain.ReviewInviteContext{}, err
	}
	defer rows.Close()

	items := make([]domain.ReviewInviteItem, 0)
	for rows.Next() {
		var item domain.ReviewInviteItem
		if err := rows.Scan(&item.ProductID, &item.ProductName, &item.ImageURL, &item.AlreadyReviewed); err != nil {
			return domain.ReviewInviteContext{}, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return domain.ReviewInviteContext{}, err
	}

	return domain.ReviewInviteContext{
		OrderNumber:          orderNumber,
		StoreName:            storeName,
		SuggestedDisplayName: FormatPublicDisplayName(customerName),
		StoreReviewSubmitted: storeSubmitted,
		ExpiresAt:            expiresAt,
		Items:                items,
	}, nil
}

// SubmitInviteReviews atomically persists store and/or product reviews for a valid invite token.
func (r *ReviewRepository) SubmitInviteReviews(
	ctx context.Context,
	tokenHash string,
	input SubmitReviewsInput,
) (SubmitReviewsResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return SubmitReviewsResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		orderID      string
		orderNumber  string
		status       domain.OrderStatus
		customerID   *string
		customerName string
		expiresAt    time.Time
	)

	err = tx.QueryRow(ctx, `
		SELECT ri.order_id, o.order_number, o.status, o.customer_id, o.customer_name, ri.expires_at
		FROM review_invites ri
		JOIN orders o ON o.id = ri.order_id
		WHERE ri.token_hash = $1
		FOR UPDATE OF ri
	`, tokenHash).Scan(
		&orderID,
		&orderNumber,
		&status,
		&customerID,
		&customerName,
		&expiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return SubmitReviewsResult{}, ErrReviewInviteNotFound
	}
	if err != nil {
		return SubmitReviewsResult{}, err
	}

	if time.Now().After(expiresAt) {
		return SubmitReviewsResult{}, ErrReviewInviteExpired
	}
	if !status.IsEligibleForReview() {
		return SubmitReviewsResult{}, ErrOrderNotEligibleForReview
	}

	displayName := strings.TrimSpace(input.AuthorDisplayName)
	if displayName == "" {
		displayName = FormatPublicDisplayName(customerName)
	}

	// Build allowed product map from order_items when product reviews are submitted.
	allowedProducts := make(map[string]string)
	if len(input.ProductReviews) > 0 {
		rows, err := tx.Query(ctx, `
			SELECT DISTINCT p.id, p.name
			FROM order_items oi
			JOIN product_variants pv ON pv.id = oi.variant_id
			JOIN products p ON p.id = pv.product_id
			WHERE oi.order_id = $1
		`, orderID)
		if err != nil {
			return SubmitReviewsResult{}, err
		}
		for rows.Next() {
			var pid, pname string
			if err := rows.Scan(&pid, &pname); err != nil {
				rows.Close()
				return SubmitReviewsResult{}, err
			}
			allowedProducts[pid] = pname
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return SubmitReviewsResult{}, err
		}
	}

	created := make([]domain.Review, 0, 1+len(input.ProductReviews))

	if input.StoreReview != nil {
		rev, err := insertReviewRow(ctx, tx, orderID, customerID, nil, input.StoreReview.Rating, strings.TrimSpace(input.StoreReview.Comment), displayName)
		if err != nil {
			return SubmitReviewsResult{}, err
		}
		rev.OrderNumber = orderNumber
		created = append(created, rev)
	}

	seenProducts := make(map[string]struct{}, len(input.ProductReviews))
	for _, pr := range input.ProductReviews {
		pid := strings.TrimSpace(pr.ProductID)
		pname, ok := allowedProducts[pid]
		if !ok {
			return SubmitReviewsResult{}, ErrReviewProductNotInOrder
		}
		if _, dup := seenProducts[pid]; dup {
			return SubmitReviewsResult{}, ErrReviewAlreadyExists
		}
		seenProducts[pid] = struct{}{}

		pidCopy := pid
		rev, err := insertReviewRow(ctx, tx, orderID, customerID, &pidCopy, pr.Rating, strings.TrimSpace(pr.Comment), displayName)
		if err != nil {
			return SubmitReviewsResult{}, err
		}
		rev.OrderNumber = orderNumber
		rev.ProductName = pname
		created = append(created, rev)
	}

	if err := tx.Commit(ctx); err != nil {
		return SubmitReviewsResult{}, err
	}

	return SubmitReviewsResult{
		OrderNumber:       orderNumber,
		AuthorDisplayName: displayName,
		Reviews:           created,
	}, nil
}

func insertReviewRow(
	ctx context.Context,
	tx pgx.Tx,
	orderID string,
	customerID *string,
	productID *string,
	rating int,
	comment string,
	authorDisplayName string,
) (domain.Review, error) {
	var rev domain.Review
	err := tx.QueryRow(ctx, `
		INSERT INTO reviews (order_id, customer_id, product_id, rating, comment, author_display_name)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, product_id, rating, comment, author_display_name, store_reply, store_replied_at, created_at
	`, orderID, customerID, productID, rating, comment, authorDisplayName).Scan(
		&rev.ID,
		&rev.ProductID,
		&rev.Rating,
		&rev.Comment,
		&rev.AuthorDisplayName,
		&rev.StoreReply,
		&rev.StoreRepliedAt,
		&rev.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.Review{}, ErrReviewAlreadyExists
		}
		return domain.Review{}, err
	}
	rev.VerifiedPurchase = true
	return rev, nil
}

// ListPublicReviews returns visible verified reviews and aggregate summary for store or product scope.
func (r *ReviewRepository) ListPublicReviews(
	ctx context.Context,
	filter PublicReviewFilter,
) ([]domain.Review, domain.ReviewSummary, int, error) {
	summary := domain.ReviewSummary{
		Distribution: map[string]int{"1": 0, "2": 0, "3": 0, "4": 0, "5": 0},
	}

	var (
		whereClause string
		args        []any
	)
	if filter.Scope == "product" {
		whereClause = "r.product_id = $1 AND r.is_hidden = FALSE"
		args = []any{filter.ProductID}
	} else {
		whereClause = "r.product_id IS NULL AND r.is_hidden = FALSE"
	}

	// Aggregate summary (rating distribution and average)
	distRows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT r.rating, COUNT(*)
		FROM reviews r
		WHERE %s
		GROUP BY r.rating
	`, whereClause), args...)
	if err != nil {
		return nil, summary, 0, err
	}
	var sumRatings int
	for distRows.Next() {
		var rating, count int
		if err := distRows.Scan(&rating, &count); err != nil {
			distRows.Close()
			return nil, summary, 0, err
		}
		summary.Distribution[strconv.Itoa(rating)] = count
		summary.TotalCount += count
		sumRatings += rating * count
	}
	distRows.Close()
	if err := distRows.Err(); err != nil {
		return nil, summary, 0, err
	}
	if summary.TotalCount > 0 {
		avg := float64(sumRatings) / float64(summary.TotalCount)
		summary.AverageRating = math.Round(avg*100) / 100
	}

	// Paginated items
	limitPos := len(args) + 1
	offsetPos := len(args) + 2
	listArgs := append(append([]any{}, args...), filter.Limit, filter.Offset)

	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT r.id, r.product_id, COALESCE(p.name, ''), r.rating, r.comment,
		       r.author_display_name, r.store_reply, r.store_replied_at, r.created_at
		FROM reviews r
		LEFT JOIN products p ON p.id = r.product_id
		WHERE %s
		ORDER BY r.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, limitPos, offsetPos), listArgs...)
	if err != nil {
		return nil, summary, 0, err
	}
	defer rows.Close()

	items := make([]domain.Review, 0)
	for rows.Next() {
		var rev domain.Review
		if err := rows.Scan(
			&rev.ID,
			&rev.ProductID,
			&rev.ProductName,
			&rev.Rating,
			&rev.Comment,
			&rev.AuthorDisplayName,
			&rev.StoreReply,
			&rev.StoreRepliedAt,
			&rev.CreatedAt,
		); err != nil {
			return nil, summary, 0, err
		}
		rev.VerifiedPurchase = true
		items = append(items, rev)
	}
	if err := rows.Err(); err != nil {
		return nil, summary, 0, err
	}

	return items, summary, summary.TotalCount, nil
}

// ListAdminReviews returns paginated reviews with order metadata for backoffice management.
func (r *ReviewRepository) ListAdminReviews(ctx context.Context, filter AdminReviewFilter) ([]domain.Review, int, error) {
	conditions := make([]string, 0, 4)
	args := make([]any, 0, 4)

	switch filter.Scope {
	case "store":
		conditions = append(conditions, "r.product_id IS NULL")
	case "product":
		conditions = append(conditions, "r.product_id IS NOT NULL")
	}

	if filter.Rating >= 1 && filter.Rating <= 5 {
		args = append(args, filter.Rating)
		conditions = append(conditions, fmt.Sprintf("r.rating = $%d", len(args)))
	}
	if filter.UnrepliedOnly {
		conditions = append(conditions, "r.store_reply = ''")
	}
	if !filter.IncludeHidden {
		conditions = append(conditions, "r.is_hidden = FALSE")
	}

	whereSQL := ""
	if len(conditions) > 0 {
		whereSQL = "WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	if err := r.pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM reviews r %s`, whereSQL), args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limitPos := len(args) + 1
	offsetPos := len(args) + 2
	listArgs := append(append([]any{}, args...), filter.Limit, filter.Offset)

	rows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT r.id, r.order_id, o.order_number, r.product_id, COALESCE(p.name, ''),
		       r.rating, r.comment, r.author_display_name,
		       r.store_reply, r.store_replied_at, r.is_hidden, r.created_at
		FROM reviews r
		JOIN orders o ON o.id = r.order_id
		LEFT JOIN products p ON p.id = r.product_id
		%s
		ORDER BY r.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, limitPos, offsetPos), listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]domain.Review, 0)
	for rows.Next() {
		var rev domain.Review
		if err := rows.Scan(
			&rev.ID,
			&rev.OrderID,
			&rev.OrderNumber,
			&rev.ProductID,
			&rev.ProductName,
			&rev.Rating,
			&rev.Comment,
			&rev.AuthorDisplayName,
			&rev.StoreReply,
			&rev.StoreRepliedAt,
			&rev.IsHidden,
			&rev.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		rev.VerifiedPurchase = true
		items = append(items, rev)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// ReplyToReview sets or clears the official store reply on a review.
func (r *ReviewRepository) ReplyToReview(ctx context.Context, reviewID, replyText string) (domain.Review, error) {
	trimmed := strings.TrimSpace(replyText)
	var repliedAt *time.Time
	if trimmed != "" {
		now := time.Now().UTC()
		repliedAt = &now
	}

	var rev domain.Review
	err := r.pool.QueryRow(ctx, `
		UPDATE reviews r
		SET store_reply = $2,
		    store_replied_at = $3
		FROM orders o
		WHERE r.id = $1 AND o.id = r.order_id
		RETURNING r.id, r.order_id, o.order_number, r.product_id, r.rating, r.comment,
		          r.author_display_name, r.store_reply, r.store_replied_at, r.is_hidden, r.created_at
	`, reviewID, trimmed, repliedAt).Scan(
		&rev.ID,
		&rev.OrderID,
		&rev.OrderNumber,
		&rev.ProductID,
		&rev.Rating,
		&rev.Comment,
		&rev.AuthorDisplayName,
		&rev.StoreReply,
		&rev.StoreRepliedAt,
		&rev.IsHidden,
		&rev.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Review{}, ErrNotFound
	}
	if err != nil {
		return domain.Review{}, err
	}
	rev.VerifiedPurchase = true
	return rev, nil
}

// UpdateReviewVisibility hides or unhides a review (emergency moderation, admin-only).
func (r *ReviewRepository) UpdateReviewVisibility(ctx context.Context, reviewID string, isHidden bool) (domain.Review, error) {
	var rev domain.Review
	err := r.pool.QueryRow(ctx, `
		UPDATE reviews r
		SET is_hidden = $2
		FROM orders o
		WHERE r.id = $1 AND o.id = r.order_id
		RETURNING r.id, r.order_id, o.order_number, r.product_id, r.rating, r.comment,
		          r.author_display_name, r.store_reply, r.store_replied_at, r.is_hidden, r.created_at
	`, reviewID, isHidden).Scan(
		&rev.ID,
		&rev.OrderID,
		&rev.OrderNumber,
		&rev.ProductID,
		&rev.Rating,
		&rev.Comment,
		&rev.AuthorDisplayName,
		&rev.StoreReply,
		&rev.StoreRepliedAt,
		&rev.IsHidden,
		&rev.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Review{}, ErrNotFound
	}
	if err != nil {
		return domain.Review{}, err
	}
	rev.VerifiedPurchase = true
	return rev, nil
}


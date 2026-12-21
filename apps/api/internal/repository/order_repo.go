package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiendas-multiples/api/internal/domain"
)

var (
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrInvalidVariant    = errors.New("variant not found or inactive")
	ErrInvalidTransition = errors.New("invalid order status transition")
)

type CreateOrderItemInput struct {
	VariantID string `json:"variant_id"`
	Quantity  int    `json:"quantity"`
}

type CreateOrderInput struct {
	CustomerName    string                 `json:"customer_name"`
	CustomerDNI     string                 `json:"customer_dni"`
	CustomerEmail   string                 `json:"customer_email"`
	CustomerPhone   string                 `json:"customer_phone"`
	DeliveryType    domain.DeliveryType    `json:"delivery_type"`
	ShippingAddress string                 `json:"shipping_address"`
	CustomerNotes   string                 `json:"customer_notes"`
	CouponCode      string                 `json:"coupon_code"`
	Items           []CreateOrderItemInput `json:"items"`
}

type AdminOrderFilter struct {
	Status string
	Query  string
	Limit  int
	Offset int
}

type CreateExpressItemInput struct {
	VariantID      string `json:"variant_id"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
	DiscountReason string `json:"discount_reason"`
}

type CreateExpressOrderInput struct {
	IdempotencyKey string                   `json:"idempotency_key"`
	OccurredAt     time.Time                `json:"occurred_at"`
	PaymentMethod  string                   `json:"payment_method"`
	Channel        string                   `json:"channel"`
	Notes          string                   `json:"notes"`
	Items          []CreateExpressItemInput `json:"items"`
}

type TodayDashboard struct {
	Timezone                       string `json:"timezone"`
	TodaySalesCents                int64  `json:"today_sales_cents"`
	TodayOrdersCount               int    `json:"today_orders_count"`
	PendingReceiptsCount           int    `json:"pending_receipts_count"`
	FairPendingReviewCount         int    `json:"fair_pending_review_count"`
	OutOfStockVariantsCount        int    `json:"out_of_stock_variants_count"`
	LowStockVariantsCount          int    `json:"low_stock_variants_count"`
	CurrentAccountsReceivableCents int64  `json:"current_accounts_receivable_cents"`
	CurrentAccountsDueTodayCount   int    `json:"current_accounts_due_today_count"`
	CurrentAccountsOverdueCount    int    `json:"current_accounts_overdue_count"`
}

// OrderRepository handles transactional orders, receipt uploads, admin ops, and user lookup.
type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

func (r *OrderRepository) CreateOrder(ctx context.Context, input CreateOrderInput) (domain.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var fairModeActive bool
	if err := tx.QueryRow(ctx, `SELECT fair_mode_active FROM store_settings WHERE id = 1`).Scan(&fairModeActive); err != nil {
		return domain.Order{}, err
	}

	customerID, err := upsertClientUser(ctx, tx, input)
	if err != nil {
		return domain.Order{}, fmt.Errorf("upsert client: %w", err)
	}

	var subtotalCents int64
	preparedItems := make([]domain.OrderItem, 0, len(input.Items))
	promoLines := make([]PromoCartLine, 0, len(input.Items))

	for _, itemInput := range input.Items {
		if itemInput.Quantity <= 0 {
			return domain.Order{}, ErrInvalidVariant
		}

		var variantID string
		var productID string
		var categoryID *string
		var productName string
		var priceCents int64
		var costCents *int64
		var stock int
		var attrs json.RawMessage
		var variantActive bool
		var productActive bool

		err := tx.QueryRow(ctx, `
			SELECT pv.id, p.id, p.category_id, p.name, pv.price_cents, pv.cost_cents, pv.stock, pv.attributes, pv.is_active, p.is_active
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id
			WHERE pv.id = $1 AND pv.deleted_at IS NULL AND p.deleted_at IS NULL
			FOR UPDATE OF pv
		`, itemInput.VariantID).Scan(
			&variantID, &productID, &categoryID, &productName, &priceCents, &costCents, &stock, &attrs, &variantActive, &productActive,
		)
		if errors.Is(err, pgx.ErrNoRows) || !variantActive || !productActive {
			return domain.Order{}, ErrInvalidVariant
		}
		if err != nil {
			return domain.Order{}, err
		}

		if !fairModeActive {
			if stock < itemInput.Quantity {
				return domain.Order{}, fmt.Errorf("%w: %s", ErrInsufficientStock, productName)
			}

			if _, err := tx.Exec(ctx, `
				UPDATE product_variants
				SET stock = stock - $1, updated_at = NOW()
				WHERE id = $2
			`, itemInput.Quantity, variantID); err != nil {
				return domain.Order{}, err
			}
		}

		lineSubtotal := priceCents * int64(itemInput.Quantity)
		subtotalCents += lineSubtotal

		promoLines = append(promoLines, PromoCartLine{
			VariantID:      variantID,
			ProductID:      productID,
			CategoryID:     categoryID,
			UnitPriceCents: priceCents,
			Quantity:       itemInput.Quantity,
		})

		vID := variantID
		origPrice := priceCents
		preparedItems = append(preparedItems, domain.OrderItem{
			VariantID:                      &vID,
			ProductNameSnapshot:            productName,
			VariantAttributesSnapshot:      attrs,
			OriginalUnitPriceCentsSnapshot: &origPrice,
			UnitPriceCentsSnapshot:         priceCents,
			UnitCostCentsSnapshot:          costCents,
			Quantity:                       itemInput.Quantity,
			SubtotalCents:                  lineSubtotal,
		})
	}

	activePromos, err := loadActivePromotions(ctx, tx)
	if err != nil {
		return domain.Order{}, err
	}
	evalRes, err := EvaluatePromotions(promoLines, domain.OrderChannelWeb, input.CouponCode, activePromos, time.Now())
	if err != nil {
		return domain.Order{}, err
	}

	var appliedPromoID *string
	var appliedCouponCode string
	discountCents := evalRes.DiscountCents
	totalCents := evalRes.TotalCents

	if evalRes.AppliedPromotion != nil && discountCents > 0 {
		var maxUses *int
		var usesCount int
		var onePerCustomer bool
		if err := tx.QueryRow(ctx, `
			SELECT max_uses, uses_count, one_per_customer
			FROM promotions
			WHERE id = $1
			FOR UPDATE
		`, evalRes.AppliedPromotion.ID).Scan(&maxUses, &usesCount, &onePerCustomer); err != nil {
			return domain.Order{}, err
		}
		if maxUses != nil && usesCount >= *maxUses {
			return domain.Order{}, ErrInvalidCoupon
		}
		if onePerCustomer {
			normalizedPhone := normalizePhoneDigits(input.CustomerPhone)
			normalizedEmail := strings.ToLower(strings.TrimSpace(input.CustomerEmail))
			if normalizedPhone != "" || normalizedEmail != "" {
				var alreadyUsed bool
				if err := tx.QueryRow(ctx, `
					SELECT EXISTS (
						SELECT 1
						FROM orders
						WHERE promotion_id = $1
						  AND status <> 'cancelled'
						  AND (
						      ($2 <> '' AND regexp_replace(customer_phone, '\D', '', 'g') = $2)
						      OR ($3 <> '' AND LOWER(TRIM(customer_email)) = $3)
						  )
					)
				`, evalRes.AppliedPromotion.ID, normalizedPhone, normalizedEmail).Scan(&alreadyUsed); err != nil {
					return domain.Order{}, err
				}
				if alreadyUsed {
					return domain.Order{}, ErrCouponAlreadyUsedByCustomer
				}
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE promotions SET uses_count = uses_count + 1, updated_at = NOW() WHERE id = $1
		`, evalRes.AppliedPromotion.ID); err != nil {
			return domain.Order{}, err
		}
		pid := evalRes.AppliedPromotion.ID
		appliedPromoID = &pid
		appliedCouponCode = evalRes.CouponCode
	}

	var seqNum int64
	if err := tx.QueryRow(ctx, `SELECT nextval('order_number_seq')`).Scan(&seqNum); err != nil {
		return domain.Order{}, err
	}
	orderNumber := fmt.Sprintf("ORD-%d-%04d", time.Now().Year(), seqNum)

	initialStatus := domain.OrderStatusPendingTransfer
	stockDeducted := true
	if fairModeActive {
		initialStatus = domain.OrderStatusFairPendingReview
		stockDeducted = false
	}

	var order domain.Order
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (
			order_number, channel, customer_id, customer_name, customer_dni, customer_email,
			customer_phone, delivery_type, shipping_address, customer_notes,
			payment_method, status, subtotal_cents, discount_cents, total_cents,
			promotion_id, coupon_code, stock_deducted
		)
		VALUES ($1, 'web', $2, $3, $4, $5, $6, $7, $8, $9, 'bank_transfer', $10, $11, $12, $13, $14, $15, $16)
		RETURNING id, order_number, idempotency_key, channel, customer_id, customer_name, customer_dni, customer_email,
		          customer_phone, delivery_type, shipping_address, customer_notes,
		          payment_method, status, subtotal_cents, discount_cents, total_cents, promotion_id, coupon_code,
		          stock_conflict, stock_deducted, occurred_at, created_at, updated_at
	`,
		orderNumber,
		customerID,
		strings.TrimSpace(input.CustomerName),
		strings.TrimSpace(input.CustomerDNI),
		strings.TrimSpace(input.CustomerEmail),
		strings.TrimSpace(input.CustomerPhone),
		input.DeliveryType,
		strings.TrimSpace(input.ShippingAddress),
		strings.TrimSpace(input.CustomerNotes),
		string(initialStatus),
		subtotalCents,
		discountCents,
		totalCents,
		appliedPromoID,
		appliedCouponCode,
		stockDeducted,
	).Scan(
		&order.ID, &order.OrderNumber, &order.IdempotencyKey, &order.Channel,
		&order.CustomerID, &order.CustomerName, &order.CustomerDNI, &order.CustomerEmail,
		&order.CustomerPhone, &order.DeliveryType, &order.ShippingAddress, &order.CustomerNotes,
		&order.PaymentMethod, &order.Status, &order.SubtotalCents, &order.DiscountCents, &order.TotalCents,
		&order.PromotionID, &order.CouponCode, &order.StockConflict,
		&order.StockDeducted, &order.OccurredAt, &order.CreatedAt, &order.UpdatedAt,
	)
	if err != nil {
		return domain.Order{}, err
	}

	for i := range preparedItems {
		item := &preparedItems[i]
		err := tx.QueryRow(ctx, `
			INSERT INTO order_items (
				order_id, variant_id, product_name_snapshot, variant_attributes_snapshot,
				original_unit_price_cents_snapshot, unit_price_cents_snapshot, unit_cost_cents_snapshot,
				discount_reason, quantity, subtotal_cents
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id
		`,
			order.ID, item.VariantID, item.ProductNameSnapshot, item.VariantAttributesSnapshot,
			item.OriginalUnitPriceCentsSnapshot, item.UnitPriceCentsSnapshot, item.UnitCostCentsSnapshot,
			item.DiscountReason, item.Quantity, item.SubtotalCents,
		).Scan(&item.ID)
		if err != nil {
			return domain.Order{}, err
		}
		item.OrderID = order.ID
	}
	order.Items = preparedItems

	if err := tx.Commit(ctx); err != nil {
		return domain.Order{}, err
	}

	return order, nil
}

func upsertClientUser(ctx context.Context, tx pgx.Tx, input CreateOrderInput) (*string, error) {
	email := strings.ToLower(strings.TrimSpace(input.CustomerEmail))
	dni := strings.TrimSpace(input.CustomerDNI)
	if email == "" {
		// Synthetic fallback email when buyer only leaves phone + DNI
		email = fmt.Sprintf("client-%s@guest.local", strings.ReplaceAll(strings.TrimSpace(input.CustomerPhone), " ", ""))
	}

	var dniPtr *string
	if dni != "" {
		dniPtr = &dni
	}

	var userID string
	err := tx.QueryRow(ctx, `
		INSERT INTO users (email, name, dni, phone, address, role, is_active)
		VALUES ($1, $2, $3, $4, $5, 'client', TRUE)
		ON CONFLICT (email) DO UPDATE SET
			name = EXCLUDED.name,
			phone = EXCLUDED.phone,
			address = CASE WHEN EXCLUDED.address <> '' THEN EXCLUDED.address ELSE users.address END
		RETURNING id
	`,
		email,
		strings.TrimSpace(input.CustomerName),
		dniPtr,
		strings.TrimSpace(input.CustomerPhone),
		strings.TrimSpace(input.ShippingAddress),
	).Scan(&userID)
	if err != nil {
		return nil, err
	}
	return &userID, nil
}

func normalizePhoneDigits(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (r *OrderRepository) AttachReceipt(ctx context.Context, orderNumber, senderName, receiptURL string) (domain.Order, error) {
	var order domain.Order
	err := r.pool.QueryRow(ctx, `
		UPDATE orders
		SET transfer_sender_name = $1,
		    receipt_url = $2,
		    receipt_uploaded_at = NOW(),
		    status = CASE WHEN status = 'pending_transfer' THEN 'receipt_uploaded' ELSE status END,
		    updated_at = NOW()
		WHERE order_number = $3
		RETURNING id, order_number, idempotency_key, channel, customer_id, customer_name, customer_dni, customer_email,
		          customer_phone, delivery_type, shipping_address, customer_notes,
		          payment_method, status, subtotal_cents, discount_cents, total_cents, stock_conflict, stock_deducted, occurred_at,
		          transfer_sender_name, receipt_url, receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
	`, strings.TrimSpace(senderName), receiptURL, orderNumber).Scan(
		&order.ID, &order.OrderNumber, &order.IdempotencyKey, &order.Channel,
		&order.CustomerID, &order.CustomerName, &order.CustomerDNI, &order.CustomerEmail,
		&order.CustomerPhone, &order.DeliveryType, &order.ShippingAddress, &order.CustomerNotes,
		&order.PaymentMethod, &order.Status, &order.SubtotalCents, &order.DiscountCents, &order.TotalCents, &order.StockConflict,
		&order.StockDeducted, &order.OccurredAt, &order.TransferSenderName, &order.ReceiptURL,
		&order.ReceiptUploadedAt, &order.PaidAt, &order.AdminNotes, &order.CreatedAt, &order.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, ErrNotFound
	}
	return order, err
}

func (r *OrderRepository) GetOrderByNumber(ctx context.Context, orderNumber string) (domain.Order, error) {
	var order domain.Order
	err := r.pool.QueryRow(ctx, `
		SELECT id, order_number, idempotency_key, channel, customer_id, customer_name, customer_dni, customer_email,
		       customer_phone, delivery_type, shipping_address, customer_notes,
		       payment_method, status, subtotal_cents, discount_cents, total_cents, stock_conflict, stock_deducted, occurred_at,
		       transfer_sender_name, receipt_url, receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
		FROM orders
		WHERE order_number = $1
	`, orderNumber).Scan(
		&order.ID, &order.OrderNumber, &order.IdempotencyKey, &order.Channel,
		&order.CustomerID, &order.CustomerName, &order.CustomerDNI, &order.CustomerEmail,
		&order.CustomerPhone, &order.DeliveryType, &order.ShippingAddress, &order.CustomerNotes,
		&order.PaymentMethod, &order.Status, &order.SubtotalCents, &order.DiscountCents, &order.TotalCents, &order.StockConflict,
		&order.StockDeducted, &order.OccurredAt, &order.TransferSenderName, &order.ReceiptURL,
		&order.ReceiptUploadedAt, &order.PaidAt, &order.AdminNotes, &order.CreatedAt, &order.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, ErrNotFound
	}
	if err != nil {
		return domain.Order{}, err
	}

	items, err := r.fetchOrderItems(ctx, []string{order.ID}, false)
	if err != nil {
		return domain.Order{}, err
	}
	order.Items = items[order.ID]
	return order, nil
}

func (r *OrderRepository) ListOrders(ctx context.Context, statusFilter string) ([]domain.Order, error) {
	var rows pgx.Rows
	var err error
	if statusFilter != "" && statusFilter != "all" {
		rows, err = r.pool.Query(ctx, `
			SELECT id, order_number, customer_id, customer_name, customer_dni, customer_email,
			       customer_phone, delivery_type, shipping_address, customer_notes,
			       payment_method, status, total_cents, transfer_sender_name, receipt_url,
			       receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
			FROM orders
			WHERE status = $1
			ORDER BY created_at DESC
		`, statusFilter)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT id, order_number, customer_id, customer_name, customer_dni, customer_email,
			       customer_phone, delivery_type, shipping_address, customer_notes,
			       payment_method, status, total_cents, transfer_sender_name, receipt_url,
			       receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
			FROM orders
			ORDER BY
				CASE status
					WHEN 'receipt_uploaded' THEN 0
					WHEN 'pending_transfer' THEN 1
					WHEN 'paid' THEN 2
					ELSE 3
				END,
				created_at DESC
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := make([]domain.Order, 0)
	orderIDs := make([]string, 0)
	for rows.Next() {
		var o domain.Order
		if err := rows.Scan(
			&o.ID, &o.OrderNumber, &o.CustomerID, &o.CustomerName,
			&o.CustomerDNI, &o.CustomerEmail, &o.CustomerPhone,
			&o.DeliveryType, &o.ShippingAddress, &o.CustomerNotes,
			&o.PaymentMethod, &o.Status, &o.TotalCents,
			&o.TransferSenderName, &o.ReceiptURL, &o.ReceiptUploadedAt,
			&o.PaidAt, &o.AdminNotes, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, err
		}
		o.Items = []domain.OrderItem{}
		orderIDs = append(orderIDs, o.ID)
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(orderIDs) == 0 {
		return orders, nil
	}

	itemsByOrder, err := r.fetchOrderItems(ctx, orderIDs, true)
	if err != nil {
		return nil, err
	}
	for i := range orders {
		if items, ok := itemsByOrder[orders[i].ID]; ok {
			orders[i].Items = items
		}
	}
	return orders, nil
}

func (r *OrderRepository) ListOrdersPaginated(
	ctx context.Context,
	filter AdminOrderFilter,
) ([]domain.Order, int, error) {
	conditions := []string{"1=1"}
	var args []any

	status := strings.TrimSpace(filter.Status)
	if status != "" && status != "all" {
		args = append(args, status)
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, "%"+q+"%")
		idx := len(args)
		conditions = append(conditions, fmt.Sprintf(`(
			order_number ILIKE $%d
			OR unaccent(customer_name) ILIKE unaccent($%d)
			OR unaccent(transfer_sender_name) ILIKE unaccent($%d)
		)`, idx, idx, idx))
	}

	whereClause := strings.Join(conditions, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM orders WHERE %s", whereClause), args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []domain.Order{}, 0, nil
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	orderBy := `
		CASE status
			WHEN 'receipt_uploaded' THEN 0
			WHEN 'pending_transfer' THEN 1
			WHEN 'paid' THEN 2
			ELSE 3
		END,
		created_at DESC
	`
	if status != "" && status != "all" {
		orderBy = "created_at DESC"
	}

	pageArgs := append(append([]any{}, args...), limit, offset)
	query := fmt.Sprintf(`
		SELECT id, order_number, idempotency_key, channel, customer_id, customer_name, customer_dni, customer_email,
		       customer_phone, delivery_type, shipping_address, customer_notes,
		       payment_method, status, subtotal_cents, discount_cents, total_cents, stock_conflict, stock_deducted, occurred_at,
		       transfer_sender_name, receipt_url, receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
		FROM orders
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d
	`, whereClause, orderBy, len(args)+1, len(args)+2)

	rows, err := r.pool.Query(ctx, query, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	orders := make([]domain.Order, 0)
	orderIDs := make([]string, 0)
	for rows.Next() {
		var o domain.Order
		if err := rows.Scan(
			&o.ID, &o.OrderNumber, &o.IdempotencyKey, &o.Channel,
			&o.CustomerID, &o.CustomerName, &o.CustomerDNI, &o.CustomerEmail,
			&o.CustomerPhone, &o.DeliveryType, &o.ShippingAddress, &o.CustomerNotes,
			&o.PaymentMethod, &o.Status, &o.SubtotalCents, &o.DiscountCents, &o.TotalCents, &o.StockConflict,
			&o.StockDeducted, &o.OccurredAt, &o.TransferSenderName, &o.ReceiptURL,
			&o.ReceiptUploadedAt, &o.PaidAt, &o.AdminNotes, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		o.Items = []domain.OrderItem{}
		orderIDs = append(orderIDs, o.ID)
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(orderIDs) == 0 {
		return orders, total, nil
	}

	itemsByOrder, err := r.fetchOrderItems(ctx, orderIDs, true)
	if err != nil {
		return nil, 0, err
	}
	for i := range orders {
		if items, ok := itemsByOrder[orders[i].ID]; ok {
			orders[i].Items = items
		}
	}
	return orders, total, nil
}

func (r *OrderRepository) UpdateOrderStatus(
	ctx context.Context,
	orderID string,
	nextStatus domain.OrderStatus,
	adminNotes string,
) (domain.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentStatus domain.OrderStatus
	var stockDeducted bool
	err = tx.QueryRow(ctx, `SELECT status, stock_deducted FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&currentStatus, &stockDeducted)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, ErrNotFound
	}
	if err != nil {
		return domain.Order{}, err
	}

	if currentStatus == domain.OrderStatusCancelled && nextStatus != domain.OrderStatusCancelled {
		return domain.Order{}, ErrInvalidTransition
	}
	if currentStatus == domain.OrderStatusOnAccount || nextStatus == domain.OrderStatusOnAccount {
		return domain.Order{}, ErrInvalidTransition
	}

	// Deduct stock atomically when approving a fair-mode order for the first time.
	if !stockDeducted && nextStatus != domain.OrderStatusCancelled && nextStatus != domain.OrderStatusFairPendingReview {
		rows, err := tx.Query(ctx, `
			SELECT oi.variant_id, oi.quantity, oi.product_name_snapshot
			FROM order_items oi
			WHERE oi.order_id = $1 AND oi.variant_id IS NOT NULL
		`, orderID)
		if err != nil {
			return domain.Order{}, err
		}
		type deductItem struct {
			variantID string
			qty       int
			name      string
		}
		var toDeduct []deductItem
		for rows.Next() {
			var it deductItem
			if err := rows.Scan(&it.variantID, &it.qty, &it.name); err != nil {
				rows.Close()
				return domain.Order{}, err
			}
			toDeduct = append(toDeduct, it)
		}
		rows.Close()

		for _, item := range toDeduct {
			var currentStock int
			err := tx.QueryRow(ctx, `
				SELECT stock FROM product_variants WHERE id = $1 FOR UPDATE
			`, item.variantID).Scan(&currentStock)
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.Order{}, ErrInvalidVariant
			}
			if err != nil {
				return domain.Order{}, err
			}
			if currentStock < item.qty {
				return domain.Order{}, fmt.Errorf("%w: %s", ErrInsufficientStock, item.name)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE product_variants
				SET stock = stock - $1, updated_at = NOW()
				WHERE id = $2
			`, item.qty, item.variantID); err != nil {
				return domain.Order{}, err
			}
		}
		stockDeducted = true
	}

	// Atomically restore stock when transitioning into cancelled for the first time (only if stock was deducted).
	if nextStatus == domain.OrderStatusCancelled && currentStatus != domain.OrderStatusCancelled && stockDeducted {
		rows, err := tx.Query(ctx, `
			SELECT variant_id, quantity
			FROM order_items
			WHERE order_id = $1 AND variant_id IS NOT NULL
		`, orderID)
		if err != nil {
			return domain.Order{}, err
		}
		type restock struct {
			variantID string
			qty       int
		}
		var toRestore []restock
		for rows.Next() {
			var item restock
			if err := rows.Scan(&item.variantID, &item.qty); err != nil {
				rows.Close()
				return domain.Order{}, err
			}
			toRestore = append(toRestore, item)
		}
		rows.Close()

		for _, item := range toRestore {
			if _, err := tx.Exec(ctx, `
				UPDATE product_variants
				SET stock = stock + $1, updated_at = NOW()
				WHERE id = $2
			`, item.qty, item.variantID); err != nil {
				return domain.Order{}, err
			}
		}
	}

	var order domain.Order
	err = tx.QueryRow(ctx, `
		UPDATE orders
		SET status = $1::text,
		    stock_deducted = $2,
		    admin_notes = CASE WHEN $3 <> '' THEN $3 ELSE admin_notes END,
		    paid_at = CASE WHEN $1::text = 'paid' AND paid_at IS NULL THEN NOW() ELSE paid_at END,
		    updated_at = NOW()
		WHERE id = $4
		RETURNING id, order_number, idempotency_key, channel, customer_id, customer_name, customer_dni, customer_email,
		          customer_phone, delivery_type, shipping_address, customer_notes,
		          payment_method, status, subtotal_cents, discount_cents, total_cents, stock_conflict, stock_deducted, occurred_at,
		          transfer_sender_name, receipt_url, receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
	`, string(nextStatus), stockDeducted, strings.TrimSpace(adminNotes), orderID).Scan(
		&order.ID, &order.OrderNumber, &order.IdempotencyKey, &order.Channel,
		&order.CustomerID, &order.CustomerName, &order.CustomerDNI, &order.CustomerEmail,
		&order.CustomerPhone, &order.DeliveryType, &order.ShippingAddress, &order.CustomerNotes,
		&order.PaymentMethod, &order.Status, &order.SubtotalCents, &order.DiscountCents, &order.TotalCents, &order.StockConflict,
		&order.StockDeducted, &order.OccurredAt, &order.TransferSenderName, &order.ReceiptURL,
		&order.ReceiptUploadedAt, &order.PaidAt, &order.AdminNotes, &order.CreatedAt, &order.UpdatedAt,
	)
	if err != nil {
		return domain.Order{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Order{}, err
	}
	return order, nil
}

func (r *OrderRepository) UpdateStoreSettings(ctx context.Context, s domain.StoreSettings) (domain.StoreSettings, error) {
	var updated domain.StoreSettings
	err := r.pool.QueryRow(ctx, `
		UPDATE store_settings
		SET store_name = $1,
		    whatsapp_number = $2,
		    bank_name = $3,
		    bank_account_holder = $4,
		    bank_cbu_cvu = $5,
		    bank_alias = $6,
		    transfer_instructions = $7,
		    updated_at = NOW()
		WHERE id = 1
		RETURNING store_name, whatsapp_number, bank_name, bank_account_holder,
		          bank_cbu_cvu, bank_alias, transfer_instructions,
		          fair_mode_active, fair_mode_message, fair_mode_updated_at, updated_at
	`,
		strings.TrimSpace(s.StoreName),
		strings.TrimSpace(s.WhatsAppNumber),
		strings.TrimSpace(s.BankName),
		strings.TrimSpace(s.BankAccountHolder),
		strings.TrimSpace(s.BankCBUCVU),
		strings.TrimSpace(s.BankAlias),
		strings.TrimSpace(s.TransferInstructions),
	).Scan(
		&updated.StoreName, &updated.WhatsAppNumber, &updated.BankName,
		&updated.BankAccountHolder, &updated.BankCBUCVU, &updated.BankAlias,
		&updated.TransferInstructions, &updated.FairModeActive, &updated.FairModeMessage,
		&updated.FairModeUpdatedAt, &updated.UpdatedAt,
	)
	return updated, err
}

func (r *OrderRepository) UpdateStoreBranding(
	ctx context.Context,
	b domain.StoreBranding,
) (previousLogoURL string, updated domain.StoreBootstrap, err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", domain.StoreBootstrap{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := tx.QueryRow(ctx, `SELECT logo_url FROM store_settings WHERE id = 1 FOR UPDATE`).Scan(&previousLogoURL); err != nil {
		return "", domain.StoreBootstrap{}, err
	}

	brandingJSON, err := json.Marshal(map[string]string{
		"primary":    strings.ToUpper(strings.TrimSpace(b.Primary)),
		"secondary":  strings.ToUpper(strings.TrimSpace(b.Secondary)),
		"accent":     strings.ToUpper(strings.TrimSpace(b.Accent)),
		"background": strings.ToUpper(strings.TrimSpace(b.Background)),
	})
	if err != nil {
		return "", domain.StoreBootstrap{}, err
	}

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
	err = tx.QueryRow(ctx, `
		UPDATE store_settings
		SET store_name = CASE WHEN $1 <> '' THEN $1 ELSE store_name END,
		    logo_url = $2,
		    storefront_url = $3,
		    branding = $4,
		    updated_at = NOW()
		WHERE id = 1
		RETURNING store_name, logo_url, storefront_url, branding, modules, catalog_schema,
		          notification_channel, timezone, fair_mode_active, fair_mode_message
	`,
		strings.TrimSpace(b.StoreName),
		strings.TrimSpace(b.LogoURL),
		strings.TrimRight(strings.TrimSpace(b.StorefrontURL), "/"),
		brandingJSON,
	).Scan(
		&storeName, &logoURL, &storefrontURL, &brandingRaw, &modulesRaw, &catalogSchemaRaw,
		&notificationChannel, &timezone, &fairModeActive, &fairModeMessage,
	)
	if err != nil {
		return "", domain.StoreBootstrap{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", domain.StoreBootstrap{}, err
	}

	bootstrap, err := buildStoreBootstrap(
		storeName, logoURL, storefrontURL, brandingRaw, modulesRaw, catalogSchemaRaw,
		notificationChannel, timezone, fairModeActive, fairModeMessage,
	)
	return previousLogoURL, bootstrap, err
}

func (r *OrderRepository) UpdateBootstrapConfig(
	ctx context.Context,
	modules domain.StoreModules,
	schema domain.CatalogSchema,
	notificationChannel string,
	timezone string,
) (domain.StoreBootstrap, error) {
	modulesJSON, err := json.Marshal(modules)
	if err != nil {
		return domain.StoreBootstrap{}, err
	}
	if schema.Attributes == nil {
		schema.Attributes = []domain.CatalogAttributeSchema{}
	}
	schemaJSON, err := json.Marshal(schema)
	if err != nil {
		return domain.StoreBootstrap{}, err
	}

	var (
		storeName        string
		logoURL          string
		storefrontURL    string
		brandingRaw      []byte
		modulesRaw       []byte
		catalogSchemaRaw []byte
		notifChannel     string
		tz               string
		fairModeActive   bool
		fairModeMessage  string
	)
	err = r.pool.QueryRow(ctx, `
		UPDATE store_settings
		SET modules = $1,
		    catalog_schema = $2,
		    notification_channel = $3,
		    timezone = $4,
		    updated_at = NOW()
		WHERE id = 1
		RETURNING store_name, logo_url, storefront_url, branding, modules, catalog_schema,
		          notification_channel, timezone, fair_mode_active, fair_mode_message
	`, modulesJSON, schemaJSON, notificationChannel, timezone).Scan(
		&storeName, &logoURL, &storefrontURL, &brandingRaw, &modulesRaw, &catalogSchemaRaw,
		&notifChannel, &tz, &fairModeActive, &fairModeMessage,
	)
	if err != nil {
		return domain.StoreBootstrap{}, err
	}

	return buildStoreBootstrap(
		storeName, logoURL, storefrontURL, brandingRaw, modulesRaw, catalogSchemaRaw,
		notifChannel, tz, fairModeActive, fairModeMessage,
	)
}

func buildStoreBootstrap(
	storeName, logoURL, storefrontURL string,
	brandingRaw, modulesRaw, catalogSchemaRaw []byte,
	notificationChannel, timezone string,
	fairModeActive bool,
	fairModeMessage string,
) (domain.StoreBootstrap, error) {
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

func (r *OrderRepository) UpdateFairMode(ctx context.Context, active bool, message string) (domain.StoreSettings, error) {
	var updated domain.StoreSettings
	err := r.pool.QueryRow(ctx, `
		UPDATE store_settings
		SET fair_mode_active = $1,
		    fair_mode_message = $2,
		    fair_mode_updated_at = NOW(),
		    updated_at = NOW()
		WHERE id = 1
		RETURNING store_name, whatsapp_number, bank_name, bank_account_holder,
		          bank_cbu_cvu, bank_alias, transfer_instructions,
		          fair_mode_active, fair_mode_message, fair_mode_updated_at, updated_at
	`, active, strings.TrimSpace(message)).Scan(
		&updated.StoreName, &updated.WhatsAppNumber, &updated.BankName,
		&updated.BankAccountHolder, &updated.BankCBUCVU, &updated.BankAlias,
		&updated.TransferInstructions, &updated.FairModeActive, &updated.FairModeMessage,
		&updated.FairModeUpdatedAt, &updated.UpdatedAt,
	)
	return updated, err
}

func (r *OrderRepository) CreateExpressOrder(
	ctx context.Context,
	input CreateExpressOrderInput,
) (domain.Order, bool, error) {
	var existing domain.Order
	err := r.pool.QueryRow(ctx, `
		SELECT id, order_number, idempotency_key, channel, customer_id, customer_name, customer_dni, customer_email,
		       customer_phone, delivery_type, shipping_address, customer_notes,
		       payment_method, status, subtotal_cents, discount_cents, total_cents, stock_conflict, stock_deducted, occurred_at,
		       transfer_sender_name, receipt_url, receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
		FROM orders
		WHERE idempotency_key = $1
	`, input.IdempotencyKey).Scan(
		&existing.ID, &existing.OrderNumber, &existing.IdempotencyKey, &existing.Channel,
		&existing.CustomerID, &existing.CustomerName, &existing.CustomerDNI, &existing.CustomerEmail,
		&existing.CustomerPhone, &existing.DeliveryType, &existing.ShippingAddress, &existing.CustomerNotes,
		&existing.PaymentMethod, &existing.Status, &existing.SubtotalCents, &existing.DiscountCents, &existing.TotalCents, &existing.StockConflict,
		&existing.StockDeducted, &existing.OccurredAt, &existing.TransferSenderName, &existing.ReceiptURL,
		&existing.ReceiptUploadedAt, &existing.PaidAt, &existing.AdminNotes, &existing.CreatedAt, &existing.UpdatedAt,
	)
	if err == nil {
		itemsByOrder, fetchErr := r.fetchOrderItems(ctx, []string{existing.ID}, true)
		if fetchErr != nil {
			return domain.Order{}, false, fetchErr
		}
		existing.Items = itemsByOrder[existing.ID]
		return existing, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, false, err
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Order{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	occurredAt := input.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now()
	}

	var subtotalOriginalCents int64
	var totalCents int64
	stockConflict := false
	preparedItems := make([]domain.OrderItem, 0, len(input.Items))

	for _, itemInput := range input.Items {
		if itemInput.Quantity <= 0 {
			return domain.Order{}, false, ErrInvalidVariant
		}

		var variantID string
		var productName string
		var dbPriceCents int64
		var dbCostCents *int64
		var stock int
		var attrs json.RawMessage

		err := tx.QueryRow(ctx, `
			SELECT pv.id, p.name, pv.price_cents, pv.cost_cents, pv.stock, pv.attributes
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id
			WHERE pv.id = $1 AND pv.deleted_at IS NULL AND p.deleted_at IS NULL
			FOR UPDATE OF pv
		`, itemInput.VariantID).Scan(&variantID, &productName, &dbPriceCents, &dbCostCents, &stock, &attrs)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Order{}, false, ErrInvalidVariant
		}
		if err != nil {
			return domain.Order{}, false, err
		}

		nextStock := stock - itemInput.Quantity
		if nextStock < 0 {
			nextStock = 0
			stockConflict = true
		}

		if _, err := tx.Exec(ctx, `
			UPDATE product_variants
			SET stock = $1, updated_at = NOW()
			WHERE id = $2
		`, nextStock, variantID); err != nil {
			return domain.Order{}, false, err
		}

		unitPrice := itemInput.UnitPriceCents
		if unitPrice <= 0 {
			unitPrice = dbPriceCents
		}
		origLine := dbPriceCents * int64(itemInput.Quantity)
		subtotal := unitPrice * int64(itemInput.Quantity)
		if origLine > subtotal {
			subtotalOriginalCents += origLine
		} else {
			subtotalOriginalCents += subtotal
		}
		totalCents += subtotal

		vID := variantID
		origPrice := dbPriceCents
		preparedItems = append(preparedItems, domain.OrderItem{
			VariantID:                      &vID,
			ProductNameSnapshot:            productName,
			VariantAttributesSnapshot:      attrs,
			OriginalUnitPriceCentsSnapshot: &origPrice,
			UnitPriceCentsSnapshot:         unitPrice,
			UnitCostCentsSnapshot:          dbCostCents,
			DiscountReason:                 strings.TrimSpace(itemInput.DiscountReason),
			Quantity:                       itemInput.Quantity,
			SubtotalCents:                  subtotal,
		})
	}

	discountCents := subtotalOriginalCents - totalCents
	if discountCents < 0 {
		discountCents = 0
	}

	var seqNum int64
	if err := tx.QueryRow(ctx, `SELECT nextval('order_number_seq')`).Scan(&seqNum); err != nil {
		return domain.Order{}, false, err
	}
	orderNumber := fmt.Sprintf("ORD-%d-%04d", occurredAt.Year(), seqNum)

	var order domain.Order
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (
			order_number, idempotency_key, channel, customer_name, customer_email, customer_phone,
			delivery_type, payment_method, status, subtotal_cents, discount_cents, total_cents, stock_conflict, stock_deducted,
			occurred_at, paid_at, admin_notes
		)
		VALUES ($1, $2, $3, 'Venta Presencial', '', '', 'pickup', $4, 'paid', $5, $6, $7, $8, TRUE, $9, $9, $10)
		RETURNING id, order_number, idempotency_key, channel, customer_id, customer_name, customer_dni, customer_email,
		          customer_phone, delivery_type, shipping_address, customer_notes,
		          payment_method, status, subtotal_cents, discount_cents, total_cents, stock_conflict, stock_deducted, occurred_at,
		          transfer_sender_name, receipt_url, receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
	`,
		orderNumber,
		input.IdempotencyKey,
		input.Channel,
		input.PaymentMethod,
		subtotalOriginalCents,
		discountCents,
		totalCents,
		stockConflict,
		occurredAt,
		strings.TrimSpace(input.Notes),
	).Scan(
		&order.ID, &order.OrderNumber, &order.IdempotencyKey, &order.Channel,
		&order.CustomerID, &order.CustomerName, &order.CustomerDNI, &order.CustomerEmail,
		&order.CustomerPhone, &order.DeliveryType, &order.ShippingAddress, &order.CustomerNotes,
		&order.PaymentMethod, &order.Status, &order.SubtotalCents, &order.DiscountCents, &order.TotalCents, &order.StockConflict,
		&order.StockDeducted, &order.OccurredAt, &order.TransferSenderName, &order.ReceiptURL,
		&order.ReceiptUploadedAt, &order.PaidAt, &order.AdminNotes, &order.CreatedAt, &order.UpdatedAt,
	)
	if err != nil {
		return domain.Order{}, false, err
	}

	for i := range preparedItems {
		item := &preparedItems[i]
		err := tx.QueryRow(ctx, `
			INSERT INTO order_items (
				order_id, variant_id, product_name_snapshot, variant_attributes_snapshot,
				original_unit_price_cents_snapshot, unit_price_cents_snapshot, unit_cost_cents_snapshot,
				discount_reason, quantity, subtotal_cents
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id
		`,
			order.ID, item.VariantID, item.ProductNameSnapshot, item.VariantAttributesSnapshot,
			item.OriginalUnitPriceCentsSnapshot, item.UnitPriceCentsSnapshot, item.UnitCostCentsSnapshot,
			item.DiscountReason, item.Quantity, item.SubtotalCents,
		).Scan(&item.ID)
		if err != nil {
			return domain.Order{}, false, err
		}
		item.OrderID = order.ID
	}
	order.Items = preparedItems

	if err := tx.Commit(ctx); err != nil {
		return domain.Order{}, false, err
	}
	return order, true, nil
}

func (r *OrderRepository) GetTodayDashboard(ctx context.Context) (TodayDashboard, error) {
	var dash TodayDashboard
	err := r.pool.QueryRow(ctx, `
		WITH tz AS (
			SELECT timezone,
			       (date_trunc('day', NOW() AT TIME ZONE timezone) AT TIME ZONE timezone) AS day_start,
			       (NOW() AT TIME ZONE timezone)::date AS local_today
			FROM store_settings
			WHERE id = 1
		)
		SELECT
			tz.timezone,
			COALESCE((
				SELECT SUM(o.total_cents)
				FROM orders o, tz
				WHERE o.payment_method <> 'current_account'
				  AND o.status IN ('paid', 'preparing', 'shipped', 'ready_for_pickup')
				  AND COALESCE(o.paid_at, o.occurred_at, o.created_at) >= tz.day_start
			), 0) + COALESCE((
				SELECT SUM(p.amount_cents)
				FROM current_account_payments p, tz
				WHERE p.paid_at >= tz.day_start
			), 0),
			(
				SELECT COUNT(*)
				FROM orders o, tz
				WHERE o.status <> 'cancelled'
				  AND o.created_at >= tz.day_start
			),
			(SELECT COUNT(*) FROM orders WHERE status = 'receipt_uploaded'),
			(SELECT COUNT(*) FROM orders WHERE status = 'fair_pending_review'),
			(
				SELECT COUNT(*)
				FROM product_variants pv
				JOIN products p ON p.id = pv.product_id
				WHERE pv.deleted_at IS NULL AND p.deleted_at IS NULL AND pv.is_active = TRUE AND pv.stock = 0
			),
			(
				SELECT COUNT(*)
				FROM product_variants pv
				JOIN products p ON p.id = pv.product_id
				WHERE pv.deleted_at IS NULL AND p.deleted_at IS NULL AND pv.is_active = TRUE AND pv.stock > 0 AND pv.stock <= pv.min_stock
			),
			COALESCE((
				SELECT SUM(e.total_cents - e.paid_cents)
				FROM current_account_entries e
				WHERE e.status = 'open'
			), 0),
			(
				SELECT COUNT(*)
				FROM current_account_installments i
				JOIN current_account_entries e ON e.id = i.entry_id, tz
				WHERE e.status = 'open'
				  AND i.status IN ('pending', 'partial')
				  AND i.due_date = tz.local_today
			),
			(
				SELECT COUNT(*)
				FROM current_account_installments i
				JOIN current_account_entries e ON e.id = i.entry_id, tz
				WHERE e.status = 'open'
				  AND i.status IN ('pending', 'partial')
				  AND i.due_date < tz.local_today
			)
		FROM tz
	`).Scan(
		&dash.Timezone,
		&dash.TodaySalesCents,
		&dash.TodayOrdersCount,
		&dash.PendingReceiptsCount,
		&dash.FairPendingReviewCount,
		&dash.OutOfStockVariantsCount,
		&dash.LowStockVariantsCount,
		&dash.CurrentAccountsReceivableCents,
		&dash.CurrentAccountsDueTodayCount,
		&dash.CurrentAccountsOverdueCount,
	)
	return dash, err
}

func (r *OrderRepository) FindAdminByEmail(ctx context.Context, email string) (domain.User, error) {
	var u domain.User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, name, dni, phone, address, role, password_hash, is_active, created_at
		FROM users
		WHERE LOWER(email) = LOWER($1) AND role = 'admin' AND is_active = TRUE AND deleted_at IS NULL
	`, strings.TrimSpace(email)).Scan(
		&u.ID, &u.Email, &u.Name, &u.DNI, &u.Phone, &u.Address,
		&u.Role, &u.PasswordHash, &u.IsActive, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	return u, err
}

func (r *OrderRepository) fetchOrderItems(ctx context.Context, orderIDs []string, includeCost bool) (map[string][]domain.OrderItem, error) {
	query := `
		SELECT id, order_id, variant_id, product_name_snapshot, variant_attributes_snapshot,
		       original_unit_price_cents_snapshot, unit_price_cents_snapshot, discount_reason, quantity, subtotal_cents
		FROM order_items
		WHERE order_id = ANY($1)
	`
	if includeCost {
		query = `
			SELECT id, order_id, variant_id, product_name_snapshot, variant_attributes_snapshot,
			       original_unit_price_cents_snapshot, unit_price_cents_snapshot, unit_cost_cents_snapshot,
			       discount_reason, quantity, subtotal_cents
			FROM order_items
			WHERE order_id = ANY($1)
		`
	}
	rows, err := r.pool.Query(ctx, query, orderIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	grouped := make(map[string][]domain.OrderItem)
	for rows.Next() {
		var item domain.OrderItem
		if includeCost {
			if err := rows.Scan(
				&item.ID, &item.OrderID, &item.VariantID, &item.ProductNameSnapshot,
				&item.VariantAttributesSnapshot, &item.OriginalUnitPriceCentsSnapshot,
				&item.UnitPriceCentsSnapshot, &item.UnitCostCentsSnapshot,
				&item.DiscountReason, &item.Quantity, &item.SubtotalCents,
			); err != nil {
				return nil, err
			}
		} else {
			if err := rows.Scan(
				&item.ID, &item.OrderID, &item.VariantID, &item.ProductNameSnapshot,
				&item.VariantAttributesSnapshot, &item.OriginalUnitPriceCentsSnapshot,
				&item.UnitPriceCentsSnapshot, &item.DiscountReason, &item.Quantity, &item.SubtotalCents,
			); err != nil {
				return nil, err
			}
		}
		grouped[item.OrderID] = append(grouped[item.OrderID], item)
	}
	return grouped, rows.Err()
}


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
	Items           []CreateOrderItemInput `json:"items"`
}

type AdminOrderFilter struct {
	Status string
	Query  string
	Limit  int
	Offset int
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

	customerID, err := upsertClientUser(ctx, tx, input)
	if err != nil {
		return domain.Order{}, fmt.Errorf("upsert client: %w", err)
	}

	var totalCents int64
	preparedItems := make([]domain.OrderItem, 0, len(input.Items))

	for _, itemInput := range input.Items {
		if itemInput.Quantity <= 0 {
			return domain.Order{}, ErrInvalidVariant
		}

		var variantID string
		var productName string
		var priceCents int64
		var stock int
		var attrs json.RawMessage
		var variantActive bool
		var productActive bool

		err := tx.QueryRow(ctx, `
			SELECT pv.id, p.name, pv.price_cents, pv.stock, pv.attributes, pv.is_active, p.is_active
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id
			WHERE pv.id = $1
			FOR UPDATE OF pv
		`, itemInput.VariantID).Scan(
			&variantID, &productName, &priceCents, &stock, &attrs, &variantActive, &productActive,
		)
		if errors.Is(err, pgx.ErrNoRows) || !variantActive || !productActive {
			return domain.Order{}, ErrInvalidVariant
		}
		if err != nil {
			return domain.Order{}, err
		}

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

		subtotal := priceCents * int64(itemInput.Quantity)
		totalCents += subtotal

		vID := variantID
		preparedItems = append(preparedItems, domain.OrderItem{
			VariantID:                 &vID,
			ProductNameSnapshot:       productName,
			VariantAttributesSnapshot: attrs,
			UnitPriceCentsSnapshot:    priceCents,
			Quantity:                  itemInput.Quantity,
			SubtotalCents:             subtotal,
		})
	}

	var seqNum int64
	if err := tx.QueryRow(ctx, `SELECT nextval('order_number_seq')`).Scan(&seqNum); err != nil {
		return domain.Order{}, err
	}
	orderNumber := fmt.Sprintf("ORD-%d-%04d", time.Now().Year(), seqNum)

	var order domain.Order
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (
			order_number, customer_id, customer_name, customer_dni, customer_email,
			customer_phone, delivery_type, shipping_address, customer_notes,
			payment_method, status, total_cents
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'bank_transfer', 'pending_transfer', $10)
		RETURNING id, order_number, customer_id, customer_name, customer_dni, customer_email,
		          customer_phone, delivery_type, shipping_address, customer_notes,
		          payment_method, status, total_cents, created_at, updated_at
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
		totalCents,
	).Scan(
		&order.ID, &order.OrderNumber, &order.CustomerID, &order.CustomerName,
		&order.CustomerDNI, &order.CustomerEmail, &order.CustomerPhone,
		&order.DeliveryType, &order.ShippingAddress, &order.CustomerNotes,
		&order.PaymentMethod, &order.Status, &order.TotalCents,
		&order.CreatedAt, &order.UpdatedAt,
	)
	if err != nil {
		return domain.Order{}, err
	}

	for i := range preparedItems {
		item := &preparedItems[i]
		err := tx.QueryRow(ctx, `
			INSERT INTO order_items (
				order_id, variant_id, product_name_snapshot, variant_attributes_snapshot,
				unit_price_cents_snapshot, quantity, subtotal_cents
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id
		`,
			order.ID, item.VariantID, item.ProductNameSnapshot, item.VariantAttributesSnapshot,
			item.UnitPriceCentsSnapshot, item.Quantity, item.SubtotalCents,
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
		RETURNING id, order_number, customer_id, customer_name, customer_dni, customer_email,
		          customer_phone, delivery_type, shipping_address, customer_notes,
		          payment_method, status, total_cents, transfer_sender_name, receipt_url,
		          receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
	`, strings.TrimSpace(senderName), receiptURL, orderNumber).Scan(
		&order.ID, &order.OrderNumber, &order.CustomerID, &order.CustomerName,
		&order.CustomerDNI, &order.CustomerEmail, &order.CustomerPhone,
		&order.DeliveryType, &order.ShippingAddress, &order.CustomerNotes,
		&order.PaymentMethod, &order.Status, &order.TotalCents,
		&order.TransferSenderName, &order.ReceiptURL, &order.ReceiptUploadedAt,
		&order.PaidAt, &order.AdminNotes, &order.CreatedAt, &order.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, ErrNotFound
	}
	return order, err
}

func (r *OrderRepository) GetOrderByNumber(ctx context.Context, orderNumber string) (domain.Order, error) {
	var order domain.Order
	err := r.pool.QueryRow(ctx, `
		SELECT id, order_number, customer_id, customer_name, customer_dni, customer_email,
		       customer_phone, delivery_type, shipping_address, customer_notes,
		       payment_method, status, total_cents, transfer_sender_name, receipt_url,
		       receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
		FROM orders
		WHERE order_number = $1
	`, orderNumber).Scan(
		&order.ID, &order.OrderNumber, &order.CustomerID, &order.CustomerName,
		&order.CustomerDNI, &order.CustomerEmail, &order.CustomerPhone,
		&order.DeliveryType, &order.ShippingAddress, &order.CustomerNotes,
		&order.PaymentMethod, &order.Status, &order.TotalCents,
		&order.TransferSenderName, &order.ReceiptURL, &order.ReceiptUploadedAt,
		&order.PaidAt, &order.AdminNotes, &order.CreatedAt, &order.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, ErrNotFound
	}
	if err != nil {
		return domain.Order{}, err
	}

	items, err := r.fetchOrderItems(ctx, []string{order.ID})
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

	itemsByOrder, err := r.fetchOrderItems(ctx, orderIDs)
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
		SELECT id, order_number, customer_id, customer_name, customer_dni, customer_email,
		       customer_phone, delivery_type, shipping_address, customer_notes,
		       payment_method, status, total_cents, transfer_sender_name, receipt_url,
		       receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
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
			&o.ID, &o.OrderNumber, &o.CustomerID, &o.CustomerName,
			&o.CustomerDNI, &o.CustomerEmail, &o.CustomerPhone,
			&o.DeliveryType, &o.ShippingAddress, &o.CustomerNotes,
			&o.PaymentMethod, &o.Status, &o.TotalCents,
			&o.TransferSenderName, &o.ReceiptURL, &o.ReceiptUploadedAt,
			&o.PaidAt, &o.AdminNotes, &o.CreatedAt, &o.UpdatedAt,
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

	itemsByOrder, err := r.fetchOrderItems(ctx, orderIDs)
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
	err = tx.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&currentStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, ErrNotFound
	}
	if err != nil {
		return domain.Order{}, err
	}

	if currentStatus == domain.OrderStatusCancelled && nextStatus != domain.OrderStatusCancelled {
		return domain.Order{}, ErrInvalidTransition
	}

	// Atomically restore stock when transitioning into cancelled for the first time.
	if nextStatus == domain.OrderStatusCancelled && currentStatus != domain.OrderStatusCancelled {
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
		    admin_notes = CASE WHEN $2 <> '' THEN $2 ELSE admin_notes END,
		    paid_at = CASE WHEN $1::text = 'paid' AND paid_at IS NULL THEN NOW() ELSE paid_at END,
		    updated_at = NOW()
		WHERE id = $3
		RETURNING id, order_number, customer_id, customer_name, customer_dni, customer_email,
		          customer_phone, delivery_type, shipping_address, customer_notes,
		          payment_method, status, total_cents, transfer_sender_name, receipt_url,
		          receipt_uploaded_at, paid_at, admin_notes, created_at, updated_at
	`, string(nextStatus), strings.TrimSpace(adminNotes), orderID).Scan(
		&order.ID, &order.OrderNumber, &order.CustomerID, &order.CustomerName,
		&order.CustomerDNI, &order.CustomerEmail, &order.CustomerPhone,
		&order.DeliveryType, &order.ShippingAddress, &order.CustomerNotes,
		&order.PaymentMethod, &order.Status, &order.TotalCents,
		&order.TransferSenderName, &order.ReceiptURL, &order.ReceiptUploadedAt,
		&order.PaidAt, &order.AdminNotes, &order.CreatedAt, &order.UpdatedAt,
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
		          bank_cbu_cvu, bank_alias, transfer_instructions, updated_at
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
		&updated.TransferInstructions, &updated.UpdatedAt,
	)
	return updated, err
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

func (r *OrderRepository) fetchOrderItems(ctx context.Context, orderIDs []string) (map[string][]domain.OrderItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, order_id, variant_id, product_name_snapshot, variant_attributes_snapshot,
		       unit_price_cents_snapshot, quantity, subtotal_cents
		FROM order_items
		WHERE order_id = ANY($1)
	`, orderIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	grouped := make(map[string][]domain.OrderItem)
	for rows.Next() {
		var item domain.OrderItem
		if err := rows.Scan(
			&item.ID, &item.OrderID, &item.VariantID, &item.ProductNameSnapshot,
			&item.VariantAttributesSnapshot, &item.UnitPriceCentsSnapshot,
			&item.Quantity, &item.SubtotalCents,
		); err != nil {
			return nil, err
		}
		grouped[item.OrderID] = append(grouped[item.OrderID], item)
	}
	return grouped, rows.Err()
}


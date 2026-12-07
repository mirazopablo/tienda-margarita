package domain

import (
	"encoding/json"
	"time"
)

// OrderStatus represents the lifecycle state of an order.
type OrderStatus string

const (
	OrderStatusPendingTransfer OrderStatus = "pending_transfer"
	OrderStatusReceiptUploaded OrderStatus = "receipt_uploaded"
	OrderStatusPaid            OrderStatus = "paid"
	OrderStatusPreparing       OrderStatus = "preparing"
	OrderStatusShipped         OrderStatus = "shipped"
	OrderStatusReadyForPickup  OrderStatus = "ready_for_pickup"
	OrderStatusCancelled       OrderStatus = "cancelled"
)

// DeliveryType defines how the customer receives the order.
type DeliveryType string

const (
	DeliveryPickup   DeliveryType = "pickup"
	DeliveryShipping DeliveryType = "shipping"
)

// User role constants.
const (
	RoleAdmin  = "admin"
	RoleStaff  = "staff"
	RoleClient = "client"
)

// User represents a backoffice operator (admin/staff) or a passwordless client buyer.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	DNI          *string   `json:"dni,omitempty"`
	Phone        string    `json:"phone"`
	Address      string    `json:"address"`
	Role         string    `json:"role"`
	PasswordHash *string   `json:"-"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
}

// RefreshToken represents a persisted rotating refresh token record.
type RefreshToken struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	TokenHash  string     `json:"-"`
	FamilyID   string     `json:"family_id"`
	DeviceInfo string     `json:"device_info"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	ReplacedBy *string    `json:"replaced_by,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// StoreSettings holds operational details editable from the admin panel.
type StoreSettings struct {
	StoreName            string    `json:"store_name"`
	WhatsAppNumber       string    `json:"whatsapp_number"`
	BankName             string    `json:"bank_name"`
	BankAccountHolder    string    `json:"bank_account_holder"`
	BankCBUCVU           string    `json:"bank_cbu_cvu"`
	BankAlias            string    `json:"bank_alias"`
	TransferInstructions string    `json:"transfer_instructions"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// Category represents a product category (optionally nested).
type Category struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	ParentID  *string   `json:"parent_id,omitempty"`
	SortOrder int       `json:"sort_order"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// Product represents a conceptual catalog item.
type Product struct {
	ID          string           `json:"id"`
	CategoryID  *string          `json:"category_id,omitempty"`
	Name        string           `json:"name"`
	Slug        string           `json:"slug"`
	Description string           `json:"description"`
	IsActive    bool             `json:"is_active"`
	Variants    []ProductVariant `json:"variants,omitempty"`
	Images      []ProductImage   `json:"images,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

// ProductVariant represents a purchasable SKU with dynamic attributes.
type ProductVariant struct {
	ID         string          `json:"id"`
	ProductID  string          `json:"product_id"`
	SKU        string          `json:"sku"`
	PriceCents int64           `json:"price_cents"`
	Stock      int             `json:"stock"`
	Attributes json.RawMessage `json:"attributes"`
	IsActive   bool            `json:"is_active"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

// ProductImage represents an image linked to a product or specific variant.
type ProductImage struct {
	ID        string  `json:"id"`
	ProductID string  `json:"product_id"`
	VariantID *string `json:"variant_id,omitempty"`
	URL       string  `json:"url"`
	AltText   string  `json:"alt_text"`
	SortOrder int     `json:"sort_order"`
}

// Order represents a customer purchase.
type Order struct {
	ID                 string       `json:"id"`
	OrderNumber        string       `json:"order_number"`
	CustomerID         *string      `json:"customer_id,omitempty"`
	CustomerName       string       `json:"customer_name"`
	CustomerDNI        string       `json:"customer_dni,omitempty"`
	CustomerEmail      string       `json:"customer_email"`
	CustomerPhone      string       `json:"customer_phone"`
	DeliveryType       DeliveryType `json:"delivery_type"`
	ShippingAddress    string       `json:"shipping_address,omitempty"`
	CustomerNotes      string       `json:"customer_notes,omitempty"`
	PaymentMethod      string       `json:"payment_method"`
	Status             OrderStatus  `json:"status"`
	TotalCents         int64        `json:"total_cents"`
	TransferSenderName string       `json:"transfer_sender_name,omitempty"`
	ReceiptURL         string       `json:"receipt_url,omitempty"`
	ReceiptUploadedAt  *time.Time   `json:"receipt_uploaded_at,omitempty"`
	PaidAt             *time.Time   `json:"paid_at,omitempty"`
	AdminNotes         string       `json:"admin_notes,omitempty"`
	Items              []OrderItem  `json:"items,omitempty"`
	CreatedAt          time.Time    `json:"created_at"`
	UpdatedAt          time.Time    `json:"updated_at"`
}

// OrderItem stores an immutable snapshot of a purchased variant.
type OrderItem struct {
	ID                        string          `json:"id"`
	OrderID                   string          `json:"order_id"`
	VariantID                 *string         `json:"variant_id,omitempty"`
	ProductNameSnapshot       string          `json:"product_name_snapshot"`
	VariantAttributesSnapshot json.RawMessage `json:"variant_attributes_snapshot"`
	UnitPriceCentsSnapshot    int64           `json:"unit_price_cents_snapshot"`
	Quantity                  int             `json:"quantity"`
	SubtotalCents             int64           `json:"subtotal_cents"`
}

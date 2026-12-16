package domain

import (
	"encoding/json"
	"time"
)

// OrderStatus represents the lifecycle state of an order.
type OrderStatus string

const (
	OrderStatusPendingTransfer   OrderStatus = "pending_transfer"
	OrderStatusReceiptUploaded   OrderStatus = "receipt_uploaded"
	OrderStatusFairPendingReview OrderStatus = "fair_pending_review"
	OrderStatusPaid              OrderStatus = "paid"
	OrderStatusPreparing         OrderStatus = "preparing"
	OrderStatusShipped           OrderStatus = "shipped"
	OrderStatusReadyForPickup    OrderStatus = "ready_for_pickup"
	OrderStatusCancelled         OrderStatus = "cancelled"
)

// IsEligibleForReview returns true when the order status confirms a paid/completed purchase.
func (s OrderStatus) IsEligibleForReview() bool {
	switch s {
	case OrderStatusPaid, OrderStatusPreparing, OrderStatusReadyForPickup, OrderStatusShipped:
		return true
	default:
		return false
	}
}

// OrderChannel identifies where an order originated.
const (
	OrderChannelWeb         = "web"
	OrderChannelPOS         = "pos"
	OrderChannelFairOffline = "fair_offline"
	OrderChannelDM          = "dm"
)

// PaymentMethod constants.
const (
	PaymentBankTransfer = "bank_transfer"
	PaymentCash         = "cash"
	PaymentTransfer     = "transfer"
	PaymentMP           = "mp"
	PaymentCard         = "card"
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
	StoreName            string     `json:"store_name"`
	WhatsAppNumber       string     `json:"whatsapp_number"`
	BankName             string     `json:"bank_name"`
	BankAccountHolder    string     `json:"bank_account_holder"`
	BankCBUCVU           string     `json:"bank_cbu_cvu"`
	BankAlias            string     `json:"bank_alias"`
	TransferInstructions string     `json:"transfer_instructions"`
	FairModeActive       bool       `json:"fair_mode_active"`
	FairModeMessage      string     `json:"fair_mode_message"`
	FairModeUpdatedAt    *time.Time `json:"fair_mode_updated_at,omitempty"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// StoreBranding holds visual theming and public identity for client apps.
type StoreBranding struct {
	StoreName     string `json:"store_name"`
	LogoURL       string `json:"logo_url"`
	StorefrontURL string `json:"storefront_url"`
	Primary       string `json:"primary"`
	Secondary     string `json:"secondary"`
	Accent        string `json:"accent"`
	Background    string `json:"background"`
}

// StoreModules holds feature flags controlling active capabilities per store.
type StoreModules struct {
	Orders            bool `json:"orders"`
	Catalog           bool `json:"catalog"`
	MultiImages       bool `json:"multi_images"`
	BarcodeScanner    bool `json:"barcode_scanner"`
	WhatsAppNotify    bool `json:"whatsapp_notify"`
	OfflineFairMode   bool `json:"offline_fair_mode"`
	PosExpress        bool `json:"pos_express"`
	BulkPricing       bool `json:"bulk_pricing"`
	QRLabels          bool `json:"qr_labels"`
	PushNotifications bool `json:"push_notifications"`
	Reviews           bool `json:"reviews"`
}

// CatalogAttributeSchema defines a suggested dynamic attribute for a store's business type.
type CatalogAttributeSchema struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

// CatalogSchema defines the business vertical and suggested product attributes.
type CatalogSchema struct {
	BusinessType string                   `json:"business_type"`
	Attributes   []CatalogAttributeSchema `json:"attributes"`
}

// StoreBootstrap is the public startup payload consumed by mobile and client apps.
type StoreBootstrap struct {
	Branding            StoreBranding `json:"branding"`
	Modules             StoreModules  `json:"modules"`
	CatalogSchema       CatalogSchema `json:"catalog_schema"`
	NotificationChannel string        `json:"notification_channel"`
	Timezone            string        `json:"timezone"`
	FairModeActive      bool          `json:"fair_mode_active"`
	FairModeMessage     string        `json:"fair_mode_message"`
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
	Barcode    *string         `json:"barcode,omitempty"`
	PriceCents int64           `json:"price_cents"`
	CostCents  *int64          `json:"cost_cents,omitempty"`
	Stock      int             `json:"stock"`
	MinStock   int             `json:"min_stock"`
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
	IsPrimary bool    `json:"is_primary"`
}

// Order represents a customer purchase.
type Order struct {
	ID                 string       `json:"id"`
	OrderNumber        string       `json:"order_number"`
	IdempotencyKey     *string      `json:"idempotency_key,omitempty"`
	Channel            string       `json:"channel"`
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
	StockConflict      bool         `json:"stock_conflict"`
	StockDeducted      bool         `json:"stock_deducted"`
	OccurredAt         time.Time    `json:"occurred_at"`
	TransferSenderName string       `json:"transfer_sender_name,omitempty"`
	ReceiptURL         string       `json:"receipt_url,omitempty"`
	ReceiptUploadedAt  *time.Time   `json:"receipt_uploaded_at,omitempty"`
	PaidAt             *time.Time   `json:"paid_at,omitempty"`
	AdminNotes         string       `json:"admin_notes,omitempty"`
	Items              []OrderItem  `json:"items,omitempty"`
	CreatedAt          time.Time    `json:"created_at"`
	UpdatedAt          time.Time    `json:"updated_at"`
}

// DevicePushToken represents a registered mobile FCM token for a backoffice user.
type DevicePushToken struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Token     string    `json:"token"`
	Platform  string    `json:"platform"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// OrderItem stores an immutable snapshot of a purchased variant.
type OrderItem struct {
	ID                        string          `json:"id"`
	OrderID                   string          `json:"order_id"`
	VariantID                 *string         `json:"variant_id,omitempty"`
	ProductNameSnapshot       string          `json:"product_name_snapshot"`
	VariantAttributesSnapshot json.RawMessage `json:"variant_attributes_snapshot"`
	UnitPriceCentsSnapshot    int64           `json:"unit_price_cents_snapshot"`
	UnitCostCentsSnapshot     *int64          `json:"unit_cost_cents_snapshot,omitempty"`
	Quantity                  int             `json:"quantity"`
	SubtotalCents             int64           `json:"subtotal_cents"`
}

// Review represents a verified store-level (ProductID == nil) or product-level review.
type Review struct {
	ID                string     `json:"id"`
	OrderID           string     `json:"order_id,omitempty"`
	OrderNumber       string     `json:"order_number,omitempty"`
	CustomerID        *string    `json:"customer_id,omitempty"`
	ProductID         *string    `json:"product_id,omitempty"`
	ProductName       string     `json:"product_name,omitempty"`
	Rating            int        `json:"rating"`
	Comment           string     `json:"comment"`
	AuthorDisplayName string     `json:"author_display_name"`
	StoreReply        string     `json:"store_reply,omitempty"`
	StoreRepliedAt    *time.Time `json:"store_replied_at,omitempty"`
	IsHidden          bool       `json:"is_hidden,omitempty"`
	VerifiedPurchase  bool       `json:"verified_purchase"`
	CreatedAt         time.Time  `json:"created_at"`
}

// ReviewSummary holds aggregate rating statistics for the store or a single product.
type ReviewSummary struct {
	AverageRating float64        `json:"average_rating"`
	TotalCount    int            `json:"total_count"`
	Distribution  map[string]int `json:"distribution"`
}

// ReviewInviteItem describes a purchased product eligible for review inside an order invite.
type ReviewInviteItem struct {
	ProductID       string `json:"product_id"`
	ProductName     string `json:"product_name"`
	ImageURL        string `json:"image_url,omitempty"`
	AlreadyReviewed bool   `json:"already_reviewed"`
}

// ReviewInviteContext is the public payload returned when opening a review magic link.
type ReviewInviteContext struct {
	OrderNumber          string             `json:"order_number"`
	StoreName            string             `json:"store_name"`
	SuggestedDisplayName string             `json:"suggested_display_name"`
	StoreReviewSubmitted bool               `json:"store_review_submitted"`
	ExpiresAt            time.Time          `json:"expires_at"`
	Items                []ReviewInviteItem `json:"items"`
}

export type OrderStatus =
  | "pending_transfer"
  | "receipt_uploaded"
  | "fair_pending_review"
  | "on_account"
  | "paid"
  | "preparing"
  | "shipped"
  | "ready_for_pickup"
  | "cancelled";

export type DeliveryType = "pickup" | "shipping";

export interface StoreSettings {
  store_name: string;
  whatsapp_number: string;
  bank_name: string;
  bank_account_holder: string;
  bank_cbu_cvu: string;
  bank_alias: string;
  transfer_instructions: string;
  fair_mode_active?: boolean;
  fair_mode_message?: string;
  updated_at: string;
}

export interface StoreBranding {
  store_name: string;
  logo_url: string;
  storefront_url: string;
  primary: string;
  secondary: string;
  accent: string;
  background: string;
}

export interface StoreBootstrap {
  branding: StoreBranding;
  modules: Record<string, boolean>;
  catalog_schema: {
    business_type: string;
    attributes: { key: string; label: string; type: string; required: boolean }[];
  };
  notification_channel: string;
  timezone: string;
  fair_mode_active: boolean;
  fair_mode_message: string;
}

export interface Category {
  id: string;
  name: string;
  slug: string;
  parent_id?: string | null;
  sort_order: number;
  is_active: boolean;
  created_at: string;
}

export interface ProductVariant {
  id: string;
  product_id: string;
  sku: string;
  barcode?: string | null;
  price_cents: number;
  list_price_cents?: number | null;
  cost_cents?: number | null;
  stock: number;
  min_stock?: number;
  attributes: Record<string, string>;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface VariantLookupResult {
  product: Product;
  variant: ProductVariant;
  primary_image_url: string;
}

export interface ProductImage {
  id: string;
  product_id: string;
  variant_id?: string | null;
  url: string;
  alt_text: string;
  sort_order: number;
  is_primary?: boolean;
}

export interface Product {
  id: string;
  category_id?: string | null;
  name: string;
  slug: string;
  description: string;
  is_active: boolean;
  variants?: ProductVariant[];
  images?: ProductImage[];
  created_at: string;
  updated_at: string;
}

export interface OrderItem {
  id: string;
  order_id: string;
  variant_id?: string | null;
  product_name_snapshot: string;
  variant_attributes_snapshot: Record<string, string>;
  original_unit_price_cents_snapshot?: number | null;
  unit_price_cents_snapshot: number;
  unit_cost_cents_snapshot?: number | null;
  discount_reason?: string;
  quantity: number;
  subtotal_cents: number;
}

export interface Order {
  id: string;
  order_number: string;
  customer_id?: string | null;
  customer_name: string;
  customer_dni?: string;
  customer_email: string;
  customer_phone: string;
  delivery_type: DeliveryType;
  shipping_address?: string;
  customer_notes?: string;
  payment_method:
    | "bank_transfer"
    | "cash"
    | "transfer"
    | "mp"
    | "card"
    | "current_account";
  status: OrderStatus;
  subtotal_cents?: number;
  discount_cents?: number;
  total_cents: number;
  promotion_id?: string | null;
  coupon_code?: string;
  transfer_sender_name?: string;
  receipt_url?: string;
  receipt_uploaded_at?: string | null;
  paid_at?: string | null;
  admin_notes?: string;
  items?: OrderItem[];
  created_at: string;
  updated_at: string;
}

export interface CreateOrderPayload {
  customer_name: string;
  customer_dni: string;
  customer_email: string;
  customer_phone: string;
  delivery_type: DeliveryType;
  shipping_address: string;
  customer_notes: string;
  coupon_code?: string;
  items: { variant_id: string; quantity: number }[];
}

export interface AdminUser {
  id: string;
  email: string;
  name?: string;
  role: string;
}

export interface Review {
  id: string;
  order_id?: string;
  order_number?: string;
  product_id?: string | null;
  product_name?: string;
  rating: number;
  comment: string;
  author_display_name: string;
  store_reply?: string;
  store_replied_at?: string | null;
  is_hidden?: boolean;
  verified_purchase: boolean;
  created_at: string;
}

export interface ReviewSummary {
  average_rating: number;
  total_count: number;
  distribution: Record<string, number>;
}

export interface PublicReviewsResponse {
  items: Review[];
  total: number;
  page: number;
  limit: number;
  has_more: boolean;
  summary: ReviewSummary;
}

export interface ReviewInviteItem {
  product_id: string;
  product_name: string;
  image_url?: string;
  already_reviewed: boolean;
}

export interface ReviewInviteContext {
  order_number: string;
  store_name: string;
  suggested_display_name: string;
  store_review_submitted: boolean;
  expires_at: string;
  items: ReviewInviteItem[];
}

export interface SubmitReviewsPayload {
  author_display_name?: string;
  store_review?: {
    rating: number;
    comment: string;
  };
  product_reviews?: {
    product_id: string;
    rating: number;
    comment: string;
  }[];
}

export interface SubmitReviewsResult {
  order_number: string;
  author_display_name: string;
  reviews: Review[];
}

export interface ReviewInviteLinkResponse {
  token: string;
  review_url: string;
  whatsapp_url?: string;
  expires_at: string;
}

export type CurrentAccountPricingTier = "list" | "cash" | "custom";
export type CurrentAccountPaymentMethod = "cash" | "transfer" | "mp" | "card";

export interface CurrentAccount {
  id: string;
  customer_id?: string | null;
  full_name: string;
  phone: string;
  dni?: string;
  notes?: string;
  is_active: boolean;
  balance_cents: number;
  open_entries_count: number;
  overdue_installments_count: number;
  next_due_date?: string | null;
  created_at: string;
  updated_at: string;
}

export interface CurrentAccountInstallment {
  id: string;
  entry_id: string;
  installment_number: number;
  amount_cents: number;
  paid_cents: number;
  remaining_cents: number;
  due_date: string;
  status: "pending" | "partial" | "paid" | "cancelled";
  is_overdue: boolean;
  paid_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface CurrentAccountPayment {
  id: string;
  account_id: string;
  entry_id: string;
  installment_id?: string | null;
  amount_cents: number;
  payment_method: CurrentAccountPaymentMethod;
  receipt_url?: string;
  notes?: string;
  recorded_by?: string | null;
  paid_at: string;
  created_at: string;
}

export interface CurrentAccountEntry {
  id: string;
  account_id: string;
  order_id: string;
  order_number: string;
  pricing_tier: CurrentAccountPricingTier;
  total_cents: number;
  paid_cents: number;
  remaining_cents: number;
  installments_count: number;
  status: "open" | "paid" | "cancelled";
  notes?: string;
  created_by?: string | null;
  items?: OrderItem[];
  installments?: CurrentAccountInstallment[];
  payments?: CurrentAccountPayment[];
  created_at: string;
  updated_at: string;
}

export interface CurrentAccountDetail {
  account: CurrentAccount;
  entries: CurrentAccountEntry[];
  payments: CurrentAccountPayment[];
}

export interface CurrentAccountReminderItem {
  account_id: string;
  account_name: string;
  account_phone: string;
  entry_id: string;
  order_number: string;
  installment_id: string;
  installment_number: number;
  installments_count: number;
  amount_cents: number;
  paid_cents: number;
  remaining_cents: number;
  due_date: string;
  days_delta: number;
  bucket: "overdue" | "due_today" | "upcoming";
  whatsapp_url?: string;
}

export interface CurrentAccountReminderSummary {
  reference_date: string;
  timezone: string;
  overdue_count: number;
  overdue_cents: number;
  due_today_count: number;
  due_today_cents: number;
  due_tomorrow_count: number;
  due_tomorrow_cents: number;
  upcoming_count: number;
  upcoming_cents: number;
  items: CurrentAccountReminderItem[];
}

export type PromoType = "percentage" | "fixed_amount" | "buy_x_get_y";
export type PromoScopeType = "store" | "category" | "product" | "variant";
export type PromoChannelScope = "all" | "web_only" | "pos_only";

export interface Promotion {
  id: string;
  name: string;
  description?: string;
  promo_type: PromoType;
  scope_type: PromoScopeType;
  target_id?: string | null;
  target_ids: string[];
  target_names?: string[];
  channel_scope: PromoChannelScope;
  code?: string | null;
  discount_percent?: number | null;
  discount_cents?: number | null;
  buy_qty?: number | null;
  pay_qty?: number | null;
  min_order_cents: number;
  max_uses?: number | null;
  uses_count: number;
  one_per_customer: boolean;
  starts_at?: string | null;
  ends_at?: string | null;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface PromotionTargetProduct {
  id: string;
  name: string;
  slug: string;
}

export interface PublicCouponLookupResult {
  promotion: Promotion;
  coupon_code: string;
  eligible_products: PromotionTargetProduct[];
}

export interface PromotionPreviewResult {
  subtotal_cents: number;
  discount_cents: number;
  total_cents: number;
  applied_promotion?: Promotion | null;
  coupon_code?: string;
  eligible_products?: PromotionTargetProduct[];
}

export interface CatalogSyncItem {
  product_id: string;
  product_name: string;
  product_is_active: boolean;
  variant_id: string;
  sku: string;
  barcode?: string | null;
  price_cents: number;
  list_price_cents?: number | null;
  stock: number;
  min_stock: number;
  attributes: Record<string, string>;
  image_url?: string | null;
  is_active: boolean;
  updated_at: string;
}

export interface CatalogSyncResponse {
  items: CatalogSyncItem[];
  deleted_variant_ids?: string[];
  deleted_product_ids?: string[];
  incremental: boolean;
  server_time: string;
}

export type ExpressOrderChannel = "pos" | "fair_offline" | "dm";
export type ExpressPaymentMethod = "cash" | "transfer" | "mp" | "card";

export interface CreateExpressOrderPayload {
  idempotency_key: string;
  occurred_at?: string;
  payment_method: ExpressPaymentMethod;
  channel: ExpressOrderChannel;
  notes?: string;
  items: {
    variant_id: string;
    quantity: number;
    unit_price_cents?: number;
  }[];
}

export function formatPriceCents(
  cents: number,
  locale = "es-AR",
  currency = "ARS",
): string {
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
  }).format(cents / 100);
}

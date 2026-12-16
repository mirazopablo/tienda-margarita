export type OrderStatus =
  | "pending_transfer"
  | "receipt_uploaded"
  | "fair_pending_review"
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
  price_cents: number;
  cost_cents?: number | null;
  stock: number;
  attributes: Record<string, string>;
  is_active: boolean;
  created_at: string;
  updated_at: string;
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
  unit_price_cents_snapshot: number;
  unit_cost_cents_snapshot?: number | null;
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
  payment_method: "bank_transfer";
  status: OrderStatus;
  total_cents: number;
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

import type {
  AdminUser,
  CatalogSyncResponse,
  Category,
  CreateExpressOrderPayload,
  CreateOrderPayload,
  CurrentAccount,
  CurrentAccountDetail,
  CurrentAccountEntry,
  CurrentAccountPayment,
  CurrentAccountPaymentMethod,
  CurrentAccountPricingTier,
  CurrentAccountReminderSummary,
  Order,
  OrderStatus,
  Product,
  ProductImage,
  ProductVariant,
  PromoChannelScope,
  PromoScopeType,
  PromoType,
  Promotion,
  PromotionPreviewResult,
  PublicCouponLookupResult,
  PublicReviewsResponse,
  Review,
  ReviewInviteContext,
  ReviewInviteLinkResponse,
  StoreBootstrap,
  StoreBranding,
  StoreSettings,
  SubmitReviewsPayload,
  SubmitReviewsResult,
  VariantLookupResult,
} from "@/types/store";

export const API_BASE_URL =
  process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

export function resolveAssetUrl(path: string): string {
  if (path.startsWith("http://") || path.startsWith("https://")) {
    return path;
  }
  return `${API_BASE_URL}${path}`;
}

export class ApiError extends Error {
  status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

export async function apiFetch<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const headers = new Headers(options.headers);
  const isFormData =
    typeof FormData !== "undefined" && options.body instanceof FormData;
  if (options.body && !isFormData && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...options,
    credentials: options.credentials ?? "include",
    headers,
  });

  if (!response.ok) {
    let message = `Request failed (${response.status})`;
    try {
      const data = (await response.json()) as { error?: string };
      if (data.error) {
        message = data.error;
      }
    } catch {
      // Keep default status message when body is not JSON.
    }
    throw new ApiError(response.status, message);
  }

  if (response.status === 204) {
    return undefined as T;
  }

  return (await response.json()) as T;
}

export function getHealth(): Promise<{ status: string }> {
  return apiFetch<{ status: string }>("/health", { cache: "no-store" });
}

export function getCategories(): Promise<Category[]> {
  return apiFetch<Category[]>("/api/v1/categories", { cache: "no-store" });
}

export function getProducts(): Promise<Product[]> {
  return apiFetch<Product[]>("/api/v1/products", { cache: "no-store" });
}

export function getStoreSettings(): Promise<StoreSettings> {
  return apiFetch<StoreSettings>("/api/v1/store/settings", {
    cache: "no-store",
  });
}

export function getStoreBootstrap(): Promise<StoreBootstrap> {
  return apiFetch<StoreBootstrap>("/api/v1/store/bootstrap", {
    cache: "no-store",
  });
}

export function createOrder(payload: CreateOrderPayload): Promise<Order> {
  return apiFetch<Order>("/api/v1/orders", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function uploadOrderReceipt(
  orderNumber: string,
  senderName: string,
  file: File,
): Promise<Order> {
  const form = new FormData();
  form.append("transfer_sender_name", senderName);
  form.append("receipt", file);
  return apiFetch<Order>(`/api/v1/orders/${orderNumber}/receipt`, {
    method: "POST",
    body: form,
  });
}

export function getPublicReviews(params?: {
  scope?: "store" | "product";
  productId?: string;
  page?: number;
  limit?: number;
}): Promise<PublicReviewsResponse> {
  const query = new URLSearchParams();
  query.set("scope", params?.scope ?? "store");
  if (params?.productId) {
    query.set("product_id", params.productId);
  }
  if (params?.page) {
    query.set("page", String(params.page));
  }
  if (params?.limit) {
    query.set("limit", String(params.limit));
  }
  return apiFetch<PublicReviewsResponse>(`/api/v1/reviews?${query.toString()}`, {
    cache: "no-store",
  });
}

export function getReviewInvite(token: string): Promise<ReviewInviteContext> {
  return apiFetch<ReviewInviteContext>(
    `/api/v1/reviews/invite/${encodeURIComponent(token)}`,
    { cache: "no-store" },
  );
}

export function submitInviteReviews(
  token: string,
  payload: SubmitReviewsPayload,
): Promise<SubmitReviewsResult> {
  return apiFetch<SubmitReviewsResult>(
    `/api/v1/reviews/invite/${encodeURIComponent(token)}`,
    {
      method: "POST",
      body: JSON.stringify(payload),
    },
  );
}

export function verifyOrderForReview(
  orderNumber: string,
  verification: string,
): Promise<ReviewInviteLinkResponse> {
  return apiFetch<ReviewInviteLinkResponse>("/api/v1/reviews/verify-order", {
    method: "POST",
    body: JSON.stringify({
      order_number: orderNumber,
      verification,
    }),
  });
}

export function adminCreateOrderReviewInvite(
  orderId: string,
): Promise<ReviewInviteLinkResponse> {
  return apiFetch<ReviewInviteLinkResponse>(
    `/api/v1/admin/orders/${orderId}/review-invite`,
    { method: "POST" },
  );
}

export function adminListReviews(params?: {
  scope?: "all" | "store" | "product";
  rating?: number;
  unreplied?: boolean;
  includeHidden?: boolean;
  page?: number;
  limit?: number;
}): Promise<PaginatedResponse<Review>> {
  const query = new URLSearchParams();
  if (params?.scope && params.scope !== "all") {
    query.set("scope", params.scope);
  }
  if (params?.rating) {
    query.set("rating", String(params.rating));
  }
  if (params?.unreplied) {
    query.set("unreplied", "true");
  }
  if (params?.includeHidden) {
    query.set("include_hidden", "true");
  }
  query.set("page", String(params?.page ?? 1));
  query.set("limit", String(params?.limit ?? 30));
  return apiFetch<PaginatedResponse<Review>>(
    `/api/v1/admin/reviews?${query.toString()}`,
    { cache: "no-store" },
  );
}

export function adminReplyToReview(
  reviewId: string,
  storeReply: string,
): Promise<Review> {
  return apiFetch<Review>(`/api/v1/admin/reviews/${reviewId}/reply`, {
    method: "PATCH",
    body: JSON.stringify({ store_reply: storeReply }),
  });
}

export function adminUpdateReviewVisibility(
  reviewId: string,
  isHidden: boolean,
): Promise<Review> {
  return apiFetch<Review>(`/api/v1/admin/reviews/${reviewId}/visibility`, {
    method: "PATCH",
    body: JSON.stringify({ is_hidden: isHidden }),
  });
}

export function adminLogin(
  email: string,
  password: string,
): Promise<{ token: string; user: AdminUser }> {
  return apiFetch<{ token: string; user: AdminUser }>(
    "/api/v1/admin/auth/login",
    {
      method: "POST",
      body: JSON.stringify({ email, password }),
    },
  );
}

export function adminLogout(): Promise<void> {
  return apiFetch<void>("/api/v1/admin/auth/logout", { method: "POST" });
}

export function adminGetMe(): Promise<AdminUser> {
  return apiFetch<AdminUser>("/api/v1/admin/auth/me", { cache: "no-store" });
}

interface PaginatedResponse<T> {
  items: T[];
  total: number;
  page: number;
  limit: number;
  has_more: boolean;
}

export async function adminListOrders(status = "all"): Promise<Order[]> {
  const params = new URLSearchParams({ limit: "100" });
  if (status && status !== "all") {
    params.set("status", status);
  }
  const res = await apiFetch<PaginatedResponse<Order>>(
    `/api/v1/admin/orders?${params.toString()}`,
    { cache: "no-store" },
  );
  return res.items;
}

export function adminUpdateOrderStatus(
  orderId: string,
  status: OrderStatus,
  adminNotes = "",
): Promise<Order> {
  return apiFetch<Order>(`/api/v1/admin/orders/${orderId}/status`, {
    method: "PATCH",
    body: JSON.stringify({ status, admin_notes: adminNotes }),
  });
}

export function adminUpdateStoreSettings(
  settings: Omit<StoreSettings, "updated_at">,
): Promise<StoreSettings> {
  return apiFetch<StoreSettings>("/api/v1/admin/store/settings", {
    method: "PUT",
    body: JSON.stringify(settings),
  });
}

export function adminUpdateFairMode(
  fairModeActive: boolean,
  fairModeMessage: string,
): Promise<StoreSettings> {
  return apiFetch<StoreSettings>("/api/v1/admin/store/fair-mode", {
    method: "PATCH",
    body: JSON.stringify({
      fair_mode_active: fairModeActive,
      fair_mode_message: fairModeMessage,
    }),
  });
}

export function adminUpdateStoreBranding(
  branding: StoreBranding,
): Promise<StoreBootstrap> {
  return apiFetch<StoreBootstrap>("/api/v1/admin/store/branding", {
    method: "PUT",
    body: JSON.stringify(branding),
  });
}

export function adminListCategories(): Promise<Category[]> {
  return apiFetch<Category[]>("/api/v1/admin/categories", {
    cache: "no-store",
  });
}

export function adminCreateCategory(
  name: string,
  sortOrder = 0,
): Promise<Category> {
  return apiFetch<Category>("/api/v1/admin/categories", {
    method: "POST",
    body: JSON.stringify({ name, sort_order: sortOrder }),
  });
}

export function adminDeleteCategory(id: string): Promise<void> {
  return apiFetch<void>(`/api/v1/admin/categories/${id}`, {
    method: "DELETE",
  });
}

export async function adminListProducts(): Promise<Product[]> {
  const res = await apiFetch<PaginatedResponse<Product>>(
    "/api/v1/admin/products?limit=100",
    { cache: "no-store" },
  );
  return res.items;
}

export function adminSyncCatalog(
  updatedSince?: string,
): Promise<CatalogSyncResponse> {
  const params = new URLSearchParams();
  if (updatedSince) {
    params.set("updated_since", updatedSince);
  }
  const qs = params.toString();
  return apiFetch<CatalogSyncResponse>(
    `/api/v1/admin/catalog/sync${qs ? `?${qs}` : ""}`,
    { cache: "no-store" },
  );
}

export function adminCreateExpressOrder(
  payload: CreateExpressOrderPayload,
): Promise<Order> {
  return apiFetch<Order>("/api/v1/admin/orders/express", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export interface AdminCreateProductPayload {
  category_id: string | null;
  name: string;
  description: string;
  sku: string;
  barcode?: string | null;
  price_cents: number;
  list_price_cents?: number | null;
  cost_cents?: number | null;
  stock: number;
  attributes: Record<string, string>;
  image_url: string;
}

export function adminCreateProduct(
  payload: AdminCreateProductPayload,
): Promise<Product> {
  return apiFetch<Product>("/api/v1/admin/products", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function adminUpdateProduct(
  id: string,
  payload: {
    category_id: string | null;
    name: string;
    description: string;
    is_active: boolean;
  },
): Promise<Product> {
  return apiFetch<Product>(`/api/v1/admin/products/${id}`, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export function adminDeleteProduct(id: string): Promise<void> {
  return apiFetch<void>(`/api/v1/admin/products/${id}`, {
    method: "DELETE",
  });
}

export function adminUpdateVariant(
  variantId: string,
  payload: {
    sku?: string;
    price_cents: number;
    list_price_cents?: number | null;
    cost_cents?: number | null;
    stock: number;
    min_stock?: number;
    is_active: boolean;
    barcode?: string | null;
    attributes?: Record<string, string>;
  },
): Promise<ProductVariant> {
  return apiFetch<ProductVariant>(`/api/v1/admin/variants/${variantId}`, {
    method: "PATCH",
    body: JSON.stringify(payload),
  });
}

export function adminAddVariant(
  productId: string,
  payload: {
    sku: string;
    barcode?: string | null;
    price_cents: number;
    list_price_cents?: number | null;
    cost_cents?: number | null;
    stock: number;
    attributes: Record<string, string>;
    image_url?: string;
  },
): Promise<ProductVariant> {
  return apiFetch<ProductVariant>(
    `/api/v1/admin/products/${productId}/variants`,
    {
      method: "POST",
      body: JSON.stringify(payload),
    },
  );
}

export function adminDeleteVariant(variantId: string): Promise<void> {
  return apiFetch<void>(`/api/v1/admin/variants/${variantId}`, {
    method: "DELETE",
  });
}

export function adminGetVariantByCode(
  code: string,
): Promise<VariantLookupResult> {
  return apiFetch<VariantLookupResult>(
    `/api/v1/admin/variants/by-code/${encodeURIComponent(code.trim())}`,
    { cache: "no-store" },
  );
}

export function adminUploadImage(file: File): Promise<{ url: string }> {
  const form = new FormData();
  form.append("file", file);
  return apiFetch<{ url: string }>("/api/v1/admin/uploads", {
    method: "POST",
    body: form,
  });
}

export function adminAttachProductImage(
  productId: string,
  url: string,
  altText: string,
): Promise<unknown> {
  return apiFetch(`/api/v1/admin/products/${productId}/images`, {
    method: "POST",
    body: JSON.stringify({ url, alt_text: altText }),
  });
}

export function adminAttachProductImages(
  productId: string,
  images: {
    variant_id?: string | null;
    url: string;
    alt_text: string;
    sort_order?: number;
    is_primary?: boolean;
  }[],
): Promise<ProductImage[]> {
  return apiFetch<ProductImage[]>(
    `/api/v1/admin/products/${productId}/images`,
    {
      method: "POST",
      body: JSON.stringify({ images }),
    },
  );
}

export function adminUpdateProductImage(
  productId: string,
  imageId: string,
  payload: {
    variant_id?: string | null;
    alt_text?: string;
    sort_order?: number;
    is_primary?: boolean;
  },
): Promise<ProductImage> {
  return apiFetch<ProductImage>(
    `/api/v1/admin/products/${productId}/images/${imageId}`,
    {
      method: "PATCH",
      body: JSON.stringify(payload),
    },
  );
}

export function adminDeleteProductImage(
  productId: string,
  imageId: string,
): Promise<void> {
  return apiFetch<void>(
    `/api/v1/admin/products/${productId}/images/${imageId}`,
    {
      method: "DELETE",
    },
  );
}

export function adminUpdateBootstrapConfig(payload: {
  modules: Record<string, boolean>;
  catalog_schema: StoreBootstrap["catalog_schema"];
  notification_channel: string;
  timezone: string;
}): Promise<StoreBootstrap> {
  return apiFetch<StoreBootstrap>("/api/v1/admin/store/bootstrap-config", {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export function adminListCurrentAccounts(params?: {
  q?: string;
  filter?: "all" | "with_debt" | "overdue" | "due_today";
  includeInactive?: boolean;
  page?: number;
  limit?: number;
}): Promise<PaginatedResponse<CurrentAccount>> {
  const query = new URLSearchParams();
  if (params?.q?.trim()) query.set("q", params.q.trim());
  if (params?.filter && params.filter !== "all") query.set("filter", params.filter);
  if (params?.includeInactive) query.set("include_inactive", "true");
  query.set("page", String(params?.page ?? 1));
  query.set("limit", String(params?.limit ?? 50));
  return apiFetch<PaginatedResponse<CurrentAccount>>(
    `/api/v1/admin/current-accounts?${query.toString()}`,
    { cache: "no-store" },
  );
}

export function adminCreateCurrentAccount(payload: {
  full_name: string;
  phone: string;
  dni?: string;
  notes?: string;
}): Promise<CurrentAccount> {
  return apiFetch<CurrentAccount>("/api/v1/admin/current-accounts", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function adminUpdateCurrentAccount(
  accountId: string,
  payload: {
    full_name?: string;
    phone?: string;
    dni?: string;
    notes?: string;
    is_active?: boolean;
  },
): Promise<CurrentAccount> {
  return apiFetch<CurrentAccount>(`/api/v1/admin/current-accounts/${accountId}`, {
    method: "PATCH",
    body: JSON.stringify(payload),
  });
}

export function adminGetCurrentAccountDetail(
  accountId: string,
): Promise<CurrentAccountDetail> {
  return apiFetch<CurrentAccountDetail>(
    `/api/v1/admin/current-accounts/${accountId}`,
    { cache: "no-store" },
  );
}

export function adminCreateCurrentAccountSale(
  accountId: string,
  payload: {
    idempotency_key?: string;
    channel?: "pos" | "fair_offline" | "dm";
    pricing_tier: CurrentAccountPricingTier;
    installments_count: number;
    due_in_days?: number;
    first_due_date?: string;
    interval_days?: number;
    down_payment_cents?: number;
    down_payment_method?: CurrentAccountPaymentMethod;
    down_payment_receipt_url?: string;
    down_payment_notes?: string;
    notes?: string;
    items: {
      variant_id: string;
      quantity: number;
      unit_price_cents?: number;
      discount_reason?: string;
    }[];
  },
): Promise<CurrentAccountEntry> {
  return apiFetch<CurrentAccountEntry>(
    `/api/v1/admin/current-accounts/${accountId}/sales`,
    {
      method: "POST",
      body: JSON.stringify(payload),
    },
  );
}

export function adminRecordCurrentAccountPayment(
  accountId: string,
  payload: {
    entry_id: string;
    installment_id?: string | null;
    amount_cents: number;
    payment_method: CurrentAccountPaymentMethod;
    receipt_url?: string;
    notes?: string;
  },
): Promise<{ payment: CurrentAccountPayment; entry: CurrentAccountEntry }> {
  return apiFetch<{ payment: CurrentAccountPayment; entry: CurrentAccountEntry }>(
    `/api/v1/admin/current-accounts/${accountId}/payments`,
    {
      method: "POST",
      body: JSON.stringify(payload),
    },
  );
}

export function adminCancelCurrentAccountEntry(
  entryId: string,
): Promise<CurrentAccountEntry> {
  return apiFetch<CurrentAccountEntry>(
    `/api/v1/admin/current-accounts/entries/${entryId}/cancel`,
    { method: "POST" },
  );
}

export function adminGetCurrentAccountReminders(
  days = 7,
): Promise<CurrentAccountReminderSummary> {
  return apiFetch<CurrentAccountReminderSummary>(
    `/api/v1/admin/current-accounts/reminders/upcoming?days=${days}`,
    { cache: "no-store" },
  );
}

export function getActivePublicPromotions(): Promise<Promotion[]> {
  return apiFetch<Promotion[]>("/api/v1/promotions/active", {
    cache: "no-store",
  });
}

export function lookupPublicCoupon(
  code: string,
): Promise<PublicCouponLookupResult> {
  const params = new URLSearchParams({ code: code.trim() });
  return apiFetch<PublicCouponLookupResult>(
    `/api/v1/promotions/coupon?${params.toString()}`,
    { cache: "no-store" },
  );
}

export function previewPromotions(payload: {
  items: { variant_id: string; quantity: number }[];
  coupon_code?: string;
}): Promise<PromotionPreviewResult> {
  return apiFetch<PromotionPreviewResult>("/api/v1/promotions/preview", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export interface UpsertPromotionPayload {
  name: string;
  description?: string;
  promo_type: PromoType;
  scope_type: PromoScopeType;
  target_id?: string | null;
  target_ids?: string[];
  channel_scope: PromoChannelScope;
  code?: string | null;
  discount_percent?: number | null;
  discount_cents?: number | null;
  buy_qty?: number | null;
  pay_qty?: number | null;
  min_order_cents: number;
  max_uses?: number | null;
  one_per_customer?: boolean;
  starts_at?: string | null;
  ends_at?: string | null;
  is_active: boolean;
}

export function adminListPromotions(): Promise<Promotion[]> {
  return apiFetch<Promotion[]>("/api/v1/admin/promotions", {
    cache: "no-store",
  });
}

export function adminCreatePromotion(
  payload: UpsertPromotionPayload,
): Promise<Promotion> {
  return apiFetch<Promotion>("/api/v1/admin/promotions", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function adminUpdatePromotion(
  id: string,
  payload: UpsertPromotionPayload,
): Promise<Promotion> {
  return apiFetch<Promotion>(`/api/v1/admin/promotions/${id}`, {
    method: "PATCH",
    body: JSON.stringify(payload),
  });
}

export function adminDeletePromotion(id: string): Promise<void> {
  return apiFetch<void>(`/api/v1/admin/promotions/${id}`, {
    method: "DELETE",
  });
}

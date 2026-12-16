import type {
  AdminUser,
  Category,
  CreateOrderPayload,
  Order,
  OrderStatus,
  Product,
  PublicReviewsResponse,
  Review,
  ReviewInviteContext,
  ReviewInviteLinkResponse,
  StoreBootstrap,
  StoreBranding,
  StoreSettings,
  SubmitReviewsPayload,
  SubmitReviewsResult,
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

export interface AdminCreateProductPayload {
  category_id: string | null;
  name: string;
  description: string;
  sku: string;
  price_cents: number;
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
    price_cents: number;
    cost_cents?: number | null;
    stock: number;
    is_active: boolean;
  },
): Promise<unknown> {
  return apiFetch(`/api/v1/admin/variants/${variantId}`, {
    method: "PATCH",
    body: JSON.stringify(payload),
  });
}

export function adminAddVariant(
  productId: string,
  payload: {
    sku: string;
    price_cents: number;
    cost_cents?: number | null;
    stock: number;
    attributes: Record<string, string>;
  },
): Promise<unknown> {
  return apiFetch(`/api/v1/admin/products/${productId}/variants`, {
    method: "POST",
    body: JSON.stringify(payload),
  });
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
    url: string;
    alt_text: string;
    sort_order?: number;
    is_primary?: boolean;
  }[],
): Promise<unknown> {
  return apiFetch(`/api/v1/admin/products/${productId}/images`, {
    method: "POST",
    body: JSON.stringify({ images }),
  });
}

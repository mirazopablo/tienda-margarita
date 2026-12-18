import { Suspense } from "react";
import { StorefrontShell } from "@/components/StorefrontShell";
import { storeConfig } from "@/config/store.config";
import { mockCategories, mockProducts } from "@/data/mock-catalog";
import {
  getActivePublicPromotions,
  getCategories,
  getProducts,
  getPublicReviews,
  getStoreBootstrap,
  getStoreSettings,
} from "@/services/api";
import type {
  Category,
  Product,
  Promotion,
  PublicReviewsResponse,
  StoreBranding,
  StoreSettings,
} from "@/types/store";

async function CatalogLoader() {
  if (storeConfig.useMockCatalog) {
    return (
      <StorefrontShell
        categories={mockCategories}
        products={mockProducts}
        storeSettings={null}
      />
    );
  }

  let categories: Category[] = [];
  let products: Product[] = [];
  let storeSettings: StoreSettings | null = null;
  let branding: StoreBranding | null = null;
  let initialReviews: PublicReviewsResponse | null = null;
  let activePromotions: Promotion[] = [];

  try {
    const [
      apiCategories,
      apiProducts,
      apiSettings,
      apiBootstrap,
      apiReviews,
      apiPromotions,
    ] = await Promise.all([
      getCategories(),
      getProducts(),
      getStoreSettings(),
      getStoreBootstrap().catch(() => null),
      getPublicReviews({ scope: "store", limit: 6 }).catch(() => null),
      getActivePublicPromotions().catch(() => []),
    ]);
    categories = apiCategories;
    products = apiProducts;
    storeSettings = apiSettings;
    branding = apiBootstrap?.branding ?? null;
    initialReviews = apiReviews;
    activePromotions = apiPromotions;
  } catch {
    // Keep empty state in production if the Go API is temporarily unreachable.
  }

  return (
    <StorefrontShell
      categories={categories}
      products={products}
      storeSettings={storeSettings}
      branding={branding}
      initialReviews={initialReviews}
      activePromotions={activePromotions}
    />
  );
}

export default function HomePage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-background text-sm text-muted">
          Cargando catálogo...
        </div>
      }
    >
      <CatalogLoader />
    </Suspense>
  );
}

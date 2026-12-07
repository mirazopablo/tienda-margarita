import { Suspense } from "react";
import { StorefrontShell } from "@/components/StorefrontShell";
import { storeConfig } from "@/config/store.config";
import { mockCategories, mockProducts } from "@/data/mock-catalog";
import { getCategories, getProducts, getStoreBootstrap, getStoreSettings } from "@/services/api";
import type { Category, Product, StoreBranding, StoreSettings } from "@/types/store";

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

  try {
    const [apiCategories, apiProducts, apiSettings, apiBootstrap] = await Promise.all([
      getCategories(),
      getProducts(),
      getStoreSettings(),
      getStoreBootstrap().catch(() => null),
    ]);
    categories = apiCategories;
    products = apiProducts;
    storeSettings = apiSettings;
    branding = apiBootstrap?.branding ?? null;
  } catch {
    // Keep empty state in production if the Go API is temporarily unreachable.
  }

  return (
    <StorefrontShell
      categories={categories}
      products={products}
      storeSettings={storeSettings}
      branding={branding}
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

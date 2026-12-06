import { Suspense } from "react";
import { StorefrontShell } from "@/components/StorefrontShell";
import { mockCategories, mockProducts } from "@/data/mock-catalog";
import { getCategories, getProducts, getStoreSettings } from "@/services/api";
import type { StoreSettings } from "@/types/store";

async function CatalogLoader() {
  let categories = mockCategories;
  let products = mockProducts;
  let storeSettings: StoreSettings | null = null;

  try {
    const [apiCategories, apiProducts, apiSettings] = await Promise.all([
      getCategories(),
      getProducts(),
      getStoreSettings(),
    ]);
    if (apiProducts.length > 0) {
      categories = apiCategories;
      products = apiProducts;
    }
    storeSettings = apiSettings;
  } catch {
    // Fallback to mock catalog when the Go API is offline.
  }

  return (
    <StorefrontShell
      categories={categories}
      products={products}
      storeSettings={storeSettings}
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

import { Suspense } from "react";
import { StorefrontShell } from "@/components/StorefrontShell";
import { storeConfig } from "@/config/store.config";
import { mockCategories, mockProducts } from "@/data/mock-catalog";
import { getCategories, getProducts, getStoreSettings } from "@/services/api";
import type { Category, Product, StoreSettings } from "@/types/store";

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

  try {
    const [apiCategories, apiProducts, apiSettings] = await Promise.all([
      getCategories(),
      getProducts(),
      getStoreSettings(),
    ]);
    categories = apiCategories;
    products = apiProducts;
    storeSettings = apiSettings;
  } catch {
    // Keep empty state in production if the Go API is temporarily unreachable.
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

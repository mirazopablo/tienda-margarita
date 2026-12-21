"use client";

import Image from "next/image";
import { useState, useSyncExternalStore, type CSSProperties } from "react";
import { storeConfig } from "@/config/store.config";
import { useCouponLookup } from "@/hooks/useCouponLookup";
import { resolveAssetUrl } from "@/services/api";
import type {
  Category,
  Product,
  ProductImage,
  ProductVariant,
  Promotion,
  PublicReviewsResponse,
  StoreBranding,
  StoreSettings,
} from "@/types/store";
import { CartDialog, type CartItem } from "./CartDialog";
import { CouponLookupSection } from "./CouponLookupSection";
import { ImageLightboxDialog } from "./ImageLightboxDialog";
import { ProductCard } from "./ProductCard";
import { StoreReviewsSection } from "./StoreReviewsSection";

interface StorefrontShellProps {
  categories: Category[];
  products: Product[];
  storeSettings?: StoreSettings | null;
  branding?: StoreBranding | null;
  initialReviews?: PublicReviewsResponse | null;
  activePromotions?: Promotion[];
}

const CART_STORAGE_KEY = "tiendas_multiples_demo_cart";
const CART_CHANGE_EVENT = "tiendas_cart_change";
const EMPTY_CART: CartItem[] = [];

let cachedRawCart: string | null = null;
let cachedParsedCart: CartItem[] = EMPTY_CART;

function subscribeToCart(callback: () => void): () => void {
  const handler = () => callback();
  window.addEventListener("storage", handler);
  window.addEventListener(CART_CHANGE_EVENT, handler);
  return () => {
    window.removeEventListener("storage", handler);
    window.removeEventListener(CART_CHANGE_EVENT, handler);
  };
}

function getCartSnapshot(): CartItem[] {
  try {
    const raw = window.localStorage.getItem(CART_STORAGE_KEY);
    if (raw === cachedRawCart) {
      return cachedParsedCart;
    }
    cachedRawCart = raw;
    cachedParsedCart = raw ? (JSON.parse(raw) as CartItem[]) : EMPTY_CART;
    return cachedParsedCart;
  } catch {
    return EMPTY_CART;
  }
}

function getCartServerSnapshot(): CartItem[] {
  return EMPTY_CART;
}

function writeCartItems(next: CartItem[]): void {
  try {
    const serialized = JSON.stringify(next);
    cachedRawCart = serialized;
    cachedParsedCart = next;
    window.localStorage.setItem(CART_STORAGE_KEY, serialized);
    window.dispatchEvent(new Event(CART_CHANGE_EVENT));
  } catch {
    // Ignore storage quota errors.
  }
}

export function StorefrontShell({
  categories,
  products,
  storeSettings,
  branding,
  initialReviews = null,
  activePromotions = [],
}: StorefrontShellProps) {
  const [selectedCategory, setSelectedCategory] = useState<string>("all");
  const [searchQuery, setSearchQuery] = useState("");
  const {
    activeCouponLookup,
    onlyCouponProducts,
    setOnlyCouponProducts,
    eligibleCount,
    applyCouponLookup,
    clearCoupon,
    isProductEligible,
  } = useCouponLookup(products);
  const cartItems = useSyncExternalStore(
    subscribeToCart,
    getCartSnapshot,
    getCartServerSnapshot,
  );
  const [cartOpen, setCartOpen] = useState(false);
  const [logoError, setLogoError] = useState(false);
  const [galleryState, setGalleryState] = useState<{
    open: boolean;
    images: ProductImage[];
    activeIndex: number;
    productName: string;
  }>({
    open: false,
    images: [],
    activeIndex: 0,
    productName: "",
  });

  const resolvedStoreName = branding?.store_name?.trim() || storeConfig.storeName;
  const resolvedLogoSrc = branding?.logo_url?.trim()
    ? resolveAssetUrl(branding.logo_url)
    : storeConfig.logoPath;
  const isRemoteLogo = resolvedLogoSrc.startsWith("http://") || resolvedLogoSrc.startsWith("https://");

  const themeVars: CSSProperties | undefined = branding
    ? ({
        "--brand-primary": branding.primary,
        "--brand-secondary": branding.secondary,
        "--brand-accent": branding.accent,
        "--surface-background": branding.background,
      } as CSSProperties)
    : undefined;

  const categoryMap = new Map(categories.map((c) => [c.id, c.name]));

  const filteredProducts = products.filter((product) => {
    const matchesCategory =
      selectedCategory === "all" || product.category_id === selectedCategory;
    const normalizedQuery = searchQuery.trim().toLowerCase();
    const matchesSearch =
      normalizedQuery === "" ||
      product.name.toLowerCase().includes(normalizedQuery) ||
      product.description.toLowerCase().includes(normalizedQuery);
    return matchesCategory && matchesSearch;
  });

  const totalUnits = cartItems.reduce((sum, item) => sum + item.quantity, 0);

  function handleAddToCart(product: Product, variant: ProductVariant) {
    const attributesLabel = Object.values(variant.attributes).join(" · ");
    const existing = cartItems.find((i) => i.variantId === variant.id);
    const next = existing
      ? cartItems.map((i) =>
          i.variantId === variant.id
            ? { ...i, quantity: Math.min(i.quantity + 1, variant.stock) }
            : i,
        )
      : [
          ...cartItems,
          {
            variantId: variant.id,
            productName: product.name,
            attributesLabel,
            unitPriceCents: variant.price_cents,
            quantity: 1,
            maxStock: variant.stock,
          },
        ];
    writeCartItems(next);
  }

  function handleUpdateQty(variantId: string, delta: number) {
    const next = cartItems
      .map((item) =>
        item.variantId === variantId
          ? {
              ...item,
              quantity: Math.min(
                Math.max(0, item.quantity + delta),
                item.maxStock,
              ),
            }
          : item,
      )
      .filter((item) => item.quantity > 0);
    writeCartItems(next);
  }

  function handleRemoveItem(variantId: string) {
    writeCartItems(cartItems.filter((item) => item.variantId !== variantId));
  }

  return (
    <div className="min-h-screen flex flex-col bg-background" style={themeVars}>
      <header className="sticky top-0 z-20 border-b border-border bg-surface/95 backdrop-blur-xs">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-3 py-2.5 sm:gap-4 sm:px-4 sm:py-3.5">
          <a href="#" className="flex min-w-0 items-center gap-2.5 sm:gap-3">
            {!logoError ? (
              <Image
                src={resolvedLogoSrc}
                alt={`Logo ${resolvedStoreName}`}
                width={44}
                height={44}
                unoptimized={isRemoteLogo}
                onError={() => setLogoError(true)}
                className="h-10 w-10 shrink-0 rounded-full border border-border object-cover sm:h-11 sm:w-11"
              />
            ) : (
              <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full border border-border bg-subtle font-serif text-lg font-bold text-primary sm:h-11 sm:w-11">
                {resolvedStoreName.charAt(0)}
              </span>
            )}
            <div className="min-w-0">
              <span className="font-display block truncate text-lg font-bold leading-none text-foreground sm:text-xl">
                {resolvedStoreName}
              </span>
              <span className="block truncate text-[10px] tracking-wider text-muted uppercase sm:text-[11px]">
                {storeConfig.tagline}
              </span>
            </div>
          </a>

          <nav className="hidden items-center gap-6 text-sm text-muted sm:flex">
            <a href="#catalog" className="hover:text-foreground transition-colors">
              Catálogo
            </a>
            <a href="#reviews" className="hover:text-foreground transition-colors">
              Reseñas
            </a>
            <a href="#how-it-works" className="hover:text-foreground transition-colors">
              Cómo comprar
            </a>
          </nav>

          <button
            type="button"
            onClick={() => setCartOpen(true)}
            className="inline-flex shrink-0 items-center gap-2 rounded-theme border border-primary/20 bg-primary px-3.5 py-2 text-xs font-semibold text-primary-foreground transition-colors hover:bg-primary-hover sm:px-4"
          >
            <span>Carrito</span>
            <span className="rounded-full bg-accent px-2 py-0.5 text-[11px] font-bold text-foreground">
              {totalUnits}
            </span>
          </button>
        </div>
      </header>

      <main className="flex-1">
        {storeSettings?.fair_mode_active && (
          <div
            role="status"
            className="border-b border-accent/40 bg-accent-soft/50 px-4 py-2.5 text-center text-xs font-medium text-foreground sm:text-sm"
          >
            {storeSettings.fair_mode_message?.trim() ||
              "Estamos participando de una feria presencial. Podés dejar tu pedido y coordinamos disponibilidad o retiro por WhatsApp."}
          </div>
        )}
        {/* Hero */}
        <section className="border-b border-border bg-linear-to-b from-surface to-background">
          <div className="mx-auto grid max-w-6xl items-center gap-6 px-4 py-8 sm:gap-10 sm:py-16 lg:grid-cols-12 lg:py-20">
            <div className="text-center lg:col-span-7 lg:text-left">
              <span className="inline-block rounded-full border border-accent/40 bg-accent-soft/60 px-3.5 py-1 text-xs font-semibold uppercase tracking-widest text-primary">
                {storeConfig.hero.eyebrow}
              </span>
              <h1 className="mt-3 text-3xl font-bold tracking-tight text-foreground sm:mt-4 sm:text-5xl lg:text-6xl">
                {storeConfig.hero.title}
              </h1>
              <p className="mx-auto mt-3 max-w-xl text-sm leading-relaxed text-muted sm:mt-4 sm:text-base lg:mx-0">
                {storeConfig.hero.subtitle}
              </p>
              <div className="mt-6 flex flex-col gap-3 sm:mt-8 sm:flex-row sm:justify-center lg:justify-start">
                <a
                  href="#catalog"
                  className="inline-flex w-full items-center justify-center rounded-theme bg-primary px-6 py-3 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary-hover sm:w-auto"
                >
                  {storeConfig.hero.ctaLabel}
                </a>
                <a
                  href="#how-it-works"
                  className="inline-flex w-full items-center justify-center rounded-theme border border-border bg-surface px-6 py-3 text-sm font-medium text-foreground transition-colors hover:bg-subtle sm:w-auto"
                >
                  Pago por transferencia
                </a>
              </div>
            </div>

            <div className="order-first flex justify-center lg:order-last lg:col-span-5">
              <div className="relative flex aspect-square w-40 items-center justify-center rounded-full border-2 border-primary/25 bg-surface p-3 shadow-sm sm:w-64 sm:p-4 lg:w-80">
                {!logoError ? (
                  <Image
                    src={resolvedLogoSrc}
                    alt={`Emblema ${resolvedStoreName}`}
                    width={320}
                    height={320}
                    priority
                    unoptimized={isRemoteLogo}
                    onError={() => setLogoError(true)}
                    className="h-full w-full rounded-full object-cover"
                  />
                ) : (
                  <div className="text-center">
                    <p className="font-display text-4xl font-bold text-primary">
                      {storeConfig.storeName}
                    </p>
                    <p className="mt-1 text-xs uppercase tracking-widest text-muted">
                      {storeConfig.tagline}
                    </p>
                  </div>
                )}
              </div>
            </div>
          </div>
        </section>

        {/* Coupon Lookup */}
        <CouponLookupSection
          onCouponLoaded={applyCouponLookup}
          onCouponCleared={clearCoupon}
        />

        {/* Catalog */}
        <section id="catalog" className="mx-auto max-w-6xl px-4 py-10 sm:py-14">
          <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
            <div>
              <h2 className="text-2xl font-bold text-foreground sm:text-3xl">
                Colección destacada
              </h2>
              <p className="mt-1 text-sm text-muted">
                Elegí la medida, color o aroma en cada producto y sumalo a tu pedido.
              </p>
            </div>

            <div className="w-full sm:w-64">
              <label htmlFor="catalog-search" className="sr-only">
                Buscar productos
              </label>
              <input
                id="catalog-search"
                type="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder={storeConfig.searchPlaceholder}
                className="w-full rounded-theme border border-border bg-surface px-3.5 py-2.5 text-base placeholder:text-muted focus:border-primary focus:outline-none sm:py-2 sm:text-sm"
              />
            </div>
          </div>

          <div
            className="mt-5 flex flex-nowrap gap-2 overflow-x-auto pb-2 sm:mt-6 sm:flex-wrap sm:overflow-visible sm:pb-0"
            role="tablist"
            aria-label="Filtrar por categoría"
          >
            <button
              type="button"
              role="tab"
              aria-selected={selectedCategory === "all"}
              onClick={() => setSelectedCategory("all")}
              className={`shrink-0 rounded-full border px-4 py-2 text-xs font-semibold transition-colors sm:py-1.5 ${
                selectedCategory === "all"
                  ? "border-primary bg-primary text-primary-foreground"
                  : "border-border bg-surface text-foreground hover:bg-subtle"
              }`}
            >
              Todos
            </button>
            {categories.map((cat) => (
              <button
                key={cat.id}
                type="button"
                role="tab"
                aria-selected={selectedCategory === cat.id}
                onClick={() => setSelectedCategory(cat.id)}
                className={`shrink-0 rounded-full border px-4 py-2 text-xs font-semibold transition-colors sm:py-1.5 ${
                  selectedCategory === cat.id
                    ? "border-primary bg-primary text-primary-foreground"
                    : "border-border bg-surface text-foreground hover:bg-subtle"
                }`}
              >
                {cat.name}
              </button>
            ))}
          </div>

          {activeCouponLookup && (
            <div
              role="status"
              className="mt-6 flex flex-col justify-between gap-3 rounded-theme border border-primary/35 bg-primary/8 px-4 py-3 text-xs sm:flex-row sm:items-center sm:text-sm"
            >
              <div className="flex flex-wrap items-center gap-2">
                <span className="rounded-full bg-primary px-2.5 py-0.5 font-mono text-xs font-bold text-primary-foreground">
                  {activeCouponLookup.coupon_code}
                </span>
                <span className="font-semibold text-foreground">
                  {activeCouponLookup.promotion.name}
                </span>
                <span className="text-muted">
                  · Destacamos{" "}
                  <strong className="text-foreground">
                    {eligibleCount}
                  </strong>{" "}
                  {eligibleCount === 1
                    ? "producto alcanzado"
                    : "productos alcanzados"}
                </span>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setOnlyCouponProducts((prev) => !prev)}
                  className={`rounded-theme border px-3 py-1.5 text-xs font-semibold transition-colors ${
                    onlyCouponProducts
                      ? "border-primary bg-primary text-primary-foreground"
                      : "border-border bg-surface text-foreground hover:bg-subtle"
                  }`}
                >
                  {onlyCouponProducts
                    ? "Ver todo el catálogo"
                    : "Ver solo productos del cupón"}
                </button>
                <button
                  type="button"
                  onClick={clearCoupon}
                  className="rounded-theme border border-border bg-surface px-3 py-1.5 text-xs font-medium text-muted hover:text-foreground"
                >
                  Quitar cupón
                </button>
              </div>
            </div>
          )}

          {(() => {
            const displayedProducts =
              activeCouponLookup && onlyCouponProducts
                ? filteredProducts.filter((p) => isProductEligible(p))
                : filteredProducts;

            if (displayedProducts.length === 0) {
              return (
                <div className="mt-10 rounded-theme border border-border bg-surface p-10 text-center text-sm text-muted">
                  {products.length === 0
                    ? "Todavía no hay productos publicados en esta tienda."
                    : "No encontramos productos que coincidan con tu búsqueda."}
                </div>
              );
            }

            return (
              <div className="mt-6 grid gap-4 sm:mt-8 sm:grid-cols-2 sm:gap-6 lg:grid-cols-3">
                {displayedProducts.map((product, index) => {
                  const isCouponEligible = isProductEligible(product);
                  return (
                    <ProductCard
                      key={product.id}
                      product={product}
                      categoryName={
                        categoryMap.get(product.category_id ?? "") ?? "Hogar"
                      }
                      activePromotions={activePromotions}
                      highlightedCoupon={
                        isCouponEligible && activeCouponLookup
                          ? activeCouponLookup.promotion
                          : null
                      }
                      dimmedByCoupon={
                        activeCouponLookup != null && !isCouponEligible
                      }
                      priority={index < 3}
                      onAddToCart={handleAddToCart}
                      onOpenGallery={(images, startIndex, productName) =>
                        setGalleryState({
                          open: true,
                          images,
                          activeIndex: startIndex,
                          productName,
                        })
                      }
                    />
                  );
                })}
              </div>
            );
          })()}
        </section>

        {/* Verified Store Reviews */}
        <StoreReviewsSection
          initialData={initialReviews}
          storeName={resolvedStoreName}
        />

        {/* How it works */}
        <section
          id="how-it-works"
          className="border-t border-border bg-subtle/50 py-14"
        >
          <div className="mx-auto max-w-6xl px-4">
            <h2 className="text-center text-3xl font-bold text-foreground">
              ¿Cómo funciona tu compra?
            </h2>
            <div className="mt-8 grid gap-6 sm:grid-cols-3">
              <div className="rounded-theme border border-border bg-surface p-6">
                <span className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-accent-soft text-sm font-bold text-primary">
                  1
                </span>
                <h3 className="mt-3 text-xl font-semibold">Armás tu carrito</h3>
                <p className="mt-1.5 text-sm text-muted">
                  Elegís medidas, colores o aromas y confirmás tus datos de entrega.
                </p>
              </div>
              <div className="rounded-theme border border-border bg-surface p-6">
                <span className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-accent-soft text-sm font-bold text-primary">
                  2
                </span>
                <h3 className="mt-3 text-xl font-semibold">Transferís el total</h3>
                <p className="mt-1.5 text-sm text-muted">
                  Te mostramos el CBU/Alias al instante junto a tu número de orden.
                </p>
              </div>
              <div className="rounded-theme border border-border bg-surface p-6">
                <span className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-accent-soft text-sm font-bold text-primary">
                  3
                </span>
                <h3 className="mt-3 text-xl font-semibold">Coordinamos envío</h3>
                <p className="mt-1.5 text-sm text-muted">
                  Confirmamos tu pago manualmente y preparamos tu pedido para retiro o envío.
                </p>
              </div>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t border-border bg-surface px-4 pt-8 pb-24 text-center text-xs text-muted sm:pb-8">
        <p className="font-semibold text-foreground">{storeConfig.storeName}</p>
        <p className="mt-1">{storeConfig.description}</p>
      </footer>

      {totalUnits > 0 && !cartOpen && (
        <div className="fixed inset-x-3 bottom-3 z-30 sm:hidden">
          <button
            type="button"
            onClick={() => setCartOpen(true)}
            className="flex w-full items-center justify-between rounded-theme bg-primary px-4 py-3 text-sm font-semibold text-primary-foreground shadow-lg"
          >
            <span>
              Ver carrito ({totalUnits} {totalUnits === 1 ? "producto" : "productos"})
            </span>
            <span className="rounded-full bg-accent px-2.5 py-0.5 text-xs font-bold text-foreground">
              Finalizar
            </span>
          </button>
        </div>
      )}

      <CartDialog
        open={cartOpen}
        items={cartItems}
        storeSettings={storeSettings}
        onClose={() => setCartOpen(false)}
        onUpdateQty={handleUpdateQty}
        onRemoveItem={handleRemoveItem}
        onClearCart={() => writeCartItems([])}
      />

      <ImageLightboxDialog
        open={galleryState.open}
        images={galleryState.images}
        activeIndex={galleryState.activeIndex}
        productName={galleryState.productName}
        onChangeIndex={(nextIndex) =>
          setGalleryState((prev) => ({ ...prev, activeIndex: nextIndex }))
        }
        onClose={() => setGalleryState((prev) => ({ ...prev, open: false }))}
      />
    </div>
  );
}


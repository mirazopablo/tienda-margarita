"use client";

import Image from "next/image";
import { useState, useSyncExternalStore } from "react";
import { storeConfig } from "@/config/store.config";
import type { Category, Product, ProductVariant, StoreSettings } from "@/types/store";
import { CartDialog, type CartItem } from "./CartDialog";
import { ProductCard } from "./ProductCard";

interface StorefrontShellProps {
  categories: Category[];
  products: Product[];
  storeSettings?: StoreSettings | null;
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
}: StorefrontShellProps) {
  const [selectedCategory, setSelectedCategory] = useState<string>("all");
  const [searchQuery, setSearchQuery] = useState("");
  const cartItems = useSyncExternalStore(
    subscribeToCart,
    getCartSnapshot,
    getCartServerSnapshot,
  );
  const [cartOpen, setCartOpen] = useState(false);
  const [logoError, setLogoError] = useState(false);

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
    <div className="min-h-screen flex flex-col">
      <header className="sticky top-0 z-20 border-b border-border bg-surface/95 backdrop-blur-xs">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-4 px-4 py-3.5">
          <a href="#" className="flex items-center gap-3">
            {!logoError ? (
              <Image
                src={storeConfig.logoPath}
                alt={`Logo ${storeConfig.storeName}`}
                width={44}
                height={44}
                onError={() => setLogoError(true)}
                className="h-11 w-11 rounded-full border border-border object-cover"
              />
            ) : (
              <span className="flex h-11 w-11 items-center justify-center rounded-full border border-border bg-subtle font-serif text-lg font-bold text-primary">
                {storeConfig.storeName.charAt(0)}
              </span>
            )}
            <div>
              <span className="font-display block text-xl font-bold leading-none text-foreground">
                {storeConfig.storeName}
              </span>
              <span className="text-[11px] tracking-wider text-muted uppercase">
                {storeConfig.tagline}
              </span>
            </div>
          </a>

          <nav className="hidden items-center gap-6 text-sm text-muted sm:flex">
            <a href="#catalog" className="hover:text-foreground transition-colors">
              Catálogo
            </a>
            <a href="#how-it-works" className="hover:text-foreground transition-colors">
              Cómo comprar
            </a>
          </nav>

          <button
            type="button"
            onClick={() => setCartOpen(true)}
            className="inline-flex items-center gap-2 rounded-theme border border-primary/20 bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground transition-colors hover:bg-primary-hover"
          >
            <span>Carrito</span>
            <span className="rounded-full bg-accent px-2 py-0.5 text-[11px] font-bold text-foreground">
              {totalUnits}
            </span>
          </button>
        </div>
      </header>

      <main className="flex-1">
        {/* Hero */}
        <section className="border-b border-border bg-linear-to-b from-surface to-background">
          <div className="mx-auto grid max-w-6xl items-center gap-10 px-4 py-14 sm:py-20 lg:grid-cols-12">
            <div className="lg:col-span-7">
              <span className="inline-block rounded-full border border-accent/40 bg-accent-soft/60 px-3.5 py-1 text-xs font-semibold uppercase tracking-widest text-primary">
                {storeConfig.hero.eyebrow}
              </span>
              <h1 className="mt-4 text-4xl font-bold tracking-tight text-foreground sm:text-5xl lg:text-6xl">
                {storeConfig.hero.title}
              </h1>
              <p className="mt-4 max-w-xl text-base leading-relaxed text-muted">
                {storeConfig.hero.subtitle}
              </p>
              <div className="mt-8 flex flex-wrap gap-3">
                <a
                  href="#catalog"
                  className="inline-flex items-center justify-center rounded-theme bg-primary px-6 py-3 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary-hover"
                >
                  {storeConfig.hero.ctaLabel}
                </a>
                <a
                  href="#how-it-works"
                  className="inline-flex items-center justify-center rounded-theme border border-border bg-surface px-6 py-3 text-sm font-medium text-foreground transition-colors hover:bg-subtle"
                >
                  Pago por transferencia
                </a>
              </div>
            </div>

            <div className="flex justify-center lg:col-span-5">
              <div className="relative flex aspect-square w-64 items-center justify-center rounded-full border-2 border-primary/25 bg-surface p-4 shadow-sm sm:w-80">
                {!logoError ? (
                  <Image
                    src={storeConfig.logoPath}
                    alt={`Emblema ${storeConfig.storeName}`}
                    width={320}
                    height={320}
                    priority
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

        {/* Catalog */}
        <section id="catalog" className="mx-auto max-w-6xl px-4 py-14">
          <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
            <div>
              <h2 className="text-3xl font-bold text-foreground">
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
                className="w-full rounded-theme border border-border bg-surface px-3.5 py-2 text-sm placeholder:text-muted focus:border-primary focus:outline-none"
              />
            </div>
          </div>

          <div
            className="mt-6 flex flex-wrap gap-2"
            role="tablist"
            aria-label="Filtrar por categoría"
          >
            <button
              type="button"
              role="tab"
              aria-selected={selectedCategory === "all"}
              onClick={() => setSelectedCategory("all")}
              className={`rounded-full border px-4 py-1.5 text-xs font-semibold transition-colors ${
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
                className={`rounded-full border px-4 py-1.5 text-xs font-semibold transition-colors ${
                  selectedCategory === cat.id
                    ? "border-primary bg-primary text-primary-foreground"
                    : "border-border bg-surface text-foreground hover:bg-subtle"
                }`}
              >
                {cat.name}
              </button>
            ))}
          </div>

          {filteredProducts.length === 0 ? (
            <div className="mt-10 rounded-theme border border-border bg-surface p-10 text-center text-sm text-muted">
              No encontramos productos que coincidan con tu búsqueda.
            </div>
          ) : (
            <div className="mt-8 grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
              {filteredProducts.map((product) => (
                <ProductCard
                  key={product.id}
                  product={product}
                  categoryName={
                    categoryMap.get(product.category_id ?? "") ?? "Hogar"
                  }
                  onAddToCart={handleAddToCart}
                />
              ))}
            </div>
          )}
        </section>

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

      <footer className="border-t border-border bg-surface py-8 text-center text-xs text-muted">
        <p className="font-semibold text-foreground">{storeConfig.storeName}</p>
        <p className="mt-1">{storeConfig.description}</p>
      </footer>

      <CartDialog
        open={cartOpen}
        items={cartItems}
        storeSettings={storeSettings}
        onClose={() => setCartOpen(false)}
        onUpdateQty={handleUpdateQty}
        onRemoveItem={handleRemoveItem}
        onClearCart={() => writeCartItems([])}
      />
    </div>
  );
}


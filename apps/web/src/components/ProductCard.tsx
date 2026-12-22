"use client";

import Image from "next/image";
import { useRef, useState, type TouchEvent } from "react";
import { storeConfig } from "@/config/store.config";
import { resolveAssetUrl } from "@/services/api";
import {
  formatPriceCents,
  type Product,
  type ProductImage,
  type ProductVariant,
  type Promotion,
} from "@/types/store";

interface ProductCardProps {
  product: Product;
  categoryName: string;
  activePromotions?: Promotion[];
  highlightedCoupon?: Promotion | null;
  dimmedByCoupon?: boolean;
  priority?: boolean;
  onAddToCart: (product: Product, variant: ProductVariant) => void;
  onOpenGallery?: (
    images: ProductImage[],
    startIndex: number,
    productName: string,
  ) => void;
}

const SWIPE_THRESHOLD_PX = 36;

function formatVariantLabel(attributes: Record<string, string>): string {
  return Object.values(attributes).join(" · ");
}

function getOrderedImages(images?: ProductImage[]): ProductImage[] {
  if (!images || images.length === 0) return [];
  return [...images]
    .filter((img) => Boolean(img.url?.trim()))
    .sort((a, b) => {
      const primaryDiff =
        Number(Boolean(b.is_primary)) - Number(Boolean(a.is_primary));
      if (primaryDiff !== 0) return primaryDiff;
      return a.sort_order - b.sort_order;
    });
}

function formatPromoBadge(promo: Promotion): string {
  if (promo.promo_type === "percentage" && promo.discount_percent) {
    const pct = Number.isInteger(promo.discount_percent)
      ? String(promo.discount_percent)
      : promo.discount_percent.toFixed(1).replace(/\.0$/, "");
    return `${pct}% OFF`;
  }
  if (promo.promo_type === "buy_x_get_y" && promo.buy_qty && promo.pay_qty) {
    return `${promo.buy_qty}x${promo.pay_qty}`;
  }
  if (promo.promo_type === "fixed_amount" && promo.discount_cents) {
    return `${formatPriceCents(promo.discount_cents)} OFF`;
  }
  return promo.name;
}

export function ProductCard({
  product,
  categoryName,
  activePromotions = [],
  highlightedCoupon = null,
  dimmedByCoupon = false,
  priority = false,
  onAddToCart,
  onOpenGallery,
}: ProductCardProps) {
  const variants = product.variants ?? [];
  const defaultVariant =
    variants.find((v) => v.stock > 0) ?? variants[0] ?? null;
  const [selectedId, setSelectedId] = useState<string>(defaultVariant?.id ?? "");
  const [justAdded, setJustAdded] = useState(false);
  const [activeImageIndex, setActiveImageIndex] = useState(0);
  const [failedImageIds, setFailedImageIds] = useState<Record<string, boolean>>({});
  const touchStartRef = useRef<{ x: number; y: number } | null>(null);
  const didSwipeRef = useRef(false);

  const activeVariant =
    variants.find((v) => v.id === selectedId) ?? defaultVariant;
  const images = getOrderedImages(product.images);
  const safeImageIndex =
    images.length > 0 ? Math.min(activeImageIndex, images.length - 1) : 0;
  const currentImage = images[safeImageIndex] ?? null;
  const currentImageFailed = currentImage
    ? Boolean(failedImageIds[currentImage.id])
    : false;
  const hasMultipleImages = images.length > 1;

  function handleSelectVariant(variantId: string) {
    setSelectedId(variantId);
    const variantImageIdx = images.findIndex(
      (img) => img.variant_id === variantId,
    );
    if (variantImageIdx !== -1) {
      setActiveImageIndex(variantImageIdx);
    }
  }

  if (!activeVariant) {
    return null;
  }

  const outOfStock = activeVariant.stock <= 0;
  const matchingPromo = activePromotions.find((p) => {
    if (p.scope_type === "variant") return p.target_id === activeVariant.id;
    if (p.scope_type === "product") {
      if (p.target_ids && p.target_ids.length > 0) {
        return p.target_ids.includes(product.id);
      }
      return p.target_id === product.id;
    }
    if (p.scope_type === "category") return p.target_id === product.category_id;
    return p.scope_type === "store";
  });

  function handleAdd() {
    if (!activeVariant || outOfStock) return;
    onAddToCart(product, activeVariant);
    setJustAdded(true);
    window.setTimeout(() => setJustAdded(false), 1200);
  }

  function handlePrevImage() {
    if (!hasMultipleImages) return;
    setActiveImageIndex((prev) => (prev - 1 + images.length) % images.length);
  }

  function handleNextImage() {
    if (!hasMultipleImages) return;
    setActiveImageIndex((prev) => (prev + 1) % images.length);
  }

  function handleTouchStart(e: TouchEvent<HTMLDivElement>) {
    didSwipeRef.current = false;
    if (!hasMultipleImages || e.touches.length !== 1) {
      touchStartRef.current = null;
      return;
    }
    const touch = e.touches[0];
    touchStartRef.current = { x: touch.clientX, y: touch.clientY };
  }

  function handleTouchEnd(e: TouchEvent<HTMLDivElement>) {
    const start = touchStartRef.current;
    touchStartRef.current = null;
    if (!start || !hasMultipleImages || e.changedTouches.length !== 1) return;

    const touch = e.changedTouches[0];
    const deltaX = touch.clientX - start.x;
    const deltaY = touch.clientY - start.y;

    if (
      Math.abs(deltaX) > SWIPE_THRESHOLD_PX &&
      Math.abs(deltaX) > Math.abs(deltaY) * 1.2
    ) {
      didSwipeRef.current = true;
      if (deltaX < 0) {
        handleNextImage();
      } else {
        handlePrevImage();
      }
    }
  }

  function handleOpenFullscreen() {
    if (didSwipeRef.current) {
      didSwipeRef.current = false;
      return;
    }
    if (images.length === 0 || currentImageFailed) return;
    onOpenGallery?.(images, safeImageIndex, product.name);
  }

  const couponEstimatedPriceCents = (() => {
    if (!highlightedCoupon) return null;
    if (
      highlightedCoupon.promo_type === "percentage" &&
      highlightedCoupon.discount_percent
    ) {
      const discount = Math.round(
        (activeVariant.price_cents * highlightedCoupon.discount_percent) / 100,
      );
      return Math.max(0, activeVariant.price_cents - discount);
    }
    if (
      highlightedCoupon.promo_type === "fixed_amount" &&
      highlightedCoupon.discount_cents
    ) {
      return Math.max(0, activeVariant.price_cents - highlightedCoupon.discount_cents);
    }
    return null;
  })();

  return (
    <article
      className={`flex flex-col overflow-hidden rounded-theme border bg-surface shadow-xs transition-all hover:shadow-md ${
        highlightedCoupon
          ? "border-primary ring-2 ring-primary/35"
          : "border-border"
      } ${dimmedByCoupon ? "opacity-65" : ""}`}
    >
      {highlightedCoupon && (
        <div className="flex items-center justify-between gap-2 bg-primary px-3.5 py-1.5 text-[11px] font-semibold text-primary-foreground">
          <span className="truncate">
            Aplica cupón{" "}
            <strong className="font-mono">{highlightedCoupon.code}</strong>
          </span>
          <span className="shrink-0 rounded-full bg-white/20 px-2 py-0.5 text-[10px] font-bold">
            {formatPromoBadge(highlightedCoupon)}
          </span>
        </div>
      )}
      <div
        onTouchStart={handleTouchStart}
        onTouchEnd={handleTouchEnd}
        className="group relative flex aspect-4/3 items-center justify-center overflow-hidden bg-subtle/70"
      >
        <div className="pointer-events-none absolute top-3 left-3 z-10 flex flex-wrap gap-1.5">
          <span className="rounded-full border border-border bg-surface/90 px-3 py-1 text-xs font-medium text-foreground">
            {categoryName}
          </span>
          {matchingPromo && (
            <span className="rounded-full bg-primary px-2.5 py-1 text-[11px] font-bold text-primary-foreground shadow-xs">
              {formatPromoBadge(matchingPromo)}
            </span>
          )}
        </div>

        {hasMultipleImages && (
          <span className="pointer-events-none absolute top-3 right-3 z-10 rounded-full bg-black/65 px-2.5 py-0.5 text-[11px] font-semibold text-white backdrop-blur-xs">
            {safeImageIndex + 1}/{images.length}
          </span>
        )}

        {currentImage && !currentImageFailed ? (
          <button
            type="button"
            onClick={handleOpenFullscreen}
            aria-label={`Ampliar imagen de ${product.name}`}
            className="relative h-full w-full cursor-zoom-in focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-primary"
          >
            <Image
              src={resolveAssetUrl(currentImage.url)}
              alt={currentImage.alt_text || product.name}
              fill
              unoptimized
              loading={priority && safeImageIndex === 0 ? "eager" : "lazy"}
              onError={() =>
                setFailedImageIds((prev) => ({
                  ...prev,
                  [currentImage.id]: true,
                }))
              }
              className="object-cover transition-transform duration-300 group-hover:scale-[1.02]"
            />
            <span
              aria-hidden="true"
              className="pointer-events-none absolute right-2.5 bottom-2.5 z-10 inline-flex h-8 w-8 items-center justify-center rounded-full bg-black/55 text-white backdrop-blur-xs transition-opacity sm:opacity-80 sm:group-hover:opacity-100"
            >
              <svg
                viewBox="0 0 24 24"
                className="h-4 w-4"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="M15 3h6v6" />
                <path d="M9 21H3v-6" />
                <path d="m21 3-7 7" />
                <path d="m3 21 7-7" />
              </svg>
            </span>
          </button>
        ) : (
          <div className="flex flex-col items-center gap-2 p-6 text-secondary/80">
            <svg
              aria-hidden="true"
              viewBox="0 0 64 64"
              className="h-14 w-14 stroke-current"
              fill="none"
              strokeWidth="1.5"
            >
              <circle cx="32" cy="32" r="24" className="opacity-30" />
              <path d="M22 42c4-10 10-16 20-20-2 10-8 16-20 20Z" />
              <path d="M22 42c0-7 2-12 6-16" />
            </svg>
            <span className="text-[11px] uppercase tracking-widest text-muted">
              {activeVariant.sku}
            </span>
          </div>
        )}

        {hasMultipleImages && (
          <>
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                handlePrevImage();
              }}
              aria-label={`Imagen anterior de ${product.name}`}
              className="absolute left-2 top-1/2 z-10 inline-flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-black/55 text-white backdrop-blur-xs transition-colors hover:bg-black/75 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
            >
              <svg
                aria-hidden="true"
                viewBox="0 0 24 24"
                className="h-4 w-4"
                fill="none"
                stroke="currentColor"
                strokeWidth="2.2"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="m15 18-6-6 6-6" />
              </svg>
            </button>

            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                handleNextImage();
              }}
              aria-label={`Imagen siguiente de ${product.name}`}
              className="absolute right-2 top-1/2 z-10 inline-flex h-9 w-9 -translate-y-1/2 items-center justify-center rounded-full bg-black/55 text-white backdrop-blur-xs transition-colors hover:bg-black/75 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
            >
              <svg
                aria-hidden="true"
                viewBox="0 0 24 24"
                className="h-4 w-4"
                fill="none"
                stroke="currentColor"
                strokeWidth="2.2"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="m9 18 6-6-6-6" />
              </svg>
            </button>

            <div className="absolute inset-x-12 bottom-2.5 z-10 flex items-center justify-center gap-1.5">
              {images.map((img, idx) => {
                const isActive = idx === safeImageIndex;
                return (
                  <button
                    key={img.id}
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      setActiveImageIndex(idx);
                    }}
                    aria-label={`Ir a imagen ${idx + 1} de ${images.length}`}
                    aria-current={isActive ? "true" : undefined}
                    className={`h-2 rounded-full transition-all ${
                      isActive
                        ? "w-5 bg-white shadow-xs"
                        : "w-2 bg-white/60 hover:bg-white/90"
                    }`}
                  />
                );
              })}
            </div>
          </>
        )}
      </div>

      <div className="flex flex-1 flex-col p-4 sm:p-5">
        <h3 className="text-xl font-semibold leading-snug text-foreground">
          {product.name}
        </h3>
        <p className="mt-1.5 line-clamp-2 text-sm leading-relaxed text-muted">
          {product.description}
        </p>

        {variants.length > 0 && (
          <div className="mt-4">
            <p className="text-xs font-medium text-muted">Presentación:</p>
            <div className="mt-1.5 flex flex-wrap gap-1.5" role="group" aria-label="Variantes del producto">
              {variants.map((variant) => {
                const isSelected = variant.id === activeVariant.id;
                const variantEmpty = variant.stock <= 0;
                return (
                  <button
                    key={variant.id}
                    type="button"
                    onClick={() => handleSelectVariant(variant.id)}
                    aria-pressed={isSelected}
                    className={`rounded-md border px-2.5 py-1 text-xs font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary ${
                      isSelected
                        ? "border-primary bg-primary text-primary-foreground"
                        : "border-border bg-background text-foreground hover:border-secondary"
                    } ${variantEmpty ? "opacity-55 line-through" : ""}`}
                  >
                    {formatVariantLabel(variant.attributes)}
                  </button>
                );
              })}
            </div>
          </div>
        )}

        <div className="mt-auto flex items-end justify-between gap-3 pt-5">
          <div>
            {activeVariant.list_price_cents != null &&
              activeVariant.list_price_cents > activeVariant.price_cents && (
                <div className="flex items-center gap-1.5 text-xs">
                  <s className="tabular-nums text-muted">
                    {formatPriceCents(
                      activeVariant.list_price_cents,
                      storeConfig.locale,
                      storeConfig.currency,
                    )}
                  </s>
                  <span className="rounded-full bg-emerald-100 px-1.5 py-0.5 text-[10px] font-bold text-emerald-800">
                    -
                    {Math.round(
                      ((activeVariant.list_price_cents -
                        activeVariant.price_cents) /
                        activeVariant.list_price_cents) *
                        100,
                    )}
                    % OFF
                  </span>
                </div>
              )}
            <p className="text-lg font-bold tabular-nums text-foreground">
              {formatPriceCents(
                couponEstimatedPriceCents ?? activeVariant.price_cents,
                storeConfig.locale,
                storeConfig.currency,
              )}
            </p>
            {couponEstimatedPriceCents != null &&
              couponEstimatedPriceCents < activeVariant.price_cents && (
                <p className="text-[11px] text-primary font-medium tabular-nums">
                  Antes:{" "}
                  <s className="text-muted">
                    {formatPriceCents(
                      activeVariant.price_cents,
                      storeConfig.locale,
                      storeConfig.currency,
                    )}
                  </s>{" "}
                  con cupón
                </p>
              )}
            <p className="text-xs text-muted">
              {outOfStock
                ? "Sin stock por el momento"
                : `${activeVariant.stock} disponibles`}
            </p>
          </div>

          <button
            type="button"
            disabled={outOfStock}
            onClick={handleAdd}
            className="min-h-10 rounded-theme bg-primary px-4 py-2.5 text-xs font-semibold text-primary-foreground transition-colors hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-45 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            {outOfStock
              ? "Agotado"
              : justAdded
                ? "¡Agregado!"
                : "Agregar"}
          </button>
        </div>
      </div>
    </article>
  );
}


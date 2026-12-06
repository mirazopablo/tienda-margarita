"use client";

import Image from "next/image";
import { useState } from "react";
import { storeConfig } from "@/config/store.config";
import { resolveAssetUrl } from "@/services/api";
import { formatPriceCents, type Product, type ProductVariant } from "@/types/store";

interface ProductCardProps {
  product: Product;
  categoryName: string;
  priority?: boolean;
  onAddToCart: (product: Product, variant: ProductVariant) => void;
}

function formatVariantLabel(attributes: Record<string, string>): string {
  return Object.values(attributes).join(" · ");
}

export function ProductCard({
  product,
  categoryName,
  priority = false,
  onAddToCart,
}: ProductCardProps) {
  const variants = product.variants ?? [];
  const defaultVariant =
    variants.find((v) => v.stock > 0) ?? variants[0] ?? null;
  const [selectedId, setSelectedId] = useState<string>(defaultVariant?.id ?? "");
  const [justAdded, setJustAdded] = useState(false);
  const [imageFailed, setImageFailed] = useState(false);

  const activeVariant =
    variants.find((v) => v.id === selectedId) ?? defaultVariant;
  const primaryImage = product.images?.[0];

  if (!activeVariant) {
    return null;
  }

  const outOfStock = activeVariant.stock <= 0;

  function handleAdd() {
    if (!activeVariant || outOfStock) return;
    onAddToCart(product, activeVariant);
    setJustAdded(true);
    window.setTimeout(() => setJustAdded(false), 1200);
  }

  return (
    <article className="flex flex-col overflow-hidden rounded-theme border border-border bg-surface shadow-xs transition-shadow hover:shadow-md">
      <div className="relative flex aspect-4/3 items-center justify-center overflow-hidden bg-subtle/70">
        <span className="absolute top-3 left-3 z-10 rounded-full border border-border bg-surface/90 px-3 py-1 text-xs font-medium text-foreground">
          {categoryName}
        </span>

        {primaryImage && !imageFailed ? (
          <Image
            src={resolveAssetUrl(primaryImage.url)}
            alt={primaryImage.alt_text || product.name}
            fill
            unoptimized
            loading={priority ? "eager" : "lazy"}
            onError={() => setImageFailed(true)}
            className="object-cover"
          />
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
                    onClick={() => setSelectedId(variant.id)}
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
            <p className="text-lg font-bold text-foreground">
              {formatPriceCents(
                activeVariant.price_cents,
                storeConfig.locale,
                storeConfig.currency,
              )}
            </p>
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


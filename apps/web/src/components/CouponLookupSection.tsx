"use client";

import { useState, type FormEvent } from "react";
import { ApiError, lookupPublicCoupon } from "@/services/api";
import {
  formatPriceCents,
  type Promotion,
  type PromotionTargetProduct,
  type PublicCouponLookupResult,
} from "@/types/store";

interface CouponLookupSectionProps {
  onSelectProduct: (productName: string) => void;
}

function formatPromotionBenefit(promo: Promotion): string {
  if (promo.promo_type === "percentage" && promo.discount_percent) {
    return `${promo.discount_percent}% OFF`;
  }
  if (promo.promo_type === "fixed_amount" && promo.discount_cents) {
    return `${formatPriceCents(promo.discount_cents)} OFF`;
  }
  if (promo.promo_type === "buy_x_get_y" && promo.buy_qty && promo.pay_qty) {
    return `Llevá ${promo.buy_qty} pagá ${promo.pay_qty}`;
  }
  return promo.name;
}

function formatScopeLabel(promo: Promotion): string {
  if (promo.scope_type === "store") return "Válido en toda la tienda";
  if (promo.scope_type === "category") {
    const catName = promo.target_names?.[0];
    return catName ? `Categoría: ${catName}` : "Categoría seleccionada";
  }
  if (promo.scope_type === "variant") return "Variante seleccionada";
  return "Productos seleccionados";
}

export function CouponLookupSection({
  onSelectProduct,
}: CouponLookupSectionProps) {
  const [code, setCode] = useState("");
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [result, setResult] = useState<PublicCouponLookupResult | null>(null);

  async function handleLookup(e: FormEvent) {
    e.preventDefault();
    const clean = code.trim().toUpperCase();
    if (!clean) {
      setErrorMsg("Ingresá un código de cupón para consultar.");
      setResult(null);
      return;
    }

    setLoading(true);
    setErrorMsg(null);
    try {
      const data = await lookupPublicCoupon(clean);
      setResult(data);
    } catch (err) {
      setResult(null);
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No pudimos validar ese cupón en este momento.",
      );
    } finally {
      setLoading(false);
    }
  }

  function handleProductClick(product: PromotionTargetProduct) {
    onSelectProduct(product.name);
    const catalogEl = document.getElementById("catalog");
    catalogEl?.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  return (
    <section
      id="coupons"
      aria-labelledby="coupon-lookup-heading"
      className="mx-auto max-w-6xl px-4 pt-8 sm:pt-10"
    >
      <div className="rounded-theme border border-border bg-surface p-4 shadow-xs sm:p-6">
        <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
          <div>
            <h2
              id="coupon-lookup-heading"
              className="text-lg font-bold text-foreground sm:text-xl"
            >
              ¿Tenés un cupón de descuento?
            </h2>
            <p className="mt-1 text-xs text-muted sm:text-sm">
              Consultá tu código para ver el beneficio y los productos en los
              que aplica antes de armar tu carrito.
            </p>
          </div>

          <form
            onSubmit={handleLookup}
            className="flex w-full flex-col gap-2 sm:flex-row lg:w-auto lg:min-w-[360px]"
          >
            <label htmlFor="storefront-coupon-input" className="sr-only">
              Código de cupón
            </label>
            <input
              id="storefront-coupon-input"
              type="text"
              value={code}
              onChange={(e) => setCode(e.target.value.toUpperCase())}
              placeholder="Ej. VERANO20"
              autoComplete="off"
              className="w-full rounded-theme border border-border bg-background px-3.5 py-2 text-sm font-mono uppercase text-foreground placeholder:normal-case placeholder:font-sans focus:border-primary focus:outline-none"
            />
            <button
              type="submit"
              disabled={loading}
              className="shrink-0 rounded-theme bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground transition-colors hover:bg-primary-hover disabled:opacity-50 sm:text-sm"
            >
              {loading ? "Consultando..." : "Consultar cupón"}
            </button>
          </form>
        </div>

        {errorMsg && (
          <div
            role="alert"
            className="mt-4 rounded-theme border border-red-300 bg-red-50 px-3.5 py-2.5 text-xs text-red-800 sm:text-sm"
          >
            {errorMsg}
          </div>
        )}

        {result && (
          <div className="mt-4 rounded-theme border border-primary/25 bg-subtle/40 p-4">
            <div className="flex flex-wrap items-center gap-2">
              <span className="rounded-full bg-primary px-3 py-1 text-xs font-bold text-primary-foreground">
                {formatPromotionBenefit(result.promotion)}
              </span>
              <span className="rounded-full border border-border bg-surface px-2.5 py-0.5 font-mono text-xs font-semibold text-foreground">
                {result.coupon_code}
              </span>
              <span className="text-xs font-medium text-muted">
                {formatScopeLabel(result.promotion)}
              </span>
              {result.promotion.one_per_customer && (
                <span className="rounded-full bg-amber-100 px-2.5 py-0.5 text-[11px] font-semibold text-amber-800">
                  1 uso por cliente
                </span>
              )}
              {result.promotion.min_order_cents > 0 && (
                <span className="text-xs text-muted">
                  · Compra mínima:{" "}
                  <strong className="text-foreground">
                    {formatPriceCents(result.promotion.min_order_cents)}
                  </strong>
                </span>
              )}
            </div>

            {result.promotion.description && (
              <p className="mt-2 text-xs text-muted">
                {result.promotion.description}
              </p>
            )}

            <div className="mt-3">
              <p className="text-xs font-semibold text-foreground">
                Productos alcanzados ({result.eligible_products.length}):
              </p>
              {result.eligible_products.length === 0 ? (
                <p className="mt-1 text-xs text-muted">
                  No hay productos activos disponibles para este cupón en este
                  momento.
                </p>
              ) : (
                <ul className="mt-2 flex flex-wrap gap-2">
                  {result.eligible_products.map((prod) => (
                    <li key={prod.id}>
                      <button
                        type="button"
                        onClick={() => handleProductClick(prod)}
                        className="rounded-full border border-border bg-surface px-3 py-1 text-xs font-medium text-foreground transition-colors hover:border-primary hover:text-primary"
                      >
                        {prod.name}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        )}
      </div>
    </section>
  );
}


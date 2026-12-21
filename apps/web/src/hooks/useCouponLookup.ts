"use client";

import { useCallback, useMemo, useState } from "react";
import type {
  Product,
  Promotion,
  PublicCouponLookupResult,
} from "@/types/store";

export function isProductEligibleForPromotion(
  promo: Promotion,
  product: Product,
  eligibleIds?: ReadonlySet<string>,
): boolean {
  switch (promo.scope_type) {
    case "store":
      return true;
    case "category":
      return Boolean(promo.target_id && product.category_id === promo.target_id);
    case "product":
      if (promo.target_ids && promo.target_ids.length > 0) {
        return promo.target_ids.includes(product.id);
      }
      return Boolean(promo.target_id && product.id === promo.target_id);
    case "variant":
      if (promo.target_id && product.variants?.length) {
        return product.variants.some((v) => v.id === promo.target_id);
      }
      return eligibleIds ? eligibleIds.has(product.id) : false;
    default:
      return eligibleIds ? eligibleIds.has(product.id) : false;
  }
}

export function useCouponLookup(products: Product[]) {
  const [activeCouponLookup, setActiveCouponLookup] =
    useState<PublicCouponLookupResult | null>(null);
  const [onlyCouponProducts, setOnlyCouponProducts] = useState(false);

  const eligibleIds = useMemo(() => {
    if (!activeCouponLookup) return new Set<string>();
    const ids = new Set(
      activeCouponLookup.eligible_products.map((ep) => ep.id),
    );
    for (const product of products) {
      if (
        isProductEligibleForPromotion(
          activeCouponLookup.promotion,
          product,
          ids,
        )
      ) {
        ids.add(product.id);
      }
    }
    return ids;
  }, [activeCouponLookup, products]);

  const applyCouponLookup = useCallback((result: PublicCouponLookupResult) => {
    setActiveCouponLookup(result);
  }, []);

  const clearCoupon = useCallback(() => {
    setActiveCouponLookup(null);
    setOnlyCouponProducts(false);
  }, []);

  const isProductEligible = useCallback(
    (product: Product): boolean => {
      if (!activeCouponLookup) return false;
      return isProductEligibleForPromotion(
        activeCouponLookup.promotion,
        product,
        eligibleIds,
      );
    },
    [activeCouponLookup, eligibleIds],
  );

  return {
    activeCouponLookup,
    onlyCouponProducts,
    setOnlyCouponProducts,
    eligibleIds,
    eligibleCount: eligibleIds.size,
    applyCouponLookup,
    clearCoupon,
    isProductEligible,
  };
}


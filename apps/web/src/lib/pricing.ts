export type PricingMode = "markup" | "direct";

export interface PricingSummary {
  costCents: number | null;
  priceCents: number;
  profitCents: number | null;
  markupPercent: number | null;
  isLoss: boolean;
}

/**
 * Parses a user-entered monetary amount (in major units, e.g. pesos)
 * into non-negative integer cents. Returns null for empty or invalid input.
 */
export function parsePesosToCents(raw: string): number | null {
  const trimmed = raw.trim().replace(",", ".");
  if (trimmed === "") return null;
  const num = Number(trimmed);
  if (!Number.isFinite(num) || num < 0) return null;
  return Math.round(num * 100);
}

/**
 * Parses a user-entered markup percentage. Returns null for empty or invalid input.
 */
export function parseMarkupPercent(raw: string): number | null {
  const trimmed = raw.trim().replace(",", ".");
  if (trimmed === "") return null;
  const num = Number(trimmed);
  if (!Number.isFinite(num)) return null;
  return num;
}

/**
 * Formats integer cents as a clean editable string in major units (pesos).
 */
export function centsToPesosInput(cents: number | null | undefined): string {
  if (cents == null || !Number.isFinite(cents)) return "";
  const pesos = cents / 100;
  return Number.isInteger(pesos) ? String(pesos) : pesos.toFixed(2);
}

/**
 * Computes sale price in cents from cost and markup percentage:
 *   price = cost * (1 + markupPercent / 100)
 * Default roundingStepCents = 100 rounds to the nearest whole unit ($1).
 */
export function calculatePriceFromMarkup(
  costCents: number,
  markupPercent: number,
  roundingStepCents = 100,
): number {
  const raw = Math.round(costCents * (1 + markupPercent / 100));
  if (raw <= 0) return 0;
  if (roundingStepCents <= 0) return raw;
  return Math.max(0, Math.round(raw / roundingStepCents) * roundingStepCents);
}

/**
 * Computes markup percentage from cost and sale price:
 *   markupPercent = ((price - cost) / cost) * 100
 * Returns null if cost is null or <= 0 to avoid division by zero.
 */
export function calculateMarkupFromPrice(
  costCents: number | null | undefined,
  priceCents: number,
): number | null {
  if (costCents == null || costCents <= 0) return null;
  const pct = ((priceCents - costCents) / costCents) * 100;
  return Math.round(pct * 100) / 100;
}

/**
 * Computes profit in cents, markup percentage, and loss indicator.
 */
export function computePricingSummary(
  costCents: number | null | undefined,
  priceCents: number,
): PricingSummary {
  if (costCents == null || !Number.isFinite(costCents)) {
    return {
      costCents: null,
      priceCents,
      profitCents: null,
      markupPercent: null,
      isLoss: false,
    };
  }
  const profitCents = priceCents - costCents;
  const markupPercent = calculateMarkupFromPrice(costCents, priceCents);
  return {
    costCents,
    priceCents,
    profitCents,
    markupPercent,
    isLoss: profitCents < 0,
  };
}

/**
 * Formats a markup percentage for display (e.g. "+50%", "-12.5%").
 */
export function formatMarkupPercent(markupPercent: number | null): string {
  if (markupPercent == null || !Number.isFinite(markupPercent)) return "—";
  const sign = markupPercent > 0 ? "+" : "";
  const formatted = Number.isInteger(markupPercent)
    ? String(markupPercent)
    : markupPercent.toFixed(1).replace(/\.0$/, "");
  return `${sign}${formatted}%`;
}


"use client";

import Image from "next/image";
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import {
  ApiError,
  adminCreateExpressOrder,
  adminGetVariantByCode,
  adminSyncCatalog,
  resolveAssetUrl,
} from "@/services/api";
import {
  formatPriceCents,
  type CatalogSyncItem,
  type ExpressOrderChannel,
  type ExpressPaymentMethod,
} from "@/types/store";

type SyncStatus = "idle" | "syncing" | "synced" | "error";

interface CartEntry {
  variantId: string;
  quantity: number;
}

const SYNC_COOLDOWN_MS = 2000;

function generateIdempotencyKey(): string {
  if (
    typeof crypto !== "undefined" &&
    typeof crypto.randomUUID === "function"
  ) {
    return crypto.randomUUID();
  }
  return "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (c) => {
    const r = Math.floor(Math.random() * 16);
    const v = c === "x" ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

function formatSyncTime(date: Date): string {
  return date.toLocaleTimeString("es-AR", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

function formatVariantAttributes(attributes: Record<string, string>): string {
  const entries = Object.entries(attributes ?? {}).filter(
    ([, val]) => String(val ?? "").trim() !== "",
  );
  if (entries.length === 0) return "";
  return entries.map(([k, v]) => `${k}: ${v}`).join(" · ");
}

export function AdminQuickSalesTab() {
  const [itemsByVariant, setItemsByVariant] = useState<
    Record<string, CatalogSyncItem>
  >({});
  const [initialLoading, setInitialLoading] = useState(true);
  const [syncStatus, setSyncStatus] = useState<SyncStatus>("idle");
  const [syncNotice, setSyncNotice] = useState<string | null>(null);
  const [lastSyncedAt, setLastSyncedAt] = useState<Date | null>(null);

  const [searchQuery, setSearchQuery] = useState("");
  const [useListPrice, setUseListPrice] = useState(false);
  const [cart, setCart] = useState<CartEntry[]>([]);
  const [paymentMethod, setPaymentMethod] =
    useState<ExpressPaymentMethod>("cash");
  const [channel, setChannel] = useState<ExpressOrderChannel>("pos");
  const [notes, setNotes] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [saleError, setSaleError] = useState<string | null>(null);
  const [saleSuccess, setSaleSuccess] = useState<string | null>(null);

  const serverTimeRef = useRef<string | undefined>(undefined);
  const syncingRef = useRef(false);
  const lastAttemptAtRef = useRef(0);

  const syncCatalog = useCallback(async (forceFull = false) => {
    const now = Date.now();
    if (syncingRef.current) return;
    if (!forceFull && now - lastAttemptAtRef.current < SYNC_COOLDOWN_MS) {
      return;
    }

    syncingRef.current = true;
    lastAttemptAtRef.current = now;
    setSyncStatus("syncing");

    try {
      const cursor = forceFull ? undefined : serverTimeRef.current;
      const res = await adminSyncCatalog(cursor);

      setItemsByVariant((prev) => {
        if (!res.incremental) {
          const next: Record<string, CatalogSyncItem> = {};
          for (const item of res.items) {
            next[item.variant_id] = item;
          }
          return next;
        }

        const next = { ...prev };
        const deletedProducts = new Set(res.deleted_product_ids ?? []);
        const deletedVariants = new Set(res.deleted_variant_ids ?? []);

        for (const [variantId, existing] of Object.entries(next)) {
          if (
            deletedVariants.has(variantId) ||
            deletedProducts.has(existing.product_id)
          ) {
            delete next[variantId];
          }
        }
        for (const item of res.items) {
          if (
            deletedVariants.has(item.variant_id) ||
            deletedProducts.has(item.product_id)
          ) {
            delete next[item.variant_id];
          } else {
            next[item.variant_id] = item;
          }
        }
        return next;
      });

      serverTimeRef.current = res.server_time;
      setLastSyncedAt(new Date());
      setSyncStatus("synced");
      setSyncNotice(null);
    } catch {
      setSyncStatus("error");
      setSyncNotice(
        "No se pudo actualizar con el servidor. Mostrando los últimos precios y stock disponibles.",
      );
    } finally {
      syncingRef.current = false;
      setInitialLoading(false);
    }
  }, []);

  // Sync automatically when mounting Ventas Rápidas.
  useEffect(() => {
    void syncCatalog(true);
  }, [syncCatalog]);

  // Re-sync automatically when returning focus or visibility to the tab/window.
  useEffect(() => {
    function handleFocus() {
      void syncCatalog(false);
    }
    function handleVisibilityChange() {
      if (document.visibilityState === "visible") {
        void syncCatalog(false);
      }
    }

    window.addEventListener("focus", handleFocus);
    document.addEventListener("visibilitychange", handleVisibilityChange);
    return () => {
      window.removeEventListener("focus", handleFocus);
      document.removeEventListener("visibilitychange", handleVisibilityChange);
    };
  }, [syncCatalog]);

  const activeItems = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return Object.values(itemsByVariant)
      .filter((item) => item.is_active && item.product_is_active)
      .filter((item) => {
        if (!q) return true;
        return (
          item.product_name.toLowerCase().includes(q) ||
          item.sku.toLowerCase().includes(q) ||
          (item.barcode ?? "").toLowerCase().includes(q)
        );
      })
      .sort((a, b) => a.product_name.localeCompare(b.product_name, "es"));
  }, [itemsByVariant, searchQuery]);

  function getEffectiveUnitPrice(item: CatalogSyncItem): number {
    if (
      useListPrice &&
      item.list_price_cents != null &&
      item.list_price_cents > 0
    ) {
      return item.list_price_cents;
    }
    return item.price_cents;
  }

  function addToCart(variantId: string) {
    setSaleError(null);
    setSaleSuccess(null);
    setCart((prev) => {
      const existing = prev.find((c) => c.variantId === variantId);
      if (existing) {
        return prev.map((c) =>
          c.variantId === variantId ? { ...c, quantity: c.quantity + 1 } : c,
        );
      }
      return [...prev, { variantId, quantity: 1 }];
    });
  }

  async function handleSearchKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key !== "Enter") return;
    const code = searchQuery.trim();
    if (!code) return;
    e.preventDefault();

    const normalized = code.toLowerCase();
    const localMatch = Object.values(itemsByVariant).find(
      (item) =>
        item.is_active &&
        item.product_is_active &&
        ((item.barcode ?? "").toLowerCase() === normalized ||
          item.sku.toLowerCase() === normalized),
    );

    if (localMatch) {
      addToCart(localMatch.variant_id);
      setSearchQuery("");
      return;
    }

    try {
      const lookup = await adminGetVariantByCode(code);
      const syncedItem: CatalogSyncItem = {
        product_id: lookup.product.id,
        product_name: lookup.product.name,
        product_is_active: lookup.product.is_active,
        variant_id: lookup.variant.id,
        sku: lookup.variant.sku,
        barcode: lookup.variant.barcode ?? null,
        price_cents: lookup.variant.price_cents,
        list_price_cents: lookup.variant.list_price_cents ?? null,
        stock: lookup.variant.stock,
        min_stock: lookup.variant.min_stock ?? 0,
        attributes: lookup.variant.attributes ?? {},
        image_url: lookup.primary_image_url || null,
        is_active: lookup.variant.is_active,
        updated_at: lookup.variant.updated_at,
      };
      setItemsByVariant((prev) => ({
        ...prev,
        [syncedItem.variant_id]: syncedItem,
      }));
      addToCart(syncedItem.variant_id);
      setSearchQuery("");
    } catch {
      setSaleError(`No se encontró una variante con el código "${code}".`);
    }
  }

  function updateCartQuantity(variantId: string, delta: number) {
    setSaleError(null);
    setCart((prev) =>
      prev
        .map((c) =>
          c.variantId === variantId
            ? { ...c, quantity: c.quantity + delta }
            : c,
        )
        .filter((c) => c.quantity > 0),
    );
  }

  const resolvedCart = useMemo(() => {
    return cart
      .map((entry) => {
        const item = itemsByVariant[entry.variantId];
        if (!item) return null;
        const unitPrice = getEffectiveUnitPrice(item);
        return {
          ...entry,
          item,
          unitPrice,
          subtotal: unitPrice * entry.quantity,
          exceedsStock: entry.quantity > item.stock,
        };
      })
      .filter((row): row is NonNullable<typeof row> => row !== null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cart, itemsByVariant, useListPrice]);

  const cartTotalCents = useMemo(
    () => resolvedCart.reduce((acc, row) => acc + row.subtotal, 0),
    [resolvedCart],
  );

  const hasStockWarning = resolvedCart.some((row) => row.exceedsStock);

  async function handleSubmitSale() {
    if (resolvedCart.length === 0 || submitting) return;
    setSubmitting(true);
    setSaleError(null);
    setSaleSuccess(null);

    try {
      const order = await adminCreateExpressOrder({
        idempotency_key: generateIdempotencyKey(),
        payment_method: paymentMethod,
        channel,
        notes: notes.trim() || undefined,
        items: resolvedCart.map((row) => ({
          variant_id: row.variantId,
          quantity: row.quantity,
          unit_price_cents: row.unitPrice,
        })),
      });

      setCart([]);
      setNotes("");
      setSaleSuccess(
        `Venta rápida registrada (${order.order_number}) por ${formatPriceCents(order.total_cents)}.`,
      );
      await syncCatalog(false);
    } catch (err) {
      if (err instanceof ApiError) {
        setSaleError(err.message);
      } else {
        setSaleError("No se pudo registrar la venta rápida. Reintentá.");
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <section className="mt-6 space-y-5">
      {/* Subtle non-blocking sync status bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-theme border border-border bg-surface px-4 py-3">
        <div>
          <h2 className="text-base font-semibold">Ventas Rápidas (Caja POS)</h2>
          <p className="text-xs text-muted">
            Precios y stock sincronizados automáticamente con el servidor al
            ingresar o volver a la pestaña.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div
            role="status"
            aria-live="polite"
            className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium tabular-nums ${
              syncStatus === "error"
                ? "bg-amber-50 text-amber-800 border border-amber-200"
                : syncStatus === "syncing"
                  ? "bg-blue-50 text-blue-700 border border-blue-200"
                  : "bg-emerald-50 text-emerald-700 border border-emerald-200"
            }`}
          >
            <span
              className={`h-2 w-2 rounded-full ${
                syncStatus === "error"
                  ? "bg-amber-500"
                  : syncStatus === "syncing"
                    ? "animate-pulse bg-blue-500"
                    : "bg-emerald-500"
              }`}
            />
            {syncStatus === "syncing" && "Sincronizando precios y stock…"}
            {syncStatus === "synced" &&
              (lastSyncedAt
                ? `Al día · ${formatSyncTime(lastSyncedAt)}`
                : "Precios y stock al día")}
            {syncStatus === "error" && "Sin conexión reciente"}
            {syncStatus === "idle" && "Listo"}
          </div>

          <button
            type="button"
            onClick={() => void syncCatalog(false)}
            disabled={syncStatus === "syncing"}
            className="rounded-md border border-border px-2.5 py-1 text-xs font-medium hover:bg-subtle disabled:opacity-50"
          >
            {syncStatus === "syncing" ? "Sincronizando…" : "Sincronizar"}
          </button>
        </div>
      </div>

      {syncNotice && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900"
        >
          <span>{syncNotice}</span>
          <button
            type="button"
            onClick={() => void syncCatalog(false)}
            className="font-semibold underline hover:no-underline"
          >
            Reintentar ahora
          </button>
        </div>
      )}

      {saleError && (
        <div
          role="alert"
          className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-xs text-red-800"
        >
          {saleError}
        </div>
      )}

      {saleSuccess && (
        <div
          role="status"
          className="rounded-md border border-emerald-300 bg-emerald-50 px-3 py-2 text-xs text-emerald-900"
        >
          {saleSuccess}
        </div>
      )}

      <div className="grid gap-6 lg:grid-cols-3">
        {/* Catalog picker */}
        <div className="space-y-4 lg:col-span-2">
          <div className="flex flex-wrap items-center gap-3">
            <input
              type="search"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              onKeyDown={(e) => void handleSearchKeyDown(e)}
              placeholder="Buscar o escanear código de barras / SKU (Enter para agregar)…"
              aria-label="Buscar producto por nombre, SKU o código de barras"
              className="min-w-[220px] flex-1 rounded-md border border-border bg-surface px-3 py-2 text-sm"
            />
            <label className="inline-flex items-center gap-2 text-xs font-medium text-foreground">
              <input
                type="checkbox"
                checked={useListPrice}
                onChange={(e) => setUseListPrice(e.target.checked)}
                className="h-4 w-4 rounded border-border"
              />
              Usar precio de lista
            </label>
          </div>

          {initialLoading ? (
            <div className="rounded-theme border border-border bg-surface p-8 text-center text-sm text-muted">
              Cargando catálogo de Ventas Rápidas…
            </div>
          ) : activeItems.length === 0 ? (
            <div className="rounded-theme border border-border bg-surface p-8 text-center text-sm text-muted">
              No se encontraron variantes activas para mostrar.
            </div>
          ) : (
            <div className="grid gap-3 sm:grid-cols-2">
              {activeItems.map((item) => {
                const effectivePrice = getEffectiveUnitPrice(item);
                const attrLabel = formatVariantAttributes(item.attributes);
                const outOfStock = item.stock <= 0;
                const lowStock = item.stock > 0 && item.stock <= item.min_stock;
                const inCartQty =
                  cart.find((c) => c.variantId === item.variant_id)?.quantity ??
                  0;

                return (
                  <div
                    key={item.variant_id}
                    className="flex flex-col justify-between gap-3 rounded-theme border border-border bg-surface p-3.5"
                  >
                    <div className="flex items-start gap-3">
                      {item.image_url && (
                        <div className="relative h-12 w-12 shrink-0 overflow-hidden rounded border border-border bg-subtle">
                          <Image
                            src={resolveAssetUrl(item.image_url)}
                            alt={item.product_name}
                            fill
                            unoptimized
                            className="object-cover"
                          />
                        </div>
                      )}
                      <div className="min-w-0 flex-1 space-y-1">
                        <div className="flex items-start justify-between gap-2">
                          <h3 className="text-sm font-semibold leading-snug">
                            {item.product_name}
                          </h3>
                          <span
                            className={`shrink-0 rounded-full px-2 py-0.5 text-[11px] font-medium tabular-nums ${
                              outOfStock
                                ? "bg-red-50 text-red-700"
                                : lowStock
                                  ? "bg-amber-50 text-amber-800"
                                  : "bg-subtle text-muted"
                            }`}
                          >
                            {outOfStock ? "Sin stock" : `Stock: ${item.stock}`}
                          </span>
                        </div>
                        <p className="text-xs text-muted">
                          SKU: {item.sku}
                          {attrLabel ? ` · ${attrLabel}` : ""}
                          {item.barcode ? ` · EAN: ${item.barcode}` : ""}
                        </p>
                      </div>
                    </div>

                    <div className="flex items-center justify-between gap-2 pt-1">
                      <span className="text-sm font-bold tabular-nums">
                        {formatPriceCents(effectivePrice)}
                      </span>
                      <button
                        type="button"
                        onClick={() => addToCart(item.variant_id)}
                        className="rounded-md bg-primary px-3 py-1.5 text-xs font-semibold text-primary-foreground hover:opacity-90"
                      >
                        {inCartQty > 0 ? `Agregar (${inCartQty})` : "+ Agregar"}
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        {/* Express Cart / Checkout */}
        <aside className="h-fit space-y-4 rounded-theme border border-border bg-surface p-4">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold">Ticket actual</h3>
            {resolvedCart.length > 0 && (
              <button
                type="button"
                onClick={() => setCart([])}
                className="text-xs text-muted hover:text-foreground"
              >
                Vaciar
              </button>
            )}
          </div>

          {resolvedCart.length === 0 ? (
            <p className="py-6 text-center text-xs text-muted">
              Agregá productos desde el listado para registrar una venta rápida.
            </p>
          ) : (
            <ul className="divide-y divide-border">
              {resolvedCart.map((row) => (
                <li
                  key={row.variantId}
                  className="flex items-start justify-between gap-2 py-2.5 text-xs"
                >
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">
                      {row.item.product_name}
                    </p>
                    <p className="text-muted tabular-nums">
                      {formatPriceCents(row.unitPrice)} c/u
                    </p>
                    {row.exceedsStock && (
                      <p className="mt-0.5 font-medium text-amber-700">
                        Supera stock actual ({row.item.stock})
                      </p>
                    )}
                  </div>

                  <div className="flex items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => updateCartQuantity(row.variantId, -1)}
                      aria-label={`Quitar uno de ${row.item.product_name}`}
                      className="h-6 w-6 rounded border border-border text-center font-semibold hover:bg-subtle"
                    >
                      -
                    </button>
                    <span className="w-5 text-center font-semibold tabular-nums">
                      {row.quantity}
                    </span>
                    <button
                      type="button"
                      onClick={() => updateCartQuantity(row.variantId, 1)}
                      aria-label={`Sumar uno de ${row.item.product_name}`}
                      className="h-6 w-6 rounded border border-border text-center font-semibold hover:bg-subtle"
                    >
                      +
                    </button>
                  </div>
                </li>
              ))}
            </ul>
          )}

          {hasStockWarning && (
            <p className="rounded border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-[11px] text-amber-900">
              Hay ítems que superan el stock actual. Si confirmás, la venta se
              registrará con marca de conflicto de stock para revisión.
            </p>
          )}

          <div className="space-y-3 border-t border-border pt-3">
            <div className="grid grid-cols-2 gap-2">
              <label className="space-y-1 text-xs">
                <span className="text-muted">Medio de pago</span>
                <select
                  value={paymentMethod}
                  onChange={(e) =>
                    setPaymentMethod(e.target.value as ExpressPaymentMethod)
                  }
                  className="w-full rounded-md border border-border bg-surface px-2 py-1.5 text-xs"
                >
                  <option value="cash">Efectivo</option>
                  <option value="transfer">Transferencia</option>
                  <option value="mp">Mercado Pago</option>
                  <option value="card">Tarjeta</option>
                </select>
              </label>

              <label className="space-y-1 text-xs">
                <span className="text-muted">Canal</span>
                <select
                  value={channel}
                  onChange={(e) =>
                    setChannel(e.target.value as ExpressOrderChannel)
                  }
                  className="w-full rounded-md border border-border bg-surface px-2 py-1.5 text-xs"
                >
                  <option value="pos">Local (POS)</option>
                  <option value="fair_offline">Feria</option>
                  <option value="dm">Mensaje / DM</option>
                </select>
              </label>
            </div>

            <label className="block space-y-1 text-xs">
              <span className="text-muted">Nota (opcional)</span>
              <input
                type="text"
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                placeholder="Ej. Cliente en mostrador"
                className="w-full rounded-md border border-border bg-surface px-2.5 py-1.5 text-xs"
              />
            </label>

            <div className="flex items-center justify-between text-sm font-bold tabular-nums">
              <span>Total</span>
              <span>{formatPriceCents(cartTotalCents)}</span>
            </div>

            <button
              type="button"
              disabled={resolvedCart.length === 0 || submitting}
              onClick={() => void handleSubmitSale()}
              className="w-full rounded-theme bg-primary px-4 py-2.5 text-sm font-semibold text-primary-foreground hover:opacity-90 disabled:opacity-50"
            >
              {submitting ? "Registrando venta…" : "Cobrar venta rápida"}
            </button>
          </div>
        </aside>
      </div>
    </section>
  );
}


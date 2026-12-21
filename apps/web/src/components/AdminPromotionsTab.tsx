"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { parsePesosToCents } from "@/lib/pricing";
import {
  ApiError,
  adminCreatePromotion,
  adminDeletePromotion,
  adminListCategories,
  adminListProducts,
  adminListPromotions,
  adminUpdatePromotion,
} from "@/services/api";
import {
  formatPriceCents,
  type Category,
  type Product,
  type PromoChannelScope,
  type PromoScopeType,
  type PromoType,
  type Promotion,
} from "@/types/store";

const PROMO_TYPE_LABELS: Record<PromoType, string> = {
  percentage: "Porcentaje (%)",
  fixed_amount: "Monto fijo ($)",
  buy_x_get_y: "Llevá X pagá Y (ej. 3x2)",
};

const SCOPE_LABELS: Record<PromoScopeType, string> = {
  store: "Toda la tienda",
  category: "Categoría",
  product: "Producto",
  variant: "Variante",
};

const CHANNEL_LABELS: Record<PromoChannelScope, string> = {
  all: "Web y Presencial",
  web_only: "Solo Tienda Web",
  pos_only: "Solo Presencial",
};

function normalizeSearchText(value: string): string {
  return value
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .trim();
}

export function AdminPromotionsTab({ userRole }: { userRole: string }) {
  const isAdmin = userRole === "admin";
  const [promotions, setPromotions] = useState<Promotion[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  // Create form
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [promoType, setPromoType] = useState<PromoType>("percentage");
  const [scopeType, setScopeType] = useState<PromoScopeType>("store");
  const [targetId, setTargetId] = useState("");
  const [targetIds, setTargetIds] = useState<string[]>([]);
  const [channelScope, setChannelScope] = useState<PromoChannelScope>("all");
  const [code, setCode] = useState("");
  const [discountPercent, setDiscountPercent] = useState("15");
  const [discountPesos, setDiscountPesos] = useState("");
  const [buyQty, setBuyQty] = useState("3");
  const [payQty, setPayQty] = useState("2");
  const [minOrderPesos, setMinOrderPesos] = useState("");
  const [maxUses, setMaxUses] = useState("");
  const [onePerCustomer, setOnePerCustomer] = useState(false);
  const [startsAt, setStartsAt] = useState("");
  const [endsAt, setEndsAt] = useState("");
  const [creating, setCreating] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [editingPromo, setEditingPromo] = useState<Promotion | null>(null);
  const [productSearch, setProductSearch] = useState("");
  const formRef = useRef<HTMLFormElement | null>(null);

  const sortedProducts = useMemo(
    () =>
      [...products].sort((a, b) =>
        a.name.localeCompare(b.name, "es", { sensitivity: "base" }),
      ),
    [products],
  );

  const filteredProducts = useMemo(() => {
    const query = normalizeSearchText(productSearch);
    if (!query) return sortedProducts;
    return sortedProducts.filter((p) =>
      normalizeSearchText(p.name).includes(query),
    );
  }, [sortedProducts, productSearch]);

  const selectedProducts = useMemo(() => {
    const map = new Map(products.map((p) => [p.id, p]));
    return targetIds
      .map((id) => map.get(id))
      .filter((p): p is Product => Boolean(p));
  }, [products, targetIds]);

  const reloadPromotions = useCallback(async () => {
    setErrorMsg(null);
    try {
      const data = await adminListPromotions();
      setPromotions(data);
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudieron cargar las promociones.",
      );
    }
  }, []);

  useEffect(() => {
    let active = true;
    async function init() {
      try {
        const [promos, cats, prods] = await Promise.all([
          adminListPromotions(),
          adminListCategories().catch(() => []),
          adminListProducts().catch(() => []),
        ]);
        if (!active) return;
        setPromotions(promos);
        setCategories(cats);
        setProducts(prods);
      } catch (err) {
        if (!active) return;
        setErrorMsg(
          err instanceof ApiError
            ? err.message
            : "No se pudieron cargar las promociones.",
        );
      } finally {
        if (active) setLoading(false);
      }
    }
    void init();
    return () => {
      active = false;
    };
  }, []);

  function formatIsoToDatetimeLocal(iso?: string | null): string {
    if (!iso) return "";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return "";
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }

  function resetForm() {
    setEditingPromo(null);
    setName("");
    setDescription("");
    setPromoType("percentage");
    setScopeType("store");
    setTargetId("");
    setTargetIds([]);
    setProductSearch("");
    setChannelScope("all");
    setCode("");
    setDiscountPercent("15");
    setDiscountPesos("");
    setBuyQty("3");
    setPayQty("2");
    setMinOrderPesos("");
    setMaxUses("");
    setOnePerCustomer(false);
    setStartsAt("");
    setEndsAt("");
  }

  function handleStartEdit(promo: Promotion) {
    setErrorMsg(null);
    setEditingPromo(promo);
    setName(promo.name);
    setDescription(promo.description ?? "");
    setPromoType(promo.promo_type);
    setScopeType(promo.scope_type);
    setTargetId(promo.target_id ?? "");
    setTargetIds(
      promo.scope_type === "product"
        ? promo.target_ids && promo.target_ids.length > 0
          ? promo.target_ids
          : promo.target_id
            ? [promo.target_id]
            : []
        : [],
    );
    setChannelScope(promo.channel_scope);
    setCode(promo.code ?? "");
    setDiscountPercent(
      promo.discount_percent != null ? String(promo.discount_percent) : "15",
    );
    setDiscountPesos(
      promo.discount_cents != null ? String(promo.discount_cents / 100) : "",
    );
    setBuyQty(promo.buy_qty != null ? String(promo.buy_qty) : "3");
    setPayQty(promo.pay_qty != null ? String(promo.pay_qty) : "2");
    setMinOrderPesos(
      promo.min_order_cents > 0 ? String(promo.min_order_cents / 100) : "",
    );
    setMaxUses(promo.max_uses != null ? String(promo.max_uses) : "");
    setOnePerCustomer(Boolean(promo.one_per_customer));
    setStartsAt(formatIsoToDatetimeLocal(promo.starts_at));
    setEndsAt(formatIsoToDatetimeLocal(promo.ends_at));
    formRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!isAdmin || !name.trim()) return;
    if (scopeType === "product" && targetIds.length === 0) {
      setErrorMsg("Seleccioná al menos un producto para el alcance por producto.");
      return;
    }
    setCreating(true);
    setErrorMsg(null);
    const payload = {
      name: name.trim(),
      description: description.trim(),
      promo_type: promoType,
      scope_type: scopeType,
      target_id:
        scopeType === "store"
          ? null
          : scopeType === "product"
            ? (targetIds[0] ?? null)
            : targetId || null,
      target_ids: scopeType === "product" ? targetIds : [],
      channel_scope: channelScope,
      code: code.trim() ? code.trim().toUpperCase() : null,
      discount_percent:
        promoType === "percentage" ? Number(discountPercent) || null : null,
      discount_cents:
        promoType === "fixed_amount" ? parsePesosToCents(discountPesos) : null,
      buy_qty: promoType === "buy_x_get_y" ? Number(buyQty) || null : null,
      pay_qty: promoType === "buy_x_get_y" ? Number(payQty) || null : null,
      min_order_cents: parsePesosToCents(minOrderPesos) ?? 0,
      max_uses: maxUses.trim() ? Number(maxUses) || null : null,
      one_per_customer: onePerCustomer,
      starts_at: startsAt ? new Date(startsAt).toISOString() : null,
      ends_at: endsAt ? new Date(endsAt).toISOString() : null,
      is_active: editingPromo ? editingPromo.is_active : true,
    };

    try {
      if (editingPromo) {
        await adminUpdatePromotion(editingPromo.id, payload);
      } else {
        await adminCreatePromotion(payload);
      }

      resetForm();
      await reloadPromotions();
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : editingPromo
            ? "No se pudo actualizar la promoción."
            : "No se pudo crear la promoción.",
      );
    } finally {
      setCreating(false);
    }
  }

  async function handleToggleActive(promo: Promotion) {
    if (!isAdmin) return;
    setBusyId(promo.id);
    setErrorMsg(null);
    try {
      await adminUpdatePromotion(promo.id, {
        name: promo.name,
        description: promo.description ?? "",
        promo_type: promo.promo_type,
        scope_type: promo.scope_type,
        target_id: promo.target_id ?? null,
        target_ids: promo.target_ids ?? [],
        channel_scope: promo.channel_scope,
        code: promo.code ?? null,
        discount_percent: promo.discount_percent ?? null,
        discount_cents: promo.discount_cents ?? null,
        buy_qty: promo.buy_qty ?? null,
        pay_qty: promo.pay_qty ?? null,
        min_order_cents: promo.min_order_cents,
        max_uses: promo.max_uses ?? null,
        one_per_customer: promo.one_per_customer,
        starts_at: promo.starts_at ?? null,
        ends_at: promo.ends_at ?? null,
        is_active: !promo.is_active,
      });
      await reloadPromotions();
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudo actualizar la promoción.",
      );
    } finally {
      setBusyId(null);
    }
  }

  async function handleDelete(promo: Promotion) {
    if (!isAdmin) return;
    if (!window.confirm(`¿Eliminar la promoción "${promo.name}"?`)) return;
    setBusyId(promo.id);
    setErrorMsg(null);
    try {
      await adminDeletePromotion(promo.id);
      await reloadPromotions();
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudo eliminar la promoción.",
      );
    } finally {
      setBusyId(null);
    }
  }

  function formatRuleSummary(p: Promotion): string {
    if (p.promo_type === "percentage" && p.discount_percent) {
      return `${p.discount_percent}% OFF`;
    }
    if (p.promo_type === "fixed_amount" && p.discount_cents) {
      return `${formatPriceCents(p.discount_cents)} OFF`;
    }
    if (p.promo_type === "buy_x_get_y" && p.buy_qty && p.pay_qty) {
      return `Llevá ${p.buy_qty} pagá ${p.pay_qty}`;
    }
    return PROMO_TYPE_LABELS[p.promo_type];
  }

  return (
    <section className="mt-6 space-y-6">
      {errorMsg && (
        <div
          role="alert"
          className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-xs text-red-800"
        >
          {errorMsg}
        </div>
      )}

      {isAdmin && (
        <form
          ref={formRef}
          onSubmit={handleSubmit}
          className="space-y-4 rounded-theme border border-border bg-surface p-5"
        >
          <div>
            <h2 className="text-lg font-bold text-foreground">
              {editingPromo
                ? `Editando: ${editingPromo.name}`
                : "Nueva promoción o cupón"}
            </h2>
            <p className="mt-0.5 text-xs text-muted">
              Dejá el código vacío para que aplique de forma automática en la tienda, o ingresá un código para crear un cupón.
            </p>
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            <label className="text-xs">
              <span className="block text-muted">Nombre *</span>
              <input
                type="text"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Ej. 15% OFF Lanzamiento"
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
              />
            </label>

            <label className="text-xs">
              <span className="block text-muted">Tipo de beneficio</span>
              <select
                value={promoType}
                onChange={(e) => setPromoType(e.target.value as PromoType)}
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
              >
                <option value="percentage">Porcentaje (%)</option>
                <option value="fixed_amount">Monto fijo ($)</option>
                <option value="buy_x_get_y">Llevá X pagá Y (ej. 3x2)</option>
              </select>
            </label>

            <label className="text-xs">
              <span className="block text-muted">Código de cupón (opcional)</span>
              <input
                type="text"
                value={code}
                onChange={(e) => setCode(e.target.value.toUpperCase())}
                placeholder="Ej. BIENVENIDA10"
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm uppercase placeholder:normal-case"
              />
            </label>
          </div>

          <div className="grid gap-3 sm:grid-cols-4">
            {promoType === "percentage" && (
              <label className="text-xs">
                <span className="block text-muted">Descuento (%) *</span>
                <input
                  type="number"
                  required
                  min="0.01"
                  max="100"
                  step="any"
                  value={discountPercent}
                  onChange={(e) => setDiscountPercent(e.target.value)}
                  className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
                />
              </label>
            )}

            {promoType === "fixed_amount" && (
              <label className="text-xs">
                <span className="block text-muted">Descuento (pesos) *</span>
                <input
                  type="number"
                  required
                  min="1"
                  step="any"
                  value={discountPesos}
                  onChange={(e) => setDiscountPesos(e.target.value)}
                  placeholder="Ej. 5000"
                  className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
                />
              </label>
            )}

            {promoType === "buy_x_get_y" && (
              <>
                <label className="text-xs">
                  <span className="block text-muted">Lleva (unidades) *</span>
                  <input
                    type="number"
                    required
                    min="2"
                    value={buyQty}
                    onChange={(e) => setBuyQty(e.target.value)}
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
                  />
                </label>
                <label className="text-xs">
                  <span className="block text-muted">Paga (unidades) *</span>
                  <input
                    type="number"
                    required
                    min="1"
                    value={payQty}
                    onChange={(e) => setPayQty(e.target.value)}
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
                  />
                </label>
              </>
            )}

            <label className="text-xs">
              <span className="block text-muted">Alcance</span>
              <select
                value={scopeType}
                onChange={(e) => {
                  setScopeType(e.target.value as PromoScopeType);
                  setTargetId("");
                  setTargetIds([]);
                }}
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
              >
                <option value="store">Toda la tienda</option>
                <option value="category">Categoría específica</option>
                <option value="product">Productos específicos</option>
              </select>
            </label>

            {scopeType === "category" && (
              <label className="text-xs">
                <span className="block text-muted">Categoría *</span>
                <select
                  required
                  value={targetId}
                  onChange={(e) => setTargetId(e.target.value)}
                  className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                >
                  <option value="">Seleccionar...</option>
                  {categories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
              </label>
            )}

            {scopeType === "product" && (
              <div className="text-xs sm:col-span-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="text-muted">
                    Productos alcanzados * ({targetIds.length} seleccionados)
                  </span>
                  <div className="flex items-center gap-2">
                    {filteredProducts.length > 0 && (
                      <button
                        type="button"
                        onClick={() =>
                          setTargetIds((prev) => {
                            const next = new Set(prev);
                            for (const p of filteredProducts) next.add(p.id);
                            return Array.from(next);
                          })
                        }
                        className="text-[11px] font-semibold text-primary hover:underline"
                      >
                        Seleccionar visibles ({filteredProducts.length})
                      </button>
                    )}
                    {targetIds.length > 0 && (
                      <button
                        type="button"
                        onClick={() => setTargetIds([])}
                        className="text-[11px] font-medium text-muted hover:text-foreground"
                      >
                        Limpiar
                      </button>
                    )}
                  </div>
                </div>

                {selectedProducts.length > 0 && (
                  <div className="mt-1.5 flex flex-wrap gap-1.5">
                    {selectedProducts.map((p) => (
                      <span
                        key={p.id}
                        className="inline-flex items-center gap-1 rounded-full border border-primary/30 bg-primary/10 px-2.5 py-0.5 text-[11px] font-medium text-foreground"
                      >
                        <span className="max-w-44 truncate">{p.name}</span>
                        <button
                          type="button"
                          aria-label={`Quitar ${p.name}`}
                          onClick={() =>
                            setTargetIds((prev) =>
                              prev.filter((id) => id !== p.id),
                            )
                          }
                          className="ml-0.5 rounded-full px-1 text-muted hover:text-foreground"
                        >
                          ×
                        </button>
                      </span>
                    ))}
                  </div>
                )}

                <div className="mt-1.5 relative">
                  <label htmlFor="admin-promo-product-search" className="sr-only">
                    Buscar productos
                  </label>
                  <input
                    id="admin-promo-product-search"
                    type="search"
                    value={productSearch}
                    onChange={(e) => setProductSearch(e.target.value)}
                    placeholder="Buscar producto por nombre..."
                    className="w-full rounded-md border border-border bg-background px-3 py-1.5 text-xs text-foreground placeholder:text-muted focus:border-primary focus:outline-none"
                  />
                </div>

                <div className="mt-1.5 max-h-44 overflow-y-auto rounded-md border border-border bg-background p-2 space-y-1">
                  {filteredProducts.length === 0 ? (
                    <p className="py-3 text-center text-xs text-muted">
                      No encontramos productos para &ldquo;{productSearch}&rdquo;.
                    </p>
                  ) : (
                    filteredProducts.map((p) => {
                      const checked = targetIds.includes(p.id);
                      return (
                        <label
                          key={p.id}
                          className={`flex cursor-pointer items-center gap-2 rounded px-2 py-1.5 transition-colors ${
                            checked ? "bg-primary/10 font-medium" : "hover:bg-subtle"
                          }`}
                        >
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() =>
                              setTargetIds((prev) =>
                                checked
                                  ? prev.filter((id) => id !== p.id)
                                  : [...prev, p.id],
                              )
                            }
                          />
                          <span className="truncate">{p.name}</span>
                        </label>
                      );
                    })
                  )}
                </div>
              </div>
            )}

            <label className="text-xs">
              <span className="block text-muted">Canal</span>
              <select
                value={channelScope}
                onChange={(e) =>
                  setChannelScope(e.target.value as PromoChannelScope)
                }
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
              >
                <option value="all">Web y Presencial</option>
                <option value="web_only">Solo Tienda Web</option>
                <option value="pos_only">Solo Presencial</option>
              </select>
            </label>
          </div>

          <div className="grid gap-3 sm:grid-cols-4">
            <label className="text-xs">
              <span className="block text-muted">Compra mínima ($)</span>
              <input
                type="number"
                min="0"
                step="any"
                value={minOrderPesos}
                onChange={(e) => setMinOrderPesos(e.target.value)}
                placeholder="0"
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
              />
            </label>
            <label className="text-xs">
              <span className="block text-muted">Límite de usos</span>
              <input
                type="number"
                min="1"
                value={maxUses}
                onChange={(e) => setMaxUses(e.target.value)}
                placeholder="Sin límite"
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
              />
            </label>
            <label className="text-xs">
              <span className="block text-muted">Desde (opcional)</span>
              <input
                type="datetime-local"
                value={startsAt}
                onChange={(e) => setStartsAt(e.target.value)}
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
              />
            </label>
            <label className="text-xs">
              <span className="block text-muted">Hasta (opcional)</span>
              <input
                type="datetime-local"
                value={endsAt}
                onChange={(e) => setEndsAt(e.target.value)}
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
              />
            </label>
          </div>

          <div className="flex flex-col gap-3 pt-1 sm:flex-row sm:items-center sm:justify-between">
            <label className="inline-flex cursor-pointer items-center gap-2 text-xs text-foreground">
              <input
                type="checkbox"
                checked={onePerCustomer}
                onChange={(e) => setOnePerCustomer(e.target.checked)}
              />
              <span>Limitar a 1 uso por cliente (valida por teléfono o email)</span>
            </label>

            <div className="flex flex-wrap items-center gap-2 self-start sm:self-auto">
              {editingPromo && (
                <button
                  type="button"
                  onClick={resetForm}
                  disabled={creating}
                  className="rounded-theme border border-border bg-background px-4 py-2.5 text-xs font-semibold text-foreground hover:bg-subtle disabled:opacity-50"
                >
                  Cancelar edición
                </button>
              )}
              <button
                type="submit"
                disabled={creating}
                className="rounded-theme bg-primary px-5 py-2.5 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
              >
                {creating
                  ? "Guardando..."
                  : editingPromo
                    ? "Guardar cambios"
                    : "Crear promoción"}
              </button>
            </div>
          </div>
        </form>
      )}

      <div className="space-y-3">
        <h3 className="text-base font-bold text-foreground">
          Promociones y cupones ({promotions.length})
        </h3>
        {loading ? (
          <p className="py-10 text-center text-sm text-muted">
            Cargando promociones...
          </p>
        ) : promotions.length === 0 ? (
          <div className="rounded-theme border border-border bg-surface p-8 text-center text-sm text-muted">
            Todavía no creaste promociones ni cupones.
          </div>
        ) : (
          <div className="grid gap-3 sm:grid-cols-2">
            {promotions.map((promo) => (
              <article
                key={promo.id}
                className="flex flex-col justify-between gap-3 rounded-theme border border-border bg-surface p-4 text-xs"
              >
                <div className="space-y-1.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <strong className="text-sm text-foreground">
                      {promo.name}
                    </strong>
                    <span
                      className={`rounded-full px-2.5 py-0.5 text-[10px] font-bold ${
                        promo.is_active
                          ? "bg-emerald-100 text-emerald-800"
                          : "bg-subtle text-muted"
                      }`}
                    >
                      {promo.is_active ? "Activa" : "Pausada"}
                    </span>
                  </div>

                  <div className="flex flex-wrap gap-1.5">
                    <span className="rounded bg-primary/10 px-2 py-0.5 font-semibold text-primary">
                      {formatRuleSummary(promo)}
                    </span>
                    <span className="rounded bg-subtle px-2 py-0.5 text-muted">
                      {SCOPE_LABELS[promo.scope_type]}
                    </span>
                    <span className="rounded bg-subtle px-2 py-0.5 text-muted">
                      {CHANNEL_LABELS[promo.channel_scope]}
                    </span>
                    {promo.code && (
                      <span className="rounded border border-border bg-background px-2 py-0.5 font-mono font-bold text-foreground">
                        Cupón: {promo.code}
                      </span>
                    )}
                    {promo.one_per_customer && (
                      <span className="rounded bg-amber-100 px-2 py-0.5 font-semibold text-amber-800">
                        1 uso / cliente
                      </span>
                    )}
                  </div>

                  {promo.target_names && promo.target_names.length > 0 && (
                    <p className="text-muted">
                      Aplica a:{" "}
                      <strong className="text-foreground">
                        {promo.target_names.join(", ")}
                      </strong>
                    </p>
                  )}

                  <p className="text-muted">
                    Usos: <strong>{promo.uses_count}</strong>
                    {promo.max_uses ? ` / ${promo.max_uses}` : ""}
                    {promo.min_order_cents > 0
                      ? ` · Mínimo: ${formatPriceCents(promo.min_order_cents)}`
                      : ""}
                  </p>
                </div>

                {isAdmin && (
                  <div className="flex flex-wrap gap-2 border-t border-border pt-3">
                    <button
                      type="button"
                      disabled={busyId === promo.id}
                      onClick={() => handleStartEdit(promo)}
                      className="rounded-md border border-border bg-background px-3 py-1.5 font-semibold hover:bg-subtle disabled:opacity-50"
                    >
                      Editar
                    </button>
                    <button
                      type="button"
                      disabled={busyId === promo.id}
                      onClick={() => void handleToggleActive(promo)}
                      className="rounded-md border border-border bg-background px-3 py-1.5 font-semibold hover:bg-subtle disabled:opacity-50"
                    >
                      {promo.is_active ? "Pausar" : "Activar"}
                    </button>
                    <button
                      type="button"
                      disabled={busyId === promo.id}
                      onClick={() => void handleDelete(promo)}
                      className="rounded-md border border-red-300 px-3 py-1.5 font-medium text-red-700 hover:bg-red-50 disabled:opacity-50"
                    >
                      Eliminar
                    </button>
                  </div>
                )}
              </article>
            ))}
          </div>
        )}
      </div>
    </section>
  );
}


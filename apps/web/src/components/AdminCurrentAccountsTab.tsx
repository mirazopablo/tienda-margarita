"use client";

import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { storeConfig } from "@/config/store.config";
import { centsToPesosInput, parsePesosToCents } from "@/lib/pricing";
import {
  ApiError,
  adminCancelCurrentAccountEntry,
  adminCreateCurrentAccount,
  adminCreateCurrentAccountSale,
  adminGetCurrentAccountDetail,
  adminGetCurrentAccountReminders,
  adminListCurrentAccounts,
  adminListProducts,
  adminRecordCurrentAccountPayment,
  adminUploadImage,
  resolveAssetUrl,
} from "@/services/api";
import {
  formatPriceCents,
  type CurrentAccount,
  type CurrentAccountDetail,
  type CurrentAccountPaymentMethod,
  type CurrentAccountPricingTier,
  type CurrentAccountReminderSummary,
  type Product,
  type ProductVariant,
} from "@/types/store";

const PAYMENT_METHOD_LABELS: Record<CurrentAccountPaymentMethod, string> = {
  cash: "Efectivo",
  transfer: "Transferencia",
  mp: "Mercado Pago",
  card: "Tarjeta",
};

const QUICK_DISCOUNT_REASONS = [
  "Falla de tela",
  "Vencimiento próximo",
  "Liquidación",
  "Cliente frecuente",
];

interface DraftSaleLine {
  variantId: string;
  productName: string;
  variantLabel: string;
  quantity: number;
  cashPriceCents: number;
  listPriceCents: number | null;
  costCents: number | null;
  unitPricePesos: string;
  discountReason: string;
}

function getVariantLabel(v: ProductVariant): string {
  return Object.values(v.attributes).join(" · ") || v.sku;
}

export function AdminCurrentAccountsTab({ userRole }: { userRole: string }) {
  const [subView, setSubView] = useState<"accounts" | "reminders">("accounts");
  const [accounts, setAccounts] = useState<CurrentAccount[]>([]);
  const [loadingAccounts, setLoadingAccounts] = useState(true);
  const [searchQuery, setSearchQuery] = useState("");
  const [accountFilter, setAccountFilter] = useState<
    "all" | "with_debt" | "overdue" | "due_today"
  >("all");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [reminders, setReminders] =
    useState<CurrentAccountReminderSummary | null>(null);
  const [loadingReminders, setLoadingReminders] = useState(false);

  // Create account form
  const [newName, setNewName] = useState("");
  const [newPhone, setNewPhone] = useState("");
  const [newDNI, setNewDNI] = useState("");
  const [newNotes, setNewNotes] = useState("");
  const [creatingAccount, setCreatingAccount] = useState(false);

  // Selected account detail
  const [selectedAccountId, setSelectedAccountId] = useState<string | null>(
    null,
  );
  const [detail, setDetail] = useState<CurrentAccountDetail | null>(null);
  const [loadingDetail, setLoadingDetail] = useState(false);

  // Catalog for opening sales
  const [products, setProducts] = useState<Product[]>([]);
  const [selectedVariantId, setSelectedVariantId] = useState("");
  const [pricingTier, setPricingTier] =
    useState<CurrentAccountPricingTier>("list");
  const [draftLines, setDraftLines] = useState<DraftSaleLine[]>([]);
  const [installmentsCount, setInstallmentsCount] = useState("1");
  const [dueInDays, setDueInDays] = useState("30");
  const [intervalDays, setIntervalDays] = useState("30");
  const [saleNotes, setSaleNotes] = useState("");
  const [submittingSale, setSubmittingSale] = useState(false);

  // Payment form state per entry
  const [payEntryId, setPayEntryId] = useState<string | null>(null);
  const [payAmountPesos, setPayAmountPesos] = useState("");
  const [payMethod, setPayMethod] =
    useState<CurrentAccountPaymentMethod>("cash");
  const [payNotes, setPayNotes] = useState("");
  const [payReceiptFile, setPayReceiptFile] = useState<File | null>(null);
  const [submittingPayment, setSubmittingPayment] = useState(false);
  const [cancellingEntryId, setCancellingEntryId] = useState<string | null>(
    null,
  );

  const loadAccounts = useCallback(async () => {
    setLoadingAccounts(true);
    setErrorMsg(null);
    try {
      const res = await adminListCurrentAccounts({
        q: searchQuery,
        filter: accountFilter,
      });
      setAccounts(res.items);
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudieron cargar las cuentas corrientes.",
      );
    } finally {
      setLoadingAccounts(false);
    }
  }, [searchQuery, accountFilter]);

  const loadDetail = useCallback(async (accountId: string) => {
    setLoadingDetail(true);
    setErrorMsg(null);
    try {
      const data = await adminGetCurrentAccountDetail(accountId);
      setDetail(data);
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudo cargar el detalle de la cuenta.",
      );
    } finally {
      setLoadingDetail(false);
    }
  }, []);

  useEffect(() => {
    let active = true;
    async function fetchAccounts() {
      try {
        const res = await adminListCurrentAccounts({
          q: searchQuery,
          filter: accountFilter,
        });
        if (!active) return;
        setAccounts(res.items);
        setErrorMsg(null);
      } catch (err) {
        if (!active) return;
        setErrorMsg(
          err instanceof ApiError
            ? err.message
            : "No se pudieron cargar las cuentas corrientes.",
        );
      } finally {
        if (active) {
          setLoadingAccounts(false);
        }
      }
    }
    void fetchAccounts();
    return () => {
      active = false;
    };
  }, [searchQuery, accountFilter]);

  useEffect(() => {
    if (subView !== "reminders") return;
    let active = true;
    async function fetchReminders() {
      try {
        const data = await adminGetCurrentAccountReminders(7);
        if (!active) return;
        setReminders(data);
        setErrorMsg(null);
      } catch (err) {
        if (!active) return;
        setErrorMsg(
          err instanceof ApiError
            ? err.message
            : "No se pudieron cargar los vencimientos.",
        );
      } finally {
        if (active) {
          setLoadingReminders(false);
        }
      }
    }
    void fetchReminders();
    return () => {
      active = false;
    };
  }, [subView]);

  useEffect(() => {
    if (!selectedAccountId) return;
    const accountId = selectedAccountId;
    let active = true;
    async function fetchDetail() {
      try {
        const data = await adminGetCurrentAccountDetail(accountId);
        if (!active) return;
        setDetail(data);
        setErrorMsg(null);
      } catch (err) {
        if (!active) return;
        setErrorMsg(
          err instanceof ApiError
            ? err.message
            : "No se pudo cargar el detalle de la cuenta.",
        );
      } finally {
        if (active) {
          setLoadingDetail(false);
        }
      }
    }
    void fetchDetail();
    if (products.length === 0) {
      void adminListProducts()
        .then((items) => {
          if (active) setProducts(items);
        })
        .catch(() => {});
    }
    return () => {
      active = false;
    };
  }, [selectedAccountId, products.length]);

  const variantOptions = useMemo(() => {
    const list: { product: Product; variant: ProductVariant }[] = [];
    for (const p of products) {
      if (!p.is_active) continue;
      for (const v of p.variants ?? []) {
        if (!v.is_active || v.stock <= 0) continue;
        list.push({ product: p, variant: v });
      }
    }
    return list;
  }, [products]);

  async function handleCreateAccount(e: FormEvent) {
    e.preventDefault();
    if (!newName.trim()) return;
    setCreatingAccount(true);
    setErrorMsg(null);
    try {
      const created = await adminCreateCurrentAccount({
        full_name: newName.trim(),
        phone: newPhone.trim(),
        dni: newDNI.trim(),
        notes: newNotes.trim(),
      });
      setNewName("");
      setNewPhone("");
      setNewDNI("");
      setNewNotes("");
      await loadAccounts();
      setSelectedAccountId(created.id);
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudo crear la cuenta corriente.",
      );
    } finally {
      setCreatingAccount(false);
    }
  }

  function handleAddVariantToSale() {
    if (!selectedVariantId) return;
    const match = variantOptions.find((x) => x.variant.id === selectedVariantId);
    if (!match) return;

    const existing = draftLines.find((l) => l.variantId === match.variant.id);
    if (existing) {
      setDraftLines((prev) =>
        prev.map((l) =>
          l.variantId === match.variant.id
            ? { ...l, quantity: l.quantity + 1 }
            : l,
        ),
      );
      return;
    }

    const defaultCents =
      pricingTier === "list" &&
      match.variant.list_price_cents != null &&
      match.variant.list_price_cents > 0
        ? match.variant.list_price_cents
        : match.variant.price_cents;

    setDraftLines((prev) => [
      ...prev,
      {
        variantId: match.variant.id,
        productName: match.product.name,
        variantLabel: getVariantLabel(match.variant),
        quantity: 1,
        cashPriceCents: match.variant.price_cents,
        listPriceCents: match.variant.list_price_cents ?? null,
        costCents: match.variant.cost_cents ?? null,
        unitPricePesos: centsToPesosInput(defaultCents),
        discountReason: "",
      },
    ]);
  }

  function handleTierChange(nextTier: CurrentAccountPricingTier) {
    setPricingTier(nextTier);
    setDraftLines((prev) =>
      prev.map((line) => {
        const nextCents =
          nextTier === "list" &&
          line.listPriceCents != null &&
          line.listPriceCents > 0
            ? line.listPriceCents
            : line.cashPriceCents;
        return {
          ...line,
          unitPricePesos: centsToPesosInput(nextCents),
        };
      }),
    );
  }

  const draftTotalCents = useMemo(() => {
    return draftLines.reduce((acc, line) => {
      const unitCents = parsePesosToCents(line.unitPricePesos) ?? 0;
      return acc + unitCents * line.quantity;
    }, 0);
  }, [draftLines]);

  async function handleSubmitSale(e: FormEvent) {
    e.preventDefault();
    if (!selectedAccountId || draftLines.length === 0) return;

    setSubmittingSale(true);
    setErrorMsg(null);
    try {
      await adminCreateCurrentAccountSale(selectedAccountId, {
        channel: "pos",
        pricing_tier: pricingTier,
        installments_count: Math.max(1, Math.min(36, Number(installmentsCount) || 1)),
        due_in_days: Math.max(1, Number(dueInDays) || 30),
        interval_days: Math.max(1, Number(intervalDays) || 30),
        notes: saleNotes.trim(),
        items: draftLines.map((line) => ({
          variant_id: line.variantId,
          quantity: line.quantity,
          unit_price_cents: parsePesosToCents(line.unitPricePesos) ?? 0,
          discount_reason: line.discountReason.trim(),
        })),
      });

      setDraftLines([]);
      setSaleNotes("");
      setInstallmentsCount("1");
      setDueInDays("30");
      await Promise.all([
        loadDetail(selectedAccountId),
        loadAccounts(),
        adminListProducts().then(setProducts).catch(() => {}),
      ]);
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudo abrir la venta a cuenta corriente.",
      );
    } finally {
      setSubmittingSale(false);
    }
  }

  function openPaymentForm(entryId: string, suggestedCents: number) {
    setPayEntryId(entryId);
    setPayAmountPesos(centsToPesosInput(suggestedCents));
    setPayMethod("cash");
    setPayNotes("");
    setPayReceiptFile(null);
  }

  async function handleSubmitPayment(e: FormEvent) {
    e.preventDefault();
    if (!selectedAccountId || !payEntryId) return;
    const amountCents = parsePesosToCents(payAmountPesos);
    if (!amountCents || amountCents <= 0) {
      setErrorMsg("Ingresá un monto de pago válido mayor a 0.");
      return;
    }

    setSubmittingPayment(true);
    setErrorMsg(null);
    try {
      let receiptURL = "";
      if (payReceiptFile) {
        const uploaded = await adminUploadImage(payReceiptFile);
        receiptURL = uploaded.url;
      }

      await adminRecordCurrentAccountPayment(selectedAccountId, {
        entry_id: payEntryId,
        amount_cents: amountCents,
        payment_method: payMethod,
        receipt_url: receiptURL,
        notes: payNotes.trim(),
      });

      setPayEntryId(null);
      setPayAmountPesos("");
      setPayNotes("");
      setPayReceiptFile(null);
      await Promise.all([loadDetail(selectedAccountId), loadAccounts()]);
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudo registrar el pago.",
      );
    } finally {
      setSubmittingPayment(false);
    }
  }

  async function handleCancelEntry(entryId: string) {
    if (!selectedAccountId) return;
    if (
      !window.confirm(
        "¿Anular esta venta en cuenta corriente y devolver el stock al inventario?",
      )
    ) {
      return;
    }
    setCancellingEntryId(entryId);
    setErrorMsg(null);
    try {
      await adminCancelCurrentAccountEntry(entryId);
      await Promise.all([loadDetail(selectedAccountId), loadAccounts()]);
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudo anular la venta.",
      );
    } finally {
      setCancellingEntryId(null);
    }
  }

  if (selectedAccountId) {
    return (
      <section className="mt-6 space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <button
            type="button"
            onClick={() => {
              setSelectedAccountId(null);
              setDetail(null);
              setPayEntryId(null);
            }}
            className="rounded-md border border-border bg-surface px-3 py-1.5 text-xs font-semibold hover:bg-subtle"
          >
            ← Volver a cuentas corrientes
          </button>
          <button
            type="button"
            onClick={() => void loadDetail(selectedAccountId)}
            className="rounded-md border border-border bg-surface px-3 py-1.5 text-xs font-medium hover:bg-subtle"
          >
            Actualizar ficha
          </button>
        </div>

        {errorMsg && (
          <div
            role="alert"
            className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-xs text-red-800"
          >
            {errorMsg}
          </div>
        )}

        {loadingDetail || !detail ? (
          <p className="py-10 text-center text-sm text-muted">
            Cargando ficha de cuenta corriente...
          </p>
        ) : (
          <>
            {/* Header summary */}
            <div className="flex flex-wrap items-center justify-between gap-4 rounded-theme border border-border bg-surface p-5">
              <div>
                <h2 className="text-xl font-bold text-foreground">
                  {detail.account.full_name}
                </h2>
                <p className="mt-1 text-xs text-muted">
                  {detail.account.phone || "Sin teléfono"}
                  {detail.account.dni ? ` · DNI ${detail.account.dni}` : ""}
                  {detail.account.notes ? ` · ${detail.account.notes}` : ""}
                </p>
              </div>
              <div className="text-right">
                <p className="text-xs uppercase tracking-wider text-muted">
                  Saldo pendiente
                </p>
                <p
                  className={`text-2xl font-bold tabular-nums ${
                    detail.account.balance_cents > 0
                      ? "text-red-700"
                      : "text-emerald-700"
                  }`}
                >
                  {formatPriceCents(
                    detail.account.balance_cents,
                    storeConfig.locale,
                    storeConfig.currency,
                  )}
                </p>
              </div>
            </div>

            {/* New Sale on Account */}
            <form
              onSubmit={handleSubmitSale}
              className="space-y-4 rounded-theme border border-border bg-surface p-5"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-base font-bold text-foreground">
                  Abrir venta a cuenta corriente
                </h3>
                <div className="inline-flex rounded-md border border-border bg-background p-0.5 text-xs">
                  <button
                    type="button"
                    onClick={() => handleTierChange("list")}
                    className={`rounded px-2.5 py-1 font-medium ${
                      pricingTier === "list"
                        ? "bg-primary text-primary-foreground"
                        : "text-muted hover:text-foreground"
                    }`}
                  >
                    Precio Lista (default)
                  </button>
                  <button
                    type="button"
                    onClick={() => handleTierChange("cash")}
                    className={`rounded px-2.5 py-1 font-medium ${
                      pricingTier === "cash"
                        ? "bg-primary text-primary-foreground"
                        : "text-muted hover:text-foreground"
                    }`}
                  >
                    Precio Contado
                  </button>
                </div>
              </div>

              <div className="flex flex-wrap gap-2">
                <select
                  value={selectedVariantId}
                  onChange={(e) => setSelectedVariantId(e.target.value)}
                  className="min-w-60 flex-1 rounded-md border border-border bg-background px-3 py-2 text-sm"
                >
                  <option value="">Seleccionar producto / variante...</option>
                  {variantOptions.map(({ product, variant }) => (
                    <option key={variant.id} value={variant.id}>
                      {product.name} — {getVariantLabel(variant)} (Stock:{" "}
                      {variant.stock} | Contado:{" "}
                      {formatPriceCents(variant.price_cents)}
                      {variant.list_price_cents
                        ? ` | Lista: ${formatPriceCents(variant.list_price_cents)}`
                        : ""}
                      )
                    </option>
                  ))}
                </select>
                <button
                  type="button"
                  onClick={handleAddVariantToSale}
                  className="rounded-md border border-border bg-background px-4 py-2 text-xs font-semibold hover:bg-subtle"
                >
                  + Agregar ítem
                </button>
              </div>

              {draftLines.length > 0 && (
                <div className="space-y-3">
                  {draftLines.map((line) => {
                    const unitCents =
                      parsePesosToCents(line.unitPricePesos) ?? 0;
                    const belowCost =
                      line.costCents != null && unitCents < line.costCents;
                    return (
                      <div
                        key={line.variantId}
                        className="flex flex-col gap-2 rounded-md border border-border bg-background p-3 text-xs"
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div>
                            <strong className="text-foreground">
                              {line.productName}
                            </strong>{" "}
                            <span className="text-muted">
                              ({line.variantLabel})
                            </span>
                            {line.costCents != null && (
                              <span className="ml-2 text-[11px] text-muted">
                                Costo: {formatPriceCents(line.costCents)}
                              </span>
                            )}
                          </div>
                          <button
                            type="button"
                            onClick={() =>
                              setDraftLines((prev) =>
                                prev.filter(
                                  (x) => x.variantId !== line.variantId,
                                ),
                              )
                            }
                            className="text-red-700 hover:underline"
                          >
                            Quitar
                          </button>
                        </div>

                        <div className="grid gap-2 sm:grid-cols-12">
                          <label className="sm:col-span-2">
                            <span className="block text-[11px] text-muted">
                              Cant.
                            </span>
                            <input
                              type="number"
                              min="1"
                              value={line.quantity}
                              onChange={(e) =>
                                setDraftLines((prev) =>
                                  prev.map((x) =>
                                    x.variantId === line.variantId
                                      ? {
                                          ...x,
                                          quantity: Math.max(
                                            1,
                                            Number(e.target.value) || 1,
                                          ),
                                        }
                                      : x,
                                  ),
                                )
                              }
                              className="mt-0.5 w-full rounded border border-border bg-surface px-2 py-1.5 tabular-nums"
                            />
                          </label>

                          <label className="sm:col-span-3">
                            <span className="block text-[11px] text-muted">
                              Precio unitario ($)
                            </span>
                            <input
                              type="number"
                              inputMode="decimal"
                              min="0"
                              step="any"
                              value={line.unitPricePesos}
                              onChange={(e) =>
                                setDraftLines((prev) =>
                                  prev.map((x) =>
                                    x.variantId === line.variantId
                                      ? {
                                          ...x,
                                          unitPricePesos: e.target.value,
                                        }
                                      : x,
                                  ),
                                )
                              }
                              className="mt-0.5 w-full rounded border border-border bg-surface px-2 py-1.5 tabular-nums"
                            />
                          </label>

                          <label className="sm:col-span-5">
                            <span className="block text-[11px] text-muted">
                              Motivo precio especial (opcional)
                            </span>
                            <input
                              type="text"
                              list="discount-reasons-list"
                              value={line.discountReason}
                              onChange={(e) =>
                                setDraftLines((prev) =>
                                  prev.map((x) =>
                                    x.variantId === line.variantId
                                      ? {
                                          ...x,
                                          discountReason: e.target.value,
                                        }
                                      : x,
                                  ),
                                )
                              }
                              placeholder="Ej. Falla de tela, vencimiento..."
                              className="mt-0.5 w-full rounded border border-border bg-surface px-2 py-1.5"
                            />
                          </label>

                          <div className="flex items-end justify-end sm:col-span-2">
                            <span className="font-bold tabular-nums text-foreground">
                              {formatPriceCents(unitCents * line.quantity)}
                            </span>
                          </div>
                        </div>

                        {belowCost && (
                          <p className="text-[11px] font-medium text-red-700">
                            Atención: precio especial por debajo del costo (
                            {formatPriceCents(line.costCents!)}).
                          </p>
                        )}
                      </div>
                    );
                  })}

                  <datalist id="discount-reasons-list">
                    {QUICK_DISCOUNT_REASONS.map((r) => (
                      <option key={r} value={r} />
                    ))}
                  </datalist>

                  <div className="grid gap-3 sm:grid-cols-4">
                    <label className="text-xs">
                      <span className="block text-muted">Cuotas (1..36)</span>
                      <input
                        type="number"
                        min="1"
                        max="36"
                        value={installmentsCount}
                        onChange={(e) => setInstallmentsCount(e.target.value)}
                        className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
                      />
                    </label>
                    <label className="text-xs">
                      <span className="block text-muted">
                        1er vencimiento (días)
                      </span>
                      <input
                        type="number"
                        min="1"
                        value={dueInDays}
                        onChange={(e) => setDueInDays(e.target.value)}
                        className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
                      />
                    </label>
                    {Number(installmentsCount) > 1 && (
                      <label className="text-xs">
                        <span className="block text-muted">
                          Cada cuántos días
                        </span>
                        <input
                          type="number"
                          min="1"
                          value={intervalDays}
                          onChange={(e) => setIntervalDays(e.target.value)}
                          className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
                        />
                      </label>
                    )}
                    <label className="text-xs">
                      <span className="block text-muted">Nota (opcional)</span>
                      <input
                        type="text"
                        value={saleNotes}
                        onChange={(e) => setSaleNotes(e.target.value)}
                        placeholder="Ej. Retira hoy"
                        className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                      />
                    </label>
                  </div>

                  <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3">
                    <p className="text-sm font-bold tabular-nums">
                      Total a cuenta corriente:{" "}
                      {formatPriceCents(draftTotalCents)}
                    </p>
                    <button
                      type="submit"
                      disabled={submittingSale}
                      className="rounded-theme bg-primary px-5 py-2.5 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
                    >
                      {submittingSale
                        ? "Guardando..."
                        : "Abrir venta y descontar stock"}
                    </button>
                  </div>
                </div>
              )}
            </form>

            {/* Entries & Installments */}
            <div className="space-y-4">
              <h3 className="text-base font-bold text-foreground">
                Ventas en cuenta corriente ({detail.entries.length})
              </h3>
              {detail.entries.length === 0 ? (
                <div className="rounded-theme border border-border bg-surface p-6 text-center text-xs text-muted">
                  Este cliente todavía no tiene ventas cargadas.
                </div>
              ) : (
                detail.entries.map((entry) => (
                  <article
                    key={entry.id}
                    className="space-y-4 rounded-theme border border-border bg-surface p-5"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <strong className="text-base">
                          {entry.order_number}
                        </strong>
                        <span
                          className={`rounded-full px-2.5 py-0.5 text-[11px] font-semibold ${
                            entry.status === "paid"
                              ? "bg-emerald-100 text-emerald-800"
                              : entry.status === "cancelled"
                                ? "bg-subtle text-muted"
                                : "bg-amber-100 text-amber-800"
                          }`}
                        >
                          {entry.status === "paid"
                            ? "Saldada"
                            : entry.status === "cancelled"
                              ? "Anulada"
                              : "Abierta"}
                        </span>
                        <span className="text-xs text-muted">
                          {new Date(entry.created_at).toLocaleDateString(
                            "es-AR",
                          )}
                        </span>
                      </div>
                      <div className="text-right text-xs tabular-nums">
                        <span className="text-muted">Total: </span>
                        <strong>{formatPriceCents(entry.total_cents)}</strong>
                        <span className="mx-2 text-muted">|</span>
                        <span className="text-muted">Restante: </span>
                        <strong className="text-red-700">
                          {formatPriceCents(entry.remaining_cents)}
                        </strong>
                      </div>
                    </div>

                    {entry.items && entry.items.length > 0 && (
                      <ul className="divide-y divide-border rounded-md border border-border bg-background px-3 py-1 text-xs">
                        {entry.items.map((item) => (
                          <li
                            key={item.id}
                            className="flex flex-wrap items-center justify-between gap-2 py-1.5"
                          >
                            <span>
                              {item.quantity}x {item.product_name_snapshot}
                              {item.discount_reason && (
                                <span className="ml-1.5 rounded bg-subtle px-1.5 py-0.5 text-[10px] text-muted">
                                  {item.discount_reason}
                                </span>
                              )}
                            </span>
                            <span className="tabular-nums font-medium">
                              {item.original_unit_price_cents_snapshot !=
                                null &&
                                item.original_unit_price_cents_snapshot >
                                  item.unit_price_cents_snapshot && (
                                  <s className="mr-1.5 text-muted">
                                    {formatPriceCents(
                                      item.original_unit_price_cents_snapshot *
                                        item.quantity,
                                    )}
                                  </s>
                                )}
                              {formatPriceCents(item.subtotal_cents)}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}

                    {/* Installments table */}
                    {entry.installments && entry.installments.length > 0 && (
                      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                        {entry.installments.map((inst) => (
                          <div
                            key={inst.id}
                            className={`rounded-md border p-3 text-xs ${
                              inst.is_overdue
                                ? "border-red-300 bg-red-50/70"
                                : "border-border bg-background"
                            }`}
                          >
                            <div className="flex items-center justify-between">
                              <strong>
                                Cuota {inst.installment_number}/
                                {entry.installments_count}
                              </strong>
                              <span
                                className={`text-[11px] font-semibold ${
                                  inst.status === "paid"
                                    ? "text-emerald-700"
                                    : inst.is_overdue
                                      ? "text-red-700"
                                      : "text-muted"
                                }`}
                              >
                                {inst.status === "paid"
                                  ? "Pagada"
                                  : inst.status === "cancelled"
                                    ? "Anulada"
                                    : inst.is_overdue
                                      ? "Vencida"
                                      : inst.status === "partial"
                                        ? "Parcial"
                                        : "Pendiente"}
                              </span>
                            </div>
                            <p className="mt-1 text-muted">
                              Vence: <strong>{inst.due_date}</strong>
                            </p>
                            <p className="mt-0.5 tabular-nums">
                              Resta:{" "}
                              <strong>
                                {formatPriceCents(inst.remaining_cents)}
                              </strong>{" "}
                              <span className="text-muted">
                                / {formatPriceCents(inst.amount_cents)}
                              </span>
                            </p>
                          </div>
                        ))}
                      </div>
                    )}

                    {entry.status === "open" && (
                      <div className="flex flex-wrap gap-2 pt-1">
                        <button
                          type="button"
                          onClick={() => {
                            const nextOpen = entry.installments?.find(
                              (i) =>
                                i.status === "pending" ||
                                i.status === "partial",
                            );
                            openPaymentForm(
                              entry.id,
                              nextOpen?.remaining_cents ??
                                entry.remaining_cents,
                            );
                          }}
                          className="rounded-md bg-primary px-3.5 py-2 text-xs font-semibold text-primary-foreground hover:bg-primary-hover"
                        >
                          Informar / Registrar pago
                        </button>
                        {userRole === "admin" && entry.paid_cents === 0 && (
                          <button
                            type="button"
                            disabled={cancellingEntryId === entry.id}
                            onClick={() => void handleCancelEntry(entry.id)}
                            className="rounded-md border border-red-300 px-3.5 py-2 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-50"
                          >
                            {cancellingEntryId === entry.id
                              ? "Anulando..."
                              : "Anular y devolver stock"}
                          </button>
                        )}
                      </div>
                    )}

                    {payEntryId === entry.id && (
                      <form
                        onSubmit={handleSubmitPayment}
                        className="space-y-3 rounded-md border border-primary/40 bg-background p-4 text-xs"
                      >
                        <p className="font-semibold text-foreground">
                          Registrar pago para {entry.order_number} (máx.{" "}
                          {formatPriceCents(entry.remaining_cents)})
                        </p>
                        <div className="grid gap-3 sm:grid-cols-4">
                          <label>
                            <span className="block text-muted">
                              Monto (pesos) *
                            </span>
                            <input
                              type="number"
                              inputMode="decimal"
                              required
                              min="0.01"
                              step="any"
                              value={payAmountPesos}
                              onChange={(e) =>
                                setPayAmountPesos(e.target.value)
                              }
                              className="mt-1 w-full rounded border border-border bg-surface px-2.5 py-1.5 text-sm tabular-nums"
                            />
                          </label>
                          <label>
                            <span className="block text-muted">
                              Medio de pago *
                            </span>
                            <select
                              value={payMethod}
                              onChange={(e) =>
                                setPayMethod(
                                  e.target.value as CurrentAccountPaymentMethod,
                                )
                              }
                              className="mt-1 w-full rounded border border-border bg-surface px-2.5 py-1.5 text-sm"
                            >
                              <option value="cash">Efectivo</option>
                              <option value="transfer">Transferencia</option>
                              <option value="mp">Mercado Pago</option>
                              <option value="card">Tarjeta</option>
                            </select>
                          </label>
                          <label>
                            <span className="block text-muted">
                              Comprobante (opcional)
                            </span>
                            <input
                              type="file"
                              accept="image/*"
                              onChange={(e) =>
                                setPayReceiptFile(e.target.files?.[0] ?? null)
                              }
                              className="mt-1 w-full text-xs"
                            />
                          </label>
                          <label>
                            <span className="block text-muted">
                              Nota (opcional)
                            </span>
                            <input
                              type="text"
                              value={payNotes}
                              onChange={(e) => setPayNotes(e.target.value)}
                              placeholder="Ej. Pago en mano"
                              className="mt-1 w-full rounded border border-border bg-surface px-2.5 py-1.5 text-sm"
                            />
                          </label>
                        </div>
                        <div className="flex gap-2">
                          <button
                            type="submit"
                            disabled={submittingPayment}
                            className="rounded-md bg-primary px-4 py-2 font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
                          >
                            {submittingPayment
                              ? "Registrando..."
                              : "Confirmar pago"}
                          </button>
                          <button
                            type="button"
                            onClick={() => setPayEntryId(null)}
                            className="rounded-md border border-border px-3 py-2 text-muted hover:bg-subtle"
                          >
                            Cancelar
                          </button>
                        </div>
                      </form>
                    )}
                  </article>
                ))
              )}
            </div>

            {/* Payment history */}
            {detail.payments.length > 0 && (
              <div className="space-y-2">
                <h3 className="text-base font-bold text-foreground">
                  Historial de pagos ({detail.payments.length})
                </h3>
                <ul className="divide-y divide-border rounded-theme border border-border bg-surface px-4 text-xs">
                  {detail.payments.map((p) => (
                    <li
                      key={p.id}
                      className="flex flex-wrap items-center justify-between gap-2 py-3"
                    >
                      <div>
                        <strong className="tabular-nums text-emerald-700">
                          {formatPriceCents(p.amount_cents)}
                        </strong>{" "}
                        ·{" "}
                        <span>
                          {PAYMENT_METHOD_LABELS[p.payment_method] ??
                            p.payment_method}
                        </span>
                        {p.notes && (
                          <span className="ml-2 text-muted">({p.notes})</span>
                        )}
                      </div>
                      <div className="flex items-center gap-3 text-muted">
                        {p.receipt_url && (
                          <a
                            href={resolveAssetUrl(p.receipt_url)}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="text-primary underline"
                          >
                            Ver comprobante
                          </a>
                        )}
                        <span>
                          {new Date(p.paid_at).toLocaleString("es-AR")}
                        </span>
                      </div>
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </>
        )}
      </section>
    );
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

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-md border border-border bg-surface p-0.5 text-xs">
          <button
            type="button"
            onClick={() => setSubView("accounts")}
            className={`rounded px-3 py-1.5 font-semibold ${
              subView === "accounts"
                ? "bg-primary text-primary-foreground"
                : "text-muted hover:text-foreground"
            }`}
          >
            Clientes y Cuentas
          </button>
          <button
            type="button"
            onClick={() => setSubView("reminders")}
            className={`rounded px-3 py-1.5 font-semibold ${
              subView === "reminders"
                ? "bg-primary text-primary-foreground"
                : "text-muted hover:text-foreground"
            }`}
          >
            Vencimientos y Recordatorios
          </button>
        </div>
      </div>

      {subView === "reminders" ? (
        <div className="space-y-4">
          {loadingReminders || !reminders ? (
            <p className="py-10 text-center text-sm text-muted">
              Cargando vencimientos...
            </p>
          ) : (
            <>
              <div className="grid gap-3 sm:grid-cols-3">
                <div className="rounded-theme border border-red-200 bg-red-50/70 p-4">
                  <p className="text-xs font-medium text-red-800">Vencidas</p>
                  <p className="mt-1 text-xl font-bold tabular-nums text-red-900">
                    {reminders.overdue_count} ({formatPriceCents(reminders.overdue_cents)})
                  </p>
                </div>
                <div className="rounded-theme border border-amber-200 bg-amber-50/70 p-4">
                  <p className="text-xs font-medium text-amber-800">Vencen hoy</p>
                  <p className="mt-1 text-xl font-bold tabular-nums text-amber-900">
                    {reminders.due_today_count} ({formatPriceCents(reminders.due_today_cents)})
                  </p>
                </div>
                <div className="rounded-theme border border-border bg-surface p-4">
                  <p className="text-xs font-medium text-muted">Próximos 7 días</p>
                  <p className="mt-1 text-xl font-bold tabular-nums text-foreground">
                    {reminders.upcoming_count} ({formatPriceCents(reminders.upcoming_cents)})
                  </p>
                </div>
              </div>

              {reminders.items.length === 0 ? (
                <div className="rounded-theme border border-border bg-surface p-8 text-center text-sm text-muted">
                  No hay cuotas vencidas ni por vencer en los próximos 7 días.
                </div>
              ) : (
                <div className="space-y-2">
                  {reminders.items.map((item) => (
                    <div
                      key={item.installment_id}
                      className="flex flex-wrap items-center justify-between gap-3 rounded-theme border border-border bg-surface p-4 text-xs"
                    >
                      <div>
                        <p className="text-sm font-bold text-foreground">
                          {item.account_name}{" "}
                          <span className="font-normal text-muted">
                            ({item.order_number} · Cuota{" "}
                            {item.installment_number}/{item.installments_count})
                          </span>
                        </p>
                        <p className="mt-0.5 text-muted">
                          Vence: <strong>{item.due_date}</strong> · Saldo:{" "}
                          <strong className="tabular-nums text-foreground">
                            {formatPriceCents(item.remaining_cents)}
                          </strong>
                        </p>
                      </div>
                      <div className="flex flex-wrap gap-2">
                        {item.whatsapp_url && (
                          <a
                            href={item.whatsapp_url}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="rounded-md border border-primary/40 bg-subtle px-3 py-1.5 font-semibold text-foreground hover:bg-accent-soft"
                          >
                            Recordar por WhatsApp
                          </a>
                        )}
                        <button
                          type="button"
                          onClick={() => setSelectedAccountId(item.account_id)}
                          className="rounded-md bg-primary px-3 py-1.5 font-semibold text-primary-foreground hover:bg-primary-hover"
                        >
                          Abrir ficha
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </>
          )}
        </div>
      ) : (
        <>
          {/* Create new current account */}
          <form
            onSubmit={handleCreateAccount}
            className="grid gap-3 rounded-theme border border-border bg-surface p-4 sm:grid-cols-12"
          >
            <input
              type="text"
              required
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              placeholder="Nombre completo *"
              className="rounded-md border border-border bg-background px-3 py-2 text-sm sm:col-span-3"
            />
            <input
              type="text"
              value={newPhone}
              onChange={(e) => setNewPhone(e.target.value)}
              placeholder="WhatsApp / Teléfono"
              className="rounded-md border border-border bg-background px-3 py-2 text-sm sm:col-span-3"
            />
            <input
              type="text"
              value={newDNI}
              onChange={(e) => setNewDNI(e.target.value)}
              placeholder="DNI (opcional)"
              className="rounded-md border border-border bg-background px-3 py-2 text-sm sm:col-span-2"
            />
            <input
              type="text"
              value={newNotes}
              onChange={(e) => setNewNotes(e.target.value)}
              placeholder="Nota / referencia"
              className="rounded-md border border-border bg-background px-3 py-2 text-sm sm:col-span-2"
            />
            <button
              type="submit"
              disabled={creatingAccount}
              className="rounded-md bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50 sm:col-span-2"
            >
              {creatingAccount ? "Creando..." : "+ Nuevo cliente"}
            </button>
          </form>

          {/* Search & filters */}
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap gap-2">
              {(
                [
                  ["all", "Todos"],
                  ["with_debt", "Con deuda"],
                  ["overdue", "Vencidas"],
                  ["due_today", "Vencen hoy"],
                ] as const
              ).map(([value, label]) => (
                <button
                  key={value}
                  type="button"
                  onClick={() => setAccountFilter(value)}
                  className={`rounded-full border px-3.5 py-1.5 text-xs font-semibold ${
                    accountFilter === value
                      ? "border-primary bg-primary text-primary-foreground"
                      : "border-border bg-surface text-foreground hover:bg-subtle"
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
            <input
              type="search"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Buscar por nombre, teléfono o DNI..."
              className="w-full rounded-md border border-border bg-surface px-3 py-1.5 text-xs sm:w-64"
            />
          </div>

          {loadingAccounts ? (
            <p className="py-10 text-center text-sm text-muted">
              Cargando cuentas corrientes...
            </p>
          ) : accounts.length === 0 ? (
            <div className="rounded-theme border border-border bg-surface p-10 text-center text-sm text-muted">
              No se encontraron cuentas corrientes con estos filtros.
            </div>
          ) : (
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {accounts.map((acc) => (
                <button
                  key={acc.id}
                  type="button"
                  onClick={() => setSelectedAccountId(acc.id)}
                  className="flex flex-col rounded-theme border border-border bg-surface p-4 text-left transition-colors hover:border-primary/60 hover:bg-subtle/40"
                >
                  <div className="flex items-start justify-between gap-2">
                    <strong className="text-base text-foreground">
                      {acc.full_name}
                    </strong>
                    {acc.overdue_installments_count > 0 && (
                      <span className="rounded-full bg-red-100 px-2 py-0.5 text-[10px] font-bold text-red-800">
                        {acc.overdue_installments_count} vencida(s)
                      </span>
                    )}
                  </div>
                  <p className="mt-1 text-xs text-muted">
                    {acc.phone || "Sin teléfono"}
                  </p>
                  <div className="mt-4 flex items-end justify-between border-t border-border pt-3">
                    <span className="text-[11px] text-muted">
                      {acc.next_due_date
                        ? `Próx. vto: ${acc.next_due_date}`
                        : "Al día"}
                    </span>
                    <span
                      className={`text-base font-bold tabular-nums ${
                        acc.balance_cents > 0
                          ? "text-red-700"
                          : "text-emerald-700"
                      }`}
                    >
                      {formatPriceCents(acc.balance_cents)}
                    </span>
                  </div>
                </button>
              ))}
            </div>
          )}
        </>
      )}
    </section>
  );
}


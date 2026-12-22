"use client";

import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { AdminCatalogTab } from "@/components/AdminCatalogTab";
import { AdminCurrentAccountsTab } from "@/components/AdminCurrentAccountsTab";
import { AdminPromotionsTab } from "@/components/AdminPromotionsTab";
import { AdminQuickSalesTab } from "@/components/AdminQuickSalesTab";
import { AdminReviewsTab } from "@/components/AdminReviewsTab";
import { storeConfig } from "@/config/store.config";
import {
  adminCreateOrderReviewInvite,
  adminGetMe,
  adminListOrders,
  adminLogout,
  adminUpdateBootstrapConfig,
  adminUpdateFairMode,
  adminUpdateOrderStatus,
  adminUpdateStoreBranding,
  adminUpdateStoreSettings,
  adminUploadImage,
  getStoreBootstrap,
  getStoreSettings,
  resolveAssetUrl,
} from "@/services/api";
import {
  formatPriceCents,
  type AdminUser,
  type Order,
  type OrderStatus,
  type ReviewInviteLinkResponse,
  type StoreBootstrap,
  type StoreBranding,
  type StoreSettings,
} from "@/types/store";

const STATUS_LABELS: Record<OrderStatus, string> = {
  pending_transfer: "Esperando transferencia",
  receipt_uploaded: "Comprobante en revisión",
  fair_pending_review: "Pendiente revisión (Feria)",
  on_account: "En cuenta corriente",
  paid: "Pago confirmado",
  preparing: "En preparación",
  ready_for_pickup: "Listo para retirar",
  shipped: "Enviado",
  cancelled: "Cancelado",
};

const FILTER_OPTIONS: { value: string; label: string }[] = [
  { value: "all", label: "Todos" },
  { value: "receipt_uploaded", label: "Por revisar" },
  { value: "fair_pending_review", label: "Modo Feria" },
  { value: "on_account", label: "Cuenta corriente" },
  { value: "pending_transfer", label: "Sin comprobante" },
  { value: "paid", label: "Pagados" },
  { value: "preparing", label: "En preparación" },
  { value: "shipped", label: "Enviados" },
  { value: "cancelled", label: "Cancelados" },
];

function normalizeWhatsAppPhone(rawPhone: string): string | null {
  let digits = rawPhone.replace(/\D/g, "");
  if (!digits) return null;
  if (digits.startsWith("0")) {
    digits = digits.slice(1);
  }
  if (digits.length === 10 && !digits.startsWith("54")) {
    digits = `549${digits}`;
  }
  return digits;
}

function buildCustomerWhatsAppUrl(order: Order, storeName: string): string | null {
  const phone = normalizeWhatsAppPhone(order.customer_phone);
  if (!phone) return null;

  const totalFormatted = formatPriceCents(
    order.total_cents,
    storeConfig.locale,
    storeConfig.currency,
  );
  const firstName = order.customer_name.trim().split(/\s+/)[0] || "Hola";

  const statusMessages: Record<OrderStatus, string> = {
    pending_transfer: `¡Hola ${firstName}! Recibimos tu pedido ${order.order_number} en ${storeName}. Cuando realices la transferencia por ${totalFormatted}, recordá adjuntarnos el comprobante.`,
    receipt_uploaded: `¡Hola ${firstName}! Recibimos tu comprobante del pedido ${order.order_number} en ${storeName}. Lo estamos verificando y te avisamos ni bien quede confirmado.`,
    fair_pending_review: `¡Hola ${firstName}! Recibimos tu pedido ${order.order_number} en ${storeName} durante la feria. Ya confirmamos disponibilidad y te pasamos los datos para coordinar el pago/retiro.`,
    on_account: `¡Hola ${firstName}! Te escribimos de ${storeName} por tu pedido ${order.order_number} en cuenta corriente (${totalFormatted}).`,
    paid: `¡Hola ${firstName}! Confirmamos el pago de tu pedido ${order.order_number} en ${storeName}. ¡Ya lo estamos preparando!`,
    preparing: `¡Hola ${firstName}! Tu pedido ${order.order_number} en ${storeName} ya está en preparación.`,
    ready_for_pickup: `¡Hola ${firstName}! Tu pedido ${order.order_number} en ${storeName} ya está listo para retirar.`,
    shipped: `¡Hola ${firstName}! Tu pedido ${order.order_number} en ${storeName} ya fue despachado.`,
    cancelled: `¡Hola ${firstName}! Te avisamos que tu pedido ${order.order_number} en ${storeName} fue cancelado. Cualquier consulta escribinos por acá.`,
  };

  return `https://wa.me/${phone}?text=${encodeURIComponent(statusMessages[order.status])}`;
}

export default function AdminDashboardPage() {
  const router = useRouter();
  const [user, setUser] = useState<AdminUser | null>(null);
  const [loadingAuth, setLoadingAuth] = useState(true);
  const [activeTab, setActiveTab] = useState<
    | "orders"
    | "quick_sales"
    | "catalog"
    | "current_accounts"
    | "promotions"
    | "reviews"
    | "settings"
  >("orders");
  const [bootstrap, setBootstrap] = useState<StoreBootstrap | null>(null);
  const [savingModules, setSavingModules] = useState(false);

  const [orders, setOrders] = useState<Order[]>([]);
  const [statusFilter, setStatusFilter] = useState("all");
  const [loadingOrders, setLoadingOrders] = useState(false);
  const [updatingOrderId, setUpdatingOrderId] = useState<string | null>(null);
  const [orderError, setOrderError] = useState<string | null>(null);
  const [creatingInviteOrderId, setCreatingInviteOrderId] = useState<
    string | null
  >(null);
  const [reviewInvites, setReviewInvites] = useState<
    Record<string, ReviewInviteLinkResponse>
  >({});
  const [copiedInviteOrderId, setCopiedInviteOrderId] = useState<string | null>(
    null,
  );

  const [fairModeActive, setFairModeActive] = useState(false);
  const [fairModeMessage, setFairModeMessage] = useState("");
  const [savingFairMode, setSavingFairMode] = useState(false);
  const [fairModeSaved, setFairModeSaved] = useState(false);

  const [branding, setBranding] = useState<StoreBranding>({
    store_name: "",
    logo_url: "",
    storefront_url: "",
    primary: "#111827",
    secondary: "#4B5563",
    accent: "#2563EB",
    background: "#FFFFFF",
  });
  const [savingBranding, setSavingBranding] = useState(false);
  const [uploadingLogo, setUploadingLogo] = useState(false);
  const [brandingSaved, setBrandingSaved] = useState(false);
  const [brandingError, setBrandingError] = useState<string | null>(null);

  const [settings, setSettings] = useState<Omit<StoreSettings, "updated_at">>({
    store_name: "",
    whatsapp_number: "",
    bank_name: "",
    bank_account_holder: "",
    bank_cbu_cvu: "",
    bank_alias: "",
    transfer_instructions: "",
  });
  const [savingSettings, setSavingSettings] = useState(false);
  const [settingsSaved, setSettingsSaved] = useState(false);

  const loadOrders = useCallback(async (filter: string) => {
    setLoadingOrders(true);
    try {
      const data = await adminListOrders(filter);
      setOrders(data);
    } finally {
      setLoadingOrders(false);
    }
  }, []);

  useEffect(() => {
    let active = true;
    async function init() {
      try {
        const me = await adminGetMe();
        if (!active) return;
        setUser(me);
        const [initialOrders, currentSettings, currentBootstrap] = await Promise.all([
          adminListOrders("all"),
          getStoreSettings(),
          getStoreBootstrap().catch(() => null),
        ]);
        if (!active) return;
        setOrders(initialOrders);
        setSettings({
          store_name: currentSettings.store_name,
          whatsapp_number: currentSettings.whatsapp_number,
          bank_name: currentSettings.bank_name,
          bank_account_holder: currentSettings.bank_account_holder,
          bank_cbu_cvu: currentSettings.bank_cbu_cvu,
          bank_alias: currentSettings.bank_alias,
          transfer_instructions: currentSettings.transfer_instructions,
        });
        setFairModeActive(Boolean(currentSettings.fair_mode_active));
        setFairModeMessage(currentSettings.fair_mode_message ?? "");
        if (currentBootstrap) {
          setBootstrap(currentBootstrap);
          if (currentBootstrap.branding) {
            setBranding(currentBootstrap.branding);
          }
        }
      } catch {
        if (active) {
          router.replace("/admin/login");
        }
      } finally {
        if (active) {
          setLoadingAuth(false);
        }
      }
    }
    void init();
    return () => {
      active = false;
    };
  }, [router]);

  async function handleFilterChange(filter: string) {
    setStatusFilter(filter);
    await loadOrders(filter);
  }

  async function handleStatusAction(orderId: string, nextStatus: OrderStatus) {
    setUpdatingOrderId(orderId);
    setOrderError(null);
    try {
      await adminUpdateOrderStatus(orderId, nextStatus);
      await loadOrders(statusFilter);
    } catch (err) {
      setOrderError(
        err instanceof Error
          ? err.message
          : "No se pudo actualizar el estado del pedido.",
      );
    } finally {
      setUpdatingOrderId(null);
    }
  }

  async function handleGenerateReviewInvite(orderId: string) {
    setCreatingInviteOrderId(orderId);
    setOrderError(null);
    try {
      const invite = await adminCreateOrderReviewInvite(orderId);
      setReviewInvites((prev) => ({ ...prev, [orderId]: invite }));
    } catch (err) {
      setOrderError(
        err instanceof Error
          ? err.message
          : "No se pudo generar el enlace de reseña.",
      );
    } finally {
      setCreatingInviteOrderId(null);
    }
  }

  async function handleCopyReviewLink(orderId: string, reviewUrl: string) {
    const fullUrl = reviewUrl.startsWith("http")
      ? reviewUrl
      : `${window.location.origin}${reviewUrl}`;
    try {
      await navigator.clipboard.writeText(fullUrl);
      setCopiedInviteOrderId(orderId);
      setTimeout(() => {
        setCopiedInviteOrderId((cur) => (cur === orderId ? null : cur));
      }, 2500);
    } catch {
      // Ignore clipboard permission errors.
    }
  }

  async function handleSaveFairMode(e: FormEvent) {
    e.preventDefault();
    setSavingFairMode(true);
    setFairModeSaved(false);
    try {
      const updated = await adminUpdateFairMode(fairModeActive, fairModeMessage);
      setFairModeActive(Boolean(updated.fair_mode_active));
      setFairModeMessage(updated.fair_mode_message ?? "");
      setFairModeSaved(true);
    } finally {
      setSavingFairMode(false);
    }
  }

  async function handleLogoUpload(file: File | null) {
    if (!file) return;
    setUploadingLogo(true);
    setBrandingError(null);
    try {
      const { url } = await adminUploadImage(file);
      setBranding((prev) => ({ ...prev, logo_url: url }));
    } catch (err) {
      setBrandingError(
        err instanceof Error ? err.message : "No se pudo subir el logo.",
      );
    } finally {
      setUploadingLogo(false);
    }
  }

  async function handleSaveBranding(e: FormEvent) {
    e.preventDefault();
    setSavingBranding(true);
    setBrandingSaved(false);
    setBrandingError(null);
    try {
      const updated = await adminUpdateStoreBranding(branding);
      setBranding(updated.branding);
      setBrandingSaved(true);
    } catch (err) {
      setBrandingError(
        err instanceof Error ? err.message : "No se pudo guardar el branding.",
      );
    } finally {
      setSavingBranding(false);
    }
  }

  async function handleSaveSettings(e: FormEvent) {
    e.preventDefault();
    setSavingSettings(true);
    setSettingsSaved(false);
    try {
      await adminUpdateStoreSettings(settings);
      setSettingsSaved(true);
    } finally {
      setSavingSettings(false);
    }
  }

  async function handleToggleCurrentAccountsModule(enabled: boolean) {
    if (!bootstrap) return;
    setSavingModules(true);
    try {
      const updated = await adminUpdateBootstrapConfig({
        modules: {
          ...bootstrap.modules,
          current_accounts: enabled,
        },
        catalog_schema: bootstrap.catalog_schema,
        notification_channel: bootstrap.notification_channel,
        timezone: bootstrap.timezone,
      });
      setBootstrap(updated);
      if (!enabled && activeTab === "current_accounts") {
        setActiveTab("orders");
      }
    } finally {
      setSavingModules(false);
    }
  }

  async function handleLogout() {
    await adminLogout();
    router.replace("/admin/login");
  }

  if (loadingAuth) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background text-sm text-muted">
        Verificando sesión...
      </div>
    );
  }

  if (!user) {
    return null;
  }

  return (
    <div className="min-h-screen bg-background">
      <header className="border-b border-border bg-surface">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-4 py-3.5 sm:py-4">
          <div className="min-w-0">
            <span className="text-[11px] font-semibold uppercase tracking-widest text-secondary sm:text-xs">
              Backoffice
            </span>
            <h1 className="truncate text-xl font-bold text-foreground sm:text-2xl">
              {settings.store_name || storeConfig.storeName}
            </h1>
          </div>

          <div className="flex shrink-0 items-center gap-2 text-xs sm:gap-3">
            <span className="hidden text-muted sm:inline">{user.email}</span>
            <Link
              href="/"
              className="rounded-md border border-border px-2.5 py-1.5 hover:bg-subtle sm:px-3"
            >
              Ver tienda
            </Link>
            <button
              type="button"
              onClick={handleLogout}
              className="rounded-md border border-border px-2.5 py-1.5 text-muted hover:bg-subtle hover:text-foreground sm:px-3"
            >
              Salir
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl px-4 py-6 sm:py-8">
        <div className="flex flex-nowrap gap-2 overflow-x-auto border-b border-border pb-4">
          <button
            type="button"
            onClick={() => setActiveTab("orders")}
            className={`shrink-0 rounded-theme px-4 py-2 text-xs font-semibold sm:text-sm ${
              activeTab === "orders"
                ? "bg-primary text-primary-foreground"
                : "bg-surface text-foreground border border-border hover:bg-subtle"
            }`}
          >
            Órdenes y Comprobantes
          </button>
          {bootstrap?.modules?.pos_express !== false && (
            <button
              type="button"
              onClick={() => setActiveTab("quick_sales")}
              className={`shrink-0 rounded-theme px-4 py-2 text-xs font-semibold sm:text-sm ${
                activeTab === "quick_sales"
                  ? "bg-primary text-primary-foreground"
                  : "bg-surface text-foreground border border-border hover:bg-subtle"
              }`}
            >
              Ventas Rápidas
            </button>
          )}
          <button
            type="button"
            onClick={() => setActiveTab("catalog")}
            className={`shrink-0 rounded-theme px-4 py-2 text-xs font-semibold sm:text-sm ${
              activeTab === "catalog"
                ? "bg-primary text-primary-foreground"
                : "bg-surface text-foreground border border-border hover:bg-subtle"
            }`}
          >
            Catálogo
          </button>
          {bootstrap?.modules?.current_accounts && (
            <button
              type="button"
              onClick={() => setActiveTab("current_accounts")}
              className={`shrink-0 rounded-theme px-4 py-2 text-xs font-semibold sm:text-sm ${
                activeTab === "current_accounts"
                  ? "bg-primary text-primary-foreground"
                  : "bg-surface text-foreground border border-border hover:bg-subtle"
              }`}
            >
              Cuentas Corrientes
            </button>
          )}
          {bootstrap?.modules?.promotions !== false && (
            <button
              type="button"
              onClick={() => setActiveTab("promotions")}
              className={`shrink-0 rounded-theme px-4 py-2 text-xs font-semibold sm:text-sm ${
                activeTab === "promotions"
                  ? "bg-primary text-primary-foreground"
                  : "bg-surface text-foreground border border-border hover:bg-subtle"
              }`}
            >
              Promociones
            </button>
          )}
          <button
            type="button"
            onClick={() => setActiveTab("reviews")}
            className={`shrink-0 rounded-theme px-4 py-2 text-xs font-semibold sm:text-sm ${
              activeTab === "reviews"
                ? "bg-primary text-primary-foreground"
                : "bg-surface text-foreground border border-border hover:bg-subtle"
            }`}
          >
            Reseñas
          </button>
          <button
            type="button"
            onClick={() => setActiveTab("settings")}
            className={`shrink-0 rounded-theme px-4 py-2 text-xs font-semibold sm:text-sm ${
              activeTab === "settings"
                ? "bg-primary text-primary-foreground"
                : "bg-surface text-foreground border border-border hover:bg-subtle"
            }`}
          >
            Datos Bancarios y Tienda
          </button>
        </div>

        {activeTab === "orders" && (
          <section className="mt-6 space-y-6">
            {orderError && (
              <div
                role="alert"
                className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-xs text-red-800"
              >
                {orderError}
              </div>
            )}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap gap-2">
                {FILTER_OPTIONS.map((opt) => (
                  <button
                    key={opt.value}
                    type="button"
                    onClick={() => handleFilterChange(opt.value)}
                    className={`rounded-full border px-3.5 py-1.5 text-xs font-semibold ${
                      statusFilter === opt.value
                        ? "border-primary bg-primary text-primary-foreground"
                        : "border-border bg-surface text-foreground hover:bg-subtle"
                    }`}
                  >
                    {opt.label}
                  </button>
                ))}
              </div>
              <button
                type="button"
                onClick={() => loadOrders(statusFilter)}
                className="rounded-md border border-border bg-surface px-3 py-1.5 text-xs font-medium hover:bg-subtle"
              >
                Actualizar
              </button>
            </div>

            {loadingOrders ? (
              <p className="py-10 text-center text-sm text-muted">
                Cargando órdenes...
              </p>
            ) : orders.length === 0 ? (
              <div className="rounded-theme border border-border bg-surface p-10 text-center text-sm text-muted">
                No hay órdenes en este estado.
              </div>
            ) : (
              <div className="space-y-4">
                {orders.map((order) => (
                  <article
                    key={order.id}
                    className="grid gap-6 rounded-theme border border-border bg-surface p-6 lg:grid-cols-12"
                  >
                    <div className="space-y-3 lg:col-span-7">
                      <div className="flex flex-wrap items-center gap-3">
                        <h2 className="text-xl font-bold">
                          {order.order_number}
                        </h2>
                        <span className="rounded-full border border-border bg-subtle px-3 py-0.5 text-xs font-semibold">
                          {STATUS_LABELS[order.status]}
                        </span>
                        <span className="text-xs text-muted">
                          {new Date(order.created_at).toLocaleString("es-AR")}
                        </span>
                      </div>

                      <div className="grid gap-1 text-xs text-muted sm:grid-cols-2">
                        <p>
                          Cliente:{" "}
                          <strong className="text-foreground">
                            {order.customer_name}
                          </strong>
                        </p>
                        <p>
                          Tel:{" "}
                          <strong className="text-foreground">
                            {order.customer_phone}
                          </strong>
                        </p>
                        {order.customer_dni && (
                          <p>
                            DNI:{" "}
                            <strong className="text-foreground">
                              {order.customer_dni}
                            </strong>
                          </p>
                        )}
                        <p>
                          Entrega:{" "}
                          <strong className="text-foreground">
                            {order.delivery_type === "pickup"
                              ? "Retiro en tienda"
                              : `Envío: ${order.shipping_address}`}
                          </strong>
                        </p>
                      </div>

                      <ul className="divide-y divide-border rounded-md border border-border bg-background px-3 py-1 text-xs">
                        {order.items?.map((item) => (
                          <li
                            key={item.id}
                            className="flex items-center justify-between py-2"
                          >
                            <span>
                              {item.quantity}x {item.product_name_snapshot}
                            </span>
                            <span className="font-semibold">
                              {formatPriceCents(
                                item.subtotal_cents,
                                storeConfig.locale,
                                storeConfig.currency,
                              )}
                            </span>
                          </li>
                        ))}
                      </ul>

                      <p className="text-base font-bold text-foreground">
                        Total:{" "}
                        {formatPriceCents(
                          order.total_cents,
                          storeConfig.locale,
                          storeConfig.currency,
                        )}
                      </p>

                      <div className="flex flex-wrap gap-2 pt-2">
                        {order.status === "fair_pending_review" && (
                          <>
                            <button
                              type="button"
                              disabled={updatingOrderId === order.id}
                              onClick={() =>
                                handleStatusAction(order.id, "pending_transfer")
                              }
                              className="rounded-md bg-primary px-3.5 py-2 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
                            >
                              Aprobar stock (pedir transferencia)
                            </button>
                            <button
                              type="button"
                              disabled={updatingOrderId === order.id}
                              onClick={() =>
                                handleStatusAction(order.id, "paid")
                              }
                              className="rounded-md border border-border bg-background px-3.5 py-2 text-xs font-semibold hover:bg-subtle disabled:opacity-50"
                            >
                              Marcar pagado (en feria)
                            </button>
                          </>
                        )}
                        {(order.status === "pending_transfer" ||
                          order.status === "receipt_uploaded") && (
                          <button
                            type="button"
                            disabled={updatingOrderId === order.id}
                            onClick={() => handleStatusAction(order.id, "paid")}
                            className="rounded-md bg-primary px-3.5 py-2 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
                          >
                            Confirmar pago
                          </button>
                        )}
                        {order.status === "paid" && (
                          <button
                            type="button"
                            disabled={updatingOrderId === order.id}
                            onClick={() =>
                              handleStatusAction(order.id, "preparing")
                            }
                            className="rounded-md bg-secondary px-3.5 py-2 text-xs font-semibold text-secondary-foreground hover:opacity-90 disabled:opacity-50"
                          >
                            Marcar en preparación
                          </button>
                        )}
                        {order.status === "preparing" && (
                          <button
                            type="button"
                            disabled={updatingOrderId === order.id}
                            onClick={() =>
                              handleStatusAction(
                                order.id,
                                order.delivery_type === "pickup"
                                  ? "ready_for_pickup"
                                  : "shipped",
                              )
                            }
                            className="rounded-md bg-primary px-3.5 py-2 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
                          >
                            {order.delivery_type === "pickup"
                              ? "Listo para retirar"
                              : "Marcar enviado"}
                          </button>
                        )}
                        {order.status !== "cancelled" &&
                          order.status !== "shipped" &&
                          order.status !== "ready_for_pickup" &&
                          order.status !== "on_account" && (
                            <button
                              type="button"
                              disabled={updatingOrderId === order.id}
                              onClick={() =>
                                handleStatusAction(order.id, "cancelled")
                              }
                              className="rounded-md border border-red-300 px-3.5 py-2 text-xs font-medium text-red-700 hover:bg-red-50 disabled:opacity-50"
                            >
                              Cancelar y devolver stock
                            </button>
                          )}
                        {(() => {
                          const waUrl = buildCustomerWhatsAppUrl(
                            order,
                            settings.store_name || storeConfig.storeName,
                          );
                          if (!waUrl) return null;
                          return (
                            <a
                              href={waUrl}
                              target="_blank"
                              rel="noopener noreferrer"
                              className="rounded-md border border-primary/40 bg-subtle px-3.5 py-2 text-xs font-semibold text-foreground hover:bg-accent-soft"
                            >
                              Avisar por WhatsApp
                            </a>
                          );
                        })()}
                        {(order.status === "paid" ||
                          order.status === "preparing" ||
                          order.status === "ready_for_pickup" ||
                          order.status === "shipped") &&
                          (() => {
                            const invite = reviewInvites[order.id];
                            if (!invite) {
                              return (
                                <button
                                  type="button"
                                  disabled={creatingInviteOrderId === order.id}
                                  onClick={() =>
                                    void handleGenerateReviewInvite(order.id)
                                  }
                                  className="rounded-md border border-accent/60 bg-accent-soft/70 px-3.5 py-2 text-xs font-semibold text-foreground hover:bg-accent-soft disabled:opacity-50"
                                >
                                  {creatingInviteOrderId === order.id
                                    ? "Generando link..."
                                    : "Pedir reseña ★"}
                                </button>
                              );
                            }
                            return (
                              <>
                                {invite.whatsapp_url && (
                                  <a
                                    href={invite.whatsapp_url}
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    className="rounded-md bg-accent px-3.5 py-2 text-xs font-semibold text-foreground hover:opacity-90"
                                  >
                                    Enviar reseña por WhatsApp
                                  </a>
                                )}
                                <button
                                  type="button"
                                  onClick={() =>
                                    void handleCopyReviewLink(
                                      order.id,
                                      invite.review_url,
                                    )
                                  }
                                  className="rounded-md border border-border bg-background px-3 py-2 text-xs font-medium text-foreground hover:bg-subtle"
                                >
                                  {copiedInviteOrderId === order.id
                                    ? "¡Link copiado!"
                                    : "Copiar link reseña"}
                                </button>
                              </>
                            );
                          })()}
                      </div>
                    </div>

                    {/* Triangulation Panel */}
                    <div className="rounded-md border border-border bg-background p-4 lg:col-span-5">
                      <p className="text-xs font-semibold uppercase tracking-wider text-muted">
                        Triangulación de pago
                      </p>
                      <p className="mt-2 text-xs text-muted">
                        Titular declarado:{" "}
                        <strong className="text-foreground">
                          {order.transfer_sender_name || "No declarado aún"}
                        </strong>
                      </p>

                      {order.receipt_url ? (
                        <div className="mt-3 space-y-2">
                          <a
                            href={resolveAssetUrl(order.receipt_url)}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="relative block aspect-4/3 overflow-hidden rounded-md border border-border bg-surface"
                          >
                            <Image
                              src={resolveAssetUrl(order.receipt_url)}
                              alt={`Comprobante ${order.order_number}`}
                              fill
                              unoptimized
                              className="object-contain"
                            />
                          </a>
                          <a
                            href={resolveAssetUrl(order.receipt_url)}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="block text-center text-xs text-primary underline"
                          >
                            Abrir comprobante en nueva pestaña
                          </a>
                        </div>
                      ) : (
                        <div className="mt-4 flex h-36 items-center justify-center rounded-md border border-dashed border-border text-xs text-muted">
                          Sin comprobante adjunto todavía
                        </div>
                      )}
                    </div>
                  </article>
                ))}
              </div>
            )}
          </section>
        )}

        {activeTab === "quick_sales" && <AdminQuickSalesTab />}

        {activeTab === "catalog" && <AdminCatalogTab />}

        {activeTab === "current_accounts" && (
          <AdminCurrentAccountsTab userRole={user.role} />
        )}

        {activeTab === "promotions" && (
          <AdminPromotionsTab userRole={user.role} />
        )}

        {activeTab === "reviews" && <AdminReviewsTab userRole={user.role} />}

        {activeTab === "settings" && (
          <div className="mt-6 space-y-6">
            {user.role === "admin" && bootstrap && (
              <section className="max-w-2xl rounded-theme border border-border bg-surface p-6">
                <h2 className="text-2xl font-bold">Módulos internos</h2>
                <p className="mt-1 text-xs text-muted">
                  Activá capacidades opcionales del backoffice (nunca visibles para compradores en la tienda web).
                </p>
                <label className="mt-4 flex items-center gap-3 text-sm font-medium">
                  <input
                    type="checkbox"
                    disabled={savingModules}
                    checked={Boolean(bootstrap.modules.current_accounts)}
                    onChange={(e) =>
                      void handleToggleCurrentAccountsModule(e.target.checked)
                    }
                    className="h-4 w-4 rounded border-border"
                  />
                  <span>
                    Habilitar módulo de Cuentas Corrientes (ventas fiadas, cuotas y recordatorios)
                  </span>
                </label>
              </section>
            )}

            <section className="max-w-2xl rounded-theme border border-border bg-surface p-6">
              <h2 className="text-2xl font-bold">Modo Feria</h2>
              <p className="mt-1 text-xs text-muted">
                Al activarlo, los pedidos web no descuentan stock ni piden transferencia inmediata: quedan para revisar y coordinar por WhatsApp.
              </p>

              <form onSubmit={handleSaveFairMode} className="mt-4 space-y-4">
                {fairModeSaved && (
                  <div className="rounded-md border border-primary/30 bg-subtle px-3 py-2 text-xs text-foreground">
                    Estado de Modo Feria actualizado.
                  </div>
                )}

                <label className="flex items-center gap-3 text-sm font-medium">
                  <input
                    type="checkbox"
                    checked={fairModeActive}
                    onChange={(e) => setFairModeActive(e.target.checked)}
                    className="h-4 w-4 rounded border-border"
                  />
                  <span>Activar Modo Feria en la tienda web</span>
                </label>

                <div>
                  <label
                    htmlFor="fair-mode-message"
                    className="block text-xs font-medium text-muted"
                  >
                    Mensaje informativo para el banner web (opcional)
                  </label>
                  <input
                    id="fair-mode-message"
                    type="text"
                    value={fairModeMessage}
                    onChange={(e) => setFairModeMessage(e.target.value)}
                    placeholder="Ej: Hoy estamos en Feria Plaza Central hasta las 20 hs."
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                  />
                </div>

                <button
                  type="submit"
                  disabled={savingFairMode}
                  className="rounded-theme bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-60"
                >
                  {savingFairMode ? "Guardando..." : "Guardar Modo Feria"}
                </button>
              </form>
            </section>

            <section className="max-w-2xl rounded-theme border border-border bg-surface p-6">
              <h2 className="text-2xl font-bold">
                Identidad visual (Branding y Logo)
              </h2>
              <p className="mt-1 text-xs text-muted">
                Centralizado en PostgreSQL para la app móvil (Pulso) y el storefront web.
              </p>

              <form onSubmit={handleSaveBranding} className="mt-4 space-y-4">
                {brandingSaved && (
                  <div className="rounded-md border border-primary/30 bg-subtle px-3 py-2 text-xs text-foreground">
                    Identidad visual actualizada correctamente.
                  </div>
                )}
                {brandingError && (
                  <div
                    role="alert"
                    className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-xs text-red-800"
                  >
                    {brandingError}
                  </div>
                )}

                <div className="flex flex-wrap items-center gap-4">
                  {branding.logo_url ? (
                    <Image
                      src={resolveAssetUrl(branding.logo_url)}
                      alt="Logo de la tienda"
                      width={56}
                      height={56}
                      unoptimized
                      className="h-14 w-14 rounded-full border border-border object-cover"
                    />
                  ) : (
                    <div className="flex h-14 w-14 items-center justify-center rounded-full border border-dashed border-border text-xs text-muted">
                      Sin logo
                    </div>
                  )}
                  <div className="flex-1 space-y-1.5">
                    <label
                      htmlFor="brand-logo-file"
                      className="block text-xs font-medium text-muted"
                    >
                      Subir logo (PNG, JPG o WebP)
                    </label>
                    <input
                      id="brand-logo-file"
                      type="file"
                      accept="image/jpeg,image/png,image/webp"
                      disabled={uploadingLogo}
                      onChange={(e) =>
                        void handleLogoUpload(e.target.files?.[0] ?? null)
                      }
                      className="block w-full text-xs text-muted file:mr-3 file:rounded-md file:border file:border-border file:bg-subtle file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-foreground"
                    />
                  </div>
                </div>

                <div>
                  <label
                    htmlFor="brand-storefront-url"
                    className="block text-xs font-medium text-muted"
                  >
                    URL pública de la tienda (storefront_url)
                  </label>
                  <input
                    id="brand-storefront-url"
                    type="url"
                    value={branding.storefront_url}
                    onChange={(e) =>
                      setBranding({ ...branding, storefront_url: e.target.value })
                    }
                    placeholder="https://tienda.ejemplo.com"
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                  />
                </div>

                <div className="grid gap-3 sm:grid-cols-2">
                  {(
                    [
                      ["primary", "Color primario"],
                      ["secondary", "Color secundario"],
                      ["accent", "Color acento"],
                      ["background", "Fondo claro (#333333 legible)"],
                    ] as const
                  ).map(([field, label]) => (
                    <div key={field}>
                      <label
                        htmlFor={`brand-${field}`}
                        className="block text-xs font-medium text-muted"
                      >
                        {label}
                      </label>
                      <div className="mt-1 flex items-center gap-2">
                        <input
                          type="color"
                          aria-label={label}
                          value={
                            /^#[0-9A-Fa-f]{6}$/.test(branding[field])
                              ? branding[field]
                              : "#111827"
                          }
                          onChange={(e) =>
                            setBranding({ ...branding, [field]: e.target.value })
                          }
                          className="h-9 w-11 cursor-pointer rounded border border-border bg-background p-0.5"
                        />
                        <input
                          id={`brand-${field}`}
                          type="text"
                          required
                          pattern="^#[0-9A-Fa-f]{6}$"
                          value={branding[field]}
                          onChange={(e) =>
                            setBranding({ ...branding, [field]: e.target.value })
                          }
                          className="w-full rounded-md border border-border bg-background px-3 py-1.5 font-mono text-xs"
                        />
                      </div>
                    </div>
                  ))}
                </div>

                <button
                  type="submit"
                  disabled={savingBranding || uploadingLogo}
                  className="rounded-theme bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-60"
                >
                  {savingBranding ? "Guardando..." : "Guardar Branding"}
                </button>
              </form>
            </section>

            <section className="max-w-2xl rounded-theme border border-border bg-surface p-6">
            <h2 className="text-2xl font-bold">
              Datos bancarios y contacto de la tienda
            </h2>
            <p className="mt-1 text-xs text-muted">
              Estos datos se muestran automáticamente al finalizar la compra.
            </p>

            <form onSubmit={handleSaveSettings} className="mt-6 space-y-4">
              {settingsSaved && (
                <div className="rounded-md border border-primary/30 bg-subtle px-3 py-2 text-xs text-foreground">
                  Configuración guardada correctamente en PostgreSQL.
                </div>
              )}

              <div className="grid gap-4 sm:grid-cols-2">
                <div>
                  <label
                    htmlFor="set-store-name"
                    className="block text-xs font-medium text-muted"
                  >
                    Nombre de la tienda
                  </label>
                  <input
                    id="set-store-name"
                    type="text"
                    required
                    value={settings.store_name}
                    onChange={(e) =>
                      setSettings({ ...settings, store_name: e.target.value })
                    }
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label
                    htmlFor="set-whatsapp"
                    className="block text-xs font-medium text-muted"
                  >
                    WhatsApp (ej. 54911...)
                  </label>
                  <input
                    id="set-whatsapp"
                    type="text"
                    value={settings.whatsapp_number}
                    onChange={(e) =>
                      setSettings({
                        ...settings,
                        whatsapp_number: e.target.value,
                      })
                    }
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                  />
                </div>
              </div>

              <div className="grid gap-4 sm:grid-cols-2">
                <div>
                  <label
                    htmlFor="set-bank"
                    className="block text-xs font-medium text-muted"
                  >
                    Banco / Billetera (ej. Lemon)
                  </label>
                  <input
                    id="set-bank"
                    type="text"
                    value={settings.bank_name}
                    onChange={(e) =>
                      setSettings({ ...settings, bank_name: e.target.value })
                    }
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label
                    htmlFor="set-holder"
                    className="block text-xs font-medium text-muted"
                  >
                    Titular de la cuenta
                  </label>
                  <input
                    id="set-holder"
                    type="text"
                    value={settings.bank_account_holder}
                    onChange={(e) =>
                      setSettings({
                        ...settings,
                        bank_account_holder: e.target.value,
                      })
                    }
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                  />
                </div>
              </div>

              <div className="grid gap-4 sm:grid-cols-2">
                <div>
                  <label
                    htmlFor="set-alias"
                    className="block text-xs font-medium text-muted"
                  >
                    Alias
                  </label>
                  <input
                    id="set-alias"
                    type="text"
                    value={settings.bank_alias}
                    onChange={(e) =>
                      setSettings({ ...settings, bank_alias: e.target.value })
                    }
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label
                    htmlFor="set-cbu"
                    className="block text-xs font-medium text-muted"
                  >
                    CBU / CVU
                  </label>
                  <input
                    id="set-cbu"
                    type="text"
                    value={settings.bank_cbu_cvu}
                    onChange={(e) =>
                      setSettings({ ...settings, bank_cbu_cvu: e.target.value })
                    }
                    className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                  />
                </div>
              </div>

              <div>
                <label
                  htmlFor="set-instructions"
                  className="block text-xs font-medium text-muted"
                >
                  Instrucciones adicionales
                </label>
                <textarea
                  id="set-instructions"
                  rows={3}
                  value={settings.transfer_instructions}
                  onChange={(e) =>
                    setSettings({
                      ...settings,
                      transfer_instructions: e.target.value,
                    })
                  }
                  className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
                />
              </div>

              <button
                type="submit"
                disabled={savingSettings}
                className="rounded-theme bg-primary px-6 py-2.5 text-sm font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-60"
              >
                {savingSettings ? "Guardando..." : "Guardar configuración"}
              </button>
            </form>
          </section>
          </div>
        )}
      </main>
    </div>
  );
}


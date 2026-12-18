"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { storeConfig } from "@/config/store.config";
import {
  ApiError,
  createOrder,
  previewPromotions,
  uploadOrderReceipt,
} from "@/services/api";
import {
  formatPriceCents,
  type DeliveryType,
  type Order,
  type PromotionPreviewResult,
  type StoreSettings,
} from "@/types/store";

export interface CartItem {
  variantId: string;
  productName: string;
  attributesLabel: string;
  unitPriceCents: number;
  quantity: number;
  maxStock: number;
}

interface CartDialogProps {
  open: boolean;
  items: CartItem[];
  storeSettings?: StoreSettings | null;
  onClose: () => void;
  onUpdateQty: (variantId: string, delta: number) => void;
  onRemoveItem: (variantId: string) => void;
  onClearCart: () => void;
}

export function CartDialog({
  open,
  items,
  storeSettings,
  onClose,
  onUpdateQty,
  onRemoveItem,
  onClearCart,
}: CartDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [step, setStep] = useState<"cart" | "checkout" | "confirmed">("cart");
  const [customerName, setCustomerName] = useState("");
  const [customerDNI, setCustomerDNI] = useState("");
  const [customerEmail, setCustomerEmail] = useState("");
  const [customerPhone, setCustomerPhone] = useState("");
  const [deliveryType, setDeliveryType] = useState<DeliveryType>("pickup");
  const [shippingAddress, setShippingAddress] = useState("");
  const [customerNotes, setCustomerNotes] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState("");

  const [createdOrder, setCreatedOrder] = useState<Order | null>(null);
  const [senderName, setSenderName] = useState("");
  const [receiptFile, setReceiptFile] = useState<File | null>(null);
  const [uploadingReceipt, setUploadingReceipt] = useState(false);
  const [receiptUploaded, setReceiptUploaded] = useState(false);
  const [receiptError, setReceiptError] = useState("");
  const [copiedAlias, setCopiedAlias] = useState(false);
  const [couponInput, setCouponInput] = useState("");
  const [appliedCoupon, setAppliedCoupon] = useState("");
  const [promoPreview, setPromoPreview] =
    useState<PromotionPreviewResult | null>(null);
  const [couponError, setCouponError] = useState("");
  const [checkingCoupon, setCheckingCoupon] = useState(false);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    if (open && !dialog.open) {
      dialog.showModal();
    } else if (!open && dialog.open) {
      dialog.close();
    }
  }, [open]);

  useEffect(() => {
    if (!open || items.length === 0) return;
    let active = true;
    async function runPreview() {
      try {
        const res = await previewPromotions({
          items: items.map((i) => ({
            variant_id: i.variantId,
            quantity: i.quantity,
          })),
          coupon_code: appliedCoupon || undefined,
        });
        if (!active) return;
        setPromoPreview(res);
        setCouponError("");
      } catch (err) {
        if (!active) return;
        if (appliedCoupon) {
          setCouponError(
            err instanceof ApiError
              ? err.message
              : "El cupón no aplica a este carrito.",
          );
          setAppliedCoupon("");
        }
        setPromoPreview(null);
      }
    }
    void runPreview();
    return () => {
      active = false;
    };
  }, [open, items, appliedCoupon]);

  const subtotalCents = items.reduce(
    (sum, item) => sum + item.unitPriceCents * item.quantity,
    0,
  );
  const discountCents =
    items.length > 0 && promoPreview ? promoPreview.discount_cents : 0;
  const totalCents =
    items.length > 0 && promoPreview ? promoPreview.total_cents : subtotalCents;

  async function handleApplyCoupon() {
    const code = couponInput.trim().toUpperCase();
    if (!code || items.length === 0) return;
    setCheckingCoupon(true);
    setCouponError("");
    try {
      const res = await previewPromotions({
        items: items.map((i) => ({
          variant_id: i.variantId,
          quantity: i.quantity,
        })),
        coupon_code: code,
      });
      setPromoPreview(res);
      setAppliedCoupon(code);
      setCouponInput(code);
    } catch (err) {
      setCouponError(
        err instanceof ApiError
          ? err.message
          : "No pudimos validar ese cupón.",
      );
    } finally {
      setCheckingCoupon(false);
    }
  }

  function handleClearCoupon() {
    setAppliedCoupon("");
    setCouponInput("");
    setCouponError("");
  }

  const bankName =
    storeSettings?.bank_name || storeConfig.bankDemo.bankName;
  const accountHolder =
    storeSettings?.bank_account_holder || storeConfig.bankDemo.accountHolder;
  const bankAlias =
    storeSettings?.bank_alias || storeConfig.bankDemo.alias;
  const bankCBU =
    storeSettings?.bank_cbu_cvu || storeConfig.bankDemo.cbu;
  const whatsappNumber =
    storeSettings?.whatsapp_number || storeConfig.whatsappDemoNumber;

  function handleClose() {
    if (step === "confirmed") {
      setStep("cart");
      setCreatedOrder(null);
      setReceiptUploaded(false);
      setReceiptFile(null);
      setSenderName("");
    }
    setErrorMsg("");
    onClose();
  }

  async function handleConfirmOrder(e: FormEvent) {
    e.preventDefault();
    if (!customerName.trim() || !customerPhone.trim() || items.length === 0) {
      return;
    }

    setSubmitting(true);
    setErrorMsg("");
    try {
      const order = await createOrder({
        customer_name: customerName.trim(),
        customer_dni: customerDNI.trim(),
        customer_email: customerEmail.trim(),
        customer_phone: customerPhone.trim(),
        delivery_type: deliveryType,
        shipping_address:
          deliveryType === "shipping" ? shippingAddress.trim() : "",
        customer_notes: customerNotes.trim(),
        coupon_code: appliedCoupon || undefined,
        items: items.map((i) => ({
          variant_id: i.variantId,
          quantity: i.quantity,
        })),
      });
      setCreatedOrder(order);
      setAppliedCoupon("");
      setCouponInput("");
      setPromoPreview(null);
      setStep("confirmed");
      onClearCart();
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No pudimos registrar tu pedido. Verificá tu conexión.",
      );
    } finally {
      setSubmitting(false);
    }
  }

  async function handleUploadReceipt(e: FormEvent) {
    e.preventDefault();
    if (!createdOrder || !receiptFile) return;

    setUploadingReceipt(true);
    setReceiptError("");
    try {
      const updated = await uploadOrderReceipt(
        createdOrder.order_number,
        senderName.trim(),
        receiptFile,
      );
      setCreatedOrder(updated);
      setReceiptUploaded(true);
    } catch (err) {
      setReceiptError(
        err instanceof ApiError
          ? err.message
          : "No pudimos subir el comprobante. Probá nuevamente.",
      );
    } finally {
      setUploadingReceipt(false);
    }
  }

  async function handleCopyAlias() {
    try {
      await navigator.clipboard.writeText(bankAlias);
      setCopiedAlias(true);
      window.setTimeout(() => setCopiedAlias(false), 1800);
    } catch {
      // Clipboard API unavailable in restricted contexts.
    }
  }

  const confirmedTotal = createdOrder?.total_cents ?? totalCents;
  const orderNumber = createdOrder?.order_number ?? "";
  const whatsappMessage = encodeURIComponent(
    `Hola ${storeSettings?.store_name || storeConfig.storeName}! Generé el pedido ${orderNumber} por ${formatPriceCents(
      confirmedTotal,
      storeConfig.locale,
      storeConfig.currency,
    )}.`,
  );

  return (
    <dialog
      ref={dialogRef}
      onClose={handleClose}
      onClick={(e) => {
        if (e.target === dialogRef.current) {
          handleClose();
        }
      }}
      aria-labelledby="cart-dialog-title"
      className="m-0 mt-auto w-full max-w-none rounded-t-2xl rounded-b-none border border-border bg-surface p-0 text-foreground shadow-xl backdrop:bg-foreground/40 backdrop:backdrop-blur-xs sm:m-auto sm:max-w-lg sm:rounded-theme"
    >
      <div className="flex items-center justify-between border-b border-border px-4 py-3.5 sm:px-6 sm:py-4">
        <h2 id="cart-dialog-title" className="text-xl font-semibold sm:text-2xl">
          {step === "cart" && "Tu carrito"}
          {step === "checkout" && "Datos para el pedido"}
          {step === "confirmed" && "¡Pedido registrado!"}
        </h2>
        <button
          type="button"
          onClick={handleClose}
          aria-label="Cerrar carrito"
          className="min-h-9 rounded-md px-3 py-1.5 text-sm text-muted hover:bg-subtle hover:text-foreground"
        >
          Cerrar
        </button>
      </div>

      <div className="max-h-[82dvh] overflow-y-auto p-4 sm:p-6">
        {step === "cart" && (
          <>
            {items.length === 0 ? (
              <p className="py-8 text-center text-sm text-muted">
                Todavía no agregaste productos a tu carrito.
              </p>
            ) : (
              <ul className="divide-y divide-border">
                {items.map((item) => (
                  <li
                    key={item.variantId}
                    className="flex flex-col gap-3 py-4 first:pt-0 sm:flex-row sm:items-center sm:justify-between sm:gap-4"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-semibold">
                        {item.productName}
                      </p>
                      <p className="text-xs text-muted">
                        {item.attributesLabel}
                      </p>
                      <p className="mt-1 text-xs font-medium text-primary">
                        {formatPriceCents(
                          item.unitPriceCents,
                          storeConfig.locale,
                          storeConfig.currency,
                        )}
                      </p>
                    </div>

                    <div className="flex items-center justify-between gap-2 sm:justify-end">
                      <div className="flex items-center gap-2">
                        <button
                          type="button"
                          onClick={() => onUpdateQty(item.variantId, -1)}
                          aria-label={`Quitar una unidad de ${item.productName}`}
                          className="h-9 w-9 rounded-md border border-border text-sm hover:bg-subtle sm:h-8 sm:w-8"
                        >
                          -
                        </button>
                        <span className="w-6 text-center text-sm font-medium">
                          {item.quantity}
                        </span>
                        <button
                          type="button"
                          disabled={item.quantity >= item.maxStock}
                          onClick={() => onUpdateQty(item.variantId, 1)}
                          aria-label={`Agregar una unidad de ${item.productName}`}
                          className="h-9 w-9 rounded-md border border-border text-sm hover:bg-subtle disabled:opacity-40 sm:h-8 sm:w-8"
                        >
                          +
                        </button>
                      </div>
                      <button
                        type="button"
                        onClick={() => onRemoveItem(item.variantId)}
                        className="ml-2 py-1 text-xs text-muted underline hover:text-foreground"
                      >
                        Quitar
                      </button>
                    </div>
                  </li>
                ))}
              </ul>
            )}

            {items.length > 0 && (
              <div className="mt-6 space-y-3 border-t border-border pt-4">
                <div className="space-y-1.5">
                  <div className="flex gap-2">
                    <input
                      type="text"
                      value={couponInput}
                      onChange={(e) => setCouponInput(e.target.value.toUpperCase())}
                      placeholder="Código de cupón (opcional)"
                      className="min-w-0 flex-1 rounded-md border border-border bg-background px-3 py-2 text-xs uppercase placeholder:normal-case focus:border-primary focus:outline-none"
                    />
                    {appliedCoupon ? (
                      <button
                        type="button"
                        onClick={handleClearCoupon}
                        className="rounded-md border border-border px-3 py-2 text-xs font-medium text-muted hover:bg-subtle hover:text-foreground"
                      >
                        Quitar
                      </button>
                    ) : (
                      <button
                        type="button"
                        disabled={checkingCoupon || !couponInput.trim()}
                        onClick={() => void handleApplyCoupon()}
                        className="rounded-md border border-border bg-background px-3.5 py-2 text-xs font-semibold text-foreground hover:bg-subtle disabled:opacity-50"
                      >
                        {checkingCoupon ? "..." : "Aplicar"}
                      </button>
                    )}
                  </div>
                  {couponError && (
                    <p className="text-xs text-red-700">{couponError}</p>
                  )}
                </div>

                {discountCents > 0 && (
                  <div className="space-y-1 text-xs tabular-nums">
                    <div className="flex items-center justify-between text-muted">
                      <span>Subtotal</span>
                      <span>
                        {formatPriceCents(
                          subtotalCents,
                          storeConfig.locale,
                          storeConfig.currency,
                        )}
                      </span>
                    </div>
                    <div className="flex items-center justify-between font-semibold text-emerald-700">
                      <span>
                        Descuento{" "}
                        {promoPreview?.applied_promotion?.name
                          ? `(${promoPreview.applied_promotion.name})`
                          : ""}
                      </span>
                      <span>
                        -
                        {formatPriceCents(
                          discountCents,
                          storeConfig.locale,
                          storeConfig.currency,
                        )}
                      </span>
                    </div>
                  </div>
                )}

                <div className="flex items-center justify-between text-base font-semibold tabular-nums">
                  <span>Total estimado</span>
                  <span>
                    {formatPriceCents(
                      totalCents,
                      storeConfig.locale,
                      storeConfig.currency,
                    )}
                  </span>
                </div>
                <p className="text-xs text-muted">
                  Pago por transferencia bancaria y confirmación manual.
                </p>
                <button
                  type="button"
                  onClick={() => setStep("checkout")}
                  className="w-full rounded-theme bg-primary py-3 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary-hover"
                >
                  Continuar al checkout
                </button>
              </div>
            )}
          </>
        )}

        {step === "checkout" && (
          <form onSubmit={handleConfirmOrder} className="space-y-3.5">
            {errorMsg && (
              <div
                role="alert"
                className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-xs text-red-800"
              >
                {errorMsg}
              </div>
            )}

            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label
                  htmlFor="checkout-name"
                  className="block text-xs font-medium text-muted"
                >
                  Nombre y apellido *
                </label>
                <input
                  id="checkout-name"
                  type="text"
                  required
                  value={customerName}
                  onChange={(e) => setCustomerName(e.target.value)}
                  placeholder="Ej. Laura Gómez"
                  className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm focus:border-primary focus:outline-none"
                />
              </div>

              <div>
                <label
                  htmlFor="checkout-dni"
                  className="block text-xs font-medium text-muted"
                >
                  DNI (para seguimiento)
                </label>
                <input
                  id="checkout-dni"
                  type="text"
                  value={customerDNI}
                  onChange={(e) => setCustomerDNI(e.target.value)}
                  placeholder="Ej. 35123456"
                  className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm focus:border-primary focus:outline-none"
                />
              </div>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label
                  htmlFor="checkout-phone"
                  className="block text-xs font-medium text-muted"
                >
                  WhatsApp / Teléfono *
                </label>
                <input
                  id="checkout-phone"
                  type="tel"
                  required
                  value={customerPhone}
                  onChange={(e) => setCustomerPhone(e.target.value)}
                  placeholder="Ej. 11 5555-1234"
                  className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm focus:border-primary focus:outline-none"
                />
              </div>

              <div>
                <label
                  htmlFor="checkout-email"
                  className="block text-xs font-medium text-muted"
                >
                  Email (opcional)
                </label>
                <input
                  id="checkout-email"
                  type="email"
                  value={customerEmail}
                  onChange={(e) => setCustomerEmail(e.target.value)}
                  placeholder="tu@email.com"
                  className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm focus:border-primary focus:outline-none"
                />
              </div>
            </div>

            <fieldset>
              <legend className="text-xs font-medium text-muted">
                Modalidad de entrega
              </legend>
              <div className="mt-1.5 grid grid-cols-2 gap-2">
                <button
                  type="button"
                  onClick={() => setDeliveryType("pickup")}
                  className={`rounded-md border px-3 py-2 text-xs font-medium ${
                    deliveryType === "pickup"
                      ? "border-primary bg-primary text-primary-foreground"
                      : "border-border bg-background text-foreground"
                  }`}
                >
                  Retiro en tienda
                </button>
                <button
                  type="button"
                  onClick={() => setDeliveryType("shipping")}
                  className={`rounded-md border px-3 py-2 text-xs font-medium ${
                    deliveryType === "shipping"
                      ? "border-primary bg-primary text-primary-foreground"
                      : "border-border bg-background text-foreground"
                  }`}
                >
                  Envío a domicilio
                </button>
              </div>
            </fieldset>

            {deliveryType === "shipping" && (
              <div>
                <label
                  htmlFor="checkout-address"
                  className="block text-xs font-medium text-muted"
                >
                  Dirección de envío *
                </label>
                <input
                  id="checkout-address"
                  type="text"
                  required
                  value={shippingAddress}
                  onChange={(e) => setShippingAddress(e.target.value)}
                  placeholder="Calle, altura, localidad"
                  className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm focus:border-primary focus:outline-none"
                />
              </div>
            )}

            <div>
              <label
                htmlFor="checkout-notes"
                className="block text-xs font-medium text-muted"
              >
                Notas (opcional)
              </label>
              <input
                id="checkout-notes"
                type="text"
                value={customerNotes}
                onChange={(e) => setCustomerNotes(e.target.value)}
                placeholder="Horario preferido, piso/depto, etc."
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm focus:border-primary focus:outline-none"
              />
            </div>

            <div className="flex items-center justify-between border-t border-border pt-4 text-sm font-semibold">
              <span>Total a transferir</span>
              <span>
                {formatPriceCents(
                  totalCents,
                  storeConfig.locale,
                  storeConfig.currency,
                )}
              </span>
            </div>

            <div className="flex gap-2">
              <button
                type="button"
                disabled={submitting}
                onClick={() => setStep("cart")}
                className="w-1/3 rounded-theme border border-border py-2.5 text-sm font-medium hover:bg-subtle disabled:opacity-50"
              >
                Volver
              </button>
              <button
                type="submit"
                disabled={submitting}
                className="w-2/3 rounded-theme bg-primary py-2.5 text-sm font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-60"
              >
                {submitting ? "Registrando..." : "Confirmar pedido"}
              </button>
            </div>
          </form>
        )}

        {step === "confirmed" && createdOrder && (
          <div className="space-y-4">
            <div className="rounded-theme border border-accent/40 bg-accent-soft/40 p-4">
              <p className="text-xs font-semibold uppercase tracking-wider text-primary">
                {createdOrder.status === "fair_pending_review"
                  ? "Pedido recibido (Modo Feria)"
                  : "Orden confirmada"}
              </p>
              <p className="mt-1 text-2xl font-bold">{orderNumber}</p>
              <p className="mt-1 text-sm text-muted">
                {createdOrder.status === "fair_pending_review"
                  ? "Total estimado:"
                  : "Total a transferir:"}{" "}
                <strong className="text-foreground">
                  {formatPriceCents(
                    confirmedTotal,
                    storeConfig.locale,
                    storeConfig.currency,
                  )}
                </strong>
              </p>
            </div>

            {createdOrder.status === "fair_pending_review" ? (
              <div className="space-y-2 rounded-theme border border-border bg-background p-4 text-sm">
                <p className="font-semibold">
                  ¡Recibimos tu pedido mientras estamos en feria!
                </p>
                <p className="text-xs leading-relaxed text-muted">
                  No realices la transferencia todavía. Escribinos por WhatsApp
                  para confirmar el stock al cierre de la feria o coordinar si
                  podés retirarlo directamente por nuestro stand.
                </p>
              </div>
            ) : (
              <>
                <div className="space-y-2 rounded-theme border border-border bg-background p-4 text-sm">
                  <p className="font-semibold">Datos para transferir:</p>
                  <p className="text-xs text-muted">
                    Banco / Billetera:{" "}
                    <span className="text-foreground">{bankName}</span>
                  </p>
                  <p className="text-xs text-muted">
                    Titular:{" "}
                    <span className="text-foreground">{accountHolder}</span>
                  </p>
                  <div className="flex items-center justify-between gap-2 pt-1">
                    <p className="text-xs text-muted">
                      Alias:{" "}
                      <code className="rounded bg-subtle px-1.5 py-0.5 font-mono text-foreground">
                        {bankAlias}
                      </code>
                    </p>
                    <button
                      type="button"
                      onClick={handleCopyAlias}
                      className="rounded-md border border-border px-2.5 py-1 text-xs font-medium hover:bg-subtle"
                    >
                      {copiedAlias ? "¡Copiado!" : "Copiar alias"}
                    </button>
                  </div>
                  {bankCBU && (
                    <p className="text-xs text-muted">
                      CBU/CVU:{" "}
                      <code className="rounded bg-subtle px-1.5 py-0.5 font-mono text-foreground">
                        {bankCBU}
                      </code>
                    </p>
                  )}
                </div>

                {!receiptUploaded ? (
                  <form
                    onSubmit={handleUploadReceipt}
                    className="space-y-3 rounded-theme border border-border bg-surface p-4"
                  >
                    <p className="text-sm font-semibold">
                      ¿Ya transferiste? Subí tu comprobante
                    </p>
                    {receiptError && (
                      <p className="text-xs text-red-700">{receiptError}</p>
                    )}
                    <div>
                      <label
                        htmlFor="sender-name"
                        className="block text-xs font-medium text-muted"
                      >
                        Titular desde el que transferiste
                      </label>
                      <input
                        id="sender-name"
                        type="text"
                        required
                        value={senderName}
                        onChange={(e) => setSenderName(e.target.value)}
                        placeholder="Nombre del titular de la cuenta"
                        className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-base focus:border-primary focus:outline-none sm:text-xs"
                      />
                    </div>
                    <div>
                      <label
                        htmlFor="receipt-file"
                        className="block text-xs font-medium text-muted"
                      >
                        Imagen del comprobante (JPG, PNG o WEBP)
                      </label>
                      <input
                        id="receipt-file"
                        type="file"
                        required
                        accept="image/jpeg,image/png,image/webp"
                        onChange={(e) =>
                          setReceiptFile(e.target.files?.[0] ?? null)
                        }
                        className="mt-1 block w-full text-xs text-muted file:mr-3 file:rounded-md file:border file:border-border file:bg-subtle file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-foreground"
                      />
                    </div>
                    <button
                      type="submit"
                      disabled={uploadingReceipt || !receiptFile}
                      className="w-full rounded-theme bg-primary py-3 text-sm font-semibold text-primary-foreground shadow-sm transition-colors hover:bg-primary-hover disabled:cursor-not-allowed disabled:border disabled:border-border disabled:bg-subtle disabled:text-foreground/60 disabled:shadow-none"
                    >
                      {uploadingReceipt
                        ? "Subiendo comprobante..."
                        : "Enviar comprobante para revisión"}
                    </button>
                  </form>
                ) : (
                  <div className="rounded-theme border border-primary/30 bg-subtle p-4 text-xs text-foreground">
                    <strong>¡Comprobante recibido!</strong> Lo estamos revisando y te
                    confirmamos a la brevedad.
                  </div>
                )}
              </>
            )}

            <a
              href={`https://wa.me/${whatsappNumber}?text=${whatsappMessage}`}
              target="_blank"
              rel="noopener noreferrer"
              className={
                createdOrder.status === "fair_pending_review"
                  ? "block w-full rounded-theme bg-primary py-3 text-center text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary-hover"
                  : "block w-full rounded-theme border-2 border-primary/30 bg-surface py-3 text-center text-sm font-semibold text-foreground transition-colors hover:bg-subtle"
              }
            >
              {createdOrder.status === "fair_pending_review"
                ? "Coordinar por WhatsApp"
                : "Avisar por WhatsApp"}
            </a>
          </div>
        )}
      </div>
    </dialog>
  );
}

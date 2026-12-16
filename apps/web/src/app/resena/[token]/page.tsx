"use client";

import Image from "next/image";
import Link from "next/link";
import { useParams } from "next/navigation";
import { Suspense, useEffect, useState, type FormEvent } from "react";
import { StarRatingInput } from "@/components/StarRating";
import { storeConfig } from "@/config/store.config";
import {
  ApiError,
  getReviewInvite,
  resolveAssetUrl,
  submitInviteReviews,
} from "@/services/api";
import type { ReviewInviteContext, SubmitReviewsPayload } from "@/types/store";

interface ProductDraft {
  rating: number;
  comment: string;
}

function ReviewInviteContent() {
  const params = useParams<{ token: string }>();
  const token = typeof params?.token === "string" ? params.token : "";

  const [invite, setInvite] = useState<ReviewInviteContext | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);

  const [displayName, setDisplayName] = useState("");
  const [storeRating, setStoreRating] = useState(0);
  const [storeComment, setStoreComment] = useState("");
  const [productDrafts, setProductDrafts] = useState<
    Record<string, ProductDraft>
  >({});

  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [submittedCount, setSubmittedCount] = useState<number | null>(null);

  useEffect(() => {
    let active = true;
    async function load() {
      if (!token) {
        setLoadError("El enlace de reseña no es válido.");
        setLoading(false);
        return;
      }
      setLoading(true);
      setLoadError(null);
      try {
        const data = await getReviewInvite(token);
        if (!active) return;
        setInvite(data);
        setDisplayName(data.suggested_display_name);
      } catch (err) {
        if (!active) return;
        if (err instanceof ApiError && err.status === 410) {
          setLoadError(
            "Este enlace de reseña venció. Podés pedir uno nuevo por WhatsApp o validar tu compra desde la tienda.",
          );
        } else if (err instanceof ApiError && err.status === 404) {
          setLoadError(
            "No encontramos este enlace de reseña. Verificá que lo hayas copiado completo.",
          );
        } else {
          setLoadError(
            "No pudimos cargar tu enlace de reseña en este momento.",
          );
        }
      } finally {
        if (active) setLoading(false);
      }
    }
    void load();
    return () => {
      active = false;
    };
  }, [token]);

  function updateProductDraft(productId: string, patch: Partial<ProductDraft>) {
    setProductDrafts((prev) => {
      const current = prev[productId] ?? { rating: 0, comment: "" };
      return { ...prev, [productId]: { ...current, ...patch } };
    });
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!invite) return;
    setSubmitError(null);

    const payload: SubmitReviewsPayload = {
      author_display_name: displayName.trim(),
    };

    if (!invite.store_review_submitted && storeRating > 0) {
      payload.store_review = {
        rating: storeRating,
        comment: storeComment.trim(),
      };
    }

    const productReviews = invite.items
      .filter((item) => !item.already_reviewed)
      .map((item) => ({
        product_id: item.product_id,
        rating: productDrafts[item.product_id]?.rating ?? 0,
        comment: (productDrafts[item.product_id]?.comment ?? "").trim(),
      }))
      .filter((pr) => pr.rating > 0);

    if (productReviews.length > 0) {
      payload.product_reviews = productReviews;
    }

    if (!payload.store_review && !payload.product_reviews) {
      setSubmitError(
        "Elegí al menos una calificación con estrellas (para la tienda o algún producto) antes de publicar.",
      );
      return;
    }

    setSubmitting(true);
    try {
      const result = await submitInviteReviews(token, payload);
      setSubmittedCount(result.reviews.length);
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setSubmitError(
          "Ya habías enviado una reseña para esta compra o alguno de estos productos.",
        );
      } else {
        setSubmitError(
          err instanceof Error
            ? err.message
            : "No pudimos publicar tu reseña. Intentá de nuevo.",
        );
      }
    } finally {
      setSubmitting(false);
    }
  }

  const storeTitle = invite?.store_name?.trim() || storeConfig.storeName;
  const pendingItems = invite?.items.filter((i) => !i.already_reviewed) ?? [];
  const allAlreadyReviewed =
    invite !== null &&
    invite.store_review_submitted &&
    pendingItems.length === 0;

  return (
    <div className="min-h-screen bg-background px-4 py-8 sm:py-12">
      <div className="mx-auto max-w-xl">
        <header className="mb-6 text-center">
          <Link
            href="/"
            className="font-display text-2xl font-bold text-foreground hover:opacity-80"
          >
            {storeTitle}
          </Link>
          <p className="mt-1 text-xs uppercase tracking-widest text-secondary">
            Reseña de compra verificada · Sin registro
          </p>
        </header>

        {loading ? (
          <div className="rounded-theme border border-border bg-surface p-8 text-center text-sm text-muted">
            Cargando tu compra...
          </div>
        ) : loadError ? (
          <div className="rounded-theme border border-border bg-surface p-8 text-center">
            <p className="text-sm font-medium text-foreground">{loadError}</p>
            <Link
              href="/#reviews"
              className="mt-5 inline-flex rounded-theme bg-primary px-5 py-2.5 text-xs font-semibold text-primary-foreground hover:bg-primary-hover"
            >
              Volver a la tienda
            </Link>
          </div>
        ) : submittedCount !== null ? (
          <div className="rounded-theme border border-border bg-surface p-8 text-center">
            <span className="inline-flex h-12 w-12 items-center justify-center rounded-full bg-accent-soft text-2xl">
              ★
            </span>
            <h1 className="mt-4 text-2xl font-bold text-foreground">
              ¡Gracias por tu reseña!
            </h1>
            <p className="mt-2 text-sm text-muted">
              {submittedCount === 1
                ? "Tu opinión ya quedó publicada con el sello de Compra verificada."
                : `Tus ${submittedCount} opiniones ya quedaron publicadas con el sello de Compra verificada.`}
            </p>
            <Link
              href="/#reviews"
              className="mt-6 inline-flex rounded-theme bg-primary px-5 py-2.5 text-xs font-semibold text-primary-foreground hover:bg-primary-hover"
            >
              Ver reseñas en la tienda
            </Link>
          </div>
        ) : allAlreadyReviewed ? (
          <div className="rounded-theme border border-border bg-surface p-8 text-center">
            <h1 className="text-xl font-bold text-foreground">
              ¡Ya calificaste esta compra!
            </h1>
            <p className="mt-2 text-sm text-muted">
              Gracias por haber compartido tu experiencia sobre el pedido{" "}
              <strong>{invite.order_number}</strong>.
            </p>
            <Link
              href="/#reviews"
              className="mt-6 inline-flex rounded-theme bg-primary px-5 py-2.5 text-xs font-semibold text-primary-foreground hover:bg-primary-hover"
            >
              Ir a la tienda
            </Link>
          </div>
        ) : (
          invite && (
            <form onSubmit={handleSubmit} className="space-y-6">
              <div className="rounded-theme border border-border bg-surface p-5 sm:p-6">
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-3">
                  <span className="text-xs font-semibold text-muted">
                    Pedido{" "}
                    <strong className="text-foreground">
                      {invite.order_number}
                    </strong>
                  </span>
                  <span className="rounded-full bg-accent-soft/80 px-2.5 py-0.5 text-[11px] font-semibold text-primary">
                    Compra verificada
                  </span>
                </div>

                {/* Store review block (main focus) */}
                {invite.store_review_submitted ? (
                  <p className="mt-4 rounded-md bg-subtle/60 px-3 py-2 text-xs text-muted">
                    Ya enviaste tu reseña general sobre {storeTitle}. Podés
                    calificar los productos que te falten debajo.
                  </p>
                ) : (
                  <div className="mt-5">
                    <h1 className="text-xl font-bold text-foreground">
                      ¿Cómo fue tu experiencia con {storeTitle}?
                    </h1>
                    <p className="mt-1 text-xs text-muted">
                      Tu opinión se publica al instante y ayuda a otras personas
                      a comprar con confianza.
                    </p>

                    <div className="mt-4">
                      <StarRatingInput
                        value={storeRating}
                        onChange={setStoreRating}
                        label={`Calificación para ${storeTitle}`}
                        size="lg"
                      />
                    </div>

                    <div className="mt-4">
                      <label
                        htmlFor="store-review-comment"
                        className="block text-xs font-semibold text-foreground"
                      >
                        Contanos qué te pareció (opcional)
                      </label>
                      <textarea
                        id="store-review-comment"
                        rows={3}
                        maxLength={1000}
                        placeholder="Ej: Excelente atención, llegó rapidísimo y tal cual las fotos."
                        value={storeComment}
                        onChange={(e) => setStoreComment(e.target.value)}
                        className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm text-foreground focus:border-primary focus:outline-none"
                      />
                    </div>
                  </div>
                )}
              </div>

              {/* Optional product reviews */}
              {pendingItems.length > 0 && (
                <div className="rounded-theme border border-border bg-surface p-5 sm:p-6">
                  <h2 className="text-base font-bold text-foreground">
                    ¿Querés puntuar los productos que llevaste?{" "}
                    <span className="text-xs font-normal text-muted">
                      (opcional)
                    </span>
                  </h2>

                  <div className="mt-4 space-y-4">
                    {pendingItems.map((item) => {
                      const draft = productDrafts[item.product_id] ?? {
                        rating: 0,
                        comment: "",
                      };
                      return (
                        <div
                          key={item.product_id}
                          className="rounded-md border border-border bg-background p-4"
                        >
                          <div className="flex items-center gap-3">
                            {item.image_url && (
                              <Image
                                src={resolveAssetUrl(item.image_url)}
                                alt={item.product_name}
                                width={48}
                                height={48}
                                unoptimized
                                className="h-12 w-12 shrink-0 rounded-md border border-border object-cover"
                              />
                            )}
                            <div className="min-w-0 flex-1">
                              <p className="truncate text-sm font-semibold text-foreground">
                                {item.product_name}
                              </p>
                              <div className="mt-1">
                                <StarRatingInput
                                  value={draft.rating}
                                  onChange={(rating) =>
                                    updateProductDraft(item.product_id, {
                                      rating,
                                    })
                                  }
                                  label={`Calificación para ${item.product_name}`}
                                  size="md"
                                />
                              </div>
                            </div>
                          </div>

                          {draft.rating > 0 && (
                            <textarea
                              rows={2}
                              maxLength={1000}
                              placeholder={`Comentario sobre ${item.product_name} (opcional)`}
                              value={draft.comment}
                              onChange={(e) =>
                                updateProductDraft(item.product_id, {
                                  comment: e.target.value,
                                })
                              }
                              className="mt-3 w-full rounded-md border border-border bg-surface px-3 py-2 text-xs text-foreground focus:border-primary focus:outline-none"
                            />
                          )}
                        </div>
                      );
                    })}
                  </div>
                </div>
              )}

              {/* Public display name + submit */}
              <div className="rounded-theme border border-border bg-surface p-5 sm:p-6">
                <label
                  htmlFor="review-display-name"
                  className="block text-xs font-semibold text-foreground"
                >
                  ¿Cómo querés que aparezca tu nombre?
                </label>
                <p className="mt-0.5 text-[11px] text-muted">
                  Nunca mostramos tu teléfono, DNI ni correo electrónico.
                </p>
                <input
                  id="review-display-name"
                  type="text"
                  required
                  minLength={2}
                  maxLength={80}
                  value={displayName}
                  onChange={(e) => setDisplayName(e.target.value)}
                  className="mt-2 w-full rounded-md border border-border bg-background px-3 py-2 text-sm text-foreground focus:border-primary focus:outline-none"
                />

                {submitError && (
                  <p
                    role="alert"
                    className="mt-4 rounded-md border border-red-300 bg-red-50 px-3 py-2 text-xs text-red-800"
                  >
                    {submitError}
                  </p>
                )}

                <button
                  type="submit"
                  disabled={submitting}
                  className="mt-5 w-full rounded-theme bg-primary px-5 py-3 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary-hover disabled:opacity-50"
                >
                  {submitting ? "Publicando..." : "Publicar reseña"}
                </button>
              </div>
            </form>
          )
        )}
      </div>
    </div>
  );
}

export default function ReviewInvitePage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-background text-sm text-muted">
          Cargando tu compra...
        </div>
      }
    >
      <ReviewInviteContent />
    </Suspense>
  );
}


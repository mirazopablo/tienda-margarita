"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { ApiError, getPublicReviews, verifyOrderForReview } from "@/services/api";
import type { PublicReviewsResponse, Review, ReviewSummary } from "@/types/store";
import { StarRatingDisplay } from "./StarRating";

interface StoreReviewsSectionProps {
  initialData: PublicReviewsResponse | null;
  storeName: string;
}

const EMPTY_SUMMARY: ReviewSummary = {
  average_rating: 0,
  total_count: 0,
  distribution: { "1": 0, "2": 0, "3": 0, "4": 0, "5": 0 },
};

function formatReviewDate(iso: string): string {
  try {
    return new Intl.DateTimeFormat("es-AR", {
      day: "numeric",
      month: "short",
      year: "numeric",
    }).format(new Date(iso));
  } catch {
    return "";
  }
}

export function StoreReviewsSection({
  initialData,
  storeName,
}: StoreReviewsSectionProps) {
  const router = useRouter();
  const dialogRef = useRef<HTMLDialogElement | null>(null);

  const [reviews, setReviews] = useState<Review[]>(initialData?.items ?? []);
  const [summary, setSummary] = useState<ReviewSummary>(
    initialData?.summary ?? EMPTY_SUMMARY,
  );
  const [page, setPage] = useState(initialData?.page ?? 1);
  const [hasMore, setHasMore] = useState(initialData?.has_more ?? false);
  const [loadingMore, setLoadingMore] = useState(false);

  const [dialogOpen, setDialogOpen] = useState(false);
  const [orderNumber, setOrderNumber] = useState("");
  const [verification, setVerification] = useState("");
  const [verifying, setVerifying] = useState(false);
  const [verifyError, setVerifyError] = useState<string | null>(null);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (dialogOpen && !dialog.open) {
      dialog.showModal();
    } else if (!dialogOpen && dialog.open) {
      dialog.close();
    }
  }, [dialogOpen]);

  async function handleLoadMore() {
    setLoadingMore(true);
    try {
      const nextPage = page + 1;
      const res = await getPublicReviews({
        scope: "store",
        page: nextPage,
        limit: 6,
      });
      setReviews((prev) => [...prev, ...res.items]);
      setSummary(res.summary);
      setPage(res.page);
      setHasMore(res.has_more);
    } finally {
      setLoadingMore(false);
    }
  }

  async function handleVerifyOrder(e: FormEvent) {
    e.preventDefault();
    setVerifyError(null);
    setVerifying(true);
    try {
      const res = await verifyOrderForReview(orderNumber.trim(), verification.trim());
      setDialogOpen(false);
      router.push(`/resena/${encodeURIComponent(res.token)}`);
    } catch (err) {
      if (err instanceof ApiError && err.status === 429) {
        setVerifyError(
          "Demasiados intentos en pocos minutos. Probá nuevamente más tarde.",
        );
      } else if (err instanceof ApiError && err.status === 404) {
        setVerifyError(
          "No encontramos una compra pagada con esos datos. Revisá el número de orden y tu DNI o últimos 4 dígitos del teléfono.",
        );
      } else {
        setVerifyError(
          err instanceof Error
            ? err.message
            : "No pudimos verificar tu pedido en este momento.",
        );
      }
    } finally {
      setVerifying(false);
    }
  }

  return (
    <section id="reviews" className="border-t border-border bg-background py-14">
      <div className="mx-auto max-w-6xl px-4">
        <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-end">
          <div>
            <span className="text-xs font-semibold uppercase tracking-widest text-secondary">
              Compras verificadas
            </span>
            <h2 className="mt-1 text-3xl font-bold text-foreground">
              Qué dicen quienes compraron
            </h2>
            {summary.total_count > 0 ? (
              <div className="mt-2 flex flex-wrap items-center gap-2.5 text-sm text-muted">
                <StarRatingDisplay rating={summary.average_rating} size="md" />
                <strong className="text-base font-bold text-foreground">
                  {summary.average_rating.toFixed(1)}
                </strong>
                <span>
                  · {summary.total_count}{" "}
                  {summary.total_count === 1
                    ? "reseña verificada"
                    : "reseñas verificadas"}
                </span>
              </div>
            ) : (
              <p className="mt-1.5 text-sm text-muted">
                Todas las opiniones corresponden a compras reales confirmadas en{" "}
                {storeName}.
              </p>
            )}
          </div>

          <button
            type="button"
            onClick={() => {
              setVerifyError(null);
              setDialogOpen(true);
            }}
            className="inline-flex shrink-0 items-center justify-center rounded-theme border border-primary/30 bg-surface px-4 py-2.5 text-xs font-semibold text-foreground transition-colors hover:bg-subtle sm:text-sm"
          >
            ¿Compraste acá? Dejá tu reseña
          </button>
        </div>

        {reviews.length === 0 ? (
          <div className="mt-8 rounded-theme border border-dashed border-border bg-surface p-8 text-center">
            <p className="text-sm font-medium text-foreground">
              Todavía no hay reseñas publicadas.
            </p>
            <p className="mt-1 text-xs text-muted">
              Si ya recibiste tu pedido, podés ser la primera persona en contar tu
              experiencia sin necesidad de registrarte.
            </p>
          </div>
        ) : (
          <>
            <div className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {reviews.map((review) => (
                <article
                  key={review.id}
                  className="flex flex-col justify-between rounded-theme border border-border bg-surface p-5"
                >
                  <div>
                    <div className="flex items-center justify-between gap-2">
                      <StarRatingDisplay rating={review.rating} size="sm" />
                      <span className="rounded-full bg-accent-soft/70 px-2.5 py-0.5 text-[11px] font-semibold text-primary">
                        Compra verificada
                      </span>
                    </div>

                    {review.comment && (
                      <p className="mt-3 text-sm leading-relaxed text-foreground">
                        “{review.comment}”
                      </p>
                    )}

                    {review.store_reply && (
                      <div className="mt-3 rounded-md border-l-2 border-primary/50 bg-subtle/60 px-3 py-2 text-xs text-muted">
                        <p className="font-semibold text-foreground">
                          Respuesta de {storeName}
                        </p>
                        <p className="mt-0.5 leading-relaxed">
                          {review.store_reply}
                        </p>
                      </div>
                    )}
                  </div>

                  <footer className="mt-4 flex items-center justify-between border-t border-border/70 pt-3 text-xs text-muted">
                    <span className="font-semibold text-foreground">
                      {review.author_display_name}
                    </span>
                    <time dateTime={review.created_at}>
                      {formatReviewDate(review.created_at)}
                    </time>
                  </footer>
                </article>
              ))}
            </div>

            {hasMore && (
              <div className="mt-6 text-center">
                <button
                  type="button"
                  disabled={loadingMore}
                  onClick={handleLoadMore}
                  className="rounded-theme border border-border bg-surface px-5 py-2.5 text-xs font-semibold text-foreground hover:bg-subtle disabled:opacity-50"
                >
                  {loadingMore ? "Cargando..." : "Ver más reseñas"}
                </button>
              </div>
            )}
          </>
        )}
      </div>

      {/* Native modal dialog for passwordless order verification */}
      <dialog
        ref={dialogRef}
        onClose={() => setDialogOpen(false)}
        onClick={(e) => {
          if (e.target === dialogRef.current) {
            setDialogOpen(false);
          }
        }}
        className="m-auto w-[min(92vw,28rem)] rounded-theme border border-border bg-surface p-0 text-foreground shadow-xl backdrop:bg-black/50"
      >
        <div className="p-6">
          <div className="flex items-start justify-between gap-4">
            <div>
              <h3 className="text-lg font-bold text-foreground">
                Dejá tu reseña sin registrarte
              </h3>
              <p className="mt-1 text-xs text-muted">
                Validamos tu compra con tu número de orden para garantizar
                opiniones reales.
              </p>
            </div>
            <button
              type="button"
              onClick={() => setDialogOpen(false)}
              aria-label="Cerrar"
              className="rounded-md px-2 py-1 text-sm text-muted hover:bg-subtle hover:text-foreground"
            >
              ✕
            </button>
          </div>

          <form onSubmit={handleVerifyOrder} className="mt-5 space-y-4">
            <div>
              <label
                htmlFor="verify-order-number"
                className="block text-xs font-semibold text-foreground"
              >
                Número de orden
              </label>
              <input
                id="verify-order-number"
                type="text"
                required
                placeholder="Ej: ORD-2026-0012"
                value={orderNumber}
                onChange={(e) => setOrderNumber(e.target.value)}
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm text-foreground focus:border-primary focus:outline-none"
              />
            </div>

            <div>
              <label
                htmlFor="verify-order-check"
                className="block text-xs font-semibold text-foreground"
              >
                DNI o últimos 4 dígitos de tu teléfono
              </label>
              <input
                id="verify-order-check"
                type="text"
                inputMode="numeric"
                required
                placeholder="Ej: 7890 o tu DNI sin puntos"
                value={verification}
                onChange={(e) => setVerification(e.target.value)}
                className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm text-foreground focus:border-primary focus:outline-none"
              />
            </div>

            {verifyError && (
              <p
                role="alert"
                className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-xs text-red-800"
              >
                {verifyError}
              </p>
            )}

            <div className="flex items-center justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setDialogOpen(false)}
                className="rounded-md border border-border px-4 py-2 text-xs font-semibold text-muted hover:bg-subtle"
              >
                Cancelar
              </button>
              <button
                type="submit"
                disabled={verifying}
                className="rounded-md bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
              >
                {verifying ? "Verificando..." : "Continuar"}
              </button>
            </div>
          </form>
        </div>
      </dialog>
    </section>
  );
}


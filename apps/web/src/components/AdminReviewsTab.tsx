"use client";

import { useEffect, useState } from "react";
import {
  adminListReviews,
  adminReplyToReview,
  adminUpdateReviewVisibility,
} from "@/services/api";
import type { Review } from "@/types/store";
import { StarRatingDisplay } from "./StarRating";

interface AdminReviewsTabProps {
  userRole: string;
}

export function AdminReviewsTab({ userRole }: AdminReviewsTabProps) {
  const [reviews, setReviews] = useState<Review[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [scope, setScope] = useState<"all" | "store" | "product">("all");
  const [unrepliedOnly, setUnrepliedOnly] = useState(false);
  const [includeHidden, setIncludeHidden] = useState(false);
  const [reloadKey, setReloadKey] = useState(0);

  const [replyingId, setReplyingId] = useState<string | null>(null);
  const [replyDraft, setReplyDraft] = useState("");
  const [savingId, setSavingId] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    async function fetchReviews() {
      try {
        const res = await adminListReviews({
          scope,
          unreplied: unrepliedOnly,
          includeHidden,
          limit: 50,
        });
        if (!active) return;
        setReviews(res.items);
        setTotal(res.total);
        setError(null);
      } catch (err) {
        if (!active) return;
        setError(
          err instanceof Error
            ? err.message
            : "No se pudieron cargar las reseñas.",
        );
      } finally {
        if (active) setLoading(false);
      }
    }
    void fetchReviews();
    return () => {
      active = false;
    };
  }, [scope, unrepliedOnly, includeHidden, reloadKey]);

  async function handleSaveReply(reviewId: string) {
    setSavingId(reviewId);
    setError(null);
    try {
      const updated = await adminReplyToReview(reviewId, replyDraft);
      setReviews((prev) =>
        prev.map((item) => (item.id === reviewId ? { ...item, ...updated } : item)),
      );
      setReplyingId(null);
      setReplyDraft("");
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "No se pudo guardar la respuesta.",
      );
    } finally {
      setSavingId(null);
    }
  }

  async function handleToggleVisibility(review: Review) {
    setSavingId(review.id);
    setError(null);
    try {
      const updated = await adminUpdateReviewVisibility(
        review.id,
        !review.is_hidden,
      );
      if (!includeHidden && updated.is_hidden) {
        setReviews((prev) => prev.filter((item) => item.id !== review.id));
        setTotal((prev) => Math.max(0, prev - 1));
      } else {
        setReviews((prev) =>
          prev.map((item) =>
            item.id === review.id ? { ...item, ...updated } : item,
          ),
        );
      }
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : "No se pudo actualizar la visibilidad.",
      );
    } finally {
      setSavingId(null);
    }
  }

  return (
    <section className="mt-6 space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          {(
            [
              { value: "all", label: "Todas" },
              { value: "store", label: "Tienda" },
              { value: "product", label: "Productos" },
            ] as const
          ).map((opt) => (
            <button
              key={opt.value}
              type="button"
              onClick={() => {
                setLoading(true);
                setScope(opt.value);
              }}
              className={`rounded-full border px-3.5 py-1.5 text-xs font-semibold ${
                scope === opt.value
                  ? "border-primary bg-primary text-primary-foreground"
                  : "border-border bg-surface text-foreground hover:bg-subtle"
              }`}
            >
              {opt.label}
            </button>
          ))}

          <label className="ml-2 inline-flex items-center gap-1.5 text-xs text-muted">
            <input
              type="checkbox"
              checked={unrepliedOnly}
              onChange={(e) => {
                setLoading(true);
                setUnrepliedOnly(e.target.checked);
              }}
              className="rounded border-border"
            />
            Sin responder
          </label>

          <label className="ml-2 inline-flex items-center gap-1.5 text-xs text-muted">
            <input
              type="checkbox"
              checked={includeHidden}
              onChange={(e) => {
                setLoading(true);
                setIncludeHidden(e.target.checked);
              }}
              className="rounded border-border"
            />
            Incluir ocultas
          </label>
        </div>

        <div className="flex items-center gap-3">
          <span className="text-xs text-muted">
            {total} {total === 1 ? "reseña" : "reseñas"}
          </span>
          <button
            type="button"
            onClick={() => {
              setLoading(true);
              setReloadKey((k) => k + 1);
            }}
            className="rounded-md border border-border bg-surface px-3 py-1.5 text-xs font-medium hover:bg-subtle"
          >
            Actualizar
          </button>
        </div>
      </div>

      {error && (
        <div
          role="alert"
          className="rounded-md border border-red-300 bg-red-50 px-3 py-2 text-xs text-red-800"
        >
          {error}
        </div>
      )}

      {loading ? (
        <p className="py-10 text-center text-sm text-muted">
          Cargando reseñas...
        </p>
      ) : reviews.length === 0 ? (
        <div className="rounded-theme border border-border bg-surface p-10 text-center text-sm text-muted">
          No hay reseñas con los filtros seleccionados.
        </div>
      ) : (
        <div className="space-y-4">
          {reviews.map((review) => {
            const isEditingReply = replyingId === review.id;
            return (
              <article
                key={review.id}
                className={`rounded-theme border bg-surface p-5 ${
                  review.is_hidden
                    ? "border-red-200 opacity-75"
                    : "border-border"
                }`}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2.5">
                    <StarRatingDisplay rating={review.rating} size="sm" />
                    <strong className="text-sm text-foreground">
                      {review.author_display_name}
                    </strong>
                    {review.order_number && (
                      <span className="rounded-full border border-border bg-background px-2.5 py-0.5 text-[11px] font-medium text-muted">
                        {review.order_number}
                      </span>
                    )}
                    <span className="rounded-full bg-subtle px-2.5 py-0.5 text-[11px] font-semibold text-foreground">
                      {review.product_id
                        ? `Producto: ${review.product_name || "Catálogo"}`
                        : "Tienda"}
                    </span>
                    {review.is_hidden && (
                      <span className="rounded-full bg-red-100 px-2.5 py-0.5 text-[11px] font-semibold text-red-800">
                        Oculta
                      </span>
                    )}
                  </div>
                  <span className="text-xs text-muted">
                    {new Date(review.created_at).toLocaleString("es-AR")}
                  </span>
                </div>

                {review.comment ? (
                  <p className="mt-3 text-sm leading-relaxed text-foreground">
                    “{review.comment}”
                  </p>
                ) : (
                  <p className="mt-3 text-xs italic text-muted">
                    Sin comentario de texto (solo estrellas).
                  </p>
                )}

                {review.store_reply && !isEditingReply && (
                  <div className="mt-3 rounded-md border-l-2 border-primary/50 bg-subtle/60 px-3 py-2 text-xs text-muted">
                    <p className="font-semibold text-foreground">
                      Tu respuesta pública:
                    </p>
                    <p className="mt-0.5">{review.store_reply}</p>
                  </div>
                )}

                {isEditingReply ? (
                  <div className="mt-4 space-y-2">
                    <textarea
                      rows={3}
                      maxLength={1000}
                      placeholder="Escribí una respuesta amable y pública..."
                      value={replyDraft}
                      onChange={(e) => setReplyDraft(e.target.value)}
                      className="w-full rounded-md border border-border bg-background px-3 py-2 text-xs text-foreground focus:border-primary focus:outline-none"
                    />
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        disabled={savingId === review.id}
                        onClick={() => void handleSaveReply(review.id)}
                        className="rounded-md bg-primary px-3.5 py-1.5 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
                      >
                        {savingId === review.id
                          ? "Guardando..."
                          : "Guardar respuesta"}
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setReplyingId(null);
                          setReplyDraft("");
                        }}
                        className="rounded-md border border-border px-3 py-1.5 text-xs text-muted hover:bg-subtle"
                      >
                        Cancelar
                      </button>
                    </div>
                  </div>
                ) : (
                  <div className="mt-4 flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      onClick={() => {
                        setReplyingId(review.id);
                        setReplyDraft(review.store_reply ?? "");
                      }}
                      className="rounded-md border border-border bg-background px-3 py-1.5 text-xs font-semibold text-foreground hover:bg-subtle"
                    >
                      {review.store_reply
                        ? "Editar respuesta"
                        : "Responder públicamente"}
                    </button>

                    {userRole === "admin" && (
                      <button
                        type="button"
                        disabled={savingId === review.id}
                        onClick={() => void handleToggleVisibility(review)}
                        className="rounded-md border border-border px-3 py-1.5 text-xs text-muted hover:bg-subtle hover:text-foreground disabled:opacity-50"
                      >
                        {review.is_hidden ? "Volver a mostrar" : "Ocultar"}
                      </button>
                    )}
                  </div>
                )}
              </article>
            );
          })}
        </div>
      )}
    </section>
  );
}


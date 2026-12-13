"use client";

import Image from "next/image";
import { useCallback, useEffect, useRef, useState, type TouchEvent } from "react";
import { resolveAssetUrl } from "@/services/api";
import type { ProductImage } from "@/types/store";

interface ImageLightboxDialogProps {
  open: boolean;
  images: ProductImage[];
  activeIndex: number;
  productName: string;
  onChangeIndex: (index: number) => void;
  onClose: () => void;
}

const SWIPE_THRESHOLD_PX = 44;

export function ImageLightboxDialog({
  open,
  images,
  activeIndex,
  productName,
  onChangeIndex,
  onClose,
}: ImageLightboxDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const touchStartRef = useRef<{ x: number; y: number } | null>(null);
  const [failedIds, setFailedIds] = useState<Record<string, boolean>>({});

  const total = images.length;
  const safeIndex = total > 0 ? Math.min(Math.max(activeIndex, 0), total - 1) : 0;
  const activeImage = images[safeIndex] ?? null;

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    if (open && total > 0 && !dialog.open) {
      dialog.showModal();
    } else if ((!open || total === 0) && dialog.open) {
      dialog.close();
    }
  }, [open, total]);

  const goPrev = useCallback(() => {
    if (total <= 1) return;
    onChangeIndex((safeIndex - 1 + total) % total);
  }, [total, safeIndex, onChangeIndex]);

  const goNext = useCallback(() => {
    if (total <= 1) return;
    onChangeIndex((safeIndex + 1) % total);
  }, [total, safeIndex, onChangeIndex]);

  useEffect(() => {
    if (!open || total <= 1) return;

    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === "ArrowLeft") {
        e.preventDefault();
        goPrev();
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        goNext();
      }
    }

    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [open, total, goPrev, goNext]);

  function handleTouchStart(e: TouchEvent<HTMLDivElement>) {
    if (e.touches.length !== 1) {
      touchStartRef.current = null;
      return;
    }
    const touch = e.touches[0];
    touchStartRef.current = { x: touch.clientX, y: touch.clientY };
  }

  function handleTouchEnd(e: TouchEvent<HTMLDivElement>) {
    const start = touchStartRef.current;
    touchStartRef.current = null;
    if (!start || e.changedTouches.length !== 1) return;

    const touch = e.changedTouches[0];
    const deltaX = touch.clientX - start.x;
    const deltaY = touch.clientY - start.y;

    if (
      total > 1 &&
      Math.abs(deltaX) > SWIPE_THRESHOLD_PX &&
      Math.abs(deltaX) > Math.abs(deltaY) * 1.2
    ) {
      if (deltaX < 0) {
        goNext();
      } else {
        goPrev();
      }
    }
  }

  if (!activeImage) {
    return (
      <dialog
        ref={dialogRef}
        onClose={onClose}
        className="hidden"
        aria-hidden="true"
      />
    );
  }

  const activeFailed = Boolean(failedIds[activeImage.id]);

  return (
    <dialog
      ref={dialogRef}
      onClose={onClose}
      aria-label={`Galería de ${productName}`}
      className="m-0 h-dvh max-h-none w-screen max-w-none overscroll-contain border-0 bg-black/95 p-0 text-white backdrop:bg-black/90"
    >
      <div className="flex h-full w-full flex-col">
        {/* Top bar */}
        <header className="flex shrink-0 items-center justify-between gap-3 border-b border-white/10 bg-black/60 px-4 py-3 backdrop-blur-xs sm:px-6">
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold text-white sm:text-base">
              {productName}
            </p>
            {total > 1 && (
              <p className="text-xs text-white/70">
                Imagen {safeIndex + 1} de {total}
              </p>
            )}
          </div>

          <button
            type="button"
            onClick={onClose}
            aria-label="Cerrar vista de imagen"
            className="inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center gap-1.5 rounded-full border border-white/20 bg-white/10 px-3.5 text-sm font-medium text-white transition-colors hover:bg-white/20 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
          >
            <svg
              aria-hidden="true"
              viewBox="0 0 24 24"
              className="h-5 w-5"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M18 6 6 18" />
              <path d="m6 6 12 12" />
            </svg>
            <span className="hidden sm:inline">Cerrar</span>
          </button>
        </header>

        {/* Main stage */}
        <div
          onClick={(e) => {
            if (e.target === e.currentTarget) {
              onClose();
            }
          }}
          onTouchStart={handleTouchStart}
          onTouchEnd={handleTouchEnd}
          className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden p-3 sm:p-6"
        >
          {total > 1 && (
            <button
              type="button"
              onClick={goPrev}
              aria-label="Imagen anterior"
              className="absolute left-2 z-10 inline-flex h-11 w-11 items-center justify-center rounded-full border border-white/20 bg-black/55 text-white backdrop-blur-xs transition-colors hover:bg-black/80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white sm:left-5 sm:h-12 sm:w-12"
            >
              <svg
                aria-hidden="true"
                viewBox="0 0 24 24"
                className="h-6 w-6"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="m15 18-6-6 6-6" />
              </svg>
            </button>
          )}

          {!activeFailed ? (
            <div className="relative flex h-full w-full items-center justify-center">
              <Image
                key={activeImage.id}
                src={resolveAssetUrl(activeImage.url)}
                alt={activeImage.alt_text || productName}
                fill
                unoptimized
                priority
                onError={() =>
                  setFailedIds((prev) => ({ ...prev, [activeImage.id]: true }))
                }
                className="select-none object-contain"
                sizes="100vw"
              />
            </div>
          ) : (
            <div className="flex flex-col items-center gap-2 rounded-xl border border-white/15 bg-white/5 px-6 py-8 text-center text-sm text-white/75">
              <span>No pudimos cargar esta imagen.</span>
            </div>
          )}

          {total > 1 && (
            <button
              type="button"
              onClick={goNext}
              aria-label="Imagen siguiente"
              className="absolute right-2 z-10 inline-flex h-11 w-11 items-center justify-center rounded-full border border-white/20 bg-black/55 text-white backdrop-blur-xs transition-colors hover:bg-black/80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white sm:right-5 sm:h-12 sm:w-12"
            >
              <svg
                aria-hidden="true"
                viewBox="0 0 24 24"
                className="h-6 w-6"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="m9 18 6-6-6-6" />
              </svg>
            </button>
          )}
        </div>

        {/* Thumbnails strip */}
        {total > 1 && (
          <footer className="shrink-0 border-t border-white/10 bg-black/70 px-3 py-3 backdrop-blur-xs sm:px-6">
            <div
              className="mx-auto flex max-w-3xl items-center justify-start gap-2 overflow-x-auto pb-1 sm:justify-center"
              role="tablist"
              aria-label="Miniaturas del producto"
            >
              {images.map((img, idx) => {
                const isSelected = idx === safeIndex;
                return (
                  <button
                    key={img.id}
                    type="button"
                    role="tab"
                    aria-selected={isSelected}
                    aria-label={`Ver imagen ${idx + 1} de ${total}`}
                    onClick={() => onChangeIndex(idx)}
                    className={`relative h-14 w-14 shrink-0 overflow-hidden rounded-lg border-2 transition-all sm:h-16 sm:w-16 ${
                      isSelected
                        ? "border-white opacity-100 ring-2 ring-white/40"
                        : "border-white/20 opacity-60 hover:opacity-90"
                    }`}
                  >
                    <Image
                      src={resolveAssetUrl(img.url)}
                      alt={img.alt_text || `${productName} ${idx + 1}`}
                      fill
                      unoptimized
                      className="object-cover"
                      sizes="64px"
                    />
                  </button>
                );
              })}
            </div>
          </footer>
        )}
      </div>
    </dialog>
  );
}

"use client";

import Image from "next/image";
import { useEffect, useRef, useState, type ChangeEvent } from "react";

interface CapturedPhoto {
  id: string;
  file: File;
  previewUrl: string;
}

interface CameraCaptureDialogProps {
  title: string;
  saving?: boolean;
  onConfirm: (files: File[]) => void | Promise<void>;
  onClose: () => void;
}

function createPhotoId(): string {
  return `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

export function CameraCaptureDialog({
  title,
  saving = false,
  onConfirm,
  onClose,
}: CameraCaptureDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const nativeInputRef = useRef<HTMLInputElement>(null);

  const [facingMode, setFacingMode] = useState<"environment" | "user">(
    "environment",
  );
  const [cameraSupported] = useState<boolean>(
    () =>
      typeof navigator !== "undefined" &&
      Boolean(navigator.mediaDevices?.getUserMedia),
  );
  const [cameraReady, setCameraReady] = useState(false);
  const [cameraError, setCameraError] = useState("");
  const [pendingPhoto, setPendingPhoto] = useState<CapturedPhoto | null>(null);
  const [queuedPhotos, setQueuedPhotos] = useState<CapturedPhoto[]>([]);

  const previewUrlsRef = useRef<string[]>([]);

  function stopStream() {
    if (streamRef.current) {
      for (const track of streamRef.current.getTracks()) {
        track.stop();
      }
      streamRef.current = null;
    }
    if (videoRef.current) {
      videoRef.current.srcObject = null;
    }
  }

  function revokeAllPreviews() {
    for (const url of previewUrlsRef.current) {
      URL.revokeObjectURL(url);
    }
    previewUrlsRef.current = [];
  }

  useEffect(() => {
    const dialog = dialogRef.current;
    if (dialog && !dialog.open) {
      dialog.showModal();
    }
    return () => {
      stopStream();
      revokeAllPreviews();
    };
  }, []);

  useEffect(() => {
    if (!cameraSupported || pendingPhoto) {
      stopStream();
      return;
    }

    let cancelled = false;

    async function startCamera() {
      try {
        const stream = await navigator.mediaDevices.getUserMedia({
          video: {
            facingMode: { ideal: facingMode },
            width: { ideal: 1920 },
            height: { ideal: 1440 },
          },
          audio: false,
        });

        if (cancelled) {
          for (const track of stream.getTracks()) {
            track.stop();
          }
          return;
        }

        streamRef.current = stream;
        if (videoRef.current) {
          videoRef.current.srcObject = stream;
          await videoRef.current.play().catch(() => {
            // Autoplay can resolve later once metadata loads.
          });
        }
        setCameraError("");
        setCameraReady(true);
      } catch {
        if (cancelled) return;
        setCameraReady(false);
        setCameraError(
          "No pudimos abrir la cámara en vivo. Podés usar la cámara nativa del dispositivo.",
        );
      }
    }

    void startCamera();

    return () => {
      cancelled = true;
      stopStream();
    };
  }, [cameraSupported, facingMode, pendingPhoto]);

  function handleClose() {
    if (saving) return;
    stopStream();
    onClose();
  }

  async function handleCaptureFromVideo() {
    const video = videoRef.current;
    if (!video || video.videoWidth === 0 || video.videoHeight === 0) return;

    const canvas = document.createElement("canvas");
    canvas.width = video.videoWidth;
    canvas.height = video.videoHeight;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    ctx.drawImage(video, 0, 0, canvas.width, canvas.height);

    const blob = await new Promise<Blob | null>((resolve) =>
      canvas.toBlob(resolve, "image/jpeg", 0.9),
    );
    if (!blob) return;

    const file = new File([blob], `camera-${Date.now()}.jpg`, {
      type: "image/jpeg",
    });
    const previewUrl = URL.createObjectURL(file);
    previewUrlsRef.current.push(previewUrl);

    setCameraReady(false);
    setPendingPhoto({
      id: createPhotoId(),
      file,
      previewUrl,
    });
  }

  function handleNativeCameraChange(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0] ?? null;
    e.target.value = "";
    if (!file) return;

    const previewUrl = URL.createObjectURL(file);
    previewUrlsRef.current.push(previewUrl);

    setCameraReady(false);
    setPendingPhoto({
      id: createPhotoId(),
      file,
      previewUrl,
    });
  }

  function handleDiscardPending() {
    if (!pendingPhoto) return;
    URL.revokeObjectURL(pendingPhoto.previewUrl);
    previewUrlsRef.current = previewUrlsRef.current.filter(
      (url) => url !== pendingPhoto.previewUrl,
    );
    setPendingPhoto(null);
  }

  function handleAppendMore() {
    if (!pendingPhoto) return;
    setQueuedPhotos((prev) => [...prev, pendingPhoto]);
    setPendingPhoto(null);

    if (!cameraSupported || cameraError) {
      window.setTimeout(() => {
        nativeInputRef.current?.click();
      }, 60);
    }
  }

  function handleRemoveQueued(photoId: string) {
    setQueuedPhotos((prev) => {
      const target = prev.find((p) => p.id === photoId);
      if (target) {
        URL.revokeObjectURL(target.previewUrl);
        previewUrlsRef.current = previewUrlsRef.current.filter(
          (url) => url !== target.previewUrl,
        );
      }
      return prev.filter((p) => p.id !== photoId);
    });
  }

  async function handleSaveAll() {
    const allPhotos = pendingPhoto
      ? [...queuedPhotos, pendingPhoto]
      : queuedPhotos;
    if (allPhotos.length === 0 || saving) return;

    stopStream();
    await onConfirm(allPhotos.map((p) => p.file));
  }

  const totalPendingCount = queuedPhotos.length + (pendingPhoto ? 1 : 0);

  return (
    <dialog
      ref={dialogRef}
      onClose={handleClose}
      aria-label={title}
      className="m-0 h-dvh max-h-none w-screen max-w-none overscroll-contain border-0 bg-black p-0 text-white backdrop:bg-black/90"
    >
      <div className="flex h-full w-full flex-col">
        {/* Hidden native camera fallback input */}
        <input
          ref={nativeInputRef}
          type="file"
          accept="image/jpeg,image/png,image/webp"
          capture="environment"
          onChange={handleNativeCameraChange}
          className="sr-only"
        />

        {/* Top bar */}
        <header className="flex shrink-0 items-center justify-between gap-3 border-b border-white/10 bg-black/75 px-4 py-3 backdrop-blur-xs sm:px-6">
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold text-white sm:text-base">
              {title}
            </p>
            <p className="text-xs text-white/70">
              {pendingPhoto
                ? "Revisá la foto antes de guardar o anexar otra"
                : queuedPhotos.length > 0
                  ? `${queuedPhotos.length} ${queuedPhotos.length === 1 ? "foto anexada" : "fotos anexadas"}`
                  : "Enfocá el producto y sacá la foto"}
            </p>
          </div>

          <button
            type="button"
            disabled={saving}
            onClick={handleClose}
            aria-label="Cerrar cámara"
            className="inline-flex min-h-10 min-w-10 shrink-0 items-center justify-center rounded-full border border-white/20 bg-white/10 px-3 text-xs font-medium text-white transition-colors hover:bg-white/20 disabled:opacity-50"
          >
            Cancelar
          </button>
        </header>

        {/* Main viewport */}
        <div className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden bg-black p-3 sm:p-6">
          {pendingPhoto ? (
            <div className="relative h-full w-full">
              <Image
                src={pendingPhoto.previewUrl}
                alt="Vista previa de foto capturada"
                fill
                unoptimized
                className="object-contain"
                sizes="100vw"
              />
            </div>
          ) : cameraSupported && !cameraError ? (
            <>
              <video
                ref={videoRef}
                autoPlay
                playsInline
                muted
                className="h-full w-full rounded-xl object-contain"
              />
              {!cameraReady && (
                <div className="absolute inset-0 flex items-center justify-center bg-black/70 text-sm text-white/80">
                  Iniciando cámara...
                </div>
              )}
            </>
          ) : (
            <div className="mx-auto flex max-w-sm flex-col items-center gap-4 rounded-2xl border border-white/15 bg-white/5 p-6 text-center">
              <p className="text-sm text-white/85">
                {cameraError ||
                  "Usá la cámara del dispositivo para capturar las fotos del producto."}
              </p>
              <button
                type="button"
                onClick={() => nativeInputRef.current?.click()}
                className="min-h-11 rounded-theme bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground hover:bg-primary-hover"
              >
                Abrir cámara del dispositivo
              </button>
            </div>
          )}
        </div>

        {/* Queued photos strip */}
        {queuedPhotos.length > 0 && (
          <div className="shrink-0 border-t border-white/10 bg-black/80 px-4 py-2.5">
            <div className="mx-auto flex max-w-2xl items-center gap-2 overflow-x-auto">
              {queuedPhotos.map((photo, idx) => (
                <div
                  key={photo.id}
                  className="relative h-14 w-14 shrink-0 overflow-hidden rounded-lg border border-white/25"
                >
                  <Image
                    src={photo.previewUrl}
                    alt={`Foto anexada ${idx + 1}`}
                    fill
                    unoptimized
                    className="object-cover"
                    sizes="56px"
                  />
                  <button
                    type="button"
                    disabled={saving}
                    onClick={() => handleRemoveQueued(photo.id)}
                    aria-label={`Quitar foto anexada ${idx + 1}`}
                    className="absolute top-0.5 right-0.5 flex h-5 w-5 items-center justify-center rounded-full bg-black/75 text-xs font-bold text-white hover:bg-red-600"
                  >
                    ×
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* Controls footer */}
        <footer className="shrink-0 border-t border-white/10 bg-black/90 px-4 py-4 sm:px-6">
          {pendingPhoto ? (
            <div className="mx-auto flex max-w-xl flex-col gap-2.5 sm:flex-row sm:justify-center">
              <button
                type="button"
                disabled={saving}
                onClick={handleDiscardPending}
                className="min-h-11 flex-1 rounded-theme border border-red-400/50 bg-red-500/15 px-4 py-2.5 text-sm font-semibold text-red-200 transition-colors hover:bg-red-500/25 disabled:opacity-50"
              >
                Descartar
              </button>
              <button
                type="button"
                disabled={saving}
                onClick={handleAppendMore}
                className="min-h-11 flex-1 rounded-theme border border-white/25 bg-white/10 px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-white/20 disabled:opacity-50"
              >
                Anexar más fotos
              </button>
              <button
                type="button"
                disabled={saving}
                onClick={() => void handleSaveAll()}
                className="min-h-11 flex-1 rounded-theme bg-primary px-4 py-2.5 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary-hover disabled:opacity-50"
              >
                {saving
                  ? "Guardando..."
                  : `Guardar${totalPendingCount > 1 ? ` (${totalPendingCount})` : ""}`}
              </button>
            </div>
          ) : (
            <div className="mx-auto flex max-w-xl items-center justify-between gap-3">
              <button
                type="button"
                onClick={() => nativeInputRef.current?.click()}
                className="min-h-10 rounded-theme border border-white/20 bg-white/10 px-3 py-2 text-xs font-medium text-white hover:bg-white/20"
              >
                Cámara nativa
              </button>

              {cameraSupported && !cameraError && (
                <button
                  type="button"
                  disabled={!cameraReady}
                  onClick={() => void handleCaptureFromVideo()}
                  aria-label="Sacar foto"
                  className="flex h-16 w-16 shrink-0 items-center justify-center rounded-full border-4 border-white bg-white/20 transition-transform active:scale-95 disabled:opacity-40"
                >
                  <span className="h-12 w-12 rounded-full bg-white" />
                </button>
              )}

              <div className="flex items-center gap-2">
                {cameraSupported && !cameraError && (
                  <button
                    type="button"
                    onClick={() => {
                      setCameraReady(false);
                      setFacingMode((prev) =>
                        prev === "environment" ? "user" : "environment",
                      );
                    }}
                    className="min-h-10 rounded-theme border border-white/20 bg-white/10 px-3 py-2 text-xs font-medium text-white hover:bg-white/20"
                  >
                    Girar
                  </button>
                )}

                {queuedPhotos.length > 0 && (
                  <button
                    type="button"
                    disabled={saving}
                    onClick={() => void handleSaveAll()}
                    className="min-h-10 rounded-theme bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
                  >
                    {saving ? "Guardando..." : `Guardar (${queuedPhotos.length})`}
                  </button>
                )}
              </div>
            </div>
          )}
        </footer>
      </div>
    </dialog>
  );
}


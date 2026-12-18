"use client";

import Image from "next/image";
import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type FormEvent,
} from "react";
import {
  ApiError,
  adminAttachProductImages,
  adminCreateCategory,
  adminCreateProduct,
  adminDeleteCategory,
  adminDeleteProduct,
  adminListCategories,
  adminListProducts,
  adminUpdateProduct,
  adminUpdateVariant,
  adminUploadImage,
  resolveAssetUrl,
} from "@/services/api";
import {
  calculateMarkupFromPrice,
  calculatePriceFromMarkup,
  centsToPesosInput,
  computePricingSummary,
  formatMarkupPercent,
  parseMarkupPercent,
  parsePesosToCents,
  type PricingMode,
} from "@/lib/pricing";
import {
  formatPriceCents,
  type Category,
  type Product,
  type ProductVariant,
} from "@/types/store";
import { CameraCaptureDialog } from "./CameraCaptureDialog";

interface StagedPhoto {
  id: string;
  file: File;
  previewUrl: string;
}

type CameraTarget =
  | { mode: "new-product" }
  | { mode: "existing-product"; product: Product };

function createStagedPhoto(file: File): StagedPhoto {
  return {
    id: `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
    file,
    previewUrl: URL.createObjectURL(file),
  };
}

function VariantRow({
  variant,
  onSaved,
}: {
  variant: ProductVariant;
  onSaved: () => Promise<void>;
}) {
  const [pricingMode, setPricingMode] = useState<PricingMode>("direct");
  const [costPesos, setCostPesos] = useState(
    centsToPesosInput(variant.cost_cents),
  );
  const [pricePesos, setPricePesos] = useState(
    centsToPesosInput(variant.price_cents),
  );
  const [listPricePesos, setListPricePesos] = useState(
    centsToPesosInput(variant.list_price_cents),
  );
  const [markupInput, setMarkupInput] = useState(() => {
    const pct = calculateMarkupFromPrice(
      variant.cost_cents,
      variant.price_cents,
    );
    return pct == null ? "" : String(pct);
  });
  const [stock, setStock] = useState(String(variant.stock));
  const [saving, setSaving] = useState(false);

  function handleCostChange(nextCost: string) {
    setCostPesos(nextCost);
    const nextCostCents = parsePesosToCents(nextCost);
    if (pricingMode === "markup") {
      const pct = parseMarkupPercent(markupInput);
      if (nextCostCents != null && pct != null) {
        const computed = calculatePriceFromMarkup(nextCostCents, pct);
        setPricePesos(centsToPesosInput(computed));
      }
    } else {
      const currentPriceCents = parsePesosToCents(pricePesos);
      if (currentPriceCents != null) {
        const pct = calculateMarkupFromPrice(nextCostCents, currentPriceCents);
        setMarkupInput(pct == null ? "" : String(pct));
      }
    }
  }

  function handleMarkupChange(nextMarkup: string) {
    setMarkupInput(nextMarkup);
    const nextCostCents = parsePesosToCents(costPesos);
    const pct = parseMarkupPercent(nextMarkup);
    if (nextCostCents != null && pct != null) {
      const computed = calculatePriceFromMarkup(nextCostCents, pct);
      setPricePesos(centsToPesosInput(computed));
    }
  }

  function handlePriceChange(nextPrice: string) {
    setPricePesos(nextPrice);
    const nextPriceCents = parsePesosToCents(nextPrice);
    const nextCostCents = parsePesosToCents(costPesos);
    if (nextPriceCents != null) {
      const pct = calculateMarkupFromPrice(nextCostCents, nextPriceCents);
      setMarkupInput(pct == null ? "" : String(pct));
    }
  }

  function handleModeChange(nextMode: PricingMode) {
    setPricingMode(nextMode);
    if (nextMode === "markup") {
      const nextCostCents = parsePesosToCents(costPesos);
      const currentPriceCents = parsePesosToCents(pricePesos);
      if (nextCostCents != null && currentPriceCents != null) {
        const pct = calculateMarkupFromPrice(nextCostCents, currentPriceCents);
        if (pct != null) {
          setMarkupInput(String(pct));
        }
      }
    }
  }

  const parsedCostCents = parsePesosToCents(costPesos);
  const parsedPriceCents = parsePesosToCents(pricePesos) ?? 0;
  const parsedListPriceCents = parsePesosToCents(listPricePesos);
  const summary = computePricingSummary(parsedCostCents, parsedPriceCents);

  async function handleSave() {
    setSaving(true);
    try {
      await adminUpdateVariant(variant.id, {
        price_cents: parsedPriceCents,
        list_price_cents: parsedListPriceCents,
        cost_cents: parsedCostCents,
        stock: Math.max(0, Math.round(Number(stock) || 0)),
        is_active: variant.is_active,
      });
      await onSaved();
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="flex flex-col gap-2 rounded-md border border-border bg-background px-3 py-2.5 text-xs">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0 flex-1">
          <span className="font-semibold text-foreground">
            {Object.values(variant.attributes).join(" · ") || variant.sku}
          </span>
          <span className="ml-2 text-muted">({variant.sku})</span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div
            role="group"
            aria-label="Modo de cálculo de precio"
            className="inline-flex rounded border border-border bg-surface p-0.5 text-[11px]"
          >
            <button
              type="button"
              aria-pressed={pricingMode === "markup"}
              onClick={() => handleModeChange("markup")}
              className={`rounded px-2 py-0.5 font-medium transition-colors ${
                pricingMode === "markup"
                  ? "bg-primary text-primary-foreground"
                  : "text-muted hover:text-foreground"
              }`}
            >
              %
            </button>
            <button
              type="button"
              aria-pressed={pricingMode === "direct"}
              onClick={() => handleModeChange("direct")}
              className={`rounded px-2 py-0.5 font-medium transition-colors ${
                pricingMode === "direct"
                  ? "bg-primary text-primary-foreground"
                  : "text-muted hover:text-foreground"
              }`}
            >
              $
            </button>
          </div>

          <label className="flex items-center gap-1 text-muted">
            Costo $
            <input
              type="number"
              inputMode="decimal"
              min="0"
              step="any"
              placeholder="—"
              value={costPesos}
              onChange={(e) => handleCostChange(e.target.value)}
              className="w-24 rounded border border-border bg-surface px-2 py-1.5 text-base tabular-nums text-foreground sm:py-1 sm:text-xs"
            />
          </label>

          {pricingMode === "markup" && (
            <label className="flex items-center gap-1 text-muted">
              %
              <input
                type="number"
                inputMode="decimal"
                step="any"
                placeholder="50"
                value={markupInput}
                onChange={(e) => handleMarkupChange(e.target.value)}
                className="w-20 rounded border border-border bg-surface px-2 py-1.5 text-base tabular-nums text-foreground sm:py-1 sm:text-xs"
              />
            </label>
          )}

          <label className="flex items-center gap-1 text-muted">
            Contado $
            <input
              type="number"
              inputMode="decimal"
              min="0"
              step="any"
              readOnly={pricingMode === "markup" && parsedCostCents != null}
              value={pricePesos}
              onChange={(e) => handlePriceChange(e.target.value)}
              className={`w-24 rounded border border-border px-2 py-1.5 text-base tabular-nums text-foreground sm:py-1 sm:text-xs ${
                pricingMode === "markup" && parsedCostCents != null
                  ? "bg-subtle text-muted"
                  : "bg-surface"
              }`}
            />
          </label>

          <label className="flex items-center gap-1 text-muted">
            Lista $
            <input
              type="number"
              inputMode="decimal"
              min="0"
              step="any"
              placeholder="—"
              value={listPricePesos}
              onChange={(e) => setListPricePesos(e.target.value)}
              className="w-24 rounded border border-border bg-surface px-2 py-1.5 text-base tabular-nums text-foreground sm:py-1 sm:text-xs"
            />
          </label>

          <label className="flex items-center gap-1 text-muted">
            Stock
            <input
              type="number"
              min="0"
              value={stock}
              onChange={(e) => setStock(e.target.value)}
              className="w-16 rounded border border-border bg-surface px-2 py-1.5 text-base tabular-nums text-foreground sm:py-1 sm:text-xs"
            />
          </label>

          <button
            type="button"
            disabled={saving}
            onClick={handleSave}
            className="min-h-8 rounded bg-primary px-3 py-1.5 font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
          >
            {saving ? "..." : "Guardar"}
          </button>
        </div>
      </div>

      {summary.profitCents != null && (
        <div className="flex flex-wrap items-center gap-2 text-[11px] tabular-nums">
          <span
            className={`font-medium ${
              summary.isLoss ? "text-red-700" : "text-emerald-700"
            }`}
          >
            {summary.isLoss ? "Pérdida" : "Ganancia"}:{" "}
            {formatPriceCents(summary.profitCents)} (
            {formatMarkupPercent(summary.markupPercent)})
          </span>
        </div>
      )}
    </div>
  );
}

export function AdminCatalogTab() {
  const [categories, setCategories] = useState<Category[]>([]);
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState("");

  const [newCategoryName, setNewCategoryName] = useState("");
  const [creatingCategory, setCreatingCategory] = useState(false);

  const [name, setName] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [description, setDescription] = useState("");
  const [pricingMode, setPricingMode] = useState<PricingMode>("markup");
  const [costPesos, setCostPesos] = useState("");
  const [markupInput, setMarkupInput] = useState("50");
  const [pricePesos, setPricePesos] = useState("");
  const [listPricePesos, setListPricePesos] = useState("");
  const [stock, setStock] = useState("10");
  const [presentation, setPresentation] = useState("Estándar");
  const [stagedPhotos, setStagedPhotos] = useState<StagedPhoto[]>([]);
  const [creatingProduct, setCreatingProduct] = useState(false);
  const [uploadingProductId, setUploadingProductId] = useState<string | null>(
    null,
  );
  const [cameraTarget, setCameraTarget] = useState<CameraTarget | null>(null);
  const [savingCameraPhotos, setSavingCameraPhotos] = useState(false);
  const stagedPreviewUrlsRef = useRef<string[]>([]);

  useEffect(() => {
    return () => {
      for (const url of stagedPreviewUrlsRef.current) {
        URL.revokeObjectURL(url);
      }
      stagedPreviewUrlsRef.current = [];
    };
  }, []);

  const loadCatalog = useCallback(async () => {
    try {
      const [cats, prods] = await Promise.all([
        adminListCategories(),
        adminListProducts(),
      ]);
      setCategories(cats);
      setProducts(prods);
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError ? err.message : "Error cargando catálogo",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    let active = true;
    async function init() {
      try {
        const [cats, prods] = await Promise.all([
          adminListCategories(),
          adminListProducts(),
        ]);
        if (!active) return;
        setCategories(cats);
        setProducts(prods);
      } catch (err) {
        if (!active) return;
        setErrorMsg(
          err instanceof ApiError ? err.message : "Error cargando catálogo",
        );
      } finally {
        if (active) {
          setLoading(false);
        }
      }
    }
    void init();
    return () => {
      active = false;
    };
  }, []);

  async function handleCreateCategory(e: FormEvent) {
    e.preventDefault();
    if (!newCategoryName.trim()) return;
    setCreatingCategory(true);
    try {
      await adminCreateCategory(newCategoryName.trim(), categories.length + 1);
      setNewCategoryName("");
      await loadCatalog();
    } finally {
      setCreatingCategory(false);
    }
  }

  function appendStagedFiles(files: File[]) {
    if (files.length === 0) return;
    const nextItems = files.map((file) => {
      const staged = createStagedPhoto(file);
      stagedPreviewUrlsRef.current.push(staged.previewUrl);
      return staged;
    });
    setStagedPhotos((prev) => [...prev, ...nextItems]);
  }

  function handleRemoveStagedPhoto(photoId: string) {
    setStagedPhotos((prev) => {
      const target = prev.find((p) => p.id === photoId);
      if (target) {
        URL.revokeObjectURL(target.previewUrl);
        stagedPreviewUrlsRef.current = stagedPreviewUrlsRef.current.filter(
          (url) => url !== target.previewUrl,
        );
      }
      return prev.filter((p) => p.id !== photoId);
    });
  }

  function clearStagedPhotos() {
    for (const photo of stagedPhotos) {
      URL.revokeObjectURL(photo.previewUrl);
    }
    stagedPreviewUrlsRef.current = [];
    setStagedPhotos([]);
  }

  function handleNewCostChange(nextCost: string) {
    setCostPesos(nextCost);
    const nextCostCents = parsePesosToCents(nextCost);
    if (pricingMode === "markup") {
      const pct = parseMarkupPercent(markupInput);
      if (nextCostCents != null && pct != null) {
        setPricePesos(
          centsToPesosInput(calculatePriceFromMarkup(nextCostCents, pct)),
        );
      }
    } else {
      const currentPriceCents = parsePesosToCents(pricePesos);
      if (currentPriceCents != null) {
        const pct = calculateMarkupFromPrice(nextCostCents, currentPriceCents);
        setMarkupInput(pct == null ? "" : String(pct));
      }
    }
  }

  function handleNewMarkupChange(nextMarkup: string) {
    setMarkupInput(nextMarkup);
    const nextCostCents = parsePesosToCents(costPesos);
    const pct = parseMarkupPercent(nextMarkup);
    if (nextCostCents != null && pct != null) {
      setPricePesos(
        centsToPesosInput(calculatePriceFromMarkup(nextCostCents, pct)),
      );
    }
  }

  function handleNewPriceChange(nextPrice: string) {
    setPricePesos(nextPrice);
    const nextPriceCents = parsePesosToCents(nextPrice);
    const nextCostCents = parsePesosToCents(costPesos);
    if (nextPriceCents != null) {
      const pct = calculateMarkupFromPrice(nextCostCents, nextPriceCents);
      setMarkupInput(pct == null ? "" : String(pct));
    }
  }

  function handleNewPricingModeChange(nextMode: PricingMode) {
    setPricingMode(nextMode);
    if (nextMode === "markup") {
      const nextCostCents = parsePesosToCents(costPesos);
      const pct = parseMarkupPercent(markupInput);
      if (nextCostCents != null && pct != null) {
        setPricePesos(
          centsToPesosInput(calculatePriceFromMarkup(nextCostCents, pct)),
        );
      }
    } else {
      const nextCostCents = parsePesosToCents(costPesos);
      const currentPriceCents = parsePesosToCents(pricePesos);
      if (currentPriceCents != null) {
        const pct = calculateMarkupFromPrice(nextCostCents, currentPriceCents);
        setMarkupInput(pct == null ? "" : String(pct));
      }
    }
  }

  const newCostCents = parsePesosToCents(costPesos);
  const newPriceCents = parsePesosToCents(pricePesos);
  const newListPriceCents = parsePesosToCents(listPricePesos);
  const newPricingSummary =
    newPriceCents != null
      ? computePricingSummary(newCostCents, newPriceCents)
      : null;

  async function handleCreateProduct(e: FormEvent) {
    e.preventDefault();
    if (!name.trim() || newPriceCents == null) return;
    setCreatingProduct(true);
    setErrorMsg("");

    try {
      const uploadedUrls: string[] = [];
      for (const photo of stagedPhotos) {
        const uploaded = await adminUploadImage(photo.file);
        uploadedUrls.push(uploaded.url);
      }

      const trimmedName = name.trim();
      const created = await adminCreateProduct({
        category_id: categoryId || null,
        name: trimmedName,
        description: description.trim(),
        sku: "",
        price_cents: newPriceCents,
        list_price_cents: newListPriceCents,
        cost_cents: newCostCents,
        stock: Math.max(0, Math.round(Number(stock) || 0)),
        attributes: { presentacion: presentation.trim() || "Estándar" },
        image_url: uploadedUrls[0] ?? "",
      });

      if (uploadedUrls.length > 1) {
        await adminAttachProductImages(
          created.id,
          uploadedUrls.slice(1).map((url, idx) => ({
            url,
            alt_text: trimmedName,
            sort_order: idx + 1,
          })),
        );
      }

      setName("");
      setDescription("");
      setCostPesos("");
      setMarkupInput("50");
      setPricePesos("");
      setListPricePesos("");
      setStock("10");
      setPresentation("Estándar");
      clearStagedPhotos();
      await loadCatalog();
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError ? err.message : "No se pudo crear el producto",
      );
    } finally {
      setCreatingProduct(false);
    }
  }

  async function handleToggleActive(product: Product) {
    await adminUpdateProduct(product.id, {
      category_id: product.category_id ?? null,
      name: product.name,
      description: product.description,
      is_active: !product.is_active,
    });
    await loadCatalog();
  }

  async function handleAttachPhotos(product: Product, files: File[]) {
    if (files.length === 0) return;
    setUploadingProductId(product.id);
    setErrorMsg("");
    try {
      const uploadedUrls: string[] = [];
      for (const file of files) {
        const uploaded = await adminUploadImage(file);
        uploadedUrls.push(uploaded.url);
      }

      const baseOrder = product.images?.length ?? 0;
      await adminAttachProductImages(
        product.id,
        uploadedUrls.map((url, idx) => ({
          url,
          alt_text: product.name,
          sort_order: baseOrder + idx,
        })),
      );
      await loadCatalog();
    } catch (err) {
      setErrorMsg(
        err instanceof ApiError
          ? err.message
          : "No se pudieron subir las fotos",
      );
    } finally {
      setUploadingProductId(null);
    }
  }

  function handleNewProductGalleryChange(e: ChangeEvent<HTMLInputElement>) {
    const files = Array.from(e.target.files ?? []);
    e.target.value = "";
    appendStagedFiles(files);
  }

  function handleExistingProductGalleryChange(
    product: Product,
    e: ChangeEvent<HTMLInputElement>,
  ) {
    const files = Array.from(e.target.files ?? []);
    e.target.value = "";
    void handleAttachPhotos(product, files);
  }

  async function handleCameraConfirm(files: File[]) {
    if (!cameraTarget || files.length === 0) {
      setCameraTarget(null);
      return;
    }

    if (cameraTarget.mode === "new-product") {
      appendStagedFiles(files);
      setCameraTarget(null);
      return;
    }

    setSavingCameraPhotos(true);
    try {
      await handleAttachPhotos(cameraTarget.product, files);
      setCameraTarget(null);
    } finally {
      setSavingCameraPhotos(false);
    }
  }

  const categoryMap = new Map(categories.map((c) => [c.id, c.name]));

  return (
    <section className="mt-6 space-y-8">
      {errorMsg && (
        <div className="rounded-md border border-red-300 bg-red-50 px-4 py-2.5 text-xs text-red-800">
          {errorMsg}
        </div>
      )}

      {/* Categories */}
      <div className="rounded-theme border border-border bg-surface p-6">
        <h2 className="text-xl font-bold">Categorías</h2>
        <form
          onSubmit={handleCreateCategory}
          className="mt-3 flex flex-wrap gap-2"
        >
          <input
            type="text"
            value={newCategoryName}
            onChange={(e) => setNewCategoryName(e.target.value)}
            placeholder="Ej. Arbolitos de Yeso, Velas..."
            className="flex-1 min-w-52 rounded-md border border-border bg-background px-3 py-2 text-sm"
          />
          <button
            type="submit"
            disabled={creatingCategory}
            className="rounded-theme bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
          >
            Agregar categoría
          </button>
        </form>

        <div className="mt-4 flex flex-wrap gap-2">
          {categories.map((cat) => (
            <span
              key={cat.id}
              className="inline-flex items-center gap-2 rounded-full border border-border bg-background px-3 py-1 text-xs font-medium"
            >
              {cat.name}
              <button
                type="button"
                aria-label={`Eliminar ${cat.name}`}
                onClick={() =>
                  adminDeleteCategory(cat.id).then(() => loadCatalog())
                }
                className="text-muted hover:text-red-700"
              >
                ×
              </button>
            </span>
          ))}
        </div>
      </div>

      {/* Create Product */}
      <form
        onSubmit={handleCreateProduct}
        className="space-y-4 rounded-theme border border-border bg-surface p-6"
      >
        <h2 className="text-xl font-bold">Nuevo producto</h2>
        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label className="block text-xs font-medium text-muted">
              Nombre *
            </label>
            <input
              type="text"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Ej. Arbolito Nórdico de Yeso 18cm"
              className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-muted">
              Categoría
            </label>
            <select
              value={categoryId}
              onChange={(e) => setCategoryId(e.target.value)}
              className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
            >
              <option value="">Sin categoría</option>
              {categories.map((cat) => (
                <option key={cat.id} value={cat.id}>
                  {cat.name}
                </option>
              ))}
            </select>
          </div>
        </div>

        {/* Pricing calculator */}
        <div className="space-y-3 rounded-md border border-border bg-background p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs font-semibold text-foreground">
              Calculadora de precio de venta
            </span>
            <div
              role="group"
              aria-label="Modo de cálculo de ganancia"
              className="inline-flex rounded-md border border-border bg-surface p-0.5 text-xs"
            >
              <button
                type="button"
                aria-pressed={pricingMode === "markup"}
                onClick={() => handleNewPricingModeChange("markup")}
                className={`rounded px-2.5 py-1 font-medium transition-colors ${
                  pricingMode === "markup"
                    ? "bg-primary text-primary-foreground"
                    : "text-muted hover:text-foreground"
                }`}
              >
                Porcentaje (%)
              </button>
              <button
                type="button"
                aria-pressed={pricingMode === "direct"}
                onClick={() => handleNewPricingModeChange("direct")}
                className={`rounded px-2.5 py-1 font-medium transition-colors ${
                  pricingMode === "direct"
                    ? "bg-primary text-primary-foreground"
                    : "text-muted hover:text-foreground"
                }`}
              >
                Directo ($)
              </button>
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <label className="block text-xs font-medium text-muted">
                Costo (en pesos, opcional)
              </label>
              <input
                type="number"
                inputMode="decimal"
                min="0"
                step="any"
                value={costPesos}
                onChange={(e) => handleNewCostChange(e.target.value)}
                placeholder="Ej. 5000"
                className="mt-1 w-full rounded-md border border-border bg-surface px-3 py-2 text-sm tabular-nums"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-muted">
                {pricingMode === "markup"
                  ? "Recargo sobre costo (%)"
                  : "Recargo calculado (%)"}
              </label>
              <input
                type="number"
                inputMode="decimal"
                step="any"
                readOnly={pricingMode === "direct"}
                value={markupInput}
                onChange={(e) => handleNewMarkupChange(e.target.value)}
                placeholder={pricingMode === "markup" ? "Ej. 50" : "—"}
                className={`mt-1 w-full rounded-md border border-border px-3 py-2 text-sm tabular-nums ${
                  pricingMode === "direct"
                    ? "bg-subtle text-muted"
                    : "bg-surface"
                }`}
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-muted">
                Precio contado (pesos) *
              </label>
              <input
                type="number"
                inputMode="decimal"
                required
                min="0"
                step="any"
                readOnly={pricingMode === "markup" && newCostCents != null}
                value={pricePesos}
                onChange={(e) => handleNewPriceChange(e.target.value)}
                placeholder="Ej. 8500"
                className={`mt-1 w-full rounded-md border border-border px-3 py-2 text-sm tabular-nums ${
                  pricingMode === "markup" && newCostCents != null
                    ? "bg-subtle text-muted"
                    : "bg-surface"
                }`}
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-muted">
                Precio lista / cuotas (opcional)
              </label>
              <input
                type="number"
                inputMode="decimal"
                min="0"
                step="any"
                value={listPricePesos}
                onChange={(e) => setListPricePesos(e.target.value)}
                placeholder="Ej. 10000"
                className="mt-1 w-full rounded-md border border-border bg-surface px-3 py-2 text-sm tabular-nums"
              />
            </div>
          </div>

          {newPricingSummary && newPricingSummary.profitCents != null && (
            <p
              className={`text-xs font-medium tabular-nums ${
                newPricingSummary.isLoss ? "text-red-700" : "text-emerald-700"
              }`}
            >
              {newPricingSummary.isLoss
                ? "Atención — vendiendo por debajo del costo:"
                : "Ganancia estimada por unidad:"}{" "}
              {formatPriceCents(newPricingSummary.profitCents)} (
              {formatMarkupPercent(newPricingSummary.markupPercent)})
            </p>
          )}
        </div>

        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label className="block text-xs font-medium text-muted">
              Stock inicial
            </label>
            <input
              type="number"
              min="0"
              value={stock}
              onChange={(e) => setStock(e.target.value)}
              className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm tabular-nums"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-muted">
              Presentación / Variante
            </label>
            <input
              type="text"
              value={presentation}
              onChange={(e) => setPresentation(e.target.value)}
              placeholder="Ej. Blanco Crudo · 18cm"
              className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
            />
          </div>
        </div>

        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label className="block text-xs font-medium text-muted">
              Descripción
            </label>
            <input
              type="text"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Material, medidas, terminación..."
              className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
            />
          </div>
          <div>
            <span className="block text-xs font-medium text-muted">
              Fotos del producto (JPG, PNG, WEBP)
            </span>
            <div className="mt-1 flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() => setCameraTarget({ mode: "new-product" })}
                className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-subtle px-3 py-1.5 text-xs font-medium text-foreground transition-colors hover:bg-background"
              >
                Usar cámara
              </button>
              <label className="inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-md border border-border bg-background px-3 py-1.5 text-xs font-medium text-foreground transition-colors hover:bg-subtle">
                Elegir de galería
                <input
                  type="file"
                  accept="image/jpeg,image/png,image/webp"
                  multiple
                  onChange={handleNewProductGalleryChange}
                  className="sr-only"
                />
              </label>
            </div>

            {stagedPhotos.length > 0 && (
              <div className="mt-2.5 flex flex-wrap gap-2">
                {stagedPhotos.map((photo, idx) => (
                  <div
                    key={photo.id}
                    className="relative h-16 w-16 overflow-hidden rounded-md border border-border bg-subtle"
                  >
                    <Image
                      src={photo.previewUrl}
                      alt={`Foto seleccionada ${idx + 1}`}
                      fill
                      unoptimized
                      className="object-cover"
                      sizes="64px"
                    />
                    {idx === 0 && (
                      <span className="absolute bottom-0 inset-x-0 bg-black/65 py-0.5 text-center text-[9px] font-semibold text-white">
                        Principal
                      </span>
                    )}
                    <button
                      type="button"
                      onClick={() => handleRemoveStagedPhoto(photo.id)}
                      aria-label={`Quitar foto ${idx + 1}`}
                      className="absolute top-0.5 right-0.5 flex h-5 w-5 items-center justify-center rounded-full bg-black/75 text-xs font-bold text-white hover:bg-red-600"
                    >
                      ×
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        <button
          type="submit"
          disabled={creatingProduct}
          className="rounded-theme bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground hover:bg-primary-hover disabled:opacity-50"
        >
          {creatingProduct ? "Guardando..." : "Publicar producto"}
        </button>
      </form>

      {/* Product list */}
      <div className="space-y-4">
        <h2 className="text-xl font-bold">
          Productos publicados ({products.length})
        </h2>

        {loading ? (
          <p className="text-sm text-muted">Cargando productos...</p>
        ) : (
          products.map((product) => {
            const thumb = product.images?.[0];
            const imageCount = product.images?.length ?? 0;
            const isUploadingThis = uploadingProductId === product.id;
            return (
              <article
                key={product.id}
                className="flex flex-col gap-4 rounded-theme border border-border bg-surface p-5 sm:flex-row"
              >
                <div className="relative h-24 w-24 shrink-0 overflow-hidden rounded-md border border-border bg-subtle">
                  {thumb ? (
                    <>
                      <Image
                        src={resolveAssetUrl(thumb.url)}
                        alt={product.name}
                        fill
                        unoptimized
                        className="object-cover"
                      />
                      {imageCount > 1 && (
                        <span className="absolute right-1 bottom-1 rounded bg-black/70 px-1.5 py-0.5 text-[10px] font-semibold text-white">
                          {imageCount} fotos
                        </span>
                      )}
                    </>
                  ) : (
                    <div className="flex h-full items-center justify-center text-[11px] text-muted">
                      Sin foto
                    </div>
                  )}
                </div>

                <div className="min-w-0 flex-1 space-y-2.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <h3 className="text-lg font-bold">{product.name}</h3>
                      <p className="text-xs text-muted">
                        {categoryMap.get(product.category_id ?? "") ??
                          "Sin categoría"}{" "}
                        · {product.is_active ? "Visible" : "Pausado"}
                      </p>
                    </div>

                    <div className="flex flex-wrap items-center gap-2">
                      <button
                        type="button"
                        disabled={isUploadingThis}
                        onClick={() =>
                          setCameraTarget({ mode: "existing-product", product })
                        }
                        className="rounded border border-border px-2.5 py-1 text-xs hover:bg-subtle disabled:opacity-50"
                      >
                        {isUploadingThis ? "Subiendo..." : "Cámara"}
                      </button>
                      <label
                        className={`rounded border border-border px-2.5 py-1 text-xs hover:bg-subtle ${
                          isUploadingThis
                            ? "pointer-events-none opacity-50"
                            : "cursor-pointer"
                        }`}
                      >
                        {isUploadingThis ? "Subiendo..." : "Galería"}
                        <input
                          type="file"
                          accept="image/jpeg,image/png,image/webp"
                          multiple
                          disabled={isUploadingThis}
                          className="sr-only"
                          onChange={(e) =>
                            handleExistingProductGalleryChange(product, e)
                          }
                        />
                      </label>
                      <button
                        type="button"
                        onClick={() => void handleToggleActive(product)}
                        className="rounded border border-border px-2.5 py-1 text-xs hover:bg-subtle"
                      >
                        {product.is_active ? "Pausar" : "Activar"}
                      </button>
                      <button
                        type="button"
                        onClick={() =>
                          void adminDeleteProduct(product.id).then(() =>
                            loadCatalog(),
                          )
                        }
                        className="rounded border border-red-300 px-2.5 py-1 text-xs text-red-700 hover:bg-red-50"
                      >
                        Eliminar
                      </button>
                    </div>
                  </div>

                  <div className="space-y-2">
                    {product.variants?.map((variant) => (
                      <VariantRow
                        key={`${variant.id}-${variant.updated_at}`}
                        variant={variant}
                        onSaved={loadCatalog}
                      />
                    ))}
                  </div>
                </div>
              </article>
            );
          })
        )}
      </div>
      {cameraTarget && (
        <CameraCaptureDialog
          title={
            cameraTarget.mode === "new-product"
              ? "Fotos para nuevo producto"
              : `Fotos para ${cameraTarget.product.name}`
          }
          saving={savingCameraPhotos}
          onConfirm={handleCameraConfirm}
          onClose={() => setCameraTarget(null)}
        />
      )}
    </section>
  );
}


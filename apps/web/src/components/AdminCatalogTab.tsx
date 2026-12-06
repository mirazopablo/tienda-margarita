"use client";

import Image from "next/image";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import {
  ApiError,
  adminAttachProductImage,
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
import type { Category, Product, ProductVariant } from "@/types/store";

function VariantRow({
  variant,
  onSaved,
}: {
  variant: ProductVariant;
  onSaved: () => Promise<void>;
}) {
  const [pricePesos, setPricePesos] = useState(
    String(Math.round(variant.price_cents / 100)),
  );
  const [stock, setStock] = useState(String(variant.stock));
  const [saving, setSaving] = useState(false);

  async function handleSave() {
    setSaving(true);
    try {
      await adminUpdateVariant(variant.id, {
        price_cents: Math.max(0, Math.round(Number(pricePesos) * 100)),
        stock: Math.max(0, Math.round(Number(stock))),
        is_active: variant.is_active,
      });
      await onSaved();
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="flex flex-col gap-2 rounded-md border border-border bg-background px-3 py-2.5 text-xs sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0 flex-1">
        <span className="font-semibold text-foreground">
          {Object.values(variant.attributes).join(" · ") || variant.sku}
        </span>
        <span className="ml-2 text-muted">({variant.sku})</span>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <label className="flex items-center gap-1 text-muted">
          $
          <input
            type="number"
            min="0"
            value={pricePesos}
            onChange={(e) => setPricePesos(e.target.value)}
            className="w-24 rounded border border-border bg-surface px-2 py-1.5 text-base text-foreground sm:py-1 sm:text-xs"
          />
        </label>
        <label className="flex items-center gap-1 text-muted">
          Stock
          <input
            type="number"
            min="0"
            value={stock}
            onChange={(e) => setStock(e.target.value)}
            className="w-16 rounded border border-border bg-surface px-2 py-1.5 text-base text-foreground sm:py-1 sm:text-xs"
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
  const [pricePesos, setPricePesos] = useState("");
  const [stock, setStock] = useState("10");
  const [presentation, setPresentation] = useState("Estándar");
  const [imageFile, setImageFile] = useState<File | null>(null);
  const [creatingProduct, setCreatingProduct] = useState(false);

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

  async function handleCreateProduct(e: FormEvent) {
    e.preventDefault();
    if (!name.trim() || !pricePesos) return;
    setCreatingProduct(true);
    setErrorMsg("");

    try {
      let imageUrl = "";
      if (imageFile) {
        const uploaded = await adminUploadImage(imageFile);
        imageUrl = uploaded.url;
      }

      await adminCreateProduct({
        category_id: categoryId || null,
        name: name.trim(),
        description: description.trim(),
        sku: "",
        price_cents: Math.max(0, Math.round(Number(pricePesos) * 100)),
        stock: Math.max(0, Math.round(Number(stock) || 0)),
        attributes: { presentacion: presentation.trim() || "Estándar" },
        image_url: imageUrl,
      });

      setName("");
      setDescription("");
      setPricePesos("");
      setStock("10");
      setPresentation("Estándar");
      setImageFile(null);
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

  async function handleAttachPhoto(product: Product, file: File | null) {
    if (!file) return;
    const uploaded = await adminUploadImage(file);
    await adminAttachProductImage(product.id, uploaded.url, product.name);
    await loadCatalog();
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

        <div className="grid gap-4 sm:grid-cols-3">
          <div>
            <label className="block text-xs font-medium text-muted">
              Precio (en pesos) *
            </label>
            <input
              type="number"
              required
              min="0"
              value={pricePesos}
              onChange={(e) => setPricePesos(e.target.value)}
              placeholder="Ej. 8500"
              className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
            />
          </div>
          <div>
            <label className="block text-xs font-medium text-muted">
              Stock inicial
            </label>
            <input
              type="number"
              min="0"
              value={stock}
              onChange={(e) => setStock(e.target.value)}
              className="mt-1 w-full rounded-md border border-border bg-background px-3 py-2 text-sm"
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
            <label className="block text-xs font-medium text-muted">
              Foto del producto (JPG, PNG, WEBP)
            </label>
            <input
              type="file"
              accept="image/jpeg,image/png,image/webp"
              onChange={(e) => setImageFile(e.target.files?.[0] ?? null)}
              className="mt-1 block w-full text-xs text-muted file:mr-3 file:rounded-md file:border file:border-border file:bg-subtle file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-foreground"
            />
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
            return (
              <article
                key={product.id}
                className="flex flex-col gap-4 rounded-theme border border-border bg-surface p-5 sm:flex-row"
              >
                <div className="relative h-24 w-24 shrink-0 overflow-hidden rounded-md border border-border bg-subtle">
                  {thumb ? (
                    <Image
                      src={resolveAssetUrl(thumb.url)}
                      alt={product.name}
                      fill
                      unoptimized
                      className="object-cover"
                    />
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
                      <label className="cursor-pointer rounded border border-border px-2.5 py-1 text-xs hover:bg-subtle">
                        Subir foto
                        <input
                          type="file"
                          accept="image/jpeg,image/png,image/webp"
                          className="sr-only"
                          onChange={(e) =>
                            void handleAttachPhoto(
                              product,
                              e.target.files?.[0] ?? null,
                            )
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
                        key={variant.id}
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
    </section>
  );
}


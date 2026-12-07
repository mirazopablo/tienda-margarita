export interface StoreConfig {
  storeName: string;
  tagline: string;
  description: string;
  locale: string;
  currency: string;
  logoPath: string;
  ogImagePath?: string;
  faviconPath?: string;
  useMockCatalog?: boolean;
  whatsappDemoNumber: string;
  bankDemo: {
    bankName: string;
    accountHolder: string;
    alias: string;
    cbu: string;
  };
  hero: {
    eyebrow: string;
    title: string;
    subtitle: string;
    ctaLabel: string;
  };
  searchPlaceholder: string;
  socials: {
    instagramUrl?: string;
    facebookUrl?: string;
  };
}

/**
 * White-label static store configuration.
 * Each fork customizes this file and `src/styles/theme.css` for its client.
 */
export const storeConfig: StoreConfig = {
  storeName: "Margarita",
  tagline: "Deco Hogar · Bazar & Decoración",
  description: "Vida en cada detalle del hogar. Sábanas, almohadones, cortinas y objetos de bazar.",
  locale: "es-AR",
  currency: "ARS",
  logoPath: "/brand/logo.jpg",
  ogImagePath: "/brand/og.jpeg",
  faviconPath: "/brand/favicon.jpeg",
  whatsappDemoNumber: "5491100000000",
  bankDemo: {
    bankName: "Banco Ejemplo",
    accountHolder: "Margarita Deco Hogar",
    alias: "MARGARITA.DECO.HOGAR",
    cbu: "0000000000000000000000",
  },
  hero: {
    eyebrow: "Bazar & Decoración",
    title: "Vida en cada detalle del hogar",
    subtitle:
      "Textiles nobles, cortinas, almohadones y piezas de bazar pensadas para crear espacios cálidos y armoniosos.",
    ctaLabel: "Explorar colección",
  },
  searchPlaceholder: "Buscar sábanas, cortinas...",
  socials: {},
};

import type { Metadata } from "next";
import { Cormorant_Garamond, Plus_Jakarta_Sans } from "next/font/google";
import { storeConfig } from "@/config/store.config";
import "./globals.css";

const headingFont = Cormorant_Garamond({
  variable: "--font-heading",
  subsets: ["latin"],
  weight: ["500", "600", "700"],
});

const bodyFont = Plus_Jakarta_Sans({
  variable: "--font-body",
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
});

export const metadata: Metadata = {
  title: `${storeConfig.storeName} — ${storeConfig.tagline}`,
  description: storeConfig.description,
  icons: storeConfig.faviconPath
    ? { icon: storeConfig.faviconPath }
    : undefined,
  openGraph: {
    title: `${storeConfig.storeName} — ${storeConfig.tagline}`,
    description: storeConfig.description,
    images: storeConfig.ogImagePath ? [storeConfig.ogImagePath] : undefined,
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="es"
      className={`${headingFont.variable} ${bodyFont.variable} h-full antialiased scroll-smooth`}
    >
      <body className="min-h-full flex flex-col">{children}</body>
    </html>
  );
}

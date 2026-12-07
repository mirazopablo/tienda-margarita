package handler

import (
	"testing"

	"tiendas-multiples/api/internal/domain"
)

func TestBrandingValidation(t *testing.T) {
	if !IsValidHexColor("#1E293B") || !IsValidHexColor("#ffffff") {
		t.Fatal("expected valid hex colors to pass")
	}
	if IsValidHexColor("#FFF") || IsValidHexColor("1E293B") || IsValidHexColor("#GGGGGG") {
		t.Fatal("expected invalid hex colors to fail")
	}

	if !HasLightBackgroundContrast("#FFFFFF") || !HasLightBackgroundContrast("#F8F9FA") {
		t.Fatal("expected light backgrounds to pass WCAG contrast against #333333")
	}
	if HasLightBackgroundContrast("#111827") || HasLightBackgroundContrast("#333333") {
		t.Fatal("expected dark backgrounds to fail contrast check against #333333")
	}

	if !IsValidLogoURL("") || !IsValidLogoURL("/uploads/logo.png") || !IsValidLogoURL("https://cdn.example.com/logo.png") {
		t.Fatal("expected valid logo URLs to pass")
	}
	if IsValidLogoURL("/uploads/../secret.png") || IsValidLogoURL("javascript:alert(1)") {
		t.Fatal("expected unsafe logo URLs to fail")
	}
}

func TestApplyBrandingDefaults(t *testing.T) {
	defaults := BrandingDefaults{
		StorefrontURL: "https://tienda.example.com",
		LogoURL:       "/uploads/default.png",
		Primary:       "#4A5536",
		Secondary:     "#8C946E",
		Accent:        "#C99E48",
		Background:    "#F7F2EA",
	}

	// Empty DB fields inherit env defaults
	resolved := applyBrandingDefaults(domain.StoreBranding{StoreName: "Mi Tienda"}, defaults)
	if resolved.LogoURL != defaults.LogoURL || resolved.StorefrontURL != defaults.StorefrontURL || resolved.Primary != defaults.Primary {
		t.Fatalf("expected defaults to apply, got %+v", resolved)
	}

	// Explicit DB values win over env defaults
	explicit := domain.StoreBranding{
		StoreName:     "Mi Tienda",
		LogoURL:       "/uploads/custom.png",
		StorefrontURL: "https://custom.example.com",
		Primary:       "#111111",
	}
	resolved = applyBrandingDefaults(explicit, defaults)
	if resolved.LogoURL != "/uploads/custom.png" || resolved.Primary != "#111111" {
		t.Fatalf("expected DB values to win over defaults, got %+v", resolved)
	}
}


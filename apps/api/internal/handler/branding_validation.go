package handler

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var hexColorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// IsValidHexColor checks strict #RRGGBB format.
func IsValidHexColor(s string) bool {
	return hexColorRe.MatchString(strings.TrimSpace(s))
}

// HasLightBackgroundContrast verifies that #333333 dark text has at least 4.5:1 WCAG contrast on the given background.
func HasLightBackgroundContrast(bgHex string) bool {
	r, g, b, ok := parseHexRGB(bgHex)
	if !ok {
		return false
	}
	bgLum := relativeLuminance(r, g, b)
	// #333333 -> (51, 51, 51)
	fgLum := relativeLuminance(51, 51, 51)
	ratio := (bgLum + 0.05) / (fgLum + 0.05)
	return ratio >= 4.5
}

// IsValidLogoURL allows empty (clear), local /uploads/... paths without traversal, or https:// (or localhost in dev).
func IsValidLogoURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true
	}
	if strings.HasPrefix(s, "/uploads/") {
		return !strings.Contains(s, "..")
	}
	return IsValidHTTPURL(s)
}

// IsValidHTTPURL allows https:// URLs or http://localhost / http://127.0.0.1 for local development.
func IsValidHTTPURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true
	}
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://localhost") ||
		strings.HasPrefix(lower, "http://127.0.0.1")
}

func parseHexRGB(hex string) (uint8, uint8, uint8, bool) {
	trimmed := strings.TrimSpace(hex)
	if !hexColorRe.MatchString(trimmed) {
		return 0, 0, 0, false
	}
	rv, err1 := strconv.ParseUint(trimmed[1:3], 16, 8)
	gv, err2 := strconv.ParseUint(trimmed[3:5], 16, 8)
	bv, err3 := strconv.ParseUint(trimmed[5:7], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return uint8(rv), uint8(gv), uint8(bv), true
}

func relativeLuminance(r, g, b uint8) float64 {
	linearize := func(c uint8) float64 {
		v := float64(c) / 255.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*linearize(r) + 0.7152*linearize(g) + 0.0722*linearize(b)
}


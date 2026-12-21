package repository

import (
	"errors"
	"testing"
	"time"

	"tiendas-multiples/api/internal/domain"
)

func ptrFloat(v float64) *float64 { return &v }
func ptrInt64(v int64) *int64     { return &v }
func ptrInt(v int) *int           { return &v }
func ptrStr(v string) *string     { return &v }

func TestEvaluatePromotions_PercentageAndNoStacking(t *testing.T) {
	catA := "cat-a"
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	lines := []PromoCartLine{
		{VariantID: "v1", ProductID: "p1", CategoryID: &catA, UnitPriceCents: 100000, Quantity: 2},
	}

	promos := []domain.Promotion{
		{
			ID:              "promo-10",
			Name:            "10% Tienda",
			PromoType:       domain.PromoTypePercentage,
			ScopeType:       domain.PromoScopeStore,
			ChannelScope:    domain.PromoChannelAll,
			DiscountPercent: ptrFloat(10),
			IsActive:        true,
		},
		{
			ID:              "promo-20",
			Name:            "20% Categoría A",
			PromoType:       domain.PromoTypePercentage,
			ScopeType:       domain.PromoScopeCategory,
			TargetID:        &catA,
			ChannelScope:    domain.PromoChannelWebOnly,
			DiscountPercent: ptrFloat(20),
			IsActive:        true,
		},
	}

	res, err := EvaluatePromotions(lines, domain.OrderChannelWeb, "", promos, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SubtotalCents != 200000 || res.DiscountCents != 40000 || res.TotalCents != 160000 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.AppliedPromotion == nil || res.AppliedPromotion.ID != "promo-20" {
		t.Fatalf("expected promo-20 to win without stacking, got %+v", res.AppliedPromotion)
	}
}

func TestEvaluatePromotions_Buy3Pay2CheapestFree(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	lines := []PromoCartLine{
		{VariantID: "v1", ProductID: "p1", UnitPriceCents: 50000, Quantity: 1},
		{VariantID: "v2", ProductID: "p2", UnitPriceCents: 80000, Quantity: 2},
	}

	promos := []domain.Promotion{
		{
			ID:           "promo-3x2",
			Name:         "3x2 en toda la tienda",
			PromoType:    domain.PromoTypeBuyXGetY,
			ScopeType:    domain.PromoScopeStore,
			ChannelScope: domain.PromoChannelAll,
			BuyQty:       ptrInt(3),
			PayQty:       ptrInt(2),
			IsActive:     true,
		},
	}

	res, err := EvaluatePromotions(lines, domain.OrderChannelWeb, "", promos, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Total = 210000, cheapest unit = 50000 free -> 160000
	if res.DiscountCents != 50000 || res.TotalCents != 160000 {
		t.Fatalf("expected discount 50000 and total 160000, got %+v", res)
	}
}

func TestEvaluatePromotions_CouponValidationAndMinOrder(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	lines := []PromoCartLine{
		{VariantID: "v1", ProductID: "p1", UnitPriceCents: 100000, Quantity: 1},
	}

	promos := []domain.Promotion{
		{
			ID:            "cup-1",
			Name:          "$250 OFF",
			PromoType:     domain.PromoTypeFixedAmount,
			ScopeType:     domain.PromoScopeStore,
			ChannelScope:  domain.PromoChannelWebOnly,
			Code:          ptrStr("BIENVENIDA"),
			DiscountCents: ptrInt64(25000),
			MinOrderCents: 150000,
			IsActive:      true,
		},
	}

	if _, err := EvaluatePromotions(lines, domain.OrderChannelWeb, "NOEXISTE", promos, now); !errors.Is(err, ErrInvalidCoupon) {
		t.Fatalf("expected ErrInvalidCoupon, got %v", err)
	}
	if _, err := EvaluatePromotions(lines, domain.OrderChannelWeb, "bienvenida", promos, now); !errors.Is(err, ErrCouponMinOrder) {
		t.Fatalf("expected ErrCouponMinOrder, got %v", err)
	}

	lines[0].Quantity = 2 // 200000 >= 150000
	res, err := EvaluatePromotions(lines, domain.OrderChannelWeb, " bienvenida ", promos, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.DiscountCents != 25000 || res.TotalCents != 175000 || res.CouponCode != "BIENVENIDA" {
		t.Fatalf("unexpected coupon result: %+v", res)
	}
}

func TestEvaluatePromotions_MultiProductTargets(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	eligibleLines := []PromoCartLine{
		{VariantID: "v1", ProductID: "p1", UnitPriceCents: 10000, Quantity: 1},
		{VariantID: "v3", ProductID: "p3", UnitPriceCents: 30000, Quantity: 1},
	}
	code := "MULTI20"
	promos := []domain.Promotion{
		{
			ID:              "promo-multi",
			Name:            "20% en seleccionados",
			PromoType:       domain.PromoTypePercentage,
			ScopeType:       domain.PromoScopeProduct,
			TargetID:        ptrStr("p1"),
			TargetIDs:       []string{"p1", "p3"},
			ChannelScope:    domain.PromoChannelAll,
			Code:            &code,
			DiscountPercent: ptrFloat(20),
			IsActive:        true,
		},
	}

	res, err := EvaluatePromotions(eligibleLines, domain.OrderChannelWeb, "multi20", promos, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Eligible: p1 (10000) + p3 (30000) = 40000; 20% = 8000
	if res.DiscountCents != 8000 || res.TotalCents != 32000 {
		t.Fatalf("expected discount 8000 and total 32000, got discount=%d total=%d", res.DiscountCents, res.TotalCents)
	}

	// Mixed cart with an ineligible product (p2) must reject the coupon.
	mixedLines := append(eligibleLines, PromoCartLine{VariantID: "v2", ProductID: "p2", UnitPriceCents: 20000, Quantity: 1})
	if _, err := EvaluatePromotions(mixedLines, domain.OrderChannelWeb, "multi20", promos, now); !errors.Is(err, ErrCouponNotApplicable) {
		t.Fatalf("expected ErrCouponNotApplicable for mixed cart, got %v", err)
	}
}


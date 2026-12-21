package repository

import (
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"tiendas-multiples/api/internal/domain"
)

var (
	ErrInvalidCoupon               = errors.New("coupon code is invalid, expired, or has reached its usage limit")
	ErrCouponMinOrder              = errors.New("order does not meet the minimum amount required for this coupon")
	ErrCouponNotApplicable         = errors.New("El cupón solo aplica cuando todos los productos del carrito son compatibles con la promoción")
	ErrCouponAlreadyUsedByCustomer = errors.New("Ya utilizaste este cupón anteriormente")
	ErrDuplicatePromoCode          = errors.New("promotion code already exists")
)

// PromoCartLine represents a resolved cart item used by the promotion evaluation engine.
type PromoCartLine struct {
	VariantID      string
	ProductID      string
	CategoryID     *string
	UnitPriceCents int64
	Quantity       int
}

// EvaluatePromotions deterministically evaluates active promotions and an optional coupon code
// against a cart. Promotions do not stack: the single highest-discount applicable promotion wins.
func EvaluatePromotions(
	lines []PromoCartLine,
	channel string,
	couponCode string,
	activePromos []domain.Promotion,
	now time.Time,
) (domain.PromotionPreviewResult, error) {
	var subtotal int64
	for _, l := range lines {
		if l.Quantity > 0 && l.UnitPriceCents > 0 {
			subtotal += l.UnitPriceCents * int64(l.Quantity)
		}
	}

	res := domain.PromotionPreviewResult{
		SubtotalCents: subtotal,
		DiscountCents: 0,
		TotalCents:    subtotal,
	}

	cleanCoupon := strings.ToUpper(strings.TrimSpace(couponCode))
	var matchedCoupon *domain.Promotion
	var automaticCandidates []domain.Promotion

	for i := range activePromos {
		p := activePromos[i]
		if !isPromotionCurrentlyValid(p, channel, now) {
			continue
		}
		code := ""
		if p.Code != nil {
			code = strings.ToUpper(strings.TrimSpace(*p.Code))
		}
		if code == "" {
			automaticCandidates = append(automaticCandidates, p)
		} else if cleanCoupon != "" && code == cleanCoupon {
			cp := p
			matchedCoupon = &cp
		}
	}

	if cleanCoupon != "" && matchedCoupon == nil {
		return res, ErrInvalidCoupon
	}

	var bestPromo *domain.Promotion
	var bestDiscount int64

	if matchedCoupon != nil {
		validLinesCount := 0
		for _, l := range lines {
			if l.Quantity > 0 && l.UnitPriceCents > 0 {
				validLinesCount++
			}
		}
		eligibleSubtotal, eligibleLines := filterEligibleLines(lines, *matchedCoupon)
		if len(eligibleLines) == 0 || eligibleSubtotal == 0 || len(eligibleLines) < validLinesCount {
			return res, ErrCouponNotApplicable
		}
		if eligibleSubtotal < matchedCoupon.MinOrderCents {
			return res, ErrCouponMinOrder
		}
		d := computePromotionDiscount(*matchedCoupon, eligibleSubtotal, eligibleLines)
		if d > 0 {
			bestPromo = matchedCoupon
			bestDiscount = d
		}
	}

	for i := range automaticCandidates {
		p := automaticCandidates[i]
		eligibleSubtotal, eligibleLines := filterEligibleLines(lines, p)
		if len(eligibleLines) == 0 || eligibleSubtotal == 0 || eligibleSubtotal < p.MinOrderCents {
			continue
		}
		d := computePromotionDiscount(p, eligibleSubtotal, eligibleLines)
		if d > bestDiscount {
			cp := p
			bestPromo = &cp
			bestDiscount = d
		}
	}

	if bestDiscount > subtotal {
		bestDiscount = subtotal
	}
	res.DiscountCents = bestDiscount
	res.TotalCents = subtotal - bestDiscount
	res.AppliedPromotion = bestPromo
	if bestPromo != nil && bestPromo.Code != nil && strings.TrimSpace(*bestPromo.Code) != "" {
		res.CouponCode = strings.ToUpper(strings.TrimSpace(*bestPromo.Code))
	}

	return res, nil
}

func isPromotionCurrentlyValid(p domain.Promotion, channel string, now time.Time) bool {
	if !p.IsActive {
		return false
	}
	if p.StartsAt != nil && now.Before(*p.StartsAt) {
		return false
	}
	if p.EndsAt != nil && now.After(*p.EndsAt) {
		return false
	}
	if p.MaxUses != nil && p.UsesCount >= *p.MaxUses {
		return false
	}
	switch p.ChannelScope {
	case domain.PromoChannelWebOnly:
		return channel == domain.OrderChannelWeb
	case domain.PromoChannelPOSOnly:
		return channel != domain.OrderChannelWeb
	default:
		return true
	}
}

func filterEligibleLines(lines []PromoCartLine, p domain.Promotion) (int64, []PromoCartLine) {
	var subtotal int64
	eligible := make([]PromoCartLine, 0, len(lines))
	for _, l := range lines {
		if l.Quantity <= 0 || l.UnitPriceCents <= 0 {
			continue
		}
		matches := false
		switch p.ScopeType {
		case domain.PromoScopeStore:
			matches = true
		case domain.PromoScopeCategory:
			matches = p.TargetID != nil && l.CategoryID != nil && *l.CategoryID == *p.TargetID
		case domain.PromoScopeProduct:
			matches = promoMatchesProduct(p, l.ProductID)
		case domain.PromoScopeVariant:
			matches = p.TargetID != nil && l.VariantID == *p.TargetID
		}
		if matches {
			eligible = append(eligible, l)
			subtotal += l.UnitPriceCents * int64(l.Quantity)
		}
	}
	return subtotal, eligible
}

func promoMatchesProduct(p domain.Promotion, productID string) bool {
	if len(p.TargetIDs) > 0 {
		for _, tid := range p.TargetIDs {
			if tid == productID {
				return true
			}
		}
		return false
	}
	return p.TargetID != nil && *p.TargetID == productID
}

func computePromotionDiscount(p domain.Promotion, eligibleSubtotal int64, eligibleLines []PromoCartLine) int64 {
	switch p.PromoType {
	case domain.PromoTypePercentage:
		if p.DiscountPercent == nil || *p.DiscountPercent <= 0 {
			return 0
		}
		d := int64(math.Round(float64(eligibleSubtotal) * (*p.DiscountPercent) / 100.0))
		if d > eligibleSubtotal {
			return eligibleSubtotal
		}
		return d

	case domain.PromoTypeFixedAmount:
		if p.DiscountCents == nil || *p.DiscountCents <= 0 {
			return 0
		}
		if *p.DiscountCents > eligibleSubtotal {
			return eligibleSubtotal
		}
		return *p.DiscountCents

	case domain.PromoTypeBuyXGetY:
		if p.BuyQty == nil || p.PayQty == nil || *p.BuyQty < 2 || *p.PayQty < 1 || *p.PayQty >= *p.BuyQty {
			return 0
		}
		unitPrices := make([]int64, 0)
		for _, l := range eligibleLines {
			for q := 0; q < l.Quantity; q++ {
				unitPrices = append(unitPrices, l.UnitPriceCents)
			}
		}
		totalUnits := len(unitPrices)
		if totalUnits < *p.BuyQty {
			return 0
		}
		// Standard retail rule: cheapest units in the bundle are discounted first.
		sort.Slice(unitPrices, func(i, j int) bool { return unitPrices[i] < unitPrices[j] })
		freeUnits := (totalUnits / *p.BuyQty) * (*p.BuyQty - *p.PayQty)
		var discount int64
		for i := 0; i < freeUnits && i < len(unitPrices); i++ {
			discount += unitPrices[i]
		}
		return discount

	default:
		return 0
	}
}


package repository

import (
	"errors"
	"testing"
	"time"

	"tiendas-multiples/api/internal/domain"
)

func TestBuildInstallmentSchedule_SplitsRemainderOnLastInstallment(t *testing.T) {
	first := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	specs, err := BuildInstallmentSchedule(10000, 3, first, 30, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(specs) != 3 {
		t.Fatalf("expected 3 installments, got %d", len(specs))
	}
	if specs[0].AmountCents != 3333 || specs[1].AmountCents != 3333 || specs[2].AmountCents != 3334 {
		t.Fatalf("unexpected amounts: %+v", specs)
	}
	var sum int64
	for _, s := range specs {
		sum += s.AmountCents
	}
	if sum != 10000 {
		t.Fatalf("expected sum 10000, got %d", sum)
	}
	if specs[1].DueDate.Format("2006-01-02") != "2027-01-19" {
		t.Fatalf("unexpected second due date: %s", specs[1].DueDate.Format("2006-01-02"))
	}
}

func TestBuildInstallmentSchedule_RejectsInvalidCount(t *testing.T) {
	first := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	if _, err := BuildInstallmentSchedule(5000, 0, first, 30, nil); !errors.Is(err, ErrInvalidInstallments) {
		t.Fatalf("expected ErrInvalidInstallments, got %v", err)
	}
	if _, err := BuildInstallmentSchedule(5000, 40, first, 30, nil); !errors.Is(err, ErrInvalidInstallments) {
		t.Fatalf("expected ErrInvalidInstallments, got %v", err)
	}
}

func TestAllocatePaymentFIFO_EnforcesZeroCreditBalance(t *testing.T) {
	installments := []InstallmentAllocationState{
		{ID: "i1", InstallmentNumber: 1, AmountCents: 5000, PaidCents: 2000},
		{ID: "i2", InstallmentNumber: 2, AmountCents: 5000, PaidCents: 0},
	}

	// Total remaining is 8000; paying 8001 must fail.
	if _, err := AllocatePaymentFIFO(installments, 8001, nil); !errors.Is(err, ErrPaymentExceedsBalance) {
		t.Fatalf("expected ErrPaymentExceedsBalance, got %v", err)
	}

	// Paying 4500 closes i1 (3000) and partially pays i2 (1500).
	allocs, err := AllocatePaymentFIFO(installments, 4500, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(allocs) != 2 {
		t.Fatalf("expected 2 allocations, got %d", len(allocs))
	}
	if allocs[0].ID != "i1" || allocs[0].NewPaidCents != 5000 || allocs[0].NewStatus != domain.InstallmentStatusPaid || !allocs[0].BecamePaid {
		t.Fatalf("unexpected first allocation: %+v", allocs[0])
	}
	if allocs[1].ID != "i2" || allocs[1].NewPaidCents != 1500 || allocs[1].NewStatus != domain.InstallmentStatusPartial || allocs[1].BecamePaid {
		t.Fatalf("unexpected second allocation: %+v", allocs[1])
	}
}

func TestAllocatePaymentFIFO_TargetedInstallmentFirst(t *testing.T) {
	installments := []InstallmentAllocationState{
		{ID: "i1", InstallmentNumber: 1, AmountCents: 5000, PaidCents: 0},
		{ID: "i2", InstallmentNumber: 2, AmountCents: 5000, PaidCents: 0},
	}
	target := "i2"
	allocs, err := AllocatePaymentFIFO(installments, 5000, &target)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(allocs) != 1 || allocs[0].ID != "i2" || !allocs[0].BecamePaid {
		t.Fatalf("expected targeted i2 to be paid, got %+v", allocs)
	}
}

func TestValidateDownPayment_AndFinancedInstallmentSchedule(t *testing.T) {
	// No down payment -> full amount financed
	financed, err := ValidateDownPayment(1800000, 0, "")
	if err != nil || financed != 1800000 {
		t.Fatalf("expected 1800000 financed without down payment, got %d, %v", financed, err)
	}

	// Negative down payment -> ErrInvalidDownPayment
	if _, err := ValidateDownPayment(1800000, -100, "cash"); !errors.Is(err, ErrInvalidDownPayment) {
		t.Fatalf("expected ErrInvalidDownPayment, got %v", err)
	}

	// Down payment >= total -> ErrDownPaymentExceedsTotal
	if _, err := ValidateDownPayment(1800000, 1800000, "cash"); !errors.Is(err, ErrDownPaymentExceedsTotal) {
		t.Fatalf("expected ErrDownPaymentExceedsTotal for full payment, got %v", err)
	}
	if _, err := ValidateDownPayment(1800000, 2000000, "cash"); !errors.Is(err, ErrDownPaymentExceedsTotal) {
		t.Fatalf("expected ErrDownPaymentExceedsTotal for overpayment, got %v", err)
	}

	// Invalid payment method when down payment > 0 -> ErrInvalidDownPaymentMethod
	if _, err := ValidateDownPayment(1800000, 600000, ""); !errors.Is(err, ErrInvalidDownPaymentMethod) {
		t.Fatalf("expected ErrInvalidDownPaymentMethod for empty method, got %v", err)
	}
	if _, err := ValidateDownPayment(1800000, 600000, "crypto"); !errors.Is(err, ErrInvalidDownPaymentMethod) {
		t.Fatalf("expected ErrInvalidDownPaymentMethod for invalid method, got %v", err)
	}

	// Valid down payment (600000 on 1800000) -> 1200000 split into 3 equal installments of 400000
	financed, err = ValidateDownPayment(1800000, 600000, domain.PaymentCash)
	if err != nil || financed != 1200000 {
		t.Fatalf("expected 1200000 financed, got %d, %v", financed, err)
	}
	firstDue := time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC)
	specs, err := BuildInstallmentSchedule(financed, 3, firstDue, 30, nil)
	if err != nil {
		t.Fatalf("unexpected schedule error: %v", err)
	}
	if len(specs) != 3 || specs[0].AmountCents != 400000 || specs[1].AmountCents != 400000 || specs[2].AmountCents != 400000 {
		t.Fatalf("unexpected financed installment amounts: %+v", specs)
	}

	// Subsequent FIFO payments pay off financed balance exactly and reject overpayment
	states := make([]InstallmentAllocationState, len(specs))
	for i, s := range specs {
		states[i] = InstallmentAllocationState{
			ID:                "inst-" + string(rune('1'+i)),
			InstallmentNumber: s.Number,
			AmountCents:       s.AmountCents,
			PaidCents:         0,
			DueDate:           s.DueDate,
		}
	}
	if _, err := AllocatePaymentFIFO(states, 1200001, nil); !errors.Is(err, ErrPaymentExceedsBalance) {
		t.Fatalf("expected ErrPaymentExceedsBalance above financed balance, got %v", err)
	}
	allocs, err := AllocatePaymentFIFO(states, 1200000, nil)
	if err != nil || len(allocs) != 3 {
		t.Fatalf("expected full payoff of 3 financed installments, got %+v, %v", allocs, err)
	}
}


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

